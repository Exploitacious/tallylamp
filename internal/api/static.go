package api

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The web app is read once at start and served from memory. Files under
// assets/ have a content hash in their names and never change; everything else
// is revalidated. A build may ship name.br or name.gz beside a file.

type asset struct {
	body, gz, br []byte
	contentType  string
	tag          string
}

type webApp struct {
	files map[string]*asset
	index *asset // nil when the app was not built in
	build string
}

var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".json": "application/json", ".svg": "image/svg+xml",
	".webmanifest": "application/manifest+json", ".woff2": "font/woff2", ".png": "image/png",
	".ico": "image/x-icon", ".webp": "image/webp", ".wasm": "application/wasm", ".txt": "text/plain; charset=utf-8",
}

// baseTag is the one line of the page that says where it lives.
var baseTag = regexp.MustCompile(`<base href="[^"]*"\s*/?>`)

func compressible(contentType string) bool {
	return strings.HasPrefix(contentType, "text/") || strings.Contains(contentType, "json") ||
		strings.Contains(contentType, "xml") || contentType == "application/wasm"
}

func loadWeb(fsys fs.FS, base, version string) (*webApp, error) {
	app := &webApp{files: map[string]*asset{}, build: version}
	if fsys == nil {
		return app, nil
	}
	packed := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(p) == ".keep" {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if ext := path.Ext(p); ext == ".br" || ext == ".gz" {
			packed[p] = b
			return nil
		}
		ct := contentTypes[path.Ext(p)]
		if ct == "" {
			ct = mime.TypeByExtension(path.Ext(p))
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		app.files[p] = &asset{body: b, contentType: ct}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("api: read web app: %w", err)
	}
	if a := app.files["index.html"]; a != nil {
		// Relative asset addresses must work under the base path and on deep links.
		here := []byte(`<base href="` + html.EscapeString(base) + `">`)
		if at := baseTag.FindIndex(a.body); at != nil {
			a.body = slices.Concat(a.body[:at[0]], here, a.body[at[1]:])
		} else {
			a.body = bytes.Replace(a.body, []byte("<head>"), append([]byte("<head>"), here...), 1)
		}
		delete(packed, "index.html.br")
		delete(packed, "index.html.gz")
		app.index = a
		app.build = version + "+" + etag(a.body)[:8]
	}
	for name, a := range app.files {
		a.tag = etag(a.body)
		if len(a.body) < compressMin || !compressible(a.contentType) {
			continue
		}
		a.br, a.gz = packed[name+".br"], packed[name+".gz"]
		if a.gz == nil {
			var buf bytes.Buffer
			z, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if err != nil {
				return nil, err
			}
			_, werr := z.Write(a.body)
			if err := errors.Join(werr, z.Close()); err != nil {
				return nil, fmt.Errorf("api: compress %s: %w", name, err)
			}
			a.gz = buf.Bytes()
		}
	}
	return app, nil
}

func (s *Server) serveWeb(w http.ResponseWriter, r *http.Request, _ Who) error {
	name := strings.TrimPrefix(r.URL.Path, "/")
	a := s.web.files[name]
	hashed := a != nil && strings.HasPrefix(name, "assets/")
	if a == nil {
		// A missing file is missing; any other address is a page of the app.
		if ext := path.Ext(name); ext != "" && ext != ".html" && contentTypes[ext] != "" {
			return fail(http.StatusNotFound, "not_found", "That file doesn't exist.")
		}
		a = s.web.index
	}
	if a == nil {
		WriteBody(w, r, http.StatusServiceUnavailable, "text/plain; charset=utf-8",
			[]byte("This server was built without the web app.\n"))
		return nil
	}
	h := w.Header()
	h.Set("Content-Type", a.contentType)
	if hashed {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	body, suffix := a.body, ""
	if a.gz != nil || a.br != nil {
		h.Add("Vary", "Accept-Encoding")
		switch {
		case a.br != nil && accepts(r, "br"):
			body, suffix = a.br, "-br"
			h.Set("Content-Encoding", "br")
		case a.gz != nil && accepts(r, "gzip"):
			body, suffix = a.gz, "-gz"
			h.Set("Content-Encoding", "gzip")
		}
	}
	h.Set("ETag", `"`+a.tag+suffix+`"`)
	if matches(r.Header.Get("If-None-Match"), a.tag) {
		h.Del("Content-Type")
		h.Del("Content-Encoding")
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) // the only failure is the browser going away
	}
	return nil
}
