package main

import (
	"sort"
	"time"
)

// mmrPerGame is the flat MMR delta attributed to every ranked game.
// Every MMR figure this app shows is an estimate built from it.
const mmrPerGame = 25

// Category is a matchmaking classification.
type Category string

const (
	CategoryOverall Category = "overall"
	CategorySolo    Category = "solo"
	CategoryParty   Category = "party"
	CategoryUnknown Category = "unknown"
)

// Match is the subset of an OpenDota match record used by this app.
type Match struct {
	MatchID    int64 `json:"match_id"`
	PlayerSlot int   `json:"player_slot"`
	RadiantWin bool  `json:"radiant_win"`
	StartTime  int64 `json:"start_time"`
	PartySize  *int  `json:"party_size"`
}

// Won reports the match outcome from player_slot and radiant_win:
// slots 0-127 are Radiant, 128-239 are Dire.
func (m Match) Won() bool {
	return (m.PlayerSlot < 128) == m.RadiantWin
}

// Category classifies the match by party size. Matches without a
// party size are unknown and count only towards Overall.
func (m Match) Category() Category {
	switch {
	case m.PartySize == nil:
		return CategoryUnknown
	case *m.PartySize <= 1:
		return CategorySolo
	default:
		return CategoryParty
	}
}

// Select returns the matches belonging to cat. Overall keeps everything.
func Select(matches []Match, cat Category) []Match {
	if cat == CategoryOverall {
		return matches
	}
	out := make([]Match, 0, len(matches))
	for _, m := range matches {
		if m.Category() == cat {
			out = append(out, m)
		}
	}
	return out
}

// Summary aggregates one period for one category.
type Summary struct {
	Matches   int     `json:"matches"`
	Wins      int     `json:"wins"`
	Losses    int     `json:"losses"`
	WinRate   float64 `json:"win_rate"`
	MMRChange int     `json:"mmr_change"`
}

// Summarize aggregates matches played at or after since.
func Summarize(matches []Match, since time.Time) Summary {
	var s Summary
	for _, m := range matches {
		if time.Unix(m.StartTime, 0).Before(since) {
			continue
		}
		s.Matches++
		if m.Won() {
			s.Wins++
			s.MMRChange += mmrPerGame
		} else {
			s.Losses++
			s.MMRChange -= mmrPerGame
		}
	}
	if s.Matches > 0 {
		s.WinRate = 100 * float64(s.Wins) / float64(s.Matches)
	}
	return s
}

// Point is one step of the cumulative MMR progression.
type Point struct {
	X int64 `json:"x"` // unix seconds
	Y int   `json:"y"` // cumulative estimated MMR
}

// Progression returns cumulative estimated MMR for matches played at
// or after since, oldest first, starting from zero at the window start.
func Progression(matches []Match, since time.Time) []Point {
	sorted := make([]Match, len(matches))
	copy(sorted, matches)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartTime < sorted[j].StartTime })

	pts := []Point{{X: since.Unix(), Y: 0}}
	run := 0
	for _, m := range sorted {
		if time.Unix(m.StartTime, 0).Before(since) {
			continue
		}
		if m.Won() {
			run += mmrPerGame
		} else {
			run -= mmrPerGame
		}
		pts = append(pts, Point{X: m.StartTime, Y: run})
	}
	return pts
}

// DailyBar is the estimated MMR change for one UTC day.
type DailyBar struct {
	Date  string `json:"date"` // YYYY-MM-DD
	MMR   int    `json:"mmr"`
	Games int    `json:"games"`
}

// DailyChange buckets matches into the UTC calendar days spanning
// [since, until], zero-filling days without matches.
func DailyChange(matches []Match, since, until time.Time) []DailyBar {
	first := dayStart(since)
	last := dayStart(until)

	bars := make([]DailyBar, 0, int(last.Sub(first)/24/time.Hour)+1)
	index := make(map[int64]int, cap(bars))
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		index[d.Unix()] = len(bars)
		bars = append(bars, DailyBar{Date: d.Format("2006-01-02")})
	}

	for _, m := range matches {
		t := time.Unix(m.StartTime, 0).UTC()
		if t.Before(since) || t.After(until) {
			continue
		}
		i, ok := index[dayStart(t).Unix()]
		if !ok {
			continue
		}
		bars[i].Games++
		if m.Won() {
			bars[i].MMR += mmrPerGame
		} else {
			bars[i].MMR -= mmrPerGame
		}
	}
	return bars
}

// dayStart returns UTC midnight of t's UTC calendar day.
func dayStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
