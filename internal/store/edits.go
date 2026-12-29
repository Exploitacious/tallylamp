package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// ---- channels, for the whole house ----

// Logos a channel can have beside its own: none, that of another channel (its key), or a
// picture the server keeps (OwnLogo and the picture's id).
const (
	NoLogo  = "none"
	OwnLogo = "own:"
)

// ChannelEdit is what the house decided about a channel. What is zero is as the lists have it.
type ChannelEdit struct {
	Key    string
	Name   string
	Number int
	Logo   string // NoLogo, a channel's key, or OwnLogo and an id
	Shift  int64  // seconds its listings are moved by
	Locked bool
	Snap   Snap
	At     int64
}

// Empty reports that nothing is different.
func (e ChannelEdit) Empty() bool {
	return e.Name == "" && e.Number == 0 && e.Logo == "" && e.Shift == 0 && !e.Locked
}

// Over is what is left of the changes of two channels when the lists make one of them: this one's, and the
// other's where this one says nothing. A lock of either holds, or a reading of the lists would open it.
func (e ChannelEdit) Over(o ChannelEdit) ChannelEdit {
	e.Name, e.Number, e.Logo, e.Shift = cmp.Or(e.Name, o.Name), cmp.Or(e.Number, o.Number), cmp.Or(e.Logo, o.Logo), cmp.Or(e.Shift, o.Shift)
	e.Locked, e.At = e.Locked || o.Locked, max(e.At, o.At)
	e.Snap.Title = cmp.Or(e.Snap.Title, o.Snap.Title)
	e.Snap.Sources = slices.Clone(e.Snap.Sources)
	for _, src := range o.Snap.Sources {
		if !slices.Contains(e.Snap.Sources, src) {
			e.Snap.Sources = append(e.Snap.Sources, src)
		}
	}
	return e
}

// ChannelChange changes some of it. What is nil stays; a zero is the lists' own again.
type ChannelChange struct {
	Key    string
	Snap   Snap
	Name   *string
	Number *int
	Logo   *string
	Shift  *int64
	Locked *bool
}

const channelEditCols = "SELECT key, name, number, logo, shift, locked, snap, at FROM channel_edits"

func (e *ChannelEdit) scan(row interface{ Scan(...any) error }) error {
	var snap string
	err := row.Scan(&e.Key, &e.Name, &e.Number, &e.Logo, &e.Shift, &e.Locked, &snap, &e.At)
	if err == nil {
		e.Snap, err = decodeSnap(snap)
	}
	return err
}

// ChannelEdits lists what the house decided about its channels, those that are in no list just
// now included.
func (s *Store) ChannelEdits(ctx context.Context) ([]ChannelEdit, error) {
	var out []ChannelEdit
	err := s.query(ctx, func(r *sql.Rows) error {
		var e ChannelEdit
		err := e.scan(r)
		out = append(out, e)
		return err
	}, channelEditCols+" ORDER BY key")
	return out, err
}

// ChangeChannels changes channels, all or none. An own number belongs to one channel: whoever had
// it loses it, and lost says who that was. A picture nobody has any more is forgotten.
func (s *Store) ChangeChannels(ctx context.Context, list []ChannelChange) (lost []ChannelEdit, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) (err error) {
		lost, err = s.changeChannels(ctx, tx, list)
		return err
	})
	return lost, err
}

// channelEdit reads what is different about one channel, a row of nothing when that is nothing.
func channelEdit(ctx context.Context, tx *sql.Tx, key string) (ChannelEdit, error) {
	e := ChannelEdit{Key: key}
	if err := e.scan(tx.QueryRowContext(ctx, channelEditCols+" WHERE key = ?", key)); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return e, fmt.Errorf("store: a channel's changes: %w", err)
	}
	return e, nil
}

const putChannel = "INSERT OR REPLACE INTO channel_edits (key, name, number, logo, shift, locked, snap, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)"

func putChannelEdit(ctx context.Context, tx *sql.Tx, e ChannelEdit) error {
	snap, err := encodeSnap(e.Snap)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, putChannel,
		e.Key, e.Name, e.Number, e.Logo, e.Shift, e.Locked, snap, e.At); err != nil {
		return fmt.Errorf("store: a channel's changes: %w", err)
	}
	return nil
}

