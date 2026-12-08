// NaviBeat Mixes: a Navidrome plugin that builds listening-aware playlists.
//
// Three units with separate jobs, so a fault in one cannot take the others
// down:
//
//   - Collector (Scrobbler): watches plays and keeps an hour-of-day histogram.
//     It owns no playlist logic.
//   - Generator (SchedulerCallback): selects tracks and writes playlists. It
//     reads the histogram and never writes it.
//   - Lifecycle: registers the schedule on load.
//
// The Subsonic API exposes only a track's LAST play, never the individual
// plays, so hour-of-day affinity cannot be derived from the API at any price.
// Watching the scrobbles go past is the only route, which is why the plugin
// needs a warm-up period and says so in every playlist it writes.
package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/extism/go-pdk"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/lifecycle"
	"github.com/navidrome/navidrome/plugins/pdk/go/scheduler"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"

	"github.com/nenadjokic/navibeat-mixes/internal/clock"
	"github.com/nenadjokic/navibeat-mixes/internal/collector"
	"github.com/nenadjokic/navibeat-mixes/internal/config"
	"github.com/nenadjokic/navibeat-mixes/internal/library"
	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
	"github.com/nenadjokic/navibeat-mixes/internal/naming"
	"github.com/nenadjokic/navibeat-mixes/internal/protocol"
	"github.com/nenadjokic/navibeat-mixes/internal/resume"
)

const (
	// The daily run. Its hour is the "Refresh hour" setting, 04:00 unless
	// changed (config.RefreshCron).
	scheduleID = "navibeat-mixes-daily"

	// How many albums to pull per list when assembling the candidate pool.
	albumPages = 100
	// Cap on stored per-track history, so state cannot grow without bound on
	// a very large library.
	histTrackCap = 5000
	// The control playlist is polled far more often than mixes are generated,
	// because a person who presses "re-roll" is standing there waiting.
	controlScheduleID = "navibeat-mixes-control"
	controlCron       = "*/5 * * * *"
	controlName       = "NaviBeat control"

	// A run that does not fit in one host call continues in another one a few
	// seconds later. See internal/resume for why this exists at all, and
	// resume.Continue for why the schedule id is numbered rather than fixed.
	continueDelaySec = 5
	// The first generation after a load is a scheduled call, not part of
	// OnInit: the host kills a plugin call after 30 seconds, OnInit included
	// (plugins/capability_lifecycle.go goes through the same
	// callPluginFunction as a callback), and on 2026-09-02 a slow server
	// logged "Plugin init function failed ... context deadline exceeded"
	// while OnInit was still fetching the first user's pool. Ten seconds is
	// long enough for the host to finish loading everything else first.
	initDelaySec = 10
	ledgerKey    = "run:ledger"
	// A parked candidate pool outlives the run it belongs to by a day at
	// most; DecodePool refuses it by key long before that.
	poolTTLSec = 24 * 60 * 60
	// The server's offset from UTC in minutes, learned from the daily run
	// (see learnClock). Absent until the first daily run after 0.9.35.
	clockKey = "clock:offset"
	// How many songs a "Deep library" top-up asks the server for, per genre
	// or decade. Well above the largest mix (200), so the per-artist cap has
	// enough different artists to choose from.
	deepTopUp = 300
)

// The server's wall clock.
//
// time.Now() inside the plugin is UTC on every server (internal/clock has the
// measurement), so everything that means "what time is it for the person
// listening" goes through hostNow instead: the hour a play is bucketed under,
// the day the run ledger belongs to, the year Wrapped is named after, the
// date in a playlist's machine line. Durations and budgets keep time.Now.
//
// hostOffsetMin is read from the store at the start of every host call
// (loadClock), never carried from one call to the next: Navidrome may serve
// each call from a fresh instance, and a package variable is only as old as
// the instance.
var hostOffsetMin int

func loadClock() {
	hostOffsetMin = 0
	data, ok, err := host.KVStoreGet(clockKey)
	if err != nil || !ok {
		return
	}
	if n, err := strconv.Atoi(string(data)); err == nil && n > -24*60 && n < 24*60 {
		hostOffsetMin = n
	}
}

func hostTime(t time.Time) time.Time { return t.In(clock.Zone(hostOffsetMin)) }

func hostNow() time.Time { return hostTime(time.Now()) }

// learnClock is called when the DAILY schedule fires, and only then: that
// callback is the one moment the plugin knows what the server's clock reads
// (localHour:00, Navidrome's cron runs on the server's local time). The
// difference to the plugin's own UTC reading is the server's offset. It is
// learned again on every daily run, so a daylight saving change is picked up
// the next morning with nobody touching a setting.
//
// Until the first daily run after an upgrade nothing is known and the offset
// stays 0, which is exactly how every version before 0.9.35 behaved.
func learnClock(localHour int) {
	offset, ok := clock.InferOffset(time.Now(), localHour)
	if !ok {
		logf("the daily run reached the plugin late, so the server's clock was not read from it this time (still %s)", clock.Label(hostOffsetMin))
		return
	}
	_, known, _ := host.KVStoreGet(clockKey)
	if known && offset == hostOffsetMin {
		return
	}
	if err := host.KVStoreSet(clockKey, []byte(strconv.Itoa(offset))); err != nil {
		logf("could not remember the server's clock: %v", err)
		return
	}
	logf("server clock is %s, read from the %d:00 daily run (the plugin's own clock is always UTC); time-of-day mixes, the daily refresh date and Wrapped's year follow it, and the listening record was moved from %s",
		clock.Label(offset), localHour, clock.Label(hostOffsetMin))
	hostOffsetMin = offset
}

func init() {
	lifecycle.Register(&plugin{})
	scheduler.Register(&plugin{})
	// Capability is decided by which functions the WASM exports, not by
	// anything in the manifest. Registering here is what makes the host
	// deliver play events.
	scrobbler.Register(&plugin{})
	// The library package keeps itself free of the plugin SDK so its tests run
	// as ordinary Go, so it reaches the host log through this instead.
	library.Logf = logf
}

type plugin struct{}

var (
	_ lifecycle.InitProvider     = (*plugin)(nil)
	_ scheduler.CallbackProvider = (*plugin)(nil)
)

// OnInit registers the daily schedule and asks for a generation a few
// seconds out, so a user who just installed the plugin sees playlists within
// the minute rather than tomorrow morning. First impressions decide whether
// the plugin stays enabled.
//
// The generation is NOT run inline (0.9.1 to 0.9.8 did): OnInit is a plugin
// call like any other and the host kills it at 30 seconds, and a slow server
// took longer than that on the first user's pool alone. Scheduled, the same
// work runs under the budget and the continuation chain like every other run.
func (p *plugin) OnInit() error {
	loadClock()
	// Saving the settings reloads the plugin, so a changed refresh hour is
	// registered here with no restart.
	cfg := config.Load(func(key string) string { v, _ := pdk.GetConfig(key); return v })
	if _, err := host.SchedulerScheduleRecurring(cfg.RefreshCron(), "generate", scheduleID); err != nil {
		logf("could not register the daily schedule: %v", err)
	}
	if _, err := host.SchedulerScheduleRecurring(controlCron, "control", controlScheduleID); err != nil {
		logf("could not register the control poll: %v", err)
	}
	// The host forgets every schedule when the plugin unloads, so a
	// continuation remembered from before this load is stale by definition.
	if stale := resume.CancelStale(hostScheduler{}, hostStore{}); stale != "" {
		logf("forgot the continuation %s left over from before this load", stale)
	}
	// 0.9.4: a load is a fresh start. 0.9.1's ledger made an upgrade on the
	// same day report "generation complete in 0s" and build nothing, because
	// the morning's run had already marked every user done. Someone who just
	// installed or upgraded the plugin is owed a full run now, so the day's
	// ledger is forgotten before it starts.
	saveLedger(resume.NewLedger(resume.DayOf(hostNow())))
	// And so is the kill count, along with the bite the last instance settled
	// on. A mark left by the instance that was just unloaded belongs to a
	// chain the host has already forgotten, and starting the first run after
	// an upgrade under yesterday's punishment would hide whether the upgrade
	// is what helped.
	resume.ClearWatch(hostStore{})
	resume.ClearPace(hostStore{})
	// "Once per load" log lines may be said again after this load.
	_ = host.KVStoreDelete(onceKeyPrefix + onceSimilarNoUser)
	// No running id here: OnInit is not a scheduler callback, so the successor
	// is numbered from the note alone, which after CancelStale above is empty.
	id, err := resume.Continue(hostScheduler{}, hostStore{}, initDelaySec, "generate", "")
	if err != nil && id == "" {
		logf("could not schedule the first generation: %v", err)
		return nil
	}
	if err != nil {
		logf("the first generation %s is scheduled but could not be noted: %v", id, err)
	}
	logf("first generation scheduled in %ds as %s, so the load stays inside the host's deadline", initDelaySec, id)
	return nil
}

