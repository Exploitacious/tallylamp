package app

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/media/vtt"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/opensubtitles"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/subs"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Subtitles the house keeps beside a film or an episode: from a file somebody gave it, or from
// OpenSubtitles. They are kept as cues and go to a player as WebVTT, moved by the timing somebody set.

const (
	shiftMost    = time.Hour
	uploadLimit  = 7 << 20 // a file of subs.MaxFile as base64, with its name
	offersKept   = 30 * time.Minute
	autoRest     = 24 * time.Hour // a title that had nothing is not asked about again before
	autoLimit    = time.Minute
	subtitleName = 120
)

type packedCue struct {
	S int64  `json:"s"` // milliseconds
	E int64  `json:"e"`
	T string `json:"t"`
	U bool   `json:"u,omitempty"` // at the top
}

func packCues(cues []vtt.Cue) ([]byte, error) {
	list := make([]packedCue, len(cues))
	for i, c := range cues {
		list[i] = packedCue{c.Start.Milliseconds(), c.End.Milliseconds(), c.Text, c.Top}
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := json.NewEncoder(z).Encode(list); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// unpackCues reads them back. They may come from an imported file, so they are bounded again.
func unpackCues(body []byte) ([]vtt.Cue, error) {
	z, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var list []packedCue
	if err := json.NewDecoder(io.LimitReader(z, 4*subs.MaxFile)).Decode(&list); err != nil {
		return nil, err
	}
	cues := make([]vtt.Cue, 0, len(list))
	for _, c := range list {
		// Read as WebVTT once more: whatever a file said, only bold, italic and underline pass.
		cues = append(cues, vtt.Cue{Start: time.Duration(c.S) * time.Millisecond, End: time.Duration(c.E) * time.Millisecond,
			Text: vtt.WebVTT([]byte(c.T)), Top: c.U})
	}
	return cues, nil
}

// aTitle is a film or an episode somebody may see.
type aTitle struct {
	key, root       string
	show            bool
	season, episode int
	t               model.Title
}

var errNoTitle = &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: "That isn't here anymore."}

// titleOf reads the key of a film or an episode.
func (s *services) titleOf(key string) (aTitle, bool) {
	p := s.a.Catalog.Playable()
	out := aTitle{key: p.resolve(key)}
	switch {
	case strings.HasPrefix(out.key, "m:") && !strings.Contains(out.key, "/"):
		out.root = out.key
	case strings.HasPrefix(out.key, "s:"):
		parts := strings.Split(out.key, "/")
		if len(parts) != 3 {
			return out, false
		}
		var err1, err2 error
		out.show, out.root = true, parts[0]
		out.season, err1 = strconv.Atoi(parts[1])
		out.episode, err2 = strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil || out.season < 0 || out.episode < 0 {
			return out, false
		}
	default:
		return out, false
	}
	t, ok := p.Title(out.root)
	if !ok {
		return out, false
	}
	out.t = t
	return out, true
}

// forViewer is titleOf as this person may see it.
func (s *services) forViewer(who api.Who, key string) (aTitle, error) {
	at, ok := s.titleOf(key)
	if !ok {
		return at, errNoTitle
	}
	if _, ok := s.a.Catalog.Browse.Item(at.root, who.Sees()); !ok {
		return at, errNoTitle
	}
	return at, nil
}

func (s *services) snapOf(key, root string) store.Snap {
	item, ok := s.a.Catalog.Browse.Item(key, "")
	if !ok {
		if item, ok = s.a.Catalog.Browse.Item(root, ""); !ok {
			return store.Snap{}
		}
	}
	return api.SnapOf(item)
}

func wireSubtitle(v store.Subtitle) api.Subtitle {
	return api.Subtitle{ID: v.ID, Lang: v.Lang, Name: v.Name, Lines: v.Cues, Shift: int(v.Shift.Milliseconds()), Hearing: v.Hearing,
		Machine: v.Machine, Online: v.Origin == originOnline}
}

const originOnline = "opensubtitles"

func subtitleID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errNoTitle
	}
	return id, nil
}

// named makes a file's or a release's name fit for a menu.
func named(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	for _, ext := range []string{".srt", ".vtt", ".ass", ".ssa", ".sub"} {
		if strings.EqualFold(path.Ext(name), ext) {
			name = name[:len(name)-len(ext)]
		}
	}
	if utf8.RuneCountInString(name) > subtitleName {
		name = string([]rune(name)[:subtitleName])
	}
	return cmp.Or(strings.TrimSpace(name), "Subtitles")
}

