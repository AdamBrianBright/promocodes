package scan

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

func TestFetchAndRevalidate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/other":
			http.Redirect(w, r, "https://other.invalid/", http.StatusFound)
		case "/plain":
			http.Redirect(w, r, "http://"+r.Host+"/", http.StatusFound)
		case "/fail":
			w.WriteHeader(429)
		case "/long":
			_, _ = fmt.Fprint(w, strings.Repeat("x", maxBody+1))
		case "/bad":
			w.Header().Set("ETag", "broken")
			_, _ = fmt.Fprint(w, `[{"code":"VALID"},{"code":"not a code"}]`)
		case "/uncached":
			w.WriteHeader(http.StatusNotModified)
		default:
			if r.Header.Get("If-None-Match") == "v1" {
				w.WriteHeader(304)
				return
			}
			w.Header().Set("ETag", "v1")
			_, _ = fmt.Fprint(w, `[{"code":"ONE","rewards":["nice"]}]`)
		}
	}))
	defer server.Close()
	c := New()
	c.http.Transport = server.Client().Transport
	var s source.Site
	for _, site := range source.Sites {
		if site.ID == "ennead-genshin" {
			s = site
			break
		}
	}
	require.NotEmpty(t, s.ID)
	s.URL = server.URL + "/same"
	r := c.Scan(t.Context(), []source.Site{s}, nil)[0]
	require.NoError(t, r.Err)
	assert.Equal(t, []source.Listing{{Game: "genshin", Code: "ONE", Rewards: "nice"}}, r.Items)
	require.Equal(t, "v1", r.Cache.ETag)
	r = c.Scan(t.Context(), []source.Site{s}, map[string]source.Cache{s.ID: r.Cache})[0]
	require.NoError(t, r.Err)
	assert.True(t, r.Unchanged)
	assert.Equal(t, "v1", r.Cache.ETag)
	for _, test := range []struct{ path, want string }{
		{"/fail", "HTTP 429"},
		{"/long", "2 MiB limit"},
		{"/other", "unexpected source redirect"},
		{"/plain", "unexpected source redirect"},
		{"/bad", "recognize the code list"},
		{"/uncached", "HTTP 304"},
	} {
		s.URL = server.URL + test.path
		failed := c.Scan(t.Context(), []source.Site{s}, nil)[0]
		require.ErrorContains(t, failed.Err, test.want, test.path)
		assert.Empty(t, failed.Items)
		assert.Zero(t, failed.Cache)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, c.Scan(ctx, []source.Site{s}, nil)[0].Err, context.Canceled)
}

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestBoundedRequestsAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		c := New()
		started := make(chan string, 12)
		c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
			started <- req.URL.Host
			<-req.Context().Done()
			return nil, req.Context().Err()
		})
		var sites []source.Site
		for i := range 6 {
			for j := range 2 {
				sites = append(sites, source.Site{URL: fmt.Sprintf("https://s%d.invalid/%d", i, j)})
			}
		}
		done := make(chan []source.Result, 1)
		go func() { done <- c.Scan(ctx, sites, nil) }()
		synctest.Wait()
		require.Len(t, started, 4)
		hosts := make(map[string]bool)
		for range 4 {
			hosts[<-started] = true
		}
		assert.Len(t, hosts, 4)
		cancel()
		results := <-done
		assert.Empty(t, started, "queued requests should never reach the transport after cancellation")
		require.Len(t, results, len(sites))
		for i, r := range results {
			require.ErrorIs(t, r.Err, context.Canceled)
			assert.Equal(t, sites[i].URL, r.Site.URL)
		}
	})
}

func TestRejectInvalidURLsBeforeTransport(t *testing.T) {
	c := New()
	sites := []source.Site{{URL: "http://host.invalid/"}, {URL: "https://"}, {URL: "://bad"}}
	for _, result := range c.Scan(t.Context(), sites, nil) {
		require.ErrorContains(t, result.Err, "invalid source URL")
	}
}
