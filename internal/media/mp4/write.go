package mp4

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Kind of a track.
type Kind int

const (
	Other Kind = iota
	Video
	Audio
	Text
)

// Out describes one track of a fragmented file to write.
type Out struct {
	ID        uint32
	Kind      Kind
	Codec     string // "h264", "hevc", "av1", "aac", "ac3", "eac3"
	Config    []byte // avcC, hvcC, av1C, AudioSpecificConfig, dac3 or dec3
	Timescale uint32
	Lang      string // ISO 639-2, "und" when unknown

	Width, Height  int
	SarNum, SarDen int
	Color          Color
	Light          Light

	Rate, Channels int
}

// Sample is one frame to write. Offset is presentation minus decode time and
// may be negative.
type Sample struct {
	Dur    uint32
	Offset int32
	Key    bool
	Data   []byte
}

// Run is one track's part of a fragment.
type Run struct {
	Track   uint32
	Kind    Kind
	Base    int64 // decode time of the first sample
	Samples []Sample
}

// box appends a box whose body fn writes, and fills in its size.
func box(b []byte, typ string, fn func([]byte) []byte) []byte {
	at := len(b)
	b = append(b, 0, 0, 0, 0)
	b = append(b, typ...)
	b = fn(b)
	binary.BigEndian.PutUint32(b[at:], uint32(len(b)-at))
	return b
}

func fullBox(b []byte, typ string, version byte, flags uint32, fn func([]byte) []byte) []byte {
	return box(b, typ, func(b []byte) []byte {
		b = be32(b, uint32(version)<<24|flags)
		if fn != nil {
			b = fn(b)
		}
		return b
	})
}

func be16(b []byte, v int) []byte    { return binary.BigEndian.AppendUint16(b, uint16(v)) }
func be32(b []byte, v uint32) []byte { return binary.BigEndian.AppendUint32(b, v) }
func be64(b []byte, v uint64) []byte { return binary.BigEndian.AppendUint64(b, v) }
func zero(b []byte, n int) []byte    { return append(b, make([]byte, n)...) }

func matrix(b []byte) []byte {
	for _, v := range [...]uint32{0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000} {
		b = be32(b, v)
	}
	return b
}

// Init builds the initialization segment for tracks.
func Init(tracks ...Out) ([]byte, error) {
	for _, t := range tracks {
		if t.Timescale == 0 || t.ID == 0 {
			return nil, fmt.Errorf("mp4: track %d has no timescale or id", t.ID)
		}
		if _, err := sampleEntry(nil, t); err != nil {
			return nil, err
		}
	}
	b := box(nil, "ftyp", func(b []byte) []byte {
		b = append(b, "iso6"...)
		b = be32(b, 1)
		return append(b, "iso6mp41cmfc"...)
	})
	return box(b, "moov", func(b []byte) []byte {
		b = fullBox(b, "mvhd", 0, 0, func(b []byte) []byte {
			b = be32(be32(b, 0), 0)
			b = be32(be32(b, 1000), 0)
			b = be32(b, 0x10000)
			b = be16(b, 0x100)
			b = zero(b, 10)
			b = matrix(b)
			b = zero(b, 24)
			return be32(b, tracks[len(tracks)-1].ID+1)
		})
		for _, t := range tracks {
			b = track(b, t)
		}
		return box(b, "mvex", func(b []byte) []byte {
			for _, t := range tracks {
				b = fullBox(b, "trex", 0, 0, func(b []byte) []byte {
					b = be32(be32(b, t.ID), 1)
					b = be32(be32(b, 0), 0)
					flags := uint32(flagSync)
					if t.Kind == Video {
						flags = flagNotSync
					}
					return be32(b, flags)
				})
			}
			return b
		})
	}), nil
}

