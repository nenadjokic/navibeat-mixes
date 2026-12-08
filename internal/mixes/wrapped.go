package mixes

import (
	"sort"
	"strconv"
	"time"
)

// Wrapped is the yearly recap: the tracks a user actually played most, ranked.
//
// It is never built from the library's play counts. A library play count is
// all-time and includes every year, and a recap named after one year must
// hold that year. PlanWrapped picks the count: the server's own play history
// from 1 January when this build can read it, the collector's counter for the
// year otherwise.

// WrappedOptions controls the recap.
type WrappedOptions struct {
	// Plays maps a track id to how many plays the collector observed.
	Plays map[string]int
	// Size caps the recap.
	Size int
	// MaxPerArtist stops one artist owning the whole year.
	MaxPerArtist int
}

// BuildWrapped ranks tracks by observed plays.
func BuildWrapped(tracks []Track, opt WrappedOptions) Selection {
	scored := make([]scoredTrack, 0, len(tracks))
	for _, t := range tracks {
		n := opt.Plays[t.ID]
		if n <= 0 {
			continue
		}
		scored = append(scored, scoredTrack{track: t, score: n})
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].track.ID < scored[j].track.ID
	})

	return Selection{
		Slot:     Slot("wrapped"),
		Mode:     ModeAffinity, // it is built entirely from observed listening
		TrackIDs: takeIDsCapped(scored, opt.Size, opt.MaxPerArtist),
	}
}

// WrappedName is the playlist name for a given year. This is the one place a
// playlist name legitimately carries variable data, because a new year really
// is a new playlist: last year's recap should stay on the shelf rather than
// being overwritten by this year's.
func WrappedName(year int) string {
	return "Wrapped " + strconv.Itoa(year)
}

// WrappedSlot is the slot key used in the machine line, kept distinct per year
// so a client can tell two recaps apart.
func WrappedSlot(year int) string {
	return "wrapped-" + strconv.Itoa(year)
}

// YearOf returns the calendar year of a time, in server local time.
func YearOf(t time.Time) int { return t.Year() }

// WrappedInput is everything PlanWrapped needs.
type WrappedInput struct {
	Tracks []Track
	// Year is the calendar year the recap is named after.
	Year int
	// From is 1 January 00:00 of that year on the server's clock. A play
	// before it is last year's and is left out of the history count.
	From time.Time
	// Counted is the collector's own count for the year
	// (collector.State.PlaysInYear), used when there is no history.
	Counted map[string]int
	// History is the server's play history from From to now, nil when this
	// build does not read it.
	History      *PlayHistory
	Size         int
	MaxPerArtist int
}

// WrappedClassicDescription is the sentence Wrapped has carried since it was
// added. It stays for the collector's count in the plugin's first year, when
// "since the plugin was installed" and "this year" are the same thing.
const WrappedClassicDescription = "NaviBeat Mixes: your most played, since the plugin was installed. Grows through the year."

// wrappedFirstYear is collector.LegacyYear, repeated here because this
// package cannot import the collector (the collector imports this one).
const wrappedFirstYear = 2026

// PlanWrapped ranks the year's recap and picks the description that tells the
// truth about where the count came from (#503931).
//
// With a readable history the count is every play from 1 January on, deduped
// with the collector's rule, so the recap also covers the months before the
// plugin was installed. Without one, or when the read failed, it is the
// collector's counter for the year, which a new year starts empty.
func PlanWrapped(in WrappedInput) (Selection, string) {
	plays := in.Counted
	human := WrappedClassicDescription
	if in.Year != wrappedFirstYear {
		human = "NaviBeat Mixes: your most played of " + strconv.Itoa(in.Year) + ", as counted by the plugin. Grows through the year."
	}
	if in.History != nil && in.History.Err == nil {
		durations := make(map[string]time.Duration, len(in.Tracks))
		for _, t := range in.Tracks {
			if t.Duration > 0 {
				durations[t.ID] = t.Duration
			}
		}
		inYear := make([]Play, 0, len(in.History.Plays))
		for _, p := range in.History.Plays {
			if p.At.Before(in.From) {
				continue
			}
			inYear = append(inYear, p)
		}
		plays = map[string]int{}
		for id, t := range TallyPlays(inYear, durations) {
			plays[id] = t.Count
		}
		human = "NaviBeat Mixes: your most played songs of " + strconv.Itoa(in.Year) + ", from Navidrome's own play history. Grows through the year."
	}
	sel := BuildWrapped(in.Tracks, WrappedOptions{Plays: plays, Size: in.Size, MaxPerArtist: in.MaxPerArtist})
	sel.Slot = Slot(WrappedSlot(in.Year))
	return sel, human
}
