package film

import "encoding/binary"

// frameLength is how many samples one frame of sound holds, or zero when that
// varies. Files round times to a millisecond; the length puts the frames back on
// an exact grid, without which converted segments would not meet.
func frameLength(codec string, b, private []byte, rate int) int64 {
	switch codec {
	case "dts":
		if len(b) >= 6 && binary.BigEndian.Uint32(b) == 0x7FFE8001 {
			blocks := (int64(b[4])&1<<6 | int64(b[5])>>2) + 1
			return blocks * 32
		}
	case "mp3", "mp2":
		if len(b) >= 4 && b[0] == 0xFF && b[1]&0xE0 == 0xE0 {
			if codec == "mp3" && b[1]&0x18 != 0x18 { // MPEG-2 and 2.5 halve it
				return 576
			}
			return 1152
		}
	case "truehd":
		return int64(rate) / 1200
	case "opus":
		return opusLength(b)
	case "flac":
		// "fLaC", a block header, then the smallest and largest block sizes.
		if len(private) >= 12 && string(private[:4]) == "fLaC" {
			if least := binary.BigEndian.Uint16(private[8:]); least == binary.BigEndian.Uint16(private[10:]) {
				return int64(least)
			}
		}
	}
	return 0
}

// opusLength reads the table of contents byte of an Opus packet (RFC 6716).
func opusLength(b []byte) int64 {
	if len(b) == 0 {
		return 0
	}
	var frame int64
	switch c := b[0] >> 3; {
	case c < 12:
		frame = [...]int64{480, 960, 1920, 2880}[c&3]
	case c < 16:
		frame = [...]int64{480, 960}[c&1]
	default:
		frame = [...]int64{120, 240, 480, 960}[c&3]
	}
	switch b[0] & 3 {
	case 0:
		return frame
	case 1, 2:
		return 2 * frame
	}
	if len(b) < 2 {
		return 0
	}
	return frame * int64(b[1]&63)
}
