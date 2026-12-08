package mixes

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func wrappedPool() []Track {
	return []Track{
		{ID: "a", Artist: "A", Duration: 3 * time.Minute},
		{ID: "b", Artist: "B", Duration: 3 * time.Minute},
		{ID: "c", Artist: "C", Duration: 3 * time.Minute},
	}
}

// #503931: with the server's play history, Wrapped <year> is that calendar
// year and nothing else. The boundary is 1 January 00:00:00 in the time the
// caller passes, both ends tested to the second.
func TestPlanWrappedFromHistoryCountsOnlyTheYear(t *testing.T) {
	loc := time.FixedZone("host", 2*60*60)
	jan1 := time.Date(2027, 1, 1, 0, 0, 0, 0, loc)
	plays := []Play{
		{TrackID: "a", At: jan1.Add(-time.Second)},    // 31 December 23:59:59
		{TrackID: "a", At: jan1.Add(-48 * time.Hour)}, // last year
		{TrackID: "b", At: jan1},                      // 1 January 00:00:00
		{TrackID: "b", At: jan1.Add(10 * time.Hour)},
		{TrackID: "c", At: jan1.Add(11 * time.Hour)},
	}
	sel, human := PlanWrapped(WrappedInput{
		Tracks: wrappedPool(), Year: 2027, From: jan1, Size: 30, MaxPerArtist: 3,
		Counted: map[string]int{"a": 99},
		History: &PlayHistory{Plays: plays},
	})
	if got := strings.Join(sel.TrackIDs, ","); got != "b,c" {
		t.Fatalf("tracks = %s, want b,c: a was only played last year", got)
	}
	if !strings.Contains(human, "2027") || !strings.Contains(human, "play history") {
		t.Errorf("description %q should name the year and the play history", human)
	}
	if sel.Slot != Slot("wrapped-2027") {
		t.Errorf("slot = %q", sel.Slot)
	}
}

// The same stuck client that sends one play 46 times must count once here
// too, by the collector's rule.
func TestPlanWrappedFromHistoryDedupsLikeTheCollector(t *testing.T) {
	jan1 := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var plays []Play
	for i := 0; i < 46; i++ {
		plays = append(plays, Play{TrackID: "a", At: jan1.Add(time.Hour)})
	}
	plays = append(plays, Play{TrackID: "b", At: jan1.Add(2 * time.Hour)}, Play{TrackID: "b", At: jan1.Add(3 * time.Hour)})
	sel, _ := PlanWrapped(WrappedInput{
		Tracks: wrappedPool(), Year: 2027, From: jan1, Size: 30, MaxPerArtist: 3,
		History: &PlayHistory{Plays: plays},
	})
	if got := strings.Join(sel.TrackIDs, ","); got != "b,a" {
		t.Fatalf("tracks = %s, want b,a: the burst is one play", got)
	}
}

// The default file has no history to read, so it ranks on the collector's
// counter for the year, and in the plugin's first year the description is
// the sentence it has always carried.
func TestPlanWrappedWithoutHistoryUsesTheYearCounter(t *testing.T) {
	sel, human := PlanWrapped(WrappedInput{
		Tracks: wrappedPool(), Year: 2026, Size: 30, MaxPerArtist: 3,
		Counted: map[string]int{"a": 2, "c": 5},
	})
	if got := strings.Join(sel.TrackIDs, ","); got != "c,a" {
		t.Fatalf("tracks = %s, want c,a", got)
	}
	if human != WrappedClassicDescription {
		t.Errorf("description = %q, want the classic sentence", human)
	}
	_, later := PlanWrapped(WrappedInput{Tracks: wrappedPool(), Year: 2027, Counted: map[string]int{"a": 2}, Size: 30})
	if !strings.Contains(later, "2027") {
		t.Errorf("description %q should name the year", later)
	}
}

func TestPlanWrappedFallsBackToTheCounterWhenHistoryFails(t *testing.T) {
	sel, human := PlanWrapped(WrappedInput{
		Tracks: wrappedPool(), Year: 2026, Size: 30, MaxPerArtist: 3,
		Counted: map[string]int{"a": 2},
		History: &PlayHistory{Err: errors.New("boom")},
	})
	if got := strings.Join(sel.TrackIDs, ","); got != "a" {
		t.Fatalf("tracks = %s, want a", got)
	}
	if human != WrappedClassicDescription {
		t.Errorf("description = %q", human)
	}
}
