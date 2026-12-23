package dispatcharr

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

// ProviderFilm is the provider's own number of a film in Dispatcharr's lists. It reads what
// Dispatcharr knows and changes nothing there.
func (e *Engine) ProviderFilm(ctx context.Context, id int) (int, error) {
	const op = "dispatcharr: film"
	var copies []struct {
		ID     flex.Int `json:"id"`
		Stream flex.Int `json:"stream_id"`
	}
	if err := e.call(ctx, op, http.MethodGet, fmt.Sprintf("/api/vod/movies/%d/providers/", id), nil, &copies); err != nil {
		return 0, err
	}
	var oldest, stream flex.Int // of films that were joined, the oldest copy is what plays
	for _, c := range copies {
		if c.Stream > 0 && (stream == 0 || c.ID < oldest) {
			oldest, stream = c.ID, c.Stream
		}
	}
	if stream == 0 {
		return 0, &neterr.Error{Op: op, Why: "no copy with a number", Kind: model.ErrGone}
	}
	return int(stream), nil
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
		if asListed(string(x.Name), string(x.Language)) == listed {
			found = append(found, model.ListedRow{ID: int(x.ID), Year: int(x.Year)})
		}
	}
	return found, nil
}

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
