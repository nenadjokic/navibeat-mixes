package library

import (
	"fmt"
	"net/url"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
)

// AlbumTrackIDs returns the ids of the songs on one album, read with one
// getAlbum call as the client's user. A personal similar-songs request for an
// album uses them as its seed.
func (c *Client) AlbumTrackIDs(albumID string) ([]string, error) {
	env, err := c.do("getAlbum", url.Values{"id": {albumID}})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(env.Response.Album.Song))
	for _, s := range env.Response.Album.Song {
		if s.ID != "" {
			ids = append(ids, s.ID)
		}
	}
	return ids, nil
}

// ArtistTrackIDs returns the ids of the songs on an artist's albums: one
// getArtist call and then one getAlbum per album, at most maxAlbums of them,
// because the whole request has to fit inside the host's deadline. A song
// that sits on two albums comes back once. An album that cannot be read is
// skipped rather than failing the seed.
func (c *Client) ArtistTrackIDs(artistID string, maxAlbums int) ([]string, error) {
	env, err := c.do("getArtist", url.Values{"id": {artistID}})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var ids []string
	for i, al := range env.Response.Artist.Album {
		if i >= maxAlbums {
			break
		}
		tracks, err := c.AlbumTrackIDs(al.ID)
		if err != nil {
			continue
		}
		for _, id := range tracks {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

// Song reads one song as the client's user: its artist, its genres and the
// user's rating. A similar-songs answer is made of ids from the play history,
// which carry none of that, so the "never in a mix" settings ask here, and
// only when one of them is set.
func (c *Client) Song(id string) (mixes.Track, error) {
	env, err := c.do("getSong", url.Values{"id": {id}})
	if err != nil {
		return mixes.Track{}, err
	}
	s := env.Response.Song
	if s.ID == "" {
		return mixes.Track{}, fmt.Errorf("getSong: no song %s", id)
	}
	return mixes.Track{
		ID:     s.ID,
		Artist: s.Artist,
		Genre:  s.Genre,
		Genres: s.genreNames(),
		Rating: s.UserRating,
	}, nil
}
