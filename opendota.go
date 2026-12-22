package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

const (
	defaultAPIBase = "https://api.opendota.com"
	// maxPages caps pagination as a safety net; 90 days of ranked
	// matches for one account is far below this.
	maxPages = 100
)

// Client talks to the OpenDota REST API.
type Client struct {
	BaseURL string // empty means defaultAPIBase
	HTTP    *http.Client
	// retryBackoff is the base delay between retries; zero means 2s.
	retryBackoff time.Duration
}

// FetchRankedMatches returns ranked (lobby_type=7) matches for
// accountID with start_time at or after since, oldest first. It
// paginates with offset until the API runs out or the window is
// fully covered.
func (c *Client) FetchRankedMatches(ctx context.Context, accountID string, since time.Time) ([]Match, error) {
	base := c.BaseURL
	if base == "" {
		base = defaultAPIBase
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	var out []Match
	seen := make(map[int64]bool)
	cutoff := since.Unix()
	offset := 0
	for page := 0; page < maxPages; page++ {
		q := url.Values{}
		q.Set("lobby_type", "7")
		q.Add("project", "party_size")
		q.Add("project", "start_time")
		if offset > 0 {
			q.Set("offset", strconv.Itoa(offset))
		}
		endpoint := base + "/api/players/" + url.PathEscape(accountID) + "/matches?" + q.Encode()

		batch, err := c.getMatches(ctx, httpClient, endpoint)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		oldest := int64(math.MaxInt64)
		for _, m := range batch {
			if m.StartTime < oldest {
				oldest = m.StartTime
			}
			if !seen[m.MatchID] {
				seen[m.MatchID] = true
				out = append(out, m)
			}
		}
		offset += len(batch)
		if oldest <= cutoff {
			break // window fully covered
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].StartTime < out[j].StartTime })
	return out, nil
}

// getMatches fetches one matches page, retrying rate limits and
// server errors with a simple backoff.
func (c *Client) getMatches(ctx context.Context, hc *http.Client, endpoint string) ([]Match, error) {
	backoff := c.retryBackoff
	if backoff == 0 {
		backoff = 2 * time.Second
	}

	var lastErr error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * backoff):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "d2tracker/1.0")

		resp, err := hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("opendota: %s", resp.Status)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("opendota: unexpected status %s", resp.Status)
		}

		var ms []Match
		if err := json.Unmarshal(body, &ms); err != nil {
			return nil, fmt.Errorf("opendota: decode response: %w", err)
		}
		return ms, nil
	}
	return nil, fmt.Errorf("opendota: %w (after retries)", lastErr)
}
