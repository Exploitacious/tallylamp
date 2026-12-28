package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// A restore makes every profile anew and no file holds what this server gave a browser or a program. It stays
// for everybody the file still has, goes with whoever it does not have, and a file that is refused changes nothing.
func TestAnImportKeepsWhatThisServerGaveItsPeople(t *testing.T) {
	s, _ := open(t)
	for i, id := range []string{"kim", "lee"} {
		screen := "screen-" + id
		ok(t, s.CreateProfile(ctx, Profile{ID: id, Name: id, Kind: Adult, Color: "a", PINHash: "pin-of-" + id}))
		ok(t, s.CreateDevice(ctx, Device{ID: screen, Name: screen, Kind: "desktop", Trust: TrustShared, Profile: id}, []byte{byte(i)}))
		ok(t, s.SavePush(ctx, Push{Screen: screen, Profile: id, Endpoint: "https://push.invalid/" + id, Key: "k", Auth: "a"}))
		ok(t, s.AddToken(ctx, Token{ID: "key-" + id, Name: "Wall panel", Scope: "read", Profile: id}, []byte("hash-"+id)))
		ok(t, s.SetPINTries(ctx, screen, id, PINTries{Fails: 2, Known: true}))
		ok(t, s.SetStrangerPINs(ctx, id, PINTries{Locks: 1, Until: 9}))
	}
	// What is held for one person: a subscription, a key, wrong PINs on their screen and on the others.
	held := func(id string) (got [4]bool) {
		t.Helper()
		p, err := s.Push(ctx, "screen-"+id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		got[0] = err == nil && p.Profile == id && p.Endpoint == "https://push.invalid/"+id
		k, err := s.TokenByHash(ctx, []byte("hash-"+id))
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		got[1] = err == nil && k.Profile == id
		here, err := s.PINTries(ctx, "screen-"+id)
		ok(t, err)
		got[2] = here[id] == PINTries{Fails: 2, Known: true}
		strangers, err := s.StrangerPINs(ctx)
		ok(t, err)
		got[3] = strangers[id] == PINTries{Locks: 1, Until: 9}
		return got
	}
	all, none := [4]bool{true, true, true, true}, [4]bool{}
	check := func(when string, kim, lee [4]bool) {
		t.Helper()
		if got := [2][4]bool{held("kim"), held("lee")}; !reflect.DeepEqual(got, [2][4]bool{kim, lee}) {
			t.Errorf("%s (subscription, key, wrong PINs here, elsewhere): kim %v, lee %v", when, got[0], got[1])
		}
	}

	var body bytes.Buffer
	ok(t, s.Export(ctx, &body))
	if bytes.Contains(body.Bytes(), []byte("push.invalid")) {
		t.Fatal("a subscription is in the file")
	}
	// The file as fn leaves its profiles.
	file := func(fn func([]map[string]any) []map[string]any) *bytes.Reader {
		t.Helper()
		var f export
		ok(t, json.Unmarshal(body.Bytes(), &f))
		f.Tables["profiles"] = fn(f.Tables["profiles"])
		b, err := json.Marshal(f)
		ok(t, err)
		return bytes.NewReader(b)
	}
	same := func(p []map[string]any) []map[string]any { return p }

	ok(t, s.Import(ctx, file(same)))
	check("after the file", all, all)

	twice := func(p []map[string]any) []map[string]any { return append(p, p[len(p)-1]) }
	if err := s.Import(ctx, file(twice)); err == nil {
		t.Fatal("a file with one person twice was taken")
	}
	check("after a refused file", all, all)

	ok(t, s.Import(ctx, file(func(p []map[string]any) []map[string]any {
		for _, row := range p {
			if row["id"] == "lee" {
				row["pin"] = "another"
			}
		}
		return p
	})))
	check("after a file with another PIN", all, [4]bool{true, true, false, false})

	ok(t, s.Import(ctx, file(func(p []map[string]any) []map[string]any {
		var rest []map[string]any
		for _, row := range p {
			if row["id"] != "lee" {
				rest = append(rest, row)
			}
		}
		return rest
	})))
	check("after a file without one person", all, none)
}
