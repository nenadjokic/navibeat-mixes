// Package mixes holds the selection logic: given a library and what is known
// about a user's listening, decide which tracks go into which mix.
//
// Everything here is pure. It takes data in and returns track ids out, with no
// network, no host calls, and no clock of its own. That is deliberate: it is
// the part most likely to be wrong, so it has to be the part that is easiest
// to test.
package mixes

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// Slot is one time-of-day window.
type Slot string

const (
	Morning    Slot = "morning"
	Afternoon  Slot = "afternoon"
	Evening    Slot = "evening"
	Night      Slot = "night"
	Rediscover Slot = "rediscover"
)

// TimeSlots are the four time-of-day mixes, in day order.
var TimeSlots = []Slot{Morning, Afternoon, Evening, Night}

// SlotForHour maps an hour of the day (0 to 23, server local time) onto a
// slot. Night wraps midnight, which is the only reason this is not a simple
// range check.
func SlotForHour(hour int) Slot {
	switch {
	case hour >= 5 && hour < 11:
		return Morning
	case hour >= 11 && hour < 17:
		return Afternoon
	case hour >= 17 && hour < 23:
		return Evening
	default:
		return Night
	}
}

// Mode records how a mix was built, and is shown to the user in the playlist
// description. Someone whose mixes are not yet personal deserves to know that
// is why, rather than concluding the feature does not work.
type Mode string

const (
	// ModeFallback means there is not enough observed listening yet, so the
	// mix is built from popularity and recency.
	ModeFallback Mode = "fallback"
	// ModeAffinity means the mix used the user's own hour-of-day histogram.
	ModeAffinity Mode = "affinity"
)

// Track is the subset of a song this package reasons about.
type Track struct {
	ID     string
	Title  string
	Artist string
	// Genre is the legacy single-value Subsonic field, kept because every
	// server still sends it and some send nothing else.
	Genre string
	// Genres is OpenSubsonic's `genres` array, which exists precisely because
	// a track has more than one. A track tagged "Hip-Hop; Funk" reports only
	// "Hip-Hop" in the legacy field, so a Funk radio built from `Genre` alone
	// silently skipped it. That is issue #1 from Sly777: a genre radio named
	// Funk that contained one artist, on a library full of funk.
	Genres    []string
	Year      int
	PlayCount int
	// LastPlayed is the zero time when the track has never been played.
	LastPlayed time.Time
	// Added is when the file entered the library, from Subsonic's `created`.
	// Zero when the server did not send one, which callers read as "unknown"
	// and fall back from rather than treating as very old.
	Added time.Time
	// Released is when the music itself came out, from the release date tags
	// the server carries on the album (OpenSubsonic `originalReleaseDate`,
	// then `releaseDate`) or, failing those, the plain `year`. A year-only
	// date is 1 January of that year. Zero when nothing was tagged, which the
	// released order reads as "unknown" and sorts behind every known date.
	Released time.Time
	Starred  bool
	// Rating is the user's own star rating, 1 to 5, from Subsonic's
	// `userRating`. Zero when the song was never rated. Only the "skip songs
	// rated at or below N stars" setting reads it (Never).
	Rating int
	// Duration is the track's length, from Subsonic's `duration`. Zero when
	// unknown. Only On Repeat reads it, to dedup the server's play history
	// with the collector's max(60s, duration) rule.
	Duration time.Duration
}

// AllGenres is every genre this track carries, trimmed and without blanks.
//
// Prefers the OpenSubsonic array and falls back to the legacy single value, so
// a server that sends only `genre` behaves exactly as before. Everything that
// reasons about genre goes through here, so there is one answer to "what is
// this track's genre" rather than six.
func (t Track) AllGenres() []string {
	source := t.Genres
	if len(source) == 0 {
		source = []string{t.Genre}
	}
	out := make([]string, 0, len(source))
	seen := make(map[string]bool, len(source))
	for _, g := range source {
		g = strings.TrimSpace(g)
		if g == "" || seen[strings.ToLower(g)] {
			continue
		}
		seen[strings.ToLower(g)] = true
		out = append(out, g)
	}
	return out
}

