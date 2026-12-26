package ts

import (
	"bytes"
	"slices"
)

// Codec names, as they appear in model.Quality.
const (
	H264  = "h264"
	HEVC  = "hevc"
	MPEG2 = "mpeg2"
	AAC   = "aac"
	LATM  = "aac_latm"
	AC3   = "ac3"
	EAC3  = "eac3"
	MP2   = "mp2"
	DTS   = "dts"

	DVBSub   = "dvbsub" // subtitles as pictures
	Teletext = "teletext"
	CEA608   = "cea608" // American captions, which travel inside the picture
	CEA708   = "cea708"
)

// VideoInfo is what the stream's own parameter sets say about the picture.
type VideoInfo struct {
	Codec      string
	Width      int // as shown, after cropping
	Height     int
	FPS        float64 // stated rate of whole frames; 0 when the stream does not say
	Interlaced bool    // pictures really are made of two fields
	Profile    int
	Level      int
	Chroma     int // 1 is 4:2:0
	Depth      int // bits per sample
	Transfer   int // how light was turned into numbers, 0 when the stream does not say: 16 is PQ, 18 HLG
	HDR        bool
	// LooksBack is set once a picture that follows an open key picture gave orders
	// about pictures from before it. A decoder that starts at that key picture does
	// not have those, and some, Chrome's among them, then give up altogether.
	LooksBack bool
}

// Key says whether decoding can start at a picture.
type Key uint8

const (
	NotKey Key = iota
	// OpenKey can start decoding, but pictures shown before it may need pictures
	// from before the cut.
	OpenKey
	// ClosedKey starts clean: nothing after it looks back.
	ClosedKey
)

// picture is what one PES packet of video holds.
type picture struct {
	key    Key
	params bool // carries the parameter sets a decoder needs
	fields int  // twice the number of frames
}

// videoScanner reads the elementary stream of one codec, one PES payload at a
// time.
type videoScanner interface {
	scan(es []byte) picture
	info() VideoInfo // Width is 0 until the parameter sets were seen
}

func newVideoScanner(codec string) videoScanner {
	switch codec {
	case H264:
		return &avc{}
	case HEVC:
		return &hevc{}
	case MPEG2:
		return &mpeg2{}
	}
	return opaque{codec}
}

// opaque is a codec we only pass to ffmpeg.
type opaque struct{ codec string }

func (o opaque) scan([]byte) picture { return picture{key: OpenKey, params: true, fields: 2} }
func (o opaque) info() VideoInfo     { return VideoInfo{Codec: o.codec} }

// ---- H.264 ----

type avc struct {
	raw []byte // last SPS, to notice a change cheaply
	sps avcSPS
	pps map[uint32]avcPPS
	vi  VideoInfo

	open bool     // the last key picture was an open one
	refs []uint32 // frame numbers of the reference pictures since then
}

// avcPPS is what is needed of a picture parameter set to read a slice header.
type avcPPS struct {
	bottomOrder  bool
	refs         [2]uint32
	weightedP    bool
	weightedB    bool
	redundantPic bool
}

type avcSPS struct {
	info         VideoInfo
	frameNumBits int
	orderType    uint32
	orderBits    int
	orderZero    bool
	maxRefs      int
	separate     bool // three separately coded color planes
	mayField     bool // field coding is allowed, which does not mean it is used
	hrd          bool
	cpbDelayBits int
	dpbDelayBits int
	picStruct    bool // pictures say whether they are frames or fields
}

func (a *avc) info() VideoInfo { return a.vi }

