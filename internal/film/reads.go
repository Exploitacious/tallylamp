package film

import (
	"bytes"
	"slices"
	"strconv"

	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// A player that opens a file has a reader of its own for it, which knows fewer names than this
// server does: Media3 1.11.2 in the TV app (with no flag set for the sound of Blu-ray discs). A
// track it does not know it leaves out without a word, so that a picture it does not know is sound
// over a black screen and no error to try again on, and some things stop it before the first
// picture. So a file is handed out as it is only by what that reader takes, by the names as the
// file writes them. These lists are read from its code: check them when the app's player changes.

// ---- Matroska (MatroskaExtractor) ----

var mkvTaken = []string{
	"V_MPEG4/ISO/AVC", "V_MPEGH/ISO/HEVC", "V_AV1", "V_VP8", "V_VP9", "V_MPEG2", "V_MPEG4/ISO/SP", "V_MPEG4/ISO/ASP", "V_MPEG4/ISO/AP", "V_THEORA",
	"A_AAC", "A_AC3", "A_EAC3", "A_TRUEHD", "A_DTS", "A_DTS/EXPRESS", "A_DTS/LOSSLESS", "A_MPEG/L2", "A_MPEG/L3", "A_OPUS", "A_VORBIS", "A_FLAC", "A_ALAC", "A_MS/ACM",
	"S_TEXT/UTF8", "S_TEXT/ASS", "S_TEXT/SSA", "S_TEXT/WEBVTT", "S_HDMV/PGS", "S_VOBSUB", "S_DVBSUB",
}

// mkvNeedsPrivate are the kinds it cannot start without their CodecPrivate.
var mkvNeedsPrivate = []string{
	"V_MPEG4/ISO/AVC", "V_MPEGH/ISO/HEVC", "V_MS/VFW/FOURCC", "A_AAC", "A_OPUS", "A_VORBIS", "A_FLAC", "A_ALAC", "A_MS/ACM", "S_TEXT/ASS", "S_TEXT/SSA", "S_VOBSUB", "S_DVBSUB",
}

// fourcc is the picture's name in the wrapping of Windows (V_MS/VFW/FOURCC), as it is written:
// capitals count.
func fourcc(private []byte) string {
	if len(private) < 20 {
		return ""
	}
	return string(private[16:20])
}

func mkvTakes(t *mkv.Track) bool {
	switch t.CodecID {
	case "V_MS/VFW/FOURCC": // and nothing else there, H.264 and Xvid neither
		return slices.Contains([]string{"DIVX", "H263", "WVC1"}, fourcc(t.Private))
	case "A_PCM/INT/LIT", "A_PCM/INT/BIG":
		return slices.Contains([]int{8, 16, 24, 32}, t.Depth)
	case "A_PCM/FLOAT/IEEE":
		return t.Depth == 32 || t.Depth == 64
	}
	return slices.Contains(mkvTaken, t.CodecID)
}

// mkvStops says that the reader gives up on the whole file at this track.
func mkvStops(t *mkv.Track) bool {
	if t.Private == nil {
		return slices.Contains(mkvNeedsPrivate, t.CodecID)
	}
	// VC-1 has to bring its sequence header behind the description.
	return t.CodecID == "V_MS/VFW/FOURCC" && fourcc(t.Private) == "WVC1" &&
		(len(t.Private) < 45 || !bytes.Contains(t.Private[40:len(t.Private)-1], []byte{0, 0, 1, 0x0F}))
}

// ---- MP4 (BoxParser), by the four letters of a track's description ----

var mp4Taken = map[mp4.Kind][]string{
	mp4.Video: {"avc1", "avc3", "encv", "m1v ", "mp4v", "hvc1", "hev1", "vvc1", "vvi1", "s263", "H263", "h263", "vp08", "vp09", "av01", "dvav", "dva1", "dvhe", "dvh1", "apv1", "dav1"},
	mp4.Audio: {"mp4a", "enca", "ac-3", "ec-3", "ac-4", "mlpa", "dtsc", "dtse", "dtsh", "dtsl", "dtsx", "samr", "sawb", "lpcm", "sowt", "twos", ".mp2", ".mp3", "mha1", "mhm1", "alac", "alaw", "ulaw", "Opus", "fLaC", "iamf", "ipcm", "fpcm"},
	mp4.Text:  {"TTML", "tx3g", "wvtt", "stpp", "c608", "mp4s", "text"},
}

func mp4Takes(t *mp4.Track) bool { return slices.Contains(mp4Taken[t.Kind], t.Tag) }

// ---- AVI (AviExtractor) and transport streams (TsExtractor), as ffprobe names them ----

// probedTakes says whether the reader of such a file finds a track in it. codec is ffprobe's name,
// letters its codec_tag_string, number its codec_tag: in AVI the picture's four letters and the
// number of the kind of sound, in a transport stream the stream type where nothing else names it.
// Containers that no screen is handed are not judged.
func probedTakes(container, kind, codec, letters, number string) bool {
	tag, err := strconv.ParseInt(number, 0, 64)
	if err != nil {
		tag = 0
	}
	switch container {
	case "avi":
		switch kind {
		case "video":
			return slices.Contains([]string{"H264", "avc1", "AVC1", "XVID", "xvid", "DIVX", "divx", "DX50", "FMP4", "3VID", "MP42", "MP43", "MJPG", "mjpg"}, letters)
		case "audio": // PCM, MP3, AAC, AC-3, DTS
			return slices.Contains([]int64{0x0001, 0x0055, 0x00ff, 0x2000, 0x2001}, tag)
		}
		return false
	case "mpegts":
		switch kind {
		case "video":
			return slices.Contains([]string{"h264", "hevc", "mpeg2video", "mpeg4"}, codec)
		case "audio":
			// Not the numbers that Blu-ray gives DTS, TrueHD and its Dolby Digital Plus.
			return slices.Contains([]string{"aac", "aac_latm", "mp1", "mp2", "mp3", "ac3", "eac3", "dts"}, codec) &&
				!slices.Contains([]int64{0x82, 0x83, 0x84, 0x85, 0x86, 0xa1, 0xa2}, tag)
		}
		return codec == "dvb_subtitle"
	}
	return true
}
