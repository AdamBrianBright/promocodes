package source

import (
	"bytes"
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
		x := Listing{Game: game, Code: text(cells[0]), Rewards: text(cells[1]), Expired: status == "expired"}
		if len(cells) > 4 && strings.Contains(text(cells[4]), "cloud saving turned on") {
			x.Condition = "cloud save required"
		}
		items = append(items, x)
	}
	if len(items) == 0 {
		return nil, errLayout
	}
	return items, nil
}
