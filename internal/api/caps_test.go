package api

import (
	"reflect"
	"slices"
	"testing"
)

func TestCapsInAnAddress(t *testing.T) {
	want := Caps{HEVC: true, HEVC10: true, AC3: true, EAC3: true, HDR: true, Channels: 8, MaxHeight: 2160, Tallest: 2160,
		TS: true, Interlaced: true, Codecs: []string{"mpeg2"}, AVC10: true, MP2: true}
	if got := ReadCaps("hevc.hevc10.ac3.eac3.hdr.ts.interlaced.mpeg2.avc10.mp2.new-word.c8.h2160.t2160"); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	// All there is to say in one address. Films and channels share the words: "mpeg2" is said once, in Codecs.
	every := "hls.mse.hevc.hevc10.av1.ac3.eac3.hdr.maps.dv.mkv.ts.dts.truehd.mp2.pictures.interlaced.avc10.mpeg2.vc1.vp9.mpeg4.divx.ch8.h2160.t4320"
	all := ReadCaps(every)
	v := reflect.ValueOf(all)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Errorf("%s is not read from %q", v.Type().Field(i).Name, every)
		}
	}
	if !slices.Equal(all.Codecs, []string{"mpeg2", "vc1", "vp9", "mpeg4", "divx"}) || all.Channels != 8 || all.MaxHeight != 2160 || all.Tallest != 4320 {
		t.Errorf("%+v", all)
	}
	// And it reaches whoever decides, field by field.
	screen := reflect.ValueOf(AskOf(all, "auto", false, 0, false).Caps)
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		if got := screen.FieldByName(name); !got.IsValid() || !reflect.DeepEqual(got.Interface(), v.Field(i).Interface()) {
			t.Errorf("%s arrives as %v", name, got)
		}
	}
	if got := ReadCaps("t1080.ts"); !reflect.DeepEqual(got, Caps{Tallest: 1080, TS: true}) {
		t.Errorf("%+v", got)
	}
}