// joinEdits makes one row of what was changed about two channels that are one now, under the new key.
func joinEdits(ctx context.Context, tx *sql.Tx, old, nw string) error {
	was, err := channelEdit(ctx, tx, old)
	if err != nil || was.Empty() {
		return err
	}
	now, err := channelEdit(ctx, tx, nw)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM channel_edits WHERE key = ?", old); err != nil {
		return fmt.Errorf("store: a channel's changes: %w", err)
	}
	return putChannelEdit(ctx, tx, now.Over(was))
}

// shareEdits is for a channel that the lists have made several of. Which of them its name was meant for nobody
// can say, but a lock goes to every one, and so does its place in a group of the house. Its own rows stay,
// for what was recorded under its key, and keep only the sources still there: this is done once, and a lock that somebody
// takes off one of the parts later stays off. more says that something was changed.
func (s *Store) shareEdits(ctx context.Context, tx *sql.Tx, key string, parts map[string][]model.SourceID) (more bool, err error) {
	// A favorite or an old recording can remember the split after the lock and the group have
	// already followed it. Only spread the rows still saved with each decision.
	split := func(sources []model.SourceID) map[string][]model.SourceID {
		if len(parts[key]) == 0 {
			return parts
		}
		out := map[string][]model.SourceID{}
		for part, rows := range parts {
			for _, src := range rows {
				if slices.Contains(sources, src) {
					out[part] = append(out[part], src)
				}
			}
		}
		if len(out[key]) == 0 || len(out) < 2 {
			return nil
		}
		return out
	}
	e, err := channelEdit(ctx, tx, key)
	if err != nil {
		return false, err
	}
	if parts := split(e.Snap.Sources); e.Locked && len(e.Snap.Sources) > 0 && len(parts) > 0 {
		for part, sources := range parts {
			if part == key {
				continue
			}
			p, err := channelEdit(ctx, tx, part)
			if err != nil {
				return false, err
			}
			p = p.Over(ChannelEdit{Locked: true, At: s.now().Unix(), Snap: Snap{Title: e.Snap.Title, Sources: sources}})
			if err := putChannelEdit(ctx, tx, p); err != nil {
				return false, err
			}
		}
		e.Snap.Sources, more = parts[key], true
		if err := putChannelEdit(ctx, tx, e); err != nil {
			return false, err
		}
	}
	type place struct {
		group int64
		pos   int
		snap  Snap
	}
	var in []place
	rows, err := tx.QueryContext(ctx, "SELECT grp, pos, snap FROM house_group_items WHERE key = ?", key)
	if err != nil {
		return false, fmt.Errorf("store: a group's channels: %w", err)
	}
	for rows.Next() {
		var p place
		var snap string
		if err = rows.Scan(&p.group, &p.pos, &snap); err == nil {
			p.snap, err = decodeSnap(snap)
		}
		if err != nil {
			break
		}
		if len(p.snap.Sources) > 0 {
			in = append(in, p)
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return false, fmt.Errorf("store: a group's channels: %w", err)
	}
	for _, p := range in {
		parts := split(p.snap.Sources)
		if len(parts) == 0 {
			continue
		}
		put := func(key string, sources []model.SourceID) error {
			p.snap.Sources = sources
			snap, err := encodeSnap(p.snap)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO house_group_items (grp, key, pos, snap) VALUES (?, ?, ?, ?) ON CONFLICT (grp, key) DO UPDATE SET snap = excluded.snap",
				p.group, key, p.pos, snap); err != nil {
				return fmt.Errorf("store: a group's channels: %w", err)
			}
			return nil
		}
		for part, sources := range parts {
			if part == key {
				continue
			}
			if err := put(part, sources); err != nil {
				return false, err
			}
		}
		if err := put(key, parts[key]); err != nil {
			return false, err
		}
		more = true
	}
	return more, nil
}

