package model

// How bright a picture may get: its dynamic range.
const (
	RangeSDR   = "sdr"
	RangeHDR10 = "hdr10"
	RangeHLG   = "hlg"
	RangeDV    = "dv" // Dolby Vision without a picture other screens can show under it
)

// Where facts come from.
const (
	FromProvider = "provider" // the provider's own look at the file, which knows its first sound only
	FromFile     = "file"     // the file's header, read here
)

// Facts is what one copy of a film or an episode really holds, whatever its label
// says. What is not known is zero.
type Facts struct {
	From      string  `json:"from"`
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	Video     string  `json:"video,omitempty"` // h264, hevc...
	Depth     int     `json:"depth,omitempty"` // bits per color
	Range     string  `json:"range,omitempty"` // see Range*
	DV        int     `json:"dv,omitempty"`    // Dolby Vision profile; with one that others can show, Range says what they get
	FPS       float64 `json:"fps,omitempty"`
	Interlace bool    `json:"interlace,omitempty"`
	Audio     []Sound `json:"audio,omitempty"`
	// Text is known only when From is "file": the provider never tells.
	Text    []Words `json:"text,omitempty"`
	Kbps    int     `json:"kbps,omitempty"`
	Bytes   int64   `json:"bytes,omitempty"`
	Seconds int     `json:"seconds,omitempty"`
	// Ear is what the house found out by listening to the file and looking at its pictures, kept
	// apart from what the file says; nil until it did (internal/ear).
	Ear *Ear `json:"ear,omitempty"`
}

// Ear is what listening and looking found. All empty: it could not tell.
type Ear struct {
	Heard string `json:"heard,omitempty"` // the language that is spoken
	Sure  bool   `json:"sure,omitempty"`  // heard clearly at two places or more, whose pictures were seen too
	Shown string `json:"shown,omitempty"` // the language of subtitles burned into the picture
	Text  bool   `json:"text,omitempty"`  // something else is written there, which may be subtitles
	Bytes int64  `json:"bytes,omitempty"` // of the file that was listened to: another file, other findings
}

// Unknown says that it could tell neither what is spoken nor what is written.
func (e *Ear) Unknown() bool { return e.Heard == "" && e.Shown == "" }

// Sound is one sound track. Lang is a two-letter code where there is one.
type Sound struct {
	Codec    string `json:"codec"`
	Channels int    `json:"channels,omitempty"`
	Lang     string `json:"lang,omitempty"`
}

// Words is one subtitle track.
type Words struct {
	Lang     string `json:"lang,omitempty"`
	Pictures bool   `json:"pictures,omitempty"` // stored as pictures: a browser cannot show them
	Forced   bool   `json:"forced,omitempty"`   // only what is said in another language
}

// HDR says whether the picture is brighter than an ordinary screen can show.
func (f *Facts) HDR() bool { return f != nil && f.Range != "" && f.Range != RangeSDR }

// Channels is the most any of its sound tracks has.
func (f *Facts) Channels() int {
	n := 0
	if f != nil {
		for _, a := range f.Audio {
			n = max(n, a.Channels)
		}
	}
	return n
}

// Whole says whether the subtitles and every sound track are known too.
func (f *Facts) Whole() bool { return f != nil && f.From == FromFile }
