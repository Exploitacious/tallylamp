package dispatcharr

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// Asked about a film over Xtream, Dispatcharr asks the provider, learns the film's number at
// TMDB, and when another film has that number already it moves the copies of both under one
// and deletes the other. A house that asks about every copy so loses them, for the TV app as
// well, until the next refresh of the lists. So a film is asked about there as a TV app does it, one
// copy when somebody opens it, and everything else is asked of the provider itself.
// docs/DISPATCHARR.md says more.

// maxEpisodes holds a long show's episodes, each file with all there is about its account.
const maxEpisodes = 64 << 20

// relation is one file Dispatcharr holds under a film or an episode. Only these fields are read:
// the account beside them carries the provider's login.
type relation struct {
	ID      flex.Int    `json:"id"`
	Stream  flex.Int    `json:"stream_id"`
	Ext     flex.String `json:"container_extension"`
	Account flex.Object[struct {
		Priority flex.Int `json:"priority"`
	}] `json:"m3u_account"`
	Custom flex.Object[struct {
		Film    flex.Object[listing] `json:"basic_data"` // the provider's row, as it listed it
		Episode flex.Object[listing] `json:"info"`
	}] `json:"custom_properties"`
}

type listing struct {
	Name  flex.String `json:"name"`
	Title flex.String `json:"title"`
}

// episodeFiles is one episode of a show in Dispatcharr's own list of them.
type episodeFiles struct {
	ID    flex.Int   `json:"id"`
	Files []relation `json:"providers"`
}

// Files is what Dispatcharr holds under the number of a film, or of an episode of the show in row
// show. The first is what it hands out when no file is named. It reads what Dispatcharr knows and
// changes nothing there.
func (e *Engine) Files(ctx context.Context, src, show model.SourceID) ([]model.File, error) {
	const op = "dispatcharr: files"
	gone := &neterr.Error{Op: op, Why: "nothing under this number", Kind: model.ErrGone}
	kind, num, _ := strings.Cut(string(src), ":")
	id, err := strconv.Atoi(num)
	if err != nil {
		return nil, gone
	}
	var list []relation
	if kind == "episode" {
		var episodes []episodeFiles
		series, err := strconv.Atoi(strings.TrimPrefix(string(show), "series:"))
		if err != nil {
			return nil, &neterr.Error{Op: op, Why: "an episode of no show", Kind: model.ErrUnavailable}
		}
		err = e.request(ctx, op, http.MethodGet, fmt.Sprintf("/api/vod/series/%d/episodes/", series), nil, func(r io.Reader) error {
			if err := json.UnmarshalRead(io.LimitReader(r, maxEpisodes), &episodes, flex.Options); err != nil {
				return &neterr.Error{Op: op, Why: "unreadable answer", Kind: model.ErrUnavailable}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(episodes, func(x episodeFiles) bool { return int(x.ID) == id })
		if i < 0 {
			return nil, gone
		}
		list = episodes[i].Files
	} else if err := e.call(ctx, op, http.MethodGet, fmt.Sprintf("/api/vod/movies/%d/providers/", id), nil, &list); err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b relation) int {
		return cmp.Or(cmp.Compare(b.Account.V.Priority, a.Account.V.Priority), cmp.Compare(a.ID, b.ID))
	})
	var out []model.File
	for _, x := range list {
		if x.Stream > 0 {
			c := x.Custom.V
			// The row is as the provider sent it, and a listed name is cleaned: they are compared.
			name := cmp.Or(clean(c.Film.V.Name), clean(c.Episode.V.Title), clean(c.Episode.V.Name))
			out = append(out, model.File{Stream: int(x.Stream), Name: name, Ext: strings.ToLower(string(x.Ext))})
		}
	}
	return out, nil
}

// Find is what Dispatcharr has under the name a film or a show is listed under. A film that was
// joined with another copy is not among them until the next refresh of the lists, and then it is a new
// one. It changes nothing there.
func (e *Engine) Find(ctx context.Context, show bool, listed string) ([]model.ListedRow, error) {
	const op, most = "dispatcharr: find", 100
	path := "/api/vod/movies/"
	if show {
		path = "/api/vod/series/"
	}
	// The lists have the language behind the name, the engine keeps the two apart.
	name := listed
	if i := strings.LastIndex(listed, " ["); i > 0 && len(listed)-i == len(" [EN]") {
		name = listed[:i]
	}
	var page struct {
		Results []struct {
			ID       flex.Int    `json:"id"`
			Name     flex.String `json:"name"`
			Language flex.String `json:"language"`
			Year     flex.Int    `json:"year"` // what the lists give as the year or the date
		} `json:"results"`
	}
	if err := e.call(ctx, op, http.MethodGet, path+"?"+url.Values{"name": {name}, "page_size": {strconv.Itoa(most)}}.Encode(), nil, &page); err != nil {
		return nil, err
	}
	var found []model.ListedRow
	for _, x := range page.Results {
		if clean(flex.String(asListed(string(x.Name), string(x.Language)))) == listed {
			found = append(found, model.ListedRow{ID: int(x.ID), Year: int(x.Year)})
		}
	}
	return found, nil
}

// clean is what is done to a name of the lists (internal/upstream).
func clean(name flex.String) string { return flex.Clean(name, flex.MaxName) }

// asListed is the name the lists have, which ends in the language when one is known.
func asListed(name, language string) string {
	tag := "[" + strings.ToUpper(language) + "]"
	if language == "" || strings.HasSuffix(strings.ToUpper(strings.TrimSpace(name)), tag) {
		return name
	}
	return name + " " + tag
}

// Is reports whether the server at an address is Dispatcharr. It takes no login. Only an answer
// says that it isn't: one that is busy, in trouble or walled off may well be, and taking it for a
// plain panel would cost the house its copies.
func Is(ctx context.Context, client *http.Client, base string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/core/version/", nil)
	if err != nil {
		return false, &neterr.Error{Op: "dispatcharr: version", Why: "bad address", Kind: model.ErrUnavailable}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, neterr.New("dispatcharr: version", model.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if to, lerr := resp.Location(); lerr == nil && resp.StatusCode/100 == 3 && !strings.EqualFold(to.Hostname(), resp.Request.URL.Hostname()) {
		return false, nil // a panel that sends strangers elsewhere; Dispatcharr never does
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return false, &neterr.Error{Op: "dispatcharr: version", Status: resp.StatusCode, Why: http.StatusText(resp.StatusCode), Kind: model.ErrUnavailable}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return false, neterr.New("dispatcharr: version", model.ErrUnavailable, err)
	}
	var v struct {
		Version flex.String `json:"version"`
	}
	return resp.StatusCode == http.StatusOK && json.Unmarshal(body, &v, flex.Options) == nil && v.Version != "", nil
}