// hostScheduler and hostStore hand the real host functions to the resume
// package, which is kept free of the plugin SDK so its tests run as ordinary
// Go against a fake that behaves the way Navidrome's scheduler does.
type hostScheduler struct{}

func (hostScheduler) ScheduleOneTime(delay int32, payload, id string) (string, error) {
	return host.SchedulerScheduleOneTime(delay, payload, id)
}
func (hostScheduler) CancelSchedule(id string) error { return host.SchedulerCancelSchedule(id) }

type hostStore struct{}

func (hostStore) Get(key string) ([]byte, bool, error) { return host.KVStoreGet(key) }
func (hostStore) Set(key string, value []byte) error   { return host.KVStoreSet(key, value) }
func (hostStore) Delete(key string) error              { return host.KVStoreDelete(key) }
func (hostStore) SetWithTTL(key string, value []byte, ttl int64) error {
	return host.KVStoreSetWithTTL(key, value, ttl)
}

// runningScheduleID is the id of the scheduler callback currently executing,
// set by OnCallback and empty everywhere else. The plugin is one WASM instance
// serving one call at a time, so a package variable is the whole of it.
var runningScheduleID string

// scheduleContinuation asks the host for one more generate call, and says
// what the budget looked like when it gave up, so the log can tell a chain
// that is making progress from a server that is simply too slow.
//
// It goes through call.HandOver rather than resume.Continue directly, so the
// fallback armed by takeBite is withdrawn by its own id before the
// continuation is registered (GitHub issue #18, see internal/resume/call.go).
func scheduleContinuation(call *resume.Call, budget *resume.Budget, username string) {
	id, err := call.HandOver(hostScheduler{}, hostStore{}, continueDelaySec, "generate", runningScheduleID)
	if err != nil && id == "" {
		logf("could not schedule the continuation: %v", err)
		return
	}
	if err != nil {
		// #501871: the schedule IS registered, only the note about it failed.
		// The chain continues, and the next successor is numbered from the id
		// that is running rather than from the note, so it cannot collide.
		logf("the continuation %s is scheduled but could not be noted: %v", id, err)
	}
	logf("budget of %v spent after %v (%d steps, the last took %v) with %s unfinished, continuing in %ds as %s",
		budget.Limit(), budget.Elapsed().Round(time.Millisecond), budget.Steps(),
		budget.LastStep().Round(time.Millisecond), username, continueDelaySec, id)
}

// OnCallback runs whichever job fired. The control poll is deliberately a
// separate schedule from generation: a malformed command must not be able to
// stop the mixes from being refreshed, which is the whole reason the design
// keeps these two apart.
func (p *plugin) OnCallback(req scheduler.SchedulerCallbackRequest) error {
	// #501871: remember which schedule id is running, so a continuation asked
	// for during this call is never numbered onto the id the host still holds
	// in its map. Cleared on the way out: outside a callback there is no
	// running id, and a stale one would misnumber the control path.
	runningScheduleID = req.ScheduleID
	defer func() { runningScheduleID = "" }()
	loadClock()
	// Only the recurring daily schedule: a continuation, the first run after
	// a load and the control poll all fire at times that say nothing about
	// the server's clock.
	if req.ScheduleID == scheduleID {
		cfg := config.Load(func(key string) string { v, _ := pdk.GetConfig(key); return v })
		learnClock(cfg.RefreshHour)
	}
	if req.Payload == "control" {
		return pollControl()
	}
	return generateAll()
}

// takeBite reads the watchdog mark and decides how much work this call may
// bring back in one go. It is the first thing a generating call does, because
// the mark is the only thing in the store that a KILLED call leaves behind.
// See internal/resume/watchdog.go for why the budget cannot see a kill at all.
//
// It also arms the fallback successor before any work starts (GitHub issue
// #18): a call the host kills schedules nothing on its own, so without the
// fallback the next call after a kill was the next day's run, long after the
// mark had expired, and the ladder below never moved. The caller must defer
// call.Return, which withdraws the fallback on every path that returns.
//
// ok is false when every rung of the ladder has been killed. Nothing is armed
// then, and the caller returns without asking for a continuation: on that
// server one host call outlasts the host's own deadline, and no bite this
// plugin can take fits inside it, so another call is load and nothing else.
//
// `control` is true for a re-roll from the control playlist, which arms no
// fallback: see resume.BeginControlCall for the chain 0.9.27 broke that way.
func takeBite(day string, control bool) (*resume.Call, bool) {
	var call *resume.Call
	if control {
		call = resume.BeginControlCall(hostStore{}, day, albumPages)
	} else {
		call = resume.BeginCall(hostScheduler{}, hostStore{}, day, albumPages, "generate", runningScheduleID)
	}
	watch, bite := call.Watch, call.Bite
	if watch.Kills > 0 {
		where := watch.Phase
		if watch.User != "" {
			where += " for " + watch.User
		}
		skipping := ""
		if bite.SkipStarred {
			skipping = " and skipping the starred list"
		}
		logf("the previous call never returned (killed in %s), %d in a row now: asking for %d albums per list%s",
			where, watch.Kills, bite.AlbumPages, skipping)
	}
	if bite.GiveUp {
		logf("giving up for now: %d calls in a row were killed by the host before they could return, "+
			"the last of them asking for a single album and no starred list. This server needs longer "+
			"for one call than the host allows a plugin, so retrying every %ds would only add load. "+
			"The next attempt is the daily run.", watch.Kills, resume.FallbackDelaySec)
		return call, false
	}
	if call.FallbackErr != nil && call.Fallback == "" {
		logf("could not arm the fallback for a killed call: %v", call.FallbackErr)
	} else if call.FallbackErr != nil {
		logf("the fallback %s is armed but could not be noted: %v", call.Fallback, call.FallbackErr)
	}
	return call, true
}

// releaseWatch is what every call that RETURNS does on its way out: the mark
// goes, because the mark means "still working", and a bite below the full one
// is remembered, because this call returning is the only evidence there is
// that the bite fits on this server.
func releaseWatch(watch *resume.Watch, bite resume.Bite, day string) {
	resume.ClearWatch(hostStore{})
	// The bite is remembered only when this call actually reached the work
	// that gets killed. A call that returned early, because every user was
	// already done or because the server has no users, has proved nothing
	// about how much this machine can carry, and remembering a punished bite
	// on that evidence would slow the rest of the day down for nothing.
	if watch.Phase != phasePool && watch.Phase != phaseMixes {
		return
	}
	if err := resume.SavePace(hostStore{}, day, bite.Rung); err != nil {
		logf("could not remember the working bite: %v", err)
	}
}

// armWatch marks where the work is about to go, so a kill leaves the phase
// behind it rather than only the fact that something died.
// The phases a generating call passes through, named once so the log line
// after a kill and the test of what counts as evidence cannot drift apart.
const (
	phaseUsers = "listing users"
	phasePool  = "the candidate pool"
	phaseMixes = "writing mixes"
)

func armWatch(watch *resume.Watch, phase, username string) {
	if err := watch.Arm(hostStore{}, phase, username); err != nil {
		logf("could not arm the watchdog: %v", err)
	}
}

