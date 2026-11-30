package library

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// seedServer answers getAlbum and getArtist from fixed JSON and records the
// calls, so the tests can see both the answer and what it cost.
type seedServer struct {
	albums  map[string]string // album id -> song ids, comma separated
	artists map[string]string // artist id -> album ids, comma separated
	calls   []string
	failOn  string
}

func (s *seedServer) call(uri string) (string, error) {
	endpoint, query, _ := strings.Cut(uri, "?")
	p, _ := url.ParseQuery(query)
	s.calls = append(s.calls, endpoint+":"+p.Get("id")+":"+p.Get("u"))
	if endpoint+":"+p.Get("id") == s.failOn {
		return "", errors.New("boom")
	}
	notFound := `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`
	switch endpoint {
	case "getAlbum":
		ids, ok := s.albums[p.Get("id")]
		if !ok {
			return notFound, nil
		}
		var items []string
		for _, id := range strings.Split(ids, ",") {
			items = append(items, `{"id":"`+id+`"}`)
		}
		return `{"subsonic-response":{"status":"ok","album":{"song":[` + strings.Join(items, ",") + `]}}}`, nil
	case "getArtist":
		ids, ok := s.artists[p.Get("id")]
		if !ok {
			return notFound, nil
		}
		var items []string
		for _, id := range strings.Split(ids, ",") {
			items = append(items, `{"id":"`+id+`"}`)
		}
		return `{"subsonic-response":{"status":"ok","artist":{"album":[` + strings.Join(items, ",") + `]}}}`, nil
	}
	return notFound, nil
}

func TestAlbumTrackIDs(t *testing.T) {
	srv := &seedServer{albums: map[string]string{"al1": "t1,t2,t3"}}
	got, err := New(srv.call, "ana").AlbumTrackIDs("al1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"t1", "t2", "t3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if want := []string{"getAlbum:al1:ana"}; !reflect.DeepEqual(srv.calls, want) {
		t.Fatalf("calls %v, want %v (one call, as the requesting user)", srv.calls, want)
	}
}

func TestAlbumTrackIDsUnknownAlbumIsAnError(t *testing.T) {
	srv := &seedServer{}
	if _, err := New(srv.call, "ana").AlbumTrackIDs("nope"); err == nil {
		t.Fatal("want an error for an album the server does not know")
	}
}

func TestArtistTrackIDsWalksTheAlbums(t *testing.T) {
	srv := &seedServer{
		artists: map[string]string{"ar1": "al1,al2"},
		albums:  map[string]string{"al1": "t1,t2", "al2": "t3,t1"},
	}
	got, err := New(srv.call, "ana").ArtistTrackIDs("ar1", 10)
	if err != nil {
		t.Fatal(err)
	}
	// t1 appears on both albums and comes back once.
	if want := []string{"t1", "t2", "t3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestArtistTrackIDsCapsTheAlbumsRead(t *testing.T) {
	srv := &seedServer{
		artists: map[string]string{"ar1": "al1,al2,al3"},
		albums:  map[string]string{"al1": "t1", "al2": "t2", "al3": "t3"},
	}
	got, err := New(srv.call, "ana").ArtistTrackIDs("ar1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"t1", "t2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(srv.calls) != 3 {
		t.Fatalf("calls %v, want getArtist plus two getAlbum", srv.calls)
	}
}

func TestArtistTrackIDsSkipsAnAlbumThatFails(t *testing.T) {
	// One unreadable album must not cost the whole seed.
	srv := &seedServer{
		artists: map[string]string{"ar1": "al1,al2"},
		albums:  map[string]string{"al1": "t1", "al2": "t2"},
		failOn:  "getAlbum:al1",
	}
	got, err := New(srv.call, "ana").ArtistTrackIDs("ar1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"t2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestArtistTrackIDsUnknownArtistIsAnError(t *testing.T) {
	srv := &seedServer{}
	if _, err := New(srv.call, "ana").ArtistTrackIDs("nope", 10); err == nil {
		t.Fatal("want an error for an artist the server does not know")
	}
}
