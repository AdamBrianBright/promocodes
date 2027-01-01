package source

import (
	"bytes"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var (
	guideRow = regexp.MustCompile(`^([a-zA-Z0-9._-]+)\s*(?:[:–—-]\s*|(\())(.*)$`)
	newLabel = regexp.MustCompile(`(?i)\s*\(\s*new!?\s*\)\s*$`)
)

// Follow a recognized heading only as far as its list. In particular, a later
// list of redemption instructions or related stories must never become codes.
func parseGuide(game string, body []byte, _ time.Time) ([]Listing, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var items []Listing
	var active, expired, recognized bool
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h2", "h3", "h4", "p":
			if n.Data == "p" && game != "reverse" && !active {
				continue
			}
			label := strings.ToLower(text(n))
			if active && (strings.Contains(label, "no active codes") || strings.Contains(label, "no working codes")) {
				recognized = true
			}
			if n.Data == "p" && game != "reverse" {
				continue
			}
			active = activeHeading(game, label)
			expired = strings.HasPrefix(label, "expired") && strings.Contains(label, "codes")
			if game == "gfl2" && label == "expired" {
				items = append(items, inlineArchive(n.NextSibling)...)
			}
		case "ul", "ol":
			if !active && !expired {
				continue
			}
			rows, err := guideList(game, n, expired)
			if err != nil {
				return nil, err
			}
			recognized = recognized || active && len(rows) > 0
			items = append(items, rows...)
			active, expired = false, false
		}
	}
	if !recognized {
		return nil, errLayout
	}
	return items, nil
}

func activeHeading(game, label string) bool {
	if !strings.Contains(label, "codes") {
		return false
	}
	switch game {
	case "miner":
		return strings.HasPrefix(label, "active idle obelisk miner codes") || strings.HasPrefix(label, "all new idle obelisk miner codes")
	case "reverse":
		return strings.Contains(label, "new reverse: 1999 codes") || strings.HasPrefix(label, "active reverse: 1999 codes")
	case "gfl2":
		return strings.HasPrefix(label, "active girls frontline 2")
	default:
		return strings.HasPrefix(label, "all new ")
	}
}

func guideList(game string, list *html.Node, expired bool) ([]Listing, error) {
	var items []Listing
	for li := range list.ChildNodes() {
		if li.Type != html.ElementNode || li.Data != "li" {
			continue
		}
		line := text(li)
		if expired {
			if validCode(line) {
				items = append(items, Listing{Game: game, Code: line, Expired: true})
			}
			continue
		}
		m := guideRow.FindStringSubmatch(line)
		if m == nil || !validCode(m[1]) {
			continue
		}
		if button := child(li, "button"); button != nil {
			if code := attr(button, "data-copy-text"); code != "" && code != m[1] {
				return nil, errLayout
			}
		}
		x := Listing{Game: game, Code: m[1], Rewards: clean(newLabel.ReplaceAllString(m[2]+m[3], ""))}
		if game == "gfl2" {
			if match := serverNote.FindStringSubmatch(x.Rewards); match != nil {
				x.Rewards = strings.TrimSpace(strings.TrimSuffix(x.Rewards, match[0]))
				x.Condition = serverCondition(strings.ToLower(match[1]))
			}
		}
		if strings.EqualFold(x.Rewards, "rewards") {
			x.Rewards = ""
		}
		items = append(items, x)
	}
	return items, nil
}

// Pocket Gamer uses a plain line after the GFL2 archive heading and mixes
// vertical bars with a standalone capital I.
func inlineArchive(line *html.Node) []Listing {
	if line == nil || line.Type != html.TextNode {
		return nil
	}
	var items []Listing
	for part := range strings.SplitSeq(strings.ReplaceAll(line.Data, " I ", "|"), "|") {
		code := strings.TrimSpace(part)
		if validCode(code) && code == strings.ToUpper(code) {
			items = append(items, Listing{Game: "gfl2", Code: code, Expired: true})
		}
	}
	return items
}
