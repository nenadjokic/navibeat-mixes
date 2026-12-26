package similar

import (
	"reflect"
	"testing"
	"time"
)

// #503931: a thin answer still stops Navidrome from asking the next agent,
// so the plugin answers only on real evidence: at least MinSongs songs, drawn
// from at least MinSessions sessions shared with the seed.

func strict(count int) Options {
	o := Defaults
	o.Count = count
	return o
}

func TestDefaultsAskForFiveSongsFromTwoSessions(t *testing.T) {
	if Defaults.MinSongs != 5 || Defaults.MinSessions != 2 {
		t.Fatalf("Defaults = %+v, want MinSongs 5 and MinSessions 2", Defaults)
	}
}

func TestRankFiveSongsFromOneSessionAnswersNothing(t *testing.T) {
	plays := seq(t0, "A", "B", "S", "C", "D", "E")
	if got := Rank(plays, seeds("S"), strict(10)); got != nil {
		t.Fatalf("got %v, want nil: one session is not enough", got)
	}
}

func TestRankFourSongsFromTwoSessionsAnswersNothing(t *testing.T) {
	plays := join(
		seq(t0, "A", "S", "B"),
		seq(t0.Add(24*time.Hour), "C", "S", "D"),
	)
	if got := Rank(plays, seeds("S"), strict(10)); got != nil {
		t.Fatalf("got %v, want nil: four songs are not enough", got)
	}
}

func TestRankFiveSongsFromTwoSessionsAnswers(t *testing.T) {
	plays := join(
		seq(t0, "A", "S", "B"),
		seq(t0.Add(24*time.Hour), "C", "S", "D", "E"),
	)
	got := Rank(plays, seeds("S"), strict(10))
	if len(got) != 5 {
		t.Fatalf("got %v, want the five songs", got)
	}
}

// A session where the seed was played alone shares nothing with it.
func TestRankASessionWithOnlyTheSeedIsNotAShare(t *testing.T) {
	plays := join(
		seq(t0, "A", "B", "S", "C", "D", "E"),
		seq(t0.Add(24*time.Hour), "S"),
	)
	if got := Rank(plays, seeds("S"), strict(10)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

// The floor is on the evidence, not on what the client asked for: a request
// for three songs is still answered when five are known.
func TestRankSmallCountStillAnswersWhenEvidenceIsEnough(t *testing.T) {
	plays := join(
		seq(t0, "A", "S", "B"),
		seq(t0.Add(24*time.Hour), "C", "S", "D", "E"),
	)
	if got := Rank(plays, seeds("S"), strict(3)); len(got) != 3 {
		t.Fatalf("got %v, want three songs", got)
	}
}

// Keep trims a ranked answer to the songs the caller allows, and holds the
// same floor afterwards.
func TestKeepDropsRefusedSongsAndHoldsTheFloor(t *testing.T) {
	ranked := []string{"A", "B", "C", "D", "E", "F", "G"}
	no := map[string]bool{"B": true}
	got := Keep(ranked, func(id string) bool { return !no[id] }, 5, 5)
	if want := []string{"A", "C", "D", "E", "F"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	no = map[string]bool{"A": true, "B": true, "C": true}
	if got := Keep(ranked, func(id string) bool { return !no[id] }, 10, 5); got != nil {
		t.Fatalf("got %v, want nil: four songs left", got)
	}
	if got := Keep(ranked, nil, 3, 5); !reflect.DeepEqual(got, []string{"A", "B", "C"}) {
		t.Fatalf("got %v, want the first three", got)
	}
}

func TestKeepReturnsNilEarlyWithoutCallingKeep(t *testing.T) {
	ranked := []string{"A", "B", "C"}
	calls := 0
	keep := func(string) bool {
		calls++
		return true
	}

	if got := Keep(ranked, keep, 0, 5); got != nil {
		t.Fatalf("count=0: got %v, want nil", got)
	}
	if calls != 0 {
		t.Fatalf("count=0: keep called %d times, want 0", calls)
	}

	if got := Keep(ranked, keep, -1, 0); got != nil {
		t.Fatalf("count=-1: got %v, want nil", got)
	}
	if calls != 0 {
		t.Fatalf("count=-1: keep called %d times, want 0", calls)
	}

	if got := Keep(ranked, keep, 5, 5); got != nil {
		t.Fatalf("short ranked: got %v, want nil", got)
	}
	if calls != 0 {
		t.Fatalf("short ranked: keep called %d times, want 0", calls)
	}
}
