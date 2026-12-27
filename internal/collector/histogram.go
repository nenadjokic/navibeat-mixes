// Package collector turns play events into the histogram the time-of-day
// mixes are built from.
//
// It exists because the Subsonic API exposes only a track's LAST play, never
// the individual plays. Hour-of-day affinity cannot be derived from the API at
// all, so the only way to know that someone listens to a particular record in
// the morning is to watch the plays go past and remember.
//
// The state machine is small and lives here in pure form so it can be tested
// without a host, a database, or a clock.
package collector

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// Event is one observed play.
type Event struct {
	TrackID  string
	Artist   string
	At       time.Time
	Duration time.Duration
}

// State is everything the collector remembers for one user. It is stored as
// JSON in the host key-value store.
type State struct {
	// Hours counts plays by hour of day, 0 to 23.
	Hours [24]int `json:"hours"`
	// Weekdays counts plays by weekday, Sunday first.
	Weekdays [7]int `json:"weekdays"`
	// Tracks maps a track id to its per-slot counts.
	Tracks map[string]map[string]int `json:"tracks"`
	// Events is the total number of accepted plays, which is what decides
	// whether the mixes have enough evidence to leave fallback mode.
	Events int `json:"events"`
	// LastSeen is the last accepted play per track, kept only for dedup.
	LastSeen map[string]int64 `json:"lastSeen"`
	// Year and YearPlays count accepted plays per track inside ONE calendar
	// year, the newest one seen (#503931). Wrapped <year> is ranked by them.
	// Tracks above has no year in it, so a recap built from it was every play
	// since install under a name that says one year, and on 1 January a new
	// "Wrapped 2027" would have been born holding all of 2026. The first play
	// of a new year empties the counter.
	Year      int            `json:"year,omitempty"`
	YearPlays map[string]int `json:"yearPlays,omitempty"`
	// Offset is the clock the hour and slot counts above are expressed in,
	// in minutes east of UTC. 0 is the plugin's own clock, which is UTC on
	// every server (internal/clock), and is what every state stored before
	// 0.9.35 was counted in. See Rebucket.
	Offset int `json:"offset,omitempty"`
	// Seeded records that the server's play history has been read into this
	// state once (see Seed), so it is never read a second time.
	Seeded bool `json:"seeded,omitempty"`
}

// LegacyYear is the year every play belongs to in a state stored before the
// year counter existed. The plugin's first release was in July 2026 and the
// counter shipped in December 2026, so a state without one holds 2026 and
// nothing else. Unmarshal turns its totals into that year's count, which is
// what keeps Wrapped 2026 whole across the upgrade.
const LegacyYear = 2026

// NewState returns an empty state with its maps ready.
func NewState() *State {
	return &State{Tracks: map[string]map[string]int{}, LastSeen: map[string]int64{}}
}

// minDedupWindow is the floor for the duplicate window. Very short tracks
// would otherwise get a window so small that a burst of repeats all count.
const minDedupWindow = 60 * time.Second

// Accept records a play and reports whether it counted.
//
// DUPLICATE SUBMISSIONS ARE REAL AND MUST BE FILTERED. Measured on a live
// server, roughly a quarter of all scrobbles were duplicates, and one track
// arrived 46 times inside a single second. Feeding that straight into the
// histogram would let one stuck client decide what the user's morning sounds
// like. The rule: the same track from the same user inside
// max(60s, track duration) is the same play, not a new one.
func (s *State) Accept(e Event) bool {
	if e.TrackID == "" || e.At.IsZero() {
		return false
	}
	window := e.Duration
	if window < minDedupWindow {
		window = minDedupWindow
	}
	if last, ok := s.LastSeen[e.TrackID]; ok {
		if e.At.Sub(time.Unix(last, 0)) < window {
			return false
		}
	}

	s.LastSeen[e.TrackID] = e.At.Unix()
	s.Hours[e.At.Hour()]++
	s.Weekdays[int(e.At.Weekday())]++
	s.Events++

	slot := string(mixes.SlotForHour(e.At.Hour()))
	if s.Tracks[e.TrackID] == nil {
		s.Tracks[e.TrackID] = map[string]int{}
	}
	s.Tracks[e.TrackID][slot]++

	// A play stamped with an earlier year than the counter holds was submitted
	// late; it still counts above, and it is not this year's play.
	if y := e.At.Year(); y >= s.Year {
		if y > s.Year || s.YearPlays == nil {
			s.Year = y
			s.YearPlays = map[string]int{}
		}
		s.YearPlays[e.TrackID]++
	}
	return true
}

