package copies

import (
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Copies are written "label tag, tag; what is known": "en Multi-sub", "en; file ko +en", "; look ja".
// After "file" or "look" (the provider's) come the sound tracks, "?" for one without a language,
// and with a plus the subtitles, "!" for forced ones, "#" for pictures.
func followed(copies ...string) (*model.Title, func(*model.Copy) *model.Facts) {
	t := &model.Title{Kind: model.Film}
	known := map[model.SourceID]*model.Facts{}
	for i, c := range copies {
		label, facts, _ := strings.Cut(c, ";")
		lang, tags, _ := strings.Cut(label, " ")
		x := model.Copy{Source: model.SourceID(rune('a' + i)), Lang: lang}
		if tags != "" {
			x.Tags = strings.Split(tags, ", ")
		}
		t.Copies = append(t.Copies, x)
		words := strings.Fields(facts)
		if len(words) == 0 {
			continue
		}
		f := &model.Facts{From: map[string]string{"file": model.FromFile, "look": model.FromProvider}[words[0]], Video: "h264"}
		for _, w := range words[1:] {
			if l, ok := strings.CutPrefix(w, "+"); ok {
				f.Text = append(f.Text, model.Words{Lang: strings.Trim(l, "!#?"), Forced: strings.Contains(l, "!"), Pictures: strings.Contains(l, "#")})
			} else {
				f.Audio = append(f.Audio, model.Sound{Codec: "aac", Lang: strings.Trim(w, "?")})
			}
		}
		known[x.Source] = f
	}
	return t, func(c *model.Copy) *model.Facts { return known[c.Source] }
}

func TestFollow(t *testing.T) {
	grasp := map[Grasp]string{Lost: "lost", Doubtful: "doubtful", Unsure: "unknown", Readable: "readable", Heard: "spoken"}
	en := []string{"en"}
	for name, c := range map[string]struct {
		made   string
		langs  []string
		copies []string
		want   string // the grasp, what is spoken, and the sentence
	}{
		"made in it":                             {"en", en, []string{"en"}, "spoken en: "},
		"made in it, no label":                   {"en", en, []string{""}, "spoken en: "},
		"nobody knows":                           {"", en, []string{"en"}, "unknown : "},
		"foreign, only labelled English":         {"ko", en, []string{"en"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
		"foreign, no label":                      {"tr", en, []string{""}, "doubtful tr: Turkish. Nobody says whether it has English sound or subtitles"},
		"several subtitles":                      {"ko", en, []string{"en Multi-sub"}, "readable ko: Korean with English subtitles"},
		"several subtitles, no label":            {"ko", en, []string{" Multi-sub"}, "readable ko: Korean with English subtitles"},
		"several subtitles, origin unknown":      {"", en, []string{"en Multi-sub"}, "readable : "},
		"English subtitles on a Hindi copy":      {"hi", en, []string{"hi Multi-sub, English subs"}, "readable hi: Hindi with English subtitles"},
		"subtitles in another language":          {"ko", en, []string{" Multi-sub, French subs"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
		"dubbed":                                 {"ja", en, []string{"en Dubbed"}, "spoken en: Japanese, dubbed in English"},
		"English audio":                          {"ja", en, []string{"en English audio"}, "spoken en: Japanese, dubbed in English"},
		"Multi-audio":                            {"ja", en, []string{"en Multi-audio"}, "spoken en: Japanese, dubbed in English"},
		"dubbed in nobody says what":             {"ja", en, []string{" Dubbed"}, "doubtful ja: Japanese. Nobody says whether it has English sound or subtitles"},
		"the best copy wins":                     {"ja", en, []string{"en", "en Multi-sub", "en Dubbed"}, "spoken en: Japanese, dubbed in English"},
		"a French copy is no help":               {"ko", en, []string{"en", "fr Multi-audio"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
		"no copy for them":                       {"", en, []string{"fr"}, "lost fr: French. No English sound or subtitles in it"},
		"made in it, but only a French copy":     {"en", en, []string{"fr"}, "unknown : "},
		"the file has English sound":             {"ko", en, []string{"en; file ko en"}, "spoken en: Korean, dubbed in English"},
		"a file labelled French has it":          {"ko", en, []string{"fr; file fr en"}, "spoken en: Korean, dubbed in English"},
		"the file has English subtitles":         {"ko", en, []string{"en; file ko +en"}, "readable ko: Korean with English subtitles"},
		"the file has only forced ones":          {"ko", en, []string{"en Multi-sub; file ko +en!"}, "lost ko: Korean. No English sound or subtitles in it"},
		"the file has only pictures":             {"ko", en, []string{"en; file ko +en#"}, "lost ko: Korean. No English sound or subtitles in it"},
		"the file has some without a name":       {"ko", en, []string{"en; file ko +?"}, "unknown ko: Korean"},
		"the file beats Dubbed":                  {"ko", en, []string{"en Dubbed; file ko"}, "lost ko: Korean. No English sound or subtitles in it"},
		"the file beats what was thought":        {"", en, []string{"en; file tr"}, "lost tr: Turkish. No English sound or subtitles in it"},
		"sound without a name leaves the label":  {"ko", en, []string{"en Dubbed; file ?"}, "spoken en: Korean, dubbed in English"},
		"sound without a name, made in it":       {"en", en, []string{"en; file ?"}, "spoken en: "},
		"sound without a name, no subtitles":     {"ko", en, []string{"en Multi-sub; file ?"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
		"made in it, never lost":                 {"en", en, []string{"en; file fr"}, "unknown : "},
		"the provider heard Japanese":            {"", en, []string{"en; look ja"}, "doubtful ja: Japanese. Nobody says whether it has English sound or subtitles"},
		"the provider heard English":             {"ko", en, []string{"en; look en"}, "spoken en: Korean, dubbed in English"},
		"the provider hears one track of a dub":  {"ko", en, []string{"en Multi-audio; look ko"}, "spoken en: Korean, dubbed in English"},
		"a second language":                      {"ko", []string{"en", "ko"}, []string{"en"}, "spoken ko: "},
		"a French copy for the French":           {"en", []string{"fr"}, []string{"fr"}, "unknown : "}, // dubbed, most likely
		"with its original sound":                {"en", []string{"fr"}, []string{"fr Multi-sub, French subs"}, "readable en: English with French subtitles"},
		"Croatian for who understands the lists": {"hr", []string{"sh"}, []string{"sh"}, "spoken hr: "},
		"nobody knows their languages":           {"ko", nil, []string{"en"}, "unknown ko: "},
	} {
		title, facts := followed(c.copies...)
		title.Orig = c.made
		s := Follow(title, facts, c.langs)
		if got := grasp[s.Grasp] + " " + s.Lang + ": " + s.Say(c.langs, text.LangName); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}
