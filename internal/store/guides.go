package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Guide is a program guide beside the provider's own, and how fetching it has gone.
type Guide struct {
	ID      string
	Preset  string // one the server knows the address of
	Name    string
	URL     string // of any other; it may hold a password
	Home    bool   // the address somebody typed is inside the house
	Country string // "US" when it lists one country's channels
	On      bool
	Added   time.Time

	ETag, Modified string // as its server gave them
	Fetched, Due   int64  // when it last answered, and when to ask again
	Fails          int    // in a row
	Problem        string // a sentence, while the last attempt failed
}

const guideColumns = "id, preset, name, url, home, country, enabled, added, etag, modified, fetched, due, fails, problem"

// Guides lists them in the order they were added, which is the order they are preferred in.
func (s *Store) Guides(ctx context.Context) ([]Guide, error) {
	var out []Guide
	err := s.query(ctx, func(r *sql.Rows) error {
		var g Guide
		var added int64
		if err := r.Scan(&g.ID, &g.Preset, &g.Name, &g.URL, &g.Home, &g.Country, &g.On, &added, &g.ETag, &g.Modified, &g.Fetched, &g.Due, &g.Fails, &g.Problem); err != nil {
			return err
		}
		g.Added = time.Unix(added, 0)
		out = append(out, g)
		return nil
	}, "SELECT "+guideColumns+" FROM guides ORDER BY added, id")
	return out, err
}

// SaveGuide adds a guide or replaces everything about it.
func (s *Store) SaveGuide(ctx context.Context, g Guide) error {
	if g.Added.IsZero() {
		g.Added = s.now()
	}
	_, err := s.exec(ctx, "INSERT OR REPLACE INTO guides ("+guideColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		g.ID, g.Preset, g.Name, g.URL, g.Home, g.Country, g.On, g.Added.Unix(), g.ETag, g.Modified, g.Fetched, g.Due, g.Fails, g.Problem)
	return err
}

// GuideRead records how fetching a guide went. It changes nothing about a guide that was
// taken away in the meantime.
func (s *Store) GuideRead(ctx context.Context, g Guide) error {
	_, err := s.exec(ctx, "UPDATE guides SET etag = ?, modified = ?, fetched = ?, due = ?, fails = ?, problem = ? WHERE id = ?",
		g.ETag, g.Modified, g.Fetched, g.Due, g.Fails, g.Problem, g.ID)
	return err
}

// RemoveGuide takes a guide away. What people chose from it is kept, for when it returns.
func (s *Store) RemoveGuide(ctx context.Context, id string) error {
	return s.execOne(ctx, "DELETE FROM guides WHERE id = ?", id)
}

// GuideChoice is what a person decided a channel's listings come from. An empty Guide
// means that none of the extra guides has this channel.
type GuideChoice struct{ Guide, Channel string }

// GuideChoices maps channels to those decisions.
func (s *Store) GuideChoices(ctx context.Context) (map[string]GuideChoice, error) {
	out := map[string]GuideChoice{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var key string
		var c GuideChoice
		if err := r.Scan(&key, &c.Guide, &c.Channel); err != nil {
			return err
		}
		out[key] = c
		return nil
	}, "SELECT key, guide, channel FROM guide_choices")
	return out, err
}

// ChooseGuide keeps the decision for a channel.
func (s *Store) ChooseGuide(ctx context.Context, channel string, c GuideChoice, snap Snap) error {
	body, err := encodeSnap(snap)
	if err != nil {
		return err
	}
	if _, err := s.exec(ctx, "INSERT OR REPLACE INTO guide_choices (key, guide, channel, snap, at) VALUES (?, ?, ?, ?, ?)",
		s.Resolve(channel), c.Guide, c.Channel, body, s.now().Unix()); err != nil {
		return fmt.Errorf("store: guide choice: %w", err)
	}
	return nil
}

// ForgetGuide goes back to matching a channel by itself.
func (s *Store) ForgetGuide(ctx context.Context, channel string) error {
	_, err := s.exec(ctx, "DELETE FROM guide_choices WHERE key = ?", s.Resolve(channel))
	return err
}
