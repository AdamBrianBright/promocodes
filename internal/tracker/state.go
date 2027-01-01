// Package tracker owns the player's local library and scanning schedule.
// All timestamps are instants. Rendering in the user's time zone is a UI concern.
package tracker

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

type Settings struct {
	Games         map[string]bool `json:"games"`
	Sources       map[string]bool `json:"sources"`
	Minutes       int             `json:"minutes"`
	StartAtLogin  bool            `json:"startAtLogin"`
	CloseToTray   bool            `json:"closeToTray"`
	Notifications bool            `json:"notifications"`
	Reminders     bool            `json:"reminders"`
	CheckUpdates  bool            `json:"checkUpdates"`
	AutoUpdate    bool            `json:"autoUpdate"`
}

func Defaults() Settings {
	s := Settings{Games: map[string]bool{}, Sources: map[string]bool{}, Minutes: 60, StartAtLogin: true, CloseToTray: true, Notifications: true, Reminders: true, CheckUpdates: true}
	for _, g := range source.Games {
		s.Games[g.ID] = true
	}
	for _, site := range source.Sites {
		s.Sources[site.ID] = !site.Optional
	}
	return s
}

func (s Settings) Validate() error {
	if s.Minutes < 15 || s.Minutes > 1440 {
		return errors.New("choose an interval from 15 to 1440 minutes")
	}
	for _, g := range source.Games {
		if _, ok := s.Games[g.ID]; !ok {
			return fmt.Errorf("missing game %s", g.Name)
		}
	}
	for _, site := range source.Sites {
		if _, ok := s.Sources[site.ID]; !ok {
			return fmt.Errorf("missing source %s", site.Name)
		}
	}
	return nil
}

func (s Settings) clone() Settings {
	s.Games = maps.Clone(s.Games)
	s.Sources = maps.Clone(s.Sources)
	return s
}

func (s Settings) enabled(site source.Site) bool {
	return s.Sources[site.ID] && site.Enabled(s.Games)
}

func (s Settings) sameScope(other Settings) bool {
	return maps.Equal(s.Games, other.Games) && maps.Equal(s.Sources, other.Sources)
}

func (s Settings) scopeChanged(site source.Site, other Settings) bool {
	if s.Sources[site.ID] != other.Sources[site.ID] {
		return true
	}
	for _, game := range site.Games {
		if s.Games[game] != other.Games[game] {
			return true
		}
	}
	return false
}

type Health struct {
	Attempt time.Time    `json:"attempt"`
	Success time.Time    `json:"success,omitzero"`
	Cache   source.Cache `json:"cache,omitzero"`
	Error   string       `json:"error,omitempty"`
	Count   int          `json:"count"`
}

type Entry struct {
	Found     time.Time `json:"found"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	UsedAt    time.Time `json:"usedAt,omitzero"`
	ID        string    `json:"id"`
	Game      string    `json:"game"`
	Code      string    `json:"code"`
	Rewards   string    `json:"rewards"`
	Expired   string    `json:"expired,omitempty"`
	Sources   []string  `json:"sources"`
}

type evidence struct {
	ExpiresAt    time.Time `json:"expiresAt,omitzero"`
	MissingSince time.Time `json:"missingSince,omitzero"`
	Code         string    `json:"code,omitempty"`
	Rewards      string    `json:"rewards,omitempty"`
	Condition    string    `json:"condition,omitempty"`
	Feed         bool      `json:"feed,omitempty"`
	Expired      bool      `json:"expired,omitempty"`
	Removed      bool      `json:"removed,omitempty"`
}

type record struct {
	RemindedFor time.Time           `json:"remindedFor,omitzero"`
	Evidence    map[string]evidence `json:"evidence"`
	Entry
}

func idFor(game, code string) string { return game + ":" + strings.ToUpper(code) }

func (r record) expiry(now time.Time) string {
	if !r.ExpiresAt.IsZero() && !now.Before(r.ExpiresAt) {
		return "Deadline passed"
	}
	return r.Expired
}

type state struct {
	LastScan time.Time         `json:"lastScan,omitzero"`
	Records  map[string]record `json:"records"`
	Health   map[string]Health `json:"health"`
	Settings Settings          `json:"settings"`
	Version  int               `json:"version"`
}

func newState() state {
	return state{Version: 1, Settings: Defaults(), Records: map[string]record{}, Health: map[string]Health{}}
}

func (s state) copy() state {
	s.Records = maps.Clone(s.Records)
	s.Health = maps.Clone(s.Health)
	return s
}
