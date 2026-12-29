// Package model holds the domain types every other package shares, and the
// interfaces between packages. It imports nothing internal.
package model

import "time"

// SourceID names one row the engine lists: "live:4446", "movie:136768",
// "series:45614" or "episode:991". It is an address, not an identity: people's
// choices attach to keys (see ARCHITECTURE.md, Identity).
type SourceID string

// Hue is the category color family of a channel, event or program
// (docs/DESIGN.md, Bars). It is a name, never a color value.
type Hue string

const (
	HueGeneral Hue = "general" // grey
	HueKids    Hue = "kids"    // yellow
	HueDocs    Hue = "docs"    // cyan
	HueSport   Hue = "sport"   // green
	HueFilm    Hue = "film"    // magenta
	HueNews    Hue = "news"    // blue
	HueMusic   Hue = "music"   // violet
)

// Quality is what a label claims or what playback measured.
type Quality struct {
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	FPS       float64 `json:"fps,omitempty"`
	Kbps      int     `json:"kbps,omitempty"`
	Video     string  `json:"video,omitempty"` // h264, hevc, mpeg2...
	Audio     string  `json:"audio,omitempty"` // aac, ac3...
	Channels  int     `json:"channels,omitempty"`
	HDR       bool    `json:"hdr,omitempty"`
	Range     string  `json:"range,omitempty"` // as in Facts
	DV        int     `json:"dv,omitempty"`    // Dolby Vision profile
	Depth     int     `json:"depth,omitempty"` // bits per color
	Interlace bool    `json:"interlace,omitempty"`
	Measured  bool    `json:"measured"` // false: taken from the provider's label
}

// ---- live ----

// Variant is one source behind a channel.
type Variant struct {
	Source  SourceID `json:"source"`
	RawName string   `json:"rawName"`
	Label   string   `json:"label"`   // "UHD", "FHD", "HD", "SD", "Backup", "East"
	Claimed Quality  `json:"claimed"` // from the label
	Catchup int      `json:"catchup"` // days, 0 = none
	EPGID   string   `json:"epgId,omitempty"`
	Rank    int      `json:"rank"` // curator's order, 0 first; measurements override at play time
}

// ChannelType separates the everyday lineup from the rest.
type ChannelType string

const (
	Linear   ChannelType = "linear"  // an ordinary channel
	Local    ChannelType = "local"   // a local affiliate (has Market and Call)
	Loop     ChannelType = "loop"    // a 24/7 single-show or themed channel
	SlotChan ChannelType = "slot"    // an event slot; shown through its Event
	Divider  ChannelType = "divider" // a "##### NEWS #####" row; never shown
	TeamChan ChannelType = "team"    // a per-team feed that is live only on game days
)

// Channel is one real channel, however many rows the provider lists for it.
type Channel struct {
	Key       string      `json:"key"` // "c:us:cnn"
	Name      string      `json:"name"`
	Number    int         `json:"number"` // our number, stable, dense per lineup
	Type      ChannelType `json:"type"`
	Country   string      `json:"country,omitempty"` // "US", "UK", "CA", "IE"
	Lang      string      `json:"lang,omitempty"`    // what is spoken on it, two letters; empty when nobody knows
	Network   string      `json:"network,omitempty"` // "NBC" for affiliates
	Call      string      `json:"call,omitempty"`    // "KXYZ"
	Market    string      `json:"market,omitempty"`  // "Portland OR"
	Groups    []string    `json:"groups,omitempty"`  // raw provider group names
	Hue       Hue         `json:"hue"`
	LogoRef   string      `json:"-"` // upstream artwork reference, resolved only by img
	LogoID    string      `json:"logoId,omitempty"`
	EPGIDs    []string    `json:"-"`
	Variants  []Variant   `json:"variants"`
	Catchup   int         `json:"catchup"` // best days across variants
	Adult     bool        `json:"adult,omitempty"`
	Popular   int         `json:"-"`                   // curator's prior, for ordering lineups and search
	SlotLabel string      `json:"slotLabel,omitempty"` // "ESPN+ 136"
	Aliases   []string    `json:"-"`                   // other spellings, for search: "Turner Classic Movies"
}

