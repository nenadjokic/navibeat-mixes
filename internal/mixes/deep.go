package mixes

import (
	"sort"
	"strconv"
)

// NeverPlayed is the slot of the optional Never Played mix (#503931).
const NeverPlayed Slot = "neverplayed"

// Merge returns the pool followed by the extra tracks that are not in it
// yet, each once. It is how a mix is topped up from outside the candidate
// pool ("Deep library"): the pool's own track wins, because it carries the
// refined release date and the genres the denylist already cleaned. With
// nothing to add it returns the pool as given.
func Merge(pool, extra []Track) []Track {
	if len(extra) == 0 {
		return pool
	}
	seen := make(map[string]bool, len(pool)+len(extra))
	for _, t := range pool {
		seen[t.ID] = true
	}
	out := make([]Track, len(pool), len(pool)+len(extra))
	copy(out, pool)
	for _, t := range extra {
		if t.ID == "" || seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		out = append(out, t)
	}
	return out
}

// BuildNeverPlayed is a mix of songs the user owns and has never played:
// no play count and no last play.
//
// Weekly Discovery deliberately asks for at least one play (see
// BuildDiscovery), so a record that arrived and was never opened is invisible
// to it. This is the other half, for the listener who wants exactly that
// shelf, and it is off unless switched on.
//
// There is nothing to rank never played songs by, so the order is a shuffle
// seeded by the day: the same on every run of one day, different the next.
func BuildNeverPlayed(tracks []Track, day, size, maxPerArtist int) Selection {
	type keyed struct {
		s   scoredTrack
		key uint64
	}
	prefix := string(NeverPlayed) + "|" + strconv.Itoa(day) + "|"
	var pool []keyed
	for _, t := range tracks {
		if t.PlayCount > 0 || !t.LastPlayed.IsZero() {
			continue
		}
		pool = append(pool, keyed{s: scoredTrack{track: t, score: 1}, key: fnv64a(prefix + t.ID)})
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].key != pool[j].key {
			return pool[i].key < pool[j].key
		}
		return pool[i].s.track.ID < pool[j].s.track.ID
	})
	scored := make([]scoredTrack, 0, len(pool))
	for _, k := range pool {
		scored = append(scored, k.s)
	}
	return Selection{
		Slot:     NeverPlayed,
		Mode:     ModeFallback,
		TrackIDs: takeIDsCapped(scored, size, maxPerArtist),
	}
}
