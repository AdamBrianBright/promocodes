// Package source reads public code lists. The catalog is deliberately fixed:
// a webview request can enable a source but cannot supply an arbitrary URL.
package source

import (
	"slices"
	"time"
)

type Game struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var Games = []Game{
	{"hi3", "Honkai Impact 3rd"},
	{"starrail", "Honkai: Star Rail"},
	{"genshin", "Genshin Impact"},
	{"zenless", "Zenless Zone Zero"},
	{"endfield", "Arknights: Endfield"},
	{"nte", "Neverness to Everness"},
	{"gfl2", "Girls' Frontline 2: Exilium"},
	{"silver", "Silver Palace"},
	{"wuwa", "Wuthering Waves"},
	{"blue", "Blue Archive"},
	{"reverse", "Reverse: 1999"},
	{"miner", "Idle Obelisk Miner"},
}

func GameName(id string) string {
	for _, g := range Games {
		if g.ID == id {
			return g.Name
		}
	}
	return ""
}

type Site struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Kind     string   `json:"kind"`
	Games    []string `json:"games"`
	Optional bool     `json:"optional,omitempty"`
	parse    func(game string, body []byte, now time.Time) ([]Listing, error)
}

func (s Site) Enabled(games map[string]bool) bool {
	return slices.ContainsFunc(s.Games, func(id string) bool { return games[id] })
}

func gameAPI(id string) Site {
	return Site{ID: "ennead-" + id, Name: "Open Gacha Codes", Kind: "API",
		URL: "https://api.ennead.cc/codes/" + id, Games: []string{id}, parse: parseAPI}
}

func beebom(id, slug string) Site {
	return Site{ID: "beebom-" + id, Name: "Beebom", Kind: "Website",
		URL: "https://beebom.com/" + slug + "-codes/", Games: []string{id}, parse: parseGuide,
		Optional: id != "endfield"}
}

func steam(id, app string) Site {
	return Site{ID: "steam-" + id, Name: "Steam News", Kind: "RSS",
		URL:   "https://store.steampowered.com/feeds/news/app/" + app + "/?l=english",
		Games: []string{id}, parse: parseRSS}
}

// The order also determines which reward text to use when sources overlap.
var Sites = []Site{
	{ID: "tooltip", Name: "Tooltip.GG", URL: "https://tooltip.gg/gacha-games/codes/",
		Kind: "Website", Games: []string{"genshin", "starrail", "zenless", "wuwa", "silver"}, parse: parseTooltip},
	{ID: "gachafans", Name: "GachaFans", URL: "https://gachafans.com/codes",
		Kind: "Website", Games: []string{"genshin", "starrail", "zenless", "endfield", "nte", "wuwa", "silver"}, parse: parseGachaFans},
	{ID: "ennead-hi3", Name: "Ennead", URL: "https://api.ennead.cc/mihoyo/honkai/codes",
		Kind: "API", Games: []string{"hi3"}, parse: parseAPI},
	gameAPI("starrail"), gameAPI("genshin"), gameAPI("zenless"), gameAPI("endfield"),
	gameAPI("nte"), gameAPI("wuwa"),
	{ID: "obelisk", Name: "Obelisk Guide", URL: "https://obeliskguide.com/codes",
		Kind: "Website", Games: []string{"miner"}, parse: parseObelisk},
	{ID: "tactics", Name: "Pocket Tactics", URL: "https://www.pockettactics.com/reverse-1999/codes",
		Kind: "Website", Games: []string{"reverse"}, parse: parseGuide},
	{ID: "gamer", Name: "Pocket Gamer", URL: "https://www.pocketgamer.com/gfl2-exilium/codes/",
		Kind: "Website", Games: []string{"gfl2"}, parse: parseGuide},
	beebom("endfield", "arknights-endfield"), beebom("nte", "neverness-to-everness"),
	beebom("silver", "silver-palace"), beebom("blue", "blue-archive"), beebom("miner", "idle-obelisk-miner"),
	{ID: "bluearchive", Name: "BlueArchive.gg", URL: "https://bluearchive.gg/feed/",
		Kind: "RSS", Games: []string{"blue"}, parse: parseRSS},
	steam("hi3", "1671200"), steam("wuwa", "3513350"), steam("blue", "3557620"),
	steam("gfl2", "3308670"), steam("reverse", "3092660"),
}

type Listing struct {
	Game      string
	Code      string
	Rewards   string
	ExpiresAt time.Time
	Expired   bool
}
