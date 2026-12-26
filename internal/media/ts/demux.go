package ts

import (
	"bytes"
	"slices"
)

// Kind says what a unit carries.
type Kind uint8

const (
	Clock Kind = iota // packets that only carry the program clock
	Video
	Audio // the main sound
	Extra // another sound track, subtitles or teletext; Unit.Track says which
)

// Unit is one whole PES packet as it came: its transport packets, untouched,
// and what was read from them.
type Unit struct {
	Kind  Kind
	Track *Stream // for Extra
	Raw   []byte  // whole packets; only valid during the callback
	// PTS and DTS are in Rate ticks and never wrap: they continue past 2^33.
	// Both are NoTime when the packet had none; DTS equals PTS when it had one.
	PTS, DTS int64
	PCR      int64 // the first clock value inside, in PCRRate ticks, or NoTime
	Key      Key
	Params   bool // a key picture that brings its parameter sets
	Fields   int  // twice the number of pictures
	Lost     bool // packets are missing inside
	// Of sound: what its first frame says, and whether a later one says something else.
	Sound AudioInfo
	Mixed bool
}

// Handler receives what a Demuxer finds, in stream order.
type Handler interface {
	// Program is called before the first unit and whenever the streams change. When only tracks beside
	// the picture and the main sound did (Program.SameMain), what went on goes on.
	Program(p *Program)
	Unit(u *Unit)
}

// maxUnit bounds one PES packet. A 4K key picture is about 2 MB; anything
// beyond this is a stream that lost its way.
const maxUnit = 16 << 20

// maxSound is the same for everything but the picture, which has to say how long it is and can say no more than 64 KB.
// Some senders leave it out.
const maxSound = 256 << 10

// maxPrograms is how many programs of one stream are looked at. A whole satellite channel has some dozen.
const maxPrograms = 256

// programWait is how many packets a program further down the list is held back
// while an earlier one has not described itself.
const programWait = 4000

// Demuxer reads a transport stream. Feed it with Write, in pieces of any size.
// It never fails: what it cannot use it leaves out and counts.
type Demuxer struct {
	// Surround has Dolby sound in more than two channels preferred to stereo that every browser plays. For
	// whoever can make the one into the other. Set it before the first write.
	Surround bool
	// Ours says that a file of our own is read, which lists the main sound first.
	Ours bool

	h     Handler
	split splitter

	pat     sections
	entries []patEntry
	pmts    map[uint16]*sections // by PMT PID
	found   map[uint16]*Program  // by program number
	since   int                  // packets since the PAT

	prog   *Program
	video  *assembler
	audio  *assembler
	more   []*assembler // of Program.More, in the same order
	scan   videoScanner
	sound  AudioInfo
	clock  int64 // last DTS seen, to unwrap the next one against
	es     []byte
	losses int64
	long   int64
}

// NewDemuxer returns a Demuxer that reports to h.
func NewDemuxer(h Handler) *Demuxer {
	return &Demuxer{
		h:     h,
		pmts:  map[uint16]*sections{},
		found: map[uint16]*Program{},
		clock: NoTime,
	}
}

// Write feeds bytes. It always takes all of them.
func (d *Demuxer) Write(b []byte) (int, error) {
	d.split.push(b, d.packet)
	return len(b), nil
}

// Flush reports the last units of a stream that has come to its proper end. The
// Demuxer must not be written to again.
func (d *Demuxer) Flush() {
	d.split.flush(d.packet)
	d.finish()
}

// Interrupt says that the bytes stopped somewhere in the middle. What was half
// read is dropped: half a picture is worse than none, because some decoders stop
// at it. The same stream may follow over a new connection; times keep counting
// from where they were, so it lands on the same time line.
func (d *Demuxer) Interrupt() {
	d.split.buf, d.split.synced = d.split.buf[:0], false
	d.pat = sections{}
	for pid := range d.pmts {
		d.pmts[pid] = &sections{}
	}
	for _, a := range append([]*assembler{d.video, d.audio}, d.more...) {
		if a != nil {
			a.raw, a.seen, a.lost = a.raw[:0], false, false
		}
	}
}

// VideoInfo is the picture as last described; Width is 0 before that.
func (d *Demuxer) VideoInfo() VideoInfo {
	if d.scan == nil {
		return VideoInfo{}
	}
	return d.scan.info()
}

// AudioInfo is the sound as last described; Rate is 0 before that.
func (d *Demuxer) AudioInfo() AudioInfo { return d.sound }

// Damage counts bytes that were not transport stream and packets that went
// missing.
func (d *Demuxer) Damage() (junk, lost int64) { return d.split.junk, d.losses }

// TooLong counts the PES packets that were given up because they did not end.
func (d *Demuxer) TooLong() int64 { return d.long }

