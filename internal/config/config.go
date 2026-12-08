// Package config reads plugin settings, with a working default for every key.
//
// A plugin that only behaves well once configured is a plugin most people
// uninstall before configuring it, so every value here has a default that
// produces a good result on a server nobody has touched.
package config

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/mixes"
	"github.com/nenadjokic/navibeat-mixes/internal/naming"
	"github.com/nenadjokic/navibeat-mixes/internal/resume"
)

// Getter reads a raw config value. It exists so the whole package is testable
// without a WASM host: production passes pdk.GetConfig, tests pass a map.
type Getter func(key string) string

// Config is the resolved settings for one run.
type Config struct {
	// Prefix goes in front of every playlist name. Configurable because a
	// user may already use the same emoji for something else, so detection on
	// the client side keys on the description marker and treats this as a
	// display hint only.
	Prefix string
	// MixSize is how many tracks each mix holds.
	MixSize int
	// MaxPerArtist caps how many tracks one artist may contribute to a mix.
	// Sly777 (issue #1): "on genre radios, plugin adds 3-4 songs per specific
	// album from the specific musician. I would like to have 1 song per
	// musician." Both wants are legitimate and they contradict each other, so
	// it is a setting rather than a new hardcoded number. Default 3 keeps
	// every existing install byte-identical.
	MaxPerArtist int
	// RediscoverMonths is how old a track's last play must be before
	// Rediscover will consider it.
	RediscoverMonths int
	// MinEventsForAffinity is how many observed plays a user needs before
	// time-of-day mixes stop guessing from popularity and start using the
	// real histogram.
	MinEventsForAffinity int
	// GenreDenylist are genres carrying no signal, ignored during selection.
	GenreDenylist []string
	// GenreNoiseThreshold is the share of the library above which a genre is
	// treated as noise regardless of the denylist. A genre covering almost
	// everything cannot discriminate between tracks.
	GenreNoiseThreshold float64
	// EnabledMixes lists the mix keys to generate. Empty means all of them.
	EnabledMixes []string
	// OnlyForUsers restricts which accounts get mixes at all. EMPTY MEANS
	// EVERYONE, which is what every existing install already does, so this
	// cannot change behaviour for anybody who does not fill it in.
	//
	// joshp23 (issue #3) on a multi-user server: mixes are built per user by
	// design, and an admin sees every playlist of every user, so a family
	// server ends up with a playlist list nobody can read. The clutter is the
	// visible half. The other half is cost: a run does one getStarred2, two
	// getAlbumList2 and 200 individual getAlbum calls PER USER, plus four or
	// five calls for each of the twenty or so playlists it writes. That is
	// about 300 Subsonic calls per user per run, most of them for people who
	// have never opened a mix.
	//
	// And the part that is not ours to spend: an account that never asked for
	// this gets twenty playlists dropped into their own library.
	OnlyForUsers []string
	// Libraries restricts which Navidrome libraries the candidate pool is
	// drawn from, by library id. EMPTY MEANS EVERY LIBRARY THE ACCOUNT CAN
	// SEE, which is what every existing install already does.
	//
	// James (#502335, 2026-09-13): a LoFi library he plays while studying
	// skewed every mix, and his workaround was going to be a second account.
	// The pool asks getStarred2 and getAlbumList2 with no musicFolderId, so
	// the server answers across all of the account's libraries. Both calls
	// accept the parameter, repeated. Navidrome does NOT drop an id the
	// account cannot see: it fails the call (server/subsonic/helpers.go,
	// selectedMusicFolderIds, v0.64.2), so the pool asks getMusicFolders
	// first and sends only the ids that exist for the account (#502717).
	//
	// What this does NOT scope: the listening clock. A scrobble carries no
	// library id (scrobbler.TrackInfo), so the hour-of-day histogram still
	// counts every play. That decides WHEN a time-of-day mix leans, never
	// WHICH tracks it can pick; the pool decides that, and the pool is scoped.
	Libraries []string
	// BlendPairs (NaviBeat #503551) are the pairs of accounts that get a
	// shared Blend playlist, each account its own copy. EMPTY MEANS NO BLEND,
	// so an install that never opens the field writes nothing new. Written in
	// the settings as "nenad+ana, nenad+marko".
	BlendPairs [][2]string
	// DecadesInclude and DecadesExclude (navibeat-mixes#20, Jean-PierreJ)
	// steer the decade mixes: an included decade is always in the weekly
	// rotation pool if it can fill a mix, an excluded one never is. Each is
	// a decade start year (1960 for the 1960s). EMPTY MEANS TODAY'S
	// AUTOMATIC RANKING, unchanged. Written in the settings as
	// "1960s, 1970s"; see parseDecades for the accepted forms.
	DecadesInclude []int
	DecadesExclude []int
	// DecadesIncludeByUser and DecadesExcludeByUser (#20, dcihon after
	// 0.9.31): "user: decades" parts of the same two settings, keyed by the
	// lowercased username. For that account they REPLACE the shared list
	// above; read them through DecadesIncludeFor / DecadesExcludeFor.
	DecadesIncludeByUser map[string][]int
	DecadesExcludeByUser map[string][]int
	// NeverArtists, NeverGenres and SkipRatedAtOrBelow are "never in a mix"
	// (#503931): tracks by these artists, in these genres, or rated by the
	// user at or below this many stars are left out of every mix and of the
	// plugin's similar-songs answers. EMPTY AND 0 MEAN NOTHING IS LEFT OUT,
	// which is what every install did before the settings existed. Read them
	// through Never().
	NeverArtists       []string
	NeverGenres        []string
	SkipRatedAtOrBelow int
	// How many of each numbered mix (#503931). The defaults are the numbers
	// that were constants before 0.9.35 (3 daily mixes, 5 artist radios, 3
	// genre radios, 2 decades a week), so an untouched install is unchanged.
	// The rotation pools behind them grow with the count; see GenrePoolSize,
	// ArtistPoolSize and DecadePoolSize.
	DailyMixCount    int
	ArtistRadioCount int
	GenreRadioCount  int
	DecadeCount      int
	// DeepLibrary (#503931) lets the genre and decade mixes top themselves up
	// from the whole library with one getRandomSongs call each, instead of
	// drawing only from the candidate pool. OFF BY DEFAULT: it changes what
	// those mixes contain, so it is a choice.
	DeepLibrary bool
	// RefreshHour (#503931) is the hour of the day, 0 to 23 on the server's
	// clock, at which the mixes are rebuilt. Default 4, which is when they
	// were always rebuilt: after the listening day is over and before anyone
	// is awake to watch playlists rearrange under them. Somebody who listens
	// through the night wants another hour.
	RefreshHour int
	// MinMixSize (#503931) is the smallest mix worth making. A mix that
	// selects fewer tracks is not written, and a genre, artist or decade that
	// cannot reach it gets no numbered slot. Default 10, the constant it was:
	// found on a real family server, where an account with almost no history
	// produced four-track playlists that cluttered the admin's view of the
	// library. An owner of a small library may want 5. Never above MixSize,
	// or no mix could be written at all.
	MinMixSize int
	// WrappedSharing opts in to sending an aggregate recap for a shareable
	// link. Off unless the user turns it on, and it is the ONLY thing in this
	// plugin that can send anything anywhere.
	WrappedSharing bool
	// MixSwitches holds the per-mix toggles the settings form renders, keyed
	// by slot. Absent means the user never touched that switch.
	MixSwitches map[string]bool
	// SlotNames maps a slot key to the human name used in the playlist title,
	// so the mixes can speak the user's language.
	SlotNames map[string]string
	// NameTemplates holds the optional {subject} name template per mix family,
	// keyed by kind ("artistradio", "genreradio", "decade"). A
	// family with no entry keeps its numbered default name. The template is
	// rendered by the naming package; the prefix is added after.
	NameTemplates map[string]string
	// MixStyle is how NaviBeat clients should DRAW these playlists: the
	// generated NaviBeat artwork, the server's own album mosaic, or a compact
	// row of buttons.
	//
	// This lives here rather than in the NaviBeat app on purpose. A setting
	// inside the app for a feature that lives in this plugin is a dead switch
	// for everyone who never installed the plugin, which is exactly what the
	// app's old "NaviBeat covers" toggle became.
	MixStyle string
	// ButtonIcons and ButtonColors override the built-in look of one mix
	// family's button, keyed by mix kind ("timeofday" uses the SLOT instead,
	// because all four share one kind and would otherwise get one icon).
	// Absent means "use the built-in default", which is why an untouched
	// server still gets a varied shelf.
	ButtonIcons  map[string]string
	ButtonColors map[string]string
	// NewMusicOrder is what "new" means to the New Music mix: "added" ranks
	// on the date the file reached the server, "released" on the release
	// date in the tags. Steven O'Neil asked which one it was, on a library
	// where a record from 1984 ripped yesterday is the newest file and the
	// oldest music. Default "added", which is the only order there was
	// before 0.9.8, so an upgrade changes nothing for anybody.
	NewMusicOrder string
	// BudgetSeconds is how long one host call may work before the plugin
	// parks what it has and asks for a continuation. Navidrome stops any
	// plugin call at 30 seconds, so the ceiling stays well under that; the
	// floor exists because a budget shorter than one Subsonic page on a
	// slow server would continue forever and finish nothing.
	BudgetSeconds int
}

