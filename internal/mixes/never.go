package mixes

import "strings"

// Never is the listener's "never in a mix" choice (#503931): artists and
// genres that must not appear in any mix, and a star rating at or below
// which a song is left out. All three are empty by default, and an empty
// Never changes nothing.
//
// It is not the genre denylist. FilterGenres keeps the track and only stops
// its genre from being used as a signal; Never removes the track, which is
// what somebody with audiobooks, children's music or a Christmas folder in
// the library is asking for.
type Never struct {
	// Artists are matched against the track's artist, ignoring case and
	// surrounding spaces.
	Artists []string
	// Genres are matched against every genre the track carries.
	Genres []string
	// MaxRating drops a song the user rated at or below it. 0 is off. A song
	// with no rating has not been judged and always stays.
	MaxRating int
}

// Empty reports whether nothing is refused.
func (n Never) Empty() bool {
	return len(n.Artists) == 0 && len(n.Genres) == 0 && n.MaxRating <= 0
}

// Allows reports whether a track may go into a mix.
func (n Never) Allows(t Track) bool {
	if n.MaxRating > 0 && t.Rating > 0 && t.Rating <= n.MaxRating {
		return false
	}
	artist := strings.TrimSpace(t.Artist)
	for _, a := range n.Artists {
		if a = strings.TrimSpace(a); a != "" && strings.EqualFold(a, artist) {
			return false
		}
	}
	for _, g := range n.Genres {
		if t.HasGenre(g) {
			return false
		}
	}
	return true
}

// ApplyNever returns the tracks that may go into a mix. With an empty Never
// it returns the slice it was given, untouched.
func ApplyNever(tracks []Track, n Never) []Track {
	if n.Empty() {
		return tracks
	}
	out := make([]Track, 0, len(tracks))
	for _, t := range tracks {
		if n.Allows(t) {
			out = append(out, t)
		}
	}
	return out
}
