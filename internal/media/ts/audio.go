package ts

import "bytes"

// AudioInfo is what the audio frames themselves say.
type AudioInfo struct {
	Codec    string
	Rate     int
	Channels int // 0 when the stream describes its layout some other way
	Object   int // AAC object type; 2 is AAC-LC
}

var aacRates = [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// adts reads the first ADTS header in b. The next header must be where the first
// one says. Only a header at the very start is believed without that, because a
// packet may hold a single frame; further in, sound can look like a header.
func adts(b []byte) (AudioInfo, bool) {
	for i := 0; i+7 <= len(b); i++ {
		if b[i] != 0xff || b[i+1]&0xf6 != 0xf0 {
			continue
		}
		h := b[i:]
		size := int(h[3]&3)<<11 | int(h[4])<<3 | int(h[5])>>5
		rate := int(h[2] >> 2 & 0xf)
		if size < 7 || rate >= len(aacRates) {
			continue
		}
		if next := i + size; next+2 > len(b) {
			if i > 0 {
				continue
			}
		} else if b[next] != 0xff || b[next+1]&0xf6 != 0xf0 {
			continue
		}
		ch := int(h[2]&1)<<2 | int(h[3])>>6
		if ch == 7 {
			ch = 8
		}
		return AudioInfo{Codec: AAC, Rate: aacRates[rate], Channels: ch, Object: int(h[2]>>6) + 1}, true
	}
	return AudioInfo{}, false
}

var ac3Channels = [...]int{2, 1, 2, 3, 3, 4, 4, 5}

// dolby reads an AC-3 or E-AC-3 frame header.
func dolby(b []byte, codec string) (AudioInfo, bool) {
	for i := 0; i+8 <= len(b); i++ {
		if b[i] != 0x0b || b[i+1] != 0x77 {
			continue
		}
		rates := [...]int{48000, 44100, 32000}
		a := AudioInfo{Codec: codec}
		if b[i+5]>>3 > 10 { // E-AC-3 puts its fields elsewhere
			r := bits{b: b[i+4:]}
			if fs := r.u(2); fs < 3 {
				a.Rate = rates[fs]
				r.skip(2)
			} else if half := r.u(2); half < 3 {
				a.Rate = rates[half] / 2
			}
			a.Channels = ac3Channels[r.u(3)] + int(r.u(1))
			a.Codec = EAC3
			return a, a.Rate != 0
		}
		if fs := b[i+4] >> 6; fs < 3 {
			a.Rate = rates[fs]
		}
		r := bits{b: b[i+6:]}
		mode := r.u(3)
		if mode&1 != 0 && mode != 1 {
			r.skip(2)
		}
		if mode&4 != 0 {
			r.skip(2)
		}
		if mode == 2 {
			r.skip(2)
		}
		a.Channels = ac3Channels[mode] + int(r.u(1))
		return a, a.Rate != 0
	}
	return AudioInfo{}, false
}

// mpegAudio reads an MPEG layer I to III frame header.
func mpegAudio(b []byte) (AudioInfo, bool) {
	for i := 0; i+4 <= len(b); i++ {
		if b[i] != 0xff || b[i+1]&0xe0 != 0xe0 || b[i+1]&0x06 == 0 || b[i+2]>>2&3 == 3 {
			continue
		}
		rate := [...]int{44100, 48000, 32000}[b[i+2]>>2&3]
		switch b[i+1] >> 3 & 3 {
		case 2:
			rate /= 2
		case 0:
			rate /= 4
		}
		ch := 2
		if b[i+3]>>6 == 3 {
			ch = 1
		}
		return AudioInfo{Codec: MP2, Rate: rate, Channels: ch}, true
	}
	return AudioInfo{}, false
}

// SoundFrame is one frame of sound as a decoder wants it.
type SoundFrame struct {
	AudioInfo
	Samples int
	Data    []byte // with its header
}

// NextSound takes the next frame off the front of an elementary stream. ok is false when what is
// left is not a whole frame; rest is then what to put in front of what follows. end says that
// nothing follows. Only AAC with ADTS headers or in LATM, AC-3, E-AC-3 and MPEG audio are read; of LATM only frames that say
// how to read them.
func NextSound(codec string, es []byte, end bool) (f SoundFrame, rest []byte, ok bool) {
	size, info, head := adtsSize, adts, 7
	switch codec {
	case AAC:
	case LATM:
		size, info, head = latmSize, latm, 3
	case MP2:
		size, info, head = mpegSize, mpegAudio, 4
	default:
		size, head = dolbySize, 8
		info = func(b []byte) (AudioInfo, bool) { return dolby(b, codec) }
	}
	for len(es) >= head {
		n, samples, bad := size(es)
		if bad {
			es = es[1:]
			continue
		}
		if n > len(es) {
			return f, es, false
		}
		a, ok := info(es[:n])
		if !ok {
			es = es[1:]
			continue
		}
		f = SoundFrame{AudioInfo: a, Samples: samples, Data: es[:n]}
		if a.Codec == EAC3 {
			whole := false
			if n, f.Samples, whole = eac3Rest(es, n, samples); !whole && !end {
				return f, es, false // it may go on in what follows
			}
			f.Data = es[:n]
		}
		return f, es[n:], true
	}
	return f, es, false
}

// eac3Rest adds what belongs to a frame of E-AC-3 and follows it: more channels, other programs,
// and the rest of the 1536 samples when the frames are short ones. whole is false when the end of
// b came before the next frame could be seen.
func eac3Rest(b []byte, n, samples int) (size, all int, whole bool) {
	for len(b) >= n+8 {
		if n > maxSound/4 {
			return n, samples, true // seven others belong to a frame at the most, of 4 KB each
		}
		more, extra, bad := dolbySize(b[n:])
		beside := b[n+2]>>6 == 1 || b[n+2]>>3&7 != 0
		if bad || b[n+5]>>3 <= 10 || !beside && samples+extra > 1536 {
			return n, samples, true
		}
		if n+more > len(b) {
			return n, samples, false
		}
		if n += more; !beside {
			samples += extra
		}
	}
	return n, samples, false
}

func adtsSize(b []byte) (n, samples int, bad bool) {
	if b[0] != 0xff || b[1]&0xf6 != 0xf0 {
		return 0, 0, true
	}
	n = int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5])>>5
	return n, 1024 * (int(b[6]&3) + 1), n < 8 || int(b[2]>>2&0xf) >= len(aacRates)
}

