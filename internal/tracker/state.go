// Package tracker owns the player's local library and scanning schedule.
// All timestamps are instants. Rendering in the user's time zone is a UI concern.
package tracker

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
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
}

func Defaults() Settings {
	s := Settings{Games: map[string]bool{}, Sources: map[string]bool{}, Minutes: 60, StartAtLogin: true, CloseToTray: true, Notifications: true, Reminders: true}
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

type Health struct {
	Attempt time.Time    `json:"attempt"`
	Success time.Time    `json:"success,omitzero"`
	Count   int          `json:"count"`
	Error   string       `json:"error,omitempty"`
	Cache   source.Cache `json:"cache,omitzero"`
}

type Entry struct {
	ID        string    `json:"id"`
	Game      string    `json:"game"`
	Code      string    `json:"code"`
	Rewards   string    `json:"rewards"`
	Found     time.Time `json:"found"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	UsedAt    time.Time `json:"usedAt,omitzero"`
	Sources   []string  `json:"sources"`
	Expired   string    `json:"expired,omitempty"`
}

type evidence struct {
	Feed         bool      `json:"feed,omitempty"`
	Expired      bool      `json:"expired,omitempty"`
	MissingSince time.Time `json:"missingSince,omitzero"`
	Removed      bool      `json:"removed,omitempty"`
}

type record struct {
	Entry
	Evidence    map[string]evidence `json:"evidence"`
	RemindedFor time.Time           `json:"remindedFor,omitzero"`
}

func idFor(game, code string) string { return game + ":" + strings.ToUpper(code) }

func (r record) expiry(now time.Time) string {
	if !r.ExpiresAt.IsZero() && !now.Before(r.ExpiresAt) {
		return "Deadline passed"
	}
	var expired, removed bool
	for _, e := range r.Evidence {
		switch {
		case e.Expired:
			expired = true
		case e.Removed:
			removed = true
		case !e.Feed:
			return ""
		}
	}
	if expired {
		return "Reported expired"
	}
	if removed {
		return "No longer listed"
	}
	return ""
}

type state struct {
	Version  int               `json:"version"`
	Settings Settings          `json:"settings"`
	Records  map[string]record `json:"records"`
	Health   map[string]Health `json:"health"`
	LastScan time.Time         `json:"lastScan,omitzero"`
}

func load(path string) (state, bool, error) {
	s := state{Settings: Defaults(), Records: map[string]record{}, Health: map[string]Health{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.Version = 1
		return s, true, nil
	}
	if err != nil {
		return state{}, false, err
	}
	if err = json.Unmarshal(data, &s); err != nil {
		return state{}, false, fmt.Errorf("read saved data: %w", err)
	}
	if s.Version != 1 || s.Health == nil || s.Records == nil {
		return state{}, false, errors.New("unsupported or incomplete saved data")
	}
	for id, r := range s.Records {
		if r.ID != id || idFor(r.Game, r.Code) != id || len(r.Evidence) == 0 {
			return state{}, false, errors.New("invalid saved code")
		}
	}
	return s, false, s.Settings.Validate()
}

// Replace the file only after the new state has been written and synced.
// Callers install their in-memory changes only after this succeeds.
func save(path string, s state) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".promocodes-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (s state) copy() state {
	s.Records = maps.Clone(s.Records)
	s.Health = maps.Clone(s.Health)
	return s
}

func (s *state) observe(site source.Site, x source.Listing, now time.Time, preferred bool) string {
	id := idFor(x.Game, x.Code)
	r, exists := s.Records[id]
	if !exists {
		r.Entry = Entry{ID: id, Game: x.Game, Code: x.Code, Found: now}
		r.Evidence = map[string]evidence{}
	}
	if !slices.Contains(r.Sources, site.ID) {
		r.Sources = append(slices.Clone(r.Sources), site.ID)
	}
	if r.Rewards == "" || (preferred && x.Rewards != "") {
		r.Rewards = x.Rewards
	}
	if !x.ExpiresAt.IsZero() {
		r.ExpiresAt = x.ExpiresAt.UTC()
	}
	r.Evidence[site.ID] = evidence{Feed: site.Kind == "RSS", Expired: x.Expired}
	s.Records[id] = r
	return id
}