func track(b []byte, t Out) []byte {
	return box(b, "trak", func(b []byte) []byte {
		b = fullBox(b, "tkhd", 0, 3, func(b []byte) []byte {
			b = be32(be32(b, 0), 0)
			b = be32(b, t.ID)
			b = zero(b, 16)
			b = be16(b, 0)
			if t.Kind == Audio {
				b = be16(b, 1) // sound tracks are alternatives to one another
				b = be16(b, 0x100)
			} else {
				b = be16(b, 0)
				b = be16(b, 0)
			}
			b = be16(b, 0)
			b = matrix(b)
			w, h := t.Width, t.Height
			if t.SarNum > 0 && t.SarDen > 0 {
				w = w * t.SarNum / t.SarDen
			}
			return be32(be32(b, uint32(w)<<16), uint32(h)<<16)
		})
		return box(b, "mdia", func(b []byte) []byte {
			b = fullBox(b, "mdhd", 0, 0, func(b []byte) []byte {
				b = be32(be32(b, 0), 0)
				b = be32(be32(b, t.Timescale), 0)
				return be16(be16(b, packLang(t.Lang)), 0)
			})
			handler, name := "vide", "Video"
			if t.Kind == Audio {
				handler, name = "soun", "Sound"
			}
			b = fullBox(b, "hdlr", 0, 0, func(b []byte) []byte {
				b = be32(b, 0)
				b = append(b, handler...)
				b = zero(b, 12)
				return append(append(b, name...), 0)
			})
			return box(b, "minf", func(b []byte) []byte {
				if t.Kind == Audio {
					b = fullBox(b, "smhd", 0, 0, func(b []byte) []byte { return zero(b, 4) })
				} else {
					b = fullBox(b, "vmhd", 0, 1, func(b []byte) []byte { return zero(b, 8) })
				}
				b = box(b, "dinf", func(b []byte) []byte {
					return fullBox(b, "dref", 0, 0, func(b []byte) []byte {
						return fullBox(be32(b, 1), "url ", 0, 1, nil)
					})
				})
				return box(b, "stbl", func(b []byte) []byte {
					b = fullBox(b, "stsd", 0, 0, func(b []byte) []byte {
						b, _ = sampleEntry(be32(b, 1), t) // checked by Init
						return b
					})
					b = fullBox(b, "stts", 0, 0, func(b []byte) []byte { return be32(b, 0) })
					b = fullBox(b, "stsc", 0, 0, func(b []byte) []byte { return be32(b, 0) })
					b = fullBox(b, "stsz", 0, 0, func(b []byte) []byte { return be32(be32(b, 0), 0) })
					return fullBox(b, "stco", 0, 0, func(b []byte) []byte { return be32(b, 0) })
				})
			})
		})
	})
}

func packLang(l string) int {
	if len(l) != 3 {
		l = "und"
	}
	v := 0
	for i := range 3 {
		c := l[i]
		if c < 'a' || c > 'z' {
			return packLang("und")
		}
		v = v<<5 | int(c-0x60)
	}
	return v
}

func sampleEntry(b []byte, t Out) ([]byte, error) {
	if t.Kind == Video {
		typ, conf := "", ""
		switch t.Codec {
		case "h264":
			typ, conf = "avc1", "avcC"
		case "hevc":
			typ, conf = "hvc1", "hvcC"
		case "av1":
			typ, conf = "av01", "av1C"
		default:
			return nil, fmt.Errorf("mp4: cannot write %q video", t.Codec)
		}
		return box(b, typ, func(b []byte) []byte {
			b = be16(zero(b, 6), 1)
			b = zero(b, 16)
			b = be16(be16(b, t.Width), t.Height)
			b = be32(be32(b, 0x480000), 0x480000)
			b = be32(b, 0)
			b = be16(b, 1)
			b = zero(b, 32)
			b = be16(be16(b, 24), 0xFFFF)
			b = box(b, conf, func(b []byte) []byte { return append(b, t.Config...) })
			if c := t.Color; c.Transfer > 0 || c.Primaries > 0 {
				b = box(b, "colr", func(b []byte) []byte {
					b = append(b, "nclx"...)
					b = be16(be16(be16(b, orUnknown(c.Primaries)), orUnknown(c.Transfer)), orUnknown(c.Matrix))
					if c.Full {
						return append(b, 0x80)
					}
					return append(b, 0)
				})
			}
			for _, x := range [...]struct {
				typ  string
				body []byte
			}{{"mdcv", t.Light.Mastering}, {"clli", t.Light.Level}, {dolbyBox(t.Light), t.Light.Dolby}} {
				if len(x.body) > 0 {
					b = box(b, x.typ, func(b []byte) []byte { return append(b, x.body...) })
				}
			}
			if t.SarNum > 0 && t.SarDen > 0 && t.SarNum != t.SarDen {
				b = box(b, "pasp", func(b []byte) []byte { return be32(be32(b, uint32(t.SarNum)), uint32(t.SarDen)) })
			}
			return b
		}), nil
	}
	typ, conf := "", ""
	switch t.Codec {
	case "aac":
		typ = "mp4a"
	case "ac3":
		typ, conf = "ac-3", "dac3"
	case "eac3":
		typ, conf = "ec-3", "dec3"
	default:
		return nil, fmt.Errorf("mp4: cannot write %q sound", t.Codec)
	}
	return box(b, typ, func(b []byte) []byte {
		b = be16(zero(b, 6), 1)
		b = zero(b, 8)
		b = be16(be16(b, max(t.Channels, 1)), 16)
		b = be32(b, 0)
		b = be32(b, uint32(min(t.Rate, 65535))<<16)
		if conf != "" {
			return box(b, conf, func(b []byte) []byte { return append(b, t.Config...) })
		}
		return fullBox(b, "esds", 0, 0, func(b []byte) []byte { return esds(b, t.Config) })
	}), nil
}

