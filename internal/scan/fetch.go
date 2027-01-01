// Package scan fetches the catalog over HTTPS and implements tracker.Scanner.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

const maxBody = 2 << 20

type Client struct {
	http *http.Client
}

func New() *Client {
	return &Client{http: &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
				return errors.New("unexpected source redirect")
			}
			return nil
		},
	}}
}

// Scan preserves catalog order, limits concurrent requests and never
// talks to the same host twice at once.
func (c *Client) Scan(ctx context.Context, sites []source.Site, cache map[string]source.Cache) []source.Result {
	type request struct {
		req   *http.Request
		index int
	}
	results := make([]source.Result, len(sites))
	hosts := make(map[string][]request)
	for i, site := range sites {
		results[i].Site = site
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, site.URL, nil)
		if err != nil || req.URL.Scheme != "https" || req.URL.Host == "" {
			results[i].Err = errors.New("invalid source URL")
			continue
		}
		hosts[req.URL.Host] = append(hosts[req.URL.Host], request{req, i})
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, requests := range hosts {
		wg.Go(func() {
			for _, job := range requests {
				r := &results[job.index]
				slots <- struct{}{}
				if r.Err = ctx.Err(); r.Err == nil {
					r.Err = c.fetch(job.req, r, cache[r.Site.ID])
				}
				<-slots
			}
		})
	}
	wg.Wait()
	return results
}

func (c *Client) fetch(req *http.Request, r *source.Result, cache source.Cache) error {
	req.Header.Set("User-Agent", "Promocodes/0.1 (+https://github.com/AdamBrianBright/promocodes)")
	if cache.ETag != "" {
		req.Header.Set("If-None-Match", cache.ETag)
	}
	if cache.Modified != "" {
		req.Header.Set("If-Modified-Since", cache.Modified)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified && cache != (source.Cache{}) {
		r.Unchanged, r.Cache = true, cache
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return err
	}
	if len(body) > maxBody {
		return errors.New("source exceeds 2 MiB limit")
	}
	items, err := r.Site.Parse(body, time.Now())
	if err != nil {
		return err
	}
	r.Items = items
	r.Cache = source.Cache{ETag: resp.Header.Get("ETag"), Modified: resp.Header.Get("Last-Modified")}
	return nil
}
