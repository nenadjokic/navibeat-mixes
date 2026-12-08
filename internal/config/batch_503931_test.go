package config

import (
	"reflect"
	"testing"
)

func load(kv map[string]string) Config {
	return Load(func(k string) string { return kv[k] })
}

// Never in a mix: empty and 0 by default, so nothing is filtered until
// somebody fills a field in.
func TestNeverSettingsDefaultEmpty(t *testing.T) {
	c := load(nil)
	if len(c.NeverArtists) != 0 || len(c.NeverGenres) != 0 || c.SkipRatedAtOrBelow != 0 {
		t.Fatalf("defaults = %v %v %d", c.NeverArtists, c.NeverGenres, c.SkipRatedAtOrBelow)
	}
	if !c.Never().Empty() {
		t.Fatal("the default Never should be empty")
	}
}

func TestNeverSettingsLoad(t *testing.T) {
	c := load(map[string]string{
		"neverArtists":       "Raffi, The Wiggles ,",
		"neverGenres":        "Audiobook,Christmas",
		"skipRatedAtOrBelow": "2",
	})
	if !reflect.DeepEqual(c.NeverArtists, []string{"Raffi", "The Wiggles"}) {
		t.Errorf("NeverArtists = %v", c.NeverArtists)
	}
	if !reflect.DeepEqual(c.NeverGenres, []string{"Audiobook", "Christmas"}) {
		t.Errorf("NeverGenres = %v", c.NeverGenres)
	}
	if c.SkipRatedAtOrBelow != 2 || c.Never().MaxRating != 2 {
		t.Errorf("SkipRatedAtOrBelow = %d", c.SkipRatedAtOrBelow)
	}
}

// 5 would drop every rated song, the five star ones included, so the most
// the setting takes is 4. Anything unreadable leaves it off.
func TestSkipRatedIsClampedAndTyposLeaveItOff(t *testing.T) {
	for in, want := range map[string]int{"0": 0, "-1": 0, "x": 0, "4": 4, "5": 4, "9": 4} {
		if got := load(map[string]string{"skipRatedAtOrBelow": in}).SkipRatedAtOrBelow; got != want {
			t.Errorf("skipRatedAtOrBelow %q = %d, want %d", in, got, want)
		}
	}
}
