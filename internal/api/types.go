// Package api is the wire contract with the web app and the TV app. The TypeScript
// types in web/src/lib/api/types.ts and the Kotlin ones in android/core are generated
// from this file (make types), so it is the only place a field is named.
//
// Conventions: JSON; times are unix seconds, except time.Time fields inside model
// types, which are RFC 3339 strings;
// absent means unknown; errors are {"error": {"code", "message"}} where message
// is a sentence a person can act on, with "key" beside them for what is locked.
package api

import (
	"encoding/json"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Error is every non-2xx body except 409 from POST /api/play, which is Conflict.
type Error struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"` // stable, snake_case
	Message string `json:"message"`
	// Key comes with "locked": what a grown-up's PIN is to be typed for (Unlock.Key). With that the same request
	// is let through.
	Key string `json:"key,omitempty"`
}

// ---- boot, sign-in, people ----

// APILevel is the version of this contract, in Boot.API. Raise it only when a change would
// break an app that is already installed: a route or a field removed, renamed or meaning
// something else, a field or a header the app now has to send, or a behavior it depends on
// that changes. Adding a route, a field, an event or a word to a list does not raise it: apps
// leave alone what they do not know.
const APILevel = 1

// OldestApp is the oldest build of the TV app, by its version code, that this server still
// serves, in Boot.OldestApp. Raise it when an older build can no longer be served, which
// comes with a new APILevel.
const OldestApp = 1

// Boot is GET /api/boot: everything the shell needs before the first screen.
type Boot struct {
	Name     string    `json:"name"`  // "Tallylamp"
	Build    string    `json:"build"` // changes when the web app should reload
	State    string    `json:"state"` // "setup", "signed-out", "pick-profile", "closed" (Locks.Start: only a grown-up's PIN goes on from here), "ready"
	Profile  *Profile  `json:"profile,omitempty"`
	Profiles []Profile `json:"profiles,omitempty"`
	Screen   *Screen   `json:"screen,omitempty"`
	Locks    *Locks    `json:"locks,omitempty"` // where this screen asks for a grown-up's PIN, and what one has opened
	Prefs    *Prefs    `json:"prefs,omitempty"`
	Features Features  `json:"features"`
	Catalog  Catalog   `json:"catalog"`
	Line     *Line     `json:"line,omitempty"`
	Home     *Home     `json:"home,omitempty"` // with ?with=home, so the first screen is one round trip
	// Recent are the channels watched on this screen for more than a moment, last first, as
	// this person may see them. The first is what "open on the last channel" opens.
	Recent []Card `json:"recent,omitempty"`
	Away   bool   `json:"away"` // this browser reaches us from outside the house network
	Now    int64  `json:"now"`
	// Zone is the household's time zone, "America/New_York": the hours and days of a recording rule are in it. A screen in
	// another one needs it to say them on its own clock.
	Zone string `json:"zone,omitempty"`
	Demo bool   `json:"demo,omitempty"`
	// The TV app's side of the contract, told to everybody, also before signing in: a build that
	// is too old has to update before it can.
	API       int       `json:"api"`           // APILevel
	OldestApp int       `json:"oldestApp"`     // version code of the oldest build that is served
	App       *AppOffer `json:"app,omitempty"` // the app this server has to give
}

// AppOffer is the TV app at GET /api/app/tallylamp.apk.
type AppOffer struct {
	VersionCode int64  `json:"versionCode"`
	VersionName string `json:"versionName"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"` // of the file, in hex: what was fetched is checked against it
}

type Features struct {
	Engine      string `json:"engine,omitempty"` // "dispatcharr" when extras work
	GPU         bool   `json:"gpu"`
	Transcode   bool   `json:"transcode"`
	Recording   bool   `json:"recording"`
	Catchup     bool   `json:"catchup"`
	EngineAdmin string `json:"engineAdmin,omitempty"` // link for adults
	// TVWaits: another app shares the line, and it is kept waiting while somebody here has it,
	// because the TV's login is not set or does not work (SourceSettings.TVProblem).
	TVWaits bool `json:"tvWaits,omitempty"`
}

// Catalog says how fresh the lists are.
type Catalog struct {
	State    string `json:"state"` // "empty", "loading", "ready", "stale"
	Stage    string `json:"stage,omitempty"`
	Updated  int64  `json:"updated"`
	Guide    int64  `json:"guide"`
	Channels int    `json:"channels"`
	Events   int    `json:"events"`
	Films    int    `json:"films"`
	Shows    int    `json:"shows"`
	RawRows  int    `json:"rawRows"`
	Problem  string `json:"problem,omitempty"`
	Work     *Work  `json:"work,omitempty"`
	// Details is how the job that learns about titles while nobody watches is doing.
	Details *DetailsWork `json:"details,omitempty"`
}

// DetailsWork is how many of the titles people are likely to want are known by more than
// their name: what they are about, who is in them, how long they are.
type DetailsWork struct {
	State string `json:"state"` // "off", "working", "waiting" (somebody watches), "resting" (the provider has trouble), "enough" (for today), "done"
	Known int    `json:"known"`
	Of    int    `json:"of"`
	Today int    `json:"today"` // questions asked today
	Most  int    `json:"most"`  // questions a day at most
}

// Work is what the curator made of the provider's lists, for the About page.
type Work struct {
	LiveRows   int `json:"liveRows"` // what the provider lists
	FilmRows   int `json:"filmRows"`
	ShowRows   int `json:"showRows"`
	Dividers   int `json:"dividers"`   // "##### NEWS #####" rows set aside
	EmptySlots int `json:"emptySlots"` // event slots with nothing in them
	Loops      int `json:"loops"`      // 24/7 channels with their own scope
}

type Profile struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`  // "adult", "kid"
	Color  string `json:"color"` // a model.Hue name
	HasPIN bool   `json:"hasPin"`
	// Sees is a kid's reach: "kids" (kids' channels, family and animated titles) or
	// "family" (everything that is not for adults only). Empty for adults.
	Sees string `json:"sees,omitempty"`
}

// Prefs belong to a profile and follow it to every screen.
type Prefs struct {
	Theme     string   `json:"theme"`   // "auto", "dark", "light", "black"
	Density   string   `json:"density"` // "auto", "compact", "comfortable"
	Languages []string `json:"languages"`
	// Follow is what lists leave out because this person could not follow it: "read" what has
	// neither their languages nor subtitles in them, "spoken" everything that is not spoken in them
	// (dubbed is spoken), "all" nothing. What nobody knows about stays in lists, but not on shelves.
	Follow string `json:"follow"`
	// Without are genres, by slug, that shelves and picks leave out. Search and the genre's own page
	// have them.
	Without   []string `json:"without,omitempty"`
	Subtitles string   `json:"subtitles"` // "off", a language, or "auto": the first of Languages, only when the speech is in none of them
	// SubtitlesWhen goes with a language: "always", or "foreign" for only when the speech is in
	// a language this person does not understand.
	SubtitlesWhen string   `json:"subtitlesWhen"`
	Picture       string   `json:"picture"`      // "best", "1080" (Full HD is enough), "save" (little data)
	Sound         string   `json:"sound"`        // "surround" when there is and the screen has the loudspeakers, "always" also when it counts only two, "stereo"
	SubtitleSize  int      `json:"subtitleSize"` // percent of the normal size, 50 to 250
	SubtitleBack  string   `json:"subtitleBack"` // what is behind the words: "box", "solid", "none"
	AutoNext      bool     `json:"autoNext"`
	SkipBack      int      `json:"skipBack"`
	SkipAhead     int      `json:"skipAhead"`
	ResumeLive    bool     `json:"resumeLive"` // open on the last channel
	Spoilers      bool     `json:"spoilers"`   // nothing reads it and the web app offers no switch: still taken and given back, so that older apps go on working
	HomeRows      []string `json:"homeRows,omitempty"`
	Clock24       bool     `json:"clock24"`
	// StillHours is after how long without anybody touching the player it asks "Still
	// watching?": 1 to 8 hours, 0 never. A screen may choose its own (PlayRequest.Still).
	StillHours int `json:"stillHours"`
	// StillMinutes is 15 or 30 for somebody who wants to be asked sooner than in an hour, and then
	// counts before StillHours; 0 goes by the hours. Changing the hours alone sets it back to 0.
	StillMinutes int `json:"stillMinutes,omitempty"`
	// GroupsBy is the order of the groups in the guide for this person: "" as the house has it, else as
	// GroupRules.By. With "hand" Groups are the ids of scopes, in order; what is not named follows.
	GroupsBy string   `json:"groupsBy,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	// FavsFirst puts favorites in front in every list of the guide but those with an order of their own.
	FavsFirst bool `json:"favsFirst,omitempty"`
	// WatchedFrom is from when on watching counts for the sort "watched", unix seconds: "start over".
	WatchedFrom int64 `json:"watchedFrom,omitempty"`
	// HistoryPlayable leaves what can no longer be played out of their history.
	HistoryPlayable bool `json:"historyPlayable,omitempty"`
}

// ProfileRequest is the body of POST and PUT /api/profiles.
type ProfileRequest struct {
	Name  string  `json:"name,omitempty"`  // empty keeps it, as with kind; a new profile needs both
	Kind  string  `json:"kind,omitempty"`  // "adult", "kid"
	Color string  `json:"color,omitempty"` // a model.Hue name; empty keeps or picks one
	PIN   *string `json:"pin,omitempty"`   // 4 to 8 digits; absent keeps it, "" removes it
	Sees  string  `json:"sees,omitempty"`  // as on Profile; empty keeps it, or "kids" on a new kid
}

// Screen is one signed-in browser.
type Screen struct {
	ID       string `json:"id"`
	Name     string `json:"name"`              // "Kitchen iPad"
	Kind     string `json:"kind"`              // "desktop", "phone", "tablet", "tv"
	Trust    string `json:"trust,omitempty"`   // "personal", "shared", "kid"
	First    bool   `json:"first,omitempty"`   // it always comes first: it gets the line without a question (docs/LINE.md)
	Private  bool   `json:"private,omitempty"` // nothing watched on it is written down; told only to a grown-up on the screen itself
	LastSeen int64  `json:"lastSeen,omitempty"`
	Online   bool   `json:"online,omitempty"`
	Playing  *Card  `json:"playing,omitempty"`
	This     bool   `json:"this,omitempty"`
}

// ScreenConfig is GET and PUT /api/screens/{id}/config: what the app on a screen keeps for
// that screen (keys, player settings). The screen itself may read and write it, a grown-up
// any screen's. It stays when somebody else is picked there, and when the screen is signed
// out or removed.
type ScreenConfig struct {
	// Rev changes with every write, and a write names the one it was made from. 0: none saved.
	Rev int64 `json:"rev"`
	// Config is the app's own: a JSON object of 64 KB at most. The server does not read it.
	Config  json.RawMessage `json:"config" tstype:"{ [key: string]: unknown }"`
	Updated int64           `json:"updated,omitempty"`
}

// ScreenConfigWrite is the body of PUT /api/screens/{id}/config: the settings, or the screen
// to copy them from.
type ScreenConfigWrite struct {
	Rev    int64           `json:"rev"` // as read
	Config json.RawMessage `json:"config,omitempty" tstype:"{ [key: string]: unknown }"`
	From   string          `json:"from,omitempty"` // "make it like the bedroom TV": a screen id
}

// ScreenSetup is one entry of GET /api/screens/configs (adults): a screen whose settings can
// be copied.
type ScreenSetup struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Updated int64  `json:"updated"`
	Gone    bool   `json:"gone,omitempty"` // it is not signed in anymore
	This    bool   `json:"this,omitempty"`
}

type SetupRequest struct {
	Token    string         `json:"token"` // printed by the server at first start
	Password string         `json:"password"`
	Source   SourceSettings `json:"source"`
	Profile  string         `json:"profile"`        // first adult's name
	Zone     string         `json:"zone,omitempty"` // their browser's time zone, which becomes the house's
}

// SourceSettings is the engine connection. Secrets are write only: a missing one
// keeps what is saved.
type SourceSettings struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	AdminURL string `json:"adminUrl,omitempty"`
	AdminKey string `json:"adminKey,omitempty"`
	HasAdmin bool   `json:"hasAdmin,omitempty"`
	// TVUsername and TVPassword are the TV app's own login at the engine. With them the
	// TV always gets the line when it asks (docs/DISPATCHARR.md). TVProblem says what is
	// still missing for that; empty means it works.
	TVUsername string `json:"tvUsername,omitempty"`
	TVPassword string `json:"tvPassword,omitempty"`
	HasTV      bool   `json:"hasTv,omitempty"`
	TVProblem  string `json:"tvProblem,omitempty"`
	// Files is where the details of the files come from (docs/DISPATCHARR.md, "Copies of a film"):
	// "provider" (straight from there, and it takes the login), "refused" and "silent" (it refused that login,
	// or did not answer, the last time it was asked), "unasked" (not yet), "one" (one copy of a movie, through the engine, because the
	// provider's own login is not set), "key" (the same, because that login needs the engine's key too),
	// "engine" (all of them, from an engine that isn't Dispatcharr).
	Files string `json:"files,omitempty"`
	// Env are the fields above, by their names here, that the server's environment sets. They
	// are used as they are there, and can't be changed from here.
	Env []string `json:"env,omitempty"`
}