// HasGenre is the membership test the radios need, case-insensitive.
func (t Track) HasGenre(genre string) bool {
	genre = strings.TrimSpace(genre)
	if genre == "" {
		return false
	}
	for _, g := range t.AllGenres() {
		if strings.EqualFold(g, genre) {
			return true
		}
	}
	return false
}

// sharesAnyGenre reports whether the track sits in any of the given genres,
// which are already lower-cased by the caller.
func (t Track) sharesAnyGenre(set map[string]bool) bool {
	for _, g := range t.AllGenres() {
		if set[strings.ToLower(g)] {
			return true
		}
	}
	return false
}

// SlotAffinity is how often a track was played inside each slot, accumulated
// by the collector. Absent entries simply score zero.
type SlotAffinity map[string]map[Slot]int

// Selection is the result of building one mix.
type Selection struct {
	Slot Slot
	Mode Mode
	// Relaxed reports that the preferred age window could not fill the mix and
	// a wider one was used, so the description can be honest about it.
	Relaxed  bool
	TrackIDs []string
	// Featured names the artists a Daily Mix is built around, the anchor first,
	// so its description can name them. Only artists that got at least one
	// track into the mix are listed. Empty for every other mix.
	Featured []string
}

// RediscoverOptions controls the Rediscover mix.
type RediscoverOptions struct {
	// Now is passed in rather than read from a clock so tests are stable.
	Now time.Time
	// MinAge is how long ago a track must last have been played.
	MinAge time.Duration
	// RecentGrace excludes anything played inside this window, so a track the
	// user just returned to is not immediately offered back to them.
	RecentGrace time.Duration
	// MinPlayCount is the play count that makes an unstarred track eligible.
	MinPlayCount int
	// Size caps the result.
	Size int
	// RelaxFloor is how recent is too recent to ever count as forgotten, no
	// matter how little else the library offers.
	RelaxFloor time.Duration
	// MinUseful is how many candidates make a mix worth building. Below this
	// the window widens rather than shipping a stub.
	MinUseful int
}

// BuildRediscover selects tracks the user clearly liked and has not heard in a
// long time. This mix needs no learning period, because last-played and play
// count are exposed per song from the moment the plugin is installed, which is
// what makes the plugin useful on the day it is installed rather than a month
// later.
//
// THE AGE THRESHOLD IS A PREFERENCE, NOT A GATE, and that was a real bug.
// A fixed "six months untouched" rule assumes a library big enough or a
// listener idle enough to have six-month-old favourites. Measured on an active
// library of 249 starred tracks, the OLDEST last play was 100 days: the default
// produced zero candidates and the user got no playlist at all, with nothing on
// screen to explain why.
//
// So the threshold is tried first, and if it cannot fill a mix the window
// relaxes to whatever the library can actually offer, down to RelaxFloor. The
// caller is told which happened (`Relaxed`) so the description can say so
// rather than quietly pretending the preference was met.
func BuildRediscover(tracks []Track, opt RediscoverOptions) Selection {
	eligible, relaxed := rediscoverPool(tracks, opt)
	return Selection{
		Slot:     Rediscover,
		Mode:     ModeFallback, // Rediscover never needs the histogram.
		Relaxed:  relaxed,
		TrackIDs: takeIDs(eligible, opt.Size),
	}
}