func (d *Demuxer) packet(p Packet) {
	d.since++
	pid := p.PID()
	if pid == nullPID || p.Damaged() {
		return
	}
	switch {
	case pid == 0:
		d.pat.push(p, d.onPAT)
		return
	case d.pmts[pid] != nil:
		d.pmts[pid].push(p, func(sec []byte) { d.onPMT(sec, pid) })
		return
	}
	if d.prog == nil {
		if len(d.entries) > 1 && d.since > programWait {
			d.choose()
		}
		return
	}
	if p.Scrambled() {
		return
	}
	switch {
	case d.video != nil && pid == d.video.pid:
		d.video.push(d, p)
	case d.audio != nil && pid == d.audio.pid:
		d.audio.push(d, p)
	default:
		for _, a := range d.more {
			if a.pid == pid {
				a.push(d, p)
				return
			}
		}
		if pid != d.prog.PCR {
			return
		}
		if v, ok := p.PCR(); ok {
			d.h.Unit(&Unit{Kind: Clock, Raw: clockOnly(p), PTS: NoTime, DTS: NoTime, PCR: v})
		}
	}
}

// clockOnly keeps the clock of a packet from a stream we do not carry.
func clockOnly(p Packet) []byte {
	if !p.HasPayload() {
		return p
	}
	v, _ := p.PCR()
	m := Marker(p.PID(), v, false)
	m[5] &^= 0x40
	return m
}

func (d *Demuxer) onPAT(sec []byte) {
	if sec[0] != 0 {
		return
	}
	entries := parsePAT(sec)
	if len(entries) == 0 {
		return
	}
	if sec[7] > 0 { // a PAT in several sections
		if sec[6] > 0 {
			for _, e := range d.entries {
				if e.number != entries[0].number {
					entries = append(entries, e)
				}
			}
		} else if len(d.entries) > len(entries) {
			return
		}
	}
	entries = entries[:min(len(entries), maxPrograms)]
	same := len(entries) == len(d.entries)
	for i := range entries {
		same = same && entries[i] == d.entries[i]
	}
	if same {
		return
	}
	d.entries, d.since = entries, 0
	old := d.pmts
	d.pmts = map[uint16]*sections{}
	live := map[uint16]*Program{}
	for _, e := range entries {
		if d.pmts[e.pid] = old[e.pid]; d.pmts[e.pid] == nil {
			d.pmts[e.pid] = &sections{}
		}
		if p := d.found[e.number]; p != nil && p.PMT == e.pid {
			live[e.number] = p
		}
	}
	d.found = live
	if d.prog != nil && live[d.prog.Number] == nil {
		// The program we followed is gone or moved. Keep playing its streams
		// until the new tables say what replaced it.
		d.choose()
	}
}

func (d *Demuxer) onPMT(sec []byte, pid uint16) {
	if sec[0] != 2 || len(sec) < 16 {
		return
	}
	var p *Program
	if d.Ours {
		p = ownPMT(sec, pid)
	} else {
		p = parsePMT(sec, pid, d.Surround)
	}
	listed := false
	for _, e := range d.entries {
		listed = listed || e.number == p.Number && e.pid == pid
	}
	if !listed {
		return
	}
	d.found[p.Number] = p
	if d.prog == nil || d.found[d.prog.Number] == nil {
		d.choose()
	} else if d.prog.Number == p.Number && !d.prog.same(p) && (p.Video != nil || p.Audio != nil) {
		if d.prog.SameMain(p) {
			d.refresh(p)
		} else {
			d.follow(p)
		}
	}
}

// refresh takes over what changed beside the picture and the main sound, which go on.
func (d *Demuxer) refresh(p *Program) {
	old := d.more
	d.more = nil
	for _, s := range p.More {
		i := slices.IndexFunc(old, func(a *assembler) bool { return a.pid == s.PID && a.track.Codec == s.Codec })
		if i < 0 {
			d.more = append(d.more, &assembler{pid: s.PID, kind: Extra, track: s})
			continue
		}
		old[i].track = s
		d.more = append(d.more, old[i])
	}
	d.prog = p
	d.h.Program(p)
}

// choose picks the program to follow: the first one with a picture, in the
// order the stream lists them, else the first one with sound.
func (d *Demuxer) choose() {
	var radio *Program
	for _, e := range d.entries {
		p := d.found[e.number]
		if p == nil {
			if d.since <= programWait {
				return // it may still describe itself
			}
			continue
		}
		if p.Video != nil {
			d.follow(p)
			return
		}
		if radio == nil && p.Audio != nil {
			radio = p
		}
	}
	if radio != nil {
		d.follow(radio)
	}
}

func (d *Demuxer) follow(p *Program) {
	d.finish()
	old := d.prog
	d.prog = p
	if p.Video == nil {
		d.video, d.scan = nil, nil
	} else {
		d.video = &assembler{pid: p.Video.PID, kind: Video}
		if old == nil || old.Video == nil || old.Video.Codec != p.Video.Codec {
			d.scan = newVideoScanner(p.Video.Codec)
		}
	}
	d.audio = nil
	d.sound = AudioInfo{}
	if p.Audio != nil {
		d.audio = &assembler{pid: p.Audio.PID, kind: Audio, track: p.Audio}
	}
	d.more = nil
	for _, s := range p.More {
		d.more = append(d.more, &assembler{pid: s.PID, kind: Extra, track: s})
	}
	d.h.Program(p)
}