// NeedsSeed reports whether this listener should be seeded from the server's
// play history: the collector has seen fewer plays than the time-of-day mixes
// need, and the history has not been read before.
func (s *State) NeedsSeed(minEvents int) bool {
	return !s.Seeded && s.Events < minEvents
}

// Seed fills the state from the server's own play history (#503931), so a
// listener with months of plays in Navidrome gets personal time-of-day mixes
// on the first run instead of after weeks of the collector watching.
//
// The plays go through Accept, oldest first, read on the server's clock
// (loc), so they are bucketed and deduped by exactly the rule a live play is.
// The history also holds whatever the collector itself saw, so the result
// REPLACES the collector's counts rather than being added to them; it is
// taken only when it knows more plays than the collector does, which is
// every case but a server whose history is empty. Either way the state is
// marked, so the read happens once.
func (s *State) Seed(plays []mixes.Play, durations map[string]time.Duration, loc *time.Location) {
	s.Seeded = true
	sorted := make([]mixes.Play, 0, len(plays))
	for _, p := range plays {
		if p.TrackID != "" && !p.At.IsZero() {
			sorted = append(sorted, p)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })

	fresh := NewState()
	for _, p := range sorted {
		fresh.Accept(Event{TrackID: p.TrackID, At: p.At.In(loc), Duration: durations[p.TrackID]})
	}
	if fresh.Events <= s.Events {
		return
	}
	// Keep the newer dedup stamp per track, so a play the collector accepted
	// a moment ago is not accepted again.
	for id, at := range s.LastSeen {
		if at > fresh.LastSeen[id] {
			fresh.LastSeen[id] = at
		}
	}
	s.Hours, s.Weekdays, s.Tracks = fresh.Hours, fresh.Weekdays, fresh.Tracks
	s.Events, s.LastSeen = fresh.Events, fresh.LastSeen
	if fresh.Year >= s.Year {
		s.Year, s.YearPlays = fresh.Year, fresh.YearPlays
	}
}

// Rebucket moves the stored counts onto the server's clock once its offset
// from UTC is known, or has changed (#503931). It reports whether anything
// moved. The caller hands Accept local times from then on.
//
// Hours move exactly, by whole hours. A per-track count only says which of
// the four six-hour slots a play fell in, not the hour, so each slot moves
// as a whole to the slot that now covers most of it: an offset within three
// hours of UTC leaves the slots where they are (most of each one is still
// right), UTC-8 moves every slot back by one, and so on. That is the cheap
// correction; plays counted from here on are bucketed exactly.
//
// The shifts are taken as differences of rounded values, so a daylight
// saving hour forward and the hour back in autumn cancel out.
func (s *State) Rebucket(offset int) bool {
	if offset == s.Offset {
		return false
	}
	hours := roundDiv(offset, 60) - roundDiv(s.Offset, 60)
	slots := roundDiv(offset, 360) - roundDiv(s.Offset, 360)
	s.Offset = offset

	if h := mod(hours, 24); h != 0 {
		// The old counts are copied to a slice on purpose (#504184). Ranging
		// over the array itself, or moving into a second array, is valid Go
		// that wazero 1.12.0, Navidrome's plugin engine, compiles wrongly on
		// arm64: it stopped with "index out of range" and every run ended
		// here. make test-engine holds it.
		old := make([]int, len(s.Hours))
		copy(old, s.Hours[:])
		for i := range old {
			s.Hours[(i+h)%len(s.Hours)] = old[i]
		}
	}
	if k := mod(slots, len(mixes.TimeSlots)); k != 0 {
		for id, counts := range s.Tracks {
			moved := make(map[string]int, len(counts))
			for i, slot := range mixes.TimeSlots {
				if n := counts[string(slot)]; n > 0 {
					moved[string(mixes.TimeSlots[(i+k)%len(mixes.TimeSlots)])] = n
				}
			}
			s.Tracks[id] = moved
		}
	}
	return true
}

