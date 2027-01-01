package source

import (
	"slices"
	"time"
)

type Cache struct {
	ETag     string `json:"etag,omitempty"`
	Modified string `json:"modified,omitempty"`
}

type Result struct {
	Err       error
	Cache     Cache
	Items     []Listing
	Site      Site
	Unchanged bool
}

// Parse validates the entire response before the scanner can cache it.
func (s Site) Parse(body []byte, now time.Time) ([]Listing, error) {
	if len(s.Games) == 0 || s.parse == nil {
		return nil, errLayout
	}
	items, err := s.parse(s.Games[0], body, now)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if !slices.Contains(s.Games, item.Game) || !validCode(item.Code) {
			return nil, errLayout
		}
	}
	return items, nil
}
