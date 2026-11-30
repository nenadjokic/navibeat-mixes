// Package similar answers Navidrome's "similar songs" question from one
// user's own listening: the songs this person actually plays near the seed.
//
// Navidrome 0.65.0 and newer names the requesting user in a similar-songs
// request (navidrome PR #6514). The plugin already reads that user's play
// history for On Repeat, so it can answer personally without asking any
// outside service. This package holds the ranking alone, free of the plugin
// SDK, so it runs as ordinary Go in tests.
package similar

import (
	"sort"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// Options tunes the ranking.
type Options struct {
	// SessionGap splits the history into listening sessions: two plays
	// further apart than this belong to different sessions.
	SessionGap time.Duration
	// Reach is how many plays before or after a seed play still count as
	// "near" it. It keeps an all-day session from tying every song in it to
	// the seed. Zero or less means the whole session counts.
	Reach int
	// Count caps the answer. Zero or less answers nothing.
	Count int
}

// Defaults are the values the plugin uses.
var Defaults = Options{SessionGap: 30 * time.Minute, Reach: 5}

type score struct {
	support   int       // sessions in which the song was played near a seed
	closeness float64   // sum over those sessions of 1 / distance to the nearest seed play
	last      time.Time // latest play of the song near a seed
}

// Rank returns the ids of the songs played near any of the seed tracks,
// best first, seeds excluded, at most opt.Count of them. It returns nil when
// the history says nothing about the seed, so the caller can let Navidrome
// ask the next agent instead of answering with a guess.
//
// Order: sessions shared with a seed (a song counts once per session, so a
// client that submitted the same play several times cannot outvote real
// listening), then how close to the seed it was played, then how recently,
// then id so the answer is deterministic.
func Rank(plays []mixes.Play, seeds map[string]bool, opt Options) []string {
	if opt.Count <= 0 || len(seeds) == 0 || len(plays) == 0 {
		return nil
	}

	sorted := make([]mixes.Play, 0, len(plays))
	for _, p := range plays {
		if p.TrackID == "" || p.At.IsZero() {
			continue
		}
		sorted = append(sorted, p)
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })

	scores := map[string]*score{}
	start := 0
	for i := 1; i <= len(sorted); i++ {
		if i == len(sorted) || sorted[i].At.Sub(sorted[i-1].At) > opt.SessionGap {
			scoreSession(collapse(sorted[start:i]), seeds, opt.Reach, scores)
			start = i
		}
	}
	if len(scores) == 0 {
		return nil
	}

	ids := make([]string, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := scores[ids[i]], scores[ids[j]]
		if a.support != b.support {
			return a.support > b.support
		}
		if a.closeness != b.closeness {
			return a.closeness > b.closeness
		}
		if !a.last.Equal(b.last) {
			return a.last.After(b.last)
		}
		return ids[i] < ids[j]
	})
	if len(ids) > opt.Count {
		ids = ids[:opt.Count]
	}
	return ids
}

// collapse drops back-to-back repeats of the same track, which is what a
// duplicate submission looks like, so a burst does not push the real
// neighbours out of reach.
func collapse(session []mixes.Play) []mixes.Play {
	out := make([]mixes.Play, 0, len(session))
	for _, p := range session {
		if n := len(out); n > 0 && out[n-1].TrackID == p.TrackID {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

func scoreSession(session []mixes.Play, seeds map[string]bool, reach int, scores map[string]*score) {
	var seedAt []int
	for i, p := range session {
		if seeds[p.TrackID] {
			seedAt = append(seedAt, i)
		}
	}
	if len(seedAt) == 0 {
		return
	}

	type near struct {
		dist int
		last time.Time
	}
	inSession := map[string]near{}
	for i, p := range session {
		if seeds[p.TrackID] {
			continue
		}
		dist := -1
		for _, s := range seedAt {
			d := i - s
			if d < 0 {
				d = -d
			}
			if dist < 0 || d < dist {
				dist = d
			}
		}
		if reach > 0 && dist > reach {
			continue
		}
		n, seen := inSession[p.TrackID]
		if !seen || dist < n.dist {
			n.dist = dist
		}
		if p.At.After(n.last) {
			n.last = p.At
		}
		inSession[p.TrackID] = n
	}

	for id, n := range inSession {
		s := scores[id]
		if s == nil {
			s = &score{}
			scores[id] = s
		}
		s.support++
		s.closeness += 1 / float64(n.dist)
		if n.last.After(s.last) {
			s.last = n.last
		}
	}
}
