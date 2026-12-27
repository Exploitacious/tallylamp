package store

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// An export carries what a household chose about lists, recordings, hours by the clock and subtitles into a new
// house, and none of the two services' keys, nobody's sign-in there and no screen's log.
func TestExportCarriesListsClockRulesAndSubtitles(t *testing.T) {
	s, _ := open(t)
	ok(t, s.SaveProgram(ctx, SavedProgram{Profile: "sam", Channel: "c:us:a", Start: 1000, Stop: 2000, Title: "Harbor Report", Rating: "TV-14", Age: 14}))
	ok(t, s.SetPrefs(ctx, "sam", map[string]any{"historyPlayable": true, "stillMinutes": 15}))
	ok(t, s.SetSetting(ctx, "house", map[string]any{"recordDays": 30, "recordSince": 500}))
	rec := got(s.SaveRecording(ctx, Recording{Profile: "sam", Channel: "c:us:a", Title: "News", Start: 10, Stop: 20, State: "done", GoDays: 7, GoSince: 15}))(t)
	rule := got(s.SaveSeriesRule(ctx, SeriesRule{Profile: "sam", Channel: "c:us:a", Title: "Early hour", Hour: 18 * 60, Span: 2700, Names: []string{}}))(t)
	sub := got(s.AddSubtitle(ctx, Subtitle{Key: "m:dune-2021", Lang: "nl", Name: "Dune", Cues: 1, Shift: 1500 * time.Millisecond, Hearing: true}, []byte{1, 2, 3}, Snap{}))(t)
	ok(t, s.SetSetting(ctx, SubtitleServiceSetting, SubtitleService{Key: "opensubsecret", Username: "u", Password: "opensubpass"}))
	ok(t, s.SetSetting(ctx, TraktSetting, TraktApp{ClientID: "traktappid", ClientSecret: "traktappsecret"}))
	ok(t, s.SaveTraktAccount(ctx, TraktAccount{Profile: "sam", Access: "traktaccess", Refresh: "traktrefresh"}))
	got(s.AddScreenLog(ctx, ScreenLog{Screen: "tv", Name: "TV", Body: "screenlogline"}))(t)

	var file bytes.Buffer
	ok(t, s.Export(ctx, &file))
	for _, out := range []string{"opensubsecret", "opensubpass", "traktappid", "traktappsecret", "traktaccess", "traktrefresh", "screenlogline"} {
		must(t, !strings.Contains(file.String(), out), "the export holds %q", out)
	}

	to, _ := open(t)
	ok(t, to.Import(ctx, bytes.NewReader(file.Bytes())))
	list := got(to.SavedPrograms(ctx, "sam"))(t)
	must(t, len(list) == 1 && list[0].Title == "Harbor Report" && list[0].Age == 14, "saved programs: %+v", list)
	var prefs map[string]any
	got(to.Prefs(ctx, "sam", &prefs))(t)
	must(t, prefs["historyPlayable"] == true && prefs["stillMinutes"] == float64(15), "prefs: %v", prefs)
	var house map[string]int
	got(to.Setting(ctx, "house", &house))(t)
	must(t, house["recordDays"] == 30 && house["recordSince"] == 500, "house: %v", house)
	r := got(to.Recording(ctx, rec))(t)
	must(t, r.GoDays == 7 && r.GoSince == 15, "recording: %+v", r)
	rules := got(to.SeriesRules(ctx))(t)
	must(t, len(rules) == 1 && rules[0].ID == rule && rules[0].Span == 2700, "rules: %+v", rules)
	v := got(to.Subtitle(ctx, sub))(t)
	must(t, v.Lang == "nl" && v.Shift == 1500*time.Millisecond && v.Hearing, "subtitle: %+v", v)
	must(t, bytes.Equal(got(to.SubtitleBody(ctx, sub))(t), []byte{1, 2, 3}), "the lines of the subtitle")
}