// Budget limits, in seconds. MaxBudgetSeconds leaves five seconds under the
// host's deadline for the step in flight plus the ledger and pool writes.
const (
	MinBudgetSeconds = 3
	MaxBudgetSeconds = 25
)

// DefaultButtonIcons is the built-in icon per mix family, and the reason a
// server nobody has configured still gets a shelf that reads as several
// different things rather than one thing repeated. That repetition is the
// complaint this whole feature came from.
//
// Time of day is keyed by SLOT, not kind: all four time-of-day mixes share
// kind "timeofday", so keying by kind would give morning and night the same
// sun and rebuild the sameness.
var DefaultButtonIcons = map[string]string{
	"morning":     "sunrise",
	"afternoon":   "sun",
	"evening":     "sunset",
	"night":       "moon",
	"rediscover":  "clock",
	"decade":      "clock",
	"newmusic":    "sparkles",
	"loved":       "heart",
	"onrepeat":    "repeat",
	"essentials":  "star",
	"discovery":   "compass",
	"genreradio":  "radio",
	"artistradio": "radio",
	"dailymix":    "shuffle",
	"wrapped":     "gift",
}

// DefaultButtonColors matches the Apple client's own defaults, so a mix looks
// the same on a phone whether or not the server ever set a colour.
var DefaultButtonColors = map[string]string{
	"sunrise":  "F2A65A",
	"sun":      "E8A317",
	"sunset":   "E2725B",
	"moon":     "6C7BA8",
	"sparkles": "7C5CFF",
	"compass":  "2E9E8F",
	"heart":    "E0567A",
	"star":     "D4A017",
	"repeat":   "4C8DD9",
	"radio":    "3F9E5A",
	"shuffle":  "9B6BD6",
	"clock":    "8A8577",
	"gift":     "D96BA0",
	"waveform": "6E8AA6",
}