// ---- play.Subtitles ----

var _ play.Subtitles = (*services)(nil)

// Kept are the subtitles of a title, as sessions offer them.
func (s *services) Kept(ctx context.Context, key string) ([]play.HouseText, error) {
	list, err := s.st.Subtitles(ctx, key)
	if err != nil {
		return nil, err
	}
	out := make([]play.HouseText, len(list))
	for i, v := range list {
		out[i] = play.HouseText{ID: v.ID, Lang: v.Lang, Name: v.Name, Hearing: v.Hearing}
	}
	return out, nil
}

// Text is one of a title's subtitles as WebVTT.
func (s *services) Text(ctx context.Context, key string, id int64) ([]byte, error) {
	v, err := s.st.Subtitle(ctx, id)
	if errors.Is(err, store.ErrNotFound) || err == nil && v.Key != s.st.Resolve(key) {
		return nil, play.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	body, err := s.st.SubtitleBody(ctx, id)
	if err != nil {
		return nil, err
	}
	cues, err := unpackCues(body)
	if err != nil {
		return nil, err
	}
	return subs.Write(cues, v.Shift), nil
}

// keep puts cues in the house beside a title and tells the screens that show it.
func (s *services) keep(ctx context.Context, at aTitle, v store.Subtitle, cues []vtt.Cue) (store.Subtitle, error) {
	body, err := packCues(cues)
	if err != nil {
		return v, err
	}
	v.Key, v.Cues = at.key, len(cues)
	id, err := s.st.AddSubtitle(ctx, v, body, s.snapOf(at.key, at.root))
	if errors.Is(err, store.ErrSubtitlesFull) {
		return v, &api.Fail{Status: http.StatusConflict, Code: "subtitles_full",
			Message: "The house keeps as many subtitles as it has room for. Remove some first."}
	}
	if err != nil {
		return v, err
	}
	s.tell(at.root)
	return s.st.Subtitle(ctx, id)
}

// The key names the title, so subtitle changes have the same audience as its details.
func (s *services) tell(root string) { s.a.Catalog.detailed(root) }

// ---- routes ----

func (s *services) listSubtitles(w http.ResponseWriter, r *http.Request, who api.Who) error {
	at, err := s.forViewer(who, r.PathValue("key"))
	if err != nil {
		return err
	}
	list, err := s.st.Subtitles(r.Context(), at.key)
	if err != nil {
		return err
	}
	prefs, err := api.ReadPrefs(r.Context(), s.st, who.Profile.ID)
	if err != nil {
		return err
	}
	out := api.Subtitles{Items: []api.Subtitle{}, Change: who.Adult(), Languages: prefs.Languages}
	for _, v := range list {
		out.Items = append(out.Items, wireSubtitle(v))
	}
	if who.Adult() {
		a, err := s.account(r.Context())
		if err != nil {
			return err
		}
		out.Find = a.Ready()
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (s *services) addSubtitle(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.SubtitleUpload
	if err := api.ReadUpload(w, r, &in, uploadLimit); err != nil {
		return err
	}
	at, err := s.forViewer(who, r.PathValue("key"))
	if err != nil {
		return err
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		return bad("The file did not arrive whole. Try again.")
	}
	name := named(in.Name)
	// What somebody said, else what the file's name says, else the language they watch in first, else unknown.
	lang := text.Lang(in.Lang)
	if in.Lang == "" {
		if lang = fromName(in.Name); lang == "" {
			prefs, err := api.ReadPrefs(r.Context(), s.st, who.Profile.ID)
			if err != nil {
				return err
			}
			if len(prefs.Languages) > 0 {
				lang = text.Lang(prefs.Languages[0])
			}
		}
	}
	file, err := subs.Parse(data, lang)
	switch {
	case errors.Is(err, subs.ErrBig):
		return &api.Fail{Status: http.StatusRequestEntityTooLarge, Code: "too_big", Message: "That file is too large for subtitles. 5 MB is the most."}
	case errors.Is(err, subs.ErrNone):
		return &api.Fail{Status: http.StatusUnprocessableEntity, Code: "no_subtitles", Message: "There are no subtitles in that file. It takes .srt, .vtt, .ass or .ssa."}
	case err != nil:
		return err
	}
	v, err := s.keep(r.Context(), at, store.Subtitle{Lang: lang, Name: name, Hearing: hearingName(in.Name)}, file.Cues)
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusCreated, wireSubtitle(v))
}

// fromName is the language a file's name says, as "Film.2020.de.srt" does.
func fromName(name string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSuffix(name, path.Ext(name))), ".")
	for i := len(parts) - 1; i > 0 && i >= len(parts)-2; i-- {
		// Only what is a language people name files after: "web" and "hdr" are not.
		if l := text.Lang(parts[i]); l != "" && text.LangName(l) != strings.ToUpper(l) {
			return l
		}
	}
	return ""
}

