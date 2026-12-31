package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

func testManager(t *testing.T, p *Policy) (*Manager, *MockEngine) {
	t.Helper()
	e := NewMockEngine(t)
	m := New(e, filepath.Join(t.TempDir(), "restart.json"), func() Policy { return *p }, func() {})
	return m, e
}

func TestAutomaticChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var disabled atomic.Bool
		e := NewMockEngine(t)
		m := New(e, "", func() Policy { return Policy{Check: !disabled.Load()} }, func() {})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		e.EXPECT().Check(mock.Anything).Return(nil, nil).Twice()
		go m.Run(ctx)
		synctest.Wait()
		first := m.Status()
		assert.Equal(t, updater.StateUpToDate, first.State)
		assert.Equal(t, time.Now().UTC(), first.CheckedAt)
		time.Sleep(24*time.Hour - time.Second)
		synctest.Wait()
		assert.Equal(t, first, m.Status())
		time.Sleep(time.Second)
		synctest.Wait()
		assert.Equal(t, first.CheckedAt.Add(24*time.Hour), m.Status().CheckedAt)
		disabled.Store(true)
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		e.AssertNumberOfCalls(t, "Check", 2)
	})
}

func TestManualInstallRequiresConfirmedVersion(t *testing.T) {
	m, e := testManager(t, &Policy{})
	var states []updater.State
	m.changed = func() { states = append(states, m.Status().State) }
	ctx := t.Context()
	m.Check(ctx, false)
	assert.Equal(t, updater.StateIdle, m.Status().State)
	e.EXPECT().Check(mock.Anything).Return(&updater.Release{Version: "1.2.0"}, nil).Once()
	m.Check(ctx, true)
	assert.Equal(t, "1.2.0", m.Status().Version)
	m.Install(ctx, "")
	m.Install(ctx, "1.1.0")
	assert.Equal(t, updater.StateAvailable, m.Status().State)
	e.EXPECT().DownloadAndInstall(mock.Anything).Return(nil).Once()
	e.EXPECT().Restart(mock.Anything).Return(nil).Once()
	m.Install(ctx, "1.2.0")
	m.Install(ctx, "1.2.0")
	assert.Equal(t, []updater.State{updater.StateChecking, updater.StateAvailable, updater.StateDownloading, Restarting}, states)
	require.FileExists(t, m.marker)
	next := New(e, m.marker, m.policy, func() {})
	assert.False(t, next.Resume("1.2.0"))
	assert.Equal(t, updater.StateIdle, next.Status().State)
	assert.NoFileExists(t, m.marker)
}

func TestInstallWhenHidden(t *testing.T) {
	p := Policy{Check: true, Install: true}
	m, e := testManager(t, &p)
	e.EXPECT().Check(mock.Anything).Return(&updater.Release{Version: "1.2.0"}, nil).Once()
	m.Check(t.Context(), false)
	assert.Equal(t, updater.StateAvailable, m.Status().State)
	p.InTray = true
	e.EXPECT().DownloadAndInstall(mock.Anything).Run(func(context.Context) { p.InTray = false }).Return(nil).Once()
	m.InTray(t.Context())
	assert.Equal(t, updater.StateReady, m.Status().State)
	assert.NoFileExists(t, m.marker)
	m.Check(t.Context(), false)
	p.InTray = true
	p.Install = false
	m.InTray(t.Context())
	assert.Equal(t, updater.StateReady, m.Status().State)
	p.Install = true
	e.EXPECT().Restart(mock.Anything).Return(nil).Once()
	m.InTray(t.Context())
	assert.Equal(t, Restarting, m.Status().State)
	next := New(e, m.marker, m.policy, func() {})
	assert.True(t, next.Resume("1.2.0"))
	assert.False(t, next.Resume("1.2.0"))
	assert.NoFileExists(t, m.marker)
}

func TestFailedSwapDoesNotTriggerRestartLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Policy{Check: true, Install: true, InTray: true}
		m, e := testManager(t, &p)
		e.EXPECT().Check(mock.Anything).Return(&updater.Release{Version: "1.2.0"}, nil).Once()
		e.EXPECT().DownloadAndInstall(mock.Anything).Return(nil).Once()
		e.EXPECT().Restart(mock.Anything).Return(nil).Once()
		m.Check(t.Context(), false)
		assert.Equal(t, Restarting, m.Status().State)
		previous := New(e, m.marker, m.policy, func() {})
		assert.False(t, previous.Resume("1.1.0"))
		assert.NoFileExists(t, m.marker)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go previous.Run(ctx)
		synctest.Wait()
		assert.Equal(t, updater.StateError, previous.Status().State)
		assert.Contains(t, previous.Status().Error, "did not finish")
		e.AssertNumberOfCalls(t, "Check", 1)
	})
}

