package app

import (
	"context"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// Parts are what this half plugs into the API server. The catalog half adds its own.
func (p *Playback) Parts() api.Parts {
	return api.Parts{
		Line: lamp{p.play}, Playing: p.play, Source: p, Features: p.features, Zone: func() string { return p.house.Load().Zone }, ScreenGone: p.play.StopScreen, Expires: p.SubscriptionEnds,
		OnStream: func(who api.Who) []api.Message {
			var out []api.Message
			for _, q := range p.play.PromptsFor(who.Viewer()) {
				out = append(out, api.Message{Event: "prompt", Data: q})
			}
			return out
		},
	}
}

type lamp struct{ *play.Player }

func (l lamp) Line(v model.Viewer) *api.Line {
	now := l.LineFor(v)
	return &now
}

func (l lamp) LineNow(ctx context.Context, v model.Viewer) *api.Line {
	now := l.Player.LineNow(ctx, v)
	return &now
}

func (p *Playback) features() api.Features {
	f := api.Features{GPU: p.film.GPU(), Transcode: p.film.CanConvert(), Recording: true, Catchup: true}
	if c := p.room.now.Load(); c != nil && c.engine != nil {
		if p.line.Status().Problem == "" {
			f.Engine = c.engine.Name()
		}
		if f.EngineAdmin = c.src.AdminURL; f.EngineAdmin == "" {
			f.EngineAdmin = c.src.URL
		}
	}
	f.TVWaits = p.room.AsTV() == nil && p.othersSeen.Load()
	return f
}

// Routes attaches everything about playing.
func (p *Playback) Routes(s *api.Server) {
	s.Handle("POST /api/play", p.postPlay)
	s.Handle("POST /api/play/{id}/beat", p.beat)
	s.Handle("POST /api/play/{id}/seek", p.seek)
	s.Handle("DELETE /api/play/{id}", p.end)
	s.Handle("POST /api/play/{id}", p.lastBeat)

	p.secondRoutes(s)
	s.Handle("GET /api/line", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return api.WriteJSON(w, r, http.StatusOK, p.play.LineNow(r.Context(), who.Viewer()))
	})
	s.Handle("POST /api/line/stop", p.stopLine)
	s.Handle("POST /api/line/back", p.lineBack)
	s.Handle("POST /api/house/device", p.nameDevice)
	s.Handle("POST /api/prompts/{id}", p.answer)

	s.Handle("GET /api/recordings", p.recordings)
	s.Handle("POST /api/recordings", p.record)
	s.Handle("PUT /api/recordings/{id}", p.editRecording)
	s.Handle("POST /api/recordings/{id}/stop", p.stopRecording)
	s.Handle("DELETE /api/recordings/{id}", p.deletes(p.keep.Remove))
	s.Handle("PUT /api/recordings/{id}/goes", p.goAfter)
	p.seriesRoutes(s)

	media := func(w http.ResponseWriter, r *http.Request, _ api.Who) error {
		p.play.ServeHTTP(w, r) // the token in the path is the permission
		return nil
	}
	for _, path := range []string{"/m/{token}/index.m3u8", "/m/{token}/{name}", "/m/{token}/file", "/m/{token}/text/{file}"} {
		s.Handle("GET "+path, media)
	}
	s.Handle("POST /api/titles/{key}/fetch", p.bring)
	s.Handle("DELETE /api/titles/{key}/fetch", p.dontBring)
}

// marker is a catalog that knows what a person said of things: the recorder's cards come without it.
type marker interface {
	Mark(ctx context.Context, who model.Viewer, cards []*api.Card) error
}

