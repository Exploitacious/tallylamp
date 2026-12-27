package film

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/vtt"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Playback is a film as one screen gets it. Serve answers for these names, all
// of them relative to one directory:
//
//	index.m3u8            the main playlist (AsHLS)
//	file                  the file as it is (AsFile), with byte ranges
//	v.m3u8 v.mp4 v-N.m4s  picture, with the sound when there is one track
//	aID.m3u8 ...          one sound track
//	tID.m3u8 tID-N.vtt    one subtitle track
type Playback struct {
	r     *Reader
	m     *media
	d     Decision
	sound []voice
	text  []*track
	mixed bool // the only sound track travels with the picture
	whole bool // closing it closes the reader
	conv  *session

	mu    sync.Mutex
	kept  map[string][]byte // converted sound, recent
	keys  []string
	roomy bool // a growing list has been served
}

// voice is one sound track on offer.
type voice struct {
	*track
	convert bool
	out     int // channels, when it is converted
}

// channelsFor is how many channels converted sound keeps: 5.1 where the film has it, the
// screen plays it and the person wants it, else a stereo mix.
func channelsFor(t *track, d Decision) int {
	if t.channels >= 5 && !d.Stereo {
		return 6
	}
	return 2
}

// CannotPlay is a film no way of playing fits. Say is a sentence for the screen.
type CannotPlay struct{ Say string }

func (e *CannotPlay) Error() string { return "film: " + e.Say }

// Play opens a film from a position for one screen and decides how it plays
// there. Closing the playback closes the film. line is as in OpenAt.
func (s *Store) Play(ctx context.Context, src model.SourceID, ext string, at time.Duration, ask Ask, line func(model.Priority) (model.Grant, error)) (*Playback, error) {
	r, err := s.openAt(ctx, src, ext, at, line, opening{direct: ask.Caps.MKV || ask.Original})
	if err != nil {
		return nil, err
	}
	p, err := r.Play(r.Decide(ask))
	if err != nil {
		r.Close()
		return nil, err
	}
	p.whole = true
	return p, nil
}

// Play prepares a playback. It fails with CannotPlay when the decision says so,
// or when a conversion cannot be set up.
func (r *Reader) Play(d Decision) (*Playback, error) {
	if d.Mode == "" {
		return nil, &CannotPlay{Say: d.Say}
	}
	p := &Playback{r: r, m: r.m, d: d, kept: map[string][]byte{}}
	if d.Mode == AsHLS && p.m.demux != nil {
		if err := p.m.demux.ready(); err != nil {
			return nil, err
		}
		can := r.f.s.CanConvert()
		for _, t := range p.m.of(mp4.Audio) {
			switch {
			case t.packable() && d.Caps.Hears(t.codec):
				p.sound = append(p.sound, voice{t, false, t.channels})
			case t.raw.id != "" && can:
				p.sound = append(p.sound, voice{t, true, channelsFor(t, d)})
			}
		}
		if !d.Silent {
			p.text = p.m.of(mp4.Text)
		}
	}
	p.mixed = d.Mode == AsHLS && !d.Convert && !d.Silent && len(p.sound) == 1 && !p.sound[0].convert
	if d.Convert {
		var err error
		if p.conv, err = newSession(p); err != nil {
			return nil, err
		}
		if len(p.sound) == 0 && len(p.m.of(mp4.Audio)) > 0 { // only ffmpeg can reach the sound
			for i, t := range p.m.of(mp4.Audio) {
				if t == p.m.first(mp4.Audio) {
					p.conv.heard, p.conv.channels = t.channels, channelsFor(t, d)
					p.conv.sound = i
				}
			}
			p.mixed = true
		}
	}
	r.mu.Lock()
	r.plays = append(r.plays, p)
	r.mu.Unlock()
	if r.ctx.Err() != nil { // closed meanwhile
		p.Close()
		return nil, ErrClosed
	}
	return p, nil
}

// Close ends the playback and any conversion behind it, and the film too when
// Store.Play opened it.
func (p *Playback) Close() {
	if p.conv != nil {
		p.conv.close()
	}
	if p.whole {
		p.r.Close()
	}
}

// Rest is Reader.Rest.
func (p *Playback) Rest(away bool) { p.r.Rest(away) }

// Info says what the film is made of.
func (p *Playback) Info() model.FilmInfo { return p.m.info }