// ButtonFor resolves the icon and colour for one playlist.
//
// `key` is the slot for time-of-day mixes and the kind for everything else;
// the caller passes whichever identifies the family, and a user override on
// that key wins over the built-in.
func (c Config) ButtonFor(key string) (icon, color string) {
	key = strings.ToLower(strings.TrimSpace(key))
	icon = strings.ToLower(strings.TrimSpace(c.ButtonIcons[key]))
	if icon == "" {
		icon = DefaultButtonIcons[key]
	}
	if icon == "" {
		icon = "waveform"
	}
	color = normaliseHex(c.ButtonColors[key])
	if color == "" {
		color = DefaultButtonColors[icon]
	}
	if color == "" {
		color = DefaultButtonColors["waveform"]
	}
	return icon, color
}

// normaliseHex accepts what a person actually types into a colour field and
// returns six uppercase hex digits, or "" when it cannot. A leading '#' is the
// commonest input and the one thing the wire format does NOT allow, so
// stripping it here is worth more than rejecting it.
func normaliseHex(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		// "F00" is what a CSS-literate user types.
		var expanded strings.Builder
		for _, r := range s {
			expanded.WriteRune(r)
			expanded.WriteRune(r)
		}
		s = expanded.String()
	}
	if len(s) != 6 {
		return ""
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r >= 'A' && r <= 'F':
		default:
			return ""
		}
	}
	return s
}

// Defaults returns the configuration used when nothing is set.
func Defaults() Config {
	return Config{
		Prefix:               "\U0001F7E0 ", // large orange circle, the NaviBeat brand colour
		MixSize:              30,
		MinMixSize:           10,
		RefreshHour:          4,
		DailyMixCount:        3,
		ArtistRadioCount:     5,
		GenreRadioCount:      3,
		DecadeCount:          2,
		MaxPerArtist:         3,
		RediscoverMonths:     6,
		MinEventsForAffinity: 150,
		GenreDenylist:        []string{"Music", "Musik", "Musique"},
		GenreNoiseThreshold:  0.6,
		EnabledMixes:         nil,
		WrappedSharing:       false,
		MixSwitches:          map[string]bool{},
		NameTemplates:        map[string]string{},
		SlotNames: map[string]string{
			"morning":    "Morning",
			"afternoon":  "Afternoon",
			"evening":    "Evening",
			"night":      "Night",
			"rediscover": "Rediscover",
		},
		// The default is the artwork every existing install already sees, so
		// upgrading the plugin never changes how anybody's shelf looks.
		MixStyle:      "cover",
		ButtonIcons:   map[string]string{},
		ButtonColors:  map[string]string{},
		NewMusicOrder: "added",
		BudgetSeconds: int(resume.DefaultLimit / time.Second),
	}
}