type SignInRequest struct {
	Password string `json:"password"`
	Screen   string `json:"screen"` // suggested name
	Kind     string `json:"kind"`
}

// PairStart and PairState let a TV sign in with a code an adult approves on a phone.
type PairStart struct {
	Code    string `json:"code"`
	Secret  string `json:"secret"`
	Expires int64  `json:"expires"`
}

type PairState struct {
	State string `json:"state"` // "waiting", "approved", "expired"
}

type SelectProfile struct {
	ID  string `json:"id"`
	PIN string `json:"pin,omitempty"`
}

// PairApprove is POST /api/pair/approve.
type PairApprove struct {
	Code  string `json:"code"`
	First bool   `json:"first,omitempty"` // as in Screen
}

// ScreenEdit is PUT /api/screens/{id}; an empty field keeps what is there.
type ScreenEdit struct {
	Name  string `json:"name,omitempty"`
	Trust string `json:"trust,omitempty"` // "personal", "shared", "kid"; a kid's screen stops coming first
	First *bool  `json:"first,omitempty"` // as in Screen, from the next thing it plays; 409 "kids_screen" on a kid's
}

// ---- cards: the one shape every shelf, grid and result uses ----

// What a lock means on this screen: Card.Lock, EventCard.Lock, GuideChannel.Lock, Scope.Lock.
const (
	LockShut = "shut" // it needs a grown-up's PIN here (POST /api/unlock), and nothing is said about what is on
	LockOpen = "open" // the house locked it, and it is open here now
)

// Card is a tile. Pressing it opens Key; pressing its play button plays Play.
type Card struct {
	Key      string    `json:"key"`
	Kind     string    `json:"kind"` // channel, event, film, show, episode, recording, program
	Title    string    `json:"title"`
	Sub      string    `json:"sub,omitempty"` // one short line
	Year     int       `json:"year,omitempty"`
	Rating   float32   `json:"rating,omitempty"`
	Poster   string    `json:"poster,omitempty"` // image id; see /img
	Wide     string    `json:"wide,omitempty"`   // image id
	Logo     string    `json:"logo,omitempty"`   // image id
	Plate    string    `json:"plate,omitempty"`  // glass behind the logo: "light" for a dark logo, "dark" for a light one
	Tone     string    `json:"tone,omitempty"`   // "#33413d", for the space before the image
	Hue      model.Hue `json:"hue,omitempty"`
	Number   int       `json:"number,omitempty"`
	Badges   []string  `json:"badges,omitempty"` // "4K", "New", "Multi-sub"
	On       *OnAir    `json:"on,omitempty"`
	Starts   int64     `json:"starts,omitempty"`
	Ends     int64     `json:"ends,omitempty"`  // events and programs: when it is over, by the guide or the usual length
	About    string    `json:"about,omitempty"` // programs on Home: the film or show that is on, for what is said of it
	Progress *Progress `json:"progress,omitempty"`
	Fav      bool      `json:"fav,omitempty"`
	Listed   bool      `json:"listed,omitempty"` // on the watchlist
	InHouse  bool      `json:"inHouse,omitempty"`
	Seen     bool      `json:"seen,omitempty"`
	Play     *Target   `json:"play,omitempty"`
	Speech   string    `json:"speech,omitempty"` // films and shows: "Korean" when that is what is spoken and not theirs
	Taste    string    `json:"taste,omitempty"`  // what they said about it: "more", "less"
	Why      string    `json:"why,omitempty"`    // on a shelf of picks: "Like The Godfather"
	Lock     string    `json:"lock,omitempty"`   // LockShut or LockOpen, on whatever is of a locked channel
	// SubTimed is Sub with its times of day as moments, when it names one: the hours of a stretch that can play beside.
	SubTimed string `json:"subTimed,omitempty"`
}

// OnAir is what a channel shows now and next.
type OnAir struct {
	Title string `json:"title"`
	Start int64  `json:"start"`
	Stop  int64  `json:"stop"`
	Next  string `json:"next,omitempty"`
}

// Progress is a person's place in something.
type Progress struct {
	Pos     float64 `json:"pos"` // seconds
	Dur     float64 `json:"dur"`
	Updated int64   `json:"updated"`
	Where   string  `json:"where,omitempty"` // screen name
}

// Target says what to play.
type Target struct {
	Key    string         `json:"key"`
	Source model.SourceID `json:"source,omitempty"` // a chosen variant or copy
	At     *float64       `json:"at,omitempty"`     // seconds in; nil = resume; 0 = from the start
	Start  int64          `json:"start,omitempty"`  // channels: play from this moment (reel, else catch-up)
	Stop   int64          `json:"stop,omitempty"`
}

// ---- home ----

// Home is GET /api/home.
type Home struct {
	Lead *Lead `json:"lead,omitempty"`
	Rows []Row `json:"rows"`
	// Ask is set for a grown-up of whose taste little is known (Taste.From): worth asking what they like.
	Ask bool `json:"ask,omitempty"`
}

// Lead is the one prominent thing.
type Lead struct {
	Card   Card   `json:"card"`
	Reason string `json:"reason"` // "On in the living room", "Continue", "Next episode"
	Action string `json:"action"` // the button: "Resume", "Join", "Play next"
	Plot   string `json:"plot,omitempty"`
	Left   string `json:"left,omitempty"` // "41 minutes left"
}

// Row is a shelf.
type Row struct {
	ID    string `json:"id"` // "continue", "favorites", "on-for-you", "tonight", "in-house", "new-films"...
	Title string `json:"title"`
	Shape string `json:"shape"` // "poster", "wide", "channel", "event"
	Cards []Card `json:"cards"`
	More  string `json:"more,omitempty"` // app path
}

// ---- live ----

// Scope is a way to slice channels: a list, a kind, a country, a provider group.
type Scope struct {
	ID    string    `json:"id"` // "fav", "recent", "mine", "local", "news", "list:4", "house:2", "group:USA | NEWS"
	Name  string    `json:"name"`
	Kind  string    `json:"kind"` // "personal", "lineup", "house" (a group the house made for everybody), "genre", "country", "group"
	Count int       `json:"count"`
	Hue   model.Hue `json:"hue,omitempty"`
	Keys  []string  `json:"keys,omitempty"`  // a person's own lists, from /api/lists and /api/library: the channels in order
	Adult bool      `json:"adult,omitempty"` // a provider's group that is mostly for adults: to be hidden until somebody asks for it
	Lock  string    `json:"lock,omitempty"`  // as on Card: the whole group is locked
	Sort  string    `json:"sort,omitempty"`  // how this person sorts it, when they said so (ScopeChoice)
	Was   string    `json:"was,omitempty"`   // its name in the lists, when it goes by another here
	Place int       `json:"place,omitempty"` // of a provider's group in their own order, from 1
	// Stamp, of a person's own list: its name and channels in short. A DELETE that carries it is refused once they differ.
	Stamp string `json:"stamp,omitempty"`
}

// ScopeChoice is PUT /api/scopes/{id}: how this person wants a list of the guide. What is left out
// stays as it is.
type ScopeChoice struct {
	// Sort is a sort of GET /api/guide, "hand" for the order of Keys, or "" for the list's own. The guide
	// goes by it on every screen when it is asked without one.
	Sort *string `json:"sort,omitempty"`
	// Keys are the channels in the order made by hand; what is not named follows. It is kept while they
	// sort by something else. Not for favorites and lists, which are one order: PUT /api/favorites and /api/lists.
	Keys   []string `json:"keys,omitempty"`
	Hidden *bool    `json:"hidden,omitempty"` // take it out of the rail
}

// ---- what a house changes about its channels ----

// ChannelEdit is what the house decided about a channel. It lies over what the lists say; what is
// left out is as they have it.
type ChannelEdit struct {
	Name   string `json:"name,omitempty"`
	Number int    `json:"number,omitempty"`
	Logo   string `json:"logo,omitempty"`  // "none", the key of the channel whose logo it has, or "own": a picture the server keeps
	Shift  int    `json:"shift,omitempty"` // minutes its listings are moved by, beside ChannelGuide.Shift
	Locked bool   `json:"locked,omitempty"`
}

// ChannelWas is a channel as the lists have it, beside what the house made of it.
type ChannelWas struct {
	Name   string `json:"name"`
	Number int    `json:"number,omitempty"`
	Logo   string `json:"logo,omitempty"` // image id
	Plate  string `json:"plate,omitempty"`
}

// ChannelChange is PUT /api/channels/{key} (adults): any part of it. What is left out stays; an empty
// name or logo and a 0 are the lists' own again.
type ChannelChange struct {
	Name   *string `json:"name,omitempty"`
	Number *int    `json:"number,omitempty"`
	// Logo is "none", a channel's key for the logo that channel has in the lists, or the address of a picture,
	// which the server fetches once and keeps.
	Logo   *string      `json:"logo,omitempty"`
	Shift  *int         `json:"shift,omitempty"` // minutes, a day at most either way
	Locked *bool        `json:"locked,omitempty"`
	Guide  *GuideChoice `json:"guide,omitempty"`  // as PUT /api/channels/{key}/guide; with auto it is found by itself again
	Hidden *bool        `json:"hidden,omitempty"` // for whoever asks, not for the house
}

// ChannelsChange is POST /api/channels/edit (adults): the same for many channels at once, by their keys
// or by a list of the guide.
type ChannelsChange struct {
	Keys  []string       `json:"keys,omitempty"`
	Where *ChannelFilter `json:"where,omitempty"`
	Set   ChannelChange  `json:"set"`             // without a name; a number is that of the first, and the others count on
	Into  []string       `json:"into,omitempty"`  // copy them to these: groups of the house ("house:2") and own lists ("list:4", "fav")
	OutOf []string       `json:"outOf,omitempty"` // and take them out of these
	Reset bool           `json:"reset,omitempty"` // first of all, back to how the lists have them
	Try   bool           `json:"try,omitempty"`   // only say how many that would be
	// Except are channels of Where that are not meant: all of the list but these.
	Except []string `json:"except,omitempty"`
}

// ChannelFilter is a list of the guide as GET /api/guide has it.
type ChannelFilter struct {
	Scope string `json:"scope"`
	Q     string `json:"q,omitempty"`
	All   bool   `json:"all,omitempty"`
	Bare  bool   `json:"bare,omitempty"`
	Fav   bool   `json:"fav,omitempty"`
}

// ChannelsChanged answers both, and POST /api/channels/undo/{id}, where Count is how many channels got something back.
type ChannelsChanged struct {
	Count int `json:"count"`
	// Say is what else happened, in a sentence, such as to the channel that had the number.
	Say   string       `json:"say,omitempty"`
	Moved []Renumbered `json:"moved,omitempty"` // channels nobody named that have another number now
	// Undo names this change for POST /api/channels/undo/{id}, for a day. It is there when the change was asked with
	// ?undo=1 and left something to give back.
	Undo string `json:"undo,omitempty"`
	// Excepted is how many channels of the list ChannelsChange.Except took out of it; said when only asked (try).
	Excepted int `json:"excepted,omitempty"`
}

type Renumbered struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	From int    `json:"from"`
	To   int    `json:"to,omitempty"` // 0: it is in no list just now
}

// ChannelEdits is GET /api/channels/edits (adults): every channel the house changed.
type ChannelEdits struct {
	Channels []EditedChannel `json:"channels"`
}

type EditedChannel struct {
	Card Card        `json:"card"`
	Edit ChannelEdit `json:"edit"`
	Was  ChannelWas  `json:"was"`
	Gone bool        `json:"gone,omitempty"` // in no list just now; it finds its changes when it is back
}

// Groups is GET /api/groups (adults): every list of channels that is not one person's, also the ones whoever
// asks has hidden.
type Groups struct {
	Groups []Group    `json:"groups"`
	Rules  GroupRules `json:"rules"`
}

type Group struct {
	ID     string `json:"id"` // of the scope
	Name   string `json:"name"`
	Was    string `json:"was,omitempty"`   // its own name, when it goes by another
	Named  bool   `json:"named,omitempty"` // somebody gave it that name; otherwise GroupRules did
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	Adult  bool   `json:"adult,omitempty"`
	Locked bool   `json:"locked,omitempty"`
	Hidden bool   `json:"hidden,omitempty"` // for whoever asks
	// Gone: the provider lists no such group any more, and none that has its channels. What the house changed about it is still kept, and
	// its lock holds for the Count channels of it that are elsewhere now, and for what was recorded of the others. DELETE takes it off.
	Gone bool     `json:"gone,omitempty"`
	Keys []string `json:"keys,omitempty"` // of a group of the house: its channels in order, those that are away too
	// Stamp, of a group of the house: its name, channels and lock in short, for the DELETE (as Scope.Stamp).
	Stamp string `json:"stamp,omitempty"`
}