// generateAll rebuilds every enabled mix for every user, within the host's
// call budget, and continues in a later call when it cannot finish.
//
// Errors are logged and the run continues. One user with an odd library, or
// one mix that cannot be built, must not stop the others from being written.
//
// Found on a live server (2026-08-21): Navidrome kills a scheduler callback
// after about 30 seconds ("module closed with context deadline exceeded"),
// and a five-account server with one large library cost more than that, so
// every night only the first part of the plan was refreshed and the
// time-of-day mixes, last in the plan, never were. The run now keeps a
// per-day ledger of what it has written, stops when its time budget is
// spent, and asks the host to call it again in a few seconds; the next call
// skips everything already in the ledger.
//
// Found again on the same server (2026-09-02), slower still: the candidate
// pool alone took longer than 30 seconds, and the budget was only checked
// after it, so nothing was written for a week. The budget is now checked
// after every Subsonic page, a half-built pool is parked in the kvstore for
// the next call, and each call stops as soon as the time left would not fit
// a step like the last one (see resume.Budget).
func generateAll() error {
	cfg := config.Load(func(key string) string { v, _ := pdk.GetConfig(key); return v })
	budget := resume.StartBudget(time.Duration(cfg.BudgetSeconds)*time.Second, time.Now)
	day := resume.DayOf(hostNow())
	ledger := loadLedger(day)

	call, ok := takeBite(day, false)
	if !ok {
		return nil
	}
	watch, bite := call.Watch, call.Bite
	// Every path out of here is a path that RETURNED, which is the whole
	// meaning of the mark. A killed call runs no deferred function, so the
	// mark it leaves behind is exactly the evidence the next call reads, and
	// the fallback it leaves pending is the call that will read it.
	defer releaseWatch(watch, bite, day)
	defer call.Return(hostScheduler{}, hostStore{})
	armWatch(watch, phaseUsers, "")

	users, err := host.UsersGetUsers()
	if err != nil || len(users) == 0 {
		admins, aerr := host.UsersGetAdmins()
		if aerr != nil || len(admins) == 0 {
			logf("no users available, nothing to generate")
			return nil
		}
		users = admins
	}

	skipped := 0
	for _, u := range users {
		// The whole point of the setting is HERE, before the work rather than
		// after it: a skipped user costs about 300 Subsonic calls less, which
		// on a five account server is most of the run.
		if !cfg.BuildsFor(u.UserName) {
			skipped++
			continue
		}
		if ledger.UserDone(u.UserName) {
			continue
		}
		finished, err := generateForUser(cfg, u.UserName, ledger, budget, bite, watch)
		if err != nil {
			logf("user %s: %v", u.UserName, err)
		}
		saveLedger(ledger)
		if !finished {
			// Out of time with work left: hand the rest to the next call
			// rather than be killed mid-write with nothing to say about it.
			scheduleContinuation(call, budget, u.UserName)
			return nil
		}
	}
	if skipped > 0 {
		// Said out loud once per run. A setting that silently stops the plugin
		// from doing anything is the setting people file bugs about, and a
		// typo in the list is exactly how that happens.
		logf("skipped %d user(s): not in the configured account list", skipped)
	}
	// The other half of the same setting (issue #17): a name in the list that
	// Navidrome never handed over. Said once per finished run, by name,
	// because nothing else anywhere says why that account has no playlists.
	handed := make([]string, len(users))
	for i, u := range users {
		handed[i] = u.UserName
	}
	for _, name := range cfg.NotHandedOver(handed) {
		logf("account %s is in \"Build mixes only for these accounts\" but Navidrome did not hand it to the plugin, so it gets no mixes. "+
			"Allow it on the plugin's Users Permission card (Settings, Plugins, NaviBeat Mixes: \"Allow all users\", or tick the account), and check the spelling", name)
	}
	logf("generation complete for %s in %v", day, budget.Elapsed().Round(time.Millisecond))
	return nil
}

func loadLedger(day string) *resume.Ledger {
	data, ok, err := host.KVStoreGet(ledgerKey)
	if err != nil || !ok {
		return resume.NewLedger(day)
	}
	return resume.Decode(data, day)
}

func saveLedger(l *resume.Ledger) {
	if err := host.KVStoreSet(ledgerKey, l.Encode()); err != nil {
		logf("could not save the run ledger: %v", err)
	}
}

// The parked candidate pool, one key per user, kept only between the calls
// of one unfinished run.

func poolKey(username string) string { return "pool:" + username }

func loadPool(username, runKey string) *library.Pool {
	data, ok, err := host.KVStoreGet(poolKey(username))
	if err != nil || !ok {
		return nil
	}
	return library.DecodePool(data, runKey)
}

// parkPool saves the pool for the next call. A failed save is logged with
// the size, because the one way it fails is the kvstore's 1 MB cap, and the
// run still continues: the next call fetches the pool again, and the ledger's
// stall counter (resume.MaxStalls) stops that from going on forever.
func parkPool(username string, p *library.Pool) {
	data := p.Encode()
	if err := host.KVStoreSetWithTTL(poolKey(username), data, poolTTLSec); err != nil {
		logf("user %s: could not park the candidate pool (%d bytes): %v, the next call fetches it again",
			username, len(data), err)
	}
}

func deletePool(username string) {
	// A key that is not there is not an error worth a log line.
	_ = host.KVStoreDelete(poolKey(username))
}