// Mode is AsFile or AsHLS.
func (p *Playback) Mode() string { return p.d.Mode }

// Say is why it plays the way it does, in plain words.
func (p *Playback) Say() string { return p.d.Say }

var endings = regexp.MustCompile(`(?i)^\W*(?:end(?:ing)?|closing)?\s*(?:credits?|titles)\b|^\W*(?:outro|ending)\b`)

// Credits is the second at which the credits start, going by the file's own
// chapter names; 0 when it does not say.
func (p *Playback) Credits() float64 {
	for _, c := range slices.Backward(p.m.info.Chapters) {
		if c.Start > p.m.info.Seconds/2 && endings.MatchString(c.Name) {
			return c.Start
		}
	}
	return 0
}

// ServeHTTP serves the last part of the path. See Serve.
func (p *Playback) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	p.Serve(w, q, path.Base(q.URL.Path))
}

// Entry is the name to give the player: the main playlist or the file.
func (p *Playback) Entry() string {
	if p.d.Mode == AsFile {
		return "file"
	}
	return "index.m3u8"
}

// Path is how the film gets to the screen, for people who like to know.
func (p *Playback) Path() string {
	if p.conv != nil && p.conv.onGPU() {
		return p.d.Path + " (GPU)"
	}
	return p.d.Path
}

// direct: the screen gets the file and finds the tracks in it itself.
func (p *Playback) direct() bool { return p.d.Mode == AsFile && p.d.Caps.MKV }

// Audio lists the sound tracks in the order players number them.
func (p *Playback) Audio() []model.Track {
	if p.direct() {
		return p.inFile(mp4.Audio)
	}
	if p.d.Mode == AsFile || p.m.demux == nil {
		return p.list(p.m.of(mp4.Audio))
	}
	out := make([]*track, len(p.sound))
	for i, v := range p.sound {
		out[i] = v.track
	}
	return p.list(out)
}

// Text lists the subtitle tracks in the order players number them.
func (p *Playback) Text() []model.Track {
	if p.direct() {
		return p.inFile(mp4.Text)
	}
	return p.list(p.text)
}

// plainNames are what ffprobe calls some formats, and what the rest of this package calls them.
var plainNames = map[string]string{
	"hdmv_pgs_subtitle": "pgs", "dvd_subtitle": "vobsub", "mp4s": "vobsub", "dvb_subtitle": "dvbsub", "subrip": "srt", "mov_text": "tx3g",
}

// inFile is every track of a kind as the file has it, for a player that finds them there itself:
// in the file's order and by the file's own numbers, those no browser could be given included, and
// without those its reader does not find (reads.go).
func (p *Playback) inFile(k mp4.Kind) []model.Track {
	out := []model.Track{}
	for _, t := range p.m.tracks {
		if t.kind != k || t.unread {
			continue
		}
		codec := cmp.Or(plainNames[t.codec], t.codec)
		kind := "audio"
		if k == mp4.Text {
			kind = "text"
			if codec == "pgs" || codec == "vobsub" || codec == "dvbsub" {
				kind = "image"
			}
		}
		out = append(out, model.Track{ID: t.num, Kind: kind, Codec: codec, Lang: t.lang, Name: t.name, Default: t.def, Forced: t.forced,
			Channels: t.channels, Role: t.role})
	}
	return out
}

func (p *Playback) list(ts []*track) []model.Track {
	out := []model.Track{}
	for _, t := range ts {
		for _, x := range p.m.info.Tracks {
			if x.ID == t.id {
				out = append(out, x)
			}
		}
	}
	return out
}

var mediaName = regexp.MustCompile(`^(v|[at]([0-9]{1,10}))(?:-([0-9]{1,7}))?\.(m3u8|mp4|m4s|vtt)$`)