func (s *Store) changeChannels(ctx context.Context, tx *sql.Tx, list []ChannelChange) (lost []ChannelEdit, err error) {
	// Thousands may change at once, and everybody else who writes waits meanwhile, so what there is is read once and not
	// looked for in the table for each of them.
	all, whose := map[string]ChannelEdit{}, map[int]string{}
	rows, err := tx.QueryContext(ctx, channelEditCols)
	if err != nil {
		return nil, fmt.Errorf("store: channels' changes: %w", err)
	}
	for rows.Next() && err == nil {
		var e ChannelEdit
		if err = e.scan(rows); err == nil {
			if all[e.Key] = e; e.Number > 0 {
				whose[e.Number] = e.Key
			}
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("store: channels' changes: %w", err)
	}
	put, err := tx.PrepareContext(ctx, putChannel)
	if err != nil {
		return nil, fmt.Errorf("store: channels' changes: %w", err)
	}
	defer put.Close()
	now := s.now().Unix()
	keep := func(e ChannelEdit) error {
		all[e.Key] = e
		snap, err := encodeSnap(e.Snap)
		if err != nil {
			return err
		}
		if _, err := put.ExecContext(ctx, e.Key, e.Name, e.Number, e.Logo, e.Shift, e.Locked, snap, e.At); err != nil {
			return fmt.Errorf("store: a channel's changes: %w", err)
		}
		return nil
	}
	for _, c := range list {
		key := s.Resolve(c.Key)
		had := all[key]
		e := had
		e.Key, e.At = key, now
		set(&e.Name, c.Name)
		set(&e.Number, c.Number)
		set(&e.Logo, c.Logo)
		set(&e.Shift, c.Shift)
		set(&e.Locked, c.Locked)
		if c.Snap.Title != "" {
			e.Snap = c.Snap
		}
		if e.Number != had.Number {
			if whose[had.Number] == key {
				delete(whose, had.Number)
			}
			if other, taken := whose[e.Number]; taken && e.Number > 0 {
				o := all[other]
				lost = append(lost, o)
				o.Number = 0
				if err := keep(o); err != nil {
					return nil, err
				}
			}
			if e.Number > 0 {
				whose[e.Number] = key
			}
		}
		if err := keep(e); err != nil {
			return nil, err
		}
	}
	return lost, tidyChannels(ctx, tx)
}

// tidyChannels takes away what is as the lists have it again, a channel that lost nothing but its number among them, and
// the pictures no channel has.
func tidyChannels(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM channel_edits WHERE name = '' AND number = 0 AND logo = '' AND shift = 0 AND locked = 0"); err != nil {
		return fmt.Errorf("store: a channel's changes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM pictures WHERE '"+OwnLogo+"' || id NOT IN (SELECT logo FROM channel_edits)"); err != nil {
		return fmt.Errorf("store: old pictures: %w", err)
	}
	return nil
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

// KeepPicture keeps a picture and gives it to channels as their logo, in one step: one that no
// channel has is forgotten.
func (s *Store) KeepPicture(ctx context.Context, id string, body []byte, list []ChannelChange) (lost []ChannelEdit, err error) {
	logo := OwnLogo + id
	list = slices.Clone(list)
	for i := range list {
		list[i].Logo = &logo
	}
	err = s.tx(ctx, func(tx *sql.Tx) (err error) {
		if _, err := tx.ExecContext(ctx, "INSERT INTO pictures (id, body, at) VALUES (?, ?, ?) ON CONFLICT (id) DO NOTHING", id, body, s.now().Unix()); err != nil {
			return fmt.Errorf("store: a picture: %w", err)
		}
		lost, err = s.changeChannels(ctx, tx, list)
		return err
	})
	return lost, err
}

// Picture is one of the pictures the server keeps.
func (s *Store) Picture(ctx context.Context, id string) ([]byte, error) {
	var body []byte
	err := s.row(ctx, "SELECT body FROM pictures WHERE id = ?", []any{id}, &body)
	return body, err
}

// ---- groups, for the whole house ----

// GroupEdit is what the house decided about one of the lists of channels that are there by
// themselves: a provider's group, a kind of channel, a country.
type GroupEdit struct {
	Key     string // its scope: "group:USA | NEWS", "news"
	Name    string // "": its own
	Locked  bool
	Members []Member // its channels at the last reading, and those that are away since
}

// Member is a channel of a list, by its key and by the rows it was made of.
type Member struct {
	Key     string           `json:"k"`
	Sources []model.SourceID `json:"s,omitempty"`
}

const groupEditCols = "SELECT key, name, locked, members FROM group_edits"

func (e *GroupEdit) scan(row interface{ Scan(...any) error }) error {
	var members string
	err := row.Scan(&e.Key, &e.Name, &e.Locked, &members)
	if err == nil {
		err = json.Unmarshal([]byte(members), &e.Members)
	}
	return err
}

// GroupEdits lists them.
func (s *Store) GroupEdits(ctx context.Context) ([]GroupEdit, error) {
	var out []GroupEdit
	err := s.query(ctx, func(r *sql.Rows) error {
		var e GroupEdit
		err := e.scan(r)
		out = append(out, e)
		return err
	}, groupEditCols+" ORDER BY key")
	return out, err
}

func groupEdit(ctx context.Context, tx *sql.Tx, key string) (GroupEdit, error) {
	e := GroupEdit{Key: key}
	if err := e.scan(tx.QueryRowContext(ctx, groupEditCols+" WHERE key = ?", key)); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return e, fmt.Errorf("store: a group's changes: %w", err)
	}
	return e, nil
}

// putGroupEdit writes one, or takes its row away when nothing is different.
func (s *Store) putGroupEdit(ctx context.Context, tx *sql.Tx, e GroupEdit) error {
	q, args := "DELETE FROM group_edits WHERE key = ?", []any{e.Key}
	if e.Name != "" || e.Locked {
		if e.Members == nil {
			e.Members = []Member{}
		}
		members, err := json.Marshal(e.Members)
		if err != nil {
			return fmt.Errorf("store: a group's channels: %w", err)
		}
		q, args = "INSERT OR REPLACE INTO group_edits (key, name, locked, members, at) VALUES (?, ?, ?, ?, ?)",
			[]any{e.Key, e.Name, e.Locked, string(members), s.now().Unix()}
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("store: a group's changes: %w", err)
	}
	return nil
}

// EditGroup changes one of them. What is nil stays; an empty name is its own again.
func (s *Store) EditGroup(ctx context.Context, key string, name *string, locked *bool) error {
	return s.tx(ctx, func(tx *sql.Tx) (err error) {
		e, err := groupEdit(ctx, tx, key)
		if err != nil {
			return err
		}
		if id, own := IsHouseGroup(key); own {
			_, was, err := groupNow(ctx, tx, id)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			defer func() { err = cmp.Or(err, groupWrote(ctx, tx, id, was)) }()
		}
		set(&e.Name, name)
		set(&e.Locked, locked)
		return s.putGroupEdit(ctx, tx, e)
	})
}

// FollowGroup keeps which channels are in a list that the house changed, and under which key it is now: the
// provider may have given it another name. Where that one was changed as well, one is made of the two.
func (s *Store) FollowGroup(ctx context.Context, was, now string, members []Member) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		e, err := groupEdit(ctx, tx, was)
		if err != nil || e.Name == "" && !e.Locked { // somebody took it back a moment ago
			return err
		}
		if now != was {
			if _, err := tx.ExecContext(ctx, "DELETE FROM group_edits WHERE key = ?", was); err != nil {
				return fmt.Errorf("store: a group's changes: %w", err)
			}
			at, err := groupEdit(ctx, tx, now)
			if err != nil {
				return err
			}
			e = GroupEdit{Key: now, Name: cmp.Or(at.Name, e.Name), Locked: at.Locked || e.Locked}
		}
		e.Members = members
		return s.putGroupEdit(ctx, tx, e)
	})
}

