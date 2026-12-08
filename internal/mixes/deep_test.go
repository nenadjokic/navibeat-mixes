package mixes

import (
	"reflect"
	"testing"
	"time"
)

// #503931 "Deep library": genre and decade mixes can be topped up with songs
// from outside the candidate pool, and Never Played is a mix of songs owned
// and never played.

func TestMergeKeepsThePoolFirstAndAddsOnlyNewSongs(t *testing.T) {
	pool := []Track{{ID: "a", PlayCount: 9}, {ID: "b"}}
	extra := []Track{{ID: "b", PlayCount: 4}, {ID: "c"}, {ID: ""}, {ID: "c"}}
	got := Merge(pool, extra)
	if want := []Track{{ID: "a", PlayCount: 9}, {ID: "b"}, {ID: "c"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := Merge(pool, nil); !reflect.DeepEqual(got, pool) {
		t.Fatalf("nothing to add changed the pool: %+v", got)
	}
}

// The songs the listener plays still lead a genre radio; the top-up fills
// what the pool could not.
func TestAToppedUpGenreRadioLeadsWithWhatIsPlayed(t *testing.T) {
	pool := []Track{
		{ID: "p1", Artist: "A", Genre: "Jazz", PlayCount: 12},
		{ID: "p2", Artist: "B", Genre: "Jazz", PlayCount: 3},
	}
	extra := []Track{
		{ID: "x1", Artist: "C", Genre: "Jazz"},
		{ID: "x2", Artist: "D", Genre: "Jazz"},
		{ID: "x3", Artist: "E", Genre: "Rock"},
	}
	got := BuildForGenre(Merge(pool, extra), "Jazz", 30, 3).TrackIDs
	if want := []string{"p1", "p2", "x1", "x2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNeverPlayedTakesOnlySongsNeverPlayed(t *testing.T) {
	played := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tracks := []Track{
		{ID: "a", Artist: "A"},
		{ID: "b", Artist: "B", PlayCount: 1, LastPlayed: played},
		{ID: "c", Artist: "C", LastPlayed: played}, // a count of 0 with a play date is still played
		{ID: "d", Artist: "D"},
	}
	sel := BuildNeverPlayed(tracks, 5, 30, 3)
	got := map[string]bool{}
	for _, id := range sel.TrackIDs {
		got[id] = true
	}
	if len(got) != 2 || !got["a"] || !got["d"] {
		t.Fatalf("got %v, want a and d", sel.TrackIDs)
	}
	if sel.Slot != NeverPlayed {
		t.Fatalf("slot = %q", sel.Slot)
	}
}

func TestNeverPlayedIsStableForADayChangesWithItAndCapsAnArtist(t *testing.T) {
	var tracks []Track
	for i := 0; i < 40; i++ {
		tracks = append(tracks, Track{ID: "t" + string(rune('A'+i%26)) + string(rune('a'+i/26)), Artist: "Artist " + string(rune('A'+i%8))})
	}
	one := BuildNeverPlayed(tracks, 100, 10, 2).TrackIDs
	again := BuildNeverPlayed(tracks, 100, 10, 2).TrackIDs
	next := BuildNeverPlayed(tracks, 101, 10, 2).TrackIDs
	if !reflect.DeepEqual(one, again) {
		t.Fatal("the same day gave two different mixes")
	}
	if reflect.DeepEqual(one, next) {
		t.Fatal("the next day gave the same mix")
	}
	if len(one) != 10 {
		t.Fatalf("got %d tracks, want 10", len(one))
	}
	byID := map[string]string{}
	for _, tr := range tracks {
		byID[tr.ID] = tr.Artist
	}
	per := map[string]int{}
	for _, id := range one {
		per[byID[id]]++
		if per[byID[id]] > 2 {
			t.Fatalf("%s has more than 2 tracks in %v", byID[id], one)
		}
	}
}
