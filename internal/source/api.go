package source

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	errLayout = errors.New("could not recognize the code list")
	token     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,79}$`)
)

func validCode(s string) bool {
	return token.MatchString(s) && strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 512 {
		r := []rune(s)
		if len(r) > 512 {
			return string(r[:511]) + "…"
		}
	}
	return s
}

type apiEntry struct {
	ExpiresAt time.Time `json:"expiresAt"`
	Code      string    `json:"code"`
	Rewards   []string  `json:"rewards"`
}

func parseAPI(game string, body []byte, _ time.Time) ([]Listing, error) {
	var list struct{ Active, Inactive []apiEntry }
	var err error
	if game == "hi3" {
		err = json.Unmarshal(body, &list)
	} else {
		err = json.Unmarshal(body, &list.Active)
	}
	if err != nil || list.Active == nil {
		return nil, errLayout
	}
	var items []Listing
	for i, group := range [][]apiEntry{list.Active, list.Inactive} {
		for _, x := range group {
			code := strings.TrimSpace(x.Code)
			if !validCode(code) {
				return nil, errLayout
			}
			var rewards []string
			for _, reward := range x.Rewards {
				if !strings.HasPrefix(reward, "Unknown reward (") {
					rewards = append(rewards, reward)
				}
			}
			items = append(items, Listing{Game: game, Code: code, Rewards: clean(strings.Join(rewards, ", ")), ExpiresAt: x.ExpiresAt, Expired: i == 1})
		}
	}
	return items, nil
}
