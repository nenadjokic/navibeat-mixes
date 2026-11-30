package similar

import (
	"reflect"
	"testing"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

var t0 = time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC)

// seq builds plays four minutes apart starting at `at`, which keeps them in
// one session under the default gap.
func seq(at time.Time, ids ...string) []mixes.Play {
	out := make([]mixes.Play, len(ids))
	for i, id := range ids {
		out[i] = mixes.Play{TrackID: id, At: at.Add(time.Duration(i) * 4 * time.Minute)}
	}
	return out
}

func join(parts ...[]mixes.Play) []mixes.Play {
	var out []mixes.Play
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func seeds(ids ...string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func opts(count int) Options {
	return Options{SessionGap: 30 * time.Minute, Reach: 5, Count: count}
}

func TestRankEmptyHistoryAnswersNothing(t *testing.T) {
	if got := Rank(nil, seeds("S"), opts(10)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestRankSeedNeverPlayedAnswersNothing(t *testing.T) {
	plays := seq(t0, "A", "B", "C")
	if got := Rank(plays, seeds("S"), opts(10)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestRankNoSeedsAnswersNothing(t *testing.T) {
	plays := seq(t0, "A", "S", "B")
	if got := Rank(plays, nil, opts(10)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestRankNonPositiveCountAnswersNothing(t *testing.T) {
	plays := seq(t0, "A", "S", "B")
	if got := Rank(plays, seeds("S"), opts(0)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestRankSeedPlayedAloneAnswersNothing(t *testing.T) {
	// The seed has a session of its own and the next play is two hours later:
	// nothing was listened to near it.
	plays := join(seq(t0, "S"), seq(t0.Add(2*time.Hour), "X"))
	if got := Rank(plays, seeds("S"), opts(10)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestRankBySessionSupport(t *testing.T) {
	// B shares two sessions with S, A only one.
	plays := join(
		seq(t0, "A", "S", "B"),
		seq(t0.Add(24*time.Hour), "S", "B"),
	)
	got := Rank(plays, seeds("S"), opts(10))
	want := []string{"B", "A"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankDuplicateBurstCountsOncePerSession(t *testing.T) {
	// B is submitted four times in one session (a stuck client), C is played
	// once in each of two sessions. Support is counted per session, so C wins.
	plays := join(
		seq(t0, "S", "B", "B", "B", "B"),
		seq(t0.Add(24*time.Hour), "S", "C"),
		seq(t0.Add(48*time.Hour), "S", "C"),
	)
	got := Rank(plays, seeds("S"), opts(10))
	want := []string{"C", "B"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankExcludesSeedsAndHandlesSeveralSeeds(t *testing.T) {
	// An album seed is several tracks; none of them may come back.
	plays := seq(t0, "S1", "X", "S2", "Y")
	got := Rank(plays, seeds("S1", "S2"), opts(10))
	want := []string{"Y", "X"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankTiesBreakByRecencyThenID(t *testing.T) {
	// Same support and the same distance (one play) for all three. Q and R
	// were heard near the seed in the later session, P only in the earlier
	// one. Q and R carry the same timestamp too and fall back to id order.
	later := t0.Add(24 * time.Hour)
	plays := join(
		seq(t0, "P", "S"),
		[]mixes.Play{
			{TrackID: "R", At: later},
			{TrackID: "S", At: later},
			{TrackID: "Q", At: later},
		},
	)
	got := Rank(plays, seeds("S"), opts(10))
	want := []string{"Q", "R", "P"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankReachLimitsHowFarFromTheSeed(t *testing.T) {
	// An all-day session must not tie everything to the seed: only plays
	// within Reach positions of a seed play count.
	plays := seq(t0, "S", "A", "B", "C", "D", "E")
	o := opts(10)
	o.Reach = 3
	got := Rank(plays, seeds("S"), o)
	want := []string{"A", "B", "C"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankCapsAtCount(t *testing.T) {
	plays := seq(t0, "A", "B", "S", "C", "D")
	got := Rank(plays, seeds("S"), opts(2))
	if len(got) != 2 {
		t.Fatalf("got %v, want 2 entries", got)
	}
}

func TestRankAcceptsNewestFirstInput(t *testing.T) {
	// The host is read newest first; the answer must not depend on order.
	plays := join(
		seq(t0, "A", "S", "B"),
		seq(t0.Add(24*time.Hour), "S", "B"),
	)
	reversed := make([]mixes.Play, len(plays))
	for i, p := range plays {
		reversed[len(plays)-1-i] = p
	}
	got := Rank(reversed, seeds("S"), opts(10))
	want := []string{"B", "A"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankIgnoresPlaysWithoutTrackOrTime(t *testing.T) {
	plays := []mixes.Play{
		{TrackID: "S", At: t0},
		{TrackID: "", At: t0.Add(time.Minute)},
		{TrackID: "Z", At: time.Time{}},
		{TrackID: "A", At: t0.Add(2 * time.Minute)},
	}
	got := Rank(plays, seeds("S"), opts(10))
	want := []string{"A"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankSessionGapSplitsSessions(t *testing.T) {
	// 31 minutes between S and A is past the 30 minute gap.
	plays := []mixes.Play{
		{TrackID: "S", At: t0},
		{TrackID: "A", At: t0.Add(31 * time.Minute)},
		{TrackID: "B", At: t0.Add(-10 * time.Minute)},
	}
	got := Rank(plays, seeds("S"), opts(10))
	want := []string{"B"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