// nameSlots is every mix whose displayed name the user can change, with the
// camel case suffix of its config key. Iterating a slice rather than the
// SlotNames map keeps the read order fixed, which a map range does not.
var nameSlots = []struct{ key, suffix string }{
	{"morning", "Morning"}, {"afternoon", "Afternoon"},
	{"evening", "Evening"}, {"night", "Night"},
	{"rediscover", "Rediscover"},
}

// templateFamilies is every mix family whose name can follow its subject, with
// the settings key that holds the template.
var templateFamilies = []struct{ kind, field string }{
	{"artistradio", "nameArtistRadio"},
	{"genreradio", "nameGenreRadio"}, {"decade", "nameDecade"},
}

// buttonFamilies is every mix family that can carry an icon and a colour
// override. The key is the slot for time-of-day mixes and the kind for
// everything else, which is exactly what ButtonFor resolves against. The
// suffix matches the enable<Family> switches the same settings form already
// renders, so the whole schema reads one way.
var buttonFamilies = []struct{ key, suffix string }{
	{"morning", "Morning"}, {"afternoon", "Afternoon"},
	{"evening", "Evening"}, {"night", "Night"},
	{"rediscover", "Rediscover"}, {"decade", "Decade"},
	{"newmusic", "NewMusic"}, {"loved", "Loved"},
	{"onrepeat", "OnRepeat"}, {"essentials", "Essentials"},
	{"discovery", "Discovery"}, {"genreradio", "GenreRadio"},
	{"artistradio", "ArtistRadio"}, {"dailymix", "DailyMix"},
	{"wrapped", "Wrapped"},
}

// slotGroup reads one per-slot setting in all three shapes it can arrive in.
//
// A DOT in a config key is what FunkeCoder23 reported in issue #5: the Name
// fields in Navidrome's plugin settings were empty, typing into them did not
// stick, and no icon or colour was ever applied. Navidrome renders the schema
// with JsonForms, whose toDataPath turns the scope "#/properties/name.morning"
// into the data path "name.morning", and whose resolveData then SPLITS that
// path on '.'. Measured against @jsonforms/core 2.5.2, the version Navidrome's
// ui pins:
//
//	toDataPath("#/properties/name.morning")                  -> "name.morning"
//	Resolve.data({"name.morning":"Morning"}, "name.morning") -> undefined
//
// So the control looked for a nested object, found nothing, and rendered an
// empty box. The box stays empty because the renderer is fully controlled by
// that same resolved value: OutlinedRenderers.jsx:107 binds the TextField's
// value straight to it, so a typed character does not survive the next render.
//
// Which shape a pre-0.9.7 server ended up storing was also measured, against
// the real 0.9.6 manifest and Navidrome's own Ajv (useDefaults: true, set in
// ui/src/plugin/SchemaConfigEditor.jsx:44 and handed to JsonForms at :225).
// Every one of the 35 dotted properties carried a schema default, so Ajv wrote
// the LITERAL dotted key into the form data before any control rendered. From
// then on lodash treats "name.morning" as one key rather than a path, and the
// save comes back FLAT:
//
//	stored {} -> Ajv -> {"name.morning":"Morning", "icon.morning":"", ...}
//	user edits    -> saved {"name.morning":"Jutro","icon.morning":"star", ...}
//
// That is why the dotted key is read BEFORE the nested blob: on a stock server
// the flat dotted key is the value the owner typed, and a nested blob can only
// come from somewhere else, in which case it is the older of the two. The
// nested shape is read at all because Navidrome's parsePluginConfig keeps only
// top-level keys and JSON-serializes anything nested, so a config holding one
// reaches this plugin as config["name"] = "{\"morning\":\"Jutro\"}".
//
// The keys are dot free from 0.9.7 on. Both older shapes stay readable because
// a server configured before the rename must not lose what its owner typed.
type slotGroup struct {
	get    Getter
	group  string // "name", "icon" or "color", the top-level key of the blob
	nested map[string]string
	read   bool
}

