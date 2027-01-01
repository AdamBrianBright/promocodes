package tracker

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"
)

func load(path string) (state, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return newState(), true, nil
	}
	if err != nil {
		return state{}, false, err
	}
	// Older libraries predate the two update settings. Check for new
	// versions, but never opt an existing installation into auto-restart.
	s := state{Settings: Settings{CheckUpdates: true}}
	if err = json.Unmarshal(data, &s); err != nil {
		return state{}, false, fmt.Errorf("read saved data: %w", err)
	}
	if s.Version != 1 || s.Health == nil || s.Records == nil || s.Settings.Games == nil || s.Settings.Sources == nil {
		return state{}, false, errors.New("unsupported or incomplete saved data")
	}
	// Apply the defaults for new catalog entries without resetting opt-outs.
	p := Defaults()
	maps.Copy(p.Games, s.Settings.Games)
	maps.Copy(p.Sources, s.Settings.Sources)
	s.Settings.Games, s.Settings.Sources = p.Games, p.Sources
	now := time.Now()
	legacy := Settings{Sources: make(map[string]bool, len(p.Sources))}
	for id := range p.Sources {
		legacy.Sources[id] = true
	}
	for id, r := range s.Records {
		if r.ID != id || idFor(r.Game, r.Code) != id || len(r.Evidence) == 0 {
			return state{}, false, errors.New("invalid saved code")
		}
		// Before per-source spellings, only the library entry kept the case.
		var upgraded bool
		for site, e := range r.Evidence {
			if e.Code == "" {
				e.Code = r.Code
				r.Evidence[site] = e
				upgraded = true
			} else if idFor(r.Game, e.Code) != id {
				return state{}, false, errors.New("saved source code does not match the library entry")
			}
		}
		r.indexSources()
		if upgraded {
			// Old libraries computed the archive reason from all the evidence.
			// Preserve it even if every source for this code has since been paused.
			r.reconcile(legacy, now)
		}
		r.reconcile(s.Settings, now)
		s.Records[id] = r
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
	defer func() { _ = os.Remove(f.Name()) }()
	err = json.NewEncoder(f).Encode(s)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
