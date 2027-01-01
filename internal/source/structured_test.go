package source

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGachaFeed(t *testing.T) {
	site := gachaFeed("starrail", "hsr")
	page := func(rows string) []byte {
		return []byte(`<script type="application/json">[{"code":"OUTSIDE"}]</script>
		<section data-codes="another"><script type="application/json">[]</script></section>
		<section data-codes="hsr"><script type="application/json">` + rows + `</script></section>`)
	}
	items, err := site.parse("starrail", page(`[
		{"game":"hsr","status":"active","code":"MiXed42","rewards":"Jade ×50","expiresAt":"2027-01-03T08:00:00+08:00"},
		{"game":"hsr","status":"active","code":"NOEND","lastSeenAt":"2026-01-01T10:00:00Z"},
		{"game":"hsr","status":"expired","code":"PREVIOUS","expiresAt":"2026-12-01T00:00:00.000Z"}
	]`), now)
	require.NoError(t, err)
	require.Len(t, items, 3)
	assert.Equal(t, "starrail", items[0].Game)
	assert.Equal(t, "MiXed42", items[0].Code)
	assert.Equal(t, "Jade ×50", items[0].Rewards)
	assert.Equal(t, time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC), items[0].ExpiresAt.UTC())
	assert.Zero(t, items[1].ExpiresAt)
	assert.True(t, items[2].Expired)
	assert.NotZero(t, items[2].ExpiresAt)
	items, err = site.parse("starrail", page("[]"), now)
	require.NoError(t, err)
	assert.Empty(t, items)
	for _, bad := range []string{
		"null", "{", "[{}]",
		`[{"game":"zzz","status":"active","code":"CROSS"}]`,
		`[{"game":"hsr","status":"pending","code":"UNSURE"}]`,
		`[{"game":"hsr","status":"active","code":"NOT A CODE"}]`,
		`[{"game":"hsr","status":"active","code":"BAD","expiresAt":"tomorrow"}]`,
	} {
		_, err = site.parse("starrail", page(bad), now)
		require.ErrorIs(t, err, errLayout, bad)
	}
}

func TestHoYoCodes(t *testing.T) {
	site := hoyoCodes("zenless", "nap")
	items, err := site.parse("zenless", []byte(`{"codes":[{"game":"nap","code":"AB12","status":"OK","rewards":"Polychrome*60;Denny*10,000"}]}`), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{{Game: "zenless", Code: "AB12", Rewards: "Polychrome ×60, Denny ×10,000"}}, items)
	for _, data := range []string{
		`{}`, `{"codes":null}`, `{"codes":[{"game":"genshin","code":"OTHER","status":"OK"}]}`,
		`{"codes":[{"game":"nap","code":"PENDING","status":"unchecked"}]}`,
	} {
		_, err = site.parse("zenless", []byte(data), now)
		require.ErrorIs(t, err, errLayout)
	}
}

func TestMafi(t *testing.T) {
	site := mafi("silver", "silver-palace")
	page := func(card string) []byte {
		return []byte(`<ol id="list" class="tickets gc-list"><li>` + card + `</li></ol>
			<ol class="gc-list review"><li><article data-code="REVIEW"></article></li></ol>`)
	}
	items, err := site.parse("silver", page(`<article data-game="silver-palace" data-code="Silver123">
		<span class="chip txt" title="Coins&nbsp;×100">×100</span><span class="chip" title="Ore ×5"></span>
		<span title="Added yesterday">Added yesterday</span></article>`), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{{Game: "silver", Code: "Silver123", Rewards: "Coins ×100, Ore ×5"}}, items)
	for _, card := range []string{
		"", `<article data-code="OTHER" data-game="genshin"></article>`,
		`<article class="is-review" data-game="silver-palace" data-code="PENDING"></article>`,
	} {
		_, err = site.parse("silver", page(card), now)
		require.ErrorIs(t, err, errLayout)
	}
}