// Serve answers one media request. It writes the response, errors included.
func (p *Playback) Serve(w http.ResponseWriter, q *http.Request, name string) {
	if q.Method != http.MethodGet && q.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Only reading is possible here.", http.StatusMethodNotAllowed)
		return
	}
	if p.r.ctx.Err() != nil {
		p.fail(w, q, ErrClosed)
		return
	}
	if name == "file" {
		p.serveFile(w, q)
		return
	}
	if p.d.Mode != AsHLS {
		p.fail(w, q, errNoSegment)
		return
	}
	if name == "index.m3u8" {
		b, err := p.main(q.Context())
		p.send(w, q, "application/vnd.apple.mpegurl", b, err, false)
		return
	}
	x := mediaName.FindStringSubmatch(name)
	if x == nil {
		p.fail(w, q, errNoSegment)
		return
	}
	id, n := 0, -1
	if x[2] != "" {
		id, _ = strconv.Atoi(x[2]) // ten digits at most
	}
	if x[3] != "" {
		n, _ = strconv.Atoi(x[3])
	}
	switch kind, ext := x[1][0], x[4]; {
	case ext == "m3u8" && n < 0:
		next, err := strconv.Atoi(q.URL.Query().Get("_HLS_msn"))
		if err != nil || next < 0 {
			next = 0
		}
		b, err := p.playlist(q.Context(), kind, id, next)
		p.send(w, q, "application/vnd.apple.mpegurl", b, err, false)
	case ext == "mp4" && n < 0 && kind != 't':
		b, err := p.init(q.Context(), kind, id)
		p.send(w, q, "video/mp4", b, err, true)
	case ext == "m4s" && n >= 0 && kind == 'v':
		b, err := p.picture(q.Context(), n)
		p.send(w, q, "video/mp4", b, err, true)
	case ext == "m4s" && n >= 0 && kind == 'a':
		b, err := p.voice(q.Context(), id, n)
		p.send(w, q, "video/mp4", b, err, true)
	case ext == "vtt" && n >= 0 && kind == 't':
		b, err := p.subtitles(q.Context(), id, n)
		p.send(w, q, "text/vtt; charset=utf-8", b, err, false)
	default:
		p.fail(w, q, errNoSegment)
	}
}

func (p *Playback) serveFile(w http.ResponseWriter, q *http.Request) {
	typ := "application/octet-stream"
	switch p.m.info.Container {
	case "mp4":
		typ = "video/mp4"
	case "mkv":
		typ = "video/x-matroska"
	case "avi":
		typ = "video/x-msvideo"
	case "mpegts":
		typ = "video/mp2t"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, q, "", time.Time{}, p.r.file(q.Context()))
}

