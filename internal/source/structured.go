package source

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// HoYo Codes and Gachafeed both identify the game on every row. Reject a
// mismatched response as a failed check, never as an empty replacement list.
type codeRow struct {
	ExpiresAt time.Time `json:"expiresAt"`
	Game      string    `json:"game"`
	Code      string    `json:"code"`
	Rewards   string    `json:"rewards"`
	Status    string    `json:"status"`
}

func listings(rows []codeRow, game, slug, activeStatus string) ([]Listing, error) {
	if rows == nil {
		return nil, errLayout
	}
	items := make([]Listing, 0, len(rows))
	for _, row := range rows {
		code := strings.TrimSpace(row.Code)
		if row.Game != slug || !validCode(code) || (row.Status != activeStatus && row.Status != "expired") {
			return nil, errLayout
		}
		items = append(items, Listing{Game: game, Code: code, Rewards: clean(row.Rewards),
			ExpiresAt: row.ExpiresAt, Expired: row.Status == "expired"})
	}
	return items, nil
}

func parseHoYo(slug string) parser {
	return func(game string, body []byte, _ time.Time) ([]Listing, error) {
		var page struct {
			Codes []codeRow `json:"codes"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, errLayout
		}
		for i, row := range page.Codes {
			page.Codes[i].Rewards = strings.ReplaceAll(strings.ReplaceAll(row.Rewards, ";", ", "), "*", " ×")
		}
		return listings(page.Codes, game, slug, "OK")
	}
}

// Read only the JSON inside the matching code section, never the news,
// recommendations, firstSeenAt or lastSeenAt timestamps elsewhere on the page.
func parseGachaFeed(slug string) parser {
	return func(game string, body []byte, _ time.Time) ([]Listing, error) {
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		for section := range doc.Descendants() {
			if section.Data != "section" || attr(section, "data-codes") != slug {
				continue
			}
			for node := range section.ChildNodes() {
				if node.Data != "script" || attr(node, "type") != "application/json" || node.FirstChild == nil {
					continue
				}
				var rows []codeRow
				if err := json.Unmarshal([]byte(node.FirstChild.Data), &rows); err != nil {
					return nil, errLayout
				}
				return listings(rows, game, slug, "active")
			}
		}
		return nil, errLayout
	}
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}

// Mafi renders a second list of codes awaiting review. Even a correctly
// formatted code in that list might belong to a different game.
func parseMafi(slug string) parser {
	return func(game string, body []byte, _ time.Time) ([]Listing, error) {
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		var items []Listing
		for list := range doc.Descendants() {
			if list.Data != "ol" || attr(list, "id") != "list" || !hasClass(list, "gc-list") || hasClass(list, "review") {
				continue
			}
			for card := range list.Descendants() {
				if card.Data != "article" || hasClass(card, "is-review") {
					continue
				}
				code := attr(card, "data-code")
				if attr(card, "data-game") != slug || !validCode(code) {
					return nil, errLayout
				}
				var rewards []string
				for n := range card.Descendants() {
					if n.Data == "span" && hasClass(n, "chip") && attr(n, "title") != "" {
						rewards = append(rewards, attr(n, "title"))
					}
				}
				items = append(items, Listing{Game: game, Code: code, Rewards: clean(strings.Join(rewards, ", "))})
			}
		}
		if len(items) == 0 {
			return nil, errLayout
		}
		return items, nil
	}
}
