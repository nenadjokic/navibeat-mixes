package collector

import (
	"testing"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// #503931: on the 0.64 file the time-of-day mixes do not have to wait weeks.
// A listener the collector has seen too little of is seeded, once, from the
// server's own play history, with the collector's own dedup rule.

func hist(id string, day, hour, min int) mixes.Play {
	return mixes.Play{TrackID: id, At: time.Date(2026, 11, day, hour, min, 0, 0, time.UTC)}
}

func TestNeedsSeedOnlyBelowTheThresholdAndOnlyOnce(t *testing.T) {
	s := NewState()
	if !s.NeedsSeed(150) {
		t.Fatal("an empty state should ask for a seed")
	}
	s.Events = 150
	if s.NeedsSeed(150) {
		t.Fatal("a state at the threshold must be left alone")
	}
	s.Events = 3
	s.Seed(nil, nil, time.UTC)
	if s.NeedsSeed(150) {
		t.Fatal("a state seeded once must not be seeded again")
	}
}

func TestSeedBucketsHistoryByTheLocalHour(t *testing.T) {
	s := NewState()
	loc := time.FixedZone("host", -8*3600)
	s.Offset = -480
	// 16:00 UTC is 08:00 in UTC-8.
	s.Seed([]mixes.Play{hist("a", 1, 16, 0), hist("a", 2, 16, 0), hist("b", 2, 4, 0)}, nil, loc)
	if got := s.Affinity()["a"][mixes.Morning]; got != 2 {
		t.Fatalf("a in the morning = %d, want 2", got)
	}
	// 04:00 UTC on the 2nd is 20:00 on the 1st there.
	if got := s.Affinity()["b"][mixes.Evening]; got != 1 {
		t.Fatalf("b in the evening = %d, want 1", got)
	}
	if s.Events != 3 || s.Offset != -480 || !s.Seeded {
		t.Fatalf("events %d offset %d seeded %v", s.Events, s.Offset, s.Seeded)
	}
}

// The same rule as Accept: the same track inside max(60s, its duration) is
// one play, whatever order the history arrives in.
func TestSeedDedupsLikeTheCollector(t *testing.T) {
	s := NewState()
	var plays []mixes.Play
	for i := 0; i < 46; i++ {
		plays = append(plays, hist("stuck", 3, 9, 0))
	}
	// Newest first, the order the reader hands them over in.
	plays = append([]mixes.Play{hist("long", 3, 10, 6), hist("long", 3, 10, 0)}, plays...)
	s.Seed(plays, map[string]time.Duration{"long": 10 * time.Minute}, time.UTC)
	if s.Events != 2 {
		t.Fatalf("events = %d, want 2: one burst and one long track", s.Events)
	}
}

// The history holds what the collector saw too, so it replaces the few plays
// the collector had rather than being added on top of them.
func TestSeedReplacesTheCollectorsFewPlays(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: hist("a", 5, 8, 0).At})
	s.Seed([]mixes.Play{hist("a", 5, 8, 0), hist("a", 4, 8, 0), hist("b", 4, 21, 0)}, nil, time.UTC)
	if s.Events != 3 || s.Tracks["a"]["morning"] != 2 {
		t.Fatalf("events %d, a %v: the collector's play was counted twice", s.Events, s.Tracks["a"])
	}
	// And the next live play of the same track right away is still a repeat.
	if s.Accept(Event{TrackID: "a", At: hist("a", 5, 8, 0).At.Add(10 * time.Second)}) {
		t.Fatal("the dedup memory was lost in the seed")
	}
}

// A history that knows less than the collector does (the server kept no
// scrobbles) changes nothing, and is still not asked again.
func TestSeedKeepsTheCollectorWhenHistoryKnowsLess(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: hist("a", 5, 8, 0).At})
	s.Accept(Event{TrackID: "b", At: hist("b", 5, 9, 0).At})
	s.Seed([]mixes.Play{hist("c", 4, 8, 0)}, nil, time.UTC)
	if s.Events != 2 || s.Tracks["c"] != nil || !s.Seeded {
		t.Fatalf("events %d tracks %v seeded %v", s.Events, s.Tracks, s.Seeded)
	}
}

func TestSeededSurvivesARoundTrip(t *testing.T) {
	s := NewState()
	s.Seed(nil, nil, time.UTC)
	data, _ := s.Marshal()
	if !Unmarshal(data).Seeded {
		t.Fatal("Seeded was lost")
	}
}