// Side is one side of a match.
type Side struct {
	Name string `json:"name"`
	Key  string `json:"key,omitempty"` // followable team key, "t:nhl:new-york-rangers" or "t:new-york-rangers"
}

// Event is a game or show parsed from slot names. Its Feeds are the slots
// carrying it right now.
type Event struct {
	Key    string    `json:"key"`
	Title  string    `json:"title"` // "Devils at Rangers", or the raw text cleaned
	Home   *Side     `json:"home,omitempty"`
	Away   *Side     `json:"away,omitempty"`
	League string    `json:"league,omitempty"` // "NHL"
	Sport  string    `json:"sport,omitempty"`  // "hockey"
	Note   string    `json:"note,omitempty"`   // "Mat 3", "Session 2", "Rangers broadcast"
	Start  time.Time `json:"start"`            // zero when the name gave no time
	Stop   time.Time `json:"stop"`             // estimated from the sport when unknown
	Feeds  []Feed    `json:"feeds"`
	Hue    Hue       `json:"hue"`
	Stale  bool      `json:"stale,omitempty"` // a leftover from the past
}

// Feed is one slot showing an event.
type Feed struct {
	Channel string   `json:"channel"` // channel key of the slot
	Source  SourceID `json:"source"`
	Label   string   `json:"label"` // "ESPN+ 136", "Rangers broadcast"
}

// ---- films and shows ----

// Copy is one source behind a film, or one listing of a show.
type Copy struct {
	Source  SourceID `json:"source"`
	RawName string   `json:"rawName"`
	Lang    string   `json:"lang,omitempty"` // "en", "fr"; the copy's main language
	Tags    []string `json:"tags,omitempty"` // "4K", "Multi-sub", "Dubbed", "CAM"
	Ext     string   `json:"ext,omitempty"`  // "mkv", "mp4"
	Rank    int      `json:"rank"`

	// Films and shows only: the year the engine lists the row with, 0 when it gives none.
	Year int `json:"-"`

	// Episodes only: the show's row this came with, and what the provider's probe found.
	// A film's facts are kept by the row (catalog.Facts).
	Of    SourceID `json:"-"`
	Facts *Facts   `json:"-"`
}

// TitleKind is film or show.
type TitleKind string

const (
	Film TitleKind = "film"
	Show TitleKind = "show"
)

// Title is one film or show, however many copies exist.
type Title struct {
	Key         string    `json:"key"`
	Kind        TitleKind `json:"kind"`
	Name        string    `json:"name"`
	Year        int       `json:"year,omitempty"`
	Rating      float32   `json:"rating,omitempty"` // 0 to 10
	Genres      []string  `json:"genres,omitempty"` // normalized English names
	Langs       []string  `json:"langs,omitempty"`  // languages with a copy
	Collections []string  `json:"collections,omitempty"`
	Added       time.Time `json:"added"`
	Updated     time.Time `json:"-"` // the newest arrival or change among its copies: a show with a new episode
	PosterRef   string    `json:"-"`
	BackdropRef string    `json:"-"`
	PosterID    string    `json:"posterId,omitempty"`
	BackdropID  string    `json:"backdropId,omitempty"`
	Plot        string    `json:"plot,omitempty"`
	Cast        []string  `json:"cast,omitempty"`
	Director    string    `json:"director,omitempty"`
	RuntimeMin  int       `json:"runtimeMin,omitempty"`
	Copies      []Copy    `json:"copies"`
	Adult       bool      `json:"adult,omitempty"`
	UHD         bool      `json:"uhd,omitempty"` // a copy is labelled 4K
	Aliases     []string  `json:"-"`             // other-language names, for search
	// Orig is the language it was made in, two letters: "ko" for a Korean show whose copies are
	// labelled English. Empty when nobody knows.
	Orig string `json:"orig,omitempty"`
	// TMDB is the work's number at themoviedb.org, when every row that carries one carries the same;
	// empty when nobody says or they disagree. It is what the house names the title by elsewhere.
	TMDB string `json:"-"`
}