// finish reports the units still being put together.
func (d *Demuxer) finish() {
	if d.video != nil {
		d.video.emit(d)
	}
	if d.audio != nil {
		d.audio.emit(d)
	}
	for _, a := range d.more {
		a.emit(d)
	}
}

// assembler collects the packets of one stream into units.
type assembler struct {
	pid   uint16
	kind  Kind
	track *Stream // of sound and extras
	raw   []byte
	left  int              // payload bytes the PES packet still promises; -1 when it does not say
	last  [PacketSize]byte // the packet before, to recognize one sent twice
	seen  bool
	lost  bool
}

func (a *assembler) push(d *Demuxer, p Packet) {
	body := p.Payload()
	if p.HasPayload() {
		last := Packet(a.last[:])
		switch {
		case !a.seen:
		case p.CC() == last.CC() && bytes.Equal(body, last.Payload()):
			return // the standard lets a sender send a packet twice
		case p.CC() != (last.CC()+1)&0xf:
			d.losses++
			a.lost = true
		}
		copy(last, p)
		a.seen = true
	}
	if p.Starts() && len(body) > 0 {
		// The counter goes to 15 only: now and then it goes on by chance where a sender started over.
		a.lost = a.lost || a.kind != Video && len(a.raw) > 0 && a.left > 0
		a.emit(d)
		if !pesStart(body, a.kind) {
			return
		}
		a.raw = append(a.raw[:0], p...)
		a.left = -1
		if n := int(body[4])<<8 | int(body[5]); n > 0 {
			a.left = n + 6 - len(body)
		}
	} else {
		if len(a.raw) == 0 {
			// Either we joined in the middle of a PES packet, or this packet has
			// no payload and only brings the clock.
			if v, ok := p.PCR(); ok && a.pid == d.prog.PCR {
				d.h.Unit(&Unit{Kind: Clock, Raw: clockOnly(p), PTS: NoTime, DTS: NoTime, PCR: v})
			}
			return
		}
		a.raw = append(a.raw, p...)
		if a.left >= 0 {
			a.left -= len(body)
		}
	}
	if a.left == 0 || a.left < -1 {
		a.emit(d)
	} else if len(a.raw) > maxUnit || a.kind != Video && len(a.raw) > maxSound {
		a.raw = a.raw[:0]
		d.losses++
		d.long++
	}
}

func pesStart(b []byte, k Kind) bool {
	if len(b) < 9 || b[0] != 0 || b[1] != 0 || b[2] != 1 || b[6]&0xc0 != 0x80 {
		return false
	}
	return k != Video || b[3] >= 0xe0 && b[3] <= 0xef || b[3] == 0xfd
}

func (a *assembler) emit(d *Demuxer) {
	if len(a.raw) == 0 {
		return
	}
	u := Unit{Kind: a.kind, Raw: a.raw, PTS: NoTime, DTS: NoTime, PCR: NoTime, Lost: a.lost}
	if a.kind == Extra {
		u.Track = a.track
	}
	a.lost = false
	es := d.es[:0]
	for at := 0; at < len(a.raw); at += PacketSize {
		p := Packet(a.raw[at : at+PacketSize])
		es = append(es, p.Payload()...)
		if u.PCR == NoTime && a.pid == d.prog.PCR {
			if v, ok := p.PCR(); ok {
				u.PCR = v
			}
		}
	}
	d.es = es
	flags, size := es[7], 9+int(es[8])
	if flags&0x80 != 0 && size >= 14 && len(es) >= 14 {
		shown := stamp(es[9:])
		if u.DTS = shown; flags&0x40 != 0 && size >= 19 && len(es) >= 19 {
			u.DTS = stamp(es[14:])
		}
		if d.clock != NoTime {
			u.DTS = near(u.DTS, d.clock)
		}
		u.PTS = near(shown, u.DTS) // the counter may begin anew between the two, also in the first unit there is
		if a.kind == Video || d.video == nil && a.kind == Audio {
			d.clock = u.DTS
		}
	}
	if size < len(es) {
		es = es[size:]
		if a.kind == Video {
			pic := d.scan.scan(es)
			u.Key, u.Params, u.Fields = pic.key, pic.params, pic.fields
		} else if first, last, ok := layouts(a.track.Codec, es); ok && a.track.Sound() {
			if u.Sound, u.Mixed = first, first != last; a.kind == Audio {
				d.sound = last
			}
		}
	}
	d.h.Unit(&u)
	a.raw = a.raw[:0]
}

func stamp(b []byte) int64 {
	return int64(b[0]>>1&7)<<30 | int64(b[1])<<22 | int64(b[2]>>1)<<15 | int64(b[3])<<7 | int64(b[4]>>1)
}

// near continues a 33-bit timestamp from another time: of all the times it can mean, the
// nearest. Sound is measured against the picture, so both streams of a program stay on one
// time line.
func near(t, from int64) int64 {
	const wrap = 1 << 33
	diff := (t - from) % wrap
	if diff < 0 {
		diff += wrap
	}
	if diff >= wrap/2 {
		diff -= wrap
	}
	return from + diff
}