// generateForUser writes one user's plan, skipping what the ledger already
// holds for today and stopping when the budget is spent. Returns whether the
// user is finished; false means "call again".
func generateForUser(cfg config.Config, username string, ledger *resume.Ledger, budget *resume.Budget,
	bite resume.Bite, watch *resume.Watch) (bool, error) {
	// The guard against a chain that cannot end. A user whose plan got no
	// further in each of the last few calls has a server this plugin cannot
	// serve today, and the log should say so once rather than every five
	// seconds. A slow chain that is still moving is left alone.
	if stalls := ledger.Stalled(username); stalls >= resume.MaxStalls {
		logf("user %s: giving up for today, %d calls in a row made no progress", username, stalls)
		deletePool(username)
		ledger.MarkUserDone(username)
		return true, nil
	}

	client := library.New(host.SubsonicAPICall, username)
	now := hostNow()

	// The release-date list is fetched only when New Music is enabled and set
	// to rank on it: it is the one consumer, and it costs up to albumPages
	// more getAlbum calls per user per run.
	byRelease := cfg.MixEnabled("newmusic") && cfg.NewMusicOrder == string(mixes.NewMusicByReleased)
	opts := library.CandidateOptions{
		AlbumPages:     bite.AlbumPages,
		SkipStarred:    bite.SkipStarred,
		ByReleaseDate:  byRelease,
		Year:           now.Year(),
		MusicFolderIDs: cfg.Libraries, // #502335
	}
	// The parked pool is only ever this run's: same day, same options, and
	// since #502335 the same library set: a pool parked for every library is
	// not this run's pool once the setting narrows it.
	//
	// The key deliberately carries the FULL page size and not the bite. A
	// shrunken bite is this same run continuing, and a pool fetched half at a
	// hundred albums a page and half at five is still this day's pool: the
	// items are added, never replaced, and every album is deduplicated by id.
	// Keying on the bite would throw the fetched half away at the exact
	// moment the server proved it cannot afford to fetch it again (#502323).
	runKey := ledger.Day + "|" + strconv.Itoa(albumPages) + "|" + strconv.FormatBool(byRelease) + "|" + strconv.Itoa(opts.Year) + "|" + strings.Join(cfg.Libraries, ",")

	pool := loadPool(username, runKey)
	parked := pool != nil
	loadedComplete := parked && pool.Complete
	// progress is the number Advance compares between calls: it grows with
	// every page fetched and again with every playlist written, so a call
	// that ends where the last one did is a stall and nothing else is.
	progress := func() int {
		n := len(pool.Items)
		if pool.Complete {
			n += 1 << 20
		}
		return n + (len(ledger.DoneSlots(username)) << 21)
	}
	armWatch(watch, phasePool, username)
	pool, err := client.Assemble(opts, pool, budget)
	pool.Key = runKey
	if err != nil {
		// Whatever was fetched before the failure is kept for the retry.
		parkPool(username, pool)
		ledger.Advance(username, progress())
		return true, err
	}
	if !pool.Complete {
		parkPool(username, pool)
		ledger.Advance(username, progress())
		logf("user %s: candidate pool at %d tracks from %d albums after %v, parked for the next call",
			username, len(pool.Items), pool.Albums(), budget.Elapsed().Round(time.Millisecond))
		return false, nil
	}
	switch {
	case loadedComplete:
		logf("user %s: candidate pool of %d tracks loaded from the last call", username, len(pool.Items))
	case parked:
		logf("user %s: candidate pool resumed and completed, %d tracks from %d albums after %v",
			username, len(pool.Items), pool.Albums(), budget.Elapsed().Round(time.Millisecond))
	}
	tracks := pool.Tracks()
	if len(tracks) == 0 {
		logf("user %s: no candidate tracks yet, skipping", username)
		deletePool(username)
		ledger.MarkUserDone(username)
		return true, nil
	}
	// "Never in a mix" (#503931) comes first, on the genres as tagged: the
	// denylist below strips genres that carry no signal, and a genre somebody
	// wants kept OUT must still be readable when this looks. With the three
	// settings empty it returns the pool untouched.
	never := cfg.Never()
	if kept := mixes.ApplyNever(tracks, never); len(kept) != len(tracks) {
		logf("user %s: %d of %d candidate tracks left out by the never in a mix settings", username, len(tracks)-len(kept), len(tracks))
		tracks = kept
	}
	tracks = mixes.FilterGenres(tracks, cfg.GenreDenylist, cfg.GenreNoiseThreshold)
	// A mix has to be worth opening: under this many tracks it is not
	// written, and a genre, artist or decade that cannot reach it gets no
	// number. 10 unless "Smallest mix worth making" says otherwise.
	minMixSize := cfg.MinMixSize

	state := loadState(username)
	seedFromHistory(username, state, tracks, cfg.MinEventsForAffinity, now)

	// Every mix is described in one place, so adding one is a line here rather
	// than a new branch. The SLOT is fixed per entry and is what identifies the
	// playlist (through the marker in its description), so a name that follows
	// the content, which the optional {subject} templates allow, renames the
	// playlist in place instead of leaving an orphan behind as rankings shift.
	// With no template set the name is fixed too, as it always was.
	type entry struct {
		key  string
		name string
		// def is the numbered default name, prefix included. name is the same
		// unless a {subject} template renamed the mix; def is what a name
		// collision falls back to.
		def   string
		slot  string
		human string
		kind  string
		sel   mixes.Selection
		// extra is one more machine line for the description, empty for every
		// mix except a Blend (#503551), which carries its blend line here.
		extra string
	}
	var plan []entry

	// addAs is add with the name spelled out in full: name is what the mix is
	// called now, def the numbered default it falls back to on a collision.
	addAs := func(key, name, def, slot, human, kind string, sel mixes.Selection) {
		if !cfg.MixEnabled(key) {
			return
		}
		sel.Slot = mixes.Slot(slot)
		plan = append(plan, entry{key, name, def, slot, human, kind, sel, ""})
	}
	add := func(key, name, slot, human, kind string, sel mixes.Selection) {
		addAs(key, cfg.Prefix+name, cfg.Prefix+name, slot, human, kind, sel)
	}
	// addSubject adds a mix whose name may follow its subject (the genre, the
	// artist, the decade) through the user's template. With no template the
	// name is the default, exactly as before. The description is not touched.
	addSubject := func(key, kind, subject, def, slot, human string, sel mixes.Selection) {
		addAs(key, cfg.SubjectName(kind, naming.Subject(subject), def), cfg.Prefix+def, slot, human, kind, sel)
	}

	add("rediscover", cfg.SlotNames["rediscover"], "rediscover", "", "rediscover",
		mixes.BuildRediscover(tracks, mixes.RediscoverOptions{
			Now:          now,
			MinAge:       time.Duration(cfg.RediscoverMonths) * 30 * 24 * time.Hour,
			RecentGrace:  30 * 24 * time.Hour,
			MinPlayCount: 3,
			Size:         cfg.MixSize,
			RelaxFloor:   30 * 24 * time.Hour,
			MinUseful:    cfg.MinMixSize,
		}))

	// The name is fixed here (no template applies to this mix) and the slot
	// never changes with the order; only the description says which "new" this
	// is, and the description is free to change.
	newMusicHuman := "NaviBeat Mixes: the newest additions to your library."
	if byRelease {
		newMusicHuman = "NaviBeat Mixes: the newest releases in your library."
	}
	add("newmusic", "New Music", "newmusic", newMusicHuman, "newmusic",
		mixes.BuildNewMusicBy(tracks, mixes.NewMusicOrder(cfg.NewMusicOrder), cfg.MixSize, cfg.MaxPerArtist))

	add("loved", "Your Loved Songs", "loved",
		"NaviBeat Mixes: everything you starred, oldest favourite first.", "loved",
		mixes.BuildLovedSongs(tracks, cfg.MixSize, cfg.MaxPerArtist))

	// On Repeat ranks by plays inside the window when this build reads the
	// server's own play history (history_scrobbles.go, Navidrome 0.64.0+),
	// and by the lifetime play count otherwise. PlanOnRepeat picks the
	// description that says which one happened. The history is read only
	// when the mix is switched on, so a user who turned it off pays nothing.
	onRepeatWindow := 30 * 24 * time.Hour
	if cfg.MixEnabled("onrepeat") {
		history := readPlayHistory(username, now, onRepeatWindow)
		if history != nil && history.Err != nil {
			logf("user %s: On Repeat could not read the play history, ranking by all-time plays: %v", username, history.Err)
		}
		onRepeatSel, onRepeatHuman := mixes.PlanOnRepeat(mixes.OnRepeatInput{
			Tracks: tracks, Now: now, Window: onRepeatWindow,
			Size: cfg.MixSize, MaxPerArtist: cfg.MaxPerArtist, History: history,
		})
		add("onrepeat", "On Repeat", "onrepeat", onRepeatHuman, "onrepeat", onRepeatSel)
	}

	add("essentials", "Your Essentials", "essentials",
		"NaviBeat Mixes: your most played of all time.", "essentials",
		mixes.BuildEssentials(tracks, cfg.MixSize, cfg.MaxPerArtist))

	add("discovery", "Weekly Discovery", "discovery",
		"NaviBeat Mixes: music you own, played once or twice, and then forgot.", "discovery",
		mixes.BuildDiscovery(tracks, now, 90*24*time.Hour, cfg.MixSize, cfg.MaxPerArtist))

	// "Deep library" (#503931): the fetches that reach past the candidate
	// pool. Each is one getRandomSongs call, made only for a mix that is
	// switched on, and the songs go through the
	// same "never in a mix" and genre denylist rules as the pool. A failed
	// call is logged and the mix is built from the pool alone, as it is with
	// the switch off.
	//
	// The answer is parked with the pool (library.Pool.SetExtra): the fetch
	// is random, and a run that continues in a second call must plan from
	// the same songs the first call planned from.
	deepFetched := false
	deep := func(what, key string, opts library.RandomOptions) []mixes.Track {
		extra, parked := pool.ExtraTracks(key)
		if !parked {
			opts.MusicFolderIDs = cfg.Libraries
			var err error
			if extra, err = client.RandomSongs(opts); err != nil {
				logf("user %s: could not reach the wider library for %s, building it from the usual candidates: %v", username, what, err)
				return nil
			}
			pool.SetExtra(key, extra)
			deepFetched = true
		}
		// A threshold of 1 strips only the denylisted genres: the "covers
		// most of the library" rule was already judged on the pool, and a
		// fetch asked for by genre is that genre on every track by design.
		return mixes.FilterGenres(mixes.ApplyNever(extra, never), cfg.GenreDenylist, 1)
	}

	// Never Played, off unless switched on. The pool reaches only the newest,
	// most played and most recently played albums, so the songs nobody ever
	// played are mostly outside it and one wide random fetch brings them in.
	if cfg.MixEnabled("neverplayed") {
		source := mixes.Merge(tracks, deep("Never Played", "neverplayed", library.RandomOptions{Size: library.MaxRandomSongs}))
		add("neverplayed", "Never Played", string(mixes.NeverPlayed),
			"NaviBeat Mixes: songs you own and have never played.", "neverplayed",
			mixes.BuildNeverPlayed(source, mixes.DayIndex(now), cfg.MixSize, cfg.MaxPerArtist))
	}

	// Numbered mixes. The NUMBER (the slot) is the identity and the subject goes
	// in the description, so by default the name does not change when the
	// ranking does. A {subject} template changes that on purpose: the playlist
	// is found by its marker, not its name, and is renamed in place (same id)
	// when its subject rotates.
	// Weekly rotation. The pool is deliberately DEEPER than the window: with
	// 20 artists showing 5 at a time, a listener meets a different five every
	// week and the whole library comes round eventually, instead of staring at
	// the same top five forever. Without a template only what is inside a
	// playlist moves; with one, the name follows the subject too.
	week := mixes.WeekIndex(now)

	// Same floor and same reason as the artist pool below: a genre that cannot
	// fill a mix must not be given a number it will then fail to use.
	// How many of each is a setting since 0.9.35 (defaults 3, 5, 3 and 2,
	// the old constants), and the pool behind each grows with it.
	for i, g := range mixes.Rotate(mixes.TopGenresOwning(tracks, cfg.GenrePoolSize(), minMixSize, cfg.MaxPerArtist), week, cfg.GenreRadioCount) {
		slot := mixes.NumberedSlot(mixes.GenreRadio, i+1)
		source := tracks
		if cfg.DeepLibrary && cfg.MixEnabled("genreradio") {
			// The songs the listener plays still lead (they score higher);
			// the top-up fills the rest of the radio from the whole genre.
			source = mixes.Merge(tracks, deep("Genre Radio "+strconv.Itoa(i+1), "genre:"+g, library.RandomOptions{Genre: g, Size: deepTopUp}))
		}
		addSubject("genreradio", "genreradio", g, "Genre Radio "+strconv.Itoa(i+1), slot,
			naming.Sentence("genreradio", g),
			mixes.BuildForGenre(source, g, cfg.MixSize, cfg.MaxPerArtist))
	}
	// The 20 are the artists that can actually FILL an Artist Radio: an artist
	// with fewer than minMixSize tracks in the pool would be numbered, then
	// silently skipped by writeNamed, and its number would be missing from the
	// user's library (issue #4). The floor is applied inside TopArtistsOwning
	// BEFORE the top 20 is taken, so anybody with 20 eligible artists keeps a
	// pool of exactly 20 and their weekly rotation does not move.
	artistPool := mixes.TopArtistsOwning(tracks, cfg.ArtistPoolSize(), minMixSize)
	artists := mixes.Rotate(artistPool, week, cfg.ArtistRadioCount)
	for i, a := range artists {
		addSubject("artistradio", "artistradio", a, "Artist Radio "+strconv.Itoa(i+1), mixes.NumberedSlot(mixes.ArtistRadio, i+1),
			naming.Sentence("artistradio", a),
			mixes.BuildForArtist(tracks, a, cfg.MixSize))
	}
	// The daily mixes are anchored on the artist radios' window. With more
	// daily mixes than artist radios the window is carried on round the pool
	// for the extra anchors, so the artist radios stay where they are.
	anchors := artists
	if cfg.DailyMixCount > len(artists) {
		anchors = mixes.RotateWide(artistPool, week, cfg.ArtistRadioCount, cfg.DailyMixCount)
	}
	for i := 0; i < cfg.DailyMixCount && i < len(anchors); i++ {
		sel := mixes.BuildDailyMix(tracks, anchors, i, cfg.MixSize, cfg.MaxPerArtist)
		add("dailymix", "Daily Mix "+strconv.Itoa(i+1), mixes.NumberedSlot(mixes.DailyMix, i+1),
			naming.DailySentence(anchors[i], sel.Featured), "dailymix", sel)
	}
	// Same floor and same reason as the genre and artist pools: a decade that
	// cannot fill a mix must not take a rotation slot it will then leave empty.
	// The listener's always and never lists (navibeat-mixes#20) shape the
	// pool; with both empty it is the top 6 exactly as before.
	//
	// With "Deep library" on, a decade on the always list is fetched from the
	// whole library BEFORE the pool is ranked, so a decade the listener owns
	// but has not played lately can fill a mix and take its place
	// (navibeat-mixes#20: "this leaves many decades excluded"). Then each
	// decade picked for the week is topped up the same way.
	deepDecades := cfg.DeepLibrary && cfg.MixEnabled("decade")
	decadeTracks := tracks
	fetchedDecade := map[int]bool{}
	deepDecade := func(d int) {
		if fetchedDecade[d] {
			return
		}
		fetchedDecade[d] = true
		label := strconv.Itoa(d) + "s"
		decadeTracks = mixes.Merge(decadeTracks, deep("the "+label, "decade:"+strconv.Itoa(d), library.RandomOptions{FromYear: d, ToYear: d + 9, Size: deepTopUp}))
	}
	if deepDecades {
		for _, d := range cfg.DecadesIncludeFor(username) {
			deepDecade(d)
		}
	}
	decades := mixes.DecadePool(decadeTracks, cfg.DecadePoolSize(), minMixSize, cfg.MaxPerArtist, cfg.DecadesIncludeFor(username), cfg.DecadesExcludeFor(username))
	for _, d := range mixes.Rotate(decades, week, cfg.DecadeCount) {
		if deepDecades {
			deepDecade(d)
		}
		label := strconv.Itoa(d) + "s"
		addSubject("decade", "decade", label, label, "decade-"+strconv.Itoa(d),
			naming.Sentence("decade", label),
			mixes.BuildForDecade(decadeTracks, d, cfg.MixSize, cfg.MaxPerArtist))
	}

	// Wrapped <year> is that calendar year and nothing else (#503931). The
	// 0.64 build counts the plays since 1 January from the server's own
	// history; the default build, or a read that failed, counts with the
	// collector's per-year counter, which a new year starts empty.
	if cfg.MixEnabled("wrapped") {
		year := mixes.YearOf(now)
		from := time.Date(year, 1, 1, 0, 0, 0, 0, now.Location())
		history := readPlayHistory(username, now, now.Sub(from))
		if history != nil && history.Err != nil {
			logf("user %s: Wrapped could not read the play history, counting with the plugin's own record of %d: %v", username, year, history.Err)
		}
		sel, human := mixes.PlanWrapped(mixes.WrappedInput{
			Tracks: tracks, Year: year, From: from, Counted: state.PlaysInYear(year), History: history,
			Size: cfg.MixSize, MaxPerArtist: cfg.MaxPerArtist,
		})
		plan = append(plan, entry{"wrapped", cfg.Prefix + mixes.WrappedName(year), cfg.Prefix + mixes.WrappedName(year), mixes.WrappedSlot(year),
			human, "wrapped", sel, ""})
	}

	affinity := state.Affinity()
	for _, slot := range mixes.TimeSlots {
		sel := mixes.BuildTimeMix(tracks, mixes.TimeMixOptions{
			Slot: slot, Affinity: affinity, EventCount: state.Events,
			MinEventsForAffinity: cfg.MinEventsForAffinity,
			Size:                 cfg.MixSize, MaxPerArtist: cfg.MaxPerArtist,
			// 0.9.3: a different slice of the slot's pool each day.
			Day: mixes.DayIndex(now),
		})
		add(string(slot), cfg.SlotNames[string(slot)], string(slot), describe(cfg, sel), "timeofday", sel)
	}

	// #503551 Blend: one playlist per configured pair, written into each of the
	// two accounts as its own copy. Built from both collector histories (the
	// same per-user record Wrapped reads), restricted to THIS account's pool so
	// nothing outside its libraries is ever written into its library.
	for _, partner := range cfg.BlendPartners(username) {
		partnerName := canonicalUser(partner)
		res := mixes.BuildBlend(mixes.BlendInput{
			Owner: username, Partner: partnerName,
			OwnerPlays: state.TotalPlays(), PartnerPlays: loadState(partnerName).TotalPlays(),
			Pool: tracks, Size: cfg.MixSize, MaxPerArtist: cfg.MaxPerArtist,
		})
		if !res.Enough {
			logf("user %s: Blend with %s skipped, each of you needs %d different songs played since the plugin was installed",
				username, partnerName, mixes.BlendMinPlayed)
			continue
		}
		name := cfg.Prefix + "Blend: " + username + " + " + partnerName
		plan = append(plan, entry{"blend", name, name, string(res.Selection.Slot),
			"NaviBeat Mixes: a Blend of what you both play, shared songs first.", "blend", res.Selection,
			protocol.FormatBlend(protocol.Blend{Match: res.Match, Shared: res.Shared, UserA: username, UserB: partnerName})})
	}

	// Two mixes must never end up with the same name. The plan order is fixed,
	// so the first keeps its name and a later one falls back to its numbered
	// default, the same way on every run.
	items := make([]naming.Item, len(plan))
	for i, e := range plan {
		items[i] = naming.Item{Name: e.name, Default: e.def}
	}
	for i, name := range naming.ResolveCollisions(items) {
		plan[i].name = name
	}

	// Building the plan is one piece of CPU work per call, not a step of
	// the kind the writes are measured by, so it is marked off rather than
	// counted: the first write is judged by the limit alone.
	budget.Mark()
	armWatch(watch, phaseMixes, username)
	written := 0
	for _, e := range plan {
		if ledger.SlotDone(username, e.slot) {
			continue
		}
		if budget.Spent() {
			// The pool is complete, so it is parked as it stands: the next
			// call decodes it from the kvstore instead of spending three
			// hundred Subsonic calls to fetch the same thing again.
			if !loadedComplete || deepFetched {
				parkPool(username, pool)
			}
			ledger.Advance(username, progress())
			logf("user %s: %d of %d mixes written so far, the rest continue in the next call",
				username, len(ledger.DoneSlots(username)), len(plan))
			return false, nil
		}
		human := e.human
		if human == "" {
			human = describe(cfg, e.sel)
		}
		// ⛔ "NOTHING WAS WRITTEN" HIDES TWO OPPOSITE MEANINGS, which is why
		// this asks the outcome two separate questions.
		//
		// Is the slot settled for today? A real write is. So is a selection
		// that came out under minMixSize, because that is a fact about today's
		// candidate pool and not about the server: the next continuation pass
		// would rebuild the same plan, reach the same answer, and log the same
		// line. Recording it is what the code did before this fix and it stays.
		//
		// A failed host call is NOT settled. That was the real hole: a
		// createPlaylist or ReplaceTracks that failed once was marked done and
		// never retried for the rest of the day. It now stays out of the
		// ledger, so the next pass tries it again.
		//
		// The retry cannot spin. MarkUserDone below runs whatever happens, so
		// the day still ends, and every slot that succeeds drops out of the
		// next pass, so successive passes get shorter rather than longer.
		outcome := writeNamed(client, cfg, e.name, e.def, e.sel, human, e.kind, now, username, e.extra)
		if outcome != writeFailed {
			ledger.MarkSlotDone(username, e.slot)
		}
		if outcome == writeOK {
			written++
		}
		if outcome == writeTooSmall {
			// Remembered in the ledger for the summary line below, which may
			// be written by a later call than this one.
			ledger.NoteSmall(username, e.slot, strings.TrimSpace(strings.TrimPrefix(e.name, cfg.Prefix))+" "+
				strconv.Itoa(len(e.sel.TrackIDs))+" of "+strconv.Itoa(cfg.MinMixSize)+" tracks")
		}
		// One playlist is one step: four or five Subsonic calls, and on a
		// slow server the yardstick for whether another one fits.
		budget.Step()
	}
	// #F531: publish the style in the same pass that wrote the mixes, so a
	// setting change lands everywhere at once instead of the tiles moving now
	// and the style following on the next five-minute poll.
	if target := controlPlaylistFor(client, cfg); target != nil {
		publishStyle(client, cfg, target)
	}
	// One line per user per run that says what happened (#503931), whatever
	// number of host calls the run took: the counts come from the ledger.
	slots := make([]string, len(plan))
	for i, e := range plan {
		slots[i] = e.slot
	}
	logf("user %s: %s", username, ledger.Summary(username, slots))
	deletePool(username)
	ledger.MarkUserDone(username)
	return true, nil
}