func hearingName(name string) bool {
	for _, p := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == '.' || r == ' ' || r == '_' || r == '-' || r == '[' || r == ']' }) {
		if p == "sdh" {
			return true
		}
	}
	return false
}

// mine is a kept subtitle whose title this viewer may see.
func (s *services) mine(r *http.Request, who api.Who) (store.Subtitle, aTitle, error) {
	id, err := subtitleID(r)
	if err != nil {
		return store.Subtitle{}, aTitle{}, err
	}
	v, err := s.st.Subtitle(r.Context(), id)
	if err != nil {
		return v, aTitle{}, err
	}
	at, err := s.forViewer(who, v.Key)
	return v, at, err
}

func (s *services) subtitleText(w http.ResponseWriter, r *http.Request, who api.Who) error {
	v, at, err := s.mine(r, who)
	if err != nil {
		return err
	}
	body, err := s.Text(r.Context(), at.key, v.ID)
	if err != nil {
		return err
	}
	api.WriteBody(w, r, http.StatusOK, "text/vtt; charset=utf-8", body)
	return nil
}

func (s *services) editSubtitle(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.SubtitleEdit
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	v, at, err := s.mine(r, who)
	if err != nil {
		return err
	}
	if in.Name != nil {
		v.Name = named(*in.Name)
	}
	if in.Lang != nil {
		v.Lang = text.Lang(*in.Lang)
	}
	if in.Shift != nil {
		d := time.Duration(*in.Shift) * time.Millisecond
		if d < -shiftMost || d > shiftMost {
			return bad("Subtitles can be moved by an hour at most.")
		}
		v.Shift = d
	}
	if err := s.st.SaveSubtitle(r.Context(), v); err != nil {
		return err
	}
	s.tell(at.root)
	return api.WriteJSON(w, r, http.StatusOK, wireSubtitle(v))
}

func (s *services) deleteSubtitle(w http.ResponseWriter, r *http.Request, who api.Who) error {
	v, at, err := s.mine(r, who)
	if err != nil {
		return err
	}
	if err := s.st.DeleteSubtitle(r.Context(), v.ID); err != nil {
		return err
	}
	s.tell(at.root)
	api.NoContent(w)
	return nil
}

// ---- OpenSubtitles ----

// copies are the sources of a film or an episode, the one a screen named first.
func (s *services) copies(ctx context.Context, at aTitle, source string) []model.Copy {
	list := at.t.Copies
	if at.show {
		eps, err := s.a.Catalog.Playable().Episodes(ctx, at.root)
		if err != nil {
			s.a.cfg.Log.Debug("subtitles: the episodes are not known", "err", err)
			return nil
		}
		list = nil
		for _, e := range eps {
			if e.Season == at.season && e.Number == at.episode {
				list = e.Copies
			}
		}
	}
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b model.Copy) int {
		switch {
		case string(a.Source) == source:
			return -1
		case string(b.Source) == source:
			return 1
		}
		return 0
	})
	return list
}

// query is what a title is searched by, with the frame rate of the file the hash is of.
func (s *services) query(ctx context.Context, at aTitle, source string, languages []string) (opensubtitles.Query, float64) {
	q := opensubtitles.Query{Episode: at.show, Season: at.season, Number: at.episode, Text: at.t.Name, Year: at.t.Year, Languages: languages}
	t := at.t
	if d, ok := s.a.Catalog.Detail(ctx, at.root); ok {
		t = d.Over(t)
	}
	q.TMDB, _ = strconv.Atoi(t.TMDB)
	fps := 0.0
	list := s.copies(ctx, at, source)
	for i := range list {
		c := &list[i]
		hash, ok := s.a.Playback.film.Hash(c.Source, opensubtitles.Hash)
		// The rate of the copy somebody is watching, else of the one the hash is of.
		if f := s.a.Catalog.Playable().Facts(c); f != nil && fps == 0 && (ok || string(c.Source) == source) {
			fps = f.FPS
		}
		if ok {
			q.Hash = hash
			break
		}
	}
	return q, fps
}

