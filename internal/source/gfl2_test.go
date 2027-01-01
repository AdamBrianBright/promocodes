package source

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGFL2ServerLists(t *testing.T) {
	site := Site{Games: []string{"gfl2"}, parse: parseGFL2}
	const page = `<script type="application/json" id="__NUXT_DATA__">[
        ["ShallowReactive",1],{"promocodes":2},{"promocodes":3,"preferred_server":7},[4,8,12],
        {"promo":5,"until":6,"server":7},"FoRAll",0,"darkwinter",
        {"promo":9,"until":10,"server":11},"SECOND",1798761600,"haoplay",
        {"promo":13,"until":14,"server":15},"OLD",1705156800,"all",
        {"promo":17,"until":6,"server":7},"OTHER"
    ]</script>`
	items, err := site.Parse([]byte(page), now)
	require.NoError(t, err)
	assert.Equal(t, []Listing{
		{Game: "gfl2", Code: "FoRAll", Condition: "Darkwinter server only"},
		{Game: "gfl2", Code: "SECOND", Condition: "Haoplay server only", ExpiresAt: time.Unix(1798761600, 0).UTC()},
		{Game: "gfl2", Code: "OLD", Expired: true, ExpiresAt: time.Unix(1705156800, 0).UTC()},
	}, items)
	for _, pair := range [][2]string{
		{"[4,8,12]", "[-1]"}, {"[4,8,12]", "[999]"}, {"[4,8,12]", "null"},
		{"haoplay", "unknown"}, {"OLD", "invalid code"}, {"1798761600", "null"}, {"1798761600", "1798761600000"},
		{"preferred_server", "wrong_field"}, {"__NUXT_DATA__", "other"},
	} {
		_, err = site.Parse([]byte(strings.Replace(page, pair[0], pair[1], 1)), now)
		require.ErrorIs(t, err, errLayout, pair[1])
	}
}
