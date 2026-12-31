package tracker

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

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

func library() state {
	return state{Version: 1, Settings: Defaults(), Records: map[string]record{}, Health: map[string]Health{}}
}

func TestMerge(t *testing.T) {
	s := library()
	a := promo
	a.ExpiresAt = now.Add(time.Hour)
	b := promo
	b.Code = "REALCASE"
	b.Rewards = "less detail"
	c := promo
	c.Game = "wuwa"
	d := promo
	d.Code = "PAST"
	d.Expired = true
	input := []source.Result{batch(other, a, c), batch(api, b, d)}
	found := s.merge(input, now)
	if len(found) != 2 || len(s.Records) != 3 {
		t.Fatal(found)
	}
	r := s.Records["genshin:REALCASE"]
	if r.Rewards != promo.Rewards || r.Code != promo.Code || len(r.Sources) != 2 || r.expiry(now) != "" || r.expiry(a.ExpiresAt) == "" {
		t.Fatal(r)
	}
	if alerts := s.alerts(now, found); len(alerts) != 1 || !strings.Contains(alerts[0].Body, "RealCase") || !strings.Contains(alerts[0].Body, "Expires") {
		t.Fatal(alerts)
	}
	if got := s.alerts(now, s.merge(input, now)); len(got) != 0 {
		t.Fatal(got)
	}
	if s.Records["genshin:PAST"].expiry(now) == "" {
		t.Fatal("inactive entry visible")
	}
}

func TestMissingEvidence(t *testing.T) {
	s := library()
	id := idFor(promo.Game, promo.Code)
	s.merge([]source.Result{batch(api, promo)}, now)
	before := s.copy()
	s.merge([]source.Result{batch(api)}, now)
	failed := source.Result{Site: api, Err: errors.New("offline")}
	s.merge([]source.Result{failed}, now.Add(2*time.Hour))
	if s.Records[id].expiry(now) != "" || s.Health[api.ID].Error == "" || !s.Health[api.ID].Success.Equal(now) {
		t.Fatal(s)
	}
	s.merge([]source.Result{{Site: api, Unchanged: true}}, now.Add(3*time.Hour))
	if s.Records[id].expiry(now) != "No longer listed" || before.Records[id].expiry(now) != "" {
		t.Fatal("bad removal or mutated previous state")
	}
	if len(s.merge([]source.Result{batch(api, promo)}, now)) != 0 || s.Records[id].expiry(now) != "" {
		t.Fatal("reappearing code should be restored quietly")
	}
	expired := promo
	expired.Expired = true
	s.merge([]source.Result{batch(api, expired)}, now)
	if s.Records[id].expiry(now) != "Reported expired" {
		t.Fatal(s)
	}
	s.merge([]source.Result{batch(other, promo)}, now)
	if s.Records[id].expiry(now) != "" {
		t.Fatal("still listed elsewhere")
	}
}

func TestCachedDeadlineAndRewards(t *testing.T) {
	s := library()
	id := idFor(promo.Game, promo.Code)
	a, b := promo, promo
	a.ExpiresAt = now.Add(2 * time.Hour)
	b.ExpiresAt = a.ExpiresAt.Add(59 * time.Second)
	b.Rewards = "some gems"
	feed := site("gachafans")
	found := s.merge([]source.Result{batch(other, a), batch(feed, b)}, now)
	if len(s.alerts(now, found)) != 1 {
		t.Fatal("expected a grouped discovery")
	}
	for _, update := range [][]source.Result{
		{{Site: other, Unchanged: true}, batch(feed, b)},
		{batch(other, a), {Site: feed, Unchanged: true}},
		{{Site: other, Err: errors.New("offline")}, batch(feed, b)},
	} {
		s.merge(update, now)
		r := s.Records[id]
		if !r.ExpiresAt.Equal(a.ExpiresAt) || r.Rewards != a.Rewards || len(s.alerts(now, nil)) != 0 {
			t.Fatal("unstable details", r)
		}
	}
	a.ExpiresAt = b.ExpiresAt
	s.merge([]source.Result{batch(other, a)}, now)
	if !s.Records[id].ExpiresAt.Equal(b.ExpiresAt) || len(s.alerts(now, nil)) != 0 {
		t.Fatal("a rounding change caused another reminder")
	}
}