// search asks the service and keeps what it offered, so that only an offer can be fetched.
func (s *services) search(ctx context.Context, at aTitle, q opensubtitles.Query) ([]opensubtitles.Result, error) {
	a, err := s.account(ctx)
	if err != nil {
		return nil, err
	}
	if !a.Ready() {
		return nil, errNoService
	}
	found, err := s.online.Search(ctx, a, q)
	s.noteOnline(err)
	if err != nil {
		return nil, err
	}
	// The languages in the order asked, what was made for the file, what a person wrote, the most fetched.
	rank := func(x opensubtitles.Result) int {
		i := slices.Index(q.Languages, text.Lang(x.Lang))
		if i < 0 {
			i = len(q.Languages)
		}
		return i
	}
	bit := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(found, func(a, b opensubtitles.Result) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), bit(b.HashMatch)-bit(a.HashMatch), bit(a.Machine || a.AI)-bit(b.Machine || b.AI),
			bit(a.Foreign)-bit(b.Foreign), cmp.Compare(b.Downloads, a.Downloads))
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, o := range s.offers {
		if time.Since(o.at) > offersKept {
			delete(s.offers, k)
		}
	}
	if len(s.offers) < 1000 {
		for _, x := range found {
			s.offers[at.key+" "+strconv.FormatInt(x.File, 10)] = offer{x, time.Now()}
		}
	}
	return found, nil
}

func (s *services) findSubtitles(w http.ResponseWriter, r *http.Request, who api.Who) error {
	at, err := s.forViewer(who, r.PathValue("key"))
	if err != nil {
		return err
	}
	prefs, err := api.ReadPrefs(r.Context(), s.st, who.Profile.ID)
	if err != nil {
		return err
	}
	languages := prefs.Languages
	if l := prefs.Subtitles; l != "auto" && l != "off" && text.Lang(l) != "" {
		languages = append([]string{text.Lang(l)}, slices.DeleteFunc(slices.Clone(languages), func(x string) bool { return x == text.Lang(l) })...)
	}
	switch l := r.URL.Query().Get("lang"); {
	case l == "all":
		languages = nil
	case l != "":
		if text.Lang(l) == "" {
			return bad("That is no language.")
		}
		languages = []string{text.Lang(l)}
	}
	q, fps := s.query(r.Context(), at, r.URL.Query().Get("source"), languages)
	found, err := s.search(r.Context(), at, q)
	if err != nil {
		return onlineFail(err, s.online.Quota())
	}
	kept, err := s.st.Subtitles(r.Context(), at.key)
	if err != nil {
		return err
	}
	out := api.SubtitleOffers{Items: []api.SubtitleOffer{}}
	for _, x := range found {
		o := api.SubtitleOffer{ID: strconv.FormatInt(x.File, 10), Lang: x.Lang, Release: named(x.Release), Downloads: x.Downloads,
			Hearing: x.Hearing, Machine: x.Machine, AI: x.AI, Foreign: x.Foreign, Match: x.HashMatch}
		if x.FPS > 0 && fps > 0 && (x.FPS-fps > 0.1 || fps-x.FPS > 0.1) {
			o.FPS = x.FPS
		}
		for _, v := range kept {
			if v.Origin == originOnline && v.Ref == o.ID {
				o.Kept = v.ID
			}
		}
		out.Items = append(out.Items, o)
	}
	out.Left, out.Allowed, out.Reset = left(s.online.Quota())
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (s *services) fetchSubtitle(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.SubtitleFetch
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	at, err := s.forViewer(who, r.PathValue("key"))
	if err != nil {
		return err
	}
	// One that is here costs nothing, whenever it was found.
	kept, err := s.st.Subtitles(r.Context(), at.key)
	if err != nil {
		return err
	}
	for _, v := range kept {
		if v.Origin == originOnline && v.Ref == in.ID {
			return api.WriteJSON(w, r, http.StatusOK, wireSubtitle(v))
		}
	}
	s.mu.Lock()
	o, ok := s.offers[at.key+" "+in.ID]
	s.mu.Unlock()
	// A search clears out old offers, but there may have been none since.
	if !ok || time.Since(o.at) > offersKept {
		return &api.Fail{Status: http.StatusConflict, Code: "search_again", Message: "That list is old. Search again."}
	}
	v, err := s.fetch(r.Context(), at, o.Result)
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusCreated, wireSubtitle(v))
}