// HouseGroups lists the groups the house made itself, oldest first.
func (s *Store) HouseGroups(ctx context.Context) ([]List, error) {
	return s.lists(ctx, `SELECT l.id, l.name, i.key, i.snap FROM house_groups l LEFT JOIN house_group_items i ON i.grp = l.id
		ORDER BY l.id, i.pos, i.key`)
}

// HouseGroupChange changes a group of the house. What is nil stays.
type HouseGroupChange struct {
	Name *string
	Set  []Item // when it is not nil: its channels from now on, in this order
	Add  []Item // behind the others, but for those it has
	Drop []string
}

// SaveHouseGroup makes a group (id 0) or changes one, and returns its id.
func (s *Store) SaveHouseGroup(ctx context.Context, id int64, c HouseGroupChange) (int64, error) {
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		var was string
		if id == 0 {
			id, err = newHouseGroup(ctx, tx, *cmp.Or(c.Name, new(string)), s.now().Unix())
			if err != nil {
				return err
			}
		} else if _, was, err = groupNow(ctx, tx, id); err != nil {
			return err
		}
		defer func() { err = cmp.Or(err, groupWrote(ctx, tx, id, was)) }()
		if c.Name != nil {
			if _, err := tx.ExecContext(ctx, "UPDATE house_groups SET name = ? WHERE id = ?", *c.Name, id); err != nil {
				return fmt.Errorf("store: a group's name: %w", err)
			}
		}
		if c.Set != nil {
			if _, err := tx.ExecContext(ctx, "DELETE FROM house_group_items WHERE grp = ?", id); err != nil {
				return fmt.Errorf("store: a group's channels: %w", err)
			}
		}
		for _, key := range c.Drop {
			if _, err := tx.ExecContext(ctx, "DELETE FROM house_group_items WHERE grp = ? AND key = ?", id, s.Resolve(key)); err != nil {
				return fmt.Errorf("store: a group's channels: %w", err)
			}
		}
		return s.addItems(ctx, tx, "house_group_items", "grp", id, slices.Concat(c.Set, c.Add))
	})
	return id, err
}

