package tracker

import (
	"maps"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

// A successful list check is evidence of absence only for games it covered.
// A failed request, a paused source or an item rolling off RSS never counts.
type check struct {
	items     map[string]source.Listing
	games     map[string]bool
	unchanged bool
}

// Preview returns active codes for a fresh default profile without writing
// a library, sending alerts or performing another network request.
func Preview(results []source.Result, now time.Time) []Entry {
	s := newState()
	return s.merge(results, now)
}

// Merge into the latest state so in-flight requests cannot revert user edits.
func (s *state) merge(results []source.Result, now time.Time) []Entry {
	checks := make(map[string]check)
	created := make(map[string]bool)
	for _, result := range results {
		site := result.Site
		if !s.Settings.enabled(site) {
			continue
		}
		h := s.Health[site.ID]
		h.Attempt = now
		if result.Err != nil {
			h.Error = result.Err.Error()
			s.Health[site.ID] = h
			continue
		}
		h.Success, h.Error, h.Cache = now, "", result.Cache
		c := check{unchanged: result.Unchanged}
		if !result.Unchanged {
			c = collect(result, s.Settings.Games)
			h.Count = s.observe(site, c.items, created, now)
		}
		if site.Kind != "RSS" {
			checks[site.ID] = c
		}
		s.Health[site.ID] = h
	}

	var discovered []Entry
	for id, r := range s.Records {
		if !s.Settings.Games[r.Game] {
			continue
		}
		r.checkAbsences(checks, now)
		r.reconcile(s.Settings, now)
		s.Records[id] = r
		if created[id] && r.expiry(now) == "" {
			discovered = append(discovered, r.Entry)
		}
	}
	s.LastScan = now
	return discovered
}

func collect(result source.Result, enabled map[string]bool) check {
	c := check{items: make(map[string]source.Listing, len(result.Items)), games: make(map[string]bool)}
	if len(result.Site.Games) == 1 {
		c.games[result.Site.Games[0]] = true
	}
	for _, item := range result.Items {
		if !enabled[item.Game] {
			continue
		}
		c.games[item.Game] = true
		id := idFor(item.Game, item.Code)
		if prior, ok := c.items[id]; ok {
			item = combine(prior, item)
		}
		c.items[id] = item
	}
	return c
}

func (s *state) observe(site source.Site, items map[string]source.Listing, created map[string]bool, now time.Time) int {
	count := 0
	for id, item := range items {
		r, exists := s.Records[id]
		if !exists {
			created[id] = true
			r.Entry = Entry{ID: id, Game: item.Game, Code: item.Code, Found: now}
		}
		if item.ExpiresAt.IsZero() {
			item.ExpiresAt = r.Evidence[site.ID].ExpiresAt
		}
		r.setEvidence(site.ID, evidence{Code: item.Code, Rewards: item.Rewards, Condition: item.Condition,
			Feed: site.Kind == "RSS", Expired: item.Expired, ExpiresAt: item.ExpiresAt.UTC()})
		s.Records[id] = r
		if item.Active(now) {
			count++
		}
	}
	return count
}

// A state copy shares immutable evidence with the last successful save.
// Copy a map only when this observation would actually change it.
func (r *record) setEvidence(site string, next evidence) {
	if before, ok := r.Evidence[site]; ok && before == next {
		return
	}
	if r.Evidence == nil {
		r.Evidence = make(map[string]evidence)
	} else {
		r.Evidence = maps.Clone(r.Evidence)
	}
	r.Evidence[site] = next
}

func (r *record) checkAbsences(checks map[string]check, now time.Time) {
	for site, e := range r.Evidence {
		c, ok := checks[site]
		if !ok || e.Expired || e.Removed {
			continue
		}
		if _, seen := c.items[r.ID]; seen {
			continue
		}
		switch {
		case !c.unchanged && !c.games[r.Game]:
			// A 304 for this partial page cannot confirm an earlier absence.
			e.MissingSince = time.Time{}
		case e.MissingSince.IsZero():
			if !c.unchanged {
				e.MissingSince = now
			}
		case now.Sub(e.MissingSince) >= time.Hour:
			e.Removed = true
		}
		r.setEvidence(site, e)
	}
}