// Bit rates of MPEG audio: the first version by layer, then the second, whose layers II and III share theirs.
var mpegKbps = [...][15]int{
	{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
	{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
}

func mpegSize(b []byte) (n, samples int, bad bool) {
	info, ok := mpegAudio(b[:4])
	layer, rate := 4-int(b[1]>>1&3), int(b[2]>>4)
	if !ok || b[0] != 0xff || b[1]&0xe0 != 0xe0 || rate == 0 || rate == 15 {
		return 0, 0, true
	}
	table, first := layer-1, b[1]>>3&3 == 3
	if !first {
		table += 3
	}
	bits, pad := mpegKbps[table][rate]*1000, int(b[2]>>1&1)
	switch {
	case layer == 1:
		return (12*bits/info.Rate + pad) * 4, 384, false
	case layer == 3 && !first:
		return 72*bits/info.Rate + pad, 576, false
	}
	return 144*bits/info.Rate + pad, 1152, false
}

var ac3Kbps = [...]int{32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 448, 512, 576, 640}

func dolbySize(b []byte) (n, samples int, bad bool) {
	if b[0] != 0x0b || b[1] != 0x77 {
		return 0, 0, true
	}
	if b[5]>>3 > 10 {
		blocks := [...]int{1, 2, 3, 6}[b[4]>>4&3]
		if b[4]>>6 == 3 { // half the rate, always whole
			blocks = 6
		}
		return (int(b[2]&7)<<8 + int(b[3]) + 1) * 2, blocks * 256, false
	}
	rate, code := b[4]>>6, int(b[4]&0x3f)
	if rate == 3 || code>>1 >= len(ac3Kbps) {
		return 0, 0, true
	}
	k := ac3Kbps[code>>1]
	switch rate {
	case 0:
		n = 4 * k
	case 1:
		n = 2 * (k*320/147 + code&1)
	case 2:
		n = 6 * k
	}
	return n, 1536, false
}

// layouts returns what the first and the last frame of a PES packet say. They differ where a
// program in surround sound meets a commercial in stereo.
func layouts(codec string, es []byte) (first, last AudioInfo, ok bool) {
	if first, ok = parseAudio(codec, es); !ok || codec != AAC && codec != AC3 && codec != EAC3 {
		return first, first, ok
	}
	last = first
	for {
		f, rest, more := NextSound(codec, es, true)
		if !more {
			return first, last, true
		}
		last, es = f.AudioInfo, rest
	}
}

func parseAudio(codec string, es []byte) (AudioInfo, bool) {
	switch codec {
	case AAC:
		return adts(es)
	case AC3, EAC3:
		return dolby(es, codec)
	case MP2:
		return mpegAudio(es)
	case LATM:
		return latm(es)
	case DTS:
		return dts(es)
	}
	return AudioInfo{Codec: codec}, true
}

func latmSize(b []byte) (n, samples int, bad bool) {
	return 3 + int(b[1]&0x1f)<<8 + int(b[2]), 1024, b[0] != 0x56 || b[1]&0xe0 != 0xe0
}

// latm reads what the first frame of AAC in LATM that says so holds. A frame may also say "as before".
func latm(b []byte) (AudioInfo, bool) {
	for len(b) >= 3 {
		if b[0] != 0x56 || b[1]&0xe0 != 0xe0 {
			b = b[1:]
			continue
		}
		size := 3 + int(b[1]&0x1f)<<8 + int(b[2])
		r := bits{b: b[3:min(size, len(b))]}
		if !r.flag() {
			if a, ok := r.muxConfig(); ok {
				return a, true
			}
		}
		b = b[min(size, len(b)):]
	}
	return AudioInfo{}, false
}

// muxConfig reads a StreamMuxConfig as far as its first AudioSpecificConfig.
func (r *bits) muxConfig() (AudioInfo, bool) {
	number := func() {
		for n := r.u(2) + 1; n > 0; n-- {
			r.skip(8)
		}
	}
	version := r.flag()
	if version {
		if r.flag() {
			return AudioInfo{}, false // a version that is not defined
		}
		number()
	}
	r.skip(1 + 6 + 4 + 3)
	if version {
		number()
	}
	object := func() int {
		if o := r.u(5); o != 31 {
			return int(o)
		}
		return 32 + int(r.u(6))
	}
	rate := func() int {
		i := r.u(4)
		if i == 15 {
			return int(r.u(24))
		}
		if int(i) < len(aacRates) {
			return aacRates[i]
		}
		return 0
	}
	a := AudioInfo{Codec: LATM, Object: object(), Rate: rate(), Channels: int(r.u(4))}
	if a.Channels == 7 {
		a.Channels = 8
	}
	if a.Object == 5 || a.Object == 29 { // the rate behind it is the one that is heard
		a.Rate = rate()
		if a.Object == 29 {
			a.Channels = 2 // sent as one, with how to make two of it
		}
	}
	return a, !r.short && a.Rate > 0
}

var (
	dtsChannels = [...]int{1, 2, 2, 2, 2, 3, 3, 4, 4, 5, 6, 6, 6, 7, 8, 8}
	dtsRates    = [...]int{0, 8000, 16000, 32000, 0, 0, 11025, 22050, 44100, 0, 0, 12000, 24000, 48000, 96000, 192000}
)

// dts reads the header of the core every DTS frame has.
func dts(b []byte) (AudioInfo, bool) {
	at := bytes.Index(b, []byte{0x7f, 0xfe, 0x80, 0x01})
	if at < 0 {
		return AudioInfo{}, false
	}
	r := bits{b: b[at+4:]}
	r.skip(1 + 5 + 1 + 7 + 14)
	mode, rate := r.u(6), r.u(4)
	r.skip(5 + 5 + 3 + 1 + 1)
	a := AudioInfo{Codec: DTS, Rate: dtsRates[rate]}
	if int(mode) < len(dtsChannels) {
		a.Channels = dtsChannels[mode]
	}
	if deep := r.u(2); deep == 1 || deep == 2 {
		a.Channels++
	}
	return a, !r.short && a.Rate > 0
}
