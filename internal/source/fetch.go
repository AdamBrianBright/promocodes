package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"
)

const maxBody = 2 << 20

type Cache struct {
	ETag     string `json:"etag,omitempty"`
	Modified string `json:"modified,omitempty"`
}

type Result struct {
	Site      Site
	Items     []Listing
	Cache     Cache
	Unchanged bool
	Err       error
}

type Client struct {
	http *http.Client
}

func NewClient() *Client {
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

// Scan limits parallel requests and serializes each host. Results are returned in
// catalog order so network timing never decides which spelling is copied.
func (c *Client) Scan(ctx context.Context, sites []Site, cache map[string]Cache) []Result {
	results := make([]Result, len(sites))
	hosts := make(map[string][]int)
	for i, site := range sites {
		req, err := http.NewRequest(http.MethodGet, site.URL, nil)
		if err != nil || req.URL.Scheme != "https" {
			results[i] = Result{Site: site, Err: errors.New("invalid source URL")}
			continue
		}
		hosts[req.URL.Host] = append(hosts[req.URL.Host], i)
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, indices := range hosts {
		wg.Go(func() {
			for _, i := range indices {
				s := sites[i]
				slots <- struct{}{}
				r := Result{Site: s}
				r.Err = c.fetch(ctx, &r, cache[s.ID])
				results[i] = r
				<-slots
			}
		})
	}
	wg.Wait()
	return results
}

func (c *Client) fetch(ctx context.Context, r *Result, cache Cache) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Site.URL, nil)
	if err != nil {
		return err
	}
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
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && cache != (Cache{}) {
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
	items, err := r.Site.parse(r.Site.Games[0], body, time.Now())
	if err != nil {
		return err
	}
	for _, item := range items {
		if !slices.Contains(r.Site.Games, item.Game) || !validCode(item.Code) {
			return errors.New("unexpected code format")
		}
	}
	r.Items = items
	r.Cache = Cache{ETag: resp.Header.Get("ETag"), Modified: resp.Header.Get("Last-Modified")}
	return nil
}
