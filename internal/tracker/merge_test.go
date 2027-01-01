package tracker

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

func TestPreviewUsesDefaultSources(t *testing.T) {
	results := []source.Result{
		batch(other, promo), batch(api, promo),
		batch(site("gamer-miner"), source.Listing{Game: "miner", Code: "EXTRA"}),
	}
	codes := Preview(results, now)
	require.Len(t, codes, 1)
	assert.Equal(t, promo.Code, codes[0].Code)
	assert.Equal(t, []string{other.ID, api.ID}, codes[0].Sources)
}

func TestMergeOrderDoesNotChangeCodeOrDetails(t *testing.T) {
	old, active, detail, guide := promo, promo, promo, promo
	old.Expired, old.ExpiresAt, old.Rewards = true, now.Add(-time.Hour), "100 outdated gems"
	active.Code, active.Rewards, active.ExpiresAt = "REALCASE", "", now.Add(time.Hour)
	detail.Rewards = "50 gems, 3 tickets"
	guide.Code, guide.Rewards = "REALCASE", "Free rewards"
	rows := []source.Listing{old, active, detail}
	results := []source.Result{batch(api, rows...), batch(other, guide)}
	var first state
	for i := range 4 {
		s := newState()
		found := s.merge(results, now)
		require.Len(t, found, 1)
		assert.Equal(t, detail.Code, found[0].Code)
		assert.Equal(t, detail.Rewards, found[0].Rewards)
		assert.Equal(t, active.ExpiresAt, found[0].ExpiresAt)
		assert.Equal(t, []string{other.ID, api.ID}, found[0].Sources)
		assert.Equal(t, 1, s.Health[api.ID].Count)
		if i == 0 {
			first = s
		} else {
			assert.Equal(t, first, s)
		}
		if i%2 == 0 {
			slices.Reverse(rows)
		} else {
			slices.Reverse(results)
		}
	}
}

func TestExplicitDeadlineOutweighsUndatedGuide(t *testing.T) {
	stale := source.Listing{Game: "reverse", Code: "ABC123", Rewards: "Free rewards"}
	dated := stale
	dated.Expired, dated.ExpiresAt = true, now.Add(-24*time.Hour)
	dated.Rewards = "100 Clear Drops"
	guide, feed := site("tactics"), site("gachafeed-reverse")
	id := idFor(stale.Game, stale.Code)
	s := newState()
	s.merge([]source.Result{batch(guide, stale)}, now)
	assert.Empty(t, s.merge([]source.Result{batch(feed, dated), batch(guide, stale)}, now))
	assert.Equal(t, "Deadline passed", s.Records[id].expiry(now))
	assert.Equal(t, dated.ExpiresAt, s.Records[id].ExpiresAt)
	assert.Equal(t, dated.Rewards, s.Records[id].Rewards)
	assert.Empty(t, s.merge([]source.Result{{Site: feed, Unchanged: true}, batch(guide, stale)}, now))
	assert.Equal(t, "Deadline passed", s.Records[id].expiry(now))

	// A real extension is more specific than the old deadline.
	stale.ExpiresAt = now.Add(48 * time.Hour)
	assert.Empty(t, s.merge([]source.Result{batch(guide, stale)}, now))
	assert.Empty(t, s.Records[id].expiry(now))
	assert.Equal(t, stale.ExpiresAt, s.Records[id].ExpiresAt)
}

func TestWithdrawnDetailsDoNotOverrideActiveEvidence(t *testing.T) {
	s := newState()
	dated := promo
	dated.ExpiresAt = now.Add(12 * time.Hour)
	id := idFor(promo.Game, promo.Code)
	found := s.merge([]source.Result{batch(api, dated), batch(other, promo)}, now)
	require.Len(t, s.alerts(now, found), 1)
	saved := s.Records[id]
	saved.UsedAt = now
	s.Records[id] = saved
	s.merge([]source.Result{batch(api)}, now)
	s.merge([]source.Result{batch(api)}, now.Add(2*time.Hour))
	r := s.Records[id]
	assert.Zero(t, r.ExpiresAt)
	assert.Empty(t, r.expiry(now.Add(13*time.Hour)))
	assert.Equal(t, saved.UsedAt, r.UsedAt)
	assert.Equal(t, saved.RemindedFor, r.RemindedFor)
	assert.Equal(t, saved.Found, r.Found)
	assert.Empty(t, s.merge([]source.Result{batch(api, dated)}, now.Add(3*time.Hour)))
	assert.Empty(t, s.alerts(now.Add(3*time.Hour), nil))
}

