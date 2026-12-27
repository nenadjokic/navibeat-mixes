# Changelog

Releases before 0.9.35 are described on the
[releases page](https://github.com/nenadjokic/navibeat-mixes/releases).

## 0.9.37

### Which file to download

| Your Navidrome | Download | Rename it? |
|---|---|---|
| 0.64.0 or newer | `navibeat-mixes.ndp` | No |
| 0.63.1 to 0.63.x | `navibeat-mixes-navidrome-0.63.ndp` | Yes, save it as `navibeat-mixes.ndp` |

Navidrome switches a plugin off when its file changes; switch it on again in
Settings, Plugins.

### Fixed

- **Mixes refresh again on ARM servers.** With 0.9.35 and 0.9.36, a server
  with an ARM processor (a Raspberry Pi, for example) and a clock other than
  UTC stopped refreshing mixes after the first daily run. The log said
  "Scheduler callback failed" and "wasm error: unreachable". Install 0.9.37
  and the next run works. Your listening record is kept, and new plays are
  counted in it again.

## 0.9.36

### Which file to download

| Your Navidrome | Download | Rename it? |
|---|---|---|
| 0.64.0 or newer | `navibeat-mixes.ndp` | No |
| 0.63.1 to 0.63.x | `navibeat-mixes-navidrome-0.63.ndp` | Yes, save it as `navibeat-mixes.ndp` |

Navidrome switches a plugin off when its file changes; switch it on again in
Settings, Plugins.

### Changed

- **Fewer requests to your server.** With a "Never in a mix" rule set, the
  plugin asked the server about every similar song even when the list was too
  short to make a mix. Now it stops before asking. Your mixes stay the same.
  (#22, by @vefose)

## 0.9.35

### Read this first: the two download files changed names

| Your Navidrome | Download | Rename it? |
|---|---|---|
| 0.64.0 or newer | `navibeat-mixes.ndp` | No |
| 0.63.1 to 0.63.x | `navibeat-mixes-navidrome-0.63.ndp` | Yes, save it as `navibeat-mixes.ndp` |

Up to 0.9.34 it was the other way round: `navibeat-mixes.ndp` was the 0.63
file and newer servers renamed `navibeat-mixes-navidrome-0.64.ndp`.

- **On Navidrome 0.64.0 or newer:** download `navibeat-mixes.ndp`, replace the
  old file, switch the plugin on again. No more renaming.
- **On Navidrome 0.63.x:** do NOT take `navibeat-mixes.ndp`. It does not load
  on 0.63. Take `navibeat-mixes-navidrome-0.63.ndp` and save it into the
  plugins folder as `navibeat-mixes.ndp`.

Either way the file in the plugins folder is called `navibeat-mixes.ndp`, so
your settings and listening history carry over. Navidrome switches a plugin off
when its file changes; switch it on again in Settings, Plugins.

### Fixed

- **Wrapped is one calendar year.** It used to count every play since the
  plugin was installed, so "Wrapped 2027" would have started on 1 January
  holding all of 2026. Wrapped 2026 now holds 2026, and a new year starts
  empty. On Navidrome 0.64.0 or newer the count comes from Navidrome's own play
  history from 1 January, so the year is whole even if you installed the
  plugin late in it.
- **Morning is your server's morning.** A plugin's clock is always UTC, so
  the four parts of the day ran on UTC: an hour or two out in Central Europe,
  most of a day out in California. The plugin now reads the server's offset
  from the daily run. There is no time zone setting, and daylight saving
  follows by itself. What was already counted is moved over. The first daily
  run after the upgrade logs `server clock is UTC...`. If Navidrome runs in a
  container without `TZ`, that clock is UTC; set `TZ` and both the refresh
  hour and the mixes follow it.
- **Similar songs no longer answer on thin evidence.** The plugin answers a
  similar songs request only with 5 or more songs from 2 or more of your
  listening sessions. With less it stays silent and Navidrome asks the next
  agent, as before.

### New

- **Time-of-day mixes are personal on the first run** on Navidrome 0.64.0 or
  newer. An account the plugin has seen fewer than 150 plays of is started,
  once, from the last year of Navidrome's play history. No more weeks of
  "still learning" on a server that already knows what you play.
- **Never in a mix.** Three optional fields: artists, genres, and "skip songs
  rated at or below N stars". They apply to every mix and to similar songs.
  Empty by default.
- **How many of each.** Number of Daily Mixes, Artist Radios, Genre Radios and
  decade mixes per week. Defaults 3, 5, 3 and 2, as before; the weekly rotation
  pool grows with the number.
- **Deep library** (off by default). Genre Radios and decade mixes are topped
  up from your whole library, and a decade under "Decades: always include" can
  fill a mix even when you have not played it lately.
- **Never Played** (off by default). One more playlist: songs you own and have
  never played, a different pick each day.
- **Refresh hour.** Default 04:00, as before.
- **Smallest mix worth making.** Default 10, as before. Lower it on a small
  library.

### Easier to diagnose

- One summary line per account per run:
  `user ana: 21 mixes written, 2 left alone (Rediscover 4 of 10 tracks, 1960s 8 of 10 tracks)`.
- The log names every account that is in "Build mixes only for these accounts"
  and was not handed to the plugin, which means it is not allowed on the
  plugin's Users Permission card.
- The log says once per load when a similar songs request arrives without a
  user name (Navidrome older than 0.65.0, or the account not allowed on the
  Users Permission card).
- README: install steps in the order Navidrome enforces them (Users Permission
  before switching the plugin on), a table of what you get on day one, and a
  troubleshooting table. The note that told you to restart Navidrome after
  changing a setting is gone: a saved setting applies by itself.

### Nothing changes unless you ask

Every new setting defaults to what the plugin did before. An install that
never opens the settings gets the same playlists under the same names, with
the three fixes above.

One thing to know: after the first daily run under 0.9.35 the time-of-day
mixes start following your server's clock, so on a server far from UTC their
contents shift once.
