package collector

import (
	"testing"
	"time"
)

// #503931: Wrapped <year> counted every play since install, so on 1 January
// "Wrapped 2027" would have been born holding 2026. The collector now keeps a
// counter for one calendar year, and a new year starts it empty.

func on(year int, month time.Month, day, hour, min int) time.Time {
	return time.Date(year, month, day, hour, min, 0, 0, time.UTC)
}

func TestPlaysInYearCountsOnlyThatYear(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: on(2026, 12, 30, 10, 0)})
	s.Accept(Event{TrackID: "a", At: on(2026, 12, 31, 10, 0)})
	s.Accept(Event{TrackID: "b", At: on(2026, 12, 31, 23, 59)})
	if got := s.PlaysInYear(2026); got["a"] != 2 || got["b"] != 1 {
		t.Fatalf("2026 = %v, want a:2 b:1", got)
	}
	if got := s.PlaysInYear(2027); len(got) != 0 {
		t.Fatalf("2027 = %v, want empty before any 2027 play", got)
	}
}

func TestANewYearStartsEmpty(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: on(2026, 12, 31, 23, 59)})
	s.Accept(Event{TrackID: "b", At: on(2027, 1, 1, 0, 0)})
	if got := s.PlaysInYear(2027); len(got) != 1 || got["b"] != 1 {
		t.Fatalf("2027 = %v, want only b:1", got)
	}
	if got := s.PlaysInYear(2026); len(got) != 0 {
		t.Fatalf("2026 = %v, want empty once the counter moved on", got)
	}
	// The all-time totals are what Blend reads, and they do not reset.
	if got := s.TotalPlays(); got["a"] != 1 || got["b"] != 1 {
		t.Fatalf("totals = %v, want both", got)
	}
}

// A play submitted late, stamped last year, is not this year's play.
func TestALatePlayFromLastYearDoesNotCountThisYear(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "b", At: on(2027, 1, 1, 0, 5)})
	s.Accept(Event{TrackID: "a", At: on(2026, 12, 31, 23, 50)})
	if got := s.PlaysInYear(2027); len(got) != 1 || got["b"] != 1 {
		t.Fatalf("2027 = %v, want only b:1", got)
	}
}

// A state stored before the counter existed holds plays from the plugin's
// first year only (first release July 2026), so they become that year's
// count and Wrapped 2026 does not shrink on upgrade.
func TestAStateFromBeforeTheCounterBecomesTheFirstYear(t *testing.T) {
	old := NewState()
	old.Accept(Event{TrackID: "a", At: on(2026, 8, 1, 10, 0)})
	old.Accept(Event{TrackID: "a", At: on(2026, 8, 2, 10, 0)})
	old.Year, old.YearPlays = 0, nil
	data, err := old.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	s := Unmarshal(data)
	if got := s.PlaysInYear(LegacyYear); got["a"] != 2 {
		t.Fatalf("%d = %v, want a:2", LegacyYear, got)
	}
	s.Accept(Event{TrackID: "c", At: on(2027, 1, 1, 9, 0)})
	if got := s.PlaysInYear(2027); len(got) != 1 || got["c"] != 1 {
		t.Fatalf("2027 = %v, want only c:1", got)
	}
}

func TestTheYearCounterSurvivesARoundTrip(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: on(2027, 3, 1, 10, 0)})
	data, _ := s.Marshal()
	if got := Unmarshal(data).PlaysInYear(2027); got["a"] != 1 {
		t.Fatalf("after a round trip 2027 = %v", got)
	}
}

func TestPruneDropsTheYearCountWithTheTrack(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "keep", At: on(2027, 3, 1, 10, 0)})
	s.Accept(Event{TrackID: "keep", At: on(2027, 3, 2, 10, 0)})
	s.Accept(Event{TrackID: "drop", At: on(2027, 3, 3, 10, 0)})
	s.Prune(1)
	if got := s.PlaysInYear(2027); len(got) != 1 || got["keep"] != 2 {
		t.Fatalf("after prune 2027 = %v, want only keep:2", got)
	}
}