func (a *avc) scan(es []byte) picture {
	var p picture
	var haveSPS, havePPS, recovery bool
	pictures := 0
	intra, idr := true, false
	var heads [][]byte // the first slice of each picture
	eachNAL(es, func(nal []byte) {
		switch nal[0] & 0x1f {
		case 7:
			if !bytes.Equal(nal, a.raw) {
				s, ok := parseAVCSPS(nal)
				if !ok {
					return
				}
				a.raw, a.sps, a.vi = append([]byte(nil), nal...), s, s.info
				a.open, a.pps = false, map[uint32]avcPPS{}
			}
			haveSPS = true
		case 8:
			havePPS = true
			if id, pps, ok := parseAVCPPS(nal); ok && a.pps != nil {
				a.pps[id] = pps
			}
		case 6:
			recovery = a.sei(nal) || recovery
		case 1, 5:
			first, kind, field := a.slice(nal)
			if first {
				pictures++
				heads = append(heads, nal)
				if field {
					a.vi.Interlaced = true
					p.fields++
				} else {
					p.fields += 2
				}
			}
			if pictures == 1 {
				intra = intra && (kind == 2 || kind == 4)
				idr = idr || nal[0]&0x1f == 5
			}
		}
	})
	p.params = haveSPS && havePPS
	switch {
	case pictures == 0:
	case idr:
		p.key, a.open = ClosedKey, false
	case intra && (recovery || haveSPS):
		// Broadcast encoders mark most entry points only this way. hls.js uses the
		// same test: an I picture that brings its SPS.
		p.key = OpenKey
		a.open, a.refs = true, a.refs[:0]
	}
	if a.open && !a.vi.LooksBack {
		for _, h := range heads {
			a.follow(h)
		}
	}
	return p
}

// follow keeps count of the reference pictures since an open key picture and
// notices orders about any other. nal is the first slice of a picture. Streams of
// fields are left out: they count differently, and are converted anyway.
func (a *avc) follow(nal []byte) {
	r := bits{b: unescape(nal[1:], 512)}
	r.ue()
	kind := r.ue() % 5
	pps, known := a.pps[r.ue()]
	if nal[0]&0x60 == 0 || !known {
		return // not a reference picture, so it gives no orders
	}
	if a.sps.separate {
		r.skip(2)
	}
	num := r.u(a.sps.frameNumBits)
	if a.sps.mayField && r.flag() {
		return
	}
	switch {
	case a.sps.orderType == 0:
		r.skip(a.sps.orderBits)
		if pps.bottomOrder {
			r.se()
		}
	case a.sps.orderType == 1 && !a.sps.orderZero:
		r.se()
		if pps.bottomOrder {
			r.se()
		}
	}
	if pps.redundantPic {
		r.ue()
	}
	if p, b := kind == 0 || kind == 3, kind == 1; p || b {
		refs, lists := pps.refs, 1
		if b {
			lists = 2
			r.skip(1)
		}
		if r.flag() {
			for l := range lists {
				refs[l] = r.ue() + 1
			}
		}
		for range lists {
			if r.flag() {
				for r.ue() != 3 && !r.short {
					r.ue()
				}
			}
		}
		if p && pps.weightedP || b && pps.weightedB {
			color := a.vi.Chroma != 0 && !a.sps.separate
			r.ue()
			if color {
				r.ue()
			}
			for l := range lists {
				for range min(refs[l], 32) {
					if r.flag() {
						r.se()
						r.se()
					}
					if color && r.flag() {
						for range 4 {
							r.se()
						}
					}
				}
			}
		}
	}
	orders := r.flag()
	for orders && !r.short {
		op := r.ue()
		if op == 0 {
			break
		}
		switch op {
		case 1, 3: // forget a picture, or keep it for longer
			gone := (num - r.ue() - 1) & (1<<a.sps.frameNumBits - 1)
			if op == 3 {
				r.ue()
			}
			if i := slices.Index(a.refs, gone); i >= 0 {
				a.refs = slices.Delete(a.refs, i, i+1)
			} else if !r.short {
				a.vi.LooksBack = true
			}
		case 2, 4, 6:
			r.ue()
		}
	}
	a.refs = append(a.refs, num)
	if !orders && len(a.refs) > a.sps.maxRefs || len(a.refs) > 64 { // a decoder keeps 32 fields at the most
		a.refs = a.refs[1:]
	}
}

