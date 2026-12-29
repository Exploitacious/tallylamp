package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// A list or a group is listed with a stamp of what a person can change of it, and a deletion that carries it is refused
// once that has changed: also for an empty list, and where the listing leaves the channels out.
func TestADeletionOfAListNamesWhatItDeletes(t *testing.T) {
	h := newKidsHouse(t)
	var made api.Scope
	h.want(200, "POST", "/api/lists", "sam", `{"name":"Evenings","keys":[]}`, &made)
	// The one stamp everywhere it is listed, the guide's rail among them.
	listed := func() string {
		t.Helper()
		var rail, lists []api.Scope
		var lib api.Library
		h.want(200, "GET", "/api/scopes", "sam", "", &rail)
		h.want(200, "GET", "/api/lists", "sam", "", &lists)
		h.want(200, "GET", "/api/library", "sam", "", &lib)
		var of []string
		for _, all := range [][]api.Scope{rail, lists, lib.Lists} {
			for _, l := range all {
				if l.ID == made.ID {
					of = append(of, l.Stamp)
				}
			}
		}
		if len(of) != 3 || of[0] == "" || of[1] != of[0] || of[2] != of[0] {
			t.Fatalf("the rail, the lists and the library say %q", of)
		}
		return of[0]
	}
	if was := listed(); was != made.Stamp {
		t.Errorf("made it was %q, listed %q", made.Stamp, was)
	}
	change := func(body string) (was string) {
		t.Helper()
		was = listed()
		h.want(200, "PUT", "/api/lists/"+made.ID, "sam", body, nil)
		return was
	}
	kept := func(was, name string) {
		t.Helper()
		rec := h.do("DELETE", "/api/lists/"+made.ID+"?stamp="+was, "sam", "{}")
		if want := `{"code":"changed","message":"` + name + ` was changed meanwhile, so it was not deleted."}`; rec.Code != 409 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
		listed()
	}
	kept(change(fmt.Sprintf(`{"name":"Evenings","keys":[%q]}`, toons)), "Evenings") // a channel on an empty one
	change(fmt.Sprintf(`{"name":"Evenings","keys":[%q,%q]}`, toons, news))
	kept(change(fmt.Sprintf(`{"name":"Evenings","keys":[%q,%q]}`, news, toons)), "Evenings") // only their order
	kept(change(fmt.Sprintf(`{"name":"Late","keys":[%q,%q]}`, news, toons)), "Late")
	h.want(204, "DELETE", "/api/lists/"+made.ID+"?stamp="+listed(), "sam", "{}", nil)
	// An app that sends none deletes as before.
	h.want(200, "POST", "/api/lists", "sam", `{"name":"Old","keys":[]}`, &made)
	h.want(204, "DELETE", "/api/lists/"+made.ID, "sam", "{}", nil)
}

func TestADeletionOfAGroupNamesWhatItDeletes(t *testing.T) {
	h := newKidsHouse(t)
	var g api.Group
	h.want(200, "POST", "/api/groups", "sam", fmt.Sprintf(`{"name":"Kitchen","keys":[%q]}`, toons), &g)
	stamp := func() string {
		t.Helper()
		var all api.Groups
		h.want(200, "GET", "/api/groups", "sam", "", &all)
		for _, x := range all.Groups {
			if x.ID == g.ID {
				return x.Stamp
			}
			if x.Stamp != "" {
				t.Errorf("%s is not the house's to delete, and has a stamp", x.ID)
			}
		}
		t.Fatal("the group is gone")
		return ""
	}
	if stamp() != g.Stamp || g.Stamp == "" {
		t.Errorf("made it was %q, listed %q", g.Stamp, stamp())
	}
	for _, body := range []string{fmt.Sprintf(`{"add":[%q]}`, news), `{"name":"Den"}`, `{"locked":true}`} {
		was := stamp()
		h.want(200, "PUT", "/api/groups/"+g.ID, "sam", body, nil)
		if strings.Contains(body, "locked") { // from now on a shared screen wants the PIN for it
			h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
		}
		rec := h.do("DELETE", "/api/groups/"+g.ID+"?stamp="+was, "sam", "{}")
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"changed"`) || !strings.Contains(rec.Body.String(), "was changed meanwhile, so it was not deleted.") {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	h.want(204, "DELETE", "/api/groups/"+g.ID+"?stamp="+stamp(), "sam", "{}", nil)
}

// One's own change does not stand in the way of one's own deletion: the writes go out under a name, the deletion says which
// it was pressed after, also when it is sent before they are answered. Anybody else's write in between still counts.
func TestADeletionFollowsTheWritesItNames(t *testing.T) {
	h := newKidsHouse(t)
	var l api.Scope
	var g api.Group
	listed := func() (of api.Scope) {
		t.Helper()
		var all []api.Scope
		h.want(200, "GET", "/api/lists", "sam", "", &all)
		for _, x := range all {
			if x.ID == l.ID {
				of = x
			}
		}
		return of
	}
	grouped := func() (of api.Group) {
		t.Helper()
		var all api.Groups
		h.want(200, "GET", "/api/groups", "sam", "", &all)
		for _, x := range all.Groups {
			if x.ID == g.ID {
				of = x
			}
		}
		return of
	}
	gone := func(code int, path, was, after string) {
		t.Helper()
		h.want(code, "DELETE", path+"?stamp="+was+"&after="+after, "sam", "{}", nil)
	}
	put := func(path, press, body string) {
		t.Helper()
		h.want(200, "PUT", path+"?press="+press, "sam", body, nil)
	}
	many := func(press, id string) {
		t.Helper()
		h.want(200, "POST", "/api/channels/edit?press="+press, "sam", fmt.Sprintf(`{"keys":[%q],"into":[%q]}`, news, id), nil)
	}

	h.want(200, "POST", "/api/lists", "sam", `{"name":"Evenings","keys":[]}`, &l)
	was := listed().Stamp
	put("/api/lists/"+l.ID, "l1", `{"name":"Late","keys":[]}`)
	many("l2", l.ID)
	gone(409, "/api/lists/"+l.ID, was, "l1")
	gone(204, "/api/lists/"+l.ID, was, "l1.l2")

	h.want(200, "POST", "/api/lists", "sam", `{"name":"Evenings","keys":[]}`, &l)
	was = listed().Stamp
	h.want(200, "PUT", "/api/lists/"+l.ID, "sam", `{"name":"Theirs","keys":[]}`, nil)
	put("/api/lists/"+l.ID, "l3", `{"name":"Mine","keys":[]}`)
	gone(409, "/api/lists/"+l.ID, was, "l3")

	// Undone by somebody else and made again by them: not one's own anymore.
	h.want(200, "POST", "/api/lists", "sam", `{"name":"Evenings","keys":[]}`, &l)
	put("/api/lists/"+l.ID, "l4", `{"name":"Late","keys":[]}`)
	h.want(200, "PUT", "/api/lists/"+l.ID, "sam", `{"name":"Evenings","keys":[]}`, nil)
	was = listed().Stamp
	h.want(200, "PUT", "/api/lists/"+l.ID, "sam", `{"name":"Late","keys":[]}`, nil)
	gone(409, "/api/lists/"+l.ID, was, "l4")

	h.want(200, "POST", "/api/groups", "sam", fmt.Sprintf(`{"name":"Kitchen","keys":[%q]}`, toons), &g)
	was = grouped().Stamp
	put("/api/groups/"+g.ID, "g1", `{"name":"Den"}`)
	many("g2", g.ID)
	gone(409, "/api/groups/"+g.ID, was, "g1")
	gone(204, "/api/groups/"+g.ID, was, "g1.g2")
}
