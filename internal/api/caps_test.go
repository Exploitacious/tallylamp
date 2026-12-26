package api

import (
	"reflect"
	"testing"
)

func TestCapsInAnAddress(t *testing.T) {
	want := Caps{HEVC: true, HEVC10: true, AC3: true, EAC3: true, HDR: true, Channels: 8, MaxHeight: 2160, Tallest: 2160,
		TS: true, Interlaced: true, Codecs: []string{"mpeg2"}, AVC10: true, MP2: true}
	if got := ReadCaps("hevc.hevc10.ac3.eac3.hdr.ts.interlaced.mpeg2.avc10.mp2.new-word.c8.h2160.t2160"); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	if got := ReadCaps("t1080.ts"); !reflect.DeepEqual(got, Caps{Tallest: 1080, TS: true}) {
		t.Errorf("%+v", got)
	}
}