// Episode of a show, merged across copies.
type Episode struct {
	Key        string    `json:"key"` // "<show>/<season>/<episode>"
	Season     int       `json:"season"`
	Number     int       `json:"number"`
	Name       string    `json:"name,omitempty"`
	Plot       string    `json:"plot,omitempty"`
	Aired      string    `json:"aired,omitempty"` // YYYY-MM-DD
	RuntimeMin int       `json:"runtimeMin,omitempty"`
	StillRef   string    `json:"-"`
	StillID    string    `json:"stillId,omitempty"`
	Copies     []Copy    `json:"copies"`
	Added      time.Time `json:"added"`
}

// TitleDetail is what opening a title loads on demand.
type TitleDetail struct {
	Title    Title     `json:"title"`
	Episodes []Episode `json:"episodes,omitempty"` // shows, ordered
	Fetched  time.Time `json:"fetched"`
}

// ---- guide ----

// Program is one guide entry. Times are unix seconds.
type Program struct {
	Start int64  `json:"s"`
	Stop  int64  `json:"e"`
	Title string `json:"t"`
	Sub   string `json:"sub,omitempty"`
	Code  string `json:"n,omitempty"` // "S4 E66", when the guide numbers episodes
	Hue   Hue    `json:"h,omitempty"`
	Flags uint8  `json:"f,omitempty"` // see Flag*

	// The rest is told one program at a time (api.ProgramDetail).
	Desc   string `json:"-"`
	Year   int    `json:"-"` // it was made in
	Aired  string `json:"-"` // first shown, YYYY-MM-DD
	Cast   string `json:"-"` // the people the guide names, hosts first: "Nora Whitlock, Sol Ibarra"
	Rating string `json:"-"` // "TV-PG", "PG-13", "15"; "" when nobody rated it
	Age    int    `json:"-"` // from what age, by the rating
	Art    string `json:"-"` // upstream reference, resolved only by img
}

// Program flags.
const (
	FlagNew uint8 = 1 << iota
	FlagLive
	FlagRepeat
	FlagMovie
	FlagPremiere
	FlagSport // a sports broadcast, not a show about sport
)

// ---- the line ----

// Use says what the line is being used for.
type Use string

const (
	UseLive      Use = "live"
	UseCatchup   Use = "catchup"
	UseFilm      Use = "film"
	UseRecording Use = "recording"
	UseFetch     Use = "fetch"    // background: next episode, "bring it in"
	UseExternal  Use = "external" // another app, seen through engine extras
)

// ExternalUse is a stream another app has open, as the engine reports it.
type ExternalUse struct {
	ID       string   // opaque handle for Stop
	Source   SourceID // when it can be resolved
	Title    string   // cleaned channel or title name if known
	Client   string   // "Living room TV", from the household's device names, else "Another app"
	Addr     string   // never leaves the server
	Agent    string   // never leaves the server
	Started  time.Time
	Channel  string // channel key when resolvable
	Key      string // film or episode key when the catalog knows it
	Ours     bool   // our own stream seen from the engine's side
	Sharable bool   // live: another reader of the same source shares it
	// Idle: nothing has moved for longer than what the app was sent can last. It was left
	// paused, or on, and holds the line for nobody.
	Idle bool
	// Empty: the engine has the stream open with nobody on it. Its last reader has just left,
	// or somebody is coming on this very moment.
	Empty bool
}

// ---- shapes that cross the wire as they are ----