// rediscoverPool applies the preferred age window, then widens it if that
// cannot fill a mix. Returns the candidates and whether widening was needed.
func rediscoverPool(tracks []Track, opt RediscoverOptions) ([]Track, bool) {
	windows := []time.Duration{opt.MinAge}
	// Halve the window until it reaches the floor. Below the floor a track is
	// simply not forgotten yet, and offering it back would make the mix feel
	// like a shuffle of this week's listening.
	for w := opt.MinAge / 2; w >= opt.RelaxFloor && w > 0; w /= 2 {
		windows = append(windows, w)
	}
	if opt.RelaxFloor > 0 {
		windows = append(windows, opt.RelaxFloor)
	}

	for i, window := range windows {
		var out []Track
		for _, t := range tracks {
			if t.LastPlayed.IsZero() {
				// Never played is not rediscovery, it is discovery.
				continue
			}
			if !t.Starred && t.PlayCount < opt.MinPlayCount {
				continue
			}
			if opt.Now.Sub(t.LastPlayed) < window {
				continue
			}
			out = append(out, t)
		}
		sortOldestFirst(out)
		if len(out) >= opt.MinUseful || i == len(windows)-1 {
			return out, i > 0
		}
	}
	return nil, true
}

func sortOldestFirst(tracks []Track) {
	sort.Slice(tracks, func(i, j int) bool {
		if !tracks[i].LastPlayed.Equal(tracks[j].LastPlayed) {
			return tracks[i].LastPlayed.Before(tracks[j].LastPlayed)
		}
		return tracks[i].ID < tracks[j].ID
	})
}

// TimeMixOptions controls one time-of-day mix.
type TimeMixOptions struct {
	Slot Slot
	// Affinity is the per-track slot histogram. Empty means fallback.
	Affinity SlotAffinity
	// EventCount is how many plays have been observed for this user overall.
	EventCount int
	// MinEventsForAffinity is the threshold to leave fallback mode.
	MinEventsForAffinity int
	// Size caps the result.
	Size int
	// MaxPerArtist stops one artist from filling the mix. A mix of thirty
	// tracks by the same artist is an album, not a mix.
	MaxPerArtist int
	// Day is the rotation index (DayIndex(now)). Zero means no rotation:
	// the plain top of the ranking, which is what every test and every
	// caller before 0.9.3 got.
	//
	// 0.9.3 (Nenad, 2026-08-21: "morning miks mi je i dalje isti"): the
	// nightly run rewrote the mix with the SAME thirty tracks, because the
	// ranking is deterministic and his listening had not moved. Refreshed
	// but identical reads as not refreshed. So the mix now draws from a
	// pool of the top PoolFactor*Size tracks for the slot, keeps the
	// strongest Anchors every day, and rotates the rest by day, so each
	// morning is a different slice of what he actually plays in the morning.
	Day int
}

// Anchors is how many of the strongest tracks stay in the mix every day.
const Anchors = 5

// PoolFactor times Size is how deep the rotation reaches into the ranking.
// Three keeps every pick inside music that genuinely belongs to the slot;
// deeper would start surfacing tracks that scored on a single play.
const PoolFactor = 3

// BuildTimeMix selects tracks for one time-of-day slot.
//
// Two modes, and which one ran is reported back so the description can say so.
// Below the threshold there is not enough evidence to claim a track suits a
// time of day, so the mix falls back to popularity and recency instead of
// inventing a personalisation it cannot support.
func BuildTimeMix(tracks []Track, opt TimeMixOptions) Selection {
	mode := ModeFallback
	if opt.EventCount >= opt.MinEventsForAffinity && len(opt.Affinity) > 0 {
		mode = ModeAffinity
	}

	scored := make([]scoredTrack, 0, len(tracks))
	for _, t := range tracks {
		s := score(t, opt.Slot, opt.Affinity, mode)
		if s <= 0 {
			continue
		}
		scored = append(scored, scoredTrack{track: t, score: s})
	}

	sortScored(scored)

	ordered := rotateDaily(scored, opt.Size, opt.Day)
	if mode == ModeFallback && opt.Day > 0 {
		ordered = shuffleForSlot(scored, opt.Size, opt.Slot, opt.Day)
	}

	return Selection{
		Slot:     opt.Slot,
		Mode:     mode,
		TrackIDs: takeIDsCapped(ordered, opt.Size, opt.MaxPerArtist),
	}
}

