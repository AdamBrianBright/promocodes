package source

import (
	"encoding/xml"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type newsItem struct {
	Title       string `xml:"title"`
	Description string `xml:"description"`
	Body        string `xml:"encoded"`
	Date        string `xml:"pubDate"`
}

var (
	// Require a delimiter. A quest named "Code Red" is not a coupon.
	announcement = regexp.MustCompile(`(?i)\b(?:redeem|redemption|gift|coupon|promo|bonus|exchange|promotional)\s+code\s*[:：=]\s*["'\x60]?([a-z0-9][a-z0-9_-]{2,79})\b`)
	isoEnd       = regexp.MustCompile(`(?i)(?:valid until|expires(?: at)?|expiry)\s*:?\s*(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:Z|[+-]\d\d:\d\d))`)
	couponEnd    = regexp.MustCompile(`(?i)until (\d{1,2}/\d{1,2}) \([a-z]{3}\) (\d{1,2}:\d{2} [ap]m) \(UTC\)`)
)

func parseRSS(game string, body []byte, now time.Time) ([]Listing, error) {
	var rss struct {
		XMLName xml.Name   `xml:"rss"`
		Title   string     `xml:"channel>title"`
		Items   []newsItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(body, &rss); err != nil || rss.Title == "" {
		return nil, errLayout
	}
	var items []Listing
	for _, item := range rss.Items {
		published, err := mail.ParseDate(item.Date)
		if err != nil || published.After(now.Add(time.Hour)) || now.Sub(published) > 30*24*time.Hour {
			continue
		}
		content := item.Body
		if content == "" {
			content = item.Description
		}
		doc, err := html.Parse(strings.NewReader(content))
		if err != nil {
			continue
		}
		if game == "blue" && strings.Contains(strings.ToLower(item.Title), "coupon") {
			if coupon, ok := blueCoupon(doc, published); ok {
				items = append(items, coupon)
			}
		}
		// Scan short blocks separately so announcements late in a long post
		// remain visible, without pairing a code with another event's date.
		blocks := []string{item.Title}
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch n.Data {
			case "p", "li", "h2", "h3", "body", "div":
				if child(n, "p") == nil && child(n, "div") == nil {
					blocks = append(blocks, text(n))
				}
			}
		}
		for _, line := range blocks {
			for _, m := range announcement.FindAllStringSubmatch(line, -1) {
				if !validCode(m[1]) || (strings.ToLower(m[1]) == m[1] && !strings.ContainsAny(m[1], "0123456789")) {
					continue
				}
				x := Listing{Game: game, Code: m[1]}
				if end := isoEnd.FindStringSubmatch(line); end != nil {
					x.ExpiresAt, _ = time.Parse(time.RFC3339, strings.ToUpper(end[1]))
				}
				items = append(items, x)
			}
		}
	}
	return items, nil
}

// BlueArchive.gg publishes the code and rewards in separate table rows. Infer
// the year from the post, including December announcements ending in January.
func blueCoupon(doc *html.Node, published time.Time) (Listing, bool) {
	x := Listing{Game: "blue"}
	var wantCode, wantGift bool
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "tr":
			line := text(n)
			switch {
			case wantCode && validCode(line):
				x.Code = line
			case wantGift:
				x.Rewards = line
			}
			lower := strings.ToLower(line)
			wantCode = strings.HasSuffix(lower, "coupon") || strings.HasSuffix(lower, "coupon code")
			wantGift = strings.HasSuffix(lower, "coupon gift")
		case "p":
			if m := couponEnd.FindStringSubmatch(text(n)); m != nil {
				t, err := time.Parse("1/2 3:04 PM", m[1]+" "+strings.ToUpper(m[2]))
				if err != nil {
					continue
				}
				t = t.AddDate(published.UTC().Year(), 0, 0)
				if t.Before(published.Add(-24 * time.Hour)) {
					t = t.AddDate(1, 0, 0)
				}
				if t.Sub(published) < 90*24*time.Hour {
					x.ExpiresAt = t
				}
			}
		}
	}
	return x, x.Code != ""
}