// GroupRules is PUT /api/groups (adults), where what is left out stays, and POST /api/groups/preview.
type GroupRules struct {
	By    *string  `json:"by,omitempty"`    // the order of the rail: "ours", "name", "provider" (their list's), "hand"
	Keys  []string `json:"keys,omitempty"`  // with "hand": ids of scopes in order; what is not named follows
	Clean *bool    `json:"clean,omitempty"` // "USA | SPORTS HD" reads "Sports HD"
	Strip []string `json:"strip,omitempty"` // what else goes from the front of the provider's names
}

// GroupName is one line of the answer to POST /api/groups/preview: every group of the provider's.
type GroupName struct {
	ID   string `json:"id"`
	Was  string `json:"was"`
	Name string `json:"name"`
}

// GroupChange is POST /api/groups, which makes a group for everybody, and PUT /api/groups/{id} (adults) for that
// or for one of the lists that are there by themselves. What is left out stays.
type GroupChange struct {
	Name   *string  `json:"name,omitempty"` // "" is its own again, not for a group of the house
	Locked *bool    `json:"locked,omitempty"`
	Keys   []string `json:"keys,omitempty"` // a group of the house: its channels from now on, in order
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

// HideRequest is PUT /api/hidden: many at once.
type HideRequest struct {
	Keys   []string `json:"keys"`
	Hidden bool     `json:"hidden"`
}

// ---- a grown-up's PIN ----

// Locks is how this screen asks for a grown-up's PIN: in Boot, and the answer to /api/unlock. A shared or a
// kid's screen, and a kid anywhere, needs one for what the house locked; a grown-up's own screen does not.
type Locks struct {
	LockRules `tstype:",extends"`
	Asks      bool  `json:"asks"`                // what is locked needs a PIN here
	Open      bool  `json:"open,omitempty"`      // and one has opened it
	Until     int64 `json:"until,omitempty"`     // until then; left out while it is open until the app starts again
	KeyUntil  int64 `json:"keyUntil,omitempty"`  // "always ask": the one thing that was opened shuts again then
	Door      bool  `json:"door,omitempty"`      // the settings are open
	DoorUntil int64 `json:"doorUntil,omitempty"` // and until then; left out where no lock holds them, or until the app starts again
	PIN       bool  `json:"pin"`                 // a grown-up of the house has a PIN; without one nothing can be locked
	Any       bool  `json:"any,omitempty"`       // the house has locked something
	Closed    bool  `json:"closed,omitempty"`    // the app itself waits for one: Boot.State "closed"
}

// LockRules is PUT /api/screens/{id}/locks (adults).
type LockRules struct {
	// Minutes is how long a PIN opens what is locked: 10, 30, 60 or 120, 0 for that channel alone and only now ("always
	// ask"), -1 until the app starts again.
	Minutes  int  `json:"minutes"`
	Start    bool `json:"start"`    // the app asks before it opens
	Settings bool `json:"settings"` // what grown-ups change about the house asks first
}

// Unlock is POST /api/unlock. The PIN is that of any grown-up of the house.
type Unlock struct {
	PIN  string `json:"pin"`
	What string `json:"what,omitempty"` // "channels" (when left out), "settings" or "app"
	Key  string `json:"key,omitempty"`  // the channel, game or recording somebody pressed, as the refusal has it (ErrorBody.Key); needed where Minutes is 0
}

// ---- bringing favorites along from another app ----

// BringRequest is POST /api/bring/match (adults): what another app had, as text. One name or provider's number of a
// channel a line, an M3U playlist, or JSON with names, numbers or lists of them.
type BringRequest struct {
	Text string `json:"text"`
}

// BringMatch is what it is here. Nothing is saved yet, and nothing is guessed without saying so.
type BringMatch struct {
	Format string       `json:"format"` // "names", "m3u", "json"
	Lists  []BroughtSet `json:"lists"`  // in the order they were there
	Groups []BroughtRow `json:"groups"` // names of groups that were hidden there
}

// BroughtSet is one list of channels: favorites, a group, or what was hidden.
type BroughtSet struct {
	Name string       `json:"name,omitempty"`
	For  string       `json:"for"` // what it seems to have been: "favorites", "hidden", "list"
	Rows []BroughtRow `json:"rows"`
}

type BroughtRow struct {
	Said  string `json:"said"`            // as it was there
	How   string `json:"how"`             // "sure", "unsure" (somebody has to choose), "none"
	Key   string `json:"key,omitempty"`   // when it is sure
	Cards []Card `json:"cards,omitempty"` // the channel, or what it may be, likeliest first; for a group only key and title
}

// Brought is PUT /api/bring (adults): what to add to what somebody has. Nothing of theirs is taken away.
type Brought struct {
	Profile   string        `json:"profile,omitempty"` // for whom; whoever asks when left out
	Favorites []string      `json:"favorites,omitempty"`
	Hidden    []string      `json:"hidden,omitempty"` // channels and "group:<name>"
	Lists     []ListRequest `json:"lists,omitempty"`
}

// GuideSync is GET /api/guide/sync?scope&from&hours&since: a whole list with its listings in
// one answer, for a screen to keep a copy of. Rows[i] belongs to Channels[i].
type GuideSync struct {
	// Tag names what this answer says. Sent back as since=, an unchanged one is a 304.
	Tag      string            `json:"tag"`
	Scope    string            `json:"scope"`
	From     int64             `json:"from"`
	To       int64             `json:"to"`
	Channels []GuideChannel    `json:"channels"`
	Rows     [][]model.Program `json:"rows"`
}

// Hidden is GET /api/hidden: what this person hid. DELETE /api/hidden/{key} brings one back.
type Hidden struct {
	Channels []Card        `json:"channels"` // by number; one the lists have lost has only its key and name
	Groups   []HiddenGroup `json:"groups"`   // by name
}

// HiddenGroup is one of the provider's groups that somebody hid.
type HiddenGroup struct {
	Key   string `json:"key"` // "group:USA | NEWS"; "scope:news" for a list that is there by itself; "films:crime" and "shows:crime" for a genre
	Name  string `json:"name"`
	Count int    `json:"count"` // channels the lists have in it now
}

// GuideWindow is GET /api/guide?scope&offset&limit&from&hours&q&sort&all. Rows[i]
// belongs to Channels[i].
type GuideWindow struct {
	Scope    string            `json:"scope"`
	From     int64             `json:"from"`
	To       int64             `json:"to"`
	Offset   int               `json:"offset"`
	Total    int               `json:"total"`
	Held     int               `json:"held,omitempty"`  // left out by their languages and what they hid; all=1 has them
	Version  int64             `json:"version"`         // names the list its places point into; a change means refetch
	First    int64             `json:"first,omitempty"` // what the whole guide holds: its earliest start
	Last     int64             `json:"last,omitempty"`  // and its latest end
	Channels []GuideChannel    `json:"channels"`
	Rows     [][]model.Program `json:"rows"`
}

// GuidePlace is GET /api/guide/place: the row a channel is on in a list of the guide, so
// that a screen can jump there. The list is the one GET /api/guide pages through when it is
// asked with the same scope, sort, all, q, from and hours.
type GuidePlace struct {
	Scope   string `json:"scope"`
	Index   int    `json:"index"` // from 0: an offset of GET /api/guide
	Total   int    `json:"total"`
	Key     string `json:"key"`
	Number  int    `json:"number,omitempty"`
	Version int64  `json:"version"` // as GuideWindow has it: another one than the pages' means they are old
}

type GuideChannel struct {
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Number   int       `json:"number"`
	Logo     string    `json:"logo,omitempty"`
	Plate    string    `json:"plate,omitempty"` // as on Card
	Hue      model.Hue `json:"hue"`
	Catchup  int       `json:"catchup,omitempty"`
	Fav      bool      `json:"fav,omitempty"`
	Variants int       `json:"variants,omitempty"`
	Spec     string    `json:"spec,omitempty"` // measured only: "1080p60"
	Lock     string    `json:"lock,omitempty"` // as on Card; a shut channel's row is empty
	Adult    bool      `json:"adult,omitempty"`
}

// ProgramDetail is GET /api/channels/{key}/program?start=.
type ProgramDetail struct {
	Channel Card          `json:"channel"`
	Program model.Program `json:"program"`
	Desc    string        `json:"desc,omitempty"`
	Year    int           `json:"year,omitempty"`   // it was made in
	Aired   string        `json:"aired,omitempty"`  // first shown, YYYY-MM-DD
	Rating  string        `json:"rating,omitempty"` // "TV-PG", "PG-13", "15"
	Art     string        `json:"art,omitempty"`    // image id
	Actions []Action      `json:"actions"`          // what can be done with it, best first
	Also    []Card        `json:"also,omitempty"`   // other airings
	Title   *Card         `json:"title,omitempty"`  // the same show or film in the library
	// Saved: it is on this person's list. Savable: it can be put there, because it is still to come or
	// can still be played (PUT /api/watchlist/{channel}@{start}).
	Saved   bool `json:"saved,omitempty"`
	Savable bool `json:"savable,omitempty"`
}

// Action is something a button can do, decided by the server.
type Action struct {
	ID     string  `json:"id"` // "watch", "start-over", "catchup", "record", "record-series", "remind", "cancel-record", "cancel-remind"
	Label  string  `json:"label"`
	Note   string  `json:"note,omitempty"`
	Target *Target `json:"target,omitempty"`
}

// ChannelDetail is GET /api/channels/{key}.
type ChannelDetail struct {
	Card     Card              `json:"card"`
	Channel  model.Channel     `json:"channel"`
	Measured map[string]string `json:"measured,omitempty"` // source to "1080p60"
	First    model.SourceID    `json:"first,omitempty"`    // the variant an adult chose to try first
	Schedule []model.Program   `json:"schedule"`           // catch-up window to the end of the guide
	Reel     []model.Stretch   `json:"reel,omitempty"`
	Guide    *ChannelGuide     `json:"guide,omitempty"`    // where its listings come from, when not only from the provider
	Edit     *ChannelEdit      `json:"edit,omitempty"`     // what the house changed, for grown-ups
	Was      *ChannelWas       `json:"was,omitempty"`      // and how the lists have it
	LockedBy []string          `json:"lockedBy,omitempty"` // the locked groups it is in
}

// ChannelGuide is the extra guide a channel follows.
type ChannelGuide struct {
	Guide    string `json:"guide"`           // id of the source
	ID       string `json:"id"`              // of the channel in it
	Channel  string `json:"channel"`         // what the guide calls it
	Why      string `json:"why"`             // "call", "name", "shows", "chosen"
	Compared int    `json:"compared"`        // programs of the provider's own listings it was held against
	Agree    int    `json:"agree"`           // the percent of them with the same titles
	Shift    int64  `json:"shift,omitempty"` // seconds the channel runs behind the guide's
	Until    int64  `json:"until,omitempty"` // where its listings are over
}

// GuideOption is something a channel could follow: GET /api/channels/{key}/guide?q= (adults).
type GuideOption struct {
	Guide   string `json:"guide"`
	From    string `json:"from"` // the guide's name
	ID      string `json:"id"`
	Channel string `json:"channel"`
	Likely  bool   `json:"likely,omitempty"` // the name fits
}

// GuideChoice is PUT /api/channels/{key}/guide (adults): what the channel follows from now
// on, or nothing when both are empty. DELETE goes back to finding it by itself.
type GuideChoice struct {
	Guide string `json:"guide"`
	ID    string `json:"id"`
	Auto  bool   `json:"auto,omitempty"` // in a ChannelChange: find it by itself again
}

// Events is GET /api/events?when=now|today|week|undated&sport=&q=.
type Events struct {
	Sports []Facet     `json:"sports"`
	Counts EventCounts `json:"counts"`
	Events []EventCard `json:"events"`
}

type EventCounts struct {
	Now     int `json:"now"`
	Today   int `json:"today"`
	Week    int `json:"week"`
	Undated int `json:"undated"`
}

type EventCard struct {
	model.Event `tstype:",extends"`
	State       string `json:"state"` // "live", "soon", "later", "over", "undated"
	Begins      int64  `json:"begins"`
	Ends        int64  `json:"ends"`
	Follow      bool   `json:"follow,omitempty"` // a side is followed
	Reminder    bool   `json:"reminder,omitempty"`
	Record      bool   `json:"record,omitempty"`
	// RecordState is what became of that recording: "scheduled", "recording", "waiting" (not being recorded yet) or "conflict" (it lost
	// its time to another one). A screen marks the game with it: Record alone is also true of one that will not be recorded.
	RecordState string `json:"recordState,omitempty"`
	Lock        string `json:"lock,omitempty"` // LockOpen: it is on locked channels alone, and open here now
}

// ---- library ----

// Browse is GET /api/browse/{films|shows}?sort&genre&decade&rating&lang&uhd&hdr&surround&subs&unseen&house&collection&q&offset&limit.
// Without lang it is what the person understands; "any" is every language. The
// counts of a filter ignore that filter, so they say what choosing it would give.
type Browse struct {
	Total   int     `json:"total"`
	Offset  int     `json:"offset"`
	Cards   []Card  `json:"cards"`
	Genres  []Facet `json:"genres,omitempty"` // only when offset is 0
	Decades []Facet `json:"decades,omitempty"`
	Langs   []Facet `json:"langs,omitempty"`
	Jumps   []Jump  `json:"jumps,omitempty"` // offset 0, sorted by title or year
	// With uhd, hdr, surround or subs, offset 0: the other filters leave Of titles, and what is
	// in the file is known for Known of them. More are looked at every day.
	Of    int `json:"of,omitempty"`
	Known int `json:"known,omitempty"`
	// Held is how many the person's Follow leaves out of this answer; offset 0. lang=any has them.
	Held int `json:"held,omitempty"`
}

// Jump is where a letter ("#", "A") or a year starts in a sorted list.
type Jump struct {
	Name string `json:"name"`
	At   int    `json:"at"`
}

type Facet struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// TitlePage is GET /api/titles/{key}. Details that need the engine arrive in a
// second response when Pending is true (an SSE "title" event says when).
type TitlePage struct {
	Card    Card        `json:"card"`
	Title   model.Title `json:"title"`
	Trailer string      `json:"trailer,omitempty"`
	Resume  *Card       `json:"resume,omitempty"` // the film, or the episode to play next
	Before  *Progress   `json:"before,omitempty"` // where they were in Resume before their place was moved a long way
	Seasons []Season    `json:"seasons,omitempty"`
	Copies  []CopyLine  `json:"copies"`
	More    []Row       `json:"more,omitempty"` // same cast, same collection, similar
	OnTV    []Card      `json:"onTv,omitempty"` // upcoming airings in the guide
	Pending bool        `json:"pending,omitempty"`
	// Looking: the facts of some copies are being asked for; a "title" event says when there are more.
	Looking bool `json:"looking,omitempty"`
	// Line is the copy that will play in a few plain words; for a show what most episodes have. For a movie
	// whose first version is of another length, and plays as it is, the sentence about that.
	Line string `json:"line,omitempty"`
	// Speech is said when it was not made in a language of theirs: "Korean with English subtitles",
	// "Japanese, dubbed in English", "Turkish. No English sound or subtitles in it", "Thai. Nobody says whether it has English sound or subtitles".
	Speech string `json:"speech,omitempty"`
	// Note is said when a better picture is there that this screen cannot show as it is.
	Note  *CopyNote         `json:"note,omitempty"`
	Fetch *model.FilmStatus `json:"fetch,omitempty"`
}

// TasteChoice is PUT /api/taste/{key}: what somebody says about a film or a show. "more" of it, or
// "less": it leaves their shelves, and so does some of what is like it.
type TasteChoice struct {
	Verdict string `json:"verdict"`
}

// Taste is GET /api/taste: what the picks on Home go by.
type Taste struct {
	More []Card `json:"more"` // what they said "more" about, newest first
	Less []Card `json:"less"`
	// Genres they watch most, best first, at most eight.
	Genres []Facet `json:"genres"`
	// From is how much there is to go by: films and shows watched, saved or judged.
	From int `json:"from"`
	// Offer are well-known titles of many kinds, to say "more" about when there is little to go by.
	Offer []Card `json:"offer"`
	// AllGenres are the ones that can be left out: Prefs.Without.
	AllGenres []Facet `json:"allGenres"`
}

// CopyNote offers another copy.
type CopyNote struct {
	Say    string         `json:"say"`
	Source model.SourceID `json:"source"`
}

// CopyChoice is PUT /api/titles/{key}/copy: play this one from now on, for this person.
type CopyChoice struct {
	Source model.SourceID `json:"source"`
}

type Season struct {
	Number   int           `json:"number"`
	Line     string        `json:"line,omitempty"` // what its episodes have, when they are alike
	Name     string        `json:"name"`
	Episodes []EpisodeLine `json:"episodes"`
}

type EpisodeLine struct {
	model.Episode `tstype:",extends"`
	Progress      *Progress `json:"progress,omitempty"`
	Seen          bool      `json:"seen"`
	InHouse       bool      `json:"inHouse,omitempty"`
	Line          string    `json:"line,omitempty"` // what this one has, when it differs from the rest of the season
}

// CopyLine is a copy as the picker shows it. All of it but RawName is worded by the server.
type CopyLine struct {
	Source  model.SourceID `json:"source"`
	Label   string         `json:"label"`          // "English, Multi-sub"
	Spec    string         `json:"spec,omitempty"` // "4K HDR", "1080p60": known, never a label
	RawName string         `json:"rawName"`
	Best    bool           `json:"best,omitempty"` // the one that plays
	InHouse bool           `json:"inHouse,omitempty"`

	// Films and episodes only.
	Lang     string       `json:"lang,omitempty"`     // what is spoken, as far as anybody knows
	Labelled string       `json:"labelled,omitempty"` // "Labeled English", when that is not what is spoken
	Facts    *model.Facts `json:"facts,omitempty"`    // absent: nobody has looked yet
	Line     string       `json:"line,omitempty"`     // "4K HDR, 5.1, English subtitles"
	Picture  string       `json:"picture,omitempty"`
	Sound    string       `json:"sound,omitempty"`
	Words    string       `json:"words,omitempty"` // subtitles
	Size     string       `json:"size,omitempty"`
	Way      string       `json:"way,omitempty"`    // on this screen: "as-is", "changed" (the picture is converted), "no"
	Here     string       `json:"here,omitempty"`   // the same in words: "This screen gets 1080p without HDR"
	Why      string       `json:"why,omitempty"`    // why it is the one that plays
	Slow     bool         `json:"slow,omitempty"`   // the provider has not been fast enough for it lately
	Picked   bool         `json:"picked,omitempty"` // this person chose it
	// Theater: a camera in a movie theater made it. A screen says so beside it, and Label says it in words.
	Theater bool `json:"theater,omitempty"`
	// Odd: it runs longer or shorter than the movie does, or than another version and nobody can say which is
	// right. Here begins with the sentence about it. One that is far off is never Best unless it was picked.
	Odd bool `json:"odd,omitempty"`
}

// ---- search ----

// Results is GET /api/search?q=&all=. Top is the single best answer; Enter plays or opens it.
type Results struct {
	Query  string        `json:"query"`
	Top    *Card         `json:"top,omitempty"`
	Groups []ResultGroup `json:"groups"`
	Took   int64         `json:"tookUs"`           // microseconds, for the nerd panel
	Fixed  string        `json:"fixed,omitempty"`  // "did you mean" applied
	Hidden int           `json:"hidden,omitempty"` // matches left out by language or lineup
}

type ResultGroup struct {
	// "past" are programs that have been on and can still be played, from the archive or a recording.
	ID    string `json:"id"` // "channels", "on-now", "past", "upcoming", "events", "films", "shows", "people"
	Title string `json:"title"`
	Cards []Card `json:"cards"`
	Total int    `json:"total"`
}

// ---- what a screen wrote down ----

// ScreenLogRequest is POST /api/screens/{id}/logs: the app on a screen leaves its log with the house,
// its own only. Text is 256 KB at most (the end of it is kept), About a line. Addresses, logins and
// tokens are taken out before it is stored, and it goes nowhere from the server.
type ScreenLogRequest struct {
	About string `json:"about,omitempty"`
	Text  string `json:"text"`
}

// ScreenLog is one in GET /api/logs (a grown-up). GET /api/logs/{id} is its text.
type ScreenLog struct {
	ID     int64  `json:"id"`
	Screen string `json:"screen"` // its id
	Name   string `json:"name"`   // what it was called
	At     int64  `json:"at"`
	About  string `json:"about,omitempty"`
	Size   int    `json:"size"` // bytes
}

// ---- people's things ----

// SeenRequest is PUT /api/seen: many marks in one go, such as every episode up to
// this one. Keys are those of PUT /api/seen/{key}.
type SeenRequest struct {
	Keys []string `json:"keys"`
	Seen bool     `json:"seen"`
}

// Undoable is what a press that can be taken back answers when it is asked with ?undo=1: PUT and DELETE /api/seen, PUT
// and DELETE on a favorite, a watchlist entry or a verdict, PUT on something hidden or a reminder, and DELETE on a
// followed team. POST /api/undo/{undo} gives back what was there. A PUT that changed nothing, because it was there
// already, answers with an empty Undo: there is nothing to offer. Without ?undo=1 they answer 204.
type Undoable struct {
	Undo string `json:"undo"`
}

// Library is GET /api/library. A card in Shows is a show somebody is in the middle of: Sub names the episode to watch next
// ("S2 E5, The Long Night"), Play plays it, and Progress is there when it has been started.
type Library struct {
	Continue  []Card `json:"continue"`
	Watchlist []Card `json:"watchlist"` // films and shows
	// Programs are the programs on their list, the last saved first.
	Programs   []SavedProgram `json:"programs"`
	Favorites  []Card         `json:"favorites"` // channels, in the person's order
	Shows      []Card         `json:"shows"`     // shows in progress
	Lists      []Scope        `json:"lists"`     // channel lists
	Teams      []Team         `json:"teams"`
	Recordings []Recording    `json:"recordings"`
	InHouse    []Card         `json:"inHouse"`
}

// SavedProgram is a program on somebody's list: PUT and DELETE /api/watchlist/{channel}@{start}.
type SavedProgram struct {
	Key     string `json:"key"` // channel@start, for DELETE
	Channel string `json:"channel"`
	Start   int64  `json:"start"`
	Stop    int64  `json:"stop"`
	// Card is of kind "program", or "recording" when a recording is what plays it. Card.play is what plays now: the channel when it is on, a recording, or
	// the archive from its start; left out while there is nothing to play.
	Card Card `json:"card"`
	// State is "coming", "on", "recorded", "archive" or "gone" (nothing in the house or the archive can
	// play it). An app treats a word it does not know as "gone".
	State string `json:"state"`
	Until int64  `json:"until,omitempty"` // "archive": the provider has it until then
	Goes  string `json:"goes,omitempty"`  // "gone": when it leaves the list by itself
}

// WatchlistEmptied answers DELETE /api/watchlist?kind= and POST /api/watchlist/restore?kind=: how
// many left the list, or came back. kind is "films", "shows", "programs" or "all".
type WatchlistEmptied struct {
	Count int `json:"count"`
}

// WatchlistRemove is POST /api/watchlist/remove: exactly these leave the Watchlist page, each named for what it is. A
// saved program and a reminder of one broadcast have the same key and are two things.
type WatchlistRemove struct {
	Titles    []string `json:"titles,omitempty"`    // movies and shows, by Card.Key
	Programs  []string `json:"programs,omitempty"`  // saved programs, by SavedProgram.Key
	Reminders []string `json:"reminders,omitempty"` // by Reminder.Key
}

// WatchlistRemoved says how many of each went: what was not there is not counted. POST /api/undo/{undo} brings back what
// this removal took and nothing else, and leaves what has been saved again since; empty when nothing went.
type WatchlistRemoved struct {
	Titles    int    `json:"titles"`
	Programs  int    `json:"programs"`
	Reminders int    `json:"reminders"`
	Undo      string `json:"undo"`
}

type Team struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Next *Card  `json:"next,omitempty"`
}