// shuffleForSlot is the fallback ordering: the slot's pool (the top
// PoolFactor*Size of the popularity ranking) in an order seeded by the slot
// AND the day, followed by the rest of the ranking so the artist cap can still
// top the mix up.
//
// 0.9.29 (#503489, Bobby: "all playlists are pretty much the same songs
// slightly reshuffled"). The fallback score has no time-of-day term, because
// below the threshold there is no evidence of one, and every slot got the
// same Day. So rotateDaily handed Morning, Afternoon, Evening and Night the
// same pool, the same anchors and the same window: one list under four names.
// Each slot now draws its own slice of the same most played music, and the
// seed holds for the whole day, so a refresh on the same day writes the same
// mix. No shared anchors here: in fallback the anchors were simply the five
// most played tracks, identical in every slot, which is part of what made the
// four read as one.
//
// The affinity path never comes here; it keeps rotateDaily exactly as before.
func shuffleForSlot(scored []scoredTrack, size int, slot Slot, day int) []scoredTrack {
	if size <= 0 || len(scored) == 0 {
		return scored
	}
	poolLen := min(len(scored), size*PoolFactor)
	type keyed struct {
		s   scoredTrack
		key uint64
	}
	pool := make([]keyed, poolLen)
	prefix := string(slot) + "|" + strconv.Itoa(day) + "|"
	for i, s := range scored[:poolLen] {
		pool[i] = keyed{s: s, key: fnv64a(prefix + s.track.ID)}
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].key != pool[j].key {
			return pool[i].key < pool[j].key
		}
		return pool[i].s.track.ID < pool[j].s.track.ID
	})
	out := make([]scoredTrack, 0, len(scored))
	for _, k := range pool {
		out = append(out, k.s)
	}
	return append(out, scored[poolLen:]...)
}

