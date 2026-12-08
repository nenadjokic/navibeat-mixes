<p align="center">
  <a href="https://navibeat.app"><img src="docs/img/navibeat-logo.png" width="120" alt="NaviBeat"></a>
</p>

<h1 align="center">NaviBeat Mixes</h1>

<p align="center">
  <a href="https://navibeat.app"><b>navibeat.app</b></a>
</p>

<p align="center">
  <a href="../../releases"><img src="https://img.shields.io/github/downloads/nenadjokic/navibeat-mixes/total?label=downloads&color=F47B20&style=flat-square" alt="Downloads"></a>
  <a href="../../releases/latest"><img src="https://img.shields.io/github/v/release/nenadjokic/navibeat-mixes?include_prereleases&label=release&color=F47B20&style=flat-square" alt="Latest release"></a>
  <a href="https://www.navidrome.org"><img src="https://img.shields.io/badge/Navidrome-0.63.1%2B-F47B20?style=flat-square" alt="Navidrome 0.63.1+"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-GPL--3.0-F47B20?style=flat-square" alt="Licence GPL-3.0"></a>
</p>

<p align="center">
  <a href="https://buymeacoffee.com/nenadjokic"><img height="34" src="https://img.shields.io/badge/Buy%20Me%20a%20Coffee-FFDD00?style=flat-square&logo=buymeacoffee&logoColor=black" alt="Buy Me a Coffee"></a>
  &nbsp;
  <a href="https://paypal.me/nenadjokicRS"><img height="34" src="https://img.shields.io/badge/PayPal-0070BA?style=flat-square&logo=paypal&logoColor=white" alt="PayPal"></a>
</p>

A Navidrome plugin that builds playlists from how you actually listen: a mix
for each part of the day, and a Rediscover mix of music you loved and have not
played in months.

It creates ordinary playlists through the Subsonic API, so they appear in
**every** client you use. The Navidrome web UI, Symfonium, Amperfy, play:Sub,
NaviBeat, anything else. Nothing to install on the client side.

![A generated mix on a real library](docs/img/mix-morning-real.png)

## What you get