// value resolves one slot: the dot free key first, then the old dotted key,
// then the slot inside the nested blob.
func (g *slotGroup) value(field, slot string) string {
	if v := strings.TrimSpace(g.get(field)); v != "" {
		return v
	}
	if v := strings.TrimSpace(g.get(g.group + "." + slot)); v != "" {
		return v
	}
	if !g.read {
		// Parsed once per group, not once per slot: a blob that is absent or
		// unreadable must cost one look, not fifteen.
		g.read = true
		raw := strings.TrimSpace(g.get(g.group))
		if strings.HasPrefix(raw, "{") {
			var m map[string]string
			if json.Unmarshal([]byte(raw), &m) == nil {
				g.nested = make(map[string]string, len(m))
				for k, v := range m {
					g.nested[strings.ToLower(strings.TrimSpace(k))] = v
				}
			}
		}
	}
	return strings.TrimSpace(g.nested[slot])
}

// Load applies whatever the user set on top of the defaults. A value that does
// not parse is ignored rather than fatal: a typo in one setting must not stop
// the whole plugin from producing playlists.
func Load(get Getter) Config {
	c := Defaults()
	if v := strings.TrimSpace(get("prefix")); v != "" {
		// A prefix is usually written without the trailing space in a config
		// field, but reads badly without one in a playlist name.
		if !strings.HasSuffix(v, " ") {
			v += " "
		}
		c.Prefix = v
	}
	if n, ok := positiveInt(get("mixSize")); ok {
		c.MixSize = n
	}
	if n, ok := positiveInt(get("maxPerArtist")); ok {
		c.MaxPerArtist = n
	}
	if n, ok := positiveInt(get("rediscoverMonths")); ok {
		c.RediscoverMonths = n
	}
	if n, ok := positiveInt(get("minEventsForAffinity")); ok {
		c.MinEventsForAffinity = n
	}
	if v := strings.TrimSpace(get("genreDenylist")); v != "" {
		c.GenreDenylist = splitList(v)
	}
	if v := strings.TrimSpace(get("onlyForUsers")); v != "" {
		c.OnlyForUsers = splitList(v)
	}
	if v := strings.TrimSpace(get("libraries")); v != "" {
		c.Libraries = splitList(v)
	}
	if v := strings.TrimSpace(get("blendPairs")); v != "" {
		c.BlendPairs = parseBlendPairs(v)
	}
	if v := strings.TrimSpace(get("decadesInclude")); v != "" {
		c.DecadesInclude, c.DecadesIncludeByUser = parseDecadeRules(v)
	}
	if v := strings.TrimSpace(get("decadesExclude")); v != "" {
		c.DecadesExclude, c.DecadesExcludeByUser = parseDecadeRules(v)
	}
	if n, ok := positiveInt(get("minMixSize")); ok {
		c.MinMixSize = n
	}
	if c.MinMixSize > c.MixSize {
		c.MinMixSize = c.MixSize
	}
	// 0 is midnight and a real choice, so this cannot go through positiveInt.
	if n, err := strconv.Atoi(strings.TrimSpace(get("refreshHour"))); err == nil && n >= 0 && n <= 23 {
		c.RefreshHour = n
	}
	c.DailyMixCount = countSetting(get("dailyMixCount"), c.DailyMixCount, MaxDailyMixes)
	c.ArtistRadioCount = countSetting(get("artistRadioCount"), c.ArtistRadioCount, MaxArtistRadios)
	c.GenreRadioCount = countSetting(get("genreRadioCount"), c.GenreRadioCount, MaxGenreRadios)
	c.DecadeCount = countSetting(get("decadeCount"), c.DecadeCount, MaxDecadeMixes)
	if v := strings.TrimSpace(get("neverArtists")); v != "" {
		c.NeverArtists = splitList(v)
	}
	if v := strings.TrimSpace(get("neverGenres")); v != "" {
		c.NeverGenres = splitList(v)
	}
	// Clamped at MaxSkipRating: 5 would leave out every rated song, the five
	// star ones included, which nobody means.
	if n, ok := positiveInt(get("skipRatedAtOrBelow")); ok {
		if n > MaxSkipRating {
			n = MaxSkipRating
		}
		c.SkipRatedAtOrBelow = n
	}
	if v := strings.TrimSpace(get("genreNoiseThreshold")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 && f <= 1 {
			c.GenreNoiseThreshold = f
		}
	}
	if v := strings.TrimSpace(get("enabledMixes")); v != "" {
		c.EnabledMixes = splitList(v)
	}
	if strings.EqualFold(strings.TrimSpace(get("deepLibrary")), "true") {
		c.DeepLibrary = true
	}
	// Deliberately strict: only an explicit "true" enables it. A typo must
	// leave sharing off, never on.
	if strings.EqualFold(strings.TrimSpace(get("wrappedSharing")), "true") {
		c.WrappedSharing = true
	}
	names := &slotGroup{get: get, group: "name"}
	for _, s := range nameSlots {
		if v := names.value("name"+s.suffix, s.key); v != "" {
			c.SlotNames[s.key] = v
		}
	}
	for _, f := range templateFamilies {
		if v := strings.TrimSpace(get(f.field)); v != "" {
			c.NameTemplates[f.kind] = v
		}
	}
	// Per-mix switches. Only an explicit value counts: an unset switch must
	// leave the mix at its default rather than silently disabling it.
	for _, m := range []struct{ key, field string }{
		{"morning", "enableMorning"}, {"afternoon", "enableAfternoon"},
		{"evening", "enableEvening"}, {"night", "enableNight"},
		{"rediscover", "enableRediscover"}, {"wrapped", "enableWrapped"},
		{"newmusic", "enableNewMusic"}, {"loved", "enableLoved"},
		{"onrepeat", "enableOnRepeat"}, {"essentials", "enableEssentials"},
		{"discovery", "enableDiscovery"}, {"genreradio", "enableGenreRadio"},
		{"artistradio", "enableArtistRadio"}, {"dailymix", "enableDailyMix"},
		{"decade", "enableDecade"},
	} {
		v := strings.TrimSpace(get(m.field))
		if v == "" {
			continue
		}
		c.MixSwitches[m.key] = strings.EqualFold(v, "true")
	}
	// Never Played (#503931) is the one mix that is OFF unless switched on.
	// Every other mix is on when its switch was never touched, and so is any
	// key MixEnabled does not know, so this one is given an explicit answer
	// here rather than left absent.
	c.MixSwitches["neverplayed"] = strings.EqualFold(strings.TrimSpace(get("enableNeverPlayed")), "true")
	// How clients should draw the mixes. An unrecognised value is ignored
	// rather than written to the wire: a typo here would otherwise reach every
	// client as an instruction none of them understand.
	if v := strings.ToLower(strings.TrimSpace(get("mixStyle"))); v != "" {
		switch v {
		case "cover", "button", "mosaic":
			c.MixStyle = v
		}
	}
	// What New Music ranks on. Same rule as mixStyle: a value that is not one
	// of the two words is ignored, so a typo keeps today's order rather than
	// producing a mix ranked on nothing.
	if v := strings.ToLower(strings.TrimSpace(get("newMusicOrder"))); v != "" {
		switch v {
		case "added", "released":
			c.NewMusicOrder = v
		}
	}
	// The per-call budget. Clamped rather than rejected: a person who types
	// 60 on a slow server means "give it more time", and 25 is the most that
	// can be given under the host's 30 second deadline.
	if n, ok := positiveInt(get("budgetSeconds")); ok {
		if n < MinBudgetSeconds {
			n = MinBudgetSeconds
		}
		if n > MaxBudgetSeconds {
			n = MaxBudgetSeconds
		}
		c.BudgetSeconds = n
	}
	// Per-family button overrides, read through the same three shapes as the
	// names above.
	icons := &slotGroup{get: get, group: "icon"}
	colors := &slotGroup{get: get, group: "color"}
	for _, f := range buttonFamilies {
		if v := icons.value("icon"+f.suffix, f.key); v != "" {
			c.ButtonIcons[f.key] = v
		}
		if v := colors.value("color"+f.suffix, f.key); v != "" {
			c.ButtonColors[f.key] = v
		}
	}
	return c
}

