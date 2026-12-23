package dispatcharr

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// The shapes of GET /proxy/stats/. Pointers tell a missing section from an
// empty one. The live entries also carry the provider URL, password included;
// it is deliberately not named here, so it is never decoded.
type stats struct {
	Live *struct {
		Channels *[]liveChannel `json:"channels"`
		Count    flex.Int       `json:"count"`
	} `json:"live"`
	VOD *struct {
		Items *[]vodItem `json:"vod_connections"`
		Total flex.Int   `json:"total_connections"`
		Now   flex.Float `json:"timestamp"` // by the engine's clock, as every time in it
	} `json:"vod"`
	Catchup *struct {
		Sessions *[]catchupSession `json:"timeshift_sessions"`
		Total    flex.Int          `json:"total_connections"`
	} `json:"catchup"`
}

type client struct {
	ID        flex.String `json:"client_id"`
	Agent     flex.String `json:"user_agent"`
	IP        flex.String `json:"ip_address"` // live and catch-up
	ClientIP  flex.String `json:"client_ip"`  // VOD
	UserID    flex.String `json:"user_id"`
	User      flex.String `json:"username"`     // catch-up only
	Connected flex.Float  `json:"connected_at"` // unix seconds, a string for VOD
	Duration  flex.Float  `json:"duration"`
}

type liveChannel struct {
	UUID    flex.String `json:"channel_id"`
	State   flex.String `json:"state"`
	Name    flex.String `json:"channel_name"`
	Uptime  flex.Float  `json:"uptime"`
	Count   flex.Int    `json:"client_count"`
	Clients []client    `json:"clients"`
}

type vodItem struct {
	Name flex.String `json:"content_name"`
	Type flex.String `json:"content_type"` // "movie" or "episode"
	Meta struct {
		Show     flex.String `json:"series_name"`
		Season   flex.Int    `json:"season_number"`
		Episode  flex.Int    `json:"episode_number"`
		Duration flex.Float  `json:"duration_secs"` // 40 or 100 minutes when the engine does not know
	} `json:"content_metadata"`
	Connections []filmClient `json:"connections"`
}

// filmClient is somebody who plays a film. The app fetches the file as fast as it comes
// and shows it from its own memory, so what says how things are is what moved, and when.
type filmClient struct {
	client
	Moved flex.Float `json:"last_activity"` // renewed with every 800 KB, and at the end
	Asked flex.Float `json:"last_seek_timestamp"`
	Sent  flex.Int   `json:"bytes_sent"` // of the request under way
	Size  flex.Int   `json:"total_content_size"`
}

type catchupSession struct {
	Session     flex.String `json:"session_id"`
	ChannelID   flex.Int    `json:"channel_id"`
	Name        flex.String `json:"channel_name"`
	Connections []client    `json:"connections"`
}

const op = "dispatcharr: activity"

// unknown is an answer that cannot be trusted to mean what it says.
func unknown(why string) error {
	return &neterr.Error{Op: op, Why: why, Kind: model.ErrUnavailable}
}

func (s *stats) check() error {
	if s.Live == nil || s.VOD == nil || s.Catchup == nil ||
		s.Live.Channels == nil || s.VOD.Items == nil || s.Catchup.Sessions == nil {
		return unknown("a part of the answer is missing")
	}
	vod, catchup := 0, 0
	for _, i := range *s.VOD.Items {
		vod += len(i.Connections)
	}
	for _, c := range *s.Catchup.Sessions {
		catchup += len(c.Connections)
	}
	if int(s.Live.Count) > len(*s.Live.Channels) || int(s.VOD.Total) > vod || int(s.Catchup.Total) > catchup {
		return unknown("the count and the list disagree")
	}
	return nil
}

