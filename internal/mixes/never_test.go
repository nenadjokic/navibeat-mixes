package mixes

import (
	"reflect"
	"testing"
)

// #503931: "never in a mix". Three optional lists, all empty by default.

func neverPool() []Track {
	return []Track{
		{ID: "a", Artist: "Raffi", Genre: "Children"},
		{ID: "b", Artist: " raffi ", Genres: []string{"Folk", "Kids"}},
		{ID: "c", Artist: "Mariah Carey", Genres: []string{"Pop", "Christmas"}},
		{ID: "d", Artist: "Nick Drake", Genre: "Folk", Rating: 5},
		{ID: "e", Artist: "Nick Drake", Genre: "Folk", Rating: 2},
		{ID: "f", Artist: "Nick Drake", Genre: "Folk", Rating: 1},
		{ID: "g", Artist: "Nick Drake", Genre: "Folk"},
	}
}

func ids(tracks []Track) []string {
	out := make([]string, 0, len(tracks))
	for _, t := range tracks {
		out = append(out, t.ID)
	}
	return out
}

func TestNeverEmptyChangesNothing(t *testing.T) {
	in := neverPool()
	if got := ApplyNever(in, Never{}); !reflect.DeepEqual(got, in) {
		t.Fatalf("an empty Never changed the pool: %v", ids(got))
	}
	if !(Never{}).Empty() {
		t.Fatal("the zero Never should be Empty")
	}
}

func TestNeverArtistsIgnoresCaseAndSpaces(t *testing.T) {
	got := ids(ApplyNever(neverPool(), Never{Artists: []string{" RAFFI"}}))
	if want := []string{"c", "d", "e", "f", "g"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Any of a track's genres is enough, the multi-value list included.
func TestNeverGenresMatchesAnyGenreOfTheTrack(t *testing.T) {
	got := ids(ApplyNever(neverPool(), Never{Genres: []string{"christmas", "Kids", "Children"}}))
	if want := []string{"d", "e", "f", "g"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// "At or below 2 stars" drops the 1 and 2 star songs. A song with no rating
// has not been judged and stays.
func TestNeverRatingKeepsUnratedSongs(t *testing.T) {
	got := ids(ApplyNever(neverPool(), Never{MaxRating: 2}))
	if want := []string{"a", "b", "c", "d", "g"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNeverAllows(t *testing.T) {
	n := Never{Artists: []string{"Raffi"}, MaxRating: 1}
	if n.Allows(Track{Artist: "raffi"}) || n.Allows(Track{Rating: 1}) {
		t.Fatal("a refused track was allowed")
	}
	if !n.Allows(Track{Artist: "Nick Drake", Rating: 2}) {
		t.Fatal("an ordinary track was refused")
	}
}