// The most of each numbered mix a server may ask for. A switch turns a
// family off; the count is how many there are when it is on, so it starts
// at 1.
const (
	MaxDailyMixes   = 10
	MaxArtistRadios = 20
	MaxGenreRadios  = 10
	MaxDecadeMixes  = 6
)

// countSetting reads one "how many" setting: a positive number up to max, or
// the default when the field is empty or unreadable.
func countSetting(raw string, def, max int) int {
	n, ok := positiveInt(raw)
	if !ok {
		return def
	}
	if n > max {
		n = max
	}
	return n
}

// The rotation pools. Each numbered family shows a weekly window into a
// deeper ranking: 12 genres behind 3 genre radios, 20 artists behind 5 artist
// radios, 6 decades behind 2 decade mixes. A larger count keeps the same
// depth (four times the count for genres and artists, three times for
// decades), so with ten artist radios there are still four weeks of different
// artists. The pool never goes BELOW its old size, because Rotate places the
// window at (week * size) % len(pool) and a shorter pool would move every
// window on the server.

// GenrePoolSize is how many genres the genre radios rotate over.
func (c Config) GenrePoolSize() int { return atLeast(12, 4*c.GenreRadioCount) }

// ArtistPoolSize is how many artists the artist radios and the daily mixes
// rotate over. The daily mixes are anchored on the same window, so the
// larger of the two counts decides.
func (c Config) ArtistPoolSize() int {
	n := c.ArtistRadioCount
	if c.DailyMixCount > n {
		n = c.DailyMixCount
	}
	return atLeast(20, 4*n)
}

