package mp4

import "encoding/binary"

// Light is how a bright picture was made: the screen it was graded on, how bright it gets, and
// Dolby Vision's configuration. The parts are the bodies of the boxes that carry them (mdcv,
// clli, dvcC or dvvC), which is also how they are written again. Empty when unknown.
type Light struct {
	Mastering []byte // 24 bytes
	Level     []byte // 4 bytes
	Dolby     []byte // 24 bytes
}

// Profile is the Dolby Vision profile, 0 when it is none.
func (l Light) Profile() int {
	if len(l.Dolby) < 4 {
		return 0
	}
	return int(l.Dolby[2] >> 1)
}

// Levels is the Dolby Vision level.
func (l Light) Levels() int {
	if len(l.Dolby) < 4 {
		return 0
	}
	return int(l.Dolby[2]&1)<<5 | int(l.Dolby[3]>>3)
}

// Fill takes from o what l lacks.
func (l Light) Fill(o Light) Light {
	if len(l.Mastering) == 0 {
		l.Mastering = o.Mastering
	}
	if len(l.Level) == 0 {
		l.Level = o.Level
	}
	if len(l.Dolby) == 0 {
		l.Dolby = o.Dolby
	}
	return l
}

// MasteringOf makes the body of mdcv: primaries green, blue, red and white as x and y from 0 to 1,
// luminance in candela per square metre.
func MasteringOf(primaries [8]float64, most, least float64) []byte {
	if most <= 0 || most > 100_000 || least < 0 || least >= most {
		return nil
	}
	var b []byte
	for _, v := range primaries {
		if v <= 0 || v >= 1 {
			return nil
		}
		b = be16(b, int(v*50000+0.5))
	}
	return be32(be32(b, uint32(most*10000+0.5)), uint32(least*10000+0.5))
}

// LevelOf makes the body of clli.
func LevelOf(most, average int) []byte {
	if most <= 0 || most > 65535 || average < 0 || average > 65535 {
		return nil
	}
	return be16(be16(nil, most), average)
}

// HEVCLight looks for the same in the messages an encoder puts before a keyframe, or in the
// decoder configuration.
func HEVCLight(conf, keyframe []byte) Light {
	var l Light
	read := func(nal []byte) {
		if len(nal) > 2 && nal[0]>>1&63 == 39 {
			l = l.Fill(seiLight(unescape(nal[2:])))
		}
	}
	if len(conf) < 23 {
		return l
	}
	// What cannot be read is left out: the picture plays without it.
	_ = eachHVCC(conf, func(_ byte, nal []byte) error { read(nal); return nil })
	_ = EachNAL(keyframe, int(conf[21]&3)+1, read)
	return l
}

func seiLight(b []byte) (l Light) {
	number := func() int {
		n := 0
		for len(b) > 0 {
			c := int(b[0])
			b = b[1:]
			n += c
			if c != 255 {
				return n
			}
		}
		return -1
	}
	for len(b) > 2 {
		kind, size := number(), number()
		if kind < 0 || size < 0 || size > len(b) {
			return l
		}
		switch body := b[:size]; {
		case kind == 137 && size >= 24 && binary.BigEndian.Uint32(body[16:]) > 0:
			l.Mastering = append([]byte{}, body[:24]...)
		case kind == 144 && size >= 4 && binary.BigEndian.Uint16(body) > 0:
			l.Level = append([]byte{}, body[:4]...)
		}
		b = b[size:]
	}
	return l
}