func newHouseGroup(ctx context.Context, tx *sql.Tx, name string, at int64) (int64, error) {
	res, err := tx.ExecContext(ctx, "INSERT INTO house_groups (name, created) VALUES (?, ?)", name, at)
	if err != nil {
		return 0, fmt.Errorf("store: a group: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: a group: %w", err)
	}
	return id, nil
}

// addItems puts channels behind those a list has. One that is there already keeps its place.
// The names of the table and its column are constants, never input.
func (s *Store) addItems(ctx context.Context, tx *sql.Tx, table, owner string, id int64, items []Item) error {
	var last int
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(pos), -1) FROM "+table+" WHERE "+owner+" = ?", id).Scan(&last); err != nil {
		return fmt.Errorf("store: a list's channels: %w", err)
	}
	for i, it := range items {
		snap, err := encodeSnap(it.Snap)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO "+table+" ("+owner+", key, pos, snap) VALUES (?, ?, ?, ?)", id, s.Resolve(it.Key), last+1+i, snap); err != nil {
			return fmt.Errorf("store: a list's channels: %w", err)
		}
	}
	return nil
}

// DeleteHouseGroup removes a group. Its channels stay where else they are. A stamp is compared as in DeleteList.
func (s *Store) DeleteHouseGroup(ctx context.Context, id int64, stamp string) (name string, err error) {
	return name, s.tx(ctx, func(tx *sql.Tx) error {
		key := houseGroup(id)
		if stamp != "" {
			had, now, err := groupNow(ctx, tx, id)
			if err != nil {
				return err
			}
			if name = had; model.Changed(ctx, "group/"+key, stamp, now) {
				return ErrStale
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM group_edits WHERE key = ?", key); err != nil {
			return fmt.Errorf("store: a group: %w", err)
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM house_groups WHERE id = ?", id)
		if err != nil {
			return fmt.Errorf("store: a group: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(ErrNotFound, err)
		}
		return nil
	})
}

func houseGroup(id int64) string { return "house:" + strconv.FormatInt(id, 10) }

// groupNow reads a household group's name and stamp inside a transaction.
func groupNow(ctx context.Context, tx *sql.Tx, id int64) (name, stamp string, err error) {
	l, err := listNow(ctx, tx, "SELECT l.name, i.key FROM house_groups l LEFT JOIN house_group_items i ON i.grp = l.id WHERE l.id = ? ORDER BY i.pos, i.key", id)
	if err != nil {
		return "", "", err
	}
	e, err := groupEdit(ctx, tx, houseGroup(id))
	return l.Name, l.Stamp(e.Locked), err
}

// groupWrote remembers what a write made of a household group, for a deletion that follows (model.Wrote). A new one
// (was "") has nothing to follow.
func groupWrote(ctx context.Context, tx *sql.Tx, id int64, was string) error {
	if was == "" {
		return nil
	}
	_, now, err := groupNow(ctx, tx, id)
	if err == nil {
		model.Wrote(ctx, "group/"+houseGroup(id), was, now)
	}
	return err
}

// ---- one person's own lists, many channels at once ----

// AddToList puts channels behind those a person's list has, and takes some out.
func (s *Store) AddToList(ctx context.Context, profile string, id int64, add []Item, drop []string) error {
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT id FROM lists WHERE id = ? AND profile = ?", id, profile).Scan(&id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("store: a list: %w", err)
		}
		return noting(ctx, tx, profile, id, func() error {
			for _, key := range drop {
				if _, err := tx.ExecContext(ctx, "DELETE FROM list_items WHERE list = ? AND key = ?", id, s.Resolve(key)); err != nil {
					return fmt.Errorf("store: a list's channels: %w", err)
				}
			}
			return s.addItems(ctx, tx, "list_items", "list", id, add)
		})
	}))
}

