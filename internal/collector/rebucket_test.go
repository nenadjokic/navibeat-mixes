package collector

import (
	"testing"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// #503931: every play before 0.9.35 was bucketed on the plugin's own clock,
// which is UTC whatever the server's zone is. Once the server's offset is
// known the stored counts are moved to it: hours exactly, and the four slots
// by whole slots (a slot is six hours wide, so each old slot goes to the
// slot that covers most of it).

func TestRebucketMovesHoursByTheOffset(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)})
	if !s.Rebucket(-480) {
		t.Fatal("Rebucket reported no change")
	}
	if s.Hours[8] != 1 || s.Hours[16] != 0 {
		t.Fatalf("16:00 UTC should read 08:00 in UTC-8, hours = %v", s.Hours)
	}
	if s.Offset != -480 {
		t.Fatalf("Offset = %d", s.Offset)
	}
}

func TestRebucketMovesSlotsToTheOneThatCoversMostOfThem(t *testing.T) {
	// 16:00 UTC is an afternoon play on a UTC clock and 08:00, a morning
	// play, in California.
	s := NewState()
	s.Accept(Event{TrackID: "a", At: time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)})
	s.Rebucket(-480)
	if got := s.Tracks["a"]; got[string(mixes.Morning)] != 1 || len(got) != 1 {
		t.Fatalf("slots = %v, want morning:1", got)
	}
	// UTC+6: 06:00 UTC, a morning play in UTC, is noon there.
	s = NewState()
	s.Accept(Event{TrackID: "b", At: time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)})
	s.Rebucket(360)
	if got := s.Tracks["b"]; got[string(mixes.Afternoon)] != 1 || len(got) != 1 {
		t.Fatalf("slots = %v, want afternoon:1", got)
	}
}

// One or two hours off leaves every slot mostly where it was, so only the
// hours move. This is Central Europe, where nobody noticed the shift.
func TestRebucketASmallOffsetKeepsTheSlots(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)})
	s.Rebucket(60)
	if got := s.Tracks["a"]; got[string(mixes.Morning)] != 1 {
		t.Fatalf("slots = %v, want morning:1", got)
	}
	if s.Hours[9] != 1 {
		t.Fatalf("hours = %v, want the play at 09", s.Hours)
	}
}

func TestRebucketIsDoneOnceAndUndoneByGoingBack(t *testing.T) {
	s := NewState()
	s.Accept(Event{TrackID: "a", At: time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)})
	s.Rebucket(-480)
	if s.Rebucket(-480) {
		t.Fatal("the same offset twice moved the counts again")
	}
	// Daylight saving: an hour forward, then an hour back.
	s.Rebucket(-420)
	s.Rebucket(-480)
	if s.Hours[8] != 1 || s.Tracks["a"][string(mixes.Morning)] != 1 {
		t.Fatalf("after +1h and -1h: hours %v slots %v", s.Hours, s.Tracks["a"])
	}
	data, _ := s.Marshal()
	if Unmarshal(data).Offset != -480 {
		t.Fatal("the offset did not survive a round trip")
	}
}

// A play is bucketed by the hour its time reads, so a caller that hands in
// the server's local time gets local buckets.
func TestAcceptBucketsByTheTimeAsGiven(t *testing.T) {
	s := NewState()
	local := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC).In(time.FixedZone("host", -8*3600))
	s.Accept(Event{TrackID: "a", At: local})
	if s.Hours[8] != 1 || s.Tracks["a"][string(mixes.Morning)] != 1 {
		t.Fatalf("hours %v slots %v, want 08 and morning", s.Hours, s.Tracks["a"])
	}
}