// roundDiv divides rounding to the nearest whole number, halves away from
// zero.
func roundDiv(a, b int) int {
	if a < 0 {
		return -((-a + b/2) / b)
	}
	return (a + b/2) / b
}

func mod(a, n int) int { return ((a % n) + n) % n }

// PlaysInYear returns the accepted plays per track inside that calendar year.
// Only the newest year seen is kept, so any other year is empty: a year
// nothing was played in yet, or one the counter has already left behind.
func (s *State) PlaysInYear(year int) map[string]int {
	out := map[string]int{}
	if year != s.Year {
		return out
	}
	for id, n := range s.YearPlays {
		out[id] = n
	}
	return out
}

// Affinity projects the stored counts into the shape the selection logic
// expects.
func (s *State) Affinity() mixes.SlotAffinity {
	out := make(mixes.SlotAffinity, len(s.Tracks))
	for id, slots := range s.Tracks {
		m := make(map[mixes.Slot]int, len(slots))
		for slot, n := range slots {
			m[mixes.Slot(slot)] = n
		}
		out[id] = m
	}
	return out
}

// TotalPlays returns observed plays per track, which is what the yearly recap
// is ranked by.
func (s *State) TotalPlays() map[string]int {
	out := make(map[string]int, len(s.Tracks))
	for id, slots := range s.Tracks {
		total := 0
		for _, n := range slots {
			total += n
		}
		out[id] = total
	}
	return out
}

// Prune keeps the state from growing without bound on a large library, by
// dropping the least-played tracks once there are more than `cap` of them.
// Without this, a library of tens of thousands of tracks would eventually
// store an entry for every one of them.
func (s *State) Prune(cap int) {
	if cap <= 0 || len(s.Tracks) <= cap {
		return
	}
	type entry struct {
		id string
		n  int
	}
	all := make([]entry, 0, len(s.Tracks))
	for id, slots := range s.Tracks {
		total := 0
		for _, n := range slots {
			total += n
		}
		all = append(all, entry{id, total})
	}
	// Partial ordering is enough: find the threshold, drop below it. Ties are
	// broken by id so pruning is deterministic.
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if all[j].n > all[i].n || (all[j].n == all[i].n && all[j].id < all[i].id) {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	for _, e := range all[cap:] {
		delete(s.Tracks, e.id)
		delete(s.LastSeen, e.id)
		delete(s.YearPlays, e.id)
	}
}

// Marshal serialises the state for the key-value store.
func (s *State) Marshal() ([]byte, error) { return json.Marshal(s) }

// Unmarshal restores state. A stored value that no longer parses, because an
// older build wrote a different shape, yields a fresh state rather than an
// error: losing a histogram costs a warm-up period, while failing hard would
// stop the plugin producing anything at all.
func Unmarshal(data []byte) *State {
	if len(data) == 0 {
		return NewState()
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return NewState()
	}
	if s.Tracks == nil {
		s.Tracks = map[string]map[string]int{}
	}
	if s.LastSeen == nil {
		s.LastSeen = map[string]int64{}
	}
	if s.Year == 0 && len(s.Tracks) > 0 {
		s.Year = LegacyYear
		s.YearPlays = s.TotalPlays()
	}
	return &s
}
