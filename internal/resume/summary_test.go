package resume

import "testing"

// #503931: one line per user per run that says what happened. Issue #4's
// reporter wrote "I don't see any useful info in the logs"; the parts were
// there, as separate lines spread over as many host calls as the run took.

func TestSummaryCountsWrittenLeftAloneAndFailed(t *testing.T) {
	l := NewLedger("2026-12-08")
	plan := []string{"morning", "rediscover", "onrepeat", "decade-1960", "newmusic"}
	l.MarkSlotDone("ana", "morning")
	l.MarkSlotDone("ana", "newmusic")
	l.MarkSlotDone("ana", "rediscover")
	l.NoteSmall("ana", "rediscover", "Rediscover 4 of 10 tracks")
	l.MarkSlotDone("ana", "decade-1960")
	l.NoteSmall("ana", "decade-1960", "1960s 8 of 10 tracks")
	// onrepeat failed: never marked done.
	got := l.Summary("ana", plan)
	want := "2 mixes written, 2 left alone (Rediscover 4 of 10 tracks, 1960s 8 of 10 tracks), 1 could not be written"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestSummaryOfACleanRunIsShort(t *testing.T) {
	l := NewLedger("2026-12-08")
	l.MarkSlotDone("ana", "morning")
	if got := l.Summary("ana", []string{"morning"}); got != "1 mix written" {
		t.Fatalf("got %q", got)
	}
	if got := l.Summary("ana", nil); got != "0 mixes written" {
		t.Fatalf("got %q", got)
	}
}

// The notes ride in the ledger, so a run that took three host calls still
// reports the mix its first call left alone, and a re-roll starts clean.
func TestSmallNotesSurviveTheStoreAndAResetForgetsThem(t *testing.T) {
	l := NewLedger("2026-12-08")
	l.MarkSlotDone("ana", "rediscover")
	l.NoteSmall("ana", "rediscover", "Rediscover 4 of 10 tracks")
	l.MarkSlotDone("bo", "rediscover")
	l.NoteSmall("bo", "rediscover", "Rediscover 1 of 10 tracks")
	back := Decode(l.Encode(), "2026-12-08")
	if got := back.Summary("ana", []string{"rediscover"}); got != "0 mixes written, 1 left alone (Rediscover 4 of 10 tracks)" {
		t.Fatalf("after the store: %q", got)
	}
	back.ResetUser("ana")
	back.MarkSlotDone("ana", "rediscover")
	if got := back.Summary("ana", []string{"rediscover"}); got != "1 mix written" {
		t.Fatalf("after a reset: %q", got)
	}
	if got := back.Summary("bo", []string{"rediscover"}); got != "0 mixes written, 1 left alone (Rediscover 1 of 10 tracks)" {
		t.Fatalf("the other user lost its note: %q", got)
	}
	// A ledger stored before notes existed still decodes.
	if Decode([]byte(`{"day":"2026-12-08","done":{"ana|morning":true}}`), "2026-12-08").Summary("ana", []string{"morning"}) != "1 mix written" {
		t.Fatal("an older ledger did not decode")
	}
}