// HideMany hides or brings back many things at once, all or none.
func (s *Store) HideMany(ctx context.Context, profile string, items []Item, on bool) error {
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error { return s.hideMany(ctx, tx, profile, items, on) }))
}

func (s *Store) hideMany(ctx context.Context, tx *sql.Tx, profile string, items []Item, on bool) error {
	for _, it := range items {
		key, q, args := s.Resolve(it.Key), "DELETE FROM hidden WHERE profile = ? AND key = ?", []any(nil)
		if args = []any{profile, key}; on {
			snap, err := encodeSnap(it.Snap)
			if err != nil {
				return err
			}
			q, args = "INSERT OR IGNORE INTO hidden (profile, key, snap, added) VALUES (?, ?, ?, ?)", append(args, snap, s.now().Unix())
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("store: hidden: %w", err)
		}
	}
	return nil
}

// ---- how one person sorts a list ----

// ByHand is the sort of a list that somebody put in order themselves.
const ByHand = "hand"

// Sorts are how a person sorts the lists of the guide, by scope, and the keys of those they put
// in order by hand.
func (s *Store) Sorts(ctx context.Context, profile string) (by map[string]string, hand map[string][]string, err error) {
	by, hand = map[string]string{}, map[string][]string{}
	err = s.query(ctx, func(r *sql.Rows) error {
		var scope, sort string
		err := r.Scan(&scope, &sort)
		by[scope] = sort
		return err
	}, "SELECT scope, sort FROM scope_sorts WHERE profile = ?", profile)
	if err != nil {
		return nil, nil, err
	}
	err = s.query(ctx, func(r *sql.Rows) error {
		var scope, key string
		err := r.Scan(&scope, &key)
		hand[scope] = append(hand[scope], key)
		return err
	}, "SELECT scope, key FROM scope_items WHERE profile = ? ORDER BY scope, pos, key", profile)
	return by, hand, err
}

// SetSort keeps how a person sorts a list, "" for its own order. keys, when they are not nil, are
// the order they made by hand; it stays when they sort by something else for a while.
func (s *Store) SetSort(ctx context.Context, profile, scope, sort string, keys []string) error {
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error {
		q, args := "INSERT OR REPLACE INTO scope_sorts (profile, scope, sort) VALUES (?, ?, ?)", []any{profile, scope, sort}
		if sort == "" {
			q, args = "DELETE FROM scope_sorts WHERE profile = ? AND scope = ?", args[:2]
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("store: a list's order: %w", err)
		}
		if keys == nil {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM scope_items WHERE profile = ? AND scope = ?", profile, scope); err != nil {
			return fmt.Errorf("store: a list's order: %w", err)
		}
		for i, k := range keys {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO scope_items (profile, scope, key, pos) VALUES (?, ?, ?, ?)", profile, scope, s.Resolve(k), i); err != nil {
				return fmt.Errorf("store: a list's order: %w", err)
			}
		}
		return nil
	}))
}

// RecentChannels are the channels a person watched last, newest first.
func (s *Store) RecentChannels(ctx context.Context, profile string, limit int) ([]string, error) {
	var out []string
	err := s.query(ctx, func(r *sql.Rows) error {
		var key string
		err := r.Scan(&key)
		out = append(out, key)
		return err
	}, "SELECT key FROM history WHERE profile = ? AND key >= 'c:' AND key < 'c;' GROUP BY key ORDER BY MAX(at) DESC, key LIMIT ?", profile, limit)
	return out, err
}

// ---- what somebody brings along from another app ----

// Brought is what was in another app, matched with what is here.
type Brought struct {
	Favorites []Item // in their order there
	Hidden    []Item // channels and "group:<name>"
	Lists     []List // new ones, or more channels for one of the same name
}