func parseAVCPPS(nal []byte) (id uint32, p avcPPS, ok bool) {
	r := bits{b: unescape(nal[1:], 256)}
	if id = r.ue(); id > 255 {
		return id, p, false // there are no more
	}
	r.ue()
	r.skip(1)
	p.bottomOrder = r.flag()
	if r.ue() != 0 {
		return id, p, false // slice groups; nobody sends them
	}
	p.refs = [2]uint32{r.ue() + 1, r.ue() + 1}
	p.weightedP = r.flag()
	p.weightedB = r.u(2) == 1
	r.se()
	r.se()
	r.se()
	r.skip(2)
	p.redundantPic = r.flag()
	return id, p, !r.short
}

// slice reads the front of a slice header: whether it starts a picture, its
// type (2 and 4 are intra) and whether it codes one field.
func (a *avc) slice(nal []byte) (first bool, kind uint32, field bool) {
	r := bits{b: unescape(nal[1:], 24)}
	first = r.ue() == 0
	kind = r.ue() % 5
	r.ue() // picture parameter set
	if a.sps.separate {
		r.skip(2)
	}
	r.skip(a.sps.frameNumBits)
	if a.sps.mayField {
		field = r.flag()
	}
	if r.short {
		return false, 0, false
	}
	return first, kind, field
}

// sei looks for a recovery point and for the frame or field structure.
func (a *avc) sei(nal []byte) (recovery bool) {
	b := unescape(nal[1:], 4096)
	for len(b) > 2 {
		kind, size := 0, 0
		for len(b) > 0 && b[0] == 0xff {
			kind, b = kind+255, b[1:]
		}
		if len(b) == 0 {
			return recovery
		}
		kind, b = kind+int(b[0]), b[1:]
		for len(b) > 0 && b[0] == 0xff {
			size, b = size+255, b[1:]
		}
		if len(b) == 0 {
			return recovery
		}
		size, b = size+int(b[0]), b[1:]
		if size > len(b) {
			return recovery
		}
		switch kind {
		case 6:
			// recovery_frame_cnt above zero is a gradual refresh: no picture to
			// start from here.
			r := bits{b: b[:size]}
			recovery = r.ue() == 0 && !r.short
		case 1:
			if a.sps.picStruct {
				r := bits{b: b[:size]}
				if a.sps.hrd {
					r.skip(a.sps.cpbDelayBits + a.sps.dpbDelayBits)
				}
				s := r.u(4)
				// 0 is a whole frame, 7 and 8 repeat one; 1 to 6 are fields. Once
				// fields were seen the stream counts as interlaced until its
				// parameters change, so that a mixed stream does not flap.
				if !r.short && s >= 1 && s <= 6 {
					a.vi.Interlaced = true
				}
			}
		}
		b = b[size:]
	}
	return recovery
}