func (p *Playback) recordings(w http.ResponseWriter, r *http.Request, who api.Who) error {
	out := p.keep.List(who.Viewer())
	if m, ok := p.c.Catalog.(marker); ok {
		cards := make([]*api.Card, len(out))
		for i := range out {
			cards[i] = &out[i].Card
		}
		if err := m.Mark(r.Context(), who.Viewer(), cards); err != nil {
			return err
		}
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

// said turns an error with words for people into an answer. The rest is logged by the
// server; upstream errors name no address.
func said(err error) error {
	status, body := play.Explain(err)
	if status == http.StatusInternalServerError {
		return err
	}
	return &api.Fail{Status: status, Code: body.Code, Message: body.Message, Key: body.Key}
}

func played(w http.ResponseWriter, r *http.Request, s *api.Session, c *api.Conflict, err error) error {
	switch {
	case err != nil && r.Context().Err() != nil:
		return r.Context().Err() // the screen went away
	case err != nil:
		return said(err)
	case c != nil:
		return api.WriteJSON(w, r, http.StatusConflict, c)
	}
	return api.WriteJSON(w, r, http.StatusOK, s)
}

func (p *Playback) postPlay(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.PlayRequest
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if in.Still != nil && (*in.Still < 0 || *in.Still > api.MaxStillHours) {
		return bad(api.StillHoursSay)
	}
	if m := in.StillMinutes; m != nil && *m != 0 && *m != 15 && *m != 30 {
		return bad(api.StillMinutesSay)
	}
	s, c, err := p.play.Play(r.Context(), who.Viewer(), who.Away, in)
	reachable(s, who)
	if err == nil && s != nil && in.Beside == "" {
		p.wentOn(r.Context(), who, in.Target.Key)
	}
	return played(w, r, s, c, err)
}

// wentOn: a screen plays key. Where it asks for a PIN every time and one had opened something else, that is shut again. What
// plays already goes on without it (play.goesOn), and so does what key now stands beside.
func (p *Playback) wentOn(ctx context.Context, who api.Who, key string) {
	if p.c.Auth == nil || who.Opened == "" || who.Opened == p.c.Store.Resolve(key) {
		return
	}
	shut, err := p.c.Auth.Left(ctx, who.Screen.ID, who.Opened)
	if err != nil {
		p.log.Error("app: shutting what a PIN had opened", "error", err)
	} else if shut {
		p.c.Hub.ToScreen(who.Screen.ID, "changed", api.Changed{What: "locks"})
	}
}

func (p *Playback) seek(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.SeekRequest
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if in.Start <= 0 {
		return bad("Choose a time.")
	}
	s, c, err := p.play.Seek(r.Context(), who.Viewer(), r.PathValue("id"), in.Start, in.Last)
	reachable(s, who)
	return played(w, r, s, c, err)
}

func (p *Playback) beat(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.Beat
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	out, err := p.play.Beat(r.Context(), who.Viewer(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (p *Playback) end(w http.ResponseWriter, r *http.Request, who api.Who) error {
	p.play.Stop(who.Viewer(), r.PathValue("id"))
	api.NoContent(w)
	return nil
}

// lastBeat is what a page sends as it goes away: where it was, and with ?end=1 that it
// is over.
func (p *Playback) lastBeat(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.Beat
	if r.ContentLength != 0 {
		if err := api.ReadJSON(w, r, &in); err != nil {
			return err
		}
	}
	id := r.PathValue("id")
	var err error
	if in.State != "" {
		_, err = p.play.Beat(r.Context(), who.Viewer(), id, in)
	}
	if r.URL.Query().Get("end") == "1" {
		p.play.Stop(who.Viewer(), id) // whatever became of the beat
	}
	if err != nil {
		return err
	}
	api.NoContent(w)
	return nil
}

func (p *Playback) stopLine(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.LineStop
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := p.play.StopLine(r.Context(), who.Viewer(), in.Holder); err != nil {
		return said(err)
	}
	api.NoContent(w)
	return nil
}

// lineBack gives the line to the app it was taken from.
func (p *Playback) lineBack(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.LineStop
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	out, err := p.play.GiveBack(who.Viewer(), in.Holder)
	if err != nil {
		return said(err)
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

// nameDevice is the answer to "What is this?", asked once about every new device of another app.
func (p *Playback) nameDevice(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	var in api.DeviceAnswer
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	name := strings.Join(strings.Fields(in.Name), " ")
	if _, err := netip.ParseAddr(in.Addr); err != nil || len(name) > 60 {
		return bad("Enter a device name of up to 60 characters.")
	}
	var err error
	if name == "" {
		err = p.c.Store.LeaveDevice(r.Context(), in.Addr)
	} else {
		err = p.c.Store.SetDeviceName(r.Context(), in.Addr, name, time.Now().Unix())
	}
	if err != nil {
		return err
	}
	p.nameDevices(r.Context())
	p.c.Hub.ToAdults("changed", api.Changed{What: "house"}) // the settings list the names
	look, cancel := context.WithTimeout(r.Context(), lookAfterName)
	defer cancel()
	p.line.Look(look) // so that the lamp says it at once
	api.NoContent(w)
	return nil
}

// lookAfterName is how long the answer waits for the engine to list the device again.
const lookAfterName = 2 * time.Second

func (p *Playback) answer(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.PromptAnswer
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := p.play.Answer(who.Viewer(), r.PathValue("id"), in.Option); err != nil {
		return said(err)
	}
	api.NoContent(w)
	return nil
}

// ---- recordings ----

func number(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: "This is no longer available."}
	}
	return id, nil
}

// deletes is a DELETE by number. ?stamp= is that of the thing as it was pressed on: another one by now keeps it.
func (p *Playback) deletes(do func(context.Context, model.Viewer, int64, string) error) api.Handler {
	return func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		id, err := number(r)
		if err != nil {
			return err
		}
		if err := do(r.Context(), who.Viewer(), id, r.URL.Query().Get("stamp")); err != nil {
			return said(err)
		}
		api.NoContent(w)
		return nil
	}
}

func (p *Playback) record(w http.ResponseWriter, r *http.Request, who api.Who) error {
	h := p.house.Load()
	in := api.RecordRequest{PadStart: h.PadStart, PadStop: h.PadStop} // for what is left out
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	rec, err := p.keep.Add(r.Context(), who.Viewer(), in)
	if err != nil {
		return said(err)
	}
	return api.WriteJSON(w, r, http.StatusOK, rec)
}

func (p *Playback) editRecording(w http.ResponseWriter, r *http.Request, who api.Who) error {
	id, err := number(r)
	if err != nil {
		return err
	}
	had, err := p.keep.Recording(r.Context(), id)
	if err != nil {
		return said(err)
	}
	in := api.RecordRequest{PadStart: had.PadStart, PadStop: had.PadStop} // for what is left out
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	rec, err := p.keep.Update(r.Context(), who.Viewer(), id, in)
	if err != nil {
		return said(err)
	}
	return api.WriteJSON(w, r, http.StatusOK, rec)
}

// goAfter is how many days one recording stays.
func (p *Playback) goAfter(w http.ResponseWriter, r *http.Request, who api.Who) error {
	id, err := number(r)
	if err != nil {
		return err
	}
	var in api.GoesRequest
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	rec, err := p.keep.GoAfter(r.Context(), who.Viewer(), id, in.Days)
	if err != nil {
		return said(err)
	}
	return api.WriteJSON(w, r, http.StatusOK, rec)
}

func (p *Playback) stopRecording(w http.ResponseWriter, r *http.Request, who api.Who) error {
	id, err := number(r)
	if err != nil {
		return err
	}
	rec, err := p.keep.Stop(r.Context(), who.Viewer(), id)
	if err != nil {
		return said(err)
	}
	return api.WriteJSON(w, r, http.StatusOK, rec)
}

// bring answers POST /api/titles/{key}/fetch.
func (p *Playback) bring(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in struct {
		Source model.SourceID `json:"source"`
	}
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	st, err := p.play.Bring(r.Context(), who.Viewer(), r.PathValue("key"), in.Source)
	if err != nil {
		return said(err)
	}
	return api.WriteJSON(w, r, http.StatusOK, st)
}

// dontBring answers DELETE /api/titles/{key}/fetch. What has arrived stays until the
// room is needed.
func (p *Playback) dontBring(w http.ResponseWriter, r *http.Request, who api.Who) error {
	if err := p.play.DontBring(r.Context(), who.Viewer(), r.PathValue("key")); err != nil {
		return said(err)
	}
	api.NoContent(w)
	return nil
}
