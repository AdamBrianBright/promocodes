package tracker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

var (
	now   = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	promo = source.Listing{Game: "genshin", Code: "RealCase", Rewards: "50 gems"}
	api   = site("ennead-genshin")
	other = site("tooltip")
)

func site(id string) source.Site {
	for _, s := range source.Sites {
		if s.ID == id {
			return s
		}
	}
	panic(id)
}

func batch(s source.Site, xs ...source.Listing) source.Result {
	return source.Result{Site: s, Items: xs, Cache: source.Cache{ETag: "test"}}
}

func TestMerge(t *testing.T) {
	s := newState()
	a, b, c, d := promo, promo, promo, promo
	a.ExpiresAt = now.Add(time.Hour)
	b.Code, b.Rewards = "REALCASE", "less detail"
	c.Game = "wuwa"
	d.Code, d.Expired = "PAST", true
	input := []source.Result{batch(other, a, c), batch(api, b, d)}

	found := s.merge(input, now)
	require.Len(t, found, 2)
	require.Len(t, s.Records, 3)
	r := s.Records["genshin:REALCASE"]
	assert.Equal(t, promo.Rewards, r.Rewards)
	assert.Equal(t, promo.Code, r.Code)
	assert.ElementsMatch(t, []string{other.ID, api.ID}, r.Sources)
	assert.Empty(t, r.expiry(now))
	assert.Equal(t, "Deadline passed", r.expiry(a.ExpiresAt))
	assert.Equal(t, "Reported expired", s.Records["genshin:PAST"].expiry(now))

	alerts := s.alerts(now, found)
	require.Len(t, alerts, 1)
	assert.Equal(t, "2 new codes", alerts[0].Title)
	assert.Contains(t, alerts[0].Body, "RealCase")
	assert.Contains(t, alerts[0].Body, "Expires")
	assert.Empty(t, s.alerts(now, s.merge(input, now)))
}

func TestMissingEvidence(t *testing.T) {
	s := newState()
	id := idFor(promo.Game, promo.Code)
	s.merge([]source.Result{batch(api, promo)}, now)
	before := s.copy()
	s.merge([]source.Result{batch(api)}, now)
	failed := source.Result{Site: api, Err: errors.New("offline")}
	s.merge([]source.Result{failed}, now.Add(2*time.Hour))
	assert.Empty(t, s.Records[id].expiry(now))
	assert.Equal(t, "offline", s.Health[api.ID].Error)
	assert.Equal(t, now, s.Health[api.ID].Success)

	s.merge([]source.Result{{Site: api, Unchanged: true}}, now.Add(3*time.Hour))
	assert.Equal(t, "No longer listed", s.Records[id].expiry(now))
	assert.Empty(t, before.Records[id].expiry(now), "previous state must be independent")
	assert.Empty(t, s.merge([]source.Result{batch(api, promo)}, now), "reappearing codes are restored quietly")
	assert.Empty(t, s.Records[id].expiry(now))

	expired := promo
	expired.Expired = true
	s.merge([]source.Result{batch(api, expired)}, now)
	assert.Equal(t, "Reported expired", s.Records[id].expiry(now))
	s.merge([]source.Result{batch(other, promo)}, now)
	assert.Empty(t, s.Records[id].expiry(now), "still listed elsewhere")
}

func TestCachedDeadlineAndRewards(t *testing.T) {
	s := newState()
	id := idFor(promo.Game, promo.Code)
	a, b := promo, promo
	a.ExpiresAt = now.Add(2 * time.Hour)
	b.ExpiresAt = a.ExpiresAt.Add(59 * time.Second)
	b.Rewards = "some gems"
	feed := site("gachafans")
	found := s.merge([]source.Result{batch(other, a), batch(feed, b)}, now)
	require.Len(t, s.alerts(now, found), 1)
	for _, update := range [][]source.Result{
		{{Site: other, Unchanged: true}, batch(feed, b)},
		{batch(other, a), {Site: feed, Unchanged: true}},
		{{Site: other, Err: errors.New("offline")}, batch(feed, b)},
	} {
		s.merge(update, now)
		r := s.Records[id]
		assert.Equal(t, a.ExpiresAt, r.ExpiresAt)
		assert.Equal(t, a.Rewards, r.Rewards)
		assert.Empty(t, s.alerts(now, nil))
	}
	a.ExpiresAt = b.ExpiresAt
	s.merge([]source.Result{batch(other, a)}, now)
	assert.Equal(t, b.ExpiresAt, s.Records[id].ExpiresAt)
	assert.Empty(t, s.alerts(now, nil), "a rounding change must not send another reminder")
}

