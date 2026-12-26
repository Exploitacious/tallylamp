package catalog

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Only the first episode of a row is listened to. What was heard there holds for the others.
func TestAnEpisodeGoesByWhatWasHeardInItsRow(t *testing.T) {
	ear := &model.Ear{Heard: "en", Sure: true}
	nameless := &model.Facts{From: model.FromFile, Video: "h264", Audio: []model.Sound{{Codec: "aac"}}}
	named := &model.Facts{From: model.FromProvider, Video: "h264", Audio: []model.Sound{{Codec: "aac", Lang: "ru"}}}
	c := &Catalog{}
	c.formats.of = map[model.SourceID]*model.Facts{
		"series:1":  {From: model.FromFile, Video: "h264", Audio: nameless.Audio, Ear: ear},
		"episode:2": nameless,
		"episode:3": named,
	}
	for _, x := range []struct {
		name  string
		copy  model.Copy
		heard bool
		whole bool
	}{
		{"its header names nothing", model.Copy{Source: "episode:2", Of: "series:1"}, true, true},
		{"never opened", model.Copy{Source: "episode:4", Of: "series:1"}, true, false},
		{"its header names a language", model.Copy{Source: "episode:3", Of: "series:1"}, false, false},
		{"of a row that was not listened to", model.Copy{Source: "episode:5", Of: "series:9"}, false, false},
	} {
		f := c.EpisodeFacts(&x.copy)
		if got := f != nil && f.Ear == ear; got != x.heard || f.Whole() != x.whole {
			t.Errorf("%s: %+v", x.name, f)
		}
	}
	if nameless.Ear != nil {
		t.Error("what is known of an episode was changed")
	}
}
