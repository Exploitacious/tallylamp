package copies

import (
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// listened are copies as followed writes them, and after a slash what the ear found in the file:
// "ko!" heard clearly twice, "ko" once, "-" nothing, "shown" or "shown:de" subtitles in the
// picture, "text" something else written there.
func listened(copies ...string) (*model.Title, func(*model.Copy) *model.Facts) {
	ears := make([]*model.Ear, len(copies))
	for i, c := range copies {
		rest, heard, ok := strings.Cut(c, "/")
		copies[i] = rest
		if !ok {
			continue
		}
		e := &model.Ear{}
		for _, w := range strings.Fields(heard) {
			switch {
			case w == "text":
				e.Text = true
			case strings.HasPrefix(w, "shown"):
				_, lang, _ := strings.Cut(w, ":")
				if e.Shown = lang; lang == "" {
					e.Shown = "en"
				}
			case w != "-":
				e.Heard, e.Sure = strings.CutSuffix(w, "!")
			}
		}
		ears[i] = e
	}
	t, facts := followed(copies...)
	return t, func(c *model.Copy) *model.Facts {
		f := facts(c)
		if i := int(c.Source[0] - 'a'); f != nil {
			f.Ear = ears[i]
		}
		return f
	}
}

func TestFollowByEar(t *testing.T) {
	grasp := map[Grasp]string{Lost: "lost", Doubtful: "doubtful", Unsure: "unknown", Readable: "readable", Heard: "spoken"}
	en := []string{"en"}
	for name, c := range map[string]struct {
		made   string
		langs  []string
		copies []string
		want   string
	}{
		"heard theirs":                           {"ko", en, []string{"en; file ?/en!"}, "spoken en: Korean, dubbed in English, by the sound of it"},
		"heard as made, which is theirs":         {"en", en, []string{"en; file ?/en!"}, "spoken en: "},
		"heard theirs, origin unknown":           {"", en, []string{"en; file ?/en!"}, "spoken en: "},
		"heard foreign twice, nothing written":   {"ko", en, []string{"en; file ?/ko!"}, "lost ko: Korean, by the sound of it. No English sound, and no subtitles seen in the picture"},
		"heard foreign once":                     {"ko", en, []string{"en; file ?/ko"}, "doubtful ko: Korean, by the sound of it. Nobody says whether it has English sound or subtitles"},
		"something is written":                   {"ko", en, []string{"en; file ?/ko! text"}, "doubtful ko: Korean, by the sound of it. Nobody says whether it has English sound or subtitles"},
		"subtitles in the picture":               {"ko", en, []string{"en; file ?/ko! shown"}, "readable ko: Korean, by the sound of it, with English subtitles in the picture"},
		"subtitles seen, nothing heard":          {"ko", en, []string{"en; file ?/- shown"}, "readable ko: Korean with English subtitles in the picture"},
		"subtitles seen, nothing at all known":   {"", en, []string{"; file ?/- shown"}, "readable : English subtitles in the picture"},
		"the file's subtitles come first":        {"ko", en, []string{"en; file ? +en/ko!"}, "readable ko: Korean, by the sound of it, with English subtitles"},
		"a track that may be theirs":             {"ko", en, []string{"en; file ? +?/ko!"}, "unknown ko: Korean, by the sound of it"},
		"a second sound track may be theirs":     {"ko", en, []string{"en; file ? ?/ko!"}, "doubtful ko: Korean, by the sound of it. Nobody says whether it has English sound or subtitles"},
		"heard nothing":                          {"ko", en, []string{"en; file ?/-"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
		"a household without English":            {"ko", []string{"de"}, []string{"; file ?/ko!"}, "doubtful ko: Korean, by the sound of it. Nobody says whether it has German sound or subtitles"},
		"not dubbed as the label says":           {"ko", en, []string{"en Dubbed; file ?/ko!"}, "lost ko: Korean, by the sound of it. No English sound, and no subtitles seen in the picture"},
		"once is not enough against the label":   {"ko", en, []string{"en Dubbed; file ?/ko"}, "spoken en: Korean, dubbed in English"},
		"a German copy that speaks French":       {"ko", []string{"de", "en"}, []string{"de; file ?/fr"}, "doubtful fr: French, by the sound of it. Nobody says whether it has German sound or subtitles"},
		"made in it, never lost":                 {"en", en, []string{"en; file ?/fr!"}, "unknown : "},
		"the header beats the ear":               {"ko", en, []string{"en; file ja/en!"}, "lost ja: Japanese. No English sound or subtitles in it"},
		"heard before a header was read: no use": {"ko", en, []string{"en; look ?/en!"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
		"a French label, English heard":          {"ko", en, []string{"fr; file ?/en!"}, "spoken en: Korean, dubbed in English, by the sound of it"},
		"a French label, subtitles seen":         {"ko", en, []string{"fr; file ?/fr! shown"}, "readable fr: French, by the sound of it, with English subtitles in the picture"},
		"the best copy wins":                     {"ko", en, []string{"en; file ?/ko!", "en"}, "doubtful ko: Korean. Nobody says whether it has English sound or subtitles"},
	} {
		title, facts := listened(c.copies...)
		title.Orig = c.made
		s := Follow(title, facts, c.langs)
		if got := grasp[s.Grasp] + " " + s.Lang + ": " + s.Say(c.langs, text.LangName); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}

// What was heard stays with the file through later headers, and goes with another file.
func TestMergeKeepsWhatWasHeard(t *testing.T) {
	ear := &model.Ear{Heard: "ko", Sure: true, Bytes: 1000}
	old := &model.Facts{From: model.FromFile, Video: "h264", Audio: []model.Sound{{Codec: "aac"}}, Bytes: 1000, Ear: ear}
	header := model.Facts{From: model.FromFile, Video: "h264", Audio: []model.Sound{{Codec: "aac"}}, Bytes: 1000}
	for name, c := range map[string]struct {
		now  model.Facts
		kept bool
	}{
		"the same file again":                                {header, true},
		"a header without a length, as a show's row gets it": {func() model.Facts { f := header; f.Bytes = 0; return f }(), true},
		"the provider's word":                                {model.Facts{From: model.FromProvider, Video: "h264"}, true},
		"nothing":                                            {model.Facts{From: model.FromFile}, true},
		"another file":                                       {func() model.Facts { f := header; f.Bytes = 1001; return f }(), false},
	} {
		if got := Merge(old, c.now); (got.Ear != nil) != c.kept {
			t.Errorf("%s: %+v", name, got.Ear)
		}
	}
	// A row without a length keeps what its first episode was heard to be.
	row := &model.Facts{From: model.FromFile, Video: "h264", Ear: &model.Ear{Heard: "ko"}}
	if got := Merge(row, header); got.Ear == nil {
		t.Error("lost on a show's row")
	}
}

// Subtitles that are part of the picture count and are said to be there.
func TestWordsOfSubtitlesInThePicture(t *testing.T) {
	f := &model.Facts{From: model.FromFile, Video: "h264", Audio: []model.Sound{{Codec: "aac"}}, Ear: &model.Ear{Shown: "en"}}
	w := Wish{Languages: []string{"en"}, Text: "en"}
	if got := Line(f, nil, w, text.LangName); !strings.Contains(got, "English subtitles in the picture") {
		t.Error(got)
	}
	if got := TextWords(f, nil, w, text.LangName); got != "English in the picture" {
		t.Error(got)
	}
	if !HasText(f, nil, "en") || HasText(f, nil, "de") {
		t.Error("which language is in the picture")
	}
	f.Text = []model.Words{{Lang: "en"}}
	if got := Line(f, nil, w, text.LangName); strings.Contains(got, "in the picture") {
		t.Error("it has a track of its own:", got)
	}
}
