package mp4

import (
	"encoding/binary"
	"errors"
)

// A broadcast carries its parameter sets in front of every key picture and has no decoder
// configuration. These make one of them.

var errSets = errors.New("mp4: the parameter sets are not whole")

func appendSet(b, nal []byte) []byte {
	return append(binary.BigEndian.AppendUint16(b, uint16(len(nal))), nal...)
}

// AVCC builds the configuration record of H.264 from its parameter sets, for units with a length
// of four bytes in front.
func AVCC(sps, pps []byte) ([]byte, error) {
	if len(sps) < 4 || len(pps) == 0 {
		return nil, errSets
	}
	b := []byte{1, sps[1], sps[2], sps[3], 0xff, 0xe1}
	b = append(appendSet(b, sps), 1)
	b = appendSet(b, pps)
	c, err := ParseAVCC(b)
	if err != nil {
		return nil, err
	}
	switch sps[1] {
	case 100, 110, 122, 144:
		b = append(b, 0xfc|byte(c.Chroma), 0xf8|byte(c.Depth-8), 0xf8|byte(c.Depth-8), 0)
	}
	return b, nil
}

// HVCC builds the configuration record of HEVC from its parameter sets, for units with a length
// of four bytes in front.
func HVCC(vps, sps, pps []byte) ([]byte, error) {
	plain := unescape(sps)
	if len(vps) == 0 || len(plain) < 15 || len(pps) == 0 {
		return nil, errSets
	}
	var c VideoConfig
	if err := c.hevcSPS(sps); err != nil {
		return nil, err
	}
	b := append([]byte{1}, plain[3:15]...) // profile, tier, level and what they rule out
	b = append(b, 0xf0, 0, 0xfc, 0xfc|byte(c.Chroma), 0xf8|byte(c.Depth-8), 0xf8|byte(c.Depth-8), 0, 0,
		(plain[2]>>1&7+1)<<3|plain[2]&1<<2|3, 3)
	for i, set := range [][]byte{vps, sps, pps} {
		b = append(b, 0x80|byte(nalVPS+i), 0, 1)
		b = appendSet(b, set)
	}
	return b, nil
}
