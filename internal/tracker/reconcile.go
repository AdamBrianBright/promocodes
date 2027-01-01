package tracker

import (
	"strings"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

// A code's source order depends only on the catalog, including after reload.
// Rebuild it on first sight of a source, never on a routine cache hit.
func (r *record) indexSources() {
	r.Sources = make([]string, 0, len(r.Evidence))
	for _, site := range source.Sites {
		if _, ok := r.Evidence[site.ID]; ok {
			r.Sources = append(r.Sources, site.ID)
		}
	}
}

func earlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

// A dated expiry beats an undated guide. Prefer the earliest active deadline,
// allowing a genuine extension but never reviving a code for rounding noise.
func (r *record) reconcile(settings Settings, now time.Time) {
	if len(r.Sources) != len(r.Evidence) {
		r.indexSources()
	}
	var deadline, expiredAt time.Time
	var listed, expired, removed, enabled bool
	for _, id := range r.Sources {
		if !settings.Sources[id] {
			continue
		}
		enabled = true
		e := r.Evidence[id]
		switch {
		case e.Removed:
			removed = true
		case e.Expired:
			expired = true
			if !e.ExpiresAt.After(now) && e.ExpiresAt.After(expiredAt) {
				expiredAt = e.ExpiresAt
			}
		default:
			listed = listed || !e.Feed
			deadline = earlier(deadline, e.ExpiresAt)
		}
	}
	if !enabled {
		return
	}
	r.Expired = ""
	switch {
	case !listed && expired:
		r.Expired = "Reported expired"
	case !listed && removed:
		r.Expired = "No longer listed"
	}
	if deadline.IsZero() || deadline.Sub(expiredAt).Abs() < time.Minute {
		deadline = earlier(deadline, expiredAt)
	}
	if !deadline.IsZero() || r.Expired == "" {
		r.ExpiresAt = deadline
	}
	r.updateDetails(settings, r.expiry(now) != "")
}

func (r *record) updateDetails(settings Settings, archived bool) {
	var best source.Listing
	for _, id := range r.Sources {
		e := r.Evidence[id]
		if !settings.Sources[id] || e.Removed || e.Expired && !archived {
			continue
		}
		if best.Code == "" || mixed(e.Code) && !mixed(best.Code) {
			best.Code = e.Code
		}
		if rewardScore(e.Rewards) > rewardScore(best.Rewards) {
			best.Rewards = e.Rewards
		}
		if best.Condition == "" {
			best.Condition = e.Condition
		}
	}
	if best.Code != "" {
		r.Code = best.Code
	}
	if description := best.Description(); description != "" {
		r.Rewards = description
	}
}

// Combine duplicate rows before counting them. When both refer to the same
// status, break ties lexically so reordering a page cannot change the result.
func combine(a, b source.Listing) source.Listing {
	if a.Expired != b.Expired {
		if a.Expired {
			return b
		}
		return a
	}
	a.ExpiresAt = earlier(a.ExpiresAt, b.ExpiresAt)
	sa, sb := rewardScore(a.Rewards), rewardScore(b.Rewards)
	if sb > sa || sb == sa && b.Rewards < a.Rewards {
		a.Rewards = b.Rewards
	}
	ma, mb := mixed(a.Code), mixed(b.Code)
	if mb && !ma || ma == mb && b.Code < a.Code {
		a.Code = b.Code
	}
	if a.Condition == "" || b.Condition != "" && b.Condition < a.Condition {
		a.Condition = b.Condition
	}
	return a
}

// Keep one description intact. Prefer more explicit quantities without
// summing rewards reported by different publishers.
func rewardScore(text string) int {
	if text == "" {
		return 0
	}
	score := 1
	for word := range strings.FieldsSeq(text) {
		if strings.ContainsAny(word, "0123456789") {
			score++
		}
	}
	return score
}

func mixed(code string) bool {
	return strings.ContainsAny(code, "abcdefghijklmnopqrstuvwxyz") && strings.ContainsAny(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
}