func parseAVCSPS(nal []byte) (avcSPS, bool) {
	var s avcSPS
	if len(nal) < 4 {
		return s, false
	}
	r := bits{b: unescape(nal[1:], 1024)}
	v := &s.info
	v.Codec, v.Chroma, v.Depth = H264, 1, 8
	v.Profile = int(r.u(8))
	r.skip(8)
	v.Level = int(r.u(8))
	r.ue()
	switch v.Profile {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		v.Chroma = int(r.ue())
		if v.Chroma == 3 {
			s.separate = r.flag()
		}
		v.Depth = 8 + int(r.ue())
		r.ue()
		r.skip(1)
		if r.flag() {
			lists := 8
			if v.Chroma == 3 {
				lists = 12
			}
			for i := range lists {
				if !r.flag() {
					continue
				}
				n := 16
				if i >= 6 {
					n = 64
				}
				last, next := int32(8), int32(8)
				for range n {
					if next != 0 {
						next = (last + r.se() + 256) % 256
					}
					if next != 0 {
						last = next
					}
				}
			}
		}
	}
	s.frameNumBits = int(r.ue()) + 4
	s.orderType = r.ue()
	switch s.orderType {
	case 0:
		s.orderBits = int(r.ue()) + 4
	case 1:
		s.orderZero = r.flag()
		r.se()
		r.se()
		n := r.ue()
		if n > 255 {
			return s, false
		}
		for range n {
			r.se()
		}
	}
	s.maxRefs = max(1, int(r.ue()))
	r.skip(1)
	w := (int(r.ue()) + 1) * 16
	h := (int(r.ue()) + 1) * 16
	s.mayField = !r.flag()
	unitY := 1
	if s.mayField {
		h *= 2
		unitY = 2
		r.skip(1)
	}
	r.skip(1)
	if r.flag() {
		cx, cy := 1, unitY
		if v.Chroma == 1 || v.Chroma == 2 {
			cx = 2
		}
		if v.Chroma == 1 {
			cy *= 2
		}
		left, right, top, bottom := int(r.ue()), int(r.ue()), int(r.ue()), int(r.ue())
		w -= (left + right) * cx
		h -= (top + bottom) * cy
	}
	if r.short || s.frameNumBits > 16 || s.orderBits > 16 || w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return s, false
	}
	v.Width, v.Height = w, h
	v.Interlaced = s.mayField
	if r.flag() {
		s.vui(&r)
	}
	return s, true
}

// vui reads the optional usability information. What it says is a bonus: if it
// is cut short, the SPS still stands without it.
func (s *avcSPS) vui(r *bits) {
	v := &s.info
	if r.flag() && r.u(8) == 255 {
		r.skip(32)
	}
	if r.flag() {
		r.skip(1)
	}
	if r.flag() {
		r.skip(4)
		if r.flag() {
			r.skip(8)
			v.shines(r.u(8))
			r.skip(8)
		}
	}
	if r.flag() {
		r.ue()
		r.ue()
	}
	if r.flag() {
		units, scale := r.u(32), r.u(32)
		r.skip(1)
		if !r.short && units > 0 && scale > 0 {
			v.FPS = saneFPS(float64(scale) / float64(units) / 2)
		}
	}
	nal := r.flag()
	if nal {
		s.hrdParams(r)
	}
	vcl := r.flag()
	if vcl {
		s.hrdParams(r)
	}
	s.hrd = nal || vcl
	if s.hrd {
		r.skip(1)
	}
	s.picStruct = r.flag()
	if r.short {
		s.picStruct = false
	}
	if s.picStruct {
		// The pictures themselves say what they are; the SPS only allows fields.
		v.Interlaced = false
	}
}

func (s *avcSPS) hrdParams(r *bits) {
	n := r.ue() + 1
	if n > 32 {
		r.short = true
		return
	}
	r.skip(8)
	for range n {
		r.ue()
		r.ue()
		r.skip(1)
	}
	r.skip(5)
	s.cpbDelayBits = int(r.u(5)) + 1
	s.dpbDelayBits = int(r.u(5)) + 1
	r.skip(5)
}

// shines takes in transfer characteristics. PQ and HLG are HDR; wide color alone is not.
func (v *VideoInfo) shines(transfer uint32) {
	v.Transfer, v.HDR = int(transfer), transfer == 16 || transfer == 18
}

func saneFPS(f float64) float64 {
	if f < 1 || f > 300 {
		return 0
	}
	return f
}

// ---- HEVC ----

type hevc struct {
	raw []byte
	vi  VideoInfo
}

// better is the transfer function that a message in front of a picture asks for in place of the one
// in the parameter sets. HLG channels made for old sets too say "ordinary" there and HLG here.
func better(sei []byte) (transfer uint32, ok bool) {
	number := func() int {
		n := 0
		for len(sei) > 0 {
			c := int(sei[0])
			sei, n = sei[1:], n+c
			if c != 255 {
				return n
			}
		}
		return -1
	}
	for len(sei) > 2 {
		kind, size := number(), number()
		if kind < 0 || size < 0 || size > len(sei) {
			break
		}
		if kind == 147 && size > 0 {
			return uint32(sei[0]), true
		}
		sei = sei[size:]
	}
	return 0, false
}