// History is GET /api/history?before=&playable=. playable=1 leaves out what can no longer be played,
// playable=0 does not; left out it goes by Prefs.historyPlayable. A page stays full either way.
type History struct {
	Items []HistoryItem `json:"items"`
	More  bool          `json:"more"`
}

type HistoryItem struct {
	ID    int64   `json:"id"`
	At    int64   `json:"at"`
	Secs  float64 `json:"secs"` // time watched
	Card  Card    `json:"card"`
	Where string  `json:"where,omitempty"`
	// Then is the program that was on when a channel was watched, and Replay what plays it again: the
	// archive from its start, or a recording. Both are left out when that is not to be had.
	Then   string  `json:"then,omitempty"`
	Replay *Target `json:"replay,omitempty"`
}

// Recording is one kept or scheduled recording.
type Recording struct {
	ID      int64  `json:"id"`
	Card    Card   `json:"card"`
	Channel string `json:"channel"`               // its key
	Name    string `json:"channelName,omitempty"` // and what it is called
	Start   int64  `json:"start"`
	Stop    int64  `json:"stop"`
	State   string `json:"state"`          // "scheduled", "recording", "waiting", "done", "partial", "missed"
	Note    string `json:"note,omitempty"` // why it is partial or missed; what it is waiting for
	Bytes   int64  `json:"bytes,omitempty"`
	Clash   string `json:"clash,omitempty"`
	Must    bool   `json:"must,omitempty"`   // wins over whoever is watching here
	Series  int64  `json:"series,omitempty"` // the rule that scheduled it
	// Event is the game it was asked for (EventCard.Key). One without a start time is known as recorded by this alone.
	Event string `json:"event,omitempty"`
	Code  string `json:"code,omitempty"`  // "S4 E66", when the guide numbers episodes
	Aired string `json:"aired,omitempty"` // first shown, YYYY-MM-DD, when the guide says so
	About string `json:"about,omitempty"` // what the guide said about it
	Keep  bool   `json:"keep,omitempty"`  // stays, however long its series keeps episodes
	Goes  string `json:"goes,omitempty"`  // when it goes by itself: "Deletes on January 9"
	// GoAfter is the choice of a single recording: how many days it stays, 0 as the house has it
	// (House.recordDays), -1 until somebody deletes it.
	GoAfter int    `json:"goAfter,omitempty"`
	Plan    string `json:"plan,omitempty"` // what happens when the line is in use at that hour
	// Later: another recording wants that hour too, and this one is saved from catch-up afterwards, so Plan says of an
	// overlap that costs nothing.
	Later bool `json:"later,omitempty"`
	// Since is from when a running recording has a picture; left out while it is still
	// waiting for the first one.
	Since int64 `json:"since,omitempty"`
	// Secs is how much there is, of one that is partial and in the answer to POST /api/recordings/{id}/stop.
	Secs int64 `json:"secs,omitempty"`
	// PadStart and PadStop are the minutes it begins early and runs over, of one that is still to come or running.
	PadStart int `json:"padStart,omitempty"`
	PadStop  int `json:"padStop,omitempty"`
	// Say is what will really happen, in a sentence, in the answer to whoever has just asked for this recording or changed it
	// (POST and PUT /api/recordings, POST /api/series/{id}/record). Show it instead of a sentence of the app's own: "will be
	// recorded" is not true of one that something else has the time of. Warn: it is not simply what was asked for.
	Say  string `json:"say,omitempty"`
	Warn bool   `json:"warn,omitempty"`
	// Had: it was there before this was asked, so there is nothing of it to undo.
	Had bool `json:"had,omitempty"`
	// ClashTimed, PlanTimed, NoteTimed and SayTimed are Clash, Plan, Note and Say with each time of day left as the moment
	// ("Times in sentences", docs/API.md). Left out where the sentence names no time.
	ClashTimed string `json:"clashTimed,omitempty"`
	PlanTimed  string `json:"planTimed,omitempty"`
	NoteTimed  string `json:"noteTimed,omitempty"`
	SayTimed   string `json:"sayTimed,omitempty"`

	// OfProgram: it was asked for as the program the guide had then, so a recording of that name which ends with the
	// program is that program's also where it began late. Hours somebody chose are not, whatever they are called.
	OfProgram bool `json:"ofProgram,omitempty"`

	// Stamp is what a person can change of it, in short: its hours, padding, priority, protection, time to go and series. A
	// DELETE that carries it is refused once one of them differs; what only time changes is not in it.
	Stamp string `json:"stamp,omitempty"`

	// Until is when a running one ends, its extra minutes included. They give way where another recording needs the
	// provider connection, so it is not always Stop and PadStop added up.
	Until int64 `json:"until,omitempty"`
	// Part is what the channel shows now, where a running one keeps only a part of it.
	Part string `json:"part,omitempty"`
}

