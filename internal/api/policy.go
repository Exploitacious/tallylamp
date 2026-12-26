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
)

var levelNames = [...]string{"none", "screen", "screen without a kid", "profile", "adult", "setup", "setup or adult", "token"}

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
	{"POST /api/profiles", NeedAdult},
	{"PUT /api/profiles/{id}", NeedAdult},
	{"DELETE /api/profiles/{id}", NeedAdult},
	{"GET /api/prefs", NeedProfile},
	{"PUT /api/prefs", NeedProfile},

	{"GET /api/stream", NeedScreen},
	{"GET /api/home", NeedProfile},

	{"GET /api/scopes", NeedProfile},
	{"GET /api/guide", NeedProfile},
	{"GET /api/guide/place", NeedProfile},
	{"GET /api/guide/sync", NeedProfile},
	{"GET /api/channels/{key}", NeedProfile},
	{"GET /api/channels/{key}/program", NeedProfile},
	{"POST /api/channels/regroup", NeedAdult},
	{"PUT /api/channels/{key}/first", NeedAdult},
	{"DELETE /api/channels/{key}/first", NeedAdult},
	{"GET /api/channels/{key}/guide", NeedAdult},
	{"PUT /api/channels/{key}/guide", NeedAdult},
	{"DELETE /api/channels/{key}/guide", NeedAdult},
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
	{"POST /api/titles/regroup", NeedAdult},
	{"GET /api/search", NeedProfile},

	{"GET /api/library", NeedProfile},
	{"GET /api/history", NeedProfile},
	{"DELETE /api/history", NeedProfile},
	{"DELETE /api/history/{id}", NeedProfile},
	{"PUT /api/favorites", NeedProfile},
	{"PUT /api/favorites/{key...}", NeedProfile},
	{"DELETE /api/favorites/{key...}", NeedProfile},
	{"PUT /api/watchlist/{key...}", NeedProfile},
	{"DELETE /api/watchlist/{key...}", NeedProfile},
	{"GET /api/taste", NeedProfile},
	{"DELETE /api/taste", NeedProfile},
	{"PUT /api/taste/{key...}", NeedProfile},
	{"DELETE /api/taste/{key...}", NeedProfile},
	{"PUT /api/seen", NeedProfile},
	{"PUT /api/seen/{key...}", NeedProfile},
	{"DELETE /api/seen/{key...}", NeedProfile},
	{"DELETE /api/progress/{key...}", NeedProfile},
	{"PUT /api/follows/{key...}", NeedProfile},
	{"DELETE /api/follows/{key...}", NeedProfile},
	{"GET /api/push", NeedProfile},
	{"PUT /api/push", NeedAdult},
	{"DELETE /api/push", NeedAdult},
	{"GET /api/tokens", NeedAdult},
	{"POST /api/tokens", NeedAdult},
	{"DELETE /api/tokens/{id}", NeedAdult},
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
	{"PUT /api/hidden/{key...}", NeedProfile},
	{"DELETE /api/hidden/{key...}", NeedProfile},

	{"GET /api/recordings", NeedProfile},
	{"POST /api/recordings", NeedProfile},
	{"PUT /api/recordings/{id}", NeedAdult}, // changing the end stops a recording
	{"POST /api/recordings/{id}/stop", NeedAdult},
	{"DELETE /api/recordings/{id}", NeedAdult},
	{"PUT /api/recordings/{id}/keep", NeedAdult},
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
	{"GET /api/line", NeedProfile},
	{"POST /api/line/stop", NeedAdult},
	{"POST /api/line/back", NeedProfile}, // whoever watches, and adults
	{"GET /api/line/log", NeedAdult},
	{"DELETE /api/line/log", NeedAdult},
	{"POST /api/prompts/{id}", NeedProfile},

	{"GET /api/screens", NeedProfile},
	{"PUT /api/screens/{id}", NeedAdult},
	{"DELETE /api/screens/{id}", NeedAdult},
	{"POST /api/screens/{id}/command", NeedProfile},
	{"GET /api/screens/configs", NeedAdult},
	{"GET /api/screens/{id}/config", NeedScreen}, // its own; a grown-up any (screens.go)
	{"PUT /api/screens/{id}/config", NeedScreen},
	{"DELETE /api/screens/{id}/config", NeedScreen},

	{"GET /api/house", NeedAdult},
	{"PUT /api/house", NeedAdult},
	{"POST /api/house/refresh", NeedAdult},
	{"POST /api/house/password", NeedAdult},
	{"POST /api/house/device", NeedAdult},
	{"GET /api/guides", NeedAdult},
	{"POST /api/guides", NeedAdult},
	{"PUT /api/guides/{id}", NeedAdult},
	{"DELETE /api/guides/{id}", NeedAdult},
	{"POST /api/guides/{id}/check", NeedAdult},
	{"GET /api/export", NeedAdult},
	{"POST /api/import", NeedAdult},

	// Media: the unguessable token in the path is the permission.
	{"GET /m/{token}/index.m3u8", NeedNone},
	{"GET /m/{token}/{name}", NeedNone},
	{"GET /m/{token}/file", NeedNone},
	{"GET /m/{token}/text/{file}", NeedNone},
	{"GET /img/{id}/{width}", NeedScreen},

	{"GET /", NeedNone}, // the web app
}
