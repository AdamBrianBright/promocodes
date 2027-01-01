package tracker

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

type Snapshot struct {
	LastScan          time.Time         `json:"lastScan,omitzero"`
	Health            map[string]Health `json:"health"`
	Error             string            `json:"error,omitempty"`
	NotificationError string            `json:"notificationError,omitempty"`
	Settings          Settings          `json:"settings"`
	Games             []source.Game     `json:"games"`
	Sites             []source.Site     `json:"sites"`
	Codes             []Entry           `json:"codes"`
	Scanning          bool              `json:"scanning"`
}

type Scanner interface {
	Scan(context.Context, []source.Site, map[string]source.Cache) []source.Result
}

type Tracker struct {
	scanner           Scanner
	request           chan struct{}
	reset             chan struct{}
	path              string
	failure           string
	notificationError string
	data              state
	mu                sync.Mutex
	scanning          bool
}

func Open(path string, scanner Scanner) (*Tracker, bool, error) {
	s, first, err := load(path)
	if err != nil {
		return nil, false, err
	}
	t := &Tracker{path: path, data: s, scanner: scanner, request: make(chan struct{}, 1), reset: make(chan struct{}, 1)}
	return t, first, nil
}

func (t *Tracker) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	s := t.data
	snap := Snapshot{Games: source.Games, Sites: source.Sites, Settings: s.Settings.clone(), Health: maps.Clone(s.Health),
		LastScan: s.LastScan, Codes: make([]Entry, 0, len(s.Records)), Scanning: t.scanning, Error: t.failure, NotificationError: t.notificationError}
	for _, r := range s.Records {
		if s.Settings.Games[r.Game] {
			r.Expired = r.expiry(now)
			r.Sources = slices.Clone(r.Sources)
			snap.Codes = append(snap.Codes, r.Entry)
		}
	}
	return snap
}

// Code returns only the saved spelling of an entry visible to this profile.
func (t *Tracker) Code(id string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.data.Records[id]
	if !ok || !t.data.Settings.Games[r.Game] {
		return "", errors.New("code no longer available")
	}
	return r.Code, nil
}

func (t *Tracker) Settings() Settings {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.data.Settings.clone()
}

func (t *Tracker) commit(s state) error {
	if err := save(t.path, s); err != nil {
		t.failure = "Could not save your library. " + err.Error()
		return err
	}
	t.data = s
	t.failure = ""
	return nil
}

func (t *Tracker) Configure(p Settings) error {
	if err := p.Validate(); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.data.copy()
	before := s.Settings
	change := !before.sameScope(p)
	s.Settings = p.clone()
	if change {
		// A conditional response could otherwise skip a newly enabled game's
		// section of a previously fetched multi-game page.
		for _, site := range source.Sites {
			id := site.ID
			h, known := s.Health[id]
			if !known || !before.scopeChanged(site, p) {
				continue
			}
			h.Cache = source.Cache{}
			s.Health[id] = h
		}
		now := time.Now()
		for id, r := range s.Records {
			r.reconcile(s.Settings, now)
			s.Records[id] = r
		}
	}
	if err := t.commit(s); err != nil {
		return err
	}
	if !p.Notifications {
		t.notificationError = ""
	}
	if change {
		signal(t.request)
	} else {
		signal(t.reset)
	}
	return nil
}

func (t *Tracker) SetUsed(id string, used bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.data.Records[id]
	if !ok {
		return errors.New("code no longer available")
	}
	if (used && !r.UsedAt.IsZero()) || (!used && r.UsedAt.IsZero()) {
		return nil
	}
	r.UsedAt = time.Time{}
	if used {
		r.UsedAt = time.Now().UTC()
	}
	s := t.data.copy()
	s.Records[id] = r
	return t.commit(s)
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (t *Tracker) Refresh() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.scanning {
		signal(t.request)
	}
}

func (t *Tracker) scan(ctx context.Context, changed func()) []Alert {
	t.mu.Lock()
	t.scanning = true
	p := t.data.Settings
	var sites []source.Site
	cache := map[string]source.Cache{}
	for _, site := range source.Sites {
		if p.enabled(site) {
			sites = append(sites, site)
			cache[site.ID] = t.data.Health[site.ID].Cache
		}
	}
	t.mu.Unlock()
	changed()
	scanCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	results := t.scanner.Scan(scanCtx, sites, cache)
	cancel()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.scanning = false
	// A catalog change queued a fresh scan. Discard out-of-scope responses,
	// including their validators, before starting that scan.
	if ctx.Err() != nil || !p.sameScope(t.data.Settings) {
		return nil
	}
	now := time.Now().UTC()
	s := t.data.copy()
	discovered := s.merge(results, now)
	alerts := s.alerts(now, discovered)
	if t.commit(s) != nil {
		return nil
	}
	return alerts
}

func (t *Tracker) reminders(now time.Time) []Alert {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.data.Settings.Notifications || !t.data.Settings.Reminders {
		return nil
	}
	s := t.data.copy()
	alerts := s.alerts(now, nil)
	if len(alerts) > 0 && t.commit(s) != nil {
		return nil
	}
	return alerts
}

// ReportNotification lets a successful settings test dismiss a previous
// delivery error without waiting for another code to arrive.
func (t *Tracker) ReportNotification(err error) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	last := t.notificationError
	t.notificationError = ""
	if err != nil && t.data.Settings.Notifications {
		t.notificationError = err.Error()
	}
	return last != t.notificationError
}

// A system permission prompt may be open for minutes. Keep it off the
// scheduler's goroutine so the library and manual refresh remain usable.
func (t *Tracker) deliver(ctx context.Context, queue <-chan []Alert, changed func(), send func(Alert) error) {
	for {
		select {
		case <-ctx.Done():
			return
		case alerts := <-queue:
			for _, a := range alerts {
				if ctx.Err() != nil || !t.Settings().Notifications {
					break
				}
				err := send(a)
				if ctx.Err() != nil {
					return
				}
				if t.ReportNotification(err) {
					changed()
				}
			}
		}
	}
}

// Run has a single reader for manual requests and automatic scans. The timer
// starts after each scan so a slow server never causes overlapping checks.
func (t *Tracker) Run(ctx context.Context, changed func(), send func(Alert) error) {
	queue := make(chan []Alert, 8)
	go t.deliver(ctx, queue, changed, send)
	t.Refresh()
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		var alerts []Alert
		select {
		case <-ctx.Done():
			return
		case <-t.reset:
			timer.Reset(time.Duration(t.Settings().Minutes) * time.Minute)
			continue
		case <-t.request:
			alerts = t.scan(ctx, changed)
			timer.Reset(time.Duration(t.Settings().Minutes) * time.Minute)
		case <-timer.C:
			t.Refresh()
			continue
		case <-tick.C:
			alerts = t.reminders(time.Now().UTC())
			if len(alerts) == 0 {
				continue
			}
		}
		if ctx.Err() != nil {
			return
		}
		changed()
		if len(alerts) > 0 {
			select {
			case queue <- alerts:
			case <-ctx.Done():
				return
			}
		}
	}
}