// DecadePoolSize is how many decades the decade mixes rotate over.
func (c Config) DecadePoolSize() int { return atLeast(6, 3*c.DecadeCount) }

func atLeast(floor, n int) int {
	if n < floor {
		return floor
	}
	return n
}

// RefreshCron is the cron line of the daily run: minute 0 of RefreshHour,
// every day, read by Navidrome's scheduler on the server's local time.
func (c Config) RefreshCron() string {
	return "0 " + strconv.Itoa(c.RefreshHour) + " * * *"
}

// MaxSkipRating is the most "skip songs rated at or below" takes.
const MaxSkipRating = 4

// Never is the "never in a mix" choice in the shape the mixes package
// applies it.
func (c Config) Never() mixes.Never {
	return mixes.Never{Artists: c.NeverArtists, Genres: c.NeverGenres, MaxRating: c.SkipRatedAtOrBelow}
}

// MixEnabled reports whether a mix key should be generated.
//
// Two sources, and the per-mix switches win. The manifest renders one toggle
// per mix, which is what a person actually sees and edits; `enabledMixes` is
// the older comma-separated key and stays honoured so nobody's existing
// configuration silently changes meaning under them after an upgrade.
func (c Config) MixEnabled(key string) bool {
	if on, set := c.MixSwitches[strings.ToLower(key)]; set {
		return on
	}
	if len(c.EnabledMixes) == 0 {
		return true
	}
	for _, k := range c.EnabledMixes {
		if strings.EqualFold(strings.TrimSpace(k), key) {
			return true
		}
	}
	return false
}

// PlaylistName is the full, FIXED name for a mix. It never embeds variable
// data such as an artist or a date: a name that changes with the content
// creates a brand new playlist every time the content shifts, which is how a
// library ends up littered with orphans that need a cleanup job.
func (c Config) PlaylistName(slot string) string {
	name, ok := c.SlotNames[slot]
	if !ok {
		name = slot
	}
	return c.Prefix + name
}

// SubjectName is the full name of a mix whose family can be named after its
// subject: the template for that kind rendered with the subject, or def when
// no template is set. The prefix is added here, after rendering, so it never
// counts against the 100 character cut. def is the BARE default ("Artist
// Radio 1"), which also gets the prefix.
func (c Config) SubjectName(kind, subject, def string) string {
	return c.Prefix + naming.Render(c.NameTemplates[kind], subject, def)
}

func positiveInt(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// BuildsFor reports whether this account should get mixes at all.
//
// An empty OnlyForUsers means everyone, so an install that never opens this
// field behaves exactly as it did before the field existed.
//
// The comparison is case insensitive on purpose. An admin filling in a list of
// their own users types names from memory, and "Josh" instead of "josh" would
// otherwise produce a server where the plugin silently does nothing at all,
// with no error to read anywhere. Navidrome usernames are unique regardless, so
// folding case cannot match the wrong person.
func (c Config) BuildsFor(username string) bool {
	if len(c.OnlyForUsers) == 0 {
		return true
	}
	for _, allowed := range c.OnlyForUsers {
		if strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(username)) {
			return true
		}
	}
	return false
}

// NotHandedOver returns the accounts named in "Build mixes only for these
// accounts" that are not among the users Navidrome handed the plugin, as they
// were typed. Navidrome only hands over the accounts allowed on the plugin's
// Users Permission card, so a name in the list and not on the card gets no
// mixes and, before 0.9.35, no word in the log either (issue #17). A typo in
// the list shows up the same way. Empty when the list is empty.
func (c Config) NotHandedOver(handed []string) []string {
	var out []string
	for _, want := range c.OnlyForUsers {
		want = strings.TrimSpace(want)
		found := false
		for _, h := range handed {
			if strings.EqualFold(want, strings.TrimSpace(h)) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, want)
		}
	}
	return out
}

