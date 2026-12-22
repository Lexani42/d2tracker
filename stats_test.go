package main

import (
	"reflect"
	"testing"
	"time"
)

func TestMatchWon(t *testing.T) {
	cases := []struct {
		name       string
		slot       int
		radiantWin bool
		want       bool
	}{
		{"radiant win", 0, true, true},
		{"radiant loss", 127, false, false},
		{"dire win", 128, false, true},
		{"dire loss", 239, true, false},
	}
	for _, tc := range cases {
		m := Match{PlayerSlot: tc.slot, RadiantWin: tc.radiantWin}
		if got := m.Won(); got != tc.want {
			t.Errorf("%s: Won() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMatchCategory(t *testing.T) {
	cases := []struct {
		size *int
		want Category
	}{
		{nil, CategoryUnknown},
		{new(1), CategorySolo},
		{new(2), CategoryParty},
		{new(5), CategoryParty},
	}
	for _, tc := range cases {
		m := Match{PartySize: tc.size}
		if got := m.Category(); got != tc.want {
			t.Errorf("party_size %v: Category() = %q, want %q", tc.size, got, tc.want)
		}
	}
}

func TestSelect(t *testing.T) {
	matches := []Match{
		{MatchID: 1, PartySize: new(1)},
		{MatchID: 2, PartySize: new(4)},
		{MatchID: 3}, // unknown party size
	}
	if got := len(Select(matches, CategoryOverall)); got != 3 {
		t.Errorf("overall: len = %d, want 3", got)
	}
	solo := Select(matches, CategorySolo)
	if len(solo) != 1 || solo[0].MatchID != 1 {
		t.Errorf("solo: %+v", solo)
	}
	party := Select(matches, CategoryParty)
	if len(party) != 1 || party[0].MatchID != 2 {
		t.Errorf("party: %+v", party)
	}
}

func TestSummarize(t *testing.T) {
	base := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	since := base.Add(-7 * 24 * time.Hour)
	matches := []Match{
		{MatchID: 1, PlayerSlot: 0, RadiantWin: true, StartTime: base.Add(-24 * time.Hour).Unix()},     // radiant win
		{MatchID: 2, PlayerSlot: 128, RadiantWin: true, StartTime: base.Add(-48 * time.Hour).Unix()},   // dire, radiant won -> loss
		{MatchID: 3, PlayerSlot: 5, RadiantWin: false, StartTime: base.Add(-72 * time.Hour).Unix()},    // radiant, radiant lost -> loss
		{MatchID: 4, PlayerSlot: 0, RadiantWin: true, StartTime: base.Add(-8 * 24 * time.Hour).Unix()}, // outside window
	}
	got := Summarize(matches, since)
	want := Summary{Matches: 3, Wins: 1, Losses: 2, WinRate: 100.0 / 3.0, MMRChange: -25}
	if got.Matches != want.Matches || got.Wins != want.Wins || got.Losses != want.Losses || got.MMRChange != want.MMRChange {
		t.Errorf("Summarize() = %+v, want %+v", got, want)
	}
	if got.WinRate < want.WinRate-0.001 || got.WinRate > want.WinRate+0.001 {
		t.Errorf("WinRate = %v, want %v", got.WinRate, want.WinRate)
	}

	empty := Summarize(nil, since)
	if empty.Matches != 0 || empty.WinRate != 0 || empty.MMRChange != 0 {
		t.Errorf("empty Summarize() = %+v", empty)
	}
}

func TestProgression(t *testing.T) {
	base := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	since := base.Add(-24 * time.Hour)
	matches := []Match{
		{MatchID: 4, PlayerSlot: 0, RadiantWin: true, StartTime: base.Add(-1 * time.Hour).Unix()},
		{MatchID: 1, PlayerSlot: 128, RadiantWin: false, StartTime: base.Add(-3 * time.Hour).Unix()}, // dire win -> +25
		{MatchID: 2, PlayerSlot: 0, RadiantWin: false, StartTime: base.Add(-2 * time.Hour).Unix()},   // radiant loss -> -25
		{MatchID: 5, PlayerSlot: 0, RadiantWin: true, StartTime: base.Add(-30 * time.Hour).Unix()},   // before window
	}
	got := Progression(matches, since)
	want := []Point{
		{X: since.Unix(), Y: 0},
		{X: base.Add(-3 * time.Hour).Unix(), Y: 25},
		{X: base.Add(-2 * time.Hour).Unix(), Y: 0},
		{X: base.Add(-1 * time.Hour).Unix(), Y: 25},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Progression() = %+v, want %+v", got, want)
	}
}

func TestDailyChange(t *testing.T) {
	since := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	matches := []Match{
		// Before the window start: excluded even though its day is in range.
		{MatchID: 1, PlayerSlot: 0, RadiantWin: true, StartTime: time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC).Unix()},
		// Dec 21: one win (+25) and one dire loss (-25).
		{MatchID: 2, PlayerSlot: 0, RadiantWin: true, StartTime: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC).Unix()},
		{MatchID: 3, PlayerSlot: 130, RadiantWin: true, StartTime: time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC).Unix()},
		// Dec 22: one radiant loss (-25).
		{MatchID: 4, PlayerSlot: 5, RadiantWin: false, StartTime: time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC).Unix()},
	}
	got := DailyChange(matches, since, until)
	want := []DailyBar{
		{Date: "2026-12-20", MMR: 0, Games: 0},
		{Date: "2026-12-21", MMR: 0, Games: 2},
		{Date: "2026-12-22", MMR: -25, Games: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DailyChange() = %+v, want %+v", got, want)
	}
}
