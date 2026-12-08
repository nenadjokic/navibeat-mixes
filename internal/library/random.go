package library

import (
	"net/url"
	"strconv"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// RandomOptions is one getRandomSongs question.
type RandomOptions struct {
	// Genre narrows to one genre; empty asks across genres.
	Genre string
	// FromYear and ToYear narrow to a range of years, both inclusive; zero
	// leaves that end open.
	FromYear, ToYear int
	// Size is how many songs to ask for. The server gives at most
	// MaxRandomSongs.
	Size int
	// MusicFolderIDs is the configured library scope (#502335), checked
	// against the account the same way the pool checks it.
	MusicFolderIDs []string
}

// MaxRandomSongs is the most one getRandomSongs call returns (Navidrome
// server/subsonic/album_lists.go, GetRandomSongs: min(size, 500)).
const MaxRandomSongs = 500

// RandomSongs reaches past the candidate pool with ONE call (#503931).
//
// The pool is the starred songs and three album lists of a hundred albums
// each, so on a large library most of the music is never a candidate, and a
// genre or a decade the listener owns but rarely plays cannot fill a mix.
// getRandomSongs answers from the whole library, takes a genre or a range of
// years, and costs one call where the same reach through album lists would
// cost hundreds.
//
// The library setting holds here as it does for the pool: an id the account
// cannot see is dropped, and when none of the configured ids is visible
// nothing is fetched (fail closed, decision D40 A).
func (c *Client) RandomSongs(opts RandomOptions) ([]mixes.Track, error) {
	scoped, none := c.scopeLibraries(opts.MusicFolderIDs)
	if none {
		return nil, nil
	}
	size := opts.Size
	if size <= 0 || size > MaxRandomSongs {
		size = MaxRandomSongs
	}
	params := url.Values{"size": {strconv.Itoa(size)}}
	if opts.Genre != "" {
		params.Set("genre", opts.Genre)
	}
	if opts.FromYear > 0 {
		params.Set("fromYear", strconv.Itoa(opts.FromYear))
	}
	if opts.ToYear > 0 {
		params.Set("toYear", strconv.Itoa(opts.ToYear))
	}
	env, err := c.do("getRandomSongs", folderParams(params, scoped))
	if err != nil {
		return nil, err
	}
	out := make([]mixes.Track, 0, len(env.Response.RandomSongs.Song))
	for _, s := range env.Response.RandomSongs.Song {
		if s.ID == "" {
			continue
		}
		out = append(out, mixes.Track{
			ID:         s.ID,
			Artist:     s.Artist,
			Genre:      s.Genre,
			Genres:     s.genreNames(),
			Year:       s.Year,
			PlayCount:  s.PlayCount,
			LastPlayed: parseTime(s.Played),
			Added:      parseTime(s.Created),
			Starred:    s.Starred != "",
			Duration:   time.Duration(s.Duration) * time.Second,
			Rating:     s.UserRating,
		})
	}
	return out, nil
}
