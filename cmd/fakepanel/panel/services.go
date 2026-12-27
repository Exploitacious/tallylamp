package panel

import (
	"net/http"

	"github.com/Exploitacious/tallylamp/internal/opensubtitles/ostest"
	"github.com/Exploitacious/tallylamp/internal/trakt/trakttest"
)

// The stand-ins for the two online services, for a browser test or a demo that points the server at
// them (TALLYLAMP_OPENSUBTITLES_URL, TALLYLAMP_TRAKT_URL). Trakt's sign-in is approved with
// /_fake/trakt/_approve?code=, and /_fake/trakt/_state shows what it was told.
func serviceRoutes(mux *http.ServeMux) {
	mux.Handle("/_fake/opensubtitles/", ostest.New())
	mux.Handle("/_fake/trakt/", trakttest.New())
}
