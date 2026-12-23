package upstream

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	gort "runtime" // the package has a runtime of its own
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// packed answers every call with a packed list that say writes, until the client hangs up.
func packed(t *testing.T, say func(w io.Writer) error) *Client {
	t.Helper()
	return newClient(t, newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		if say(zw) == nil {
			_ = zw.Close()
		}
	}).URL)
}

func inUse() (held, asked uint64) {
	var m gort.MemStats
	gort.GC()
	gort.ReadMemStats(&m)
	return m.HeapAlloc, m.TotalAlloc
}

// One value without end packs a thousand to one, and the decoder holds a value until it is
// whole. It ends the list, whether anybody wants the value or not.
func TestAValueWithoutEndEndsTheList(t *testing.T) {
	block := bytes.Repeat([]byte("a"), 1<<20)
	for name, head := range map[string]string{
		"a name":          `[{"stream_id":1,"name":"`,
		"an unknown one":  `[{"stream_id":1,"nobody_reads_this":"`,
		"the row's name":  `{"`,
		"a list of lists": `[[["`,
	} {
		t.Run(name, func(t *testing.T) {
			c := packed(t, func(w io.Writer) error {
				_, err := io.WriteString(w, head)
				for err == nil {
					_, err = w.Write(block)
				}
				return err
			})
			_, before := inUse()
			err := c.LiveStreams(context.Background(), func(model.RawLive) error { return nil })
			_, after := inUse()
			t.Logf("%d MB asked for: %v", (after-before)>>20, err)
			if !errors.Is(err, model.ErrTooLarge) || (after-before)>>20 > 16 {
				t.Errorf("%v, and %d MB for it", err, (after-before)>>20)
			}
		})
	}
}

// What is kept of a row is what is kept of its words, not all that they were cut from.
func TestCutWordsAreLetGo(t *testing.T) {
	long := strings.Repeat("a", 900_000)
	const rows = 60
	c := packed(t, func(w io.Writer) error {
		_, err := io.WriteString(w, "[")
		for i := 0; i < rows && err == nil; i++ {
			_, err = io.WriteString(w, `{"stream_id":1,"name":"`+long+`","category_ids":["`+strings.Repeat(" ", 100_000)+`7"]},`)
		}
		if err == nil {
			_, err = io.WriteString(w, `null]`)
		}
		return err
	})
	var kept []model.RawLive
	before, _ := inUse()
	if err := c.LiveStreams(context.Background(), func(r model.RawLive) error { kept = append(kept, r); return nil }); err != nil {
		t.Fatal(err)
	}
	after, _ := inUse()
	if len(kept) != rows || len(kept[0].Name) != maxName || kept[0].CategoryIDs[0] != "7" || int64(after-before) > 8<<20 {
		t.Errorf("%d rows, %d MB held for them", len(kept), int64(after-before)>>20)
	}
	gort.KeepAlive(kept)
}

// All of a body has a limit too, whatever its rows look like.
func TestABodyHasALimit(t *testing.T) {
	c := &capped{r: strings.NewReader(strings.Repeat("a", 100)), op: "test", all: 60, row: 40}
	b, err := io.ReadAll(c)
	if len(b) != 40 || !errors.Is(err, model.ErrTooLarge) {
		t.Errorf("a row: %d bytes, %v", len(b), err)
	}
	c.row = 40
	if b, err = io.ReadAll(c); len(b) != 20 || !errors.Is(err, model.ErrTooLarge) {
		t.Errorf("the rest: %d bytes, %v", len(b), err)
	}
}