// send writes a finished answer. lasting answers never change under their name.
func (p *Playback) send(w http.ResponseWriter, q *http.Request, typ string, b []byte, err error, lasting bool) {
	if err != nil {
		p.fail(w, q, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Content-Length", strconv.Itoa(len(b)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	if lasting {
		h.Set("Cache-Control", "private, max-age=86400, immutable")
	}
	if q.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(b); err != nil {
		p.r.f.s.log.Debug("film: the screen hung up", "err", err)
	}
}

func (p *Playback) fail(w http.ResponseWriter, q *http.Request, err error) {
	h := w.Header()
	h.Del("Cache-Control")
	h.Set("Cache-Control", "no-store")
	var late *WaitError
	switch {
	case q.Context().Err() != nil: // nobody is listening
		return
	case errors.Is(err, errNoSegment):
		http.Error(w, "There is nothing here.", http.StatusNotFound)
	case errors.Is(err, ErrClosed), errors.Is(err, ErrChanged):
		http.Error(w, "This playback has ended.", http.StatusGone)
	case errors.As(err, &late):
		h.Set("Retry-After", "2")
		h.Set("X-Waiting-For", late.For)
		http.Error(w, "This part of the film has not arrived yet.", http.StatusServiceUnavailable)
	default:
		p.r.f.s.log.Warn("film: could not serve", "source", p.r.f.src, "err", err)
		http.Error(w, "This part of the film could not be read.", http.StatusBadGateway)
	}
}

func (p *Playback) voiceOf(id int) (voice, bool) {
	for _, v := range p.sound {
		if v.id == id {
			return v, true
		}
	}
	return voice{}, false
}

func (p *Playback) textOf(id int) *track {
	for _, t := range p.text {
		if t.id == id {
			return t
		}
	}
	return nil
}

func (v voice) strings() string {
	if v.convert {
		return "mp4a.40.2"
	}
	return v.str
}

// main is the playlist of playlists.
func (p *Playback) main(ctx context.Context) ([]byte, error) {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n")
	var peak int64
	closed := p.d.Convert
	if p.m.index != nil && !closed {
		peak, closed = p.m.index.measured()
	}
	if closed {
		b.WriteString("#EXT-X-INDEPENDENT-SEGMENTS\n")
	}
	codecs := []string{}
	var rate, soundRate int64
	group := ""
	if !p.mixed && len(p.sound) > 0 {
		group = "sound"
		used := map[string]bool{}
		def := defaultOf(p.sound)
		seen := map[string]bool{}
		for i, v := range p.sound {
			soundRate = max(soundRate, v.heard())
			if s := v.strings(); !seen[s] {
				seen[s] = true
				codecs = append(codecs, s)
			}
			fmt.Fprintf(&b, "#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"sound\",NAME=%s%s,DEFAULT=%s,AUTOSELECT=YES,CHANNELS=\"%d\",URI=\"a%d.m3u8\"\n",
				quoted(unique(used, v.track, i)), language(v.lang), yes(i == def), max(v.out, 1), v.id)
		}
	}
	if len(p.text) > 0 {
		used := map[string]bool{}
		for i, t := range p.text {
			// Never on by default: the app turns subtitles on as the person prefers.
			fmt.Fprintf(&b, "#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID=\"text\",NAME=%s%s,DEFAULT=NO,AUTOSELECT=%s,FORCED=%s,URI=\"t%d.m3u8\"\n",
				quoted(unique(used, t, i)), language(t.lang), yes(t.forced), yes(t.forced), t.id)
		}
	}
	if p.d.Silent {
		v := p.sound[defaultOf(p.sound)]
		fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,CODECS=\"%s\",AUDIO=\"sound\"\na%d.m3u8\n", soundRate, strings.Join(codecs, ","), v.id)
		return []byte(b.String()), nil
	}
	v := p.m.first(mp4.Video)
	w, h, str := v.out.Width, v.out.Height, v.str
	if v.out.SarNum > 0 && v.out.SarDen > 0 {
		w = w * v.out.SarNum / v.out.SarDen
	}
	light := p.pictureOut().Light
	rangeOf := "SDR"
	if p.d.Convert {
		var err error
		if _, str, err = p.conv.header(ctx); err != nil {
			return nil, err
		}
		w, h = fit(v, p.d.Height)
		rate = int64(p.d.Kbps) * 1250
	} else {
		if p.mixed && len(p.sound) == 1 {
			str += "," + p.sound[0].str
		}
		switch v.video.Color.Transfer {
		case 16:
			rangeOf = "PQ"
		case 18:
			rangeOf = "HLG"
		}
		rate = max(int64(p.m.info.Quality.Kbps)*1200, peak)
		if p.mixed && len(p.sound) == 1 {
			rate += p.sound[0].heard()
		}
	}
	fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d", max(rate+soundRate, 1))
	if p.m.info.Quality.Kbps > 0 && !p.d.Convert {
		fmt.Fprintf(&b, ",AVERAGE-BANDWIDTH=%d", int64(p.m.info.Quality.Kbps)*1000)
	}
	fmt.Fprintf(&b, ",CODECS=\"%s\"", strings.Join(append([]string{str}, codecs...), ","))
	if w > 0 && h > 0 {
		fmt.Fprintf(&b, ",RESOLUTION=%dx%d", w, h)
	}
	if fps := p.m.info.Quality.FPS; fps > 0 {
		fmt.Fprintf(&b, ",FRAME-RATE=%.3f", fps)
	}
	b.WriteString(",VIDEO-RANGE=" + rangeOf)
	// Dolby Vision over a picture every HDR screen shows is told apart, so that nobody needs it.
	if !p.d.Convert && light.Profile() == 8 {
		brand := map[string]string{"PQ": "db1p", "HLG": "db4h"}[rangeOf]
		if brand != "" {
			fmt.Fprintf(&b, ",SUPPLEMENTAL-CODECS=\"dvh1.08.%02d/%s\"", light.Levels(), brand)
		}
	}
	if group != "" {
		b.WriteString(",AUDIO=\"sound\"")
	}
	if len(p.text) > 0 {
		b.WriteString(",SUBTITLES=\"text\"")
	}
	b.WriteString(",CLOSED-CAPTIONS=NONE\nv.m3u8\n")
	return []byte(b.String()), nil
}

func defaultOf(vs []voice) int {
	for i, v := range vs {
		if v.def {
			return i
		}
	}
	return 0
}

func yes(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}

// quoted is a playlist string. clean has already removed quotes and line breaks.
func quoted(s string) string { return `"` + s + `"` }

func language(l string) string {
	for _, r := range l {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
			return ""
		}
	}
	if l == "" {
		return ""
	}
	return ",LANGUAGE=" + quoted(l)
}