// seedFromHistory makes the time-of-day mixes personal on the first run
// (#503931, issue #2). A listener the collector has seen fewer than
// minEvents plays of is seeded, once, from Navidrome's own play history,
// which on the 0.64 build is there to read and usually holds months. The
// default build cannot read it (history_none.go) and is untouched.
//
// This is the one place the generator writes the listening record. It does
// so because the seed has to be remembered: without the stored mark every
// run would read a year of history again for every light listener.
func seedFromHistory(username string, state *collector.State, tracks []mixes.Track, minEvents int, now time.Time) {
	if !state.NeedsSeed(minEvents) {
		return
	}
	plays, available, err := seedPlays(username, now)
	if !available {
		return
	}
	if err != nil {
		// Not marked: the next run asks again.
		logf("user %s: could not read the play history to seed the time-of-day mixes, they keep learning from live plays: %v", username, err)
		return
	}
	durations := make(map[string]time.Duration, len(tracks))
	for _, t := range tracks {
		if t.Duration > 0 {
			durations[t.ID] = t.Duration
		}
	}
	seen := state.Events
	state.Seed(plays, durations, now.Location())
	state.Prune(histTrackCap)
	saveState(username, state)
	logf("user %s: time-of-day mixes seeded from Navidrome's play history, %d plays in the last year (the plugin itself had seen %d); they need %d to be personal",
		username, state.Events, seen, minEvents)
}

