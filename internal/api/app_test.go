package api

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/auth"
)

// Every screen hears of the app the house has to give, and fetches it before it has signed in.
func TestTheHouseGivesTheTVApp(t *testing.T) {
	dir := t.TempDir()
	w := newWorld(t, false, func(c *Config, _ *auth.Options) { c.AppDir = dir })
	tok, _ := w.screen(w.sam.ID)
	const path = "/api/app/tallylamp.apk"
	none := decode[Boot](t, w.do("GET", "/api/boot", "", nil))
	if none.API != APILevel || none.OldestApp != OldestApp || none.App != nil {
		t.Fatalf("boot with no app: %+v", none)
	}
	want(t, w.do("GET", path, "", nil), 404, "no_app")

	app, err := os.ReadFile("../apk/testdata/app.apk")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tallylamp.apk"), app, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(app)
	offer := AppOffer{VersionCode: 7, VersionName: "1.2.3-test", Size: int64(len(app)), SHA256: hex.EncodeToString(sum[:])}
	for _, token := range []string{"", tok} {
		b := decode[Boot](t, w.do("GET", "/api/boot", token, nil))
		if b.App == nil || *b.App != offer {
			t.Errorf("boot %q: %+v", b.State, b.App)
		}
	}
	rec := w.do("GET", path, "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != string(app) || rec.Header().Get("Content-Type") != "application/vnd.android.package-archive" ||
		rec.Header().Get("ETag") != `"`+offer.SHA256+`"` {
		t.Errorf("the file: %d %d bytes %v", rec.Code, rec.Body.Len(), rec.Header())
	}
	// A download that broke off goes on where it was.
	req := w.request("GET", path, "", nil)
	req.Header.Set("Range", "bytes=100-199")
	if rec := w.send(req); rec.Code != http.StatusPartialContent || rec.Body.String() != string(app[100:200]) {
		t.Errorf("a part of it: %d, %d bytes", rec.Code, rec.Body.Len())
	}
}
