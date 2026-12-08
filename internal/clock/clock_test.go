package clock

import (
	"testing"
	"time"
)

// The plugin's own clock is UTC on every server: a Go or TinyGo wasip1 module
// has no zone data and ignores TZ (measured under wazero with Navidrome's
// module config, 2026-12-08). The daily run is the one moment the plugin
// knows the server's wall clock, because Navidrome's cron fires it at a
// stated local hour.

func utc(hour, min, sec int) time.Time {
	return time.Date(2026, 12, 8, hour, min, sec, 0, time.UTC)
}

func TestInferOffset(t *testing.T) {
	cases := []struct {
		name      string
		at        time.Time
		localHour int
		want      int
	}{
		{"server in UTC", utc(4, 0, 2), 4, 0},
		{"Belgrade in winter, UTC+1", utc(3, 0, 1), 4, 60},
		{"Belgrade in summer, UTC+2", utc(2, 0, 0), 4, 120},
		{"California, UTC-8", utc(12, 0, 3), 4, -480},
		{"India, UTC+5:30", utc(22, 30, 0), 4, 330},
		{"Nepal, UTC+5:45", utc(22, 15, 4), 4, 345},
		{"Newfoundland, UTC-3:30", utc(7, 30, 0), 4, -210},
		{"New Zealand in winter, UTC+12", utc(16, 0, 0), 4, 720},
		{"New Zealand in summer, UTC+13", utc(15, 0, 0), 4, 780},
		{"Hawaii, UTC-10", utc(14, 0, 0), 4, -600},
		{"a refresh hour of 23 in UTC+1", utc(22, 0, 0), 23, 60},
		{"a refresh hour of 0 in UTC-5", utc(5, 0, 0), 0, -300},
		{"a call that started two minutes late", utc(3, 2, 10), 4, 60},
	}
	for _, c := range cases {
		got, ok := InferOffset(c.at, c.localHour)
		if !ok || got != c.want {
			t.Errorf("%s: got %d (ok %v), want %d", c.name, got, ok, c.want)
		}
	}
}

// A callback that reaches the plugin long after the hour says nothing
// reliable about the clock, so it teaches nothing and the last known offset
// stays.
func TestInferOffsetRefusesALateCall(t *testing.T) {
	if got, ok := InferOffset(utc(3, 9, 0), 4); ok {
		t.Fatalf("a call nine minutes late was trusted as %d", got)
	}
}

func TestInferOffsetReadsTheInstantNotItsZone(t *testing.T) {
	at := utc(3, 0, 0).In(time.FixedZone("x", 5*3600))
	if got, ok := InferOffset(at, 4); !ok || got != 60 {
		t.Fatalf("got %d (ok %v), want 60", got, ok)
	}
}

func TestZone(t *testing.T) {
	at := utc(12, 0, 0).In(Zone(-480))
	if at.Hour() != 4 {
		t.Fatalf("12:00 UTC in UTC-8 reads %d, want 4", at.Hour())
	}
	if got := utc(23, 30, 0).In(Zone(60)); got.Day() != 9 || got.Hour() != 0 {
		t.Fatalf("23:30 UTC in UTC+1 = %v, want the next day 00:30", got)
	}
}

func TestLabel(t *testing.T) {
	for in, want := range map[int]string{0: "UTC+00:00", 60: "UTC+01:00", -480: "UTC-08:00", 330: "UTC+05:30", -210: "UTC-03:30"} {
		if got := Label(in); got != want {
			t.Errorf("Label(%d) = %q, want %q", in, got, want)
		}
	}
}