// InUse implements model.Engine: one entry per client on the line. An error
// means unknown, never free.
func (e *Engine) InUse(ctx context.Context) ([]model.ExternalUse, error) {
	var s stats
	if err := e.call(ctx, op, http.MethodGet, "/proxy/stats/", nil, &s); err != nil {
		return nil, err
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	e.learn(ctx, &s)

	var out []model.ExternalUse
	now := e.now()
	for _, ch := range *s.Live.Channels {
		uuid := string(ch.UUID)
		if !validUUID(uuid) {
			return nil, unknown("a stream without a channel")
		}
		src := e.liveSource(uuid)
		use := func(c client, clientID string) model.ExternalUse {
			u := e.use("live|"+uuid+"|"+clientID, src, string(ch.Name), c)
			u.Sharable = true
			return u
		}
		for _, c := range ch.Clients {
			id := string(c.ID)
			if !validClientID(id) {
				id = ""
			}
			out = append(out, use(c, id))
		}
		if int(ch.Count) > len(ch.Clients) && len(ch.Clients) > 0 {
			out = append(out, use(client{}, "")) // more readers than the list shows
		}
		// Nobody on it, and not stopping: the engine keeps the channel, and the provider's
		// connection, for a moment after its last reader (longer with a Channel Shutdown Delay),
		// and has it for a moment before its first. Whose it was is for the line to say. The
		// count is read a little before the list, and may still have the one who left.
		if len(ch.Clients) == 0 && ch.State != "stopping" && ch.State != "stopped" {
			u := use(client{Connected: flex.Float(float64(now.Unix()) - float64(ch.Uptime))}, "")
			u.Empty = true
			out = append(out, u)
		}
	}
	films, err := e.films(ctx, &s, now)
	if err != nil {
		return nil, err
	}
	out = append(out, films...)
	for _, session := range *s.Catchup.Sessions {
		id := string(session.Session)
		if !validClientID(id) {
			return nil, unknown("a catch-up stream without an id")
		}
		var src model.SourceID
		if session.ChannelID > 0 {
			src = model.SourceID("live:" + strconv.FormatInt(int64(session.ChannelID), 10))
		}
		for _, c := range session.Connections {
			out = append(out, e.use("catchup||"+id, src, string(session.Name), c))
		}
	}

	if len(out) == 0 && len(*s.VOD.Items) == 0 && e.cfg.Active != nil {
		n, err := e.cfg.Active(ctx)
		if err != nil {
			return nil, neterr.New(op+" count", model.ErrUnavailable, err)
		}
		if n > 0 {
			return nil, unknown("nothing listed, yet streams are open")
		}
	}
	return out, nil
}

const (
	// movedLately is how fresh a film stream's last sign of life has to be to need no
	// second look. A stream that runs renews it every few seconds.
	movedLately = 20 * time.Second
	// leftAfter is how long after an app must have shown everything it was sent it is taken
	// to be left rather than paused for a moment.
	leftAfter = 20 * time.Minute
	// lastsAtMost is how long what an app was sent is taken to last when the engine doesn't
	// say how long the film is.
	lastsAtMost = 45 * time.Minute
)

// films lists who plays a film. The engine keeps listing sessions that are over, up to an
// hour after the last byte, and they hold neither an app nor a provider connection. Its own
// count of open streams leaves them out, so when something has not moved for a while that
// count is asked. It counts everybody only when our user has no stream limit, as
// docs/DISPATCHARR.md asks for.
func (e *Engine) films(ctx context.Context, s *stats, now time.Time) ([]model.ExternalUse, error) {
	type film struct {
		use   model.ExternalUse
		moved time.Time
		quiet bool
	}
	if t := stamp(s.VOD.Now); !t.IsZero() {
		now = t
	}
	var all []film
	sure := 0 // streams that certainly run
	eachClient(s, func(client) { sure++ })
	for _, c := range *s.Catchup.Sessions {
		sure += len(c.Connections)
	}
	for i := range *s.VOD.Items {
		item := &(*s.VOD.Items)[i]
		for j := range item.Connections {
			c := &item.Connections[j]
			id := string(c.ID)
			if !validClientID(id) {
				return nil, unknown("a film stream without an id")
			}
			// The engine names films by its own uuid, which no list of ours has.
			f := film{use: e.use("vod||"+id, "", string(item.Name), c.client)}
			if e.cfg.Film != nil {
				l := Listed{Name: f.use.Title}
				if item.Type == "episode" {
					l.Show, l.Season, l.Episode = plain(string(item.Meta.Show)), int(item.Meta.Season), int(item.Meta.Episode)
				}
				f.use.Title, f.use.Key = e.cfg.Film(l)
			}
			if c.Moved > 0 {
				f.moved = stamp(c.Moved)
				f.quiet = now.Sub(f.moved) > movedLately
				f.use.Idle = f.quiet && now.After(c.lasts(float64(item.Meta.Duration)).Add(leftAfter))
			}
			if f.quiet {
				sure--
			}
			all = append(all, f)
		}
	}
	if slices.ContainsFunc(all, func(f film) bool { return f.quiet }) && e.cfg.Active != nil {
		n, err := e.cfg.Active(ctx)
		if err != nil {
			return nil, neterr.New(op+" count", model.ErrUnavailable, err)
		}
		// Whatever is open beyond what certainly runs is the quiet ones that moved last.
		slices.SortStableFunc(all, func(a, b film) int { return b.moved.Compare(a.moved) })
		open := n - sure
		all = slices.DeleteFunc(all, func(f film) bool {
			if !f.quiet {
				return false
			}
			open--
			return open < 0
		})
	}
	out := make([]model.ExternalUse, len(all))
	for i, f := range all {
		out[i] = f.use
	}
	return out, nil
}

// lasts is when an app that shows a film without a pause runs out of what it was sent.
func (c *filmClient) lasts(seconds float64) time.Time {
	moved := stamp(c.Moved)
	began := max(c.Connected, c.Asked)
	if seconds <= 0 || seconds > 1e6 || c.Size <= 0 || c.Sent <= 0 || began <= 0 {
		return moved.Add(lastsAtMost)
	}
	part := min(1, float64(c.Sent)/float64(c.Size))
	end := stamp(began).Add(time.Duration(part * seconds * float64(time.Second)))
	if end.Before(moved) {
		return moved
	}
	return end
}

// stamp reads unix seconds, zero for nonsense.
func stamp(f flex.Float) time.Time {
	if f <= 0 || float64(f) >= math.MaxInt32*4 {
		return time.Time{}
	}
	return time.UnixMilli(int64(float64(f) * 1000)).UTC()
}

func (e *Engine) use(id string, src model.SourceID, name string, c client) model.ExternalUse {
	addr := string(c.IP)
	if addr == "" {
		addr = string(c.ClientIP)
	}
	addr = canonical(addr)
	u := model.ExternalUse{
		ID:     id,
		Source: src,
		Title:  plain(name),
		Addr:   addr,
		Agent:  string(c.Agent),
		Client: "Another app",
	}
	switch {
	case c.Connected > 0 && float64(c.Connected) < math.MaxInt32*4:
		u.Started = time.Unix(int64(c.Connected), 0).UTC()
	case c.Duration > 0 && c.Duration < 1e9:
		u.Started = e.now().Add(-time.Duration(float64(c.Duration) * float64(time.Second))).UTC()
	}
	if strings.HasPrefix(u.Agent, "Dispatcharr-DVR") {
		u.Client = "Dispatcharr recording"
	}
	e.mu.Lock()
	user := e.users[string(c.UserID)]
	e.mu.Unlock()
	if e.cfg.TV != "" && (user == e.cfg.TV || string(c.User) == e.cfg.TV) {
		u.Client = TheTV
	}
	if names := e.names.Load(); names != nil {
		if named := (*names)[addr]; named != "" {
			u.Client = named
		}
	}
	u.Ours = (e.cfg.UserAgent != "" && strings.HasPrefix(u.Agent, e.cfg.UserAgent)) ||
		e.own[user] || e.own[string(c.User)]
	if src != "" && e.cfg.Resolve != nil {
		title, channel := e.cfg.Resolve(src)
		if title != "" {
			u.Title = title
		}
		u.Channel = channel
	}
	return u
}

// plain drops control characters from a name the engine passed through.
func plain(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
	if len(s) > 200 {
		s = strings.ToValidUTF8(s[:200], "")
	}
	return s
}

func (e *Engine) liveSource(uuid string) model.SourceID {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id, ok := e.channels[uuid]; ok {
		return model.SourceID("live:" + strconv.Itoa(id))
	}
	return ""
}

// usersEvery limits how often an unknown user id sends us back to the list.
const usersEvery = time.Minute

// learn fetches the channel ids and user names the stats refer to. Both only
// add detail: without them an entry has no Source, or is judged by its user
// agent alone, so a failure here does not make the line unknown.
func (e *Engine) learn(ctx context.Context, s *stats) {
	var uuids []string
	needUsers := false
	e.mu.Lock()
	for _, ch := range *s.Live.Channels {
		if _, ok := e.channels[string(ch.UUID)]; !ok && validUUID(string(ch.UUID)) {
			uuids = append(uuids, string(ch.UUID))
		}
	}
	if (len(e.own) > 0 || e.cfg.TV != "") && e.now().Sub(e.usersAt) >= usersEvery {
		eachClient(s, func(c client) {
			if id := string(c.UserID); id != "" && id != "0" && id != "None" {
				if _, ok := e.users[id]; !ok {
					needUsers = true
				}
			}
		})
	}
	if needUsers {
		e.usersAt = e.now()
	}
	e.mu.Unlock()

	if len(uuids) > 0 {
		var found []struct {
			ID   flex.Int    `json:"id"`
			UUID flex.String `json:"uuid"`
		}
		err := e.call(ctx, "dispatcharr: channels", http.MethodPost, "/api/channels/channels/by-uuids/",
			map[string][]string{"uuids": uuids}, &found)
		if err == nil {
			e.mu.Lock()
			for _, c := range found {
				if c.ID > 0 {
					e.channels[string(c.UUID)] = int(c.ID)
				}
			}
			e.mu.Unlock()
		}
	}
	if needUsers {
		// The list carries passwords and keys; only these two fields are read.
		var users []struct {
			ID   flex.String `json:"id"`
			Name flex.String `json:"username"`
		}
		if err := e.call(ctx, "dispatcharr: users", http.MethodGet, "/api/accounts/users/", nil, &users); err == nil {
			e.mu.Lock()
			for _, u := range users {
				e.users[string(u.ID)] = string(u.Name)
			}
			e.mu.Unlock()
		}
	}
}

func eachClient(s *stats, fn func(client)) {
	for _, ch := range *s.Live.Channels {
		for _, c := range ch.Clients {
			fn(c)
		}
	}
	for _, i := range *s.VOD.Items {
		for _, c := range i.Connections {
			fn(c.client)
		}
	}
}