// KeepRequest is PUT /api/recordings/{id}/keep (adults).
type KeepRequest struct {
	Keep bool `json:"keep"`
}

// GoesRequest is PUT /api/recordings/{id}/goes (adults): after how many days a single recording goes by
// itself; 0 as the house has it, -1 never. The days count from the end of it, or from this choice when
// that is later.
type GoesRequest struct {
	Days int `json:"days"`
}

// SeriesRule says which showings of a show are recorded: POST /api/series and PUT /api/series/{id} (adults), and
// POST /api/series/try, which tells what it would do. The show does not have to be in the guide.
type SeriesRule struct {
	Channel string `json:"channel"`
	// Title is matched the way people mean it: case, punctuation, a leading "The", a year and "with" somebody do not
	// matter. "The Daily Show: Ears Edition" is another show.
	Title string `json:"title"`
	// Nights are days of the week, 0 for Sunday; none for every night. An evening ends at five in the morning.
	Nights []int `json:"nights,omitempty"`
	// At is about when, "23:00" in the household's time: an hour before to an hour and a half after. Empty: at any hour.
	At string `json:"at,omitempty"`
	// Minutes makes it a rule by the clock: on those nights from At on for this long, whatever the guide has there.
	// Title is only what the recordings are called then, and Every, Names and Either say nothing.
	Minutes int  `json:"minutes,omitempty"`
	Every   bool `json:"every,omitempty"` // repeats too, as long as they are not here already
	// Names are who or what the guide has to name: a host, a team, a word. Any of them will do.
	Names  []string `json:"names,omitempty"`
	Either bool     `json:"either,omitempty"` // the right night or the right name is enough; otherwise it takes both
	// Minutes to begin early and to go on after the end. Left out, or HouseholdPad: what the household set, and at least 10
	// after the end from 10 at night on, when programs run over.
	PadStart *int `json:"padStart,omitempty"`
	PadStop  *int `json:"padStop,omitempty"`
	Must     bool `json:"must,omitempty"` // wins over whoever is watching here, never over another app
	// Keep is "" for all of them, "last" for the newest KeepN, or "watched" for each until KeepN days after everybody
	// who follows the series has seen it. What somebody is in the middle of and what is marked to keep stays.
	Keep  string `json:"keep,omitempty"`
	KeepN int    `json:"keepN,omitempty"`
}

// SeriesShowing is one showing as a rule sees it.
type SeriesShowing struct {
	Start int64  `json:"start"`
	Stop  int64  `json:"stop"`
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	Code  string `json:"code,omitempty"`
	Why   string `json:"why,omitempty"`  // why it is left out: "A repeat from December 7"
	Note  string `json:"note,omitempty"` // when it is recorded although the guide does not list it
	// WhyTimed is Why with its times of day as moments, when it names one.
	WhyTimed string `json:"whyTimed,omitempty"`
}

// SeriesTry is what a rule would do.
type SeriesTry struct {
	Rule    SeriesRule      `json:"rule"` // with what was left out filled in
	Say     string          `json:"say"`  // the rule in a sentence
	Coming  []SeriesShowing `json:"coming"`
	LeftOut []SeriesShowing `json:"leftOut"`
	Wait    string          `json:"wait,omitempty"` // when nothing is coming: "Nothing on the schedule yet. The guide reaches Saturday."
	// WaitTimed is Wait with its time of day as the moment, when it names one.
	WaitTimed string `json:"waitTimed,omitempty"`
	Archive   bool   `json:"archive,omitempty"` // what the line has no room for can be fetched later
	Exists    int64  `json:"exists,omitempty"`  // the series that records this show already
}

// SeriesRecord is POST /api/series/{id}/record (adults): a showing that the series leaves out is recorded all the same.
type SeriesRecord struct {
	Start int64 `json:"start"`
}

// SeriesFind is GET /api/series/find?q=: shows by that name in the guide, and what was typed taken apart.
type SeriesFind struct {
	Title string       `json:"title"`
	Names []string     `json:"names,omitempty"` // "Daily Show with John Stewart" names John Stewart
	Shows []SeriesShow `json:"shows"`
}

// SeriesShow is a show on a channel, and when it is usually on there.
type SeriesShow struct {
	Title   string `json:"title"`
	Channel Card   `json:"channel"`
	At      string `json:"at,omitempty"`
	Next    int64  `json:"next,omitempty"`
	Series  int64  `json:"series,omitempty"` // the series that records it already
}

// Series is a standing wish: the episodes of a show on a channel. GET /api/series lists them; DELETE /api/series/{id}
// (adults) ends one, keeps what was recorded and drops what was only scheduled.
type Series struct {
	ID      int64      `json:"id"`
	Title   string     `json:"title"`
	Channel string     `json:"channel"`     // its key
	Name    string     `json:"channelName"` // and what it is called
	Card    Card       `json:"card"`        // the channel
	Must    bool       `json:"must,omitempty"`
	Kept    int        `json:"kept"`           // recordings made so far
	Next    *Recording `json:"next,omitempty"` // the next one on the schedule

	Rule    SeriesRule      `json:"rule"`
	Say     string          `json:"say"`               // the rule in a sentence
	Coming  []Recording     `json:"coming"`            // running, waiting and on the schedule, soonest first
	LeftOut []SeriesShowing `json:"leftOut"`           // showings it will not record, and why
	Wait    string          `json:"wait,omitempty"`    // when nothing is coming
	Archive bool            `json:"archive,omitempty"` // what the line has no room for is fetched later
	Bytes   int64           `json:"bytes,omitempty"`   // on the disk
	// Warn is in the answer to POST and PUT /api/series when something of what the rule will record has no room: which, and
	// why, in sentences to show after Say.
	Warn string `json:"warn,omitempty"`
	// WarnTimed and WaitTimed are Warn and Wait with each time of day, and the day it falls on, as the moment.
	WarnTimed string `json:"warnTimed,omitempty"`
	WaitTimed string `json:"waitTimed,omitempty"`
	// Stamp is the rule in short, for the DELETE (as Recording.Stamp).
	Stamp string `json:"stamp,omitempty"`
}

// HouseholdPad, sent as padStart or padStop, is "Default": the household's minutes, as they are now. 0 is no extra
// minutes, and what is left out means what it always did.
const HouseholdPad = -1

type RecordRequest struct {
	Channel string `json:"channel"`
	Start   int64  `json:"start"` // 0: what the screen shows now, with what is here of its program
	Stop    int64  `json:"stop"`  // 0, without a start: in two hours, or when somebody stops it
	Title   string `json:"title"`
	// PadStart and PadStop are the minutes it starts early and ends late. Left out: what the household set, and in a PUT
	// what the recording has. HouseholdPad: what the household set, also in a PUT.
	PadStart *int   `json:"padStart,omitempty"`
	PadStop  *int   `json:"padStop,omitempty"`
	FromReel bool   `json:"fromReel"` // keep what is already on the reel
	Event    string `json:"event,omitempty"`
	Must     bool   `json:"must,omitempty"`   // wins over whoever is watching here, never over another app
	Series   bool   `json:"series,omitempty"` // every new episode of this title on this channel
}

// KeyOrder is PUT /api/favorites: keys in the order the person wants them.
type KeyOrder struct {
	Keys []string `json:"keys"`
}

// ListRequest is POST /api/lists and PUT /api/lists/{id}.
type ListRequest struct {
	Name string   `json:"name"`
	Keys []string `json:"keys"`
}

// Reminder is one entry of GET /api/reminders, soonest first. The key of a program is
// "<channel key>@<start>", the key of a game is the event's.
type Reminder struct {
	Key     string `json:"key"`
	Channel string `json:"channel"`
	Start   int64  `json:"start"`
	Title   string `json:"title"`
	Before  int    `json:"before"` // minutes of warning
}

// ReminderRequest is PUT /api/reminders/{key}. For a game the channel may be the event itself.
type ReminderRequest struct {
	Channel string `json:"channel"` // what to watch when it starts: a channel's key, or an event's
	Start   int64  `json:"start"`
	Title   string `json:"title"`
	Before  int    `json:"before"` // minutes of warning
	// IfNone is for an Undo that puts a canceled reminder back: only where there is none for this key by now, and the one
	// that is there stays as it is.
	IfNone bool `json:"ifNone,omitempty"`
}

// ---- playing ----

