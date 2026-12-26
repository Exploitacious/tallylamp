package mp4

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"strings"
)

// VideoConfig is what a decoder configuration record says about the picture.
type VideoConfig struct {
	Codec      string // "h264", "hevc", "av1"
	String     string // RFC 6381: "avc1.640028", "hvc1.2.4.L153.B0"
	Width      int
	Height     int
	Depth      int  // bits per sample
	Chroma     int  // 1 = 4:2:0
	Interlaced bool // coded as fields or allowed to be
	FPS        float64
	SarNum     int
	SarDen     int
	Color      Color
	LengthSize int  // bytes of a NAL length prefix
	Complete   bool // carries every parameter set the decoder needs
}

// Color is the coded color description (ISO/IEC 23091-2 numbers), zero when unknown.
type Color struct {
	Primaries, Transfer, Matrix int
	Full                        bool
}

// HDR says whether the transfer function is PQ or HLG.
func (c Color) HDR() bool { return c.Transfer == 16 || c.Transfer == 18 }

var errConfig = errors.New("mp4: unreadable decoder configuration")

// ParseAVCC reads an AVCDecoderConfigurationRecord.
func ParseAVCC(b []byte) (VideoConfig, error) {
	if len(b) < 7 || b[0] != 1 {
		return VideoConfig{}, errConfig
	}
	c := VideoConfig{Codec: "h264", LengthSize: int(b[4]&3) + 1, Depth: 8, Chroma: 1}
	c.String = fmt.Sprintf("avc1.%02X%02X%02X", b[1], b[2], b[3])
	sps, pps := 0, 0
	p := 6
	for range int(b[5] & 31) {
		nal, next, ok := lengthPrefixed(b, p)
		if !ok {
			return VideoConfig{}, errConfig
		}
		if sps == 0 {
			if err := c.avcSPS(nal); err != nil {
				return VideoConfig{}, err
			}
		}
		sps++
		p = next
	}
	if p < len(b) {
		pps = int(b[p])
	}
	c.Complete = sps > 0 && pps > 0
	return c, nil
}

func lengthPrefixed(b []byte, p int) (nal []byte, next int, ok bool) {
	if p+2 > len(b) {
		return nil, 0, false
	}
	n := int(binary.BigEndian.Uint16(b[p:]))
	if p+2+n > len(b) {
		return nil, 0, false
	}
	return b[p+2 : p+2+n], p + 2 + n, true
}