// fnv64a is FNV-1a, written out so the seed is the same on every build
// target and every Go version (map order or math/rand would not be).
func fnv64a(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

// rotateDaily reorders a ranked list so the day's pick is the anchors, then a
// day-rotated window of the rest of the pool, then whatever is left of the
// pool in rank order (so the artist cap can top the mix up without leaving
// the pool). Day 0, or a ranking too short to rotate, returns it unchanged.
func rotateDaily(scored []scoredTrack, size, day int) []scoredTrack {
	if day <= 0 || size <= 0 || len(scored) <= size {
		return scored
	}
	pool := scored[:min(len(scored), size*PoolFactor)]
	anchors := pool[:min(Anchors, len(pool))]
	rest := pool[len(anchors):]
	window := Rotate(rest, day, size-len(anchors))
	picked := map[string]bool{}
	for _, s := range window {
		picked[s.track.ID] = true
	}
	out := make([]scoredTrack, 0, len(pool))
	out = append(out, spreadAnchors(anchors, window, day)...)
	for _, s := range rest {
		if !picked[s.track.ID] {
			out = append(out, s)
		}
	}
	return out
}

// spreadAnchors puts the day's anchors THROUGH the day's window instead of
// stacking all of them at the top.
//
// 0.9.5 (Nenad, 2026-08-24: "ovaj morning mix je identican od prvog dana").
// 0.9.3 was already working. Measured on his own server the same day: his
// morning pool is 165 tracks, and the mix was the five anchors followed by a
// contiguous window starting at rank 34, so 25 of the 30 tracks really did
// change overnight. What did not change was the part he looks at. The anchors
// went out first, in score order, so rows one to five of the playlist were the
// same five tracks in the same order every single day since the mix was
// created. A mix that rotates 25 tracks still reads as frozen when its visible
// head never moves.
//
// The anchors keep their job, which is to guarantee that the strongest tracks
// for the slot are always in the mix. They are simply no longer all parked at
// the top: one per band, and the whole pattern shifted by the day, so tomorrow
// opens on a different track.
func spreadAnchors(anchors, window []scoredTrack, day int) []scoredTrack {
	n := len(anchors) + len(window)
	if len(anchors) == 0 || n == 0 {
		out := make([]scoredTrack, 0, n)
		out = append(out, anchors...)
		return append(out, window...)
	}
	if len(anchors) > len(window) && len(window) > 0 {
		return spreadMinority(anchors, window, n)
	}
	out := make([]scoredTrack, n)
	filled := make([]bool, n)
	// Position i*n/len(anchors), not i*(n/len(anchors)): with integer step the
	// step falls to 1 once the anchors hold more than half the mix, and every
	// anchor then lands in one block at the top (issue #14, after 0.9.21, a
	// Daily Mix with few genre neighbours). When n divides evenly, as for the
	// time-of-day mixes and a normal Daily Mix, the positions are unchanged.
	for i, a := range anchors {
		p := (day + i*n/len(anchors)) % n
		for filled[p] {
			p = (p + 1) % n
		}
		out[p] = a
		filled[p] = true
	}
	w := 0
	for i := 0; i < n; i++ {
		if filled[i] || w >= len(window) {
			continue
		}
		out[i] = window[w]
		w++
		filled[i] = true
	}
	// A slot the window could not fill is compacted away rather than left as
	// a zero-value track that would reach the playlist as an empty id.
	packed := out[:0]
	for i, s := range out {
		if filled[i] {
			packed = append(packed, s)
		}
	}
	return packed
}

type scoredTrack struct {
	track Track
	score int
}

func score(t Track, slot Slot, aff SlotAffinity, mode Mode) int {
	if mode == ModeAffinity {
		// Plays inside this slot are the whole point, so they dominate. A
		// small share of overall popularity breaks ties between tracks with
		// equal slot evidence.
		inSlot := aff[t.ID][slot]
		if inSlot == 0 {
			return 0
		}
		return inSlot*10 + min(t.PlayCount, 10)
	}
	// Fallback: popularity, with a nudge for anything explicitly loved.
	s := t.PlayCount
	if t.Starred {
		s += 3
	}
	return s
}

// FilterGenres drops tracks whose genre carries no information: an explicit
// denylist, plus any genre covering more than `threshold` of the library.
// The second rule matters more than it looks. A real library had one genre on
// 15316 of 15520 tracks, an artifact of a tagging tool, and selecting on it
// would have been the same as selecting at random while looking deliberate.
func FilterGenres(tracks []Track, denylist []string, threshold float64) []Track {
	if len(tracks) == 0 {
		return tracks
	}
	deny := make(map[string]bool, len(denylist))
	for _, g := range denylist {
		deny[strings.ToLower(strings.TrimSpace(g))] = true
	}

	counts := map[string]int{}
	for _, t := range tracks {
		for _, g := range t.AllGenres() {
			counts[strings.ToLower(g)]++
		}
	}
	total := float64(len(tracks))
	for g, n := range counts {
		if g != "" && float64(n)/total > threshold {
			deny[g] = true
		}
	}

	out := make([]Track, 0, len(tracks))
	for _, t := range tracks {
		// A track is kept, only its genre stops being usable as a signal.
		// Dropping the track entirely would empty the library on exactly the
		// servers this rule exists for.
		// Strip only the genres that carry no information, and keep the rest.
		// The old code blanked the whole track's genre when its ONE value was
		// denied, which on a multi-genre library threw away the useful values
		// alongside the useless one.
		kept := make([]string, 0, len(t.Genres))
		for _, g := range t.AllGenres() {
			if !deny[strings.ToLower(g)] {
				kept = append(kept, g)
			}
		}
		t.Genres = kept
		if len(kept) == 0 {
			t.Genre = ""
		} else {
			t.Genre = kept[0]
		}
		out = append(out, t)
	}
	return out
}

func takeIDs(tracks []Track, size int) []string {
	if size > 0 && len(tracks) > size {
		tracks = tracks[:size]
	}
	ids := make([]string, 0, len(tracks))
	for _, t := range tracks {
		ids = append(ids, t.ID)
	}
	return ids
}

// sortScored puts the highest scoring track first.
//
// ⛔ THIS IS WHAT MAKES A SCORE MEAN ANYTHING. takeIDsCapped walks the slice in
// the order it is given and never sorts, and seven builders handed it their
// candidates in POOL order after carefully computing a score for each one. So
// "Your Essentials: your most played of all time" was the first thirty played
// tracks that happened to come back from the album fetches, and a Daily Mix
// could open on a track that merely shared a genre with its anchor artist.
func sortScored(scored []scoredTrack) {
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		// Ties break on id so a run is reproducible: the same library and the
		// same history must produce the same playlist twice.
		return scored[i].track.ID < scored[j].track.ID
	})
}