func TestFeedAndDisabledGames(t *testing.T) {
	s := library()
	feed := site("steam-wuwa")
	x := promo
	x.Game = "wuwa"
	s.Settings.Games["genshin"] = false
	s.merge([]source.Result{batch(other, promo), batch(feed, x)}, now)
	s.merge([]source.Result{batch(feed)}, now)
	s.merge([]source.Result{batch(feed)}, now.Add(time.Hour))
	if len(s.Records) != 1 || s.Records["wuwa:REALCASE"].expiry(now) != "" {
		t.Fatal(s)
	}
}

func TestReminderRules(t *testing.T) {
	s := library()
	x := promo
	x.ExpiresAt = now.Add(25 * time.Hour)
	input := []source.Result{batch(api, x)}
	if len(s.alerts(now, s.merge(input, now))) != 1 || len(s.alerts(now, nil)) != 0 {
		t.Fatal("early reminder")
	}
	at := now.Add(time.Hour)
	s.Settings.Notifications = false
	if len(s.alerts(at, nil)) != 0 {
		t.Fatal("notifications muted")
	}
	s.Settings.Notifications = true
	s.Settings.Reminders = false
	if len(s.alerts(at, nil)) != 0 {
		t.Fatal("reminders muted")
	}
	s.Settings.Reminders = true
	if len(s.alerts(at, nil)) != 1 || len(s.alerts(at, nil)) != 0 {
		t.Fatal("expected one reminder")
	}
	x.ExpiresAt = at.Add(time.Hour)
	s.merge([]source.Result{batch(api, x)}, at)
	id := idFor(x.Game, x.Code)
	r := s.Records[id]
	r.UsedAt = at
	s.Records[id] = r
	if len(s.alerts(at, nil)) != 0 {
		t.Fatal("reminded about used code")
	}
	r.UsedAt = time.Time{}
	s.Records[id] = r
	if len(s.alerts(at, nil)) != 1 || len(s.alerts(x.ExpiresAt, nil)) != 0 {
		t.Fatal("rescheduled deadline")
	}
}

type fake func(context.Context, []source.Site, map[string]source.Cache) []source.Result

func (f fake) Scan(ctx context.Context, s []source.Site, c map[string]source.Cache) []source.Result {
	return f(ctx, s, c)
}
func simple(context.Context, []source.Site, map[string]source.Cache) []source.Result {
	return []source.Result{batch(api, promo)}
}
func nothing() {}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	tr, first, err := Open(path, fake(simple))
	if err != nil || !first {
		t.Fatal(err)
	}
	if len(tr.scan(t.Context(), nothing)) != 1 {
		t.Fatal(tr.Snapshot())
	}
	id := idFor(promo.Game, promo.Code)
	if err = tr.SetUsed(id, true); err != nil {
		t.Fatal(err)
	}
	p := tr.Settings()
	p.Notifications = false
	p.Minutes = 120
	if err = tr.Configure(p); err != nil {
		t.Fatal(err)
	}
	p.Games["genshin"] = false
	if !tr.Settings().Games["genshin"] {
		t.Fatal("leaked settings map")
	}
	tr, first, err = Open(path, fake(simple))
	if err != nil || first {
		t.Fatal(err)
	}
	if len(tr.scan(t.Context(), nothing)) != 0 || tr.Snapshot().Codes[0].UsedAt.IsZero() || tr.Settings().Minutes != 120 || tr.Settings().Notifications {
		t.Fatal(tr.Snapshot())
	}
	if err = tr.SetUsed(id, false); err != nil || !tr.Snapshot().Codes[0].UsedAt.IsZero() {
		t.Fatal(err)
	}
	if err = tr.SetUsed("unknown", true); err == nil {
		t.Fatal("accepted invalid id")
	}
	p.Minutes = 0
	if tr.Configure(p) == nil {
		t.Fatal("accepted invalid interval")
	}
	p.Minutes = 30
	if err = tr.Configure(p); err != nil || len(tr.Snapshot().Codes) != 0 {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Open(path, nil); err == nil {
		t.Fatal("accepted corrupt file")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "broken" {
		t.Fatal("clobbered state")
	}
}

func TestFailedWriteDoesNotPublish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	tr, _, _ := Open(path, fake(simple))
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if got := tr.scan(t.Context(), nothing); len(got) > 0 || len(tr.Snapshot().Codes) > 0 || tr.Snapshot().Error == "" {
		t.Fatal(got)
	}
}

func TestIncompleteFileAndNewSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	for _, raw := range []string{`{"version":1}`, `{"version":1,"health":{},"records":{}}`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Open(path, nil); err == nil {
			t.Fatal("accepted incomplete state", raw)
		}
	}
	s := library()
	delete(s.Settings.Sources, "gachafans")
	s.Settings.Sources["tooltip"] = false
	if err := save(path, s); err != nil {
		t.Fatal(err)
	}
	tr, first, err := Open(path, nil)
	if err != nil || first || !tr.Settings().Sources["gachafans"] || tr.Settings().Sources["tooltip"] {
		t.Fatal("lost source preferences during catalog update", err)
	}
}

func TestScanDoesNotOverwriteEdits(t *testing.T) {
	tr, _, _ := Open(filepath.Join(t.TempDir(), "state.json"), fake(simple))
	tr.scan(t.Context(), nothing)
	started, release := make(chan struct{}), make(chan struct{})
	tr.scanner = fake(func(_ context.Context, _ []source.Site, c map[string]source.Cache) []source.Result {
		if c[api.ID].ETag != "test" {
			t.Error("missing validator")
		}
		close(started)
		<-release
		return []source.Result{batch(api, promo)}
	})
	done := make(chan struct{})
	go func() { defer close(done); tr.scan(t.Context(), nothing) }()
	<-started
	if err := tr.SetUsed(idFor(promo.Game, promo.Code), true); err != nil {
		t.Fatal(err)
	}
	tr.Refresh()
	close(release)
	<-done
	if tr.Snapshot().Codes[0].UsedAt.IsZero() || len(tr.request) != 0 {
		t.Fatal("scan lost use or queued another check")
	}
}

func TestSchedule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		checks, alerts := 0, 0
		f := fake(func(ctx context.Context, sites []source.Site, c map[string]source.Cache) []source.Result {
			checks++
			if checks >= 3 && len(sites) != 0 {
				t.Errorf("%d sites after disabling all", len(sites))
			}
			return simple(ctx, sites, c)
		})
		tr, _, err := Open(path, f)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go tr.Run(ctx, nothing, func(a Alert) error { alerts++; return nil })
		synctest.Wait()
		if checks != 1 || alerts != 1 {
			t.Fatal(checks, alerts)
		}
		p := tr.Settings()
		p.Minutes = 15
		if err = tr.Configure(p); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		if checks != 2 || alerts != 1 {
			t.Fatal(checks, alerts)
		}
		for id := range p.Games {
			p.Games[id] = false
		}
		if err = tr.Configure(p); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if checks != 3 || !maps.Equal(tr.Settings().Games, p.Games) {
			t.Fatal(checks)
		}
		cancel()
		synctest.Wait()
	})
}

func TestNotificationPromptDoesNotBlockChecks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		checks := 0
		f := fake(func(ctx context.Context, sites []source.Site, c map[string]source.Cache) []source.Result {
			checks++
			return simple(ctx, sites, c)
		})
		tr, _, err := Open(path, f)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		permission := make(chan struct{})
		go tr.Run(ctx, nothing, func(a Alert) error { <-permission; return errors.New("notifications denied") })
		synctest.Wait()
		tr.Refresh()
		synctest.Wait()
		if checks != 2 {
			t.Fatal("blocked refresh", checks)
		}
		close(permission)
		synctest.Wait()
		if tr.Snapshot().NotificationError == "" {
			t.Fatal("missing permission error")
		}
		if !tr.ReportNotification(nil) || tr.Snapshot().NotificationError != "" {
			t.Fatal("permission warning persisted after successful test")
		}
	})
}
