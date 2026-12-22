package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	// refreshInterval is how often the match cache is refetched.
	refreshInterval = 5 * time.Minute
	// matchWindow is how far back ranked matches are fetched.
	matchWindow = 90 * 24 * time.Hour
)

//go:embed static
var staticFS embed.FS

// matchCache holds the latest fetched matches in memory.
type matchCache struct {
	mu        sync.RWMutex
	matches   []Match
	fetchedAt time.Time
	ready     bool
}

func (c *matchCache) Store(matches []Match, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.matches = matches
	c.fetchedAt = at
	c.ready = true
}

func (c *matchCache) Snapshot() (matches []Match, fetchedAt time.Time, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.matches, c.fetchedAt, c.ready
}

// Server wires the match cache, the OpenDota client and the HTTP handlers.
type Server struct {
	accountID string
	client    *Client
	cache     *matchCache
}

func NewServer(accountID string) *Server {
	return &Server{
		accountID: accountID,
		client:    &Client{HTTP: &http.Client{Timeout: 30 * time.Second}},
		cache:     &matchCache{},
	}
}

// Run refreshes the cache immediately and then every refreshInterval
// until ctx is cancelled. Fetch errors keep the previous cache and
// are retried on the next tick.
func (s *Server) Run(ctx context.Context) {
	s.refresh(ctx)
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.refresh(ctx)
		}
	}
}

func (s *Server) refresh(ctx context.Context) {
	fetchCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	since := time.Now().Add(-matchWindow)
	matches, err := s.client.FetchRankedMatches(fetchCtx, s.accountID, since)
	if err != nil {
		log.Printf("opendota refresh failed: %v", err)
		return
	}
	s.cache.Store(matches, time.Now().UTC())
	log.Printf("cached %d ranked matches since %s", len(matches), since.Format(time.RFC3339))
}

// Mux routes the API and the embedded dashboard.
func (s *Server) Mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("GET /api/charts", s.handleCharts)

	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatalf("static assets: %v", err)
	}
	mux.Handle("/", http.FileServerFS(static))
	return mux
}

// periodStats holds the 7/30/90-day summaries for one category.
type periodStats struct {
	D7  Summary `json:"7"`
	D30 Summary `json:"30"`
	D90 Summary `json:"90"`
}

type summaryResponse struct {
	Ready     bool   `json:"ready"`
	AccountID string `json:"account_id"`
	UpdatedAt string `json:"updated_at,omitempty"`
	Stats     struct {
		Overall periodStats `json:"overall"`
		Solo    periodStats `json:"solo"`
		Party   periodStats `json:"party"`
	} `json:"stats"`
}

func (s *Server) handleSummary(w http.ResponseWriter, _ *http.Request) {
	matches, fetchedAt, ok := s.cache.Snapshot()
	resp := summaryResponse{Ready: ok, AccountID: s.accountID}
	if ok {
		resp.UpdatedAt = fetchedAt.Format(time.RFC3339)
		now := time.Now()
		resp.Stats.Overall = periodSummary(matches, CategoryOverall, now)
		resp.Stats.Solo = periodSummary(matches, CategorySolo, now)
		resp.Stats.Party = periodSummary(matches, CategoryParty, now)
	}
	writeJSON(w, resp)
}

func periodSummary(matches []Match, cat Category, now time.Time) periodStats {
	sel := Select(matches, cat)
	return periodStats{
		D7:  Summarize(sel, now.Add(-7*24*time.Hour)),
		D30: Summarize(sel, now.Add(-30*24*time.Hour)),
		D90: Summarize(sel, now.Add(-90*24*time.Hour)),
	}
}

type chartsResponse struct {
	Ready       bool       `json:"ready"`
	Period      int        `json:"period"`
	Matchmaking Category   `json:"matchmaking"`
	Progression []Point    `json:"progression"`
	Daily       []DailyBar `json:"daily"`
}

func (s *Server) handleCharts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	period := 90
	if v := q.Get("period"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || (p != 7 && p != 30 && p != 90) {
			http.Error(w, "period must be 7, 30 or 90", http.StatusBadRequest)
			return
		}
		period = p
	}

	cat := Category(q.Get("matchmaking"))
	if cat == "" {
		cat = CategoryOverall
	}
	if cat != CategoryOverall && cat != CategorySolo && cat != CategoryParty {
		http.Error(w, "matchmaking must be overall, solo or party", http.StatusBadRequest)
		return
	}

	matches, _, ok := s.cache.Snapshot()
	resp := chartsResponse{Ready: ok, Period: period, Matchmaking: cat}
	if ok {
		now := time.Now()
		since := now.Add(-time.Duration(period) * 24 * time.Hour)
		sel := Select(matches, cat)
		resp.Progression = Progression(sel, since)
		resp.Daily = DailyChange(sel, since, now)
	}
	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response: %v", err)
	}
}