// Caps is what this screen can decode, probed once per browser build.
type Caps struct {
	NativeHLS bool `json:"nativeHls"`
	MSE       bool `json:"mse"`
	HEVC      bool `json:"hevc"`
	HEVC10    bool `json:"hevc10"`
	AV1       bool `json:"av1"`
	AC3       bool `json:"ac3"`
	EAC3      bool `json:"eac3"`
	HDR       bool `json:"hdr"`                // it shows HDR, right now
	MaxHeight int  `json:"maxHeight"`          // lines beyond which it shows no more
	MapsHDR   bool `json:"mapsHdr,omitempty"`  // it has no HDR, but fits HDR pictures to itself
	DV        bool `json:"dv,omitempty"`       // Dolby Vision
	Channels  int  `json:"channels,omitempty"` // of sound that come out of it; absent means two
	Tallest   int  `json:"tallest,omitempty"`  // the most lines it decodes smoothly, when that is more than it shows

	// What a player that opens files by itself says it does, an app on a TV and never a browser:
	// with `mkv` a film comes as the file it is, when nothing asks for a conversion.
	MKV      bool     `json:"mkv,omitempty"`      // it plays a film from the file's own byte ranges: Matroska, MP4, AVI, MPEG-TS
	DTS      bool     `json:"dts,omitempty"`      // it takes DTS sound, to decode or to hand to a receiver
	TrueHD   bool     `json:"truehd,omitempty"`   // and Dolby TrueHD
	Pictures bool     `json:"pictures,omitempty"` // it shows subtitles stored as pictures: PGS, VobSub, DVB
	Codecs   []string `json:"codecs,omitempty"`   // pictures it decodes besides H.264, HEVC and AV1: "mpeg2", "vc1", "vp9", "mpeg4", "divx"

	// TS: it takes a channel as the transport stream that came, with every sound track and all subtitles, and picks among
	// them by itself. The next ones say what it can do with the picture and the sound in there; what it lacks is
	// converted, and the rest stays.
	TS         bool `json:"ts,omitempty"`
	Interlaced bool `json:"interlaced,omitempty"` // it makes a smooth picture of interlaced video by itself
	AVC10      bool `json:"avc10,omitempty"`      // H.264 with 10 bits
	MP2        bool `json:"mp2,omitempty"`        // the sound format
}

// DefaultStillHours is when "Still watching?" is asked unless somebody chose otherwise, and
// MaxStillHours the longest that can be chosen.
const (
	DefaultStillHours = 4
	MaxStillHours     = 8
)

type PlayRequest struct {
	Target   Target `json:"target"`
	Caps     Caps   `json:"caps"`
	Quality  string `json:"quality"`            // "auto", "original", "720", "480", "audio"
	Choice   string `json:"choice,omitempty"`   // a ConflictOption id
	Conflict string `json:"conflict,omitempty"` // Conflict.ID the choice answers; stale ones are asked again
	Replace  string `json:"replace,omitempty"`  // this screen's current session
	Safe     bool   `json:"safe,omitempty"`     // the last attempt could not be decoded here: convert
	// Again says that nobody pressed anything: the screen lost its session, its page was
	// loaded again, the next episode began after the countdown, or it was started or woke up and goes on
	// with what was on before. It counts from when somebody last did something about a place on this
	// screen, Ago seconds ago (ARCHITECTURE.md, "Whose place it is"). A screen that always comes first takes
	// the line from nobody like that: while somebody has it the answer is the Conflict, to be shown.
	// Choosing one of its options, or playing anything else, is a press again and goes without this.
	Again bool    `json:"again,omitempty"`
	Ago   float64 `json:"ago,omitempty"`
	// Last is the last beat of Replace. It is taken in before anything else, so the place
	// is saved whatever becomes of this request.
	Last *Beat `json:"last,omitempty"`
	// Still is this screen's own choice of when to ask "Still watching?", in hours, 0 never; it
	// is sent with every play. Absent: the person's (Prefs.StillHours).
	Still *int `json:"still,omitempty"`
	// StillMinutes is the same in minutes, 15 or 30, and counts before Still.
	StillMinutes *int `json:"stillMinutes,omitempty"`
	// Beside says that this picture stands next to another one of the same screen: the id of one of
	// its sessions. Neither ends the other; Replace still ends the one it names. At most four, and at
	// most one of them may cause anything to come in: what would need the line besides is refused
	// (422 "needs_line", "pictures_full", "cannot_convert_both"), never with a sheet, and takes nothing
	// from anybody (docs/LINE.md, "A second picture"). A picture that is one of several sends it with
	// every play.
	Beside string `json:"beside,omitempty"`
	// Front says that of several pictures this is the one the screen is on, whatever it stands beside or
	// takes the place of: it gets the line, and the sheets about it, as a picture that is alone does, and the
	// others stand beside it from then on. Without it, what takes the place of a second picture is one.
	Front bool `json:"front,omitempty"`
	// Private: nothing of it is written down, and others do not read what it is (docs/LINE.md,
	// "Watching privately"). A kid can't. A screen may also be private until that is turned off
	// (PUT /api/private).
	Private bool `json:"private,omitempty"`
	// External asks for an address that another app on the same box opens, such as VLC: complete,
	// good without a cookie, and alive only while it is fetched from (docs/API.md, "Another app plays it").
	// Such a session sends no beats.
	External bool `json:"external,omitempty"`
	// Ask is a name the screen makes up for this request. Whoever stops waiting may have crossed with the
	// answer and never learns the session's id: DELETE /api/play/{ask} ends what was opened for it.
	Ask string `json:"ask,omitempty"`
}

// Session is 200 from POST /api/play.
type Session struct {
	ID       string    `json:"id"`
	Key      string    `json:"key"`
	Kind     string    `json:"kind"` // channel, event, film, episode, recording, catchup
	Mode     string    `json:"mode"` // "hls", "file"
	URL      string    `json:"url"`
	Card     Card      `json:"card"`
	Start    float64   `json:"start"` // where to begin, seconds; for live, seconds behind the edge
	Duration float64   `json:"duration,omitempty"`
	Live     *LiveInfo `json:"live,omitempty"`
	// Audio of a channel or recording are all sound tracks that came. A screen without Caps.TS gets the one with
	// default alone.
	Audio   []model.Track `json:"audio,omitempty"`
	Text    []TextTrack   `json:"text,omitempty"`
	Quality model.Quality `json:"quality"`
	// Rate is how many different pictures a second reach this screen, of a channel or a recording: 59.94 for 1080i at 29.97, whoever
	// weaves its fields. It is what a display should be switched to. Quality.fps is what the sender counts.
	Rate     float64        `json:"rate,omitempty"`
	Path     string         `json:"path"` // "as is", "repackaged", "converted (GPU)", for the nerd panel
	Variants []CopyLine     `json:"variants,omitempty"`
	Prev     *Card          `json:"prev,omitempty"`
	Next     *Card          `json:"next,omitempty"`
	With     []model.Viewer `json:"with,omitempty"`
	Joined   bool           `json:"joined,omitempty"` // already on; the line was not needed
	// Credits is from when to offer what comes next, in the units of Beat.Pos: the next
	// episode, or for catch-up the program that followed. By then this one counts as
	// watched. Left out: offer it when this one has ended.
	Credits float64 `json:"credits,omitempty"`
	// NextNote says what is missing between this one and Next: "Episode 2 is not in the
	// library. Episode 3 is next." The app says it and waits to be told.
	NextNote string `json:"nextNote,omitempty"`
	// Before is where this person was in it before their place was moved a long way, or
	// where their place is when this begins far from it: offer a way back.
	Before  *Progress     `json:"before,omitempty"`
	Choice  *TracksChoice `json:"choice,omitempty"` // what this person picked last for this show, film or channel
	Actions []Action      `json:"actions,omitempty"`
	// Source is the variant or copy that is really playing; one of Variants.
	Source model.SourceID `json:"source,omitempty"`
	// Line is what plays: "4K HDR, 5.1, English subtitles", or for a channel "1080p60, 5.1". Here is
	// what was changed for this screen, empty when nothing was: "This screen gets 1080p without HDR",
	// "Stereo, made from 5.1".
	Line     string          `json:"line,omitempty"`
	Here     string          `json:"here,omitempty"`
	Chapters []model.Chapter `json:"chapters,omitempty"`
	Private  bool            `json:"private,omitempty"`  // nothing of it is written down
	External bool            `json:"external,omitempty"` // url is for another app; no beats
}

// TracksChoice is the sound and the subtitles somebody picked: languages as in
// model.Track.Lang. Text is "off" when they turned subtitles off; empty means no
// choice was made.
type TracksChoice struct {
	Audio string `json:"audio,omitempty"`
	Text  string `json:"text,omitempty"`
}

type TextTrack struct {
	model.Track `tstype:",extends"`
	URL         string `json:"url,omitempty"` // WebVTT when not carried in the playlist
	// House is set for subtitles the house keeps beside the title (GET /api/titles/{key}/subtitles):
	// its number there. Their ids start at a million.
	House int64 `json:"house,omitempty"`
}

// LiveInfo anchors the player's clock to the wall clock.
type LiveInfo struct {
	WindowStart int64 `json:"windowStart"` // earliest moment that can be played
	Edge        int64 `json:"edge"`
	// Ends is set when something from the past is replayed: where it is over. What lies
	// between Edge and this is still coming in; ask for it with seek, or wait.
	Ends     int64           `json:"ends,omitempty"`
	Programs []model.Program `json:"programs"`
	Catchup  int             `json:"catchup,omitempty"`
	// Now is set while something comes from the provider's archive that is still on. Edge is then how far the archive has
	// been brought in, which is always a minute or two behind, and this is the present: how late somebody is counts from
	// here. The newest picture is not in this session. For that, play the channel without a start.
	Now int64 `json:"now,omitempty"`
	// Comes replaces the fields of the same names in the Session: what comes in is known once it does,
	// and a channel changes under way, as from a program in 5.1 to commercials in stereo.
	Comes *Comes `json:"comes,omitempty"`
	// Before and After are what comes next to a stretch of the past (and before what the reel of a
	// live channel holds): what to ask for to go on, across programs, up to where live is.
	Before *Onward `json:"before,omitempty"`
	After  *Onward `json:"after,omitempty"`
	// Room is said once to a screen, in one answer, when the disk is so full that live TV can't be wound
	// back as far as usual. In words.
	Room string `json:"room,omitempty"`
}

// Onward is where a picture goes on when it reaches an end of what it has: POST /api/play with
// Target, with "beside" set to the session that is on to have it ready before that one is over, then
// DELETE that one.
type Onward struct {
	Target Target `json:"target"`
	At     int64  `json:"at"`             // the moment to go on at, unix seconds
	Live   bool   `json:"live,omitempty"` // what comes next is the channel as it is now
}

// Comes is what a channel sends and what this screen gets of it.
type Comes struct {
	Quality model.Quality `json:"quality"`
	Rate    float64       `json:"rate,omitempty"`
	Path    string        `json:"path"`
	Line    string        `json:"line,omitempty"`
	Here    string        `json:"here,omitempty"`
	Audio   []model.Track `json:"audio,omitempty"`
	// Text are subtitles and captions as the sender names them: kind "image" for pictures (dvbsub), "text" for teletext and
	// for captions inside the picture (cea608, cea708). None has a url; who takes the stream finds them in it.
	Text []TextTrack `json:"text,omitempty"`
}

// Beat is POST /api/play/{id}/beat, every 5 s and on pause, seek and end.
type Beat struct {
	Seq    int     `json:"seq"`    // rises by one per beat; older ones are ignored
	Pos    float64 `json:"pos"`    // film seconds, or unix time for live
	State  string  `json:"state"`  // "playing", "paused", "buffering", "ended"
	Played float64 `json:"played"` // seconds watched since the last beat
	Ahead  float64 `json:"ahead"`  // buffered seconds
	Drops  int     `json:"drops"`
	Touch  bool    `json:"touch,omitempty"` // a key, tap or pointer since the last beat: somebody is there
	// Act is the last thing somebody did about the place on purpose that the server has not
	// answered to yet: "play" (also after a pause), "pause", "seek", or "next" when they took
	// the offer to go on with what comes next. What the screen does by itself is none. Ago is
	// how many seconds ago that was, by the screen's own count.
	Act string  `json:"act,omitempty"`
	Ago float64 `json:"ago,omitempty"`
	// Late is on the last beat of a session, when the screen knows or fears that the ones before
	// it were not heard: how many seconds ago it was taken, more than 0. It counts also when the
	// session is over by now and nobody did anything: a film plays on from a screen's memory
	// while the house is away. Ago then says when somebody last did something about the place on
	// that screen, whether the server has answered to that or not.
	Late float64 `json:"late,omitempty"`
	// Key says what this is about, so that an act still counts when its beat was held up
	// until the session was over.
	Key string `json:"key,omitempty"`
	// Chose is sent once, with the beat after somebody picked a sound or subtitle track.
	// It is remembered for the show, or for the film or channel.
	Chose *TracksChoice `json:"chose,omitempty"`
	// Front says that of several pictures this is the one the screen is on, because somebody has made the
	// small one the large one: from now on the others stand beside it (PlayRequest.Front).
	Front bool `json:"front,omitempty"`
}

// SeekRequest is POST /api/play/{id}/seek.
type SeekRequest struct {
	Start int64  `json:"start"`
	Last  *Beat  `json:"last,omitempty"` // as in PlayRequest
	Ask   string `json:"ask,omitempty"`  // as in PlayRequest
}

// PromptAnswer is POST /api/prompts/{id}.
type PromptAnswer struct {
	Option string `json:"option"`
}

// LineStop is POST /api/line/stop. Holder is Line.Holder as it was shown; when it has
// changed since, nothing is stopped and the answer is 409.
type LineStop struct {
	Holder string `json:"holder"`
}

