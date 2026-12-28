package browse

// What a person said of something is the same wherever it is shown: also on a card that was made for nobody in
// particular, such as the history and what another screen plays, or from what was kept of it.

import (
	"context"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Mark implements api.ProgramView: it puts this person's marks on cards, and their places on those without one.
func (b *Browse) Mark(ctx context.Context, who model.Viewer, cards []*api.Card) error {
	if len(cards) == 0 {
		return nil
	}
	v, err := b.view(ctx, who)
	if err != nil {
		return err
	}
	for _, c := range cards {
		v.mark(ctx, c)
	}
	return v.placed(ctx, cards)
}

func (v *view) mark(ctx context.Context, c *api.Card) {
	said := api.Card{Key: v.s.Resolve(v.b.st.Resolve(c.Key))}
	found := false
	// A recording has one mark, and is not looked for among all of them to learn it.
	if !strings.HasPrefix(said.Key, "r:") {
		var card api.Card
		if card, found = v.card(ctx, said.Key); found {
			said = card
		}
	}
	if !found {
		v.marked(&said)
	}
	c.Fav, c.Listed, c.Seen, c.Taste = said.Fav, said.Listed, said.Seen, said.Taste
}

// marked goes by what this person saved alone: for what the catalog has nothing of.
func (v *view) marked(c *api.Card) {
	c.Fav, c.Listed, c.Seen, c.Taste = v.p.fav[c.Key] || v.p.followed[c.Key], v.p.listed[c.Key], v.p.marks[c.Key].Seen, v.said(c.Key)
}

// said is what they said about a film or a show: "more", "less" or nothing.
func (v *view) said(key string) string {
	less, ok := v.p.verdicts[key]
	switch {
	case !ok:
		return ""
	case less:
		return "less"
	}
	return "more"
}
