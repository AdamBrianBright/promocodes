package tracker

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

// A scan merges into the latest state, including edits made while requests
// were in flight. Per-source evidence prevents a missing secondary listing
// from hiding a code that another list still carries.
func (s *state) merge(results []source.Result, now time.Time) []Entry {
	for _, r := range s.Records {
		r.Evidence = maps.Clone(r.Evidence)
		s.Records[r.ID] = r
	}
	created := map[string]bool{}
	preferred := map[string]bool{}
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
		seen := map[string]bool{}
		games := map[string]bool{}
		if !result.Unchanged {
			h.Count = 0
			for _, x := range result.Items {
				if !s.Settings.Games[x.Game] {
					continue
				}
				id := idFor(x.Game, x.Code)
				if seen[id] {
					continue
				}
				seen[id], games[x.Game] = true, true
				if _, ok := s.Records[id]; !ok {
					created[id] = true
				}
				s.observe(site, x, now, !preferred[id] && !x.Expired)
				if !x.Expired {
					if x.Rewards != "" {
						preferred[id] = true
					}
					if x.ExpiresAt.IsZero() || x.ExpiresAt.After(now) {
						h.Count++
					}
				}
			}
		}
		s.Health[site.ID] = h
		if site.Kind == "RSS" {
			continue
		}
		for id, r := range s.Records {
			e, known := r.Evidence[site.ID]
			if !known || seen[id] || e.Expired || e.Removed || !s.Settings.Games[r.Game] {
				continue
			}
			// A missing section of a multi-game page may reflect a layout change.
			if !result.Unchanged && len(site.Games) > 1 && !games[r.Game] {
				continue
			}
			if e.MissingSince.IsZero() {
				if result.Unchanged {
					continue
				}
				e.MissingSince = now
			} else if now.Sub(e.MissingSince) >= time.Hour {
				e.Removed = true
			}
			r.Evidence[site.ID] = e
		}
	}
	s.LastScan = now
	var discovered []Entry
	for id := range created {
		r := s.Records[id]
		if r.UsedAt.IsZero() && r.expiry(now) == "" {
			discovered = append(discovered, r.Entry)
		}
	}
	return discovered
}

type Alert struct {
	Title string
	Body  string
}

func makeAlert(entries []Entry, reminder bool) Alert {
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.ExpiresAt.IsZero() != b.ExpiresAt.IsZero() {
			if a.ExpiresAt.IsZero() {
				return 1
			}
			return -1
		}
		if c := a.ExpiresAt.Compare(b.ExpiresAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	first := entries[0]
	game := source.GameName(first.Game)
	title := "New code for " + game
	if reminder {
		title = game + " code expires soon"
	}
	body := first.Code
	if len(entries) > 1 {
		title = fmt.Sprintf("%d new codes", len(entries))
		if reminder {
			title = fmt.Sprintf("%d codes expire soon", len(entries))
		}
		body = game + " · " + body
	}
	if !first.ExpiresAt.IsZero() {
		body += " · Expires " + first.ExpiresAt.Local().Format("Jan 2, 15:04 MST")
	} else if len(entries) == 1 {
		body += " · Expiry unknown"
	}
	if len(entries) > 1 {
		body += fmt.Sprintf(" · +%d more", len(entries)-1)
	}
	return Alert{Title: title, Body: body}
}

// Record reminder decisions in the same transaction as the scan. Discoveries
// already inside the warning window should generate only one notification.
func (s *state) alerts(now time.Time, discovered []Entry) []Alert {
	if !s.Settings.Notifications {
		return nil
	}
	var alerts []Alert
	if len(discovered) > 0 {
		alerts = append(alerts, makeAlert(discovered, false))
	}
	if !s.Settings.Reminders {
		return alerts
	}
	var due []Entry
	for id, r := range s.Records {
		if !s.Settings.Games[r.Game] || !r.UsedAt.IsZero() || r.ExpiresAt.IsZero() || r.ExpiresAt.Sub(now) > 24*time.Hour ||
			r.RemindedFor.Equal(r.ExpiresAt) || r.expiry(now) != "" {
			continue
		}
		r.RemindedFor = r.ExpiresAt
		s.Records[id] = r
		if !slices.ContainsFunc(discovered, func(d Entry) bool { return d.ID == id }) {
			due = append(due, r.Entry)
		}
	}
	if len(due) > 0 {
		alerts = append(alerts, makeAlert(due, true))
	}
	return alerts
}