type BeatReply struct {
	OK    bool              `json:"ok"`
	Live  *LiveInfo         `json:"live,omitempty"`
	Fetch *model.FilmStatus `json:"fetch,omitempty"`
	// Stopped says who or what ended the session, when it did not just time out: the
	// "stopped" event again, for a screen that did not hear it. Such a session is not to be
	// opened again without somebody asking for it.
	Stopped *Stopped `json:"stopped,omitempty"`
	// Sound is the id of the sound track of a channel or recording (Comes.Audio) that is heard at Beat.Pos. It is the main one
	// where the track that was asked for alone (index.m3u8?sound=) is not sent. 0 for films, and while nobody knows.
	Sound int `json:"sound,omitempty"`
}

// Conflict is 409 from POST /api/play. The words are final: the app shows them as they are.
type Conflict struct {
	ID    string `json:"id"`    // names the exact holder this answer is about; "" when it is about a film or the provider and holder says no more than its state
	Title string `json:"title"` // "The living room TV is watching ESPN"
	// TitleTimed is Title with its time of day as the moment, when it names one: "Recording Jeopardy until <moment>".
	TitleTimed string           `json:"titleTimed,omitempty"`
	Body       string           `json:"body"`
	Holder     Line             `json:"holder"`
	Options    []ConflictOption `json:"options"`
	Free       []Card           `json:"free,omitempty"` // playable right now without the line
}

type ConflictOption struct {
	// ID is sent back as PlayRequest.Choice: "join", "switch", "ask", "start-now", "after", "notify",
	// "from-start", "live", "stop-recording", "again", "copy-1" and so on (with a Target: other copies of
	// the same title; "again" is missing when asking again would bring nothing else), "anyway" (with a Target: a version
	// that runs far longer or shorter than the movie; it is kept as the one they picked). When Target is set it replaces the request's target. "ask" keeps the request open until the answer, 20 s at most. "after" and "notify" answer
	// with a Conflict without options that says what will happen.
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Note    string  `json:"note,omitempty"`
	Primary bool    `json:"primary,omitempty"`
	Stops   bool    `json:"stops,omitempty"` // it interrupts someone
	Target  *Target `json:"target,omitempty"`
	// Confirm is on what would end the TV's picture, that of an app that cannot be asked or of a screen that
	// always comes first: the first press only shows these words, "Stop the living room TV now", and the next one does it.
	Confirm string `json:"confirm,omitempty"`
}

// ---- the line ----

// Line is the lamp: GET /api/line and the "line" event.
type Line struct {
	Holder  string         `json:"holder,omitempty"` // id of the current holder, for stop and conflicts
	State   string         `json:"state"`            // "free", "busy", "unknown"
	Use     model.Use      `json:"use,omitempty"`
	Card    *Card          `json:"card,omitempty"`
	Where   string         `json:"where,omitempty"` // "Living room TV"
	Viewers []model.Viewer `json:"viewers,omitempty"`
	Since   int64          `json:"since,omitempty"`
	Until   int64          `json:"until,omitempty"`
	Join    *Target        `json:"join,omitempty"`
	Mine    bool           `json:"mine,omitempty"`
	CanStop bool           `json:"canStop,omitempty"`
	Say     string         `json:"say"` // one sentence
	Next    *Recording     `json:"next,omitempty"`
	Fetch   *FetchLine     `json:"fetch,omitempty"`
	// Watching names everybody on it in words, "Mila and the living room TV", and Stops is what
	// stopping it would do, for who may.
	Watching string `json:"watching,omitempty"`
	Stops    string `json:"stops,omitempty"`
	// Taken is set while the line is kept from the TV that an adult took it from: another app, or a
	// screen here that always comes first.
	Taken *LineTaken `json:"taken,omitempty"`
	// Unnamed is another app's device nobody has named yet, for the first grown-up who sees it.
	Unnamed *Unnamed `json:"unnamed,omitempty"`
	// Recording is the booking being recorded on the line, for whoever may hear of it: every screen calls it by its title,
	// and says it ends at its until.
	Recording *Recording `json:"recording,omitempty"`
}

// LineTaken is the line while it is kept from the TV it was taken from. The words are final.
type LineTaken struct {
	Where   string `json:"where"` // "Living room TV"
	Since   int64  `json:"since"`
	Waiting bool   `json:"waiting,omitempty"` // it has asked in the last moments and was turned away
	Say     string `json:"say"`               // "Living room TV is waiting", else "Taken from the living room TV"
	Note    string `json:"note"`              // what is known about whether it wants the line back
	Back    bool   `json:"back,omitempty"`    // this person may give it back, with POST /api/line/back
}

// LineBack answers POST /api/line/back, whose body is a LineStop.
type LineBack struct {
	Say string `json:"say"`
}

// Unnamed is a device to be named: POST /api/house/device.
type Unnamed struct {
	Addr string `json:"addr"`
	Say  string `json:"say"` // what it is called until then, "The TV"
}

// FetchLine is a film coming into the house.
type FetchLine struct {
	Card Card    `json:"card"`
	Part float64 `json:"part"` // 0 to 1
	ETA  int64   `json:"eta,omitempty"`
}

// Prompt asks this screen something. Answer with POST /api/prompts/{id}. The same
// id again replaces it; a deadline that has passed takes it away.
type Prompt struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// TitleTimed is Title with its time of day as the moment, when it names one.
	TitleTimed string         `json:"titleTimed,omitempty"`
	Body       string         `json:"body,omitempty"`
	Options    []PromptOption `json:"options"`
	Deadline   int64          `json:"deadline"`
	Default    string         `json:"default"` // what happens at the deadline
}

type PromptOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// LabelTimed is Label with its time of day as the moment, when it names one.
	LabelTimed string  `json:"labelTimed,omitempty"`
	Note       string  `json:"note,omitempty"` // what it costs: "Stops the TV"
	Play       *Target `json:"play,omitempty"` // the app plays this when the option is chosen, or is the default at the deadline
}

// ---- server-sent events: GET /api/stream ----
//
// event: hello    data: Hello       (first on every connection; the web app resyncs after a reconnect)
// event: ping     data: {}          (every 20 s; silence for 45 s means the connection is dead)
// event: line     data: Line
// event: screens  data: []Screen    (not sent: each screen may read another list, so it is "changed" with "screens")
// event: stage    data: Stage       (this screen's session)
// event: prompt   data: Prompt
// event: unprompt data: Gone        (answered elsewhere, or no longer needed)
// event: notice   data: Notice
// event: stopped  data: Stopped     (this screen's session was ended)
// event: catalog  data: Catalog
// event: title    data: {"key"}     (details arrived; refetch)
// event: changed  data: Changed     (this profile's things changed on another screen)
// event: command  data: Command     (a phone is driving this screen)

// Hello opens the stream.
type Hello struct {
	Build string `json:"build"`
	Now   int64  `json:"now"`
}

// Gone withdraws a prompt.
type Gone struct {
	ID string `json:"id"`
}

// Stage is a step of a tune, in order: "line", "opening", "bytes", "picture". "failed" ends it.
// The first ones may arrive before POST /api/play has answered.
type Stage struct {
	Session string `json:"session"`
	Stage   string `json:"stage"`
	Ms      int64  `json:"ms"` // since the request
	Say     string `json:"say"`
	// At is the moment an archive is wound on to, unix seconds. Say has it by the clock of the house; a screen that writes
	// its times itself says it as it says all others.
	At int64 `json:"at,omitempty"`
	// Usual is how long the provider usually takes to send the first bytes here, in
	// milliseconds; left out while nothing is known.
	Usual int64 `json:"usual,omitempty"`
	// Trouble is the sheet to show when it failed after the session was handed out.
	Trouble *Conflict `json:"trouble,omitempty"`
}

type Notice struct {
	Say    string  `json:"say"`
	Kind   string  `json:"kind"` // "info", "good", "warn"
	Action *Action `json:"action,omitempty"`
}

type Stopped struct {
	Session string `json:"session"`
	Title   string `json:"title"` // "Kitchen iPad switched to CNN"
	Saved   bool   `json:"saved"` // the place was kept
	Resume  *Card  `json:"resume,omitempty"`
	// Lost: nobody did that. The provider stopped sending it, and a screen may look by itself whether it is back
	// (PlayRequest.again), as long as somebody is there and the line is free.
	Lost bool `json:"lost,omitempty"`
	// Options are what can be done about it, when that is more than resuming: another app, or a screen
	// that always comes first, took the line. Each has its target; its ID is sent as PlayRequest.Choice.
	Options []ConflictOption `json:"options,omitempty"`
}

type Changed struct {
	// "favorites", "progress", "watchlist", "seen", "follows", "reminders", "hidden",
	// "recordings", "prefs", "lists", "history", "profiles", "screens", "guides"; "house": the household's settings; "channels": the
	// house changed something about its channels or groups, so names, numbers, logos, locks and
	// lists are to be read again; "locks": what needs a PIN on this screen; "config":
	// somebody else wrote this screen's settings; "all" after events were missed: refetch
	// whatever is on screen.
	What string `json:"what"`
	Key  string `json:"key,omitempty"`
}

// Command drives another screen: POST /api/screens/{id}/command.
type Command struct {
	Do     string   `json:"do"` // "play", "pause", "toggle", "seek", "stop", "volume", "key"
	Target *Target  `json:"target,omitempty"`
	Value  *float64 `json:"value,omitempty"`
	Key    string   `json:"key,omitempty"`
	From   string   `json:"from,omitempty"`
}

// LineLog is GET /api/line/log (adults): who had the line in the last 30 days, newest
// first. Kids are "Kids" in it, whoever they are.
type LineLog struct {
	Entries []LineEntry `json:"entries"`
	More    int64       `json:"more,omitempty"` // there are older ones: ask with before set to this
}

type LineEntry struct {
	ID    int64  `json:"id"`
	At    int64  `json:"at"`
	Until int64  `json:"until,omitempty"`
	Who   string `json:"who"`
	Where string `json:"where"`
	What  string `json:"what"`
	Why   string `json:"why,omitempty"` // how it ended, when somebody ended it: "Sam switched to CNN", "Living room TV asked for the line"
}

// PasswordChange is POST /api/house/password. SignOut ends the sign-in of every other screen
// and takes the keys of other programs back.
type PasswordChange struct {
	Old     string `json:"old"`
	New     string `json:"new"`
	SignOut bool   `json:"signOut,omitempty"`
}

type PasswordChanged struct {
	SignedOut int `json:"signedOut"`
	Keys      int `json:"keys"` // taken back
}

// DeviceAnswer is POST /api/house/device: what the device of another app is called. Without
// a name nobody is asked about it again.
type DeviceAnswer struct {
	Addr string `json:"addr"`
	Name string `json:"name"`
}

// FirstVariant is PUT /api/channels/{key}/first (adults): the variant that is tried
// before the others, whatever was measured. DELETE goes back to choosing by picture.
type FirstVariant struct {
	Source model.SourceID `json:"source"`
}

// Regroup is POST /api/titles/regroup and /api/channels/regroup (adults): a
// correction to the curator, kept as a decision.
type Regroup struct {
	Source model.SourceID `json:"source"`
	Verb   string         `json:"verb"`          // "apart" or "join"
	Key    string         `json:"key,omitempty"` // for "join"
}

// ---- settings ----

// House is GET and PUT /api/house (adults).
type House struct {
	Languages []string       `json:"languages"` // household default
	Countries []string       `json:"countries"` // which countries' channels make the lineup
	Market    string         `json:"market"`    // "Portland OR"
	Numbers   string         `json:"numbers"`   // whose numbers channels have: "" our own, "provider" theirs, where two may have the same
	Markets   []Facet        `json:"markets,omitempty"`
	Zone      string         `json:"zone"`
	ReelHours int            `json:"reelHours"`
	ReelGB    int            `json:"reelGb"`
	FilmGB    int            `json:"filmGb"`
	AwayKbps  int            `json:"awayKbps"` // cap for screens outside the house, 0 for none
	Names     []DeviceName   `json:"names"`    // names for other apps' devices
	Source    SourceSettings `json:"source"`
	Disk      Disk           `json:"disk"`
	// What the lists turned out to hold, for choosing Languages and Countries.
	LanguagesFound []Facet `json:"languagesFound,omitempty"`
	CountriesFound []Facet `json:"countriesFound,omitempty"`
	// When films nobody is watching yet may be brought in: "free" (whenever the line is
	// seen to be free and the TV gets it when it asks; otherwise in the hours), "hours"
	// (only from FetchFrom to FetchTo) or "never".
	FetchWhen string `json:"fetchWhen"`
	FetchFrom int    `json:"fetchFrom"` // hour of the day, 0 to 23
	FetchTo   int    `json:"fetchTo"`   // equal to FetchFrom means all day
	PadStart  int    `json:"padStart"`  // minutes a recording starts early
	PadStop   int    `json:"padStop"`   // and runs over
	// Details lets the house ask the provider about titles while nobody watches, one every
	// few seconds, so that pages say more and people can be searched for, and look and listen
	// into foreign ones at night.
	Details bool `json:"details"`
	// Expires is when the subscription ends, unix seconds, by the provider's own account; left
	// out when it has not said (behind Dispatcharr only the provider's own login does). Read only.
	Expires int64 `json:"expires,omitempty"`
	// Connections is how many connections the subscription allows, by the provider's own login, as
	// Expires is; left out when it has not said. Read only.
	Connections int `json:"connections,omitempty"`
	// RecordDays is after how many days a single recording goes by itself; 0 never. RecordSince is
	// since when that is so (read only): no recording goes before that many days from then.
	RecordDays  int   `json:"recordDays"`
	RecordSince int64 `json:"recordSince,omitempty"`
	// Ear is why the house cannot listen to films whose files name no language, in a sentence;
	// empty when it can. Never saved.
	Ear string `json:"ear,omitempty"`
	// PasswordSetBy names what sets the house password at every start of the server; then it
	// can't be changed from here. Never saved.
	PasswordSetBy string `json:"passwordSetBy,omitempty"`
}

