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

// How many of each numbered mix. The defaults are the numbers that were
// hardcoded before 0.9.35, and so are the rotation pools behind them, so an
// untouched install rotates exactly as it did.
func TestMixCountsDefaultToWhatWasHardcoded(t *testing.T) {
	c := load(nil)
	if c.DailyMixCount != 3 || c.ArtistRadioCount != 5 || c.GenreRadioCount != 3 || c.DecadeCount != 2 {
		t.Fatalf("counts = %d %d %d %d, want 3 5 3 2", c.DailyMixCount, c.ArtistRadioCount, c.GenreRadioCount, c.DecadeCount)
	}
	if c.GenrePoolSize() != 12 || c.ArtistPoolSize() != 20 || c.DecadePoolSize() != 6 {
		t.Fatalf("pools = %d %d %d, want 12 20 6", c.GenrePoolSize(), c.ArtistPoolSize(), c.DecadePoolSize())
	}
}

func TestMixCountsLoadAndTheirPoolsGrow(t *testing.T) {
	c := load(map[string]string{"dailyMixCount": "6", "artistRadioCount": "10", "genreRadioCount": "5", "decadeCount": "4"})
	if c.DailyMixCount != 6 || c.ArtistRadioCount != 10 || c.GenreRadioCount != 5 || c.DecadeCount != 4 {
		t.Fatalf("counts = %d %d %d %d", c.DailyMixCount, c.ArtistRadioCount, c.GenreRadioCount, c.DecadeCount)
	}
	if c.GenrePoolSize() != 20 || c.ArtistPoolSize() != 40 || c.DecadePoolSize() != 12 {
		t.Fatalf("pools = %d %d %d, want 20 40 12", c.GenrePoolSize(), c.ArtistPoolSize(), c.DecadePoolSize())
	}
	// A count below the default never shrinks the pool, which would move the
	// weekly window.
	c = load(map[string]string{"artistRadioCount": "2", "genreRadioCount": "1", "decadeCount": "1"})
	if c.GenrePoolSize() != 12 || c.ArtistPoolSize() != 20 || c.DecadePoolSize() != 6 {
		t.Fatalf("pools = %d %d %d, want 12 20 6", c.GenrePoolSize(), c.ArtistPoolSize(), c.DecadePoolSize())
	}
	// More daily mixes than artist radios: the anchors still have to come
	// from somewhere.
	c = load(map[string]string{"dailyMixCount": "8", "artistRadioCount": "2"})
	if c.ArtistPoolSize() != 32 {
		t.Fatalf("artist pool = %d, want 32", c.ArtistPoolSize())
	}
}

func TestMixCountsAreClampedAndTyposKeepTheDefault(t *testing.T) {
	c := load(map[string]string{"dailyMixCount": "99", "artistRadioCount": "99", "genreRadioCount": "99", "decadeCount": "99"})
	if c.DailyMixCount != MaxDailyMixes || c.ArtistRadioCount != MaxArtistRadios || c.GenreRadioCount != MaxGenreRadios || c.DecadeCount != MaxDecadeMixes {
		t.Fatalf("counts = %d %d %d %d", c.DailyMixCount, c.ArtistRadioCount, c.GenreRadioCount, c.DecadeCount)
	}
	c = load(map[string]string{"dailyMixCount": "0", "artistRadioCount": "x", "genreRadioCount": "-2", "decadeCount": ""})
	if c.DailyMixCount != 3 || c.ArtistRadioCount != 5 || c.GenreRadioCount != 3 || c.DecadeCount != 2 {
		t.Fatalf("counts = %d %d %d %d, want the defaults", c.DailyMixCount, c.ArtistRadioCount, c.GenreRadioCount, c.DecadeCount)
	}
}

