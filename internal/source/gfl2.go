package source

import (
	"bytes"
	"encoding/json"
	"regexp"
	"time"

	"golang.org/x/net/html"
)

var serverNote = regexp.MustCompile(`(?i)\((dw|darkwinter|haoplay)(?: server only)?\)$`)

func serverCondition(server string) string {
	switch server {
	case "darkwinter", "dw":
		return "Darkwinter server only"
	case "haoplay":
		return "Haoplay server only"
	}
	return ""
}

// The rendered page only shows the selected server. Its embedded Nuxt JSON
// includes both servers and the publisher's UTC deadlines.
func parseGFL2(game string, body []byte, now time.Time) ([]Listing, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for n := range doc.Descendants() {
		if n.Data != "script" || attr(n, "id") != "__NUXT_DATA__" || attr(n, "type") != "application/json" || n.FirstChild == nil {
			continue
		}
		var pool []json.RawMessage
		if err = json.Unmarshal([]byte(n.FirstChild.Data), &pool); err != nil {
			return nil, errLayout
		}
		return gfl2Listings(pool, game, now)
	}
	return nil, errLayout
}

// Nuxt stores values once and uses integer indexes to reference them. Read
// only the actual promocodes collection, never unrelated page state.
func gfl2Listings(pool []json.RawMessage, game string, now time.Time) ([]Listing, error) {
	read := func(index int, target any) bool {
		return index > 0 && index < len(pool) && string(pool[index]) != "null" && json.Unmarshal(pool[index], target) == nil
	}
	var refs []int
	for _, value := range pool {
		var group struct {
			Codes  int `json:"promocodes"`
			Server int `json:"preferred_server"`
		}
		if len(value) == 0 || value[0] != '{' || json.Unmarshal(value, &group) != nil || group.Server <= 0 {
			continue
		}
		if !read(group.Codes, &refs) {
			return nil, errLayout
		}
		break
	}
	if refs == nil {
		return nil, errLayout
	}
	items := make([]Listing, 0, len(refs))
	for _, index := range refs {
		var row struct{ Promo, Until, Server int }
		var code, server string
		var end int64
		if !read(index, &row) || !read(row.Promo, &code) || !read(row.Server, &server) || !read(row.Until, &end) || end < 0 {
			return nil, errLayout
		}
		x := Listing{Game: game, Code: code, Condition: serverCondition(server)}
		if server != "all" && x.Condition == "" {
			return nil, errLayout
		}
		if end != 0 {
			x.ExpiresAt = time.Unix(end, 0).UTC()
			// A change from seconds to milliseconds would make the timestamp
			// unrepresentable in the JSON library.
			if x.ExpiresAt.Year() > 9999 {
				return nil, errLayout
			}
			x.Expired = !now.Before(x.ExpiresAt)
		}
		items = append(items, x)
	}
	return items, nil
}