// fetch brings one in and keeps it. It costs one of the day.
func (s *services) fetch(ctx context.Context, at aTitle, x opensubtitles.Result) (store.Subtitle, error) {
	// One at a time, so that two screens pressing the same one spend the day once.
	s.fetching.Lock()
	defer s.fetching.Unlock()
	ref := strconv.FormatInt(x.File, 10)
	kept, err := s.st.Subtitles(ctx, at.key)
	if err != nil {
		return store.Subtitle{}, err
	}
	for _, v := range kept {
		if v.Origin == originOnline && v.Ref == ref {
			return v, nil
		}
	}
	a, err := s.account(ctx)
	if err != nil {
		return store.Subtitle{}, err
	}
	if !a.Ready() {
		return store.Subtitle{}, errNoService
	}
	data, err := s.online.Download(ctx, a, x.File)
	s.noteOnline(err)
	if errors.Is(err, subs.ErrBig) {
		return store.Subtitle{}, &api.Fail{Status: http.StatusBadGateway, Code: "no_subtitles", Message: "That file is far too large to be subtitles. Choose another."}
	}
	if err != nil {
		return store.Subtitle{}, onlineFail(err, s.online.Quota())
	}
	lang := text.Lang(x.Lang)
	file, err := subs.Parse(data, lang)
	if err != nil {
		s.a.cfg.Log.Warn("subtitles: a downloaded file could not be read", "err", err)
		return store.Subtitle{}, &api.Fail{Status: http.StatusBadGateway, Code: "no_subtitles", Message: "What OpenSubtitles sent has no subtitles in it. Choose another."}
	}
	return s.keep(ctx, at, store.Subtitle{Lang: lang, Name: named(x.Release), Hearing: x.Hearing, Machine: x.Machine || x.AI, Origin: originOnline, Ref: ref}, file.Cues)
}

// ---- fetching by itself ----

// Began looks for subtitles in somebody's language for what they just started, when a grown-up
// turned that on. Never for a child, a title for adults, or somebody who has subtitles off.
func (s *services) Began(who model.Viewer, key, speech string, tracks []api.TextTrack, caps api.Caps) {
	if !who.Adult || who.Profile == "" {
		return
	}
	s.background.Go(func() {
		ctx, cancel := context.WithTimeout(s.ctx, autoLimit)
		defer cancel()
		if err := s.auto(ctx, who.Profile, key, speech, tracks, caps); err != nil && ctx.Err() == nil {
			s.a.cfg.Log.Info("subtitles: none were fetched by itself", "err", err)
		}
	})
}

func (s *services) auto(ctx context.Context, profile, key, speech string, tracks []api.TextTrack, caps api.Caps) error {
	setting, err := s.subtitleSetting(ctx)
	if err != nil || !setting.Auto {
		return err
	}
	at, ok := s.titleOf(key)
	if !ok || at.t.Adult {
		return nil
	}
	prefs, err := api.ReadPrefs(ctx, s.st, profile)
	if err != nil || prefs.Subtitles == "off" || len(prefs.Languages) == 0 {
		return err
	}
	lang := prefs.Languages[0]
	if l := text.Lang(prefs.Subtitles); prefs.Subtitles != "auto" && l != "" {
		lang = l
	}
	// Speech they understand needs none, unless they want subtitles always.
	understood := speech != "" && slices.Contains(prefs.Languages, text.Lang(speech))
	if understood && (prefs.Subtitles == "auto" || prefs.SubtitlesWhen == "foreign") {
		return nil
	}
	for _, t := range tracks {
		if text.Lang(t.Lang) == lang && !t.Forced && (t.Kind != "image" || caps.Pictures) {
			return nil
		}
	}
	kept, err := s.st.Subtitles(ctx, at.key)
	if err != nil || slices.ContainsFunc(kept, func(v store.Subtitle) bool { return v.Lang == lang }) {
		return err
	}
	s.mu.Lock()
	again := at.key + " " + lang
	if t, ok := s.tried[again]; ok && time.Since(t) < autoRest {
		s.mu.Unlock()
		return nil
	}
	if len(s.tried) > 5000 {
		clear(s.tried)
	}
	s.tried[again] = time.Now()
	s.mu.Unlock()
	q, _ := s.query(ctx, at, "", []string{lang})
	found, err := s.search(ctx, at, q)
	if err != nil {
		return err
	}
	// Only one a person wrote for the whole film.
	for _, x := range found {
		if text.Lang(x.Lang) == lang && !x.Machine && !x.AI && !x.Foreign {
			_, err := s.fetch(ctx, at, x)
			return err
		}
	}
	return nil
}
