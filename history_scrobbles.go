//go:build scrobbles

package main

import (
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"

	"github.com/nenadjokic/navibeat-mixes/internal/history"
	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// readPlayHistory reads the user's plays inside the window from Navidrome's
// own scrobble history, through the ScrobbleRetriever host service
// (Navidrome 0.64.0 and newer, manifest permission `scrobbleRetriever`).
//
// ⛔ THIS FILE PUTS scrobbleretriever_getscrobbles INTO THE WASM IMPORTS, and
// a server older than 0.64.0 then refuses to load the plugin at all (see
// history_none.go). A build with this tag is for 0.64.0 and newer only.
//
// Any error (the permission not granted, the user not allowed, a host
// failure) returns it in PlayHistory.Err, and On Repeat falls back to the
// lifetime play count and says so in its description.
func readPlayHistory(username string, now time.Time, window time.Duration) *mixes.PlayHistory {
	from := now.Add(-window).Unix()
	to := now.Unix()
	// Unix SECONDS, both ends inclusive: Navidrome stores submission_time as
	// time.Unix() (persistence/scrobble_repository.go) and filters with >= and
	// <= (plugins/host_scrobbleretriever.go, scrobbleRangeFilters). MaxItems
	// 5000 is the host's ceiling and its default.
	opts := host.ScrobbleOptions{FromTimestamp: &from, ToTimestamp: &to, MaxItems: 5000}
	plays, err := history.Collect(func() ([]mixes.Play, bool, error) {
		refs, next, err := host.ScrobbleRetrieverGetScrobbles(username, opts)
		if err != nil {
			return nil, false, err
		}
		page := make([]mixes.Play, 0, len(refs))
		for _, r := range refs {
			page = append(page, mixes.Play{TrackID: r.MediaFileID, At: time.Unix(r.SubmissionTime, 0)})
		}
		if next == nil {
			return page, false, nil
		}
		// The host's own pagination state, passed back unchanged as its
		// documentation requires.
		opts = *next
		return page, true, nil
	}, history.MaxPages)
	return &mixes.PlayHistory{Plays: plays, Err: err}
}

// readRecentPlays reads the user's plays inside the window, newest first, at
// most maxPages pages. Unlike On Repeat's read above, running
// out of pages is not an error here: the newest plays are the ones read, and
// they are a complete answer about recent listening.
func readRecentPlays(username string, now time.Time, window time.Duration, maxPages int) ([]mixes.Play, error) {
	from := now.Add(-window).Unix()
	to := now.Unix()
	opts := host.ScrobbleOptions{FromTimestamp: &from, ToTimestamp: &to, Descending: true, MaxItems: 5000}
	var plays []mixes.Play
	for page := 0; page < maxPages; page++ {
		refs, next, err := host.ScrobbleRetrieverGetScrobbles(username, opts)
		if err != nil {
			return nil, err
		}
		for _, r := range refs {
			plays = append(plays, mixes.Play{TrackID: r.MediaFileID, At: time.Unix(r.SubmissionTime, 0)})
		}
		if next == nil {
			break
		}
		opts = *next
	}
	return plays, nil
}

const (
	// How far back the time-of-day seed reads.
	seedWindow = 365 * 24 * time.Hour
	// At most this many pages of 5000, newest first: twenty thousand plays is
	// far more than the mixes need to know when somebody listens to what, and
	// the read stays a handful of host calls on the heaviest listener.
	seedMaxPages = 4
)

// seedPlays is the play history the time-of-day mixes are seeded from on
// their first run (#503931, collector.State.Seed). The second result says
// whether this build can read a history at all.
func seedPlays(username string, now time.Time) ([]mixes.Play, bool, error) {
	plays, err := readRecentPlays(username, now, seedWindow, seedMaxPages)
	return plays, true, err
}