// publishStyle writes the presentation style onto the control playlist, and is
// deliberately callable from BOTH the daily generation and the five-minute
// control poll.
//
// Found while verifying 0.7.0 on a live server: publishing only from the poll
// means a user who changes the setting sees the mixes regenerate immediately
// but the STYLE arrive up to five minutes later, which reads as "it did not
// work". Writing it from the generation run too closes that window, and the
// write is idempotent so the poll doing it again costs nothing.
//
// Only writes when it actually differs: the poll runs every five minutes, and
// an unconditional SetComment there would be a database write per user forever.
func publishStyle(client *library.Client, cfg config.Config, target *library.Playlist) {
	if current, ok := protocol.ParseStyle(target.Comment); ok && string(current) == cfg.MixStyle {
		return
	}
	updated := protocol.AppendLine(target.Comment, protocol.FormatStyle(protocol.Style(cfg.MixStyle)))
	if err := client.SetComment(target.ID, updated); err != nil {
		logf("publishing the mix style: %v", err)
		return
	}
	target.Comment = updated
}

// controlPlaylistFor finds this user's control playlist: by the configured name
// first, then by the machine line, because the client creates the mailbox and
// cannot know the server's configured prefix.
func controlPlaylistFor(client *library.Client, cfg config.Config) *library.Playlist {
	playlists, err := client.Playlists()
	if err != nil {
		return nil
	}
	return library.FindControl(playlists, cfg.Prefix+controlName, client.User())
}

// writeOutcome is what one attempt at one playlist did.
//
// THREE VALUES AND NOT TWO, because the caller has to answer two different
// questions and a bool can only answer one: "did a playlist get written" and
// "is this slot settled for today". A skip for being too small answers no to
// the first and YES to the second. Modelled as a named type with a switchable
// set of values rather than a second bool, because a pair of bools at a call
// site does not say which is which, and this repo already states its small
// closed sets this way (mixes.Mode, protocol.ResultKind).
//
// writeFailed is deliberately the zero value: a result nobody set must never
// mark a slot done.
type writeOutcome int

const (
	// writeFailed: a host call failed. Transient as far as this plugin can
	// tell, so the slot stays out of the ledger and a later pass retries it.
	writeFailed writeOutcome = iota
	// writeTooSmall: the selection was under minMixSize. Deterministic for
	// today's candidate pool, so it is recorded as done for today and the
	// log line is written once rather than once per continuation pass.
	writeTooSmall
	// writeOK: the playlist was created or updated.
	writeOK
)