// Guides is GET /api/guides (adults): program guides beside the provider's own.
type Guides struct {
	Sources []GuideSource `json:"sources"`
	Offers  []GuideOffer  `json:"offers"` // free public ones that are not in use, the household's countries first
	// Own is where the provider's own listings are over for half of its channels, and OwnChannels
	// how many of them have any.
	Own         int64 `json:"own,omitempty"`
	OwnChannels int   `json:"ownChannels"`
}

// GuideSource is one of the household's guides. Its address is never sent back: it may
// hold a password.
type GuideSource struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`              // whose server it is on
	Country  string `json:"country,omitempty"` // whose channels it lists
	On       bool   `json:"on"`
	Busy     bool   `json:"busy,omitempty"`    // being fetched or matched
	Fetched  int64  `json:"fetched,omitempty"` // when its server last answered
	Next     int64  `json:"next,omitempty"`    // when it is asked again
	Channels int    `json:"channels"`          // that follow it
	Until    int64  `json:"until,omitempty"`   // where its listings are over
	Problem  string `json:"problem,omitempty"` // a sentence
}

// GuideOffer is a public guide that can be added with one press.
type GuideOffer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Note    string `json:"note"`
	Host    string `json:"host"`
	Country string `json:"country"`
	MB      int    `json:"mb"`             // to download, about, once a day
	Ours    bool   `json:"ours,omitempty"` // for one of the household's countries
}

// GuideRequest is POST /api/guides, with an offer or an address, and PUT /api/guides/{id},
// where what is left out stays.
type GuideRequest struct {
	Offer   string  `json:"offer,omitempty"`
	Address string  `json:"address,omitempty"`
	Name    *string `json:"name,omitempty"`
	On      *bool   `json:"on,omitempty"`
}

type DeviceName struct {
	Addr string `json:"addr"`
	Name string `json:"name"`
	Seen int64  `json:"seen,omitempty"`
}

type Disk struct {
	ReelBytes int64 `json:"reelBytes"`
	FilmBytes int64 `json:"filmBytes"`
	KeepBytes int64 `json:"keepBytes"`
	FreeBytes int64 `json:"freeBytes"`
	// Short says in words that the disk is so full that the reel is shorter than it is set to be;
	// empty when it is not.
	Short string `json:"short,omitempty"`
}

// ---- outside the app ----

// PushState is GET /api/push. Key is empty where notifications are not for this screen.
type PushState struct {
	Key string `json:"key,omitempty"` // for the browser's subscribe
	On  bool   `json:"on"`
}

// PushRequest is what the browser answered to subscribe: PUT /api/push.
type PushRequest struct {
	Endpoint string `json:"endpoint"`
	Key      string `json:"key"`  // p256dh
	Auth     string `json:"auth"` // auth
}

// AccessToken is a key another program of the house uses. Secret is there once, in the
// answer that made it.
type AccessToken struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Scope    string `json:"scope"` // "read", or "control": also play, stop and record
	Created  int64  `json:"created"`
	LastUsed int64  `json:"lastUsed,omitempty"`
	Secret   string `json:"secret,omitempty"`
}

// HouseState is GET /api/state, for other programs. It is meant to stay as it is.
type HouseState struct {
	Line      string          `json:"line"` // "free", "busy", "unknown"
	Say       string          `json:"say"`  // the same in words
	On        *StateCard      `json:"on"`   // what comes in, null when nothing does
	Where     string          `json:"where,omitempty"`
	Who       []string        `json:"who,omitempty"`
	Since     int64           `json:"since,omitempty"`
	Recording bool            `json:"recording"`
	Next      *StateRecording `json:"next"` // the next recording, or null
	Screens   []StateScreen   `json:"screens"`
}

type StateCard struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Sub     string `json:"sub,omitempty"`
	Program string `json:"program,omitempty"` // on a channel
	Stop    int64  `json:"stop,omitempty"`    // when that is over
}

type StateRecording struct {
	Title   string `json:"title"`
	Channel string `json:"channel,omitempty"`
	Start   int64  `json:"start"`
	Stop    int64  `json:"stop"`
}

type StateScreen struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Online  bool       `json:"online"`
	Playing *StateCard `json:"playing"`
}

// Do is POST /api/do, for programs whose key may act.
type Do struct {
	Do     string `json:"do"`               // "play", "pause", "stop", "record"
	Screen string `json:"screen,omitempty"` // its name or id; not for "record"
	Key    string `json:"key,omitempty"`    // what: a channel, game, film, show or episode
	Find   string `json:"find,omitempty"`   // or by name, as in the search: "CNN"
	Start  int64  `json:"start,omitempty"`  // unix time: a moment of a channel to play, or when to record
	Stop   int64  `json:"stop,omitempty"`
	Title  string `json:"title,omitempty"`
}

// ---- health ----

// Health is GET /api/health, for monitors.
type Health struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
}

// Beside is GET /api/play/{id}/beside: what can stand next to what plays on this screen now, in
// rows for a picker. Play one with PlayRequest.Beside and the card's Play (or its key). Nothing in
// it would be refused as things are.
type Beside struct {
	Rows []Row  `json:"rows"`
	Full string `json:"full,omitempty"` // why nothing more can stand beside, in words
	// Free says that nobody has the line and no picture of this screen brings anything in: any channel
	// can stand beside too, and it is what comes in then.
	Free bool `json:"free,omitempty"`
}

// PrivateRequest is PUT /api/private: watching privately on this screen, until it is turned off.
type PrivateRequest struct {
	On bool `json:"on"`
}

// ---- subtitles the house keeps, and the services it can use ----

// Subtitle is one the house keeps beside a film or an episode.
type Subtitle struct {
	ID      int64  `json:"id"`
	Lang    string `json:"lang,omitempty"` // two letters
	Name    string `json:"name"`
	Lines   int    `json:"lines"`
	Shift   int    `json:"shift,omitempty"`   // milliseconds it is shown later; negative: sooner
	Hearing bool   `json:"hearing,omitempty"` // for people who don't hear it
	Machine bool   `json:"machine,omitempty"` // translated by a machine
	Online  bool   `json:"online,omitempty"`  // fetched from OpenSubtitles
}

// Subtitles is GET /api/titles/{key}/subtitles.
type Subtitles struct {
	Items []Subtitle `json:"items"`
	// Change says that this viewer may add, change and remove them.
	Change bool `json:"change,omitempty"`
	// Find says that they can be searched for online (…/subtitles/find).
	Find bool `json:"find,omitempty"`
	// Languages are the person's, the first one first.
	Languages []string `json:"languages"`
}

// SubtitleUpload is POST /api/titles/{key}/subtitles: a .srt, .vtt, .ass or .ssa file of up to 5 MB.
type SubtitleUpload struct {
	Name string `json:"name"` // the file's name
	// Lang is what it is in. Empty: the file's name says ("Film.de.srt"), else the person's first
	// language; "none": nobody says.
	Lang string `json:"lang"`
	Data string `json:"data"` // the file, base64
}

// SubtitleEdit is PUT /api/subtitles/{id}; a field left out stays as it is.
type SubtitleEdit struct {
	Name  *string `json:"name,omitempty"`
	Lang  *string `json:"lang,omitempty"`
	Shift *int    `json:"shift,omitempty"` // milliseconds, at most an hour either way
}

// SubtitleOffers is GET /api/titles/{key}/subtitles/find?lang=&source=: what OpenSubtitles has.
type SubtitleOffers struct {
	Items []SubtitleOffer `json:"items"`
	// Left and Allowed are the downloads of today, when the service has said; Reset is when they
	// start over, unix seconds.
	Left    *int  `json:"left,omitempty"`
	Allowed int   `json:"allowed,omitempty"`
	Reset   int64 `json:"reset,omitempty"`
}

// SubtitleOffer is one of them.
type SubtitleOffer struct {
	ID        string  `json:"id"`
	Lang      string  `json:"lang"`
	Release   string  `json:"release"`
	Downloads int     `json:"downloads"`
	Hearing   bool    `json:"hearing,omitempty"`
	Machine   bool    `json:"machine,omitempty"`
	AI        bool    `json:"ai,omitempty"`      // translated by a model
	Foreign   bool    `json:"foreign,omitempty"` // only what is said in another language
	Match     bool    `json:"match,omitempty"`   // made for this very file
	FPS       float64 `json:"fps,omitempty"`     // set when it differs from the file's
	Kept      int64   `json:"kept,omitempty"`    // it is in the house already, under this number
}

// SubtitleFetch is POST /api/titles/{key}/subtitles/find: one of the offers. It costs one of the day.
type SubtitleFetch struct {
	ID string `json:"id"`
}

// Services is GET /api/services (settings): the two services the house can use. Secrets are never
// sent; an empty one in a change keeps what is there.
type Services struct {
	Subtitles SubtitleService `json:"subtitles"`
	Trakt     TraktHouse      `json:"trakt"`
}

// SubtitleService is the house's account at OpenSubtitles.
type SubtitleService struct {
	On          bool   `json:"on"`
	HasKey      bool   `json:"hasKey,omitempty"`
	Username    string `json:"username,omitempty"`
	HasPassword bool   `json:"hasPassword,omitempty"`
	Auto        bool   `json:"auto,omitempty"` // fetch in somebody's language when a film has none
	Left        *int   `json:"left,omitempty"`
	Allowed     int    `json:"allowed,omitempty"`
	Reset       int64  `json:"reset,omitempty"`
	// Problem is what the service said when it was last asked, in a sentence.
	Problem string `json:"problem,omitempty"`
}

// SubtitleServiceEdit is PUT /api/services/opensubtitles. SignOut forgets the user name and password.
type SubtitleServiceEdit struct {
	Key      string `json:"key,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	SignOut  bool   `json:"signOut,omitempty"`
	Auto     *bool  `json:"auto,omitempty"`
}

// TraktHouse is the app the house registered at Trakt, and who uses it.
type TraktHouse struct {
	On        bool     `json:"on"`
	ClientID  string   `json:"clientId,omitempty"`
	HasSecret bool     `json:"hasSecret,omitempty"`
	People    []string `json:"people"` // the names of those who connected an account
}

// TraktHouseEdit is PUT /api/services/trakt. Another client ID signs everybody out.
type TraktHouseEdit struct {
	ClientID     string  `json:"clientId,omitempty"`     // left out with a secret: the app there is
	ClientSecret *string `json:"clientSecret,omitempty"` // left out: kept
}

// Trakt is GET /api/trakt: the account of whoever is on the screen.
type Trakt struct {
	Available bool       `json:"available"` // a grown-up set up the house's app
	Connected bool       `json:"connected,omitempty"`
	Name      string     `json:"name,omitempty"`
	Playing   bool       `json:"playing,omitempty"`   // tell what plays now
	Watchlist bool       `json:"watchlist,omitempty"` // bring the watchlist in
	Waiting   int        `json:"waiting,omitempty"`   // watched here and not yet told
	Unknown   int        `json:"unknown,omitempty"`   // films and episodes Trakt does not know; tried daily for a week
	Synced    int64      `json:"synced,omitempty"`
	Problem   string     `json:"problem,omitempty"`
	Code      *TraktCode `json:"code,omitempty"` // a sign-in that waits for somebody
}

// TraktCode is what to type where.
type TraktCode struct {
	Code    string `json:"code"`
	URL     string `json:"url"`
	Expires int64  `json:"expires"`
}

// TraktEdit is PUT /api/trakt; a field left out stays as it is.
type TraktEdit struct {
	Playing   *bool `json:"playing,omitempty"`
	Watchlist *bool `json:"watchlist,omitempty"`
}

// TraktGone is DELETE /api/trakt. Revoked is false when Trakt could not be told: the app can be
// removed on the account there.
type TraktGone struct {
	Revoked bool `json:"revoked"`
}
