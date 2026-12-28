package copies

import "github.com/Exploitacious/tallylamp/internal/model"

// why is the reason the first copy of an order is the first, for a sentence such as "Selected by default.
// Includes surround audio." at is the place in the order's key where it differs from the second.
//
// The reason has to be true of this copy, not only of the rule that put it there: what is known by a
// label or not at all says so, and a copy in another language, or without one, is never said to be in a
// language that the person understands.
func why(at int, first, second *Choice, n int, w Wish, s Screen) string {
	f, seen := first.Facts, Picture(first.Facts) != Unknown
	if at > 5 && first.Way.Mode == "" {
		return "This device can't play this version."
	}
	switch at {
	case 0:
		return "You selected this version."
	case 1, 3:
		return whyLanguage(first, second, n, w)
	case 2:
		return "Another version recently failed to play."
	case 4:
		return "Another version was recorded in a movie theater."
	case 5: // their subtitles, unless the next one does not play at all
		if second.Way.Mode != "" {
			return whyText(first, w)
		}
		fallthrough
	case 6:
		switch {
		case second.Way.Mode != "" && first.Way.Convert == second.Way.Convert: // the next one is SD
			return whyPicture(first, second, w, s)
		case second.Way.Mode != "" && first.Way.Convert:
			return "This version looks sharper on this device, even after conversion."
		case first.Way.Convert:
			return "The server can convert this version for your device."
		case !seen:
			return "This version should play without conversion."
		case first.Way.Path == "audio converted" || f.HDR() && !s.HDR:
			return "The video plays without conversion."
		}
		return "Plays without conversion."
	case 7:
		return whyPicture(first, second, w, s)
	case 8:
		switch {
		case f.HDR():
			return "Your device supports this version's HDR format."
		case s.HDR:
			return "Another version would lose HDR during playback."
		case f != nil && f.Range == model.RangeSDR:
			return "This version is made for screens without HDR, like yours."
		}
		return "Your screen can't show the other version's HDR."
	case 9:
		return "Includes surround audio."
	case 10:
		return whyText(first, w)
	case 11:
		return "Already saved on the server."
	case 12:
		if f != nil && f.Kbps > 0 {
			return "The provider sends this version fast enough."
		}
		return "The provider is too slow for another version."
	case 13:
		if f != nil && len(f.Audio) > 0 && !first.Way.Convert {
			return "Audio plays without conversion."
		}
		return "Another version requires audio conversion."
	}
	return "Best match based on available information."
}

// whyText says what the first one has of subtitles, where that put it there.
func whyText(first *Choice, w Wish) string {
	f := first.Facts
	seen := AsSeen(f, first.Way) // pictures are subtitles to a screen that shows them
	if burned(f, w.Languages) != "" && (w.Text == "" || has(seen, first.Tags, w.Text) != 0) {
		return "Subtitles in a preferred language are built into the video."
	}
	return [...]string{"Includes your preferred subtitles.", "The provider lists multiple subtitle languages.", "Your preferred subtitles may be available.", "Your preferred subtitles are available only as images.", "Best match based on available information."}[has(seen, first.Tags, w.Text)]
}

func whyLanguage(first, second *Choice, n int, w Wish) string {
	switch {
	case first.Lang == "" && n == 2:
		return "Language unknown. The other version doesn't match your preferred languages."
	case first.Lang == "":
		return "Language unknown. The other versions don't match your preferred languages."
	case first.Foreign: // the label says otherwise, or it would not be the first of these
		return "None is confirmed in your languages, but this version is labeled with one."
	case understood(second.Lang, w.Languages):
		return "Matches your first preferred language."
	}
	return "Matches a preferred language."
}

func whyPicture(first, second *Choice, w Wish, s Screen) string {
	k, seen := shown(first.Copy, first.Way, s), Picture(first.Facts) != Unknown && Picture(second.Facts) != Unknown
	switch {
	case w.Picture == "save" && !seen:
		return "This version may use less data."
	case w.Picture == "save" && k <= HD:
		return "This lower resolution saves data."
	case w.Picture == "save":
		return "This version uses less data than the next one."
	case w.Picture == "1080" && k != FullHD:
		return "Closest available match to your 1080p preference."
	case w.Picture == "1080" && Picture(first.Facts) == Unknown:
		return "Likely matches your 1080p preference."
	case w.Picture == "1080":
		return "Plays in 1080p on this device."
	case !seen:
		return "This version likely has better video quality."
	}
	return "This version looks sharper on this device."
}