func (h *hevc) info() VideoInfo { return h.vi }

func (h *hevc) scan(es []byte) picture {
	var p picture
	var vps, sps, pps bool
	pictures := 0
	eachNAL(es, func(nal []byte) {
		if len(nal) < 3 {
			return
		}
		switch kind := nal[0] >> 1 & 0x3f; {
		case kind == 32:
			vps = true
		case kind == 33:
			if !bytes.Equal(nal, h.raw) {
				vi, ok := parseHEVCSPS(nal)
				if !ok {
					return
				}
				h.raw, h.vi = append([]byte(nil), nal...), vi
			}
			sps = true
		case kind == 34:
			pps = true
		case kind == 39:
			if t, ok := better(unescape(nal[2:], 1024)); ok {
				h.vi.shines(t)
			}
		case kind < 32:
			if nal[2]&0x80 == 0 {
				return // a later slice of the same picture
			}
			pictures++
			if h.vi.Interlaced {
				p.fields++
			} else {
				p.fields += 2
			}
			if pictures > 1 {
				return
			}
			switch {
			case kind == 19 || kind == 20:
				p.key = ClosedKey
			case kind >= 16 && kind <= 21:
				p.key = OpenKey
			}
		}
	})
	p.params = vps && sps && pps
	return p
}

func parseHEVCSPS(nal []byte) (VideoInfo, bool) {
	v := VideoInfo{Codec: HEVC}
	if len(nal) < 16 {
		return v, false
	}
	r := bits{b: unescape(nal[2:], 2048)}
	r.skip(4)
	layers := int(r.u(3)) // sps_max_sub_layers_minus1
	r.skip(1)
	r.skip(3)
	v.Profile = int(r.u(5))
	r.skip(32)
	progressive, interlaced := r.flag(), r.flag()
	r.skip(46)
	v.Level = int(r.u(8))
	var hasProfile, hasLevel [8]bool
	for i := range layers {
		hasProfile[i], hasLevel[i] = r.flag(), r.flag()
	}
	if layers > 0 {
		r.skip(2 * (8 - layers))
	}
	for i := range layers {
		if hasProfile[i] {
			r.skip(88)
		}
		if hasLevel[i] {
			r.skip(8)
		}
	}
	r.ue()
	v.Chroma = int(r.ue())
	if v.Chroma == 3 {
		r.skip(1)
	}
	w, h := int(r.ue()), int(r.ue())
	if r.flag() {
		cx, cy := 1, 1
		if v.Chroma == 1 || v.Chroma == 2 {
			cx = 2
		}
		if v.Chroma == 1 {
			cy = 2
		}
		left, right, top, bottom := int(r.ue()), int(r.ue()), int(r.ue()), int(r.ue())
		w -= (left + right) * cx
		h -= (top + bottom) * cy
	}
	v.Depth = 8 + int(r.ue())
	r.ue()
	if r.short || w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return v, false
	}
	v.Width, v.Height = w, h
	v.Interlaced = interlaced && !progressive
	hevcTail(&r, &v, layers)
	return v, true
}