func TestFeedAndDisabledGames(t *testing.T) {
	s := newState()
	feed := site("steam-wuwa")
	x := promo
	x.Game = "wuwa"
	s.Settings.Games["genshin"] = false
	s.merge([]source.Result{batch(other, promo), batch(feed, x)}, now)
	s.merge([]source.Result{batch(feed)}, now)
	s.merge([]source.Result{batch(feed)}, now.Add(time.Hour))
	require.Len(t, s.Records, 1)
	require.Contains(t, s.Records, "wuwa:REALCASE")
	assert.Empty(t, s.Records["wuwa:REALCASE"].expiry(now))
}

func TestReminderRules(t *testing.T) {
	s := newState()
	x := promo
	x.ExpiresAt = now.Add(25 * time.Hour)
	input := []source.Result{batch(api, x)}
	require.Len(t, s.alerts(now, s.merge(input, now)), 1)
	assert.Empty(t, s.alerts(now, nil), "early reminder")
	at := now.Add(time.Hour)
	s.Settings.Notifications = false
	assert.Empty(t, s.alerts(at, nil), "notifications muted")
	s.Settings.Notifications = true
	s.Settings.Reminders = false
	assert.Empty(t, s.alerts(at, nil), "reminders muted")
	s.Settings.Reminders = true
	assert.Len(t, s.alerts(at, nil), 1)
	assert.Empty(t, s.alerts(at, nil))

	x.ExpiresAt = at.Add(time.Hour)
	s.merge([]source.Result{batch(api, x)}, at)
	id := idFor(x.Game, x.Code)
	r := s.Records[id]
	r.UsedAt = at
	s.Records[id] = r
	assert.Empty(t, s.alerts(at, nil), "used code")
	r.UsedAt = time.Time{}
	s.Records[id] = r
	assert.Len(t, s.alerts(at, nil), 1, "rescheduled deadline")
	assert.Empty(t, s.alerts(x.ExpiresAt, nil))
}

func expectScan(scanner *MockScanner) *MockScanner_Scan_Call {
	return scanner.EXPECT().Scan(mock.Anything, mock.Anything, mock.Anything)
}

func openNew(t *testing.T, path string, scanner Scanner) *Tracker {
	t.Helper()
	tr, first, err := Open(path, scanner)
	require.NoError(t, err)
	require.True(t, first)
	return tr
}

func nothing() {}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	scanner := NewMockScanner(t)
	expectScan(scanner).Return([]source.Result{batch(api, promo)}).Twice()
	tr := openNew(t, path, scanner)
	require.Len(t, tr.scan(t.Context(), nothing), 1)
	id := idFor(promo.Game, promo.Code)
	require.NoError(t, tr.SetUsed(id, true))
	p := tr.Settings()
	p.Notifications = false
	p.Minutes = 120
	require.NoError(t, tr.Configure(p))
	p.Games["genshin"] = false
	assert.True(t, tr.Settings().Games["genshin"], "settings must own their maps")

	tr, first, err := Open(path, scanner)
	require.NoError(t, err)
	assert.False(t, first)
	assert.Empty(t, tr.scan(t.Context(), nothing))
	snap := tr.Snapshot()
	require.Len(t, snap.Codes, 1)
	assert.NotZero(t, snap.Codes[0].UsedAt)
	assert.Equal(t, 120, tr.Settings().Minutes)
	assert.False(t, tr.Settings().Notifications)
	require.NoError(t, tr.SetUsed(id, false))
	assert.Zero(t, tr.Snapshot().Codes[0].UsedAt)
	require.Error(t, tr.SetUsed("unknown", true))
	p.Minutes = 0
	require.Error(t, tr.Configure(p))
	p.Minutes = 30
	require.NoError(t, tr.Configure(p))
	assert.Empty(t, tr.Snapshot().Codes, "disabled game")

	require.NoError(t, os.WriteFile(path, []byte("broken"), 0600))
	_, _, err = Open(path, nil)
	require.Error(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "broken", string(data), "corrupt state must be left intact")
}

func TestFailedWriteDoesNotPublish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	scanner := NewMockScanner(t)
	expectScan(scanner).Return([]source.Result{batch(api, promo)}).Once()
	tr := openNew(t, path, scanner)
	require.NoError(t, os.Mkdir(path, 0700))
	assert.Empty(t, tr.scan(t.Context(), nothing))
	snap := tr.Snapshot()
	assert.Empty(t, snap.Codes)
	assert.Contains(t, snap.Error, "Could not save your library")
}

func TestUpdatePreferencesOnUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	legacy := `{"version":1,"health":{},"records":{},"settings":{"minutes":90,"games":{"genshin":false},"sources":{}}}`
	require.NoError(t, os.WriteFile(path, []byte(legacy), 0600))
	tr, first, err := Open(path, nil)
	require.NoError(t, err)
	assert.False(t, first)
	p := tr.Settings()
	assert.True(t, p.CheckUpdates)
	assert.False(t, p.AutoUpdate)
	assert.Equal(t, 90, p.Minutes)
	assert.False(t, p.Games["genshin"])

	for _, enabled := range []bool{false, true} {
		p.CheckUpdates, p.AutoUpdate = enabled, enabled
		require.NoError(t, tr.Configure(p))
		tr, _, err = Open(path, nil)
		require.NoError(t, err)
		assert.Equal(t, p, tr.Settings())
	}
}

func TestIncompleteFileAndNewSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	for _, raw := range []string{`{"version":1}`, `{"version":1,"health":{},"records":{}}`} {
		require.NoError(t, os.WriteFile(path, []byte(raw), 0600))
		_, _, err := Open(path, nil)
		require.ErrorContains(t, err, "incomplete saved data")
	}
	s := newState()
	delete(s.Settings.Sources, "gachafans")
	s.Settings.Sources["tooltip"] = false
	require.NoError(t, save(path, s))
	tr, first, err := Open(path, nil)
	require.NoError(t, err)
	assert.False(t, first)
	assert.True(t, tr.Settings().Sources["gachafans"])
	assert.False(t, tr.Settings().Sources["tooltip"])
}

func TestLegacyLibraryPreservesSpellingOptOutsAndArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	s := newState()
	old := promo
	old.Expired = true
	id := idFor(old.Game, old.Code)
	s.merge([]source.Result{batch(api, old)}, now)
	r := s.Records[id]
	r.UsedAt, r.RemindedFor = now, now.Add(time.Hour)
	r.Evidence[api.ID] = evidence{Expired: true, Rewards: old.Rewards}
	r.Expired = ""
	s.Records[id] = r
	delete(s.Settings.Sources, "gfl2-help")
	delete(s.Settings.Sources, "mafi-gfl2")
	s.Settings.Sources[api.ID] = false
	require.NoError(t, save(path, s))
	tr, first, err := Open(path, nil)
	require.NoError(t, err)
	assert.False(t, first)
	assert.True(t, tr.Settings().Sources["gfl2-help"])
	assert.False(t, tr.Settings().Sources["mafi-gfl2"])
	assert.False(t, tr.Settings().Sources[api.ID])
	assert.Equal(t, "Reported expired", tr.Snapshot().Codes[0].Expired)
	assert.Equal(t, r.RemindedFor, tr.data.Records[id].RemindedFor)
	assert.Equal(t, r.UsedAt, tr.data.Records[id].UsedAt)
	code, err := tr.Code(id)
	require.NoError(t, err)
	assert.Equal(t, old.Code, code)
	p := tr.Settings()
	p.Games[old.Game] = false
	require.NoError(t, tr.Configure(p))
	_, err = tr.Code(id)
	require.Error(t, err)
	r.Evidence[api.ID] = evidence{Code: "WRONG"}
	require.NoError(t, save(path, s))
	_, _, err = Open(path, nil)
	require.ErrorContains(t, err, "does not match")
}

func TestOnlyAffectedSourceValidatorsReset(t *testing.T) {
	tr := openNew(t, filepath.Join(t.TempDir(), "state.json"), nil)
	unrelated := site("gfl2-help")
	tr.data.merge([]source.Result{batch(other, promo), batch(api, promo), batch(unrelated)}, now)
	p := tr.Settings()
	p.Games[promo.Game] = false
	require.NoError(t, tr.Configure(p))
	assert.Zero(t, tr.data.Health[api.ID].Cache)
	assert.Zero(t, tr.data.Health[other.ID].Cache)
	assert.Equal(t, "test", tr.data.Health[unrelated.ID].Cache.ETag)
}

// Block the next scan inside the generated mock so that tests can change
// the library before the response arrives.
func pendingScan(t *testing.T, tr *Tracker, scanner *MockScanner, result source.Result, edit func(map[string]source.Cache)) []Alert {
	t.Helper()
	started := make(chan map[string]source.Cache)
	release := make(chan struct{})
	expectScan(scanner).Run(func(_ context.Context, _ []source.Site, cache map[string]source.Cache) {
		started <- cache
		<-release
	}).Return([]source.Result{result}).Once()
	done := make(chan []Alert, 1)
	go func() { done <- tr.scan(t.Context(), nothing) }()
	edit(<-started)
	close(release)
	return <-done
}