24 playlists per account with the default settings, every one of them
optional: 4 for the parts of the day, Rediscover, New Music, Your Loved Songs,
On Repeat, Your Essentials, Weekly Discovery, 3 Genre Radios, 5 Artist Radios,
3 Daily Mixes, 2 decade mixes and Wrapped. You can
[raise or lower the numbered ones](#how-many-of-each-0935), and add Never
Played and a Blend for each pair of accounts you name.

| Playlist | What is in it |
|---|---|
| Morning / Afternoon / Evening / Night | What you play in that part of the day |
| Rediscover | Music you loved and have left alone longest |
| New Music | The newest additions to your library, or the newest releases in it: your choice |
| Your Loved Songs | Everything you starred, oldest favourite first |
| On Repeat | What you have been playing over and over lately |
| Your Essentials | Your most played of all time |
| Weekly Discovery | Music you own, played once or twice, then forgot |
| Never Played | Songs you own and have never played, a different pick each day. Off unless you switch it on (0.9.35) |
| Genre Radio 1 to 3 | Your strongest genres, ranked by what you play |
| Artist Radio 1 to 5 | Everything you have by each of your top artists |
| Daily Mix 1 to 3 | Built around a different anchor artist each: the anchor and the two artists closest to it in genre, 6 tracks each in a 30 track mix, plus other artists from the same genres |
| Decade mixes | Your strongest decades, for example 1990s |
| Wrapped 2026 | Your most played songs of the year. A new year starts a new, empty Wrapped; last year's stays on the shelf |
| Blend: you + someone | For pairs of accounts you name: songs you both play first, then each of your favourites in turn (0.9.30) |

### The contents rotate weekly; the names are fixed unless you ask otherwise

Artist Radio, Genre Radio, Daily Mix and the decade mixes draw from a pool far
deeper than they show: 20 artists behind 5 slots, 12 genres behind 3 (more
when you [raise the counts](#how-many-of-each-0935)). Every
Monday the window moves, so you meet a different part of your own library
instead of the same top five forever.

The playlist you pinned is still that playlist. Only what is inside it changed.

### Playlist names do not follow the content

This matters more than it sounds. A playlist called "Artist Radio 1: LINKIN
PARK" gets a new name the day your listening shifts, which creates a **new**
playlist and orphans the old one. That is why servers running some playlist
plugins need a cleanup script on a cron.

Here the name is "Artist Radio 1" and the artist goes in the description. The
number is the identity, so the playlist you pinned last month is still the same
playlist today, whatever is inside it.

If you want the artist, genre or decade in the name, you can opt in, see
[Subject names](#subject-names).

## Honest about what it knows

**Rediscover works the day you install it.** Navidrome already tracks what you
starred and when you last played each track, so there is nothing to wait for.

**The time-of-day mixes are personal on the first run on Navidrome 0.64.0 or
newer (0.9.35).** Navidrome records every play in its scrobbles table, and from
0.64.0 a plugin can read that table through the ScrobbleRetriever host service.
The standard file (`navibeat-mixes.ndp`) reads the last year of your plays once, on the first
run for each account the plugin has seen fewer than 150 plays of, and counts
them by the hour you played them, with the same duplicate rule a live play
gets. If that history holds 150 plays or more, Morning, Afternoon, Evening and
Night are built from it straight away. The same file uses the history for On
Repeat (your plays of the last 30 days instead of the all-time count) and for
Wrapped (your plays since 1 January).

**On Navidrome 0.63.x they need a few weeks.** This is not a limitation anyone
chose. The Subsonic API exposes only a track's *last* play, never the
individual plays, so there is no way to ask a 0.63 server what you listen to
at 08:00. The plugin has to watch plays go past and build that picture itself.
A server older than 0.64.0 cannot load the standard file at all and needs the
0.63 file (see [Which file do I download?](#which-file-do-i-download)).

**Wrapped is one calendar year (0.9.35).** "Wrapped 2026" holds your most played
songs of 2026, and on 1 January a new "Wrapped 2027" starts empty and fills as
you listen, while last year's playlist stays where it is. The standard file
counts from Navidrome's own play history, so the year is complete even
when the plugin was installed in November. The 0.63 file counts with its own
record, which starts on the day the plugin was installed. Before 0.9.35 the
count never reset, so a new year's Wrapped would have started with last year's
plays in it.

Until it has enough (150 plays by default), the mixes are built from your most
played music instead, and **each playlist says so in its own description**.
From 0.9.29 each of the four draws its own slice of that music, so Morning,
Afternoon, Evening and Night are four different playlists from the first day,
and each one stays the same until the next day's refresh:

> Morning mix. Still learning when you listen to what, so for now this is built
> from your most played music. It gets more personal over the next few weeks.

Once there is enough, the same playlist changes to:

> Morning mix, built from what you actually play at this time of day. Refreshes daily.

You never have to guess which one you are looking at.

### Whose clock "morning" is (0.9.35)

Morning is 05:00 to 11:00 on **your server's clock**. Until 0.9.35 it was
05:00 to 11:00 UTC: a Navidrome plugin's own clock is always UTC, whatever
zone the server is in, so the slots were an hour or two out in Central Europe
and most of a day out in California.

There is no time zone setting. Navidrome runs the daily refresh on the server's
local time, so when that run starts the plugin compares the hour it was
promised with its own UTC clock and has the server's offset. It does this every
day, so daylight saving corrects itself at the next run. The first daily run
after you install 0.9.35 logs one line, for example
`server clock is UTC-08:00, read from the 4:00 daily run`, and from then on
plays are counted under your local hour. What was counted before is moved:
the hour counts exactly, and each song's slot counts by whole slots, which is
as exact as a six hour slot allows.

If Navidrome runs in a container with no `TZ` set, the server's clock *is* UTC,
the line says `UTC+00:00`, and the daily refresh is at 04:00 UTC too. Set `TZ`
on the container (for example `TZ=Europe/Belgrade`) and both follow it.

## Privacy

Your listening history lives in Navidrome's own key-value store and is never
sent anywhere. Nothing leaves your machine unless you switch on Wrapped
sharing, which is **off by default**.

If you do switch it on, exactly one thing is sent, to `navibeat.app` and
nowhere else: your play total, distinct track count, top artist names and your
peak listening hour. Never a play log, never track ids, never your username,
and nothing that identifies your server. It is one short file you can read
before trusting it: [`internal/wrapped/share.go`](internal/wrapped/share.go),
and a test fails the build if any other field ever appears in that payload.

## Requirements

- Navidrome **0.64.0 or newer**, with plugins enabled, for `navibeat-mixes.ndp`
- Navidrome **0.63.1 to 0.63.x** is still supported, with its own file,
  `navibeat-mixes-navidrome-0.63.ndp`
- Personal similar songs: Navidrome **0.65.0 or newer**, with the plugin listed in `Agents`
- Nothing else

## Install

New in 0.9.35: see [CHANGELOG.md](CHANGELOG.md). The short version: the file
for Navidrome 0.64.0 and newer is now plain `navibeat-mixes.ndp`, Wrapped is
one calendar year, the time-of-day mixes follow your server's clock and are
personal on the first run, and there are new optional settings (never in a
mix, how many of each mix, Deep library, Never Played, refresh hour, smallest
mix).

### Which file do I download?

**`navibeat-mixes.ndp`.** That is the file for Navidrome 0.64.0 and newer, and
it goes into the plugins folder under exactly that name. Nothing to rename.

Only a server still on Navidrome 0.63 needs the other file:

| Your Navidrome | File | Rename it? |
|---|---|---|
| 0.64.0 or newer | `navibeat-mixes.ndp` | No |
| 0.63.1 to 0.63.x | `navibeat-mixes-navidrome-0.63.ndp` | Yes, save it as `navibeat-mixes.ndp` |

> **Changed in 0.9.35, and it matters if you are on Navidrome 0.63.** Up to
> 0.9.34 `navibeat-mixes.ndp` was the file for 0.63 and the newer servers had
> to rename a file called `navibeat-mixes-navidrome-0.64.ndp`. The names are
> now the other way round, because four downloads in five were the file that
> needed renaming. On 0.63.x, `navibeat-mixes.ndp` from 0.9.35 on **does not
> load**: Navidrome 0.63 has no play history service and refuses a plugin that
> asks for one. Take `navibeat-mixes-navidrome-0.63.ndp` instead. If you are on
> 0.64 or newer and renamed the 0.64 file until now, just stop renaming:
> download `navibeat-mixes.ndp` and replace the old one.

What the 0.63 file does without, because Navidrome 0.63 cannot give it:

| | `navibeat-mixes.ndp` (0.64.0+) | 0.63 file |
|---|---|---|
| Time-of-day mixes | Personal on the first run, from your play history | Learn over a few weeks |
| On Repeat | Your plays in the last 30 days | Your all-time play count |
| Wrapped | The whole calendar year | The year since the plugin was installed |
| Personal similar songs | Yes, on Navidrome 0.65.0 or newer | No |

Everything else is the same in both.

**The file in the plugins folder must be called `navibeat-mixes.ndp`.**
Navidrome uses the file name as the plugin's identity, and keeps the plugin's
settings and its listening history under that name. Under any other name
Navidrome treats it as a new plugin that starts over with no history and
default settings, and with both files in the folder two copies build the same
mixes. Keep exactly one.

Navidrome will not switch a plugin on until it knows which accounts the plugin
may act for, so the steps are in the order Navidrome enforces them:

1. Download the file for your Navidrome from [the latest release](../../releases/latest).
2. Drop it into your Navidrome plugins folder as `navibeat-mixes.ndp`
   (rename the 0.63 file if that is the one you took, and replace any older copy).
3. Enable plugins in `navidrome.toml` if you have not already:

   ```toml
   [Plugins]
   Enabled = true
   ```

4. Restart Navidrome and open **Settings, Plugins, NaviBeat Mixes**.
5. **First the Users Permission card.** Switch on "Allow all users", or tick
   every account that should get mixes under "Selected users", and save the
   card. Navidrome refuses to enable the plugin while no account is allowed.
6. **Then switch the plugin on.** The mixes appear within a minute.

An account that is not allowed on that card is never handed to the plugin, so
it gets no playlists even when its name is in "Build mixes only for these
accounts". From 0.9.35 the log names such an account after every run. Saving
the card later (to add somebody) reloads the plugin and their mixes follow
within a minute.

**There is no other permission prompt.** Navidrome grants a plugin everything its manifest declares at the moment you enable it.
The permission list on the plugin's page is there so you can read what it will be allowed to do before you switch it on.
This plugin asks for six (five in the 0.63 file):

| Permission | Why |
|---|---|
| `scheduler` | To refresh your mixes daily |
| `subsonicapi` | To read your library and create the playlists |
| `users` | Mixes are per user, and every Subsonic call needs a user |
| `kvstore` | To remember when you listen to what |
| `http` | Only if you switch on Wrapped sharing (off by default), and only to navibeat.app |
| `scrobbleRetriever` | Not in the 0.63 file. On Repeat counts your plays of the last 30 days from Navidrome's own play history, Wrapped counts your plays since 1 January, the time-of-day mixes start from your last year of plays, and [personal similar songs](#personal-similar-songs-0934-navidrome-0650-or-newer) reads the last 180 days |

Your mixes appear within a minute of enabling it, and refresh at 04:00 daily
(your server's time; "Refresh hour" under Tuning moves it, 0.9.35).

> **If nothing appears after an upgrade:** Navidrome disables a plugin whenever
> its file changes, because the new version may declare different permissions.
> Switch it on again in Settings.

> **On a server you have not listened to yet, use 0.9.0 or newer.** Earlier
> versions gathered their candidate tracks only from your favourites and your
> most played and most recently played albums, and on a server installed this
> morning all three of those are empty, however large the library is. 0.9.0
> reads the newest albums as well, so a fresh install gets New Music, the genre
> radios and the decade mixes on day one, and the rest fill in as you listen.

> **To watch a run happen**, set `Plugins.LogLevel = "debug"` in
> `navidrome.toml` and filter the log for `plugin=navibeat-mixes`. Every run
> says what it did, including when it found nothing to work with. From 0.9.35
> each account gets one summary line per run, for example
> `user ana: 21 mixes written, 2 left alone (Rediscover 4 of 10 tracks, 1960s 8 of 10 tracks)`.

### What you get on day one

| Mix | On a server you have never played anything on | Fills in when |
|---|---|---|
| New Music | Yes | |
| Genre Radios, decade mixes | Yes, when your files have genre and year tags | |
| Never Played (if switched on) | Yes | |
| Your Loved Songs | When you have starred at least 10 songs | You star songs |
| Rediscover | When 10 songs you starred, or played 3 times or more, have gone a month unplayed | Favourites get older |
| Your Essentials, Artist Radios, Daily Mixes | When Navidrome already has play counts for you | You listen |
| Weekly Discovery | When 10 songs played once to three times have gone three months unplayed | Time passes |
| On Repeat | When 10 songs have two or more plays and were played in the last 30 days | You listen |
| Morning, Afternoon, Evening, Night | When Navidrome has play counts or stars for you. Personal from the first run on Navidrome 0.64.0 or newer when your play history holds 150 plays; until then, and on 0.63, four different slices of your most played music, and each playlist says so | You listen |
| Wrapped | When you played at least 10 different songs this year | You listen |
| Blend | When both accounts have 10 different songs in the plugin's own record | You both listen |

"A server you have never played anything on" is the hard case. If you move the
plugin onto a Navidrome that already knows your play counts, stars and (on
0.64.0 or newer) your play history, nearly everything is there on the first
run. A mix needs 10 songs to be written
([or the number you set](#configuration)), so a very light listener gets fewer
playlists rather than short ones, and the summary line in the log says which
ones were left alone and how many songs each had.

### If something looks wrong

| What you see | Why, and what to do |
|---|---|
| Another account gets no playlists | It is not allowed on the plugin's **Users Permission** card. Navidrome only hands the plugin the accounts allowed there, whatever "Build mixes only for these accounts" says. Switch on "Allow all users" or tick the account. From 0.9.35 the log names every account that is in the list and was not handed over. ([#17](https://github.com/nenadjokic/navibeat-mixes/issues/17)) |
| Nothing happens after an upgrade | Navidrome switches a plugin off whenever its file changes, because the new version may declare different permissions. Switch it on again in Settings, Plugins. |
| The plugin does not load at all after upgrading to 0.9.35, on Navidrome 0.63 | `navibeat-mixes.ndp` is now the file for 0.64.0 and newer. On 0.63.x take `navibeat-mixes-navidrome-0.63.ndp` and save it as `navibeat-mixes.ndp`. See [Which file do I download?](#which-file-do-i-download) |
| A second set of the same playlists, or your settings and history are gone | The file in the plugins folder is not called `navibeat-mixes.ndp`, or two copies are there. The file name is the plugin's identity. Keep one file under that exact name and delete the other; the extra playlists have to be deleted by hand. |
| Music from a library that should not be in the mixes | Fill in "Draw mixes only from these libraries" with the ids of the libraries you do want. See [Drawing mixes from some libraries only](#drawing-mixes-from-some-libraries-only). For single artists or genres there is [Never in a mix](#never-in-a-mix-0935). ([#8](https://github.com/nenadjokic/navibeat-mixes/issues/8)) |
| "Last access" in Navidrome's user list moves for people who did not listen | Navidrome counted the plugin's own requests as that user's activity. Fixed in Navidrome 0.65.0; upgrade Navidrome, the plugin needs no change. ([#19](https://github.com/nenadjokic/navibeat-mixes/issues/19)) |
| A numbered mix is missing, or a mix is not refreshed | It found fewer songs than a mix needs and was left alone. The summary line in the log names it and its count. |
| No personal similar songs | Five things have to be true, see [Personal similar songs](#personal-similar-songs-0934-navidrome-0650-or-newer). The log says once per load when a request arrives without a user name, which means Navidrome is older than 0.65.0 or the account is not allowed on the Users Permission card. |
| Morning holds what you play in the evening | Before 0.9.35 the slots ran on UTC. See [Whose clock "morning" is](#whose-clock-morning-is-0935). |

## Personal similar songs (0.9.34, Navidrome 0.65.0 or newer)

When a client asks Navidrome for similar songs (Subsonic `getSimilarSongs`
and `getSimilarSongs2`, which apps use for song radio, and the InstantMix
calls of Navidrome's Jellyfin API), the plugin can answer from your own listening:
the songs you actually play near that song, album or artist, ranked by how
many of your listening sessions they share with it and how close to it you
played them. It reads Navidrome's own play history of the last 180 days, keeps
everything on your server and sends nothing anywhere.

Five things have to be true:

1. **Navidrome 0.65.0 or newer.** From 0.65.0 Navidrome tells a plugin which
   user asked for similar songs. Older servers do not, and the plugin then
   stays out of the way.
2. **The standard file, `navibeat-mixes.ndp`** (see
   [Which file do I download?](#which-file-do-i-download)). The answer is
   built from the play history, which the 0.63 file cannot read, so the 0.63
   file does not answer similar-songs requests.
3. **The plugin listed in `Agents`.** Navidrome only asks agents that are
   named there, in that order, and the plugin's name is its file name without
   `.ndp`: `navibeat-mixes`. Put it in front of your current list and keep the
   rest as it is. With Navidrome's default list (`deezer,listenbrainz`) that is:

   ```toml
   Agents = "navibeat-mixes,deezer,listenbrainz"
   ```

   or as an environment variable, `ND_AGENTS=navibeat-mixes,deezer,listenbrainz`.
   If your list also has `lastfm` or another agent, keep it there after
   `navibeat-mixes`. Without the name in the list the plugin is never asked.
   Restart Navidrome after changing it.
4. **The account not left out** by "Build mixes only for these accounts". An
   account left out there gets no personal answer either.
5. **The user granted on the Users Permission card** ("Allow all users", or the
   account ticked). Navidrome passes the name only for a user the plugin may
   see.

The plugin answers only when it has real evidence: at least 5 songs, found in
at least 2 of your listening sessions that held the seed. With less than that
(you never played that song, or played it once with a couple of songs around
it), it answers nothing and Navidrome asks the next agent in the list, exactly
as before. This floor exists because any answer, however short, ends the
question: Navidrome takes it and does not ask the agents after it for that
request, and tops a short answer up from its own fallbacks (for example songs
by similar artists), not from the next agent's similar-songs list.
Every song it returns is a song from your history, matched by its id, so a
deleted file simply drops out.

## Stable identity

Playlists are found by the marker line in their description, not by their name.
If you change the prefix, the playlist is renamed in place (same id), so you do
not get a second set next to the first. A mix you rename by hand is renamed back
on the next run, so copy a playlist instead of renaming it. Older playlists
without a marker are adopted by their exact name. Only your own playlists are
looked at, and nothing is ever deleted. If you copy a mix and the copy keeps the
description, the original is still the one that is updated, not the copy.

## Subject names

Three optional settings in the Names group name a mix after what is in it, with
one placeholder, `{subject}`:

| Setting | Example | Result |
|---|---|---|
| Name: Artist Radio | `Radio: {subject}` | `Radio: Billy Talent` |
| Name: Genre Radio | `{subject} Mix` | `Punk Mix` |
| Name: Decade | `{subject} Hits` | `1990s Hits` |

- Empty (the default) keeps `Artist Radio 1`, `Genre Radio 1`, `1990s`.
- The name is cut to 100 characters; the prefix is added after and not counted.
- Fixed names (Morning, New Music, ...) keep their name. If a name from a
  template is taken, that mix falls back to its numbered default, then `(2)`, `(3)`.
- Daily Mix has no name setting.
- With a name set, older playlists are adopted only if they look like ours: the old default name,
  or the new name plus the "Made by NaviBeat" line, or the new name on an empty playlist with no description.

## Configuration

**Everything is a form field in Navidrome's own plugin settings.** No config
files, no restart: Navidrome reloads the plugin when you save, and the mixes
are rebuilt with the new settings within a minute. Six groups:

| Group | What you can change |
|---|---|
| Playlists | The name prefix, which accounts get mixes, and how many tracks each mix holds |
| Never in a mix | Artists, genres and low rated songs that stay out of every mix |
| Which mixes to build | A switch per mix, so you can turn off any you do not want, what New Music counts as new, and which decades always or never get a decade mix |
| Names | Rename any mix, so they can speak your language |
| Tuning | Rediscover age, how soon mixes become time-aware, the hour of the daily refresh, genre filtering, seconds of work per call |
| Sharing | Wrapped sharing, off by default |

Every field has a default that works on a server nobody has touched, so you can
install it and never open the settings at all.

**If Rediscover comes out empty**, fewer than 10 tracks qualify (or fewer than
your "Smallest mix worth making"). Rediscover takes
tracks you starred, or played 3 times or more, that you have not played for at
least a month. When too few are that old it narrows the age by itself, down to
one month, so a lower setting does not fill it. Starring more of your older
favourites does. The log says how many it found:
`Rediscover has N tracks, under the 10 a mix needs, so it was left alone`.

**A mix needs at least 10 tracks to be worth making**, so an account with very
little listening history gets no playlists rather than a four track one. On a
small library you can lower that floor: **"Smallest mix worth making"** in the
Playlists group (`minMixSize`, default 10, from 3 to 50, 0.9.35). The same
number decides whether a genre, an artist or a decade can have a playlist at
all, so lowering it also brings more of those in.

### What New Music counts as new

By default New Music ranks on the date a file **reached your server**, which
every Subsonic server sends for every song. On a library that is still being
ripped that is not always what you want: a 1984 record added yesterday is the
newest file on the server and the oldest music in the mix.

`newMusicOrder` (the "New Music: what counts as new" dropdown) has two values:

| Value | New Music ranks on |
|---|---|
| `added` | When the file reached your server. The default, and the only order before 0.9.8. |
| `released` | The release date in your tags, newest first. Tracks with no date at all fall back to the added date. |

In `released` order the date comes from the album's `originalReleaseDate`, then
its `releaseDate`, then its `year`, then the song's own `year`, so a 2015
remaster of a 1975 record stays a 1975 record. A year-only tag counts as
1 January of that year, so within one year an album tagged with a full date
ranks ahead of one tagged with only the year. Two tracks released the same day
are ordered by the added date, newest arrival first.

The pool also grows in this mode: the plugin fetches the albums released this
year and the two years before it on top of the usual lists, so this year's
records are in the mix whatever day they were added. That costs up to one
extra `getAlbum` call per album in that list, only for accounts with this
order set, and only while New Music is enabled.

A library with no dates in its tags comes out in exactly the added order, so
the setting can never make the mix worse than the default. Played tracks still
go behind unplayed ones in both orders.

### How many of each (0.9.35)

Four numbers in **Which mixes to build**, each next to the switch for its
family. The defaults are the numbers that were fixed before 0.9.35, so an
install that never opens them gets the same playlists on the same weekly
rotation.

| Field | Key | Default | Range | Rotates over |
|---|---|---|---|---|
| Number of Genre Radios | `genreRadioCount` | 3 | 1 to 10 | 4 times as many genres, at least 12 |
| Number of Artist Radios | `artistRadioCount` | 5 | 1 to 20 | 4 times as many artists, at least 20 |
| Number of Daily Mixes | `dailyMixCount` | 3 | 1 to 10 | the same artists as the Artist Radios |
| Decade mixes per week | `decadeCount` | 2 | 1 to 6 | 3 times as many decades, at least 6 |

The pool grows with the number, so ten Artist Radios still show different
artists four weeks running. A genre, artist or decade still has to be able to
fill a mix to get a number, so a small library can come out with fewer than
you asked for; the numbering stays 1, 2, 3 with no gaps. If you lower a number,
the playlists above it stay in your library and stop being refreshed, because
the plugin never deletes a playlist. Delete them by hand if you do not want
them. To switch a family off altogether, use its switch.

### Deep library and Never Played (0.9.35)

The mixes draw from a candidate pool, not from the whole library: everything
you starred, plus the songs on your 100 newest, 100 most played and 100 most
recently played albums. That is the music you care about and it is cheap to
read, but on a large library most albums are never in it. Two switches reach
further, both **off by default**:

| Switch | Key | What it does |
|---|---|---|
| Deep library | `deepLibrary` | Each Genre Radio and each decade mix is topped up from the whole library: one `getRandomSongs` request per mix, asked for by genre or by the decade's years. The songs you play still lead, the rest of the mix is no longer limited to the pool. A decade under "Decades: always include" is fetched before the decades are ranked, so a decade you own but have not played lately can fill a mix and take its weekly place. |
| Never Played | `enableNeverPlayed` | One more playlist, "Never Played": songs you own with no play at all, a different pick each day. It looks through 500 random songs of the whole library per run on top of the pool. |

Both respect "Draw mixes only from these libraries", the three "never in a mix"
fields and "Most tracks from one artist". With Deep library on, the lower part
of a Genre Radio or decade mix changes from day to day, because the library
answers a random request differently each time. The Genre Radios themselves are
still your most played genres; Deep library widens what is inside them, not
which genres they are.

### Choosing your decades

By default the decade mixes pick your six strongest decades (plays, plus one
per song you own) and show two of them each week. Two fields change that
(navibeat-mixes#20):

| Field | Key | Effect |
|---|---|---|
| Decades: always include | `decadesInclude` | These decades are always in the pool, first, oldest first, even when they are not in your top six. The automatic ranking fills the rest, so the pool holds six decades, or more if you list more than six. |
| Decades: never include | `decadesExclude` | These decades are no longer picked for a decade mix. The next strongest one takes the place. A decade listed in both fields is left out. |

Per account: separate parts with `;` and write `user: decades` for one
account, for example `1970s; nenad: 1960s; ana: 1980s, 1990s`. That account
uses its own list, everyone else the part without a name. Usernames match
ignoring case. A value without `;` works exactly as before.

Write them comma separated: `1960s, 1970s`. `1960` and `1965` also mean the
1960s, and `60s`, `'60s` or `1960's` works too; the two digit forms `00s`, `10s` and
`20s` mean the 2000s, 2010s and 2020s, so the 1920s have to be written as
`1920s`. An entry the plugin cannot read is skipped and the rest still apply.

An included decade still needs at least 10 songs a mix can use, counting no
more than "Most tracks from one artist" per artist. One with fewer is left out
of the pool, because it would otherwise take a weekly slot and come out as a
missing playlist. The rotation stays two decades a week over the whole pool,
so with eight decades included each one comes round every four weeks. Leave
both fields empty and the decades are exactly what they were before.

Each decade has its own playlist, and the plugin never deletes one. A decade
mix you already have for a decade you now exclude stays in your library and
simply stops being refreshed, the same as a decade that rotates out for the
week. Delete it by hand if you do not want it.

### Never in a mix (0.9.35)

Three optional fields in the **Never in a mix** group keep music out of every
mix, and out of the plugin's [similar songs](#personal-similar-songs-0934-navidrome-0650-or-newer)
answers. All three are empty by default, and then nothing changes.

| Field | Key | Effect |
|---|---|---|
| Artists never in a mix | `neverArtists` | Comma separated artist names. Songs whose artist tag is one of them are left out. Upper and lower case do not matter; the name has to be the whole tag, so `Raffi` does not match `Raffi & Friends`. |
| Genres never in a mix | `neverGenres` | Comma separated genres: `Audiobook, Children, Christmas`. A song that carries any of them, in any of its genre tags, is left out. |
| Skip songs rated at or below this many stars | `skipRatedAtOrBelow` | `0` is off. `2` leaves out every song you rated 1 or 2 stars. Songs you never rated always stay. The rating is each account's own. |

This is different from "Genres to ignore" under Tuning. That one keeps the
songs and only stops treating the genre as a signal; these three remove the
songs. The log says how many were left out for each account on each run.

For similar songs the plugin looks each candidate song up (one `getSong` call
per song) only when one of the three fields is filled in.

### On a server with more than one account

**Mixes are per person.** Everyone who plays music gets their own set, built
from their own listening, and each set is private to its owner.

That is the right default for a server where everyone wants them, and the wrong
one for a server where one person does. Twenty playlists per account adds up,
and an account that never asked for this still gets them. So **"Build mixes only
for these accounts"** takes a comma separated list of usernames. Leave it empty
and everyone gets mixes, exactly as before. Fill it in and the accounts you
leave out get nothing, and cost nothing: a skipped account also skips the
roughly 300 Subsonic calls a run spends on it.

Play history is still collected for everyone, because it is cheap and it means
an account you add to the list later starts with real evidence instead of
warming up for weeks.

**One thing this cannot change:** Navidrome shows an admin every playlist on the
server, including other people's private ones. That is Navidrome's own rule, not
this plugin's, so an admin account will always see more playlists than a regular
one. Narrowing the list above is what shortens it.

### Blend: two people on one server (0.9.30)

**"Blend: pairs of accounts"** takes pairs of usernames joined by a plus,
separated by commas: `nenad+ana, nenad+marko`. Each pair gets one Blend
playlist, with a copy in each of the two accounts, built from what both of them
play: the songs you both play come first, then one favourite from each of you
in turn. Leave the field empty and no Blend is written, which is what every
install did before this setting existed.

The history is the plugin's own listening clock, so
it covers what each of you played since the plugin was installed. Each person
needs at least 10 different songs in it, or the log says the Blend was skipped.
A copy only ever holds tracks its owner's account can see.

The description carries one more machine line for NaviBeat, which draws both of
you and how close your taste is on the tile:

```
nbblend1:72:214:ana:nenad
```

Fields: the match (the share of the lighter listener's played songs the other
has played too, 0 to 100), how many songs you both play, and the two usernames
in sorted order with `%`, `:`, CR and LF escaped as `%25`, `%3A`, `%0D`, `%0A`.

An account left out of "Build mixes only for these accounts" gets no copy of
its Blend. Removing a pair stops refreshing its Blend; the playlist stays until
you delete it.

### Drawing mixes from some libraries only

If one Navidrome library keeps landing in mixes where it does not belong, a
study playlist library or the children's music for instance, set `libraries`
to the ids of the libraries the mixes should draw from, comma separated. The
id is the number in the library's URL in Navidrome's own settings. Leave it
empty and the mixes draw from every library the account can see, which is what
every install did before this setting existed. The listening clock still counts
every play; only which tracks a mix can pick is narrowed. An id the account cannot see
is skipped and named in the log, so one typo among good ids stops nothing
(0.9.14; before that, Navidrome refused the whole call). When an account can see
none of the configured ids, it gets no mixes at all and the log says so, naming
the ids and the account (0.9.17). Before 0.9.17 that account drew from every
library it could see, which is the opposite of what the setting asks for.

### On a slow server

Navidrome stops any plugin call after 30 seconds, and a full run is about 300
Subsonic calls per account plus the playlist writes, which a NAS in the middle
of a library scan cannot always fit in one call. So the plugin does not try
to. It works for `budgetSeconds` (15 by default), checks the clock after every
page it fetches and every playlist it writes, and stops as soon as the time
left is shorter than the last step took. What it has by then is saved: the
playlists already written go in a per-day ledger, and a half-built candidate
pool is parked in the plugin's own key-value store, compressed, so the next
call carries on from that page instead of starting over. Then it asks
Navidrome to call it again five seconds later, and keeps doing that until
every mix is written. A plugin load works the same way: the first generation
is scheduled a few seconds after the load rather than run inside it. The log
says what happened at each hand-over ("budget of 15s spent after 13.2s ...
continuing in 5s as navibeat-mixes-continue-2"). A chain that is still
moving is never cut, however many calls it takes; one that gets no further
three calls in a row is given up for the day, and the log says so once.

**If the log still shows "context deadline exceeded", lowering `budgetSeconds`
will not help, and here is why.** The budget is read between units of work,
never during one, and a request already on its way to the server cannot be
called back from inside the plugin. So when a single Subsonic call takes
longer than the 30 seconds Navidrome allows, the plugin is killed before it
ever reaches the line that would look at your setting, and 3 seconds and 25
seconds die at exactly the same moment. This is what a Raspberry Pi 3B did on
2026-09-13, freshly upgraded and still indexing.

The plugin handles that case itself, from 0.9.12. It writes a mark into its
own store before the work and clears it when the call returns, so a call that
finds the mark still there knows the previous one was killed. From 0.9.27 each
generation call also schedules its own successor two minutes out before it
starts (a re-roll from NaviBeat does not need one, it is retried by the next
control poll), and
withdraws it when it returns, so a killed call is followed by the next attempt
two minutes later instead of the next daily run. Each kill in a
row takes a smaller bite: a quarter of the albums per list page, then a
twentieth, then the same without the one call that cannot be made smaller
(`getStarred2` takes no size parameter, so the only way to ask for less of it
is not to ask). A bite that survives is remembered for the rest of the day, so
the run does not go back to the big one and get killed again. If even the
smallest bite is killed, the plugin says so in one line and stops asking for
continuations until the next daily run, rather than adding load to a machine
that has already shown it cannot serve the call. `budgetSeconds` still cannot
go below 3 or above 25, and on a machine like that it is not the knob that
matters.

### Why the genre threshold exists

Tagging tools sometimes write a single genre across an entire library. One real
collection had one genre on 15316 of its 15520 tracks. Selecting on a genre
like that is indistinguishable from selecting at random, so any genre covering
more than `genreNoiseThreshold` of your library is ignored as a signal. Your
files are never modified.

## Building from source

```bash
make          # produces navibeat-mixes.ndp (0.64+) and navibeat-mixes-navidrome-0.63.ndp
make test     # unit tests, run natively
```

Both toolchains work and the Makefile picks whichever you have. TinyGo is worth
installing, it more than halves the binary that ships to every user:

| Toolchain | Size |
|---|---|
| TinyGo | **2.0 MB** |
| Standard Go | 4.2 MB |

(Measured on 0.9.9, which added `compress/gzip` for the parked candidate pool.)

## Development

You need a scratch Navidrome. **Never point this at a server you care about.**

```bash
make          # build both .ndp files
dev/up.sh     # throwaway Navidrome 0.63.1 on port 4544, the 0.63 file installed and enabled
dev/verify.sh # assert the plugin loaded and did its job
```

Three things about the dev loop that are easy to lose an hour to:

1. **A discovered plugin is not an enabled plugin.** Navidrome writes it to the
   database with `enabled=0` and waits for you to approve its permissions.
2. **It disables itself again on every file change**, and the approval only
   sticks if you set it *after* the server has recorded the new file's hash.
   Approve after the restart, not before.
3. **Do database edits with `docker exec`, inside the container.** Editing the
   SQLite file from the host while the server has it open made the server
   report `database disk image is malformed`.

A fresh Navidrome has no listening history, so seed some:

```bash
docker exec -u root nd-dev sqlite3 /data/navidrome.db \
  "INSERT OR REPLACE INTO annotation (user_id, item_id, item_type, play_count, play_date, starred, starred_at)
   SELECT (select id from user limit 1), id, 'media_file', 6,
          datetime('now','-8 months'), 1, datetime('now','-8 months')
   FROM media_file ORDER BY id LIMIT 25;"
```

## How clients can recognise these playlists

A Navidrome plugin cannot serve HTTP, register a route, or draw any UI. The
only surface it has is the playlists it creates, so each description carries
the sentence a person reads, one line of attribution, and one machine line:

```
Morning mix, built from what you actually play at this time of day. Refreshes daily.
Made by NaviBeat  ·  navibeat.app
nb1:timeofday:morning:2026-07-28:affinity:30
```

Machine line fields, colon separated: schema version, kind, slot, generation
date, mode, track count.

Clients that know nothing about this show two short extra lines, which is
harmless. Clients that do understand it can hide the machine line and render
something richer.

The order is deliberate. `playlist.comment` is declared `varchar(255)` in the
schema and simply is not enforced today. If that ever changes, truncation eats
from the end, taking the machine tail first and leaving a description a person
can still read.

If you are writing a client: key your detection on the `nb1:` line, never on
the playlist name, because the prefix is user-configurable. Treat anything
malformed or truncated as "not mine" so you never restyle a playlist somebody
made by hand.

## What it looks like in NaviBeat

**This plugin is not a NaviBeat feature and it never became one.** It writes
ordinary playlists through the Subsonic API, so the Navidrome web UI, Symfonium,
Amperfy, play:Sub and anything else all see them, and nothing is installed on the
client side. That is the whole design and it is not going to change.

What NaviBeat does is **read the machine line described above** instead of
printing it. Same playlists, same server, one client that understands what it is
looking at.

![The NaviBeat Mixes shelf on macOS](docs/img/navibeat-mixes-shelf.png)

That screenshot was taken at 20:29, which is the point of the first tile.

- **The mix for the current part of the day leads.** Evening is first in the
  evening, Morning is first in the morning. The shelf reorders itself rather than
  making you find the right one.
- **Each mix draws its own generated cover** instead of the four-square mosaic a
  client falls back to when a playlist has no artwork.
- **One line of state under each tile.** "Still learning you" while the server is
  still building that mix from raw popularity, and "Updated today" or "Updated
  yesterday" once it is running on your own listening. It is the only fact about
  a generated playlist worth a line.
- **The shelf does not exist unless the plugin does.** No empty rail, no promise
  of a feature you have not installed.

![Per-mix covers and the freshness line](docs/img/navibeat-mixes-tiles.png)

Every other client shows these playlists as rows with two extra lines of text
under them, which is harmless and was designed to be. If you write a client and
want the same, the format is documented above and you are welcome to it.

### You choose how they are drawn, here, not in the app

**Settings > Plugins > NaviBeat Mixes > How NaviBeat draws them.** The choice
lives here rather than in NaviBeat for a simple reason: a setting inside the app
for a feature that lives in a plugin is a dead switch for everyone who never
installed the plugin.

**`cover`** is the default and what every existing install already sees: one
generated cover per mix, stable from day to day.

![The cover style](docs/img/style-cover.png)

**`button`** trades the artwork for width. The row becomes compact buttons with
an icon per mix, which is worth it when a shelf of six covers starts reading as
one thing repeated rather than six different mixes.

With the button style, the label is the playlist name as rendered now, prefix
removed.

![The button style](docs/img/style-button.png)

**`mosaic`** steps aside entirely and lets your server's own four-square album
grid through, the same artwork every other client draws. A playlist your server
has not built a mosaic for yet falls back to the generated cover until it has,
so the first minute after switching can look mixed.

![The mosaic style](docs/img/style-mosaic.png)

When the style is `button`, **Button icons and colours** lets you set an icon and
a colour per mix family. Both are optional: leave them empty and each family gets
a sensible one, which is what the screenshot above shows.

> **A saved setting applies by itself.** Navidrome reloads an enabled plugin
> when its settings are saved, and the plugin rebuilds the mixes a few seconds
> after every load, so there is nothing to restart. Earlier versions of this
> page said to restart Navidrome after changing a setting; that was never
> needed.

## Support

This plugin is free and always will be. If it earns you a few good mornings:

[<img src="https://img.shields.io/badge/Buy%20Me%20a%20Coffee-FFDD00?style=for-the-badge&logo=buymeacoffee&logoColor=black" alt="Buy Me a Coffee">](https://buymeacoffee.com/nenadjokic)

[<img src="https://img.shields.io/badge/PayPal-0070BA?style=for-the-badge&logo=paypal&logoColor=white" alt="PayPal">](https://paypal.me/nenadjokicRS)

## About NaviBeat

NaviBeat is a music player for your own Navidrome or OpenSubsonic server, on
iPhone, iPad, Mac, Apple TV, Apple Watch and Linux. This plugin is a separate,
free, open-source project that works with every client, not just that one.

[navibeat.app](https://navibeat.app)

## Star History

<a href="https://www.star-history.com/#nenadjokic/navibeat-mixes&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=nenadjokic/navibeat-mixes&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=nenadjokic/navibeat-mixes&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=nenadjokic/navibeat-mixes&type=Date" />
  </picture>
</a>

## Licence

**GPL-3.0-or-later**, the same licence as Navidrome itself.

This is not a preference, it follows from how the plugin is built: it links
Navidrome's own Go plugin development kit into the compiled `plugin.wasm`, and
Navidrome is GPL-3.0. Distributing that binary therefore means distributing
GPL-3.0 code, so the whole plugin is GPL-3.0.

It also happens to be the right choice. It matches the project it extends, it
is the licence the self-hosted community expects, and it guarantees that anyone
who ships a modified version of this plugin has to publish their changes.

Nothing here restricts any music player that merely reads the playlists it
creates. Reading a playlist over the Subsonic API is two separate programs
talking over a network protocol, not a derived work.
