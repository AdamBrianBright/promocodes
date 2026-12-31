package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	if len(Games) != 12 {
		t.Fatal(len(Games))
	}
	for _, s := range Sites {
		if seen[s.ID] || !strings.HasPrefix(s.URL, "https://") || s.parse == nil || len(s.Games) == 0 {
			t.Fatal(s)
		}
		seen[s.ID] = true
		for _, id := range s.Games {
			if GameName(id) == "" {
				t.Fatal(id)
			}
		}
	}
	for _, g := range Games {
		if !slices.ContainsFunc(Sites, func(s Site) bool { return !s.Optional && s.Enabled(map[string]bool{g.ID: true}) }) {
			t.Fatal("missing", g)
		}
	}
}

func TestAPI(t *testing.T) {
	x, err := parseAPI("hi3", []byte(`{"active":[{"code":" RealOne ","rewards":["Gold","Unknown reward (123) x1"]}],"inactive":[{"code":"PAST"}]}`), now)
	if err != nil || len(x) != 2 || x[0].Expired || !x[1].Expired || x[0].Code != "RealOne" || x[0].Rewards != "Gold" {
		t.Fatal(x, err)
	}
	x, err = parseAPI("nte", []byte("[]"), now)
	if err != nil || len(x) != 0 {
		t.Fatal(x, err)
	}
	for _, data := range []string{"null", "[{}]", "[{\"code\":\"<script>\"}]", "{}", "bad"} {
		if _, err := parseAPI("nte", []byte(data), now); err == nil {
			t.Error("accepted", data)
		}
	}
}

func TestGuides(t *testing.T) {
	for _, test := range []struct{ game, markup, code, reward string }{
		{"miner", `<h2>All New Idle Obelisk Miner Codes</h2><ul><li><strong>ALLLETTERS</strong>: 20 Gems (<mark>NEW</mark>) <button data-copy-text="ALLLETTERS">Copy</button></li></ul>`, "ALLLETTERS", "20 Gems"},
		{"reverse", `<p><strong>Here are all of the new Reverse: 1999 codes:</strong></p><ul><li><strong>SnowFlower </strong>- dust (new!)</li></ul><p>To redeem these codes</p><ul><li>Settings - tap redeem</li></ul>`, "SnowFlower", "dust"},
		{"gfl2", `<h2>Active Girls Frontline 2 Exilium codes</h2></p><ul><li><strong>MYGIFT -&nbsp;</strong>1 Core (Haoplay)</li></ul>`, "MYGIFT", "1 Core (Haoplay)"},
		{"gfl2", `<h2>Active Girls Frontline 2 codes</h2><ul><li><strong>GF2 (DW server only)</strong></li></ul>`, "GF2", "(DW server only)"},
	} {
		markup := test.markup + `<h3>Expired codes</h3><ol><li>OLDCODE</li></ol><h2>More</h2><ul><li>JUNK: more</li></ul>`
		items, err := parseGuide(test.game, []byte(markup), now)
		if err != nil || len(items) != 2 || items[0].Code != test.code || items[0].Rewards != test.reward || !items[1].Expired {
			t.Errorf("%s: %+v %v", test.game, items, err)
		}
	}
}

func TestStructuredPages(t *testing.T) {
	rows := `<section data-g="genshin-impact"><li data-code data-gone="2026-12-30T01:00+01:00"><code>MiXed</code><ul><li>50 <b>Gold</b></li><li>Ore</li></ul></li></section>
	<section data-g="zenless-zone-zero"><li data-code data-gone="2027-01-30T15:59:59Z"><code>PRIZE</code></li></section>
	<section data-g="another-game"><li data-code><code>IGNORE</code></li></section>`
	items, err := parseTooltip("", []byte(rows), now)
	if err != nil || len(items) != 2 || !items[0].ExpiresAt.Equal(now) || items[0].Game != "genshin" || items[0].Rewards != "50 Gold, Ore" || items[1].Game != "zenless" {
		t.Fatal(items, err)
	}
	table := `<table><tr data-status="active"><td>OB<button>Copy</button></td><td>Mine</td></tr><tr data-status="unverified"><td>NO</td><td>Skip</td></tr><tr data-status="expired"><td>DEAD</td><td>Old</td></tr></table>`
	items, err = parseObelisk("miner", []byte(table), now)
	if err != nil || len(items) != 2 || items[0].Code != "OB" || !items[1].Expired {
		t.Fatal(items, err)
	}
	for _, s := range Sites {
		if _, err := s.parse(s.Games[0], []byte("<html>challenge</html>"), now); err == nil {
			t.Error("accepted unknown layout", s.ID)
		}
	}
}