// hevcTail walks the rest of the SPS to the color and timing fields. Like the
// H.264 usability information it is a bonus: a short read changes nothing.
func hevcTail(r *bits, v *VideoInfo, layers int) {
	pocBits := int(r.ue()) + 4
	first := layers
	if r.flag() {
		first = 0
	}
	for i := first; i <= layers; i++ {
		r.ue()
		r.ue()
		r.ue()
	}
	for range 6 {
		r.ue()
	}
	lists := r.flag()
	if lists = lists && r.flag(); lists { // sent here
		for size := range 4 {
			step := 1
			if size == 3 {
				step = 3
			}
			for m := 0; m < 6; m += step {
				if !r.flag() {
					r.ue()
					continue
				}
				if size > 1 {
					r.se()
				}
				for range min(64, 1<<(4+size<<1)) {
					r.se()
				}
			}
		}
	}
	r.skip(2)
	if r.flag() { // pcm
		r.skip(8)
		r.ue()
		r.ue()
		r.skip(1)
	}
	sets := int(r.ue())
	if r.short || sets > 64 {
		return
	}
	deltas := make([]int, sets)
	for i := range sets {
		if i > 0 && r.flag() { // predicted from the set before
			r.skip(1)
			r.ue()
			n := 0
			for range deltas[i-1] + 1 {
				used := r.flag()
				useDelta := true
				if !used {
					useDelta = r.flag()
				}
				if used || useDelta {
					n++
				}
			}
			deltas[i] = n
			continue
		}
		neg, pos := int(r.ue()), int(r.ue())
		if r.short || neg > 16 || pos > 16 {
			return
		}
		deltas[i] = neg + pos
		for range neg + pos {
			r.ue()
			r.skip(1)
		}
	}
	if r.flag() {
		n := r.ue()
		if n > 32 {
			return
		}
		for range n {
			r.skip(pocBits + 1)
		}
	}
	r.skip(2)
	if r.short || !r.flag() {
		return
	}
	if r.flag() && r.u(8) == 255 {
		r.skip(32)
	}
	if r.flag() {
		r.skip(1)
	}
	if r.flag() {
		r.skip(4)
		if r.flag() {
			r.skip(8)
			v.shines(r.u(8))
			r.skip(8)
		}
	}
	if r.flag() {
		r.ue()
		r.ue()
	}
	r.skip(1)
	if r.flag() && !r.short {
		v.Interlaced = true // field_seq_flag: every picture is one field
	}
	r.skip(1)
	if r.flag() {
		for range 4 {
			r.ue()
		}
	}
	if r.flag() {
		units, scale := r.u(32), r.u(32)
		if !r.short && units > 0 && scale > 0 {
			v.FPS = saneFPS(float64(scale) / float64(units))
			if v.Interlaced {
				v.FPS /= 2
			}
		}
	}
}

// ---- MPEG-2 ----

type mpeg2 struct{ vi VideoInfo }

func (m *mpeg2) info() VideoInfo { return m.vi }

var mpeg2Rates = [...]float64{0, 24000.0 / 1001, 24, 25, 30000.0 / 1001, 30, 50, 60000.0 / 1001, 60}

func (m *mpeg2) scan(es []byte) picture {
	var p picture
	pictures := 0
	closed := false
	eachNAL(es, func(nal []byte) {
		switch kind := nal[0]; kind {
		case 0xb3:
			if len(nal) < 8 {
				return
			}
			r := bits{b: nal[1:]}
			w, h := int(r.u(12)), int(r.u(12))
			r.skip(4)
			rate := int(r.u(4))
			if w == 0 || h == 0 {
				return
			}
			// Without a sequence extension this is MPEG-1, which is progressive.
			m.vi = VideoInfo{Codec: MPEG2, Width: w, Height: h, Chroma: 1, Depth: 8, Interlaced: m.vi.Interlaced}
			if rate < len(mpeg2Rates) {
				m.vi.FPS = mpeg2Rates[rate]
			}
			p.params = true
		case 0xb5:
			switch {
			case len(nal) > 2 && nal[1]>>4 == 1:
				m.vi.Interlaced = nal[2]&0x08 == 0 // progressive_sequence
				m.vi.Chroma = int(nal[2] >> 1 & 3)
			case len(nal) > 3 && nal[1]>>4 == 8 && pictures > 0 && nal[3]&3 != 3:
				p.fields-- // this picture is one field; the other has a header of its own
			}
		case 0xb8:
			if len(nal) > 4 {
				closed = nal[4]&0x40 != 0
			}
		case 0x00:
			if len(nal) < 3 {
				return
			}
			pictures++
			p.fields += 2
			if pictures == 1 && nal[2]>>3&7 == 1 && p.params {
				p.key = OpenKey
				if closed {
					p.key = ClosedKey
				}
			}
		}
	})
	return p
}
