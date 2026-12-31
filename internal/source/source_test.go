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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	require.Len(t, Games, 12)
	for _, s := range Sites {
		assert.NotEmpty(t, s.ID)
		assert.NotContains(t, seen, s.ID, "duplicate source ID")
		assert.True(t, strings.HasPrefix(s.URL, "https://"), s.URL)
		assert.NotNil(t, s.parse, s.ID)
		assert.NotEmpty(t, s.Games, s.ID)
		seen[s.ID] = true
		for _, id := range s.Games {
			assert.NotEmpty(t, GameName(id), id)
		}
	}
	for _, g := range Games {
		covered := slices.ContainsFunc(Sites, func(s Site) bool { return !s.Optional && s.Enabled(map[string]bool{g.ID: true}) })
		assert.Truef(t, covered, "no default source for %s", g.Name)
	}
}

func TestAPI(t *testing.T) {
	x, err := parseAPI("hi3", []byte(`{"active":[{"code":" RealOne ","rewards":["Gold","Unknown reward (123) x1"]}],"inactive":[{"code":"PAST"}]}`), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{
		{Game: "hi3", Code: "RealOne", Rewards: "Gold"},
		{Game: "hi3", Code: "PAST", Expired: true},
	}, x)
	x, err = parseAPI("nte", []byte("[]"), now)
	require.NoError(t, err)
	assert.Empty(t, x)
	for _, data := range []string{"null", "[{}]", "[{\"code\":\"<script>\"}]", "{}", "bad"} {
		_, err := parseAPI("nte", []byte(data), now)
		assert.ErrorIs(t, err, errLayout, data)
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
		t.Run(test.game+"/"+test.code, func(t *testing.T) {
			items, err := parseGuide(test.game, []byte(markup), now)
			require.NoError(t, err)
			assert.Equal(t, []Listing{
				{Game: test.game, Code: test.code, Rewards: test.reward},
				{Game: test.game, Code: "OLDCODE", Expired: true},
			}, items)
		})
	}
}

func TestStructuredPages(t *testing.T) {
	rows := `<section data-g="genshin-impact"><li data-code data-gone="2026-12-30T01:00+01:00"><code>MiXed</code><ul><li>50 <b>Gold</b></li><li>Ore</li></ul></li></section>
	<section data-g="zenless-zone-zero"><li data-code data-gone="2027-01-30T15:59:59Z"><code>PRIZE</code></li></section>
	<section data-g="another-game"><li data-code><code>IGNORE</code></li></section>`
	items, err := parseTooltip("", []byte(rows), now)
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, now, items[0].ExpiresAt.UTC())
	assert.Equal(t, "genshin", items[0].Game)
	assert.Equal(t, "MiXed", items[0].Code)
	assert.Equal(t, "50 Gold, Ore", items[0].Rewards)
	assert.Equal(t, "zenless", items[1].Game)
	assert.Equal(t, "2027-01-30T15:59:59Z", items[1].ExpiresAt.Format(time.RFC3339))
	table := `<table><tr data-status="active"><td>OB<button>Copy</button></td><td>Mine</td></tr><tr data-status="unverified"><td>NO</td><td>Skip</td></tr><tr data-status="expired"><td>DEAD</td><td>Old</td></tr></table>`
	items, err = parseObelisk("miner", []byte(table), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{
		{Game: "miner", Code: "OB", Rewards: "Mine"},
		{Game: "miner", Code: "DEAD", Rewards: "Old", Expired: true},
	}, items)
	for _, s := range Sites {
		_, err := s.parse(s.Games[0], []byte("<html>challenge</html>"), now)
		assert.ErrorIs(t, err, errLayout, s.ID)
	}
}

func TestGFL2InlineArchive(t *testing.T) {
	body := `<h2>Active Girls Frontline 2 Exilium codes</h2>
	<ul><li>LIVE50 - rewards</li></ul>
	<p><h3>Expired</h3>
	OLD01 I OLD02 | OLD03 | ???AMBIGUOUS | TWO WORDS</p>
	<p>How to redeem</p>`
	x, err := parseGuide("gfl2", []byte(body), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{
		{Game: "gfl2", Code: "LIVE50"},
		{Game: "gfl2", Code: "OLD01", Expired: true},
		{Game: "gfl2", Code: "OLD02", Expired: true},
		{Game: "gfl2", Code: "OLD03", Expired: true},
	}, x)
}

func TestAnnouncements(t *testing.T) {
	rss := `<rss xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>News</title>
	<item><title>Patch notes</title><description><![CDATA[<p>Code Red: Quest</p><p>Redeem code: ONE9 expires: 2027-01-01T10:00:00Z</p>]]></description><pubDate>Tue, 29 Dec 2026 10:00:00 +0000</pubDate></item>
	<item><title>Gift Code: OLDER</title><pubDate>Sun, 01 Nov 2026 10:00:00 +0000</pubDate></item>
	<item><title>Special Coupon Notice!</title><content:encoded><![CDATA[<table><tr><td>Special Coupon</td></tr><tr><td>FRESHGift</td></tr>
	<tr><td>Special Coupon Gift</td></tr><tr><td>300 gems</td></tr></table><p>Redeem until 1/2 (Sat) 2:59 PM (UTC).</p>]]></content:encoded>
	<pubDate>Tue, 29 Dec 2026 10:00:00 +0000</pubDate></item></channel></rss>`
	x, err := parseRSS("blue", []byte(rss), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{
		{Game: "blue", Code: "ONE9", ExpiresAt: time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)},
		{Game: "blue", Code: "FRESHGift", Rewards: "300 gems", ExpiresAt: time.Date(2027, 1, 2, 14, 59, 0, 0, time.UTC)},
	}, x)
}

func TestFetchAndRevalidate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/other":
			http.Redirect(w, r, "https://other.invalid/", http.StatusFound)
		case "/plain":
			http.Redirect(w, r, "http://"+r.Host+"/", http.StatusFound)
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
	c := NewClient()
	c.http.Transport = server.Client().Transport
	s := gameAPI("genshin")
	s.URL = server.URL + "/same"
	r := c.Scan(t.Context(), []Site{s}, nil)[0]
	require.NoError(t, r.Err)
	assert.Equal(t, []Listing{{Game: "genshin", Code: "ONE", Rewards: "nice"}}, r.Items)
	require.Equal(t, "v1", r.Cache.ETag)
	r = c.Scan(t.Context(), []Site{s}, map[string]Cache{s.ID: r.Cache})[0]
	require.NoError(t, r.Err)
	assert.True(t, r.Unchanged)
	assert.Equal(t, "v1", r.Cache.ETag)
	for _, test := range []struct{ path, want string }{
		{"/fail", "HTTP 429"},
		{"/long", "2 MiB limit"},
		{"/other", "unexpected source redirect"},
		{"/plain", "unexpected source redirect"},
	} {
		s.URL = server.URL + test.path
		assert.ErrorContains(t, c.Scan(t.Context(), []Site{s}, nil)[0].Err, test.want, test.path)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, c.Scan(ctx, []Site{s}, nil)[0].Err, context.Canceled)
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
	require.NoError(t, err)
	assert.Equal(t, []Listing{{
		Game: "nte", Code: "GIFT01", Rewards: "Coin ×50",
		ExpiresAt: time.Date(2027, 1, 31, 15, 59, 0, 0, time.UTC),
	}}, x)
}