// writeNamed does the actual create-or-update for one playlist. It reports
// which of the three outcomes happened, so the caller can keep the run ledger
// honest instead of recording a write that never happened.
//
// ⛔ THE SKIP IS NOT SILENT ANY MORE, AND THAT WAS A REAL REPORT. SinTan1729
// (issue #4) saw Artist Radio and Daily Mix numbering start at 2 and wrote
// "I don't see any useful info in the logs", which was exactly right: the twin
// of this guard lived in a writeMix function that had no callers (removed in
// the 2026-10-24 review, with kindFor that only it used), so every numbered mix
// came through here and this branch said nothing at all. One line naming the
// playlist and its count against the threshold is what turns a missing number
// into something a person can read off a log.
//
// A mix that selected too little is left alone rather than emptied: a user who
// opens a playlist they liked yesterday and finds it blank has lost something,
// and an empty playlist reads as a bug even when the truth is only "not enough
// data yet".
func writeNamed(client *library.Client, cfg config.Config, name, legacy string, sel mixes.Selection, human, kind string, now time.Time, username string, extra string) writeOutcome {
	if len(sel.TrackIDs) < cfg.MinMixSize {
		logf("user %s: %s has %d tracks, under the %d a mix needs, so it was left alone",
			username, name, len(sel.TrackIDs), cfg.MinMixSize)
		return writeTooSmall
	}
	// Found by the (kind, slot) marker, not by name, so a changed prefix or a
	// subject template renames the playlist in place instead of creating a
	// second one beside it.
	id, created, err := client.EnsureMix(kind, string(sel.Slot), name, legacy)
	if err != nil {
		logf("user %s: %v", username, err)
		return writeFailed
	}

	comment := protocol.Format(human, protocol.Meta{
		Kind:  kind,
		Slot:  string(sel.Slot),
		Date:  now.Format("2006-01-02"),
		Mode:  string(sel.Mode),
		Count: len(sel.TrackIDs),
	})
	// #F531: tell NaviBeat how to draw this one, on its own line so the
	// descriptor above still parses on every client already in the field.
	//
	// ONLY when buttons are actually switched on. This is not an optimisation,
	// it is the thing that keeps the rollout safe: a NaviBeat old enough not to
	// know the nbui1 namespace renders any line it does not recognise as part
	// of the description, so writing a button line on a server that is not
	// using buttons would show "nbui1:btn:sunrise:F2A65A:Morning" to every one
	// of those users for no benefit at all. A server that opts in accepts that
	// trade knowingly; a server that never touches the setting must not pay it.
	//
	// The key is the SLOT for time-of-day mixes and the KIND for everything
	// else: all four time-of-day mixes share one kind, so keying by kind would
	// give morning and night the same sun and rebuild exactly the sameness
	// this feature exists to remove.
	if cfg.MixStyle == string(protocol.StyleButton) {
		buttonKey := kind
		if kind == "timeofday" {
			buttonKey = string(sel.Slot)
		}
		icon, colour := cfg.ButtonFor(buttonKey)
		// The label drops the prefix the playlist name carries: a button is too
		// narrow to spend on an emoji that only exists to group a list.
		//
		// SlotNames only holds the five slots that have a configurable name
		// (morning, afternoon, evening, night, rediscover), so for the other
		// twenty mixes it is empty. Falling back to the playlist name with the
		// prefix stripped is what makes those buttons read "New Music" instead
		// of the emoji-prefixed name a client would otherwise use. Found while
		// verifying 0.7.0 on a real server: every mix except those five came
		// out with an empty label.
		label := cfg.SlotNames[string(sel.Slot)]
		if label == "" {
			label = strings.TrimSpace(strings.TrimPrefix(name, cfg.Prefix))
		}
		comment = protocol.AppendLine(comment, protocol.FormatButton(protocol.Button{
			Glyph: icon, Color: colour, Label: label,
		}))
	}
	// #503551: a Blend's own line goes last, after any button line, so a
	// comment limit that is ever enforced cuts it before the descriptor.
	if extra != "" {
		comment = protocol.AppendLine(comment, extra)
	}
	// WriteMix puts the description (the marker) before the tracks for a
	// playlist that was just created, and fails the slot if it cannot, so a
	// retry finds this playlist instead of creating a second one.
	if err := client.WriteMix(id, created, sel.TrackIDs, comment); err != nil {
		logf("user %s: writing %s: %v", username, name, err)
		return writeFailed
	}
	return writeOK
}

// describe writes the sentence a person reads.
//
// THE NAME COMES FIRST, and that is a decision taken from a screenshot rather
// than from taste. Navidrome's web UI truncates a playlist description to a
// single line, so an attribution sitting on line two is invisible in exactly
// the place most people look at these playlists. Leading with it is the only
// placement that survives truncation in every client.
//
// It still says the useful thing immediately afterwards: a user whose mixes
// are not yet personal deserves to know that is why, rather than concluding
// the feature is broken.
func describe(cfg config.Config, sel mixes.Selection) string {
	name := cfg.SlotNames[string(sel.Slot)]
	if sel.Slot == mixes.Rediscover {
		if sel.Relaxed {
			// Say so. A user who set six months and got six weeks deserves to
			// know the library could not fill it, rather than assuming the
			// setting was ignored.
			return "NaviBeat Mixes: the music you loved that you have left alone longest."
		}
		return "NaviBeat Mixes: music you loved and have not played in months."
	}
	if sel.Mode == mixes.ModeAffinity {
		return "NaviBeat Mixes: your " + strings.ToLower(name) + ", built from what you actually play at this time of day."
	}
	return "NaviBeat Mixes: your " + strings.ToLower(name) + ". Still learning when you listen, so for now this is your most played music."
}

// Collector: the Scrobbler half.

func (p *plugin) IsAuthorized(scrobbler.IsAuthorizedRequest) (bool, error) {
	// This gates delivery: returning false means no play events arrive at all.
	return true, nil
}

func (p *plugin) NowPlaying(scrobbler.NowPlayingRequest) error { return nil }

// Scrobble is the only event that carries a completed play, so it is the only
// one the histogram is built from.
//
// DELIBERATELY NOT FILTERED BY `onlyForUsers`, and this is a choice rather than
// an oversight. Collecting costs one small key-value read and write per play,
// while GENERATING costs about 300 Subsonic calls per user per run, so the
// saving is all on the other side. Keeping the histogram for everyone means an
// account added to the list later starts with real evidence instead of serving
// popularity for weeks while it warms up. The setting decides who gets
// playlists, not who is worth remembering.
func (p *plugin) Scrobble(req scrobbler.ScrobbleRequest) error {
	loadClock()
	state := loadState(req.Username)
	// The server's local time, so the play is counted under the hour the
	// listener's clock showed (internal/clock).
	at := hostTime(time.Unix(req.Timestamp, 0))
	if req.Timestamp == 0 {
		at = hostNow()
	}
	accepted := state.Accept(collector.Event{
		TrackID:  req.Track.ID,
		Artist:   req.Track.Artist,
		At:       at,
		Duration: time.Duration(req.Track.Duration) * time.Second,
	})
	if !accepted {
		return nil
	}
	state.Prune(histTrackCap)
	saveState(req.Username, state)
	return nil
}

func (p *plugin) PlaybackReport(scrobbler.PlaybackReportRequest) error { return nil }

// State, held in the host key-value store.

// canonicalUser returns the account's username as the server spells it, so a
// Blend pair typed as "Ana" reads the history the collector stored under
// "ana". A name the server does not know comes back unchanged, and its empty
// history then skips the Blend with a log line.
func canonicalUser(name string) string {
	users, err := host.UsersGetUsers()
	if err != nil {
		return name
	}
	for _, u := range users {
		if strings.EqualFold(u.UserName, name) {
			return u.UserName
		}
	}
	return name
}

func stateKey(username string) string { return "hist:" + username }

// loadState returns the listening record on the server's clock: a record
// counted under another offset (every record from before 0.9.35 was counted
// in UTC) is moved first. The move is in memory; the collector stores it with
// the next play it accepts.
func loadState(username string) *collector.State {
	state := collector.NewState()
	if data, ok, err := host.KVStoreGet(stateKey(username)); err == nil && ok {
		state = collector.Unmarshal(data)
	}
	state.Rebucket(hostOffsetMin)
	return state
}