func splitList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseDecadeRules splits a decade setting into the shared list and the
// per-account lists (#20). Parts are separated by ";". A part written
// "user: decades" belongs to that account only, matched ignoring case like
// every other username setting here; a part with no name is the shared list
// (several such parts are joined). A value with no ";" and no ":" is one
// shared list, exactly as 0.9.31 read it.
func parseDecadeRules(s string) ([]int, map[string][]int) {
	var shared []int
	var byUser map[string][]int
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i := strings.Index(part, ":"); i > 0 {
			user := strings.ToLower(strings.TrimSpace(part[:i]))
			list := parseDecades(part[i+1:])
			if user == "" || len(list) == 0 {
				continue
			}
			if byUser == nil {
				byUser = map[string][]int{}
			}
			byUser[user] = mergeDecades(byUser[user], list)
			continue
		}
		shared = mergeDecades(shared, parseDecades(part))
	}
	return shared, byUser
}

func mergeDecades(a, b []int) []int {
	for _, d := range b {
		dup := false
		for _, x := range a {
			if x == d {
				dup = true
				break
			}
		}
		if !dup {
			a = append(a, d)
		}
	}
	return a
}

// DecadesIncludeFor is the "always include" list for username: its own
// "user: decades" part when it has one, otherwise the shared list.
func (c Config) DecadesIncludeFor(username string) []int {
	if l, ok := c.DecadesIncludeByUser[strings.ToLower(strings.TrimSpace(username))]; ok {
		return l
	}
	return c.DecadesInclude
}

// DecadesExcludeFor is the "never include" list for username, the same way.
func (c Config) DecadesExcludeFor(username string) []int {
	if l, ok := c.DecadesExcludeByUser[strings.ToLower(strings.TrimSpace(username))]; ok {
		return l
	}
	return c.DecadesExclude
}

// parseDecades reads a comma separated list of decades into decade start
// years, in the order written, each once. Accepted, case insensitive:
//
//	"1960s" or "1960"   the 1960s
//	"1965"              the 1960s too: any year names its decade
//	"60s" or "'60s"     the 1960s; "00s", "10s" and "20s" are the 2000s,
//	                    2010s and 2020s, so the 1920s must be written out
//
// Anything else is skipped rather than guessed at, so a typo leaves out that
// one entry and never the rest of the list or the run. Years before 1900 are
// skipped because the decade mixes ignore them.
func parseDecades(s string) []int {
	var out []int
	seen := map[int]bool{}
	for _, p := range splitList(s) {
		d, ok := parseDecade(p)
		if !ok || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func parseDecade(p string) (int, bool) {
	p = strings.ToLower(strings.TrimSpace(p))
	// A leading apostrophe, straight or curly, as in '60s.
	p = strings.TrimLeft(p, "'‘’")
	p = strings.TrimSuffix(p, "s")
	// The possessive form, 1960's or 60's, straight or curly.
	p = strings.TrimRight(p, "'’")
	if p == "" {
		return 0, false
	}
	for _, r := range p {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		return 0, false
	}
	switch len(p) {
	case 4:
		if n < 1900 || n > 2099 {
			return 0, false
		}
		return n / 10 * 10, true
	case 2:
		if n%10 != 0 {
			return 0, false
		}
		if n < 30 {
			return 2000 + n, true
		}
		return 1900 + n, true
	}
	return 0, false
}

// parseBlendPairs reads "a+b, c+d". A pair needs two different names; anything
// else (a lone name, "a+a", "a+b+c") is skipped rather than guessed at, and a
// pair listed twice, in either order, counts once.
func parseBlendPairs(s string) [][2]string {
	var out [][2]string
	seen := map[string]bool{}
	for _, item := range splitList(s) {
		names := strings.Split(item, "+")
		if len(names) != 2 {
			continue
		}
		a, b := strings.TrimSpace(names[0]), strings.TrimSpace(names[1])
		if a == "" || b == "" || strings.EqualFold(a, b) {
			continue
		}
		key := strings.ToLower(a) + "\n" + strings.ToLower(b)
		if strings.ToLower(b) < strings.ToLower(a) {
			key = strings.ToLower(b) + "\n" + strings.ToLower(a)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, [2]string{a, b})
	}
	return out
}

// BlendPartners returns the accounts that share a Blend with username,
// matched ignoring case like every other username setting here.
func (c Config) BlendPartners(username string) []string {
	var out []string
	for _, p := range c.BlendPairs {
		switch {
		case strings.EqualFold(p[0], username):
			out = append(out, p[1])
		case strings.EqualFold(p[1], username):
			out = append(out, p[0])
		}
	}
	return out
}
