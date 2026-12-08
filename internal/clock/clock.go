// Package clock works out the server's wall clock from inside the plugin.
//
// THE PLUGIN'S OWN CLOCK IS UTC, ON EVERY SERVER. A wasip1 module built with
// Go or TinyGo has no zone data and does not read TZ (GOROOT
// src/time/zoneinfo_wasip1.go: "in wasip1 zoneinfo is managed by the
// runtime", and initLocal only names the zone), and Navidrome gives the
// module a wall clock and nothing else (plugins/manager_plugin.go, v0.65.0:
// wazero.NewModuleConfig().WithSysWalltime()). Measured 2026-12-08 under
// wazero v1.12.0 with that config on a host set to America/Los_Angeles: both
// toolchains printed zone UTC, offset 0, with and without TZ in the module's
// environment.
//
// So "Morning, 05:00 to 11:00" was 05:00 to 11:00 UTC: an hour or two out in
// Central Europe, and the previous evening in California.
//
// Navidrome's scheduler is the one thing that does run on the server's local
// time (scheduler/scheduler.go builds cron.New with no location, which is
// time.Local of the Navidrome process). The daily run is registered for a
// stated local hour, so when that callback arrives the plugin knows what the
// server's clock reads, compares it with its own UTC reading, and has the
// offset. No setting, and daylight saving corrects itself at the next run.
//
// On a server whose Navidrome process itself runs in UTC (a container with
// no TZ set) the offset comes out as 0 and nothing changes; that server's
// daily run is at 04:00 UTC too.
package clock

import (
	"strconv"
	"time"
)

// lateAfter is how long after the hour a callback is still trusted. Offsets
// are whole quarter hours, so a few minutes of delay round away; a call that
// arrives later than this says nothing reliable and teaches nothing.
const lateAfter = 5 * time.Minute

// InferOffset returns the server's offset from UTC in minutes (east
// positive), given the instant at which the server's local clock read
// localHour:00. ok is false when the instant is more than a few minutes past
// a quarter hour, which is what a delayed callback looks like.
//
// A clock reading cannot tell UTC+13 from UTC-11: the hour is the same and
// only the date differs. The result is kept in UTC-10:45 to UTC+13:00, so
// New Zealand's summer time and Tonga read correctly and American Samoa and
// Niue (UTC-11) read a day ahead. The hour of day, which is what the
// time-of-day mixes are built from, is right for all of them.
func InferOffset(at time.Time, localHour int) (minutes int, ok bool) {
	u := at.UTC()
	sinceMidnight := time.Duration(u.Hour())*time.Hour + time.Duration(u.Minute())*time.Minute + time.Duration(u.Second())*time.Second
	quarter := sinceMidnight.Truncate(15 * time.Minute)
	if sinceMidnight-quarter > lateAfter {
		return 0, false
	}
	diff := localHour*60 - int(quarter/time.Minute)
	for diff <= -660 {
		diff += 24 * 60
	}
	for diff > 780 {
		diff -= 24 * 60
	}
	return diff, true
}

// Zone is the fixed zone for an offset in minutes.
func Zone(minutes int) *time.Location {
	return time.FixedZone("host", minutes*60)
}

// Label renders an offset for a log line, for example "UTC+05:30".
func Label(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign = "-"
		minutes = -minutes
	}
	return "UTC" + sign + two(minutes/60) + ":" + two(minutes%60)
}

func two(n int) string {
	s := strconv.Itoa(n)
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}