func saveState(username string, s *collector.State) {
	data, err := s.Marshal()
	if err != nil {
		return
	}
	if err := host.KVStoreSet(stateKey(username), data); err != nil {
		logf("could not save listening history for %s: %v", username, err)
	}
}

// Log lines that are worth saying once and not on every request.
//
// The flag lives in the store and not in a package variable: Navidrome may
// serve each call from a fresh instance, where a variable would say "not
// logged yet" every time. OnInit clears the flags, so each load says its
// lines once.
const (
	onceKeyPrefix     = "once:"
	onceSimilarNoUser = "similar-no-user"
)

func logOncePerLoad(name, format string, args ...any) {
	key := onceKeyPrefix + name
	if _, said, err := host.KVStoreGet(key); err != nil || said {
		return
	}
	if err := host.KVStoreSet(key, []byte("1")); err != nil {
		return
	}
	logf(format, args...)
}

func logf(format string, args ...any) {
	msg := format
	for _, a := range args {
		msg = replaceFirstVerb(msg, a)
	}
	pdk.Log(pdk.LogInfo, "[navibeat-mixes] "+msg)
}

// replaceFirstVerb is a tiny stand-in for fmt.Sprintf. The WASM binary ships
// to every user who installs the plugin, and pulling in the whole formatting
// machinery for a handful of log lines is not worth the bytes.
func replaceFirstVerb(s string, a any) string {
	i := strings.IndexByte(s, '%')
	if i < 0 || i+1 >= len(s) {
		return s
	}
	var val string
	switch v := a.(type) {
	case string:
		val = v
	case int:
		val = strconv.Itoa(v)
	case error:
		val = v.Error()
	case int64:
		val = strconv.FormatInt(v, 10)
	case time.Duration:
		// 0.9.1 logged "budget of ? spent after ?" because this switch did
		// not know a Duration. The one line that explains a continuation
		// must carry its numbers.
		val = v.String()
	case fmt.Stringer:
		val = v.String()
	default:
		val = "?"
	}
	return s[:i] + val + s[i+2:]
}

func main() {}

// Control: the client-to-plugin mailbox.

// pollControl reads the control playlist, executes any command it finds, and
// writes back a result.
//
// There is no inbound channel to a plugin at all, so a playlist description is
// the only place a client can leave a message. That makes this the most
// exposed surface in the plugin: the field is editable by hand in every
// client, so it is treated as untrusted input throughout. Anything not fully
// understood is cleared rather than guessed at.
func pollControl() error {
	cfg := config.Load(func(key string) string { v, _ := pdk.GetConfig(key); return v })

	users, err := host.UsersGetUsers()
	if err != nil || len(users) == 0 {
		return nil
	}

	for _, u := range users {
		// An account the plugin does not build for has no mixes, and both
		// commands a client can send (reroll one, refresh all) act on mixes.
		// So there is nothing here to act on, and skipping saves a
		// getPlaylists call per user on every poll.
		if !cfg.BuildsFor(u.UserName) {
			continue
		}
		client := library.New(host.SubsonicAPICall, u.UserName)
		name := cfg.Prefix + controlName

		playlists, err := client.Playlists()
		if err != nil {
			continue
		}
		// Owner-filtered, and that matters most HERE: this loop reads a nonce
		// and executes the command it finds. See library.FindControl.
		target := library.FindControl(playlists, name, u.UserName)
		if target == nil {
			// The mailbox is only created once a client asks for it, so an
			// unused server never grows a playlist nobody wanted.
			continue
		}

		// #F531: the control playlist is where the server-wide style lives.
		// Published here rather than on a mix because clients find this
		// playlist by machine line and EXCLUDE it from the shelf, so this line
		// is never rendered to a person even by a client too old to know it.
		//
		// Written only when it actually differs, because this poll runs every
		// five minutes and a needless SetComment on each one would be a write
		// to every user's database forever.
		publishStyle(client, cfg, target)

		cmd, ok := protocol.ParseCommand(target.Comment)
		if !ok {
			continue
		}

		// Nonce de-duplication. Without it the command sits in the playlist
		// and is executed again on every poll, turning one button press into
		// an endless regeneration loop.
		// The state is stored BEFORE the run, so a command that crashes the
		// call cannot loop. A run the host cut short used to leave the command
		// in the mailbox forever with no result; it now gets one retry after
		// the budget has surely run out, then a rejected answer.
		timeout := time.Duration(cfg.BudgetSeconds)*time.Second + time.Minute
		decision := protocol.DecideControlAttempt(lastNonce(u.UserName), cmd.Nonce, time.Now(), timeout)
		if decision.Action == protocol.ControlSkip {
			continue
		}
		setLastNonce(u.UserName, decision.Stored)

		result := protocol.ResultRejected
		if decision.Action == protocol.ControlRun {
			result = protocol.ResultDone
			if err := runCommand(cfg, u.UserName, cmd); err != nil {
				logf("control command failed: %v", err)
				result = protocol.ResultRejected
			}
		} else {
			logf("control command %s never finished after two runs, answering rejected", cmd.Nonce)
		}

		// Clear the command and leave the result in its place, so the mailbox
		// is empty and the client can see its request was handled.
		// The comment is rebuilt from scratch here, so the style line has to be
		// put back or every executed command would silently un-configure the
		// shelf until the next poll noticed.
		rebuilt := protocol.Format(
			"NaviBeat uses this playlist to talk to the Mixes plugin. Safe to delete if you do not use NaviBeat.",
			protocol.Meta{Kind: "control", Slot: "control", Date: hostNow().Format("2006-01-02"), Mode: "ready", Count: 0},
		) + "\n" + protocol.FormatResult(result, cmd.Slot, cmd.Nonce)
		rebuilt = protocol.AppendLine(rebuilt, protocol.FormatStyle(protocol.Style(cfg.MixStyle)))
		if client.SetComment(target.ID, rebuilt) == nil {
			setLastNonce(u.UserName, protocol.ControlFinished(cmd.Nonce))
		}
	}
	return nil
}

func runCommand(cfg config.Config, username string, cmd protocol.Command) error {
	switch cmd.Kind {
	case protocol.CmdRefreshAll:
		return regenerateUserNow(cfg, username)
	case protocol.CmdReroll:
		// Re-rolling one mix still runs the whole user pass. Generation is
		// cheap next to the round trips it already makes, and a partial pass
		// would need a second code path that could drift from the first.
		return regenerateUserNow(cfg, username)
	}
	return nil
}

// regenerateUserNow is the control playlist's path: the user asked, so today's
// ledger for them is forgotten and the whole plan is rebuilt, under the same
// budget as the nightly run and with the same continuation if it runs long.
func regenerateUserNow(cfg config.Config, username string) error {
	day := resume.DayOf(hostNow())
	ledger := loadLedger(day)
	ledger.ResetUser(username)
	// A re-roll is a request for a fresh look at the library, so the pool
	// parked by an earlier call today goes too.
	deletePool(username)
	budget := resume.StartBudget(time.Duration(cfg.BudgetSeconds)*time.Second, time.Now)
	// A re-roll runs the same user pass and dies the same death on a server
	// that cannot serve it, so it reads and leaves the same mark. It arms no
	// fallback: the control poll retries a command the host cut short itself.
	call, ok := takeBite(day, true)
	if !ok {
		return nil
	}
	watch, bite := call.Watch, call.Bite
	defer releaseWatch(watch, bite, day)
	defer call.Return(hostScheduler{}, hostStore{})
	finished, err := generateForUser(cfg, username, ledger, budget, bite, watch)
	saveLedger(ledger)
	if !finished {
		scheduleContinuation(call, budget, username)
	}
	return err
}

func nonceKey(username string) string { return "ctl:" + username + ":lastNonce" }

func lastNonce(username string) string {
	data, ok, err := host.KVStoreGet(nonceKey(username))
	if err != nil || !ok {
		return ""
	}
	return string(data)
}

func setLastNonce(username, nonce string) {
	_ = host.KVStoreSet(nonceKey(username), []byte(nonce))
}