// unique gives a track a name no other in its group has, as the format demands.
func unique(used map[string]bool, t *track, i int) string {
	name := t.name
	if name == "" {
		name = t.lang
	}
	if name == "" {
		name = fmt.Sprintf("Track %d", i+1)
	}
	for n, base := 2, name; used[name]; n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	used[name] = true
	return name
}

// cuts returns the segments of a playlist once it has the one numbered next.
func (p *Playback) cuts(ctx context.Context, kind byte, next int) (cuts []cut, done bool, err error) {
	if kind == 'v' && p.conv != nil {
		return p.conv.cuts(), true, nil
	}
	if p.d.Caps.NativeHLS && !p.d.Caps.MSE && p.m.index.expected() {
		next = math.MaxInt - 1 // Apple's own player comes back too slowly for a list that is about to be whole
	}
	short, cancel := context.WithTimeout(ctx, p.r.f.s.opt.Wait)
	defer cancel()
	cuts, done, err = p.m.index.atLeast(short, next+1)
	if err != nil && ctx.Err() == nil && short.Err() != nil {
		if cuts, done, _ = p.m.index.list(); len(cuts) > 0 { // nothing new, which is an answer too
			return cuts, done, nil
		}
		return nil, false, p.r.f.why()
	}
	return cuts, done, err
}

// playlist lists the segments of one track. While the film's index is not here,
// or when it has none, the list grows: a player asks for the list that has
// segment next, and the answer waits until there is one.
func (p *Playback) playlist(ctx context.Context, kind byte, id, next int) ([]byte, error) {
	prefix, ext := "v", "m4s"
	switch kind {
	case 'v':
		if p.d.Silent {
			return nil, errNoSegment
		}
	case 'a':
		if _, ok := p.voiceOf(id); !ok || p.mixed {
			return nil, errNoSegment
		}
		prefix = fmt.Sprintf("a%d", id)
	case 't':
		if p.textOf(id) == nil {
			return nil, errNoSegment
		}
		prefix, ext = fmt.Sprintf("t%d", id), "vtt"
	}
	cuts, done, err := p.cuts(ctx, kind, next)
	if err != nil {
		return nil, err
	}
	longest := 0.0
	for _, c := range cuts {
		longest = max(longest, (c.end - c.start).Seconds())
	}
	target := p.target(int(math.Ceil(longest)), done)
	var b strings.Builder
	b.Grow(256 + 40*len(cuts))
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n", target)
	if done {
		b.WriteString("#EXT-X-PLAYLIST-TYPE:VOD\n")
	} else {
		b.WriteString("#EXT-X-PLAYLIST-TYPE:EVENT\n#EXT-X-SERVER-CONTROL:CAN-BLOCK-RELOAD=YES\n#EXT-X-START:TIME-OFFSET=0\n")
	}
	if ext == "m4s" {
		fmt.Fprintf(&b, "#EXT-X-MAP:URI=\"%s.mp4\"\n", prefix)
	}
	for i, c := range cuts {
		fmt.Fprintf(&b, "#EXTINF:%.5f,\n%s-%d.%s\n", (c.end - c.start).Seconds(), prefix, i, ext)
	}
	if done {
		b.WriteString("#EXT-X-ENDLIST\n")
	}
	return []byte(b.String()), nil
}

// target is the longest segment to declare. It may not change once a player has
// seen it, so a list that still grows leaves room.
func (p *Playback) target(longest int, done bool) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !done {
		longest = max(longest, roomyTarget)
		p.roomy = true
	} else if p.roomy {
		longest = max(longest, roomyTarget)
	}
	return max(longest, 1)
}

const roomyTarget = 12

// init is the initialization segment of a playlist.
func (p *Playback) init(ctx context.Context, kind byte, id int) ([]byte, error) {
	if kind == 'a' {
		v, ok := p.voiceOf(id)
		if !ok {
			return nil, errNoSegment
		}
		if v.convert {
			out, err := aacOut(v.track, v.out)
			if err != nil {
				return nil, err
			}
			return mp4.Init(out)
		}
		return mp4.Init(v.track.out)
	}
	if p.d.Silent {
		return nil, errNoSegment
	}
	if p.conv != nil {
		b, _, err := p.conv.header(ctx)
		return b, err
	}
	tracks := []mp4.Out{p.pictureOut()}
	if p.mixed {
		out := p.sound[0].track.out
		out.ID = 2
		tracks = append(tracks, out)
	}
	return mp4.Init(tracks...)
}