func TestAnnouncements(t *testing.T) {
	rss := `<rss xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>News</title>
	<item><title>Patch notes</title><description><![CDATA[<p>Code Red: Quest</p><p>Redeem code: ONE9 expires: 2027-01-01T10:00:00Z</p>]]></description><pubDate>Tue, 29 Dec 2026 10:00:00 +0000</pubDate></item>
	<item><title>Gift Code: OLDER</title><pubDate>Sun, 01 Nov 2026 10:00:00 +0000</pubDate></item>
	<item><title>Special Coupon Notice!</title><content:encoded><![CDATA[<table><tr><td>Special Coupon</td></tr><tr><td>FRESHGift</td></tr>
	<tr><td>Special Coupon Gift</td></tr><tr><td>300 gems</td></tr></table><p>Redeem until 1/2 (Sat) 2:59 PM (UTC).</p>]]></content:encoded>
	<pubDate>Tue, 29 Dec 2026 10:00:00 +0000</pubDate></item></channel></rss>`
	x, err := parseRSS("blue", []byte(rss), now)
	if err != nil || len(x) != 2 || x[0].Code != "ONE9" || x[0].ExpiresAt.Hour() != 10 || x[1].Code != "FRESHGift" || x[1].Rewards != "300 gems" || x[1].ExpiresAt.Format(time.RFC3339) != "2027-01-02T14:59:00Z" {
		t.Fatal(x, err)
	}
}

func TestFetchAndRevalidate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fail":
			w.WriteHeader(429)
		case "/long":
			fmt.Fprint(w, strings.Repeat("x", maxBody+1))
		default:
			if r.Header.Get("If-None-Match") == "v1" {
				w.WriteHeader(304)
				return
			}
			w.Header().Set("ETag", "v1")
			fmt.Fprint(w, `[{"code":"ONE","rewards":["nice"]}]`)
		}
	}))
	defer server.Close()
	c := Client{http: server.Client()}
	s := gameAPI("genshin")
	s.URL = server.URL
	r := c.Scan(t.Context(), []Site{s}, nil)[0]
	if r.Err != nil || len(r.Items) != 1 || r.Cache.ETag != "v1" {
		t.Fatal(r)
	}
	r = c.Scan(t.Context(), []Site{s}, map[string]Cache{s.ID: r.Cache})[0]
	if r.Err != nil || !r.Unchanged {
		t.Fatal(r)
	}
	for _, suffix := range []string{"/fail", "/long"} {
		s.URL = server.URL + suffix
		if c.Scan(t.Context(), []Site{s}, nil)[0].Err == nil {
			t.Error(suffix)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if c.Scan(ctx, []Site{s}, nil)[0].Err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestVerifiedCards(t *testing.T) {
	body := `<time datetime="2001-01-01T01:02:03Z">Updated</time>
	<article data-status="active">
	<button data-track="code_copy" data-track-game="nte" data-track-code="GIFT01"></button>
	<ul aria-label="Rewards"><li><span>Coin</span><span>×<!-- -->50</span></li></ul>
	<span><span>Expires:</span><span>until <time dateTime="2027-01-31T15:59:00.000Z">January 31</time></span></span></article>
	<article data-status="unverified"><button data-track="code_copy" data-track-game="genshin" data-track-code="MAYBE"></button></article>
	<article data-status="active"><button data-track="code_copy" data-track-game="another-game" data-track-code="IGNORE"></button></article>`
	x, err := parseGachaFans("", []byte(body), now)
	if err != nil || len(x) != 1 || x[0].Game != "nte" || x[0].Code != "GIFT01" || x[0].Rewards != "Coin ×50" || x[0].ExpiresAt.Format(time.RFC3339) != "2027-01-31T15:59:00Z" {
		t.Fatal(x, err)
	}
}