// Viewer names a person on a screen, for sentences and permissions.
type Viewer struct {
	Profile  string `json:"profile"` // profile id
	Name     string `json:"name"`    // "Mila"
	Screen   string `json:"screen"`  // screen id
	Where    string `json:"where"`   // "Kitchen iPad"
	Adult    bool   `json:"adult"`
	External bool   `json:"external,omitempty"`
	// First: their screen always comes first (docs/LINE.md, "A screen that comes first").
	First bool `json:"first,omitempty"`
	// Addr is the address of the screen, or of an app's device. It never leaves the server, and is
	// empty when it would not tell one device from another.
	Addr string `json:"-"`
	// Near is the same without that condition: several screens may have it. It never leaves the server either,
	// and says no more than that a session whose app is gone may have run where this one is.
	Near string `json:"-"`
	// Shut: what the house locked is closed to them, because nobody typed a grown-up's PIN on this
	// screen. Opened is one channel that is open there all the same.
	Shut   bool   `json:"-"`
	Opened string `json:"-"`
	// Private: what they watch is written nowhere, and others do not read what it is.
	Private bool `json:"-"`
}

// SameBox says that an app outside runs on the very box of a screen that comes first. Whoever sits in
// front of that box sees one of the two at a time, so nobody else loses a picture with it.
func (v Viewer) SameBox(u ExternalUse) bool { return v.First && v.Addr != "" && v.Addr == u.Addr }

// Stretch is a continuous stretch of reel.
type Stretch struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Tracks inside a film.
type Track struct {
	ID      int    `json:"id"`   // for a channel the PID of the stream it is in
	Kind    string `json:"kind"` // video, audio, text, image (subtitles stored as pictures: only a player that opens the file or takes the stream as it came shows them)
	Codec   string `json:"codec"`
	Lang    string `json:"lang,omitempty"`
	Name    string `json:"name,omitempty"`
	Default bool   `json:"default,omitempty"`
	Forced  bool   `json:"forced,omitempty"`
	// Channels of a sound track, as they are in the file.
	Channels int `json:"channels,omitempty"`
	// Role is whom a track of a channel, or of a film's file on a screen that opens it, is for when that is not everybody:
	// "described" for people who see badly, "hearing" for those who hear badly, "commentary", "effects", "dialogue",
	// "emergency" or "voiceover".
	Role string `json:"role,omitempty"`
	// Page is that of teletext, or the number of a caption service (codec "cea708", or "cea608" where 1 is CC1 and 3 is CC3).
	Page int `json:"page,omitempty"`
}

// FilmInfo is what the packager learned from the file itself.
type FilmInfo struct {
	Container string        `json:"container"`
	Duration  time.Duration `json:"-"`
	Seconds   float64       `json:"seconds"`
	Bytes     int64         `json:"bytes"`
	Tracks    []Track       `json:"tracks"`
	Quality   Quality       `json:"quality"`
	Chapters  []Chapter     `json:"chapters,omitempty"`
}

// Chapter is a named point in a film. Names like "Intro" and "End Credits" are
// what skip and next-episode buttons go by.
type Chapter struct {
	Start float64 `json:"start"` // seconds
	Name  string  `json:"name"`
}

// FilmStatus is how much of a file is in the house.
type FilmStatus struct {
	Source   SourceID  `json:"source"`
	Have     int64     `json:"have"`
	Total    int64     `json:"total"`
	Complete bool      `json:"complete"`
	Fetching bool      `json:"fetching"`
	BytesSec int64     `json:"bytesSec"`
	ETA      time.Time `json:"eta"`
	// Waiting is why a viewer who reached the end of what is here gets nothing:
	// "line" (someone else has it), "provider" (not answering) or "disk" (no room on it).
	// "disk" also says why a film did not come in. Empty otherwise.
	Waiting string `json:"waiting,omitempty"`
	// Short: the disk has no room for all of it, so it comes in only as it is watched.
	Short bool `json:"short,omitempty"`
	// Queued: somebody asked for it, and it comes in when nobody needs the line.
	Queued bool `json:"queued,omitempty"`
	// Parts are the stretches that are here, from and to, as shares of the whole
	// file. Empty when nothing or everything is.
	Parts [][2]float64 `json:"parts,omitempty"`
}