// pictureOut is the picture as segments describe it to this screen. A player that opens files and
// has no Dolby Vision is not told of it where the picture underneath is HDR10, so that it shows
// that one: told of profile 7, it would look for a decoder it does not have.
func (p *Playback) pictureOut() mp4.Out {
	v := p.m.first(mp4.Video)
	out := v.out
	if p.d.Caps.MKV && !p.d.Caps.DV && v.video.Color.Transfer == 16 {
		out.Light.Dolby = nil
	}
	return out
}

// bounds returns cut k of the film's own index, for a player that asks for it.
func (p *Playback) bounds(k int) (cut, bool, error) {
	cuts, done, _ := p.m.index.list()
	if k < 0 || k >= len(cuts) {
		return cut{}, false, errNoSegment
	}
	p.r.asked(cuts[k].start)
	return cuts[k], done && k == len(cuts)-1, nil
}

// picture makes segment k of the picture.
func (p *Playback) picture(ctx context.Context, k int) ([]byte, error) {
	if p.d.Silent {
		return nil, errNoSegment
	}
	if p.conv != nil {
		p.r.asked(time.Duration(k) * convStep)
		return p.conv.segment(ctx, k)
	}
	c, last, err := p.bounds(k)
	if err != nil {
		return nil, err
	}
	want := want{video: true}
	if p.mixed {
		want.sound = p.sound[0].track
	}
	video, sound, err := p.m.demux.frames(ctx, p.r.source(ctx, pullIt), k, want)
	if err != nil {
		return nil, err
	}
	v := p.m.first(mp4.Video)
	end := ticks(c.end, v.out.Timescale)
	if last {
		end = lastPicture(video, v)
	}
	start := video[0].at // the keyframe
	if k > 0 && v.codec == "h264" && slices.ContainsFunc(video, func(f frame) bool { return f.at < start }) {
		p.m.leans.Store(true) // too late for this playback, in time for the next
	}
	runs := []mp4.Run{pictures(1, video, start, end)}
	if p.mixed {
		s := p.sound[0]
		runs = append(runs, sounds(2, sound, ticks(c.start, s.track.out.Timescale)))
	}
	return fragment(k, runs...)
}

func fragment(k int, runs ...mp4.Run) ([]byte, error) {
	var b bytes.Buffer
	b.Grow(int(mp4.FragmentSize(runs...)))
	err := mp4.WriteFragment(&b, uint32(k+1), runs...)
	return b.Bytes(), err
}

const keptSound = 24 // converted sound segments remembered, about 100 KB each

// voice makes segment k of a sound track.
func (p *Playback) voice(ctx context.Context, id, k int) ([]byte, error) {
	v, ok := p.voiceOf(id)
	if !ok || p.mixed {
		return nil, errNoSegment
	}
	c, _, err := p.bounds(k)
	if err != nil {
		return nil, err
	}
	src := p.r.source(ctx, pullIt)
	if !v.convert {
		_, fs, err := p.m.demux.frames(ctx, src, k, want{sound: v.track})
		if err != nil {
			return nil, err
		}
		return fragment(k, sounds(1, fs, ticks(c.start, v.track.out.Timescale)))
	}
	key := fmt.Sprintf("%d-%d", id, k)
	p.mu.Lock()
	b := p.kept[key]
	p.mu.Unlock()
	if b != nil {
		return b, nil
	}
	fs, whole, err := p.convert(ctx, src, k, c, v)
	if err != nil {
		return nil, err
	}
	if b, err = fragment(k, sounds(1, fs, aacGrid(c.start)*aacFrame)); err != nil || !whole {
		return b, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.kept[key] == nil {
		p.kept[key] = b
		if p.keys = append(p.keys, key); len(p.keys) > keptSound {
			delete(p.kept, p.keys[0])
			p.keys = p.keys[1:]
		}
	}
	return b, nil
}

// subtitles makes segment k of a subtitle track.
func (p *Playback) subtitles(ctx context.Context, id, k int) ([]byte, error) {
	t := p.textOf(id)
	if t == nil {
		return nil, errNoSegment
	}
	cues, err := p.m.demux.text(ctx, p.r.source(ctx, pullIt), k, t)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = vtt.Write(&b, cues)
	return b.Bytes(), err
}