// Bring adds it to what a person has, all or none. What they had stays, and favorites stay in front.
func (s *Store) Bring(ctx context.Context, profile string, b Brought) error {
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error {
		var last int
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(pos), 0) FROM favorites WHERE profile = ?", profile).Scan(&last); err != nil {
			return fmt.Errorf("store: favorites: %w", err)
		}
		for i, it := range b.Favorites {
			snap, err := encodeSnap(it.Snap)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO favorites (profile, key, pos, snap, added) VALUES (?, ?, ?, ?, ?)",
				profile, s.Resolve(it.Key), last+1+i, snap, s.now().Unix()); err != nil {
				return fmt.Errorf("store: favorites: %w", err)
			}
		}
		if err := s.hideMany(ctx, tx, profile, b.Hidden, true); err != nil {
			return err
		}
		for _, l := range b.Lists {
			var id int64
			switch err := tx.QueryRowContext(ctx, "SELECT id FROM lists WHERE profile = ? AND name = ? ORDER BY id LIMIT 1", profile, l.Name).Scan(&id); {
			case errors.Is(err, sql.ErrNoRows):
				res, err := tx.ExecContext(ctx, "INSERT INTO lists (profile, name, created) VALUES (?, ?, ?)", profile, l.Name, s.now().Unix())
				if err != nil {
					return fmt.Errorf("store: a list: %w", err)
				}
				if id, err = res.LastInsertId(); err != nil {
					return fmt.Errorf("store: a list: %w", err)
				}
			case err != nil:
				return fmt.Errorf("store: a list: %w", err)
			}
			if err := s.addItems(ctx, tx, "list_items", "list", id, l.Items); err != nil {
				return err
			}
		}
		return nil
	}))
}

// ---- a grown-up's PIN on a screen ----

// UntilStart stands for a time that ends when the app starts again.
const UntilStart = -1

// Locks is how a screen asks for a grown-up's PIN.
type Locks struct {
	Minutes  int  // how long a right one opens what is locked; 0: that once, UntilStart: until the app starts again
	Start    bool // the app itself waits for one
	Settings bool // and so do the settings
}

// Opened is what a right PIN has opened on a screen. Times are unix seconds.
type Opened struct {
	Until    int64  // what is locked; UntilStart: until the app starts again
	Key      string // or this one channel
	KeyUntil int64
	Door     int64 // the settings; UntilStart as above
	Closed   bool  // the app has started and waits for a PIN
}

// SetLocks keeps how a screen asks.
func (s *Store) SetLocks(ctx context.Context, screen string, l Locks) error {
	_, err := s.exec(ctx, "INSERT OR REPLACE INTO screen_locks (screen, minutes, at_start, settings) VALUES (?, ?, ?, ?)", screen, l.Minutes, l.Start, l.Settings)
	return err
}

// SetOpened keeps what is open on a screen.
func (s *Store) SetOpened(ctx context.Context, screen string, o Opened) error {
	return s.execOne(ctx, "UPDATE devices SET open_until = ?, open_key = ?, open_key_until = ?, door_until = ?, closed = ? WHERE id = ?",
		o.Until, o.Key, o.KeyUntil, o.Door, o.Closed, screen)
}

const asksPIN = `EXISTS (SELECT 1 FROM channel_edits WHERE locked <> 0) OR EXISTS (SELECT 1 FROM group_edits WHERE locked <> 0)
		OR EXISTS (SELECT 1 FROM screen_locks l JOIN devices d ON d.id = l.screen WHERE l.at_start <> 0 OR l.settings <> 0)`

// AsksPIN reports whether anything asks for a grown-up's PIN: the house locked a channel or a
// group, or a screen that is signed in asks at its start or for its settings.
func (s *Store) AsksPIN(ctx context.Context) (bool, error) {
	var n int
	err := s.row(ctx, "SELECT "+asksPIN, nil, &n)
	return n != 0, err
}

// IsHouseGroup takes "house:4" apart.
func IsHouseGroup(scope string) (id int64, ok bool) {
	rest, ok := strings.CutPrefix(scope, "house:")
	if !ok {
		return 0, false
	}
	_, err := fmt.Sscanf(rest, "%d", &id)
	return id, err == nil && id > 0 && fmt.Sprint(id) == rest
}
