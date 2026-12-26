// Package releases reads SquirrelBot's published releases from GitHub.
package releases

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
)

const (
	feedURL      = "https://api.github.com/repos/" + domain.Repository + "/releases?per_page=10"
	maxFeedBytes = 4 << 20
)

// Client reads the public releases feed. It needs no token: GitHub allows 60 requests an
// hour from one address without one.
type Client struct {
	url  string
	http *http.Client
}

func New() *Client {
	return &Client{url: feedURL, http: &http.Client{Timeout: 15 * time.Second}}
}

// Recent returns the newest published releases. Drafts and pre-releases are left out.
func (c *Client) Recent(ctx context.Context) ([]domain.Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "SquirrelBot")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github answered %d", res.StatusCode)
	}
	var items []struct {
		Tag         string    `json:"tag_name"`
		URL         string    `json:"html_url"`
		Body        string    `json:"body"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		PublishedAt time.Time `json:"published_at"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxFeedBytes)).Decode(&items); err != nil {
		return nil, fmt.Errorf("read releases: %w", err)
	}
	out := make([]domain.Release, 0, len(items))
	for _, item := range items {
		if item.Draft || item.Prerelease || item.Tag == "" || item.PublishedAt.IsZero() {
			continue
		}
		out = append(out, domain.Release{Tag: item.Tag, URL: item.URL, Body: item.Body, PublishedAt: item.PublishedAt})
	}
	return out, nil
}