// dolbyBox is the name of the box Dolby Vision's configuration goes in.
func dolbyBox(l Light) string {
	if l.Profile() > 7 {
		return "dvvC"
	}
	return "dvcC"
}

func orUnknown(v int) int {
	if v == 0 {
		return 2
	}
	return v
}

func esds(b, asc []byte) []byte {
	desc := func(b []byte, tag byte, n int) []byte { return append(b, tag, byte(n)) }
	b = desc(b, 3, 3+2+13+2+len(asc)+3)
	b = append(be16(b, 0), 0)
	b = desc(b, 4, 13+2+len(asc))
	b = append(b, 0x40, 0x15)
	b = zero(b, 11)
	b = desc(b, 5, len(asc))
	b = append(b, asc...)
	b = desc(b, 6, 1)
	return append(b, 2)
}

const (
	flagSync    = 0x02000000 // depends on nothing
	flagNotSync = 0x01010000
)

// WriteFragment writes one moof and mdat holding runs.
func WriteFragment(w io.Writer, seq uint32, runs ...Run) error {
	size := 8
	var offsets []int // where each run's data offset goes
	var starts []int  // each run's place inside mdat
	moof := box(nil, "moof", func(b []byte) []byte {
		b = fullBox(b, "mfhd", 0, 0, func(b []byte) []byte { return be32(b, seq) })
		for _, r := range runs {
			b = box(b, "traf", func(b []byte) []byte {
				b = fullBox(b, "tfhd", 0, 0x020000, func(b []byte) []byte { return be32(b, r.Track) })
				b = fullBox(b, "tfdt", 1, 0, func(b []byte) []byte { return be64(b, uint64(r.Base)) })
				flags := uint32(0x000301)
				if r.Kind == Video {
					flags |= 0x000C00
				}
				return fullBox(b, "trun", 1, flags, func(b []byte) []byte {
					b = be32(b, uint32(len(r.Samples)))
					offsets = append(offsets, len(b))
					starts = append(starts, size)
					b = be32(b, 0)
					for _, s := range r.Samples {
						b = be32(be32(b, s.Dur), uint32(len(s.Data)))
						size += len(s.Data)
						if r.Kind == Video {
							f := uint32(flagNotSync)
							if s.Key {
								f = flagSync
							}
							b = be32(be32(b, f), uint32(s.Offset))
						}
					}
					return b
				})
			})
		}
		return b
	})
	if size > 1<<31-1 {
		return fmt.Errorf("mp4: a fragment of %d bytes is too large", size)
	}
	for i, at := range offsets {
		binary.BigEndian.PutUint32(moof[at:], uint32(len(moof)+starts[i]))
	}
	moof = append(be32(moof, uint32(size)), "mdat"...)
	if _, err := w.Write(moof); err != nil {
		return err
	}
	for _, r := range runs {
		for _, s := range r.Samples {
			if _, err := w.Write(s.Data); err != nil {
				return err
			}
		}
	}
	return nil
}

// FragmentSize is how many bytes WriteFragment writes for runs.
func FragmentSize(runs ...Run) int64 {
	n := int64(8 + 16 + 8)
	for _, r := range runs {
		per := int64(8)
		if r.Kind == Video {
			per = 16
		}
		n += 8 + 16 + 20 + 20 + per*int64(len(r.Samples))
		for _, s := range r.Samples {
			n += int64(len(s.Data))
		}
	}
	return n
}
