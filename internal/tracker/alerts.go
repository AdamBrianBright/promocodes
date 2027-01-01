package tracker

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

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
	newCodes := make(map[string]bool, len(discovered))
	for _, entry := range discovered {
		newCodes[entry.ID] = true
	}
	var due []Entry
	for id, r := range s.Records {
		if !s.Settings.Games[r.Game] || !r.UsedAt.IsZero() || r.ExpiresAt.IsZero() || r.ExpiresAt.Sub(now) > 24*time.Hour ||
			r.RemindedFor.Sub(r.ExpiresAt).Abs() < time.Minute || r.expiry(now) != "" {
			continue
		}
		r.RemindedFor = r.ExpiresAt
		s.Records[id] = r
		if !newCodes[id] {
			due = append(due, r.Entry)
		}
	}
	if len(due) > 0 {
		alerts = append(alerts, makeAlert(due, true))
	}
	return alerts
}