// Deep library and Never Played are both off unless switched on, and Never
// Played is the one mix whose switch defaults to off.
func TestDeepLibraryAndNeverPlayedAreOffByDefault(t *testing.T) {
	c := load(nil)
	if c.DeepLibrary {
		t.Fatal("deep library is on by default")
	}
	if c.MixEnabled("neverplayed") {
		t.Fatal("Never Played is on by default")
	}
	if !c.MixEnabled("newmusic") || !c.MixEnabled("decade") {
		t.Fatal("the existing mixes must stay on by default")
	}
	c = load(map[string]string{"deepLibrary": "true", "enableNeverPlayed": "true"})
	if !c.DeepLibrary || !c.MixEnabled("neverplayed") {
		t.Fatalf("deep %v, never played %v, want both on", c.DeepLibrary, c.MixEnabled("neverplayed"))
	}
	// The old comma separated key lists the mixes that existed when it was
	// the only way; it does not switch a new mix on by naming nothing.
	c = load(map[string]string{"enabledMixes": "morning,newmusic"})
	if c.MixEnabled("neverplayed") {
		t.Fatal("enabledMixes switched Never Played on")
	}
}

// The daily refresh hour. 04:00 is what it always was.
func TestRefreshHour(t *testing.T) {
	c := load(nil)
	if c.RefreshHour != 4 || c.RefreshCron() != "0 4 * * *" {
		t.Fatalf("default = %d %q, want 4 and the old cron line", c.RefreshHour, c.RefreshCron())
	}
	// Midnight is hour 0 and is a real choice, not "unset".
	for in, want := range map[string]int{"0": 0, "23": 23, " 13 ": 13, "24": 4, "-1": 4, "x": 4, "": 4, "4.5": 4} {
		c := load(map[string]string{"refreshHour": in})
		if c.RefreshHour != want {
			t.Errorf("refreshHour %q = %d, want %d", in, c.RefreshHour, want)
		}
	}
	if got := load(map[string]string{"refreshHour": "0"}).RefreshCron(); got != "0 0 * * *" {
		t.Errorf("cron for midnight = %q", got)
	}
}

// The smallest mix worth making. 10 is the floor that was a constant.
func TestMinMixSize(t *testing.T) {
	if got := load(nil).MinMixSize; got != 10 {
		t.Fatalf("default = %d, want 10", got)
	}
	if got := load(map[string]string{"minMixSize": "5"}).MinMixSize; got != 5 {
		t.Fatalf("5 = %d", got)
	}
	for _, in := range []string{"0", "-3", "x", ""} {
		if got := load(map[string]string{"minMixSize": in}).MinMixSize; got != 10 {
			t.Errorf("minMixSize %q = %d, want the default 10", in, got)
		}
	}
	// A floor above the size of a mix would mean no mix can ever be written.
	c := load(map[string]string{"minMixSize": "40", "mixSize": "25"})
	if c.MinMixSize != 25 {
		t.Fatalf("floor above the mix size = %d, want it lowered to 25", c.MinMixSize)
	}
	if got := load(map[string]string{"minMixSize": "500"}).MinMixSize; got != 30 {
		t.Fatalf("floor above the default mix size = %d, want 30", got)
	}
}

// Issue #17: three names in "Build mixes only for these accounts", one of
// them ticked on the Users Permission card, and nobody else got playlists.
// Navidrome never hands the plugin an account that is not ticked, so the
// plugin can at least name the ones it was promised and did not get.
func TestNotHandedOverNamesTheAccountsNavidromeHeldBack(t *testing.T) {
	c := load(map[string]string{"onlyForUsers": "dcihon, TCihon ,aoliver"})
	got := c.NotHandedOver([]string{"Dcihon", "admin"})
	if !reflect.DeepEqual(got, []string{"TCihon", "aoliver"}) {
		t.Fatalf("got %v, want TCihon and aoliver", got)
	}
	if got := c.NotHandedOver([]string{"dcihon", "tcihon", "aoliver"}); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
	// An empty list means everyone, and then there is nobody to miss.
	if got := load(nil).NotHandedOver([]string{"a"}); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}
