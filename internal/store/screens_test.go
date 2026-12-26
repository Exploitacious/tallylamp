package store

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAScreensSettingsHaveARevision(t *testing.T) {
	s, c := open(t)
	_, err := s.ScreenConfig(ctx, "tv")
	must(t, errors.Is(err, ErrNotFound), "none yet: %v", err)
	first := got(s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Name: "TV", Kind: "tv", Body: `{"a":1}`}, 0))(t)
	_, err = s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Body: `{}`}, 0)
	must(t, errors.Is(err, ErrStale), "written over without being read: %v", err)
	second := got(s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Name: "TV", Kind: "tv", Body: `{"a":2}`}, first.Rev))(t)
	_, err = s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Body: `{}`}, first.Rev)
	must(t, errors.Is(err, ErrStale), "an old revision was taken: %v", err)
	// A revision never comes back, also with a clock that was set back, or after they were forgotten.
	c.advance(-time.Hour)
	third := got(s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Name: "TV", Kind: "tv", Body: `{"a":3}`}, second.Rev))(t)
	must(t, third.Rev > second.Rev && second.Rev > first.Rev, "revisions %d, %d, %d", first.Rev, second.Rev, third.Rev)
	ok(t, s.DeleteScreenConfig(ctx, "tv"))
	c.advance(2 * time.Hour)
	again := got(s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Name: "TV", Kind: "tv", Body: `{}`}, 0))(t)
	must(t, again.Rev != first.Rev && again.Rev != second.Rev && again.Rev != third.Rev, "a revision came back: %d", again.Rev)
}

func TestScreenSettingsTravelWithTheExport(t *testing.T) {
	s, _ := open(t)
	kept := got(s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Name: "Bedroom TV", Kind: "tv", Body: `{"keys":"tivi"}`}, 0))(t)
	var file bytes.Buffer
	ok(t, s.Export(ctx, &file))

	to, _ := open(t)
	got(to.SaveScreenConfig(ctx, ScreenConfig{Screen: "old", Name: "Old", Kind: "tv", Body: `{}`}, 0))(t)
	ok(t, to.Import(ctx, bytes.NewReader(file.Bytes())))
	back := got(to.ScreenConfig(ctx, "tv"))(t)
	must(t, back.Body == kept.Body && back.Rev == kept.Rev && back.Name == "Bedroom TV", "after an import: %+v", back)
	list := got(to.ScreenConfigs(ctx))(t)
	must(t, len(list) == 1 && list[0].Gone, "the file replaces the settings: %+v", list)

	// A file from before screens had settings leaves them alone.
	old := file.String()
	at := strings.Index(old, `"screen_config"`)
	end := at + strings.Index(old[at:], "]") + 1
	old = old[:at] + `"nothing": []` + old[end:]
	ok(t, to.Import(ctx, strings.NewReader(old)))
	must(t, got(to.ScreenConfig(ctx, "tv"))(t).Body == kept.Body, "an old file took the settings away")
}

func TestAScreenKeepsItsRecentChannels(t *testing.T) {
	s, c := open(t)
	ok(t, s.CreateDevice(ctx, Device{ID: "tv", Name: "TV", Kind: "tv", Trust: TrustShared}, []byte("t")))
	for i := range screenKeeps + 5 {
		ok(t, s.SaveScreenChannel(ctx, "tv", fmt.Sprintf("c:us:%02d", i), c.advance(time.Minute)))
	}
	ok(t, s.SaveScreenChannel(ctx, "tv", "c:us:10", c.advance(time.Minute)))
	got := got(s.ScreenChannels(ctx, "tv"))(t)
	must(t, len(got) == screenKeeps && got[0] == "c:us:10" && got[1] == "c:us:24" && !slices.Contains(got, "c:us:04"), "recent: %v", got)

	// A renamed channel stays itself, and one signed out keeps none.
	ok(t, s.AddAliases(ctx, map[string]string{"c:us:10": "c:us:ten"}))
	list, err := s.ScreenChannels(ctx, "tv")
	ok(t, err)
	must(t, list[0] == "c:us:ten", "after a rename: %v", list)
	ok(t, s.DeleteDevice(ctx, "tv"))
	ok(t, s.SaveScreenChannel(ctx, "tv", "c:us:10", c.now()))
	list, err = s.ScreenChannels(ctx, "tv")
	ok(t, err)
	must(t, len(list) == 0, "a screen that is gone: %v", list)
}