func TestScanDoesNotOverwriteEdits(t *testing.T) {
	scanner := NewMockScanner(t)
	expectScan(scanner).Return([]source.Result{batch(api, promo)}).Once()
	tr := openNew(t, filepath.Join(t.TempDir(), "state.json"), scanner)
	tr.scan(t.Context(), nothing)
	alerts := pendingScan(t, tr, scanner, batch(api, promo), func(cache map[string]source.Cache) {
		assert.Equal(t, "test", cache[api.ID].ETag)
		require.NoError(t, tr.SetUsed(idFor(promo.Game, promo.Code), true))
		tr.Refresh()
	})
	assert.Empty(t, alerts)
	require.Len(t, tr.Snapshot().Codes, 1)
	assert.NotZero(t, tr.Snapshot().Codes[0].UsedAt)
	assert.Empty(t, tr.request, "refresh should coalesce with the running scan")
}

func TestDisableDuringScan(t *testing.T) {
	scanner := NewMockScanner(t)
	tr := openNew(t, filepath.Join(t.TempDir(), "state.json"), scanner)
	alerts := pendingScan(t, tr, scanner, batch(other, promo), func(map[string]source.Cache) {
		p := tr.Settings()
		p.Games["genshin"] = false
		assert.NoError(t, tr.Configure(p))
	})
	assert.Empty(t, alerts)
	assert.Empty(t, tr.data.Records, "late result from disabled game")
	assert.Empty(t, tr.data.Health, "stale cache validators")
	assert.Len(t, tr.request, 1, "scan using the new scope")
}

func TestReminderBetweenScans(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		x := promo
		x.ExpiresAt = time.Now().Add(24*time.Hour + 30*time.Second)
		scanner := NewMockScanner(t)
		expectScan(scanner).Return([]source.Result{batch(api, x)}).Once()
		tr := openNew(t, path, scanner)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		alerts := make(chan Alert, 4)
		go tr.Run(ctx, nothing, func(a Alert) error { alerts <- a; return nil })
		synctest.Wait()
		require.Len(t, alerts, 1)
		assert.Contains(t, (<-alerts).Title, "New code")
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		require.Len(t, alerts, 1, "one reminder without network activity")
		assert.Contains(t, (<-alerts).Title, "expires soon")

		reopened, _, err := Open(path, nil)
		require.NoError(t, err)
		assert.Empty(t, reopened.reminders(time.Now()), "no repeated reminder after restart")
	})
}

func TestSchedule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		scanner := NewMockScanner(t)
		active := mock.MatchedBy(func(sites []source.Site) bool {
			for _, s := range sites {
				if s.Optional {
					return false
				}
			}
			return len(sites) > 0
		})
		scanner.EXPECT().Scan(mock.Anything, active, mock.Anything).Return([]source.Result{batch(api, promo)}).Twice()
		scanner.EXPECT().Scan(mock.Anything, []source.Site(nil), mock.Anything).Return(nil).Once()
		tr := openNew(t, path, scanner)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		alerts := make(chan Alert, 4)
		go tr.Run(ctx, nothing, func(a Alert) error { alerts <- a; return nil })
		synctest.Wait()
		scanner.AssertNumberOfCalls(t, "Scan", 1)
		assert.Len(t, alerts, 1)
		p := tr.Settings()
		p.Minutes = 15
		require.NoError(t, tr.Configure(p))
		synctest.Wait()
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		scanner.AssertNumberOfCalls(t, "Scan", 2)
		assert.Len(t, alerts, 1, "repeated check should stay quiet")
		for id := range p.Games {
			p.Games[id] = false
		}
		require.NoError(t, tr.Configure(p))
		synctest.Wait()
		scanner.AssertNumberOfCalls(t, "Scan", 3)
		assert.Equal(t, p.Games, tr.Settings().Games)
		assert.Empty(t, tr.Snapshot().Codes)
	})
}

func TestNotificationPromptDoesNotBlockChecks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		scanner := NewMockScanner(t)
		expectScan(scanner).Return([]source.Result{batch(api, promo)}).Twice()
		tr := openNew(t, path, scanner)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		permission := make(chan struct{})
		go tr.Run(ctx, nothing, func(Alert) error { <-permission; return errors.New("notifications denied") })
		synctest.Wait()
		tr.Refresh()
		synctest.Wait()
		scanner.AssertNumberOfCalls(t, "Scan", 2)
		close(permission)
		synctest.Wait()
		assert.Equal(t, "notifications denied", tr.Snapshot().NotificationError)
		assert.True(t, tr.ReportNotification(nil))
		assert.Empty(t, tr.Snapshot().NotificationError, "permission warning persisted after successful test")
	})
}