func TestIgnoreStaleAndCorruptMarkers(t *testing.T) {
	m, _ := testManager(t, &Policy{})
	for _, s := range []string{"bad data", `{"Version":"1.0.0","Tray":true,"At":"2000-01-01T00:00:00Z"}`, `{"Version":"1.0.0","Tray":true,"At":"2999-01-01T00:00:00Z"}`} {
		require.NoError(t, os.WriteFile(m.marker, []byte(s), 0600))
		assert.False(t, m.Resume("1.0.0"))
		assert.NoFileExists(t, m.marker)
		assert.Equal(t, updater.StateIdle, m.Status().State)
	}
}

func TestUpdateFailureAndRetry(t *testing.T) {
	m, e := testManager(t, &Policy{Check: true, Install: true, InTray: true})
	ctx := t.Context()
	e.EXPECT().Check(mock.Anything).Return(nil, errors.New("offline")).Once()
	m.Check(ctx, false)
	assert.Equal(t, updater.StateError, m.Status().State)
	assert.Contains(t, m.Status().Error, "offline")
	e.EXPECT().Check(mock.Anything).Return(&updater.Release{Version: "1.2.0"}, nil).Twice()
	e.EXPECT().DownloadAndInstall(mock.Anything).Return(errors.New("digest mismatch")).Once()
	m.Check(ctx, false)
	assert.Equal(t, updater.StateError, m.Status().State)
	assert.Contains(t, m.Status().Error, "digest mismatch")
	assert.NoFileExists(t, m.marker)
	e.EXPECT().DownloadAndInstall(mock.Anything).Return(nil).Once()
	e.EXPECT().Restart(mock.Anything).Return(errors.New("blocked")).Once()
	m.Check(ctx, false)
	assert.Equal(t, updater.StateError, m.Status().State)
	assert.Contains(t, m.Status().Error, "blocked")
	assert.NoFileExists(t, m.marker)
	e.EXPECT().Check(mock.Anything).Return(nil, nil).Once()
	m.Check(ctx, true)
	assert.Empty(t, m.Status().Error)
	assert.Empty(t, m.Status().Version)
}

func TestCoalesceConcurrentRequests(t *testing.T) {
	m, e := testManager(t, &Policy{Check: true})
	ctx := t.Context()
	checking, finish := make(chan struct{}), make(chan struct{})
	e.EXPECT().Check(mock.Anything).Run(func(context.Context) {
		close(checking)
		<-finish
	}).Return(&updater.Release{Version: "2.0.0"}, nil).Once()
	done := make(chan struct{})
	go func() { defer close(done); m.Check(ctx, false) }()
	<-checking
	m.Check(ctx, true)
	m.Install(ctx, "2.0.0")
	assert.Equal(t, updater.StateChecking, m.Status().State)
	close(finish)
	<-done
	assert.Equal(t, updater.StateAvailable, m.Status().State)

	started, release := make(chan struct{}), make(chan struct{})
	e.EXPECT().DownloadAndInstall(mock.Anything).Run(func(context.Context) {
		close(started)
		<-release
	}).Return(nil).Once()
	e.EXPECT().Restart(mock.Anything).Return(nil).Once()
	installed := make(chan struct{})
	go func() { defer close(installed); m.Install(ctx, "2.0.0") }()
	<-started
	m.Check(ctx, false)
	m.Install(ctx, "2.0.0")
	assert.Equal(t, updater.StateDownloading, m.Status().State)
	close(release)
	<-installed
	assert.Equal(t, Restarting, m.Status().State)
}

func TestCancelCheckAndInstall(t *testing.T) {
	m, e := testManager(t, &Policy{Check: true, Install: true, InTray: true})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	e.EXPECT().Check(mock.Anything).Run(func(context.Context) { cancel() }).Return(nil, context.Canceled).Once()
	m.Check(ctx, false)
	assert.Equal(t, updater.StateIdle, m.Status().State)
	ctx, cancelDownload := context.WithCancel(t.Context())
	defer cancelDownload()
	e.EXPECT().Check(mock.Anything).Return(&updater.Release{Version: "2.0.0"}, nil).Once()
	e.EXPECT().DownloadAndInstall(mock.Anything).Run(func(context.Context) { cancelDownload() }).Return(nil).Once()
	m.Check(ctx, false)
	assert.Equal(t, updater.StateReady, m.Status().State)
	assert.NoFileExists(t, m.marker)
}
