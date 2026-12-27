package copies

import "github.com/Exploitacious/tallylamp/internal/model"

// why is the reason the first copy of an order is the first, for a sentence such as "Plays now. It has
// surround sound." at is the place in the order's key where it differs from the second.
//
// The reason has to be true of this copy, not only of the rule that put it there: what is known by a
// label or not at all says so, and a copy in another language, or without one, is never said to be in a
// language that the person understands.
func why(at int, first, second *Choice, n int, w Wish, s Screen) string {
	f, seen := first.Facts, Picture(first.Facts) != Unknown
	if at > 5 && first.Way.Mode == "" {
		return "This screen can't play it."
	}
	switch at {
	case 0:
		return "You picked this one."
	case 1, 3:
		return whyLanguage(first, second, n, w)
	case 2:
		return "Another copy gave no picture a moment ago."
	case 4:
		return "Another copy was filmed in a cinema."
	case 5:
		switch {
		case second.Way.Mode != "" && first.Way.Convert == second.Way.Convert: // the next one is SD
			return whyPicture(first, second, w, s)
		case second.Way.Mode != "" && first.Way.Convert:
			return "It is converted for this screen, and still sharper than the next copy."
		case first.Way.Convert:
			return "It can be converted for this screen."
		case !seen:
			return "It should play on this screen as it is."
		case first.Way.Path == "sound converted" || f.HDR() && !s.HDR:
			return "Its picture needs no converting for this screen."
		}
		return "It plays on this screen as it is."
	case 6:
		return whyPicture(first, second, w, s)
	case 7:
		switch {
		case f.HDR():
			return "It has HDR, and this screen shows it."
		case s.HDR:
			return "Another copy has HDR, which would be lost here."
		case f != nil && f.Range == model.RangeSDR:
			return "It is made for screens without HDR, like this one."
		}
		return "Another copy has HDR, which this screen doesn't show."
	case 8:
		return "It has surround sound."
	case 9:
		seen := AsSeen(f, first.Way) // pictures are subtitles to a screen that shows them
		if burned(f, w.Languages) != "" && (w.Text == "" || has(seen, first.Tags, w.Text) != 0) {
			return "It has subtitles you can read, in the picture."
		}
		return [...]string{"It has the subtitles you want.", "Its label promises several subtitles.", "It may have the subtitles you want.", "It has the subtitles you want, but only as pictures."}[has(seen, first.Tags, w.Text)]
	case 10:
		return "It is in the house already."
	case 11:
		if f != nil && f.Kbps > 0 {
			return "The provider sends it fast enough."
		}
		return "Another copy needs more than the provider sends."
	case 12:
		if f != nil && len(f.Audio) > 0 && !first.Way.Convert {
			return "Its sound plays here as it is."
		}
		return "The sound of another copy has to be converted."
	}
	return "No other copy is better, as far as is known."
}

func whyLanguage(first, second *Choice, n int, w Wish) string {
	switch {
	case first.Lang == "" && n == 2:
		return "Its language isn't given, and the other one is in a language you don't understand."
	case first.Lang == "":
		return "Its language isn't given, and the others are in languages you don't understand."
	case first.Foreign: // the label says otherwise, or it would not be the first of these
		return "None is known to be in a language you understand, but this one is labelled with one."
	case understood(second.Lang, w.Languages):
		return "It is in the language you prefer."
	}
	return "It is in a language you understand."
}

func whyPicture(first, second *Choice, w Wish, s Screen) string {
	k, seen := shown(first.Copy, first.Way, s), Picture(first.Facts) != Unknown && Picture(second.Facts) != Unknown
	switch {
	case w.Picture == "save" && !seen:
		return "Its picture is probably smaller, which saves data as you prefer."
	case w.Picture == "save" && k <= HD:
		return "It has a small picture, which saves data as you prefer."
	case w.Picture == "save":
		return "Its picture is smaller than the next copy's, which saves data as you prefer."
	case w.Picture == "1080" && k != FullHD:
		return "You prefer Full HD, and this comes next."
	case w.Picture == "1080" && Picture(first.Facts) == Unknown:
		return "It is probably Full HD, which you prefer."
	case w.Picture == "1080":
		return "It is Full HD here, which you prefer."
	case !seen:
		return "It probably has a better picture than the next copy."
	}
	return "It has a better picture on this screen than the next copy."
}