func takeIDsCapped(scored []scoredTrack, size, maxPerArtist int) []string {
	return takeIDsCappedExcept(scored, size, maxPerArtist, "")
}

// takeIDsCappedExcept is takeIDsCapped with ONE artist held above the cap.
//
// `exempt` is an artist name, already lower-cased AND TRIMMED, that
// MaxPerArtist does not apply to. Only BuildDailyMix passes one, and it passes
// its own anchor.
//
// ⛔ A MIX WHOSE DESCRIPTION SAYS IT IS BUILT AROUND AN ARTIST CANNOT THEN
// ADMIT THREE OF THAT ARTIST'S TRACKS. Measured on SinTan1729's report (issue
// #4): an anchor holding 40 tracks in the candidate pool came out as a 3 track
// mix, because the default MaxPerArtist is 3 and the anchor's genre found no
// neighbours to widen with. Three is under minMixSize, so the playlist was
// never written at all and its number went missing from the user's library,
// which is how "Daily Mix" came to start at 2.
//
// The cap still applies to EVERY OTHER artist in the mix, which is the job it
// was added for: without it a single guest that happens to share the anchor's
// genre could crowd out everything else.
func takeIDsCappedExcept(scored []scoredTrack, size, maxPerArtist int, exempt string) []string {
	ids := make([]string, 0, size)
	perArtist := map[string]int{}
	for _, s := range scored {
		if size > 0 && len(ids) >= size {
			break
		}
		// The CAP BUCKET keeps the untrimmed key, so the ten callers that pass
		// no exemption bucket their artists exactly as they always did.
		key := strings.ToLower(s.track.Artist)
		// The EXEMPTION is trimmed, because it has to recognise the anchor the
		// same way BuildDailyMix scored it, and a tag editor that leaves a
		// leading space on half an artist's tracks is ordinary. Guarded on a
		// non-empty exempt so an artist tagged with nothing but spaces cannot
		// become accidentally exempt for the callers that pass nothing.
		exempted := exempt != "" && strings.ToLower(strings.TrimSpace(s.track.Artist)) == exempt
		if maxPerArtist > 0 && !exempted {
			if key != "" && perArtist[key] >= maxPerArtist {
				continue
			}
			perArtist[key]++
		}
		ids = append(ids, s.track.ID)
	}
	return ids
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// spreadMinority is spreadAnchors for the case the anchors hold most of the
// mix. The anchors still open the mix and keep their score order; the few
// other tracks are placed at even gaps between them, so no run of the anchor
// is longer than it has to be.
//
// Written for the 0.9.22 Daily Mix, whose anchor had few genre neighbours.
// Since 0.9.23 the Daily Mix is ordered by interleaveDailyMix (more.go) and
// never comes through here. The time-of-day mixes reach it only with a mixSize
// under 10 (five anchors against fewer window tracks), and a mix that small is
// never written (minMixSize), so in practice this path is idle; it stays so
// rotateDaily has an answer for every size rather than a special case.
func spreadMinority(anchors, window []scoredTrack, n int) []scoredTrack {
	isWindow := make([]bool, n)
	for j := range window {
		p := (j + 1) * n / (len(window) + 1)
		for p < n && isWindow[p] {
			p++
		}
		if p >= n {
			p = n - 1
			for isWindow[p] {
				p--
			}
		}
		isWindow[p] = true
	}
	out := make([]scoredTrack, 0, n)
	a, w := 0, 0
	for i := 0; i < n; i++ {
		if isWindow[i] {
			out = append(out, window[w])
			w++
		} else {
			out = append(out, anchors[a])
			a++
		}
	}
	return out
}
