//go:build scrobbles

package main

import (
	"time"

	"github.com/extism/go-pdk"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"

	"github.com/nenadjokic/navibeat-mixes/internal/config"
	"github.com/nenadjokic/navibeat-mixes/internal/library"
	"github.com/nenadjokic/navibeat-mixes/internal/similar"
)

// Personal similar songs (#503799).
//
// Navidrome 0.65.0 and newer names the requesting user in a similar-songs
// request (navidrome PR #6514, plugins/metadata_agent.go), and only when the
// plugin holds the users permission and was granted that user. The answer is
// the songs this user actually plays near the seed, read from Navidrome's own
// play history. Nothing leaves the server.
//
// ONLY IN THE `scrobbles` BUILD. The play history is the ScrobbleRetriever
// host service, which the default build cannot import (history_none.go), and
// the collector's histogram keeps no play order, so the default build has no
// honest way to answer and does not register the capability at all.
//
// Navidrome asks this plugin only when the admin lists it in the `Agents`
// option (core/agents/agents.go, getEnabledAgentNames). Every way of having
// nothing to say returns a nil answer and a nil error: an error is retried
// with backoff and parks the agent, while a nil answer simply moves Navidrome
// on to the next agent.

const (
	// How far back the history is read for co-listening.
	similarWindow = 180 * 24 * time.Hour
	// The newest plays are read first, at most this many pages of the host's
	// 5000 (plugins/host_scrobbleretriever.go, maxScrobbleItems). A heavy
	// listener's older plays are left out rather than overrunning the 30
	// second call deadline, and a recent history is still a fair basis.
	similarMaxPages = 2
	// An artist seed reads at most this many of the artist's albums.
	similarArtistAlbums = 20
	// How many songs past the asked count are ranked when a "never in a mix"
	// setting is on, so the ones it drops can be replaced by the next best.
	// It also bounds the getSong calls of one request at count plus this.
	similarNeverSpare = 30
)

func init() {
	metadata.Register(&similarSongs{})
}

type similarSongs struct{}

var (
	_ metadata.SimilarSongsByTrackProvider  = (*similarSongs)(nil)
	_ metadata.SimilarSongsByAlbumProvider  = (*similarSongs)(nil)
	_ metadata.SimilarSongsByArtistProvider = (*similarSongs)(nil)
)

func (similarSongs) GetSimilarSongsByTrack(req metadata.SimilarSongsByTrackRequest) (*metadata.SimilarSongsResponse, error) {
	return personalSimilar(req.Username, req.ID, int(req.Count), func(*library.Client) ([]string, error) {
		return []string{req.ID}, nil
	}), nil
}

func (similarSongs) GetSimilarSongsByAlbum(req metadata.SimilarSongsByAlbumRequest) (*metadata.SimilarSongsResponse, error) {
	return personalSimilar(req.Username, req.ID, int(req.Count), func(c *library.Client) ([]string, error) {
		return c.AlbumTrackIDs(req.ID)
	}), nil
}

func (similarSongs) GetSimilarSongsByArtist(req metadata.SimilarSongsByArtistRequest) (*metadata.SimilarSongsResponse, error) {
	return personalSimilar(req.Username, req.ID, int(req.Count), func(c *library.Client) ([]string, error) {
		return c.ArtistTrackIDs(req.ID, similarArtistAlbums)
	}), nil
}

// personalSimilar answers one request, or returns nil when there is nothing
// personal to say.
func personalSimilar(username, seedID string, count int, seedTracks func(*library.Client) ([]string, error)) *metadata.SimilarSongsResponse {
	if username == "" {
		// Silence here used to be undiagnosable: five things have to be true
		// for a personal answer and every one of them failing looked the
		// same from outside (#503931). This is the commonest two.
		logOncePerLoad(onceSimilarNoUser, "a similar songs request arrived with no user name, so there is no personal answer and Navidrome asks the next agent. "+
			"Navidrome names the user from 0.65.0 on, and only for an account allowed on the plugin's Users Permission card. Said once per plugin load.")
		return nil
	}
	if seedID == "" || count <= 0 {
		return nil
	}
	// "Build mixes only for these accounts" promises that a left-out account
	// costs no work at all, so it gets no personal answer either and
	// Navidrome asks the next agent.
	cfg := config.Load(func(key string) string { v, _ := pdk.GetConfig(key); return v })
	if !cfg.BuildsFor(username) {
		return nil
	}
	client := library.New(host.SubsonicAPICall, username)
	ids, err := seedTracks(client)
	if err != nil {
		logf("user %s: similar songs could not read the seed %s: %v", username, seedID, err)
		return nil
	}
	if len(ids) == 0 {
		return nil
	}
	seeds := make(map[string]bool, len(ids))
	for _, id := range ids {
		seeds[id] = true
	}

	plays, err := readRecentPlays(username, time.Now(), similarWindow, similarMaxPages)
	if err != nil {
		logf("user %s: similar songs could not read the play history: %v", username, err)
		return nil
	}

	opt := similar.Defaults
	opt.Count = count
	// "Never in a mix" applies here too (#503931). The ranking is made of
	// ids from the play history, which say nothing about artist, genre or
	// rating, so each kept song costs one getSong. Only when a setting is
	// filled in: with all three empty this is the same path as before.
	never := cfg.Never()
	if !never.Empty() {
		opt.Count = count + similarNeverSpare
	}
	ranked := similar.Rank(plays, seeds, opt)
	if !never.Empty() {
		ranked = similar.Keep(ranked, func(id string) bool {
			t, err := client.Song(id)
			return err == nil && never.Allows(t)
		}, count, opt.MinSongs)
	}
	if len(ranked) == 0 {
		return nil
	}
	// Only the id: Navidrome matches it to a present library file first
	// (core/matcher/matcher.go, matchByID, which skips missing files), and an
	// entry with no artist never reaches the fuzzy title match, so an id that
	// is gone simply drops out instead of turning into a different song.
	songs := make([]metadata.SongRef, len(ranked))
	for i, id := range ranked {
		songs[i] = metadata.SongRef{ID: id}
	}
	return &metadata.SimilarSongsResponse{Songs: songs}
}
