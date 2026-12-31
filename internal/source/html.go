package source

import (
	"bytes"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func text(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Data)
			b.WriteByte(' ')
		case html.ElementNode:
			switch n.Data {
			case "button", "script", "style", "noscript":
				return
			}
		}
		for child := range n.ChildNodes() {
			visit(child)
		}
	}
	visit(n)
	return clean(b.String())
}

func child(n *html.Node, tag string) *html.Node {
	for c := range n.ChildNodes() {
		if c.Type == html.ElementNode && c.Data == tag {
			return c
		}
	}
	return nil
}

var tooltipGames = map[string]string{
	"genshin-impact": "genshin", "honkai-star-rail": "starrail", "zenless-zone-zero": "zenless",
	"wuthering-waves": "wuwa", "silver-palace": "silver",
}

func parseTooltip(_ string, body []byte, _ time.Time) ([]Listing, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var items []Listing
	for section := range doc.Descendants() {
		if section.Type != html.ElementNode || section.Data != "section" {
			continue
		}
		game := tooltipGames[attr(section, "data-g")]
		if game == "" {
			continue
		}
		for row := range section.Descendants() {
			if row.Type != html.ElementNode || row.Data != "li" {
				continue
			}
			code := child(row, "code")
			if code == nil {
				continue
			}
			x := Listing{Game: game, Code: text(code)}
			if stamp := attr(row, "data-gone"); stamp != "" {
				x.ExpiresAt, err = time.Parse(time.RFC3339, stamp)
				if err != nil {
					x.ExpiresAt, err = time.Parse("2006-01-02T15:04Z07:00", stamp)
				}
				if err != nil {
					return nil, errLayout
				}
			}
			if list := child(row, "ul"); list != nil {
				x.Rewards = listRewards(list)
			}
			if !validCode(x.Code) {
				return nil, errLayout
			}
			items = append(items, x)
		}
	}
	if len(items) == 0 {
		return nil, errLayout
	}
	return items, nil
}

var fanGames = map[string]string{
	"genshin": "genshin", "hsr": "starrail", "zzz": "zenless", "wuwa": "wuwa",
	"silver-palace": "silver", "endfield": "endfield", "nte": "nte",
}

// A GachaFans page mixes verified and unverified suggestions. Only ingest
// verified cards. Read the expiry line, never the page's update timestamp.
func parseGachaFans(_ string, body []byte, _ time.Time) ([]Listing, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var items []Listing
	recognized := false
	for card := range doc.Descendants() {
		if card.Type != html.ElementNode || card.Data != "article" {
			continue
		}
		status := attr(card, "data-status")
		if status != "active" && status != "unverified" {
			continue
		}
		var x Listing
		for n := range card.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch n.Data {
			case "button":
				if attr(n, "data-track") != "code_copy" {
					continue
				}
				x.Game = fanGames[attr(n, "data-track-game")]
				x.Code = attr(n, "data-track-code")
			case "ul":
				if attr(n, "aria-label") == "Rewards" {
					x.Rewards = listRewards(n)
				}
			case "time":
				if !strings.HasPrefix(text(n.Parent.Parent), "Expires") {
					continue
				}
				x.ExpiresAt, err = time.Parse(time.RFC3339, attr(n, "datetime"))
				if err != nil {
					return nil, errLayout
				}
			}
		}
		if x.Game == "" {
			continue
		}
		if !validCode(x.Code) {
			return nil, errLayout
		}
		recognized = true
		if status == "active" {
			items = append(items, x)
		}
	}
	if !recognized {
		return nil, errLayout
	}
	return items, nil
}

func listRewards(list *html.Node) string {
	var rewards []string
	for li := range list.ChildNodes() {
		if li.Type == html.ElementNode && li.Data == "li" {
			rewards = append(rewards, strings.ReplaceAll(text(li), "× ", "×"))
		}
	}
	return clean(strings.Join(rewards, ", "))
}

func parseObelisk(game string, body []byte, _ time.Time) ([]Listing, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var items []Listing
	for row := range doc.Descendants() {
		if row.Type != html.ElementNode || row.Data != "tr" {
			continue
		}
		status := attr(row, "data-status")
		if status != "active" && status != "expired" {
			continue
		}
		var cells []*html.Node
		for c := range row.ChildNodes() {
			if c.Type == html.ElementNode && c.Data == "td" {
				cells = append(cells, c)
			}
		}
		if len(cells) < 2 || !validCode(text(cells[0])) {
			return nil, errLayout
		}
		reward := text(cells[1])
		if len(cells) > 4 {
			notes := text(cells[4])
			if strings.Contains(notes, "cloud saving turned on") {
				reward += " (cloud save required)"
			}
		}
		items = append(items, Listing{Game: game, Code: text(cells[0]), Rewards: reward, Expired: status == "expired"})
	}
	if len(items) == 0 {
		return nil, errLayout
	}
	return items, nil
}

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
			heading := strings.Contains(label, "codes")
			switch game {
			case "reverse":
				active = strings.Contains(label, "new reverse: 1999 codes") || strings.HasPrefix(label, "active reverse: 1999 codes")
			case "gfl2":
				active = strings.HasPrefix(label, "active girls frontline 2") && heading
				// Pocket Gamer uses a plain line after this heading and
				// mixes vertical bars with a standalone capital I.
				if label == "expired" && n.NextSibling != nil && n.NextSibling.Type == html.TextNode {
					line := strings.ReplaceAll(n.NextSibling.Data, " I ", "|")
					for part := range strings.SplitSeq(line, "|") {
						code := strings.TrimSpace(part)
						if validCode(code) && code == strings.ToUpper(code) {
							items = append(items, Listing{Game: game, Code: code, Expired: true})
						}
					}
				}
			default:
				active = strings.HasPrefix(label, "all new ") && heading
			}
			expired = strings.HasPrefix(label, "expired") && heading
		case "ul", "ol":
			if !active && !expired {
				continue
			}
			for li := range n.ChildNodes() {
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
				if button := child(li, "button"); button != nil && attr(button, "data-copy-text") != "" && attr(button, "data-copy-text") != m[1] {
					return nil, errLayout
				}
				recognized = true
				reward := clean(newLabel.ReplaceAllString(m[2]+m[3], ""))
				if strings.EqualFold(reward, "rewards") {
					reward = ""
				}
				items = append(items, Listing{Game: game, Code: m[1], Rewards: reward})
			}
			active, expired = false, false
		}
	}
	if !recognized {
		return nil, errLayout
	}
	return items, nil
}
