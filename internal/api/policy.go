package api

// Level is what a caller must be to use a route.
type Level int

// Levels.
const (
	NeedNone         Level = iota // anyone on an allowed address
	NeedScreen                    // a signed-in screen
	NeedNoKid                     // and no child is the one using it
	NeedProfile                   // and somebody picked on it
	NeedAdult                     // and that somebody is an adult
	NeedSetup                     // anyone, until first run is done; then nobody
	NeedSetupOrAdult              // the setup token until first run is done; then an adult
	NeedToken                     // another program of the house, with a key an adult made; no browser session counts
	NeedSettings                  // an adult, and a PIN before where the screen asks for one at its settings (locks.go)
)

var levelNames = [...]string{"none", "screen", "screen without a kid", "profile", "adult", "setup", "setup or adult", "token", "settings"}

func (l Level) String() string { return levelNames[l] }

// Rule is one route and its level.
type Rule struct {
	Pattern string // "METHOD /path", http.ServeMux syntax
	Level   Level
}

// Routes is every route the server has and who may call it: the whole policy,
// in one place (docs/API.md). Handlers attach to these patterns with
// Server.Handle; a pattern that is not here cannot be served. {key...} takes a
// key that holds slashes, such as an episode, encoded or not.
var Routes = []Rule{
	{"GET /api/boot", NeedNone},
	{"GET /api/health", NeedNone},
	{"GET /api/app/tallylamp.apk", NeedNone}, // a screen installs or updates the app before it signs in
	{"POST /api/setup/test", NeedSetupOrAdult},
	{"POST /api/setup", NeedSetup},

	{"POST /api/signin", NeedNone},
	{"POST /api/signout", NeedNoKid}, // it takes the house password to get back in
	{"POST /api/pair", NeedNone},
	{"GET /api/pair/{secret}", NeedNone},
	{"POST /api/pair/approve", NeedAdult},

	{"POST /api/profile", NeedScreen},
	{"POST /api/profiles", NeedSettings},
	{"PUT /api/profiles/{id}", NeedSettings},
	{"DELETE /api/profiles/{id}", NeedSettings},
	{"GET /api/prefs", NeedProfile},
	{"PUT /api/prefs", NeedProfile},

	{"POST /api/unlock", NeedScreen},
	{"DELETE /api/unlock", NeedScreen},
	{"POST /api/bring/match", NeedSettings},
	{"PUT /api/bring", NeedSettings},

	{"GET /api/stream", NeedScreen},
	{"GET /api/home", NeedProfile},

	{"GET /api/scopes", NeedProfile},
	{"PUT /api/scopes/{id...}", NeedProfile},
	{"GET /api/groups", NeedSettings},
	{"PUT /api/groups", NeedSettings},
	{"POST /api/groups", NeedSettings},
	{"POST /api/groups/preview", NeedSettings},
	{"PUT /api/groups/{id...}", NeedSettings},
	{"DELETE /api/groups/{id...}", NeedSettings},
	{"GET /api/guide", NeedProfile},
	{"GET /api/guide/place", NeedProfile},
	{"GET /api/guide/sync", NeedProfile},
	{"GET /api/channels/{key}", NeedProfile},
	{"PUT /api/channels/{key}", NeedSettings},
	{"DELETE /api/channels/{key}", NeedSettings},
	{"GET /api/channels/edits", NeedSettings},
	{"POST /api/channels/edit", NeedSettings},
	{"POST /api/channels/undo/{id}", NeedSettings},
	{"GET /api/channels/{key}/program", NeedProfile},
	{"POST /api/channels/regroup", NeedSettings},
	{"PUT /api/channels/{key}/first", NeedSettings},
	{"DELETE /api/channels/{key}/first", NeedSettings},
	{"GET /api/channels/{key}/guide", NeedSettings},
	{"PUT /api/channels/{key}/guide", NeedSettings},
	{"DELETE /api/channels/{key}/guide", NeedSettings},
	{"GET /api/tune", NeedProfile},
	{"GET /api/events", NeedProfile},
	{"GET /api/browse/films", NeedProfile},
	{"GET /api/browse/shows", NeedProfile},
	{"GET /api/shelves/films", NeedProfile},
	{"GET /api/shelves/shows", NeedProfile},
	{"GET /api/titles/{key}", NeedProfile},
	{"POST /api/titles/{key}/fetch", NeedProfile},
	{"DELETE /api/titles/{key}/fetch", NeedProfile},
	{"PUT /api/titles/{key}/copy", NeedProfile},
	{"DELETE /api/titles/{key}/copy", NeedProfile},
	{"POST /api/titles/regroup", NeedSettings},
	{"GET /api/search", NeedProfile},

	{"GET /api/titles/{key}/subtitles", NeedProfile},
	{"POST /api/titles/{key}/subtitles", NeedAdult},
	{"GET /api/titles/{key}/subtitles/find", NeedAdult}, // it asks the house's account
	{"POST /api/titles/{key}/subtitles/find", NeedAdult},
	{"GET /api/subtitles/{id}/text", NeedProfile},
	{"PUT /api/subtitles/{id}", NeedAdult},
	{"DELETE /api/subtitles/{id}", NeedAdult},

	{"GET /api/services", NeedSettings},
	{"PUT /api/services/opensubtitles", NeedSettings},
	{"DELETE /api/services/opensubtitles", NeedSettings},
	{"PUT /api/services/trakt", NeedSettings},
	{"DELETE /api/services/trakt", NeedSettings},
	{"GET /api/trakt", NeedAdult}, // the account of whoever is picked
	{"PUT /api/trakt", NeedAdult},
	{"DELETE /api/trakt", NeedAdult},
	{"POST /api/trakt/connect", NeedAdult},
	{"DELETE /api/trakt/connect", NeedAdult},
	{"POST /api/trakt/sync", NeedAdult},

	{"GET /api/library", NeedProfile},
	{"GET /api/history", NeedProfile},
	{"DELETE /api/history", NeedProfile},
	{"DELETE /api/history/{id}", NeedProfile},
	{"PUT /api/favorites", NeedProfile},
	{"PUT /api/favorites/{key...}", NeedProfile},
	{"DELETE /api/favorites/{key...}", NeedProfile},
	{"PUT /api/watchlist/{key...}", NeedProfile},
	{"DELETE /api/watchlist/{key...}", NeedProfile},
	{"DELETE /api/watchlist", NeedProfile},       // a whole kind of the list at once
	{"POST /api/watchlist/restore", NeedProfile}, // and back
	{"POST /api/watchlist/remove", NeedProfile},  // what is named, as one step
	{"GET /api/taste", NeedProfile},
	{"DELETE /api/taste", NeedProfile},
	{"PUT /api/taste/{key...}", NeedProfile},
	{"DELETE /api/taste/{key...}", NeedProfile},
	{"PUT /api/seen", NeedProfile},
	{"PUT /api/seen/{key...}", NeedProfile},
	{"DELETE /api/seen/{key...}", NeedProfile},
	{"DELETE /api/progress/{key...}", NeedProfile},
	{"POST /api/undo/{id}", NeedProfile},
	{"PUT /api/follows/{key...}", NeedProfile},
	{"DELETE /api/follows/{key...}", NeedProfile},
	{"GET /api/push", NeedProfile},
	{"PUT /api/push", NeedAdult},
	{"DELETE /api/push", NeedAdult},
	{"GET /api/tokens", NeedSettings},
	{"POST /api/tokens", NeedSettings},
	{"DELETE /api/tokens/{id}", NeedSettings},
	{"GET /api/state", NeedToken},
	{"POST /api/do", NeedToken},
	{"GET /api/reminders", NeedProfile},
	{"PUT /api/reminders/{key...}", NeedProfile},
	{"DELETE /api/reminders/{key...}", NeedProfile},
	{"GET /api/lists", NeedProfile},
	{"POST /api/lists", NeedProfile},
	{"PUT /api/lists/{id}", NeedProfile},
	{"DELETE /api/lists/{id}", NeedProfile},
	{"GET /api/hidden", NeedProfile},
	{"PUT /api/hidden", NeedProfile},
	{"PUT /api/hidden/{key...}", NeedProfile},
	{"DELETE /api/hidden/{key...}", NeedProfile},

	{"GET /api/recordings", NeedProfile},
	{"POST /api/recordings", NeedProfile},
	{"PUT /api/recordings/{id}", NeedAdult}, // changing the end stops a recording
	{"POST /api/recordings/{id}/stop", NeedAdult},
	{"DELETE /api/recordings/{id}", NeedAdult},
	{"PUT /api/recordings/{id}/keep", NeedAdult},
	{"PUT /api/recordings/{id}/goes", NeedAdult}, // when it goes by itself
	{"GET /api/series", NeedProfile},
	{"GET /api/series/find", NeedProfile},
	{"POST /api/series", NeedAdult},
	{"POST /api/series/try", NeedAdult},
	{"PUT /api/series/{id}", NeedAdult},
	{"DELETE /api/series/{id}", NeedAdult},
	{"POST /api/series/{id}/record", NeedAdult},

	{"POST /api/play", NeedProfile},
	{"POST /api/play/{id}/beat", NeedProfile},
	{"POST /api/play/{id}/seek", NeedProfile},
	{"DELETE /api/play/{id}", NeedProfile},
	{"POST /api/play/{id}", NeedProfile}, // ?end=1, for sendBeacon
	{"GET /api/play/{id}/beside", NeedProfile},
	{"PUT /api/private", NeedProfile}, // this screen's switch; on is for grown-ups, off for whoever is there (second.go)
	{"GET /api/line", NeedProfile},
	{"POST /api/line/stop", NeedAdult},
	{"POST /api/line/back", NeedProfile}, // whoever watches, and adults
	{"GET /api/line/log", NeedSettings},
	{"DELETE /api/line/log", NeedSettings},
	{"POST /api/prompts/{id}", NeedProfile},

	{"GET /api/screens", NeedProfile},
	{"PUT /api/screens/{id}", NeedSettings},
	{"DELETE /api/screens/{id}", NeedSettings},
	{"POST /api/screens/{id}/command", NeedProfile},
	{"PUT /api/screens/{id}/locks", NeedSettings},
	{"GET /api/screens/configs", NeedSettings},
	{"GET /api/screens/{id}/config", NeedScreen}, // its own; a grown-up any (screens.go)
	{"PUT /api/screens/{id}/config", NeedScreen},
	{"DELETE /api/screens/{id}/config", NeedScreen},

	{"POST /api/screens/{id}/logs", NeedScreen}, // its own only (screenlog.go)
	{"GET /api/logs", NeedSettings},
	{"GET /api/logs/{id}", NeedSettings},
	{"DELETE /api/logs/{id}", NeedSettings},

	{"GET /api/house", NeedSettings},
	{"PUT /api/house", NeedSettings},
	{"POST /api/house/refresh", NeedSettings},
	{"POST /api/house/password", NeedSettings},
	{"POST /api/house/device", NeedAdult},
	{"GET /api/guides", NeedSettings},
	{"POST /api/guides", NeedSettings},
	{"PUT /api/guides/{id}", NeedSettings},
	{"DELETE /api/guides/{id}", NeedSettings},
	{"POST /api/guides/{id}/check", NeedSettings},
	{"GET /api/export", NeedSettings},
	{"POST /api/import", NeedSettings},

	// Media: the unguessable token in the path is the permission.
	{"GET /m/{token}/index.m3u8", NeedNone},
	{"GET /m/{token}/{name}", NeedNone},
	{"GET /m/{token}/file", NeedNone},
	{"GET /m/{token}/text/{file}", NeedNone},
	{"GET /img/{id}/{width}", NeedScreen},

	{"GET /", NeedNone}, // the web app
}
