package library

import (
	"net/url"
	"strings"
	"testing"
)

// #503931: one getRandomSongs call reaches past the candidate pool, filtered
// by genre or by years, and stays inside the configured libraries.
func TestRandomSongsAsksForTheGenreOrTheYears(t *testing.T) {
	var asked []url.Values
	calls := func(uri string) (string, error) {
		endpoint, query, _ := strings.Cut(uri, "?")
		p, _ := url.ParseQuery(query)
		switch endpoint {
		case "getMusicFolders":
			return `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":1,"name":"a"},{"id":2,"name":"b"}]}}}`, nil
		case "getRandomSongs":
			asked = append(asked, p)
			return `{"subsonic-response":{"status":"ok","randomSongs":{"song":[
				{"id":"r1","artist":"A","genre":"Jazz","year":1961,"playCount":0,"userRating":4,"duration":200,"created":"2026-01-02T03:04:05Z"},
				{"id":"r2","artist":"B","genres":[{"name":"Jazz"},{"name":"Bop"}],"year":1964,"playCount":2,"played":"2026-05-01T10:00:00Z","starred":"2026-05-02T10:00:00Z"},
				{"id":""}]}}}`, nil
		}
		return `{"subsonic-response":{"status":"ok"}}`, nil
	}
	c := New(calls, "u")
	got, err := c.RandomSongs(RandomOptions{Genre: "Jazz", Size: 200, MusicFolderIDs: []string{"2", "9"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "r1" || got[0].Rating != 4 || got[0].Year != 1961 || got[0].Added.IsZero() {
		t.Fatalf("tracks = %+v", got)
	}
	if !got[1].HasGenre("Bop") || got[1].PlayCount != 2 || got[1].LastPlayed.IsZero() || !got[1].Starred {
		t.Fatalf("second track = %+v", got[1])
	}
	p := asked[0]
	if p.Get("genre") != "Jazz" || p.Get("size") != "200" || p.Has("fromYear") || p.Has("toYear") {
		t.Fatalf("query = %v", p)
	}
	if ids := p["musicFolderId"]; len(ids) != 1 || ids[0] != "2" {
		t.Fatalf("musicFolderId = %v, want only the visible configured library", ids)
	}

	if _, err := c.RandomSongs(RandomOptions{FromYear: 1960, ToYear: 1969, Size: 900}); err != nil {
		t.Fatal(err)
	}
	p = asked[1]
	if p.Get("fromYear") != "1960" || p.Get("toYear") != "1969" || p.Has("genre") || p.Get("size") != "500" || p.Has("musicFolderId") {
		t.Fatalf("query = %v", p)
	}
}

// Same rule as the pool: when none of the configured libraries is visible to
// the account, nothing is fetched at all.
func TestRandomSongsFailsClosedOnLibraries(t *testing.T) {
	asked := 0
	calls := func(uri string) (string, error) {
		if strings.HasPrefix(uri, "getMusicFolders") {
			return `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":1,"name":"a"}]}}}`, nil
		}
		if strings.HasPrefix(uri, "getRandomSongs") {
			asked++
		}
		return `{"subsonic-response":{"status":"ok"}}`, nil
	}
	captureLog(t)
	got, err := New(calls, "u").RandomSongs(RandomOptions{Size: 10, MusicFolderIDs: []string{"7"}})
	if err != nil || len(got) != 0 || asked != 0 {
		t.Fatalf("got %v, err %v, asked %d: want nothing fetched", got, err, asked)
	}
}
