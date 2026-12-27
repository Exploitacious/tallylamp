// Package odd stands between an app and a house and changes what the house answers, as a house would that is
// years newer than the app, or has gone wrong: words nobody knows in every field that is a word, rows twice,
// numbers that cannot be. An app may show less then. It may not end, lose its focus or stand there empty.
package odd

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// Word is what stands where the app expects one of a few words.
const Word = "wobbly-new-word"

// words are the fields that hold one of a few words (internal/api/types.go, internal/model). The state of the whole
// house is not among them: an app that does not know that one has to say that it is too old, which is another test.
var words = map[string]bool{
	"kind": true, "hue": true, "plate": true, "use": true, "lock": true, "taste": true, "stage": true, "role": true, "view": true,
	"what": true, "path": true, "codec": true, "video": true, "range": true, "way": true, "standing": true,
	"badge": true, "sort": true, "order": true, "theme": true, "sound": true, "subtitles": true, "follow": true, "waiting": true,
	"quality": true, "type": true, "level": true, "status": true, "tone": true, "result": true, "icon": true,
}

// states are the same, but only inside of lists: of a recording, a game, a program that was saved.
var states = map[string]bool{"state": true}

// numbers are fields where nobody expects a zero, or less.
var numbers = map[string]bool{
	"dur": true, "duration": true, "start": true, "stop": true, "starts": true, "ends": true, "year": true, "rating": true, "size": true,
	"seconds": true, "episodes": true, "seasons": true, "season": true, "episode": true, "total": true, "count": true, "number": true, "pos": true,
}

// texts are fields people read.
var texts = map[string]bool{"title": true, "sub": true, "name": true, "desc": true, "plot": true, "label": true, "cast": true, "say": true, "body": true, "why": true, "note": true, "reason": true}

// chance is the same for the same field with the same value, so an answer that is asked for twice is the same.
func chance(of int, parts ...string) (yes bool, n int) {
	h := fnv.New32a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	n = int(h.Sum32() & 0x7FFFFFFF)
	return n%of == 0, n / of
}

// Change makes an answer odd. listed: it is inside of a list.
func Change(v any, listed bool) any {
	switch v := v.(type) {
	case map[string]any:
		id := fmt.Sprint(v["key"], v["id"], v["title"], v["name"])
		for k, x := range v {
			switch x := x.(type) {
			case string:
				if words[k] || states[k] && listed {
					if yes, _ := chance(2, k, x, id); yes && x != "" {
						v[k] = Word
					}
				} else if texts[k] && listed {
					if yes, n := chance(9, k, x, id); yes {
						v[k] = catalog.AwkwardNames[n%len(catalog.AwkwardNames)]
					}
				}
			case json.Number:
				if numbers[k] && listed {
					if yes, n := chance(7, k, x.String(), id); yes {
						v[k] = json.Number(strconv.Itoa([]int{0, -1, 1, -x100, x100}[n%5]))
					}
				}
			default:
				v[k] = Change(x, listed)
			}
		}
	case []any:
		for i := range v {
			v[i] = Change(v[i], true)
		}
		if len(v) > 1 {
			if m, is := v[1].(map[string]any); is && (m["key"] != nil || m["id"] != nil || m["title"] != nil) {
				return append(v, v[1], v[0]) // somebody is in the list twice
			}
		}
	}
	return v
}

const x100 = 100_000

func change(b []byte) []byte {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return b // no JSON after all
	}
	if m, is := v.(map[string]any); is && m["error"] != nil {
		return b // what went wrong is said as it is
	}
	out, err := json.Marshal(Change(v, false))
	if err != nil {
		return b
	}
	return out
}

// leaves are answers that have to stay as they are, or nothing would come after them: letting a screen in, choosing
// who is there, and what plays with its addresses.
func leaves(path string) bool {
	for _, p := range []string{"/api/signin", "/api/pair", "/api/profile", "/api/health"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return !strings.HasPrefix(path, "/api/")
}

// Handler passes everything on to the house at to.
func Handler(to *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(to)
			r.Out.Host = to.Host
			if r.Out.Header.Get("Origin") != "" {
				r.Out.Header.Set("Origin", to.Scheme+"://"+to.Host)
			}
			r.Out.Header.Del("If-None-Match")
		},
		ModifyResponse: func(r *http.Response) error {
			kind := r.Header.Get("Content-Type")
			if leaves(r.Request.URL.Path) || r.StatusCode >= 300 {
				return nil
			}
			if strings.HasPrefix(kind, "text/event-stream") {
				r.Body, r.ContentLength = events(r.Body), -1
				r.Header.Del("Content-Length")
				return nil
			}
			if !strings.HasPrefix(kind, "application/json") {
				return nil
			}
			body := io.Reader(r.Body)
			if r.Header.Get("Content-Encoding") == "gzip" {
				z, err := gzip.NewReader(r.Body)
				if err != nil {
					return fmt.Errorf("odd: %w", err)
				}
				body = z
				r.Header.Del("Content-Encoding")
			}
			b, err := io.ReadAll(body)
			if err != nil {
				return fmt.Errorf("odd: %w", err)
			}
			_ = r.Body.Close() // read to its end
			b = change(b)
			r.Body = io.NopCloser(bytes.NewReader(b))
			r.ContentLength = int64(len(b))
			r.Header.Set("Content-Length", strconv.Itoa(len(b)))
			r.Header.Del("ETag")
			return nil
		},
	}
}

// events changes what is in each line of data of an event stream.
func events(from io.ReadCloser) io.ReadCloser {
	out, in := io.Pipe()
	go func() {
		defer from.Close()
		lines := bufio.NewReader(from)
		for {
			line, err := lines.ReadBytes('\n')
			if data, is := bytes.CutPrefix(line, []byte("data:")); is {
				line = append([]byte("data: "), append(change(bytes.TrimSpace(data)), '\n')...)
			}
			if _, werr := in.Write(line); werr != nil {
				return
			}
			if err != nil {
				in.CloseWithError(err)
				return
			}
		}
	}()
	return out
}

// Serve listens until ctx ends.
func Serve(ctx context.Context, listen, house string) error {
	to, err := url.Parse(house)
	if err != nil {
		return fmt.Errorf("odd: the house's address: %w", err)
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("odd: listen: %w", err)
	}
	srv := &http.Server{Handler: Handler(to), BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		<-ctx.Done()
		_ = srv.Close() // there is nothing to wait for
	}()
	go func() { _ = srv.Serve(ln) }() // ends with ctx
	return nil
}