func (c *VideoConfig) avcSPS(nal []byte) error {
	if len(nal) < 4 {
		return errConfig
	}
	r := &bitReader{b: unescape(nal[1:])}
	profile := r.u(8)
	r.skip(16)
	r.ue() // id
	switch profile {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		c.Chroma = int(r.ue())
		if c.Chroma == 3 {
			r.skip(1)
		}
		c.Depth = int(r.ue()) + 8
		r.ue()
		r.skip(1)
		if r.flag() {
			lists := 8
			if c.Chroma == 3 {
				lists = 12
			}
			for i := range lists {
				if r.flag() {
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
	}
	r.ue() // log2_max_frame_num
	switch r.ue() {
	case 0:
		r.ue()
	case 1:
		r.skip(1)
		r.se()
		r.se()
		for n := r.ue(); n > 0 && !r.short; n-- {
			r.se()
		}
	}
	r.ue() // max_num_ref_frames
	r.skip(1)
	w := int(r.ue()+1) * 16
	h := int(r.ue()+1) * 16
	if !r.flag() { // frame_mbs_only
		c.Interlaced = true
		h *= 2
		r.skip(1)
	}
	r.skip(1)
	if r.flag() {
		cx, cy := 2, 2
		if c.Chroma == 0 || c.Chroma == 3 {
			cx, cy = 1, 1
		} else if c.Chroma == 2 {
			cy = 1
		}
		if c.Interlaced {
			cy *= 2
		}
		w -= cx * int(r.ue()+r.ue())
		h -= cy * int(r.ue()+r.ue())
	}
	if r.short || w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 {
		return errConfig
	}
	c.Width, c.Height = w, h
	if r.flag() {
		c.vui(r, false)
	}
	return nil
}

var sarTable = [...][2]int{{0, 0}, {1, 1}, {12, 11}, {10, 11}, {16, 11}, {40, 33}, {24, 11}, {20, 11}, {32, 11},
	{80, 33}, {18, 11}, {15, 11}, {64, 33}, {160, 99}, {4, 3}, {3, 2}, {2, 1}}

// vui reads the head of the video usability information, the same in both
// codecs up to the timing fields. What it cannot read stays unknown.
func (c *VideoConfig) vui(r *bitReader, hevc bool) {
	if r.flag() {
		i := int(r.u(8))
		if i == 255 {
			c.SarNum, c.SarDen = int(r.u(16)), int(r.u(16))
		} else if i < len(sarTable) {
			c.SarNum, c.SarDen = sarTable[i][0], sarTable[i][1]
		}
	}
	if r.flag() {
		r.skip(1)
	}
	if r.flag() {
		r.skip(3)
		full := r.flag()
		if r.flag() {
			col := Color{Primaries: int(r.u(8)), Transfer: int(r.u(8)), Matrix: int(r.u(8)), Full: full}
			if !r.short {
				c.Color = col
			}
		}
	}
	if r.flag() {
		r.ue()
		r.ue()
	}
	if hevc {
		r.skip(1)
		if r.flag() { // field_seq_flag
			c.Interlaced = true
		}
		r.skip(1)
		if r.flag() {
			for range 4 {
				r.ue()
			}
		}
	}
	if r.flag() {
		units, scale := r.u(32), r.u(32)
		if !hevc {
			scale /= 2 // H.264 counts fields
		}
		if !r.short && units > 0 && scale > 0 {
			if fps := float64(scale) / float64(units); fps >= 1 && fps <= 240 {
				c.FPS = fps
			}
		}
	}
}

// HEVC NAL unit types of the parameter sets.
const (
	nalVPS = 32
	nalSPS = 33
	nalPPS = 34
)

// ParseHVCC reads an HEVCDecoderConfigurationRecord.
func ParseHVCC(b []byte) (VideoConfig, error) {
	if len(b) < 23 || b[0] != 1 {
		return VideoConfig{}, errConfig
	}
	c := VideoConfig{Codec: "hevc", LengthSize: int(b[21]&3) + 1, Chroma: int(b[16] & 3), Depth: int(b[17]&7) + 8}
	c.String = hevcString(b)
	seen := map[byte]bool{}
	err := eachHVCC(b, func(typ byte, nal []byte) error {
		if typ == nalSPS && !seen[typ] {
			if err := c.hevcSPS(nal); err != nil {
				return err
			}
		}
		seen[typ] = true
		return nil
	})
	if err != nil {
		return VideoConfig{}, err
	}
	c.Complete = seen[nalVPS] && seen[nalSPS] && seen[nalPPS]
	return c, nil
}

func eachHVCC(b []byte, fn func(typ byte, nal []byte) error) error {
	p := 23
	for range int(b[22]) {
		if p+3 > len(b) {
			return errConfig
		}
		typ := b[p] & 63
		n := int(binary.BigEndian.Uint16(b[p+1:]))
		p += 3
		for range n {
			nal, next, ok := lengthPrefixed(b, p)
			if !ok {
				return errConfig
			}
			if err := fn(typ, nal); err != nil {
				return err
			}
			p = next
		}
	}
	return nil
}

func hevcString(b []byte) string {
	var s strings.Builder
	s.WriteString("hvc1.")
	if space := b[1] >> 6; space > 0 {
		s.WriteByte('A' + space - 1)
	}
	tier := byte('L')
	if b[1]&0x20 != 0 {
		tier = 'H'
	}
	fmt.Fprintf(&s, "%d.%X.%c%d", b[1]&31, bits.Reverse32(binary.BigEndian.Uint32(b[2:])), tier, b[12])
	cons := b[6:12]
	for len(cons) > 0 && cons[len(cons)-1] == 0 {
		cons = cons[:len(cons)-1]
	}
	for _, c := range cons {
		fmt.Fprintf(&s, ".%X", c)
	}
	return s.String()
}

// CompleteHVCC returns a configuration record that carries the parameter sets,
// taking them from a keyframe when the record itself has none. Files tagged hev1
// may leave them in the stream; hvc1, the only tag Apple plays, may not.
func CompleteHVCC(conf, keyframe []byte) ([]byte, error) {
	c, err := ParseHVCC(conf)
	if err != nil {
		return nil, err
	}
	if c.Complete {
		return conf, nil
	}
	sets := map[byte][][]byte{}
	err = EachNAL(keyframe, c.LengthSize, func(nal []byte) {
		if len(nal) < 2 {
			return
		}
		if t := nal[0] >> 1 & 63; t >= nalVPS && t <= nalPPS {
			sets[t] = append(sets[t], nal)
		}
	})
	if err != nil {
		return nil, err
	}
	if len(sets) < 3 {
		return nil, errors.New("mp4: no HEVC parameter sets in the file")
	}
	out := append([]byte{}, conf[:22]...)
	out = append(out, 3)
	for _, t := range []byte{nalVPS, nalSPS, nalPPS} {
		out = append(out, 0x80|t, 0, byte(len(sets[t])))
		for _, nal := range sets[t] {
			out = binary.BigEndian.AppendUint16(out, uint16(len(nal)))
			out = append(out, nal...)
		}
	}
	return out, nil
}

// EachNAL walks length-prefixed NAL units.
func EachNAL(b []byte, lengthSize int, fn func(nal []byte)) error {
	for len(b) > 0 {
		if len(b) < lengthSize {
			return errShort
		}
		n := 0
		for _, c := range b[:lengthSize] {
			n = n<<8 | int(c)
		}
		b = b[lengthSize:]
		if n > len(b) {
			return errShort
		}
		fn(b[:n])
		b = b[n:]
	}
	return nil
}

func (c *VideoConfig) hevcSPS(nal []byte) error {
	if len(nal) < 4 {
		return errConfig
	}
	r := &bitReader{b: unescape(nal[2:])}
	r.skip(4)
	layers := int(r.u(3))
	r.skip(1)
	hevcProfileTier(r, layers)
	r.ue() // id
	c.Chroma = int(r.ue())
	if c.Chroma == 3 {
		r.skip(1)
	}
	w, h := int(r.ue()), int(r.ue())
	if r.flag() {
		cx, cy := 2, 2
		if c.Chroma == 0 || c.Chroma == 3 {
			cx, cy = 1, 1
		} else if c.Chroma == 2 {
			cy = 1
		}
		w -= cx * int(r.ue()+r.ue())
		h -= cy * int(r.ue()+r.ue())
	}
	c.Depth = int(r.ue()) + 8
	r.ue()
	if r.short || w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 {
		return errConfig
	}
	c.Width, c.Height = w, h

	// From here on only color and timing are at stake: what cannot be read is
	// left unknown.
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
	if r.flag() { // scaling lists are used, and may be spelled out
		if r.flag() {
			hevcScalingLists(r)
		}
	}
	r.skip(2)
	if r.flag() { // pcm
		r.skip(8)
		r.ue()
		r.ue()
		r.skip(1)
	}
	if !hevcRefSets(r) {
		return nil
	}
	if r.flag() { // long_term_ref_pics_present
		for n := r.ue(); n > 0 && !r.short; n-- {
			r.skip(pocBits + 1)
		}
	}
	r.skip(2)
	if !r.short && r.flag() {
		c.vui(r, true)
	}
	return nil
}

func hevcProfileTier(r *bitReader, layers int) {
	r.skip(96)
	var profile, level [8]bool
	for i := range layers {
		profile[i], level[i] = r.flag(), r.flag()
	}
	if layers > 0 {
		r.skip(2 * (8 - layers))
	}
	for i := range layers {
		if profile[i] {
			r.skip(88)
		}
		if level[i] {
			r.skip(8)
		}
	}
}

func hevcScalingLists(r *bitReader) {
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

func hevcRefSets(r *bitReader) bool {
	n := int(r.ue())
	if n > 64 {
		return false
	}
	counts := make([]int, n)
	for i := range n {
		if i > 0 && r.flag() { // predicted from the one before
			r.skip(1)
			r.ue()
			for range counts[i-1] + 1 {
				used := r.flag()
				if used || r.flag() {
					counts[i]++
				}
			}
			continue
		}
		neg, pos := int(r.ue()), int(r.ue())
		if neg > 16 || pos > 16 || r.short {
			return false
		}
		counts[i] = neg + pos
		for range neg + pos {
			r.ue()
			r.skip(1)
		}
	}
	return !r.short
}

// ParseAV1C reads an AV1CodecConfigurationRecord. It has no picture size; the
// container gives that.
func ParseAV1C(b []byte) (VideoConfig, error) {
	if len(b) < 4 || b[0] != 0x81 {
		return VideoConfig{}, errConfig
	}
	c := VideoConfig{Codec: "av1", Depth: 8, Chroma: 1, Complete: true}
	tier := byte('M')
	if b[2]&0x80 != 0 {
		tier = 'H'
	}
	if b[2]&0x40 != 0 {
		c.Depth = 10
		if b[2]&0x20 != 0 {
			c.Depth = 12
		}
	}
	if b[2]&0x0C != 0x0C { // not subsampled both ways
		c.Chroma = 3
	}
	c.String = fmt.Sprintf("av01.%d.%02d%c.%02d", b[1]>>5, b[1]&31, tier, c.Depth)
	return c, nil
}

// AACConfig is what an AudioSpecificConfig says.
type AACConfig struct {
	Object   int // 2 = LC, 5 = HE, 29 = HEv2
	Rate     int // of the core: 1024 samples per frame at this rate
	Channels int // 0 when the stream describes them itself
	Frame    int // samples per frame, 1024 or 960
}

var aacRates = [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// ParseASC reads an AudioSpecificConfig.
func ParseASC(b []byte) (AACConfig, error) {
	r := &bitReader{b: b}
	c := AACConfig{Object: aacObject(r), Frame: 1024}
	c.Rate = aacRate(r)
	c.Channels = int(r.u(4))
	if c.Channels == 7 {
		c.Channels = 8
	}
	core := c.Object
	if c.Object == 5 || c.Object == 29 {
		aacRate(r)
		core = aacObject(r)
	}
	if core == 2 && r.flag() {
		c.Frame = 960
	}
	if r.short || c.Rate == 0 {
		return AACConfig{}, errConfig
	}
	return c, nil
}

func aacObject(r *bitReader) int {
	o := int(r.u(5))
	if o == 31 {
		o = 32 + int(r.u(6))
	}
	return o
}

func aacRate(r *bitReader) int {
	i := int(r.u(4))
	if i == 15 {
		return int(r.u(24))
	}
	if i < len(aacRates) {
		return aacRates[i]
	}
	return 0
}

// ASC builds the AudioSpecificConfig of plain AAC-LC, for files that carry none.
func ASC(rate, channels int) ([]byte, error) {
	for i, r := range aacRates {
		if r == rate && channels > 0 && channels <= 8 {
			if channels == 8 {
				channels = 7
			}
			return []byte{2<<3 | byte(i>>1), byte(i&1)<<7 | byte(channels)<<3}, nil
		}
	}
	return nil, fmt.Errorf("mp4: no AAC configuration for %d Hz, %d channels", rate, channels)
}

// AC3Config builds the dac3 or dec3 record from the sync frames of one sample,
// and says how many samples of sound it holds.
func AC3Config(b []byte) (codec string, conf []byte, samples int, err error) {
	if len(b) < 8 || b[0] != 0x0B || b[1] != 0x77 {
		return "", nil, 0, errors.New("mp4: not an AC-3 frame")
	}
	if bsid := uint32(b[5] >> 3); bsid <= 10 {
		r := &bitReader{b: b[4:]}
		fscod, size := r.u(2), r.u(6)
		r.skip(5)
		bsmod, acmod := r.u(3), r.u(3)
		if acmod&1 != 0 && acmod != 1 {
			r.skip(2)
		}
		if acmod&4 != 0 {
			r.skip(2)
		}
		if acmod == 2 {
			r.skip(2)
		}
		w := &bitWriter{}
		w.put(fscod, 2)
		w.put(bsid, 5)
		w.put(bsmod, 3)
		w.put(acmod, 3)
		w.put(r.u1(), 1)
		w.put(size>>1, 5)
		w.put(0, 5)
		return "ac3", w.b, 1536, nil
	}
	var fscod, acmod, lfe, bsid, rate, dependent uint32
	var complexity uint32
	atmos := false
	total := 0
	for len(b) >= 8 && b[0] == 0x0B && b[1] == 0x77 {
		r := &bitReader{b: b[2:]}
		kind := r.u(2)
		r.skip(3)
		size := int(r.u(11)+1) * 2
		fs, blocks := r.u(2), r.u(2)
		n := [...]int{1, 2, 3, 6}[blocks]
		if fs == 3 {
			n = 6
		}
		total += size
		if kind == 1 {
			dependent = 1
		} else {
			if samples == 0 {
				fscod, acmod, lfe, bsid = fs, r.u(3), r.u1(), r.u(5)
				rate = [...]uint32{48000, 44100, 32000, 24000}[fs]
			}
			samples += n * 256
		}
		if c, ok := objects(b[:min(size, len(b))]); ok && !atmos {
			complexity, atmos = c, true
		}
		if size > len(b) {
			break
		}
		b = b[size:]
	}
	if samples == 0 {
		return "", nil, 0, errors.New("mp4: no independent E-AC-3 frame")
	}
	w := &bitWriter{}
	w.put(uint32(uint64(total)*8*uint64(rate)/uint64(samples)/1000), 13)
	w.put(0, 3)
	w.put(fscod, 2)
	w.put(bsid, 5)
	w.put(0, 5)
	w.put(acmod, 3)
	w.put(lfe, 1)
	w.put(0, 3)
	w.put(dependent, 4)
	if dependent > 0 {
		w.put(2, 9) // the usual pair: left and right rear surround
	} else {
		w.put(0, 1)
	}
	// Without this a player takes Dolby Atmos for plain Dolby Digital Plus, though the frames are
	// the same ("Dolby Digital Plus in ISO base media file format").
	if atmos {
		w.put(0, 7)
		w.put(1, 1) // flag_ec3_extension_type_a
		w.put(complexity, 8)
	}
	return "eac3", w.b, samples, nil
}

// objects says whether an E-AC-3 sync frame carries Dolby Atmos (joint object coding), and how
// complex it says that is. The mark is in the additional bitstream information (ETSI TS 103 420),
// behind everything else in the frame's header, whose fields are walked over as ETSI TS 102 366,
// E.1.2, lays them out.
func objects(frame []byte) (complexity uint32, ok bool) {
	r := &bitReader{b: frame[2:]} // after the sync word
	kind := r.u(2)                // 0 independent, 1 dependent, 2 converted from AC-3
	r.skip(3 + 11)                // substream, size
	fscod, blocks := r.u(2), 6
	if fscod == 3 {
		r.skip(2) // the lower rate
	} else {
		blocks = [...]int{1, 2, 3, 6}[r.u(2)]
	}
	acmod, lfe := r.u(3), r.u1()
	r.skip(5)     // bsid
	programs := 1 // acmod 0 is two programs of one channel, each with its own levels
	if acmod == 0 {
		programs = 2
	}
	optional := func(bits int) { // a field behind a flag that says whether it is there
		if r.flag() {
			r.skip(bits)
		}
	}
	for range programs {
		r.skip(5)   // dialogue level
		optional(8) // compression
	}
	if kind == 1 {
		optional(16) // which channels a dependent substream adds
	}
	if r.flag() { // mixing
		if acmod > 2 {
			r.skip(2)
		}
		if acmod&1 != 0 && acmod > 2 {
			r.skip(6)
		}
		if acmod&4 != 0 {
			r.skip(6)
		}
		if lfe == 1 {
			optional(5)
		}
		if kind == 0 {
			for range programs {
				optional(6)
			}
			optional(6)
			switch r.u(2) {
			case 1:
				r.skip(5)
			case 2:
				r.skip(12)
			case 3:
				r.skip(int(r.u(5)+2) * 8)
			}
			if acmod < 2 {
				for range programs {
					optional(14)
				}
			}
			if r.flag() {
				for range blocks {
					if blocks == 1 || r.flag() {
						r.skip(5)
					}
				}
			}
		}
	}
	if r.flag() { // what the sound is
		r.skip(3 + 2)
		if acmod == 2 {
			r.skip(4)
		}
		if acmod >= 6 {
			r.skip(2)
		}
		for range programs {
			optional(8)
		}
		if fscod < 3 {
			r.skip(1)
		}
	}
	if kind == 0 && blocks != 6 {
		r.skip(1)
	}
	if kind == 2 && (blocks == 6 || r.flag()) {
		r.skip(6)
	}
	if !r.flag() || r.u(6) < 1 { // additional information, and at least two bytes of it
		return 0, false
	}
	r.skip(7)
	there := r.flag()
	complexity = r.u(8)
	return complexity, there && !r.short
}