func TestUnchangedPartialPageCannotConfirmAbsence(t *testing.T) {
	s := newState()
	id := idFor(promo.Game, promo.Code)
	s.merge([]source.Result{batch(other, promo)}, now)
	sibling := source.Listing{Game: "genshin", Code: "SUPPORT"}
	s.merge([]source.Result{batch(other, sibling)}, now)
	sibling.Game = "wuwa"
	s.merge([]source.Result{batch(other, sibling)}, now.Add(time.Hour))
	s.merge([]source.Result{{Site: other, Unchanged: true}}, now.Add(2*time.Hour))
	assert.Empty(t, s.Records[id].expiry(now.Add(2*time.Hour)))
}

func TestDisabledSourceCannotOverrideEnabledSource(t *testing.T) {
	s := newState()
	dated := promo
	dated.ExpiresAt = now.Add(-time.Hour)
	id := idFor(promo.Game, promo.Code)
	s.merge([]source.Result{batch(api, dated), batch(other, promo)}, now)
	assert.Equal(t, "Deadline passed", s.Records[id].expiry(now))
	s.Settings.Sources[api.ID] = false
	s.merge([]source.Result{batch(api, dated), {Site: other, Unchanged: true}}, now)
	assert.Empty(t, s.Records[id].expiry(now))
	assert.ElementsMatch(t, []string{api.ID, other.ID}, s.Records[id].Sources)
	s.Settings.Sources[other.ID] = false
	s.merge(nil, now)
	assert.Empty(t, s.Records[id].expiry(now), "keep the library when all its sources are off")
}

func TestRoundingDoesNotResurrectExpiredCodes(t *testing.T) {
	s := newState()
	first, rounded := promo, promo
	first.ExpiresAt = now.Add(time.Hour)
	rounded.ExpiresAt = first.ExpiresAt.Add(59 * time.Second)
	id := idFor(promo.Game, promo.Code)
	s.merge([]source.Result{batch(api, first), batch(other, rounded)}, now)
	s.merge([]source.Result{{Site: api, Unchanged: true}, {Site: other, Unchanged: true}}, first.ExpiresAt)
	assert.Equal(t, "Deadline passed", s.Records[id].expiry(first.ExpiresAt))
	first.Expired = true
	s.merge([]source.Result{batch(api, first)}, first.ExpiresAt)
	assert.Equal(t, "Deadline passed", s.Records[id].expiry(first.ExpiresAt))
}

func TestRewardSelectionHonorsQuantitiesAndServer(t *testing.T) {
	s := newState()
	incomplete, full := promo, promo
	incomplete.Rewards, full.Rewards = "Gems, 1 ticket", "50 gems, 1 ticket"
	expired := promo
	expired.Rewards, expired.Expired = "200 old gems, 10 keys, 5 tickets", true
	found := s.merge([]source.Result{batch(other, incomplete), batch(api, full), batch(site("gachafeed-genshin"), expired)}, now)
	require.Len(t, found, 1)
	assert.Equal(t, full.Rewards, found[0].Rewards)

	regional := source.Listing{Game: "gfl2", Code: "GFL2GIFT", Condition: "Darkwinter server only"}
	prize := regional
	prize.Rewards, prize.Condition = "100 Collapse Pieces", ""
	found = s.merge([]source.Result{batch(site("gfl2-help"), regional), batch(site("gamer"), prize)}, now)
	require.Len(t, found, 1)
	assert.Equal(t, "100 Collapse Pieces (Darkwinter server only)", found[0].Rewards)
}

func TestArchivedSpellingDoesNotDependOnScanOrder(t *testing.T) {
	old := promo
	old.Expired = true
	upper := old
	upper.Code = "REALCASE"
	a, b := newState(), newState()
	a.merge([]source.Result{batch(other, old), batch(api, upper)}, now)
	b.merge([]source.Result{batch(api, upper), batch(other, old)}, now)
	assert.Equal(t, a.Records, b.Records)
}
