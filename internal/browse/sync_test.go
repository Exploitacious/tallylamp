package browse

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func TestACopyOfTheGuide(t *testing.T) {
	w := newWorld(t)
	sync := func(since, tag string) (int, api.GuideSync, string) {
		t.Helper()
		g, err := w.b.Sync(ctx, w.sam, GuideAsk{})
		w.ok(err)
		r := httptest.NewRequest("GET", "/api/guide/sync", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if tag != "" {
			r.Header.Set("If-None-Match", tag)
		}
		rec := httptest.NewRecorder()
		w.ok(api.WriteSync(rec, r, since, g))
		var body io.Reader = rec.Body
		if rec.Header().Get("Content-Encoding") == "gzip" {
			z, err := gzip.NewReader(rec.Body)
			w.ok(err)
			body = z
		}
		var got api.GuideSync
		if rec.Code == http.StatusOK {
			w.ok(json.NewDecoder(body).Decode(&got))
		} else if rec.Body.Len() != 0 {
			t.Errorf("a %d with a body", rec.Code)
		}
		return rec.Code, got, rec.Header().Get("ETag")
	}
	status, first, etag := sync("", "")
	if status != 200 || first.Tag == "" || first.Scope != "mine" || first.To-first.From != 24*3600 || len(first.Channels) == 0 || len(first.Rows) != len(first.Channels) {
		t.Fatalf("a copy: %d %+v", status, first)
	}
	titles := 0
	for _, row := range first.Rows {
		titles += len(row)
	}
	if titles == 0 {
		t.Fatal("no listings in it")
	}
	if status, _, _ := sync(first.Tag, ""); status != 304 {
		t.Errorf("unchanged, by since: %d", status)
	}
	if status, _, _ := sync("", etag); status != 304 {
		t.Errorf("unchanged, by If-None-Match %q: %d", etag, status)
	}
	w.ok(w.st.AddFavorite(ctx, "sam", first.Channels[0].Key, store.Snap{}))
	status, second, _ := sync(first.Tag, "")
	if status != 200 || second.Tag == first.Tag || !second.Channels[0].Fav {
		t.Errorf("after a change: %d %s %s", status, first.Tag, second.Tag)
	}
}

func TestACopyOfTheGuideHasASize(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		for i := range 1100 {
			e.Channel("USA | MANY", "US - STATION "+words(i)+" HD", 0)
		}
	})
	refused := func(q GuideAsk) bool {
		t.Helper()
		_, err := w.b.Sync(ctx, w.sam, q)
		var f *api.Fail
		if errors.As(err, &f) {
			if f.Code != "too_large" || f.Status != 422 || f.Message == "" {
				t.Errorf("refused with %+v", f)
			}
			return true
		}
		w.ok(err)
		return false
	}
	group := "group:USA | MANY"
	if !refused(GuideAsk{Scope: group, Hours: 1}) {
		t.Error("over 1,000 channels")
	}
	if !refused(GuideAsk{Scope: "mine", Hours: 49}) {
		t.Error("over 48 hours")
	}
	w.ok(w.st.AddFavorite(ctx, "sam", "c:us:cnn", store.Snap{}))
	if refused(GuideAsk{Scope: "fav", Hours: 48}) {
		t.Error("one channel for two days was refused")
	}
	// 600 channels fit for a day, not for two.
	keys := []string{}
	g, err := w.b.Guide(ctx, w.sam, GuideAsk{Scope: group, Limit: 100})
	w.ok(err)
	for offset := 0; len(keys) < 600; offset += 100 {
		g, err = w.b.Guide(ctx, w.sam, GuideAsk{Scope: group, Limit: 100, Offset: offset})
		w.ok(err)
		for _, c := range g.Channels {
			keys = append(keys, c.Key)
		}
	}
	for _, key := range keys[:600] {
		w.ok(w.st.AddFavorite(ctx, "sam", key, store.Snap{}))
	}
	if refused(GuideAsk{Scope: "fav", Hours: 24}) || !refused(GuideAsk{Scope: "fav", Hours: 48}) {
		t.Error("600 channels: a day is fine, two days are not")
	}
}

// words spells a number as a name, so that no two channels are taken for one.
func words(n int) string {
	part := []string{"ALDER", "BIRCH", "CEDAR", "DOGWOOD", "ELM", "FIR", "GINKGO", "HAZEL", "IVY", "JUNIPER"}
	out := ""
	for range 4 {
		out += " " + part[n%10]
		n /= 10
	}
	return out[1:]
}
