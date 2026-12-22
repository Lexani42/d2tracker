package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchRankedMatches(t *testing.T) {
	// The API returns newest first; pages stop once the cutoff is passed.
	const cutoff = 1000
	pages := map[string][]Match{
		"":  {{MatchID: 3, StartTime: 5000}, {MatchID: 2, StartTime: 4000}, {MatchID: 1, StartTime: 3000}},
		"3": {{MatchID: 5, StartTime: 2000}, {MatchID: 4, StartTime: 500}},
	}
	var requests int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if got := r.URL.Query().Get("lobby_type"); got != "7" {
			t.Errorf("lobby_type = %q, want 7", got)
		}
		page, ok := pages[r.URL.Query().Get("offset")]
		if !ok {
			_, _ = w.Write([]byte("[]"))
			return
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	defer ts.Close()

	c := &Client{BaseURL: ts.URL, HTTP: ts.Client()}
	got, err := c.FetchRankedMatches(context.Background(), "401305020", time.Unix(cutoff, 0))
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	// Ascending by start_time: 500, 2000, 3000, 4000, 5000.
	wantIDs := []int64{4, 5, 1, 2, 3}
	if len(got) != len(wantIDs) {
		t.Fatalf("len(got) = %d, want %d", len(got), len(wantIDs))
	}
	for i, id := range wantIDs {
		if got[i].MatchID != id {
			t.Errorf("got[%d].MatchID = %d, want %d", i, got[i].MatchID, id)
		}
	}
}

func TestFetchRankedMatchesEmpty(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("[]"))
	}))
	defer ts.Close()

	c := &Client{BaseURL: ts.URL, HTTP: ts.Client()}
	got, err := c.FetchRankedMatches(context.Background(), "1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("len(got) = %d, want 0", len(got))
	}
}

func TestFetchRankedMatchesServerError(t *testing.T) {
	var requests int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer ts.Close()

	c := &Client{BaseURL: ts.URL, HTTP: ts.Client(), retryBackoff: time.Millisecond}
	if _, err := c.FetchRankedMatches(context.Background(), "1", time.Now()); err == nil {
		t.Fatal("expected error")
	}
	if requests != 3 {
		t.Fatalf("requests = %d, want 3 retries", requests)
	}
}

func TestHandleSummary(t *testing.T) {
	srv := NewServer("401305020")
	now := time.Now()
	srv.cache.Store([]Match{
		{MatchID: 1, PlayerSlot: 0, RadiantWin: true, StartTime: now.Add(-24 * time.Hour).Unix(), PartySize: new(1)},
		{MatchID: 2, PlayerSlot: 130, RadiantWin: true, StartTime: now.Add(-48 * time.Hour).Unix(), PartySize: new(3)}, // dire, radiant won -> loss
	}, now)

	rec := httptest.NewRecorder()
	srv.handleSummary(rec, httptest.NewRequest(http.MethodGet, "/api/summary", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp summaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Ready || resp.AccountID != "401305020" {
		t.Errorf("resp = %+v", resp)
	}
	d7 := resp.Stats.Overall.D7
	if d7.Matches != 2 || d7.Wins != 1 || d7.Losses != 1 || d7.MMRChange != 0 {
		t.Errorf("overall d7 = %+v", d7)
	}
	if resp.Stats.Solo.D7.Matches != 1 {
		t.Errorf("solo d7 = %+v", resp.Stats.Solo.D7)
	}
	if resp.Stats.Party.D7.Matches != 1 {
		t.Errorf("party d7 = %+v", resp.Stats.Party.D7)
	}
}

func TestHandleSummaryNotReady(t *testing.T) {
	srv := NewServer("1")
	rec := httptest.NewRecorder()
	srv.handleSummary(rec, httptest.NewRequest(http.MethodGet, "/api/summary", nil))

	var resp summaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Ready {
		t.Error("expected ready = false")
	}
	if resp.Stats.Overall.D90.Matches != 0 {
		t.Errorf("expected zero stats, got %+v", resp.Stats.Overall.D90)
	}
}

func TestHandleCharts(t *testing.T) {
	srv := NewServer("1")
	srv.cache.Store([]Match{
		// Dire slot, radiant lost -> win, +25, one day ago.
		{MatchID: 1, PlayerSlot: 128, RadiantWin: false, StartTime: time.Now().Add(-24 * time.Hour).Unix(), PartySize: new(1)},
	}, time.Now())

	rec := httptest.NewRecorder()
	srv.handleCharts(rec, httptest.NewRequest(http.MethodGet, "/api/charts?period=7&matchmaking=solo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp chartsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Ready || resp.Period != 7 || resp.Matchmaking != CategorySolo {
		t.Errorf("resp = %+v", resp)
	}
	if len(resp.Progression) != 2 {
		t.Fatalf("progression = %+v", resp.Progression)
	}
	if resp.Progression[0].Y != 0 || resp.Progression[1].Y != 25 {
		t.Errorf("progression = %+v", resp.Progression)
	}
	if len(resp.Daily) < 7 || len(resp.Daily) > 8 {
		t.Errorf("daily len = %d, want 7 or 8", len(resp.Daily))
	}
	sum := 0
	for _, b := range resp.Daily {
		sum += b.MMR
	}
	if sum != resp.Progression[len(resp.Progression)-1].Y {
		t.Errorf("daily sum = %d, progression end = %d", sum, resp.Progression[len(resp.Progression)-1].Y)
	}
}

func TestHandleChartsDefaultsAndInvalid(t *testing.T) {
	srv := NewServer("1")

	rec := httptest.NewRecorder()
	srv.handleCharts(rec, httptest.NewRequest(http.MethodGet, "/api/charts", nil))
	var resp chartsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Period != 90 || resp.Matchmaking != CategoryOverall {
		t.Errorf("defaults = %+v", resp)
	}

	for _, query := range []string{"period=8", "period=abc", "matchmaking=duo"} {
		rec := httptest.NewRecorder()
		srv.handleCharts(rec, httptest.NewRequest(http.MethodGet, "/api/charts?"+query, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status = %d, want 400", query, rec.Code)
		}
	}
}
