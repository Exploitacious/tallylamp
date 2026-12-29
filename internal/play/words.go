package play

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Every sentence about the line lives here and is tested against docs/LINE.md.
// The recorder uses the exported ones. To people the line is "the provider connection"
// and what plays on it "a stream": words_test.go and internal/words hold that.

// ---- somebody has it ----

const (
	sayOnlyOne     = "Tallylamp plays one stream from your provider at a time." // ours, whatever the account allows (rule T1)
	sayLittleOne   = "A child may be watching."
	sayAsk         = "Ask to switch"
	saySwitchNow   = "Switch now"
	sayWatchIt     = "Join stream"
	sayTellFree    = "Notify me when available"
	sayLetThem     = "Allow switch"
	sayKeep        = "Keep watching"
	sayStartNow    = "Start now"
	sayWhenIn      = "Start after saving"
	sayBringLater  = "Save to server later"
	sayRemind      = "Remind me"
	sayFromStart   = "Watch from beginning"
	sayLive        = "Watch live"
	sayStopRec     = "Stop recording"
	sayTellDone    = "Notify me when it ends"
	sayAgain       = "Try again"
	sayUnseen      = "The provider connection is busy. Tallylamp can't identify the other stream."
	sayDown        = "Can't reach the provider. Try again in a moment."
	sayStill       = "Still watching?"
	sayYes         = "Yes"
	sayKeepIt      = "Keep watching"
	saySkip        = "Skip"
	saySkipRec     = "Skip the recording"
	sayRecordIt    = "Start recording"
	sayNotNow      = "Not now"
	sayBlind       = "Other apps' streaming activity unavailable"
	sayFree        = "Nothing is streaming"
	sayPlaceHeld   = "Your place is saved."
	something      = "something"      // what somebody is not to know: "Noor is watching something"
	somethingElse  = "something else" // the same after another thing: "Noor switched to something else"
	anotherApp     = text.AnotherApp
	sayOpening     = "Opening"
	sayWaiting     = "Waiting for the provider"
	sayChanging    = "Switching streams"
	sayFirstBytes  = "Data received"
	sayPicture     = "Video started"
	sayNoPicture   = "No video received."
	sayOtherSource = "Trying another version"
	sayBackup      = "Trying the backup feed"
	sayOtherFeed   = "Try another feed"
	sayOnceMore    = "Trying once more"
	// Said while nothing has come yet, the first two after longer than this house's engine
	// usually takes. The second is when the engine, which is the server's own part, has only
	// now come back: the provider has nothing to do with that.
	slowProvider    = "The provider is slower than usual"
	sayWaking       = "Your server has only just started, so this may take longer"
	sayStillNothing = "Still waiting for the provider…"
	sayTakeBack     = "Switch back"

	sayOpenToDecide     = "Open Tallylamp to decide."
	sayRecordingNeedsIt = "A recording is using the provider connection. " + sayPlaceHeld
)

// ---- what ends a picture that is on ----

const (
	sayAnotherProfile = "Another profile is using this device."
	sayLockedNow      = "An adult locked this."
	sayForAdults      = "This title requires an adult profile."
	sayNextForAdults  = "The next program requires an adult profile."
)

// ---- a second picture, and the disk ----

const (
	sayNeedsLine     = "The provider connection is busy. Choose a video already saved on the server."
	sayFourPictures  = "This device can play up to four videos. Close one to add another."
	sayOneConversion = "The server is already converting a video. Choose one that plays without conversion."
	sayNoRoom        = "Server storage is almost full. You can rewind less live TV than usual."
)

// sayFeedGone is for a picture that lived off what another picture of its screen had, which has gone to something else.
func sayFeedGone(what string) string {
	return "The live stream for " + what + " ended. Playback stops when the live TV buffer runs out."
}

// NoteCatchup is on a recording that is waiting for the provider's archive.
const NoteCatchup = "Will be saved from catch-up when nothing is streaming"

// sayJoined names the screen or the other app somebody shares the picture with.
func sayJoined(v model.Viewer, what string) string {
	where := v.Where
	if v.External {
		where = text.InSentence(where)
	}
	return "Joined " + where + " on " + what
}
func sayIsOn(what, where string) string {
	if where == "" || where == anotherApp {
		return what + " is on in another app"
	}
	return what + " is on " + text.InSentence(where)
}
func sayWinding(at string) string         { return "Skipping to " + at }
func sayTaking(where string) string       { return "Taking over from " + text.InSentence(where) }
func sayAppHas(where, what string) string { return where + " is watching " + what }
func sayWatchToo(what string) string      { return "Watch " + what + " too" }
func saySwitchTo(what string) string      { return "Switch to " + what }
func sayWatch(what string) string         { return "Watch " + what }
func sayWants(name, what string) string   { return name + " wants to watch " + what }
func sayStillWatching(name string) string { return name + " is still watching." }

// sayNoStands is why there is no way to ask again yet.
func sayNoStands(name string, said bool) string {
	if said {
		return name + " declined the switch."
	}
	return name + " didn't respond. Wait before asking again."
}
func saySwitched(name, what string) string {
	return name + " switched to " + what + ". " + sayPlaceHeld
}

// sayOtherTab is for what another tab of the same browser took the place of: to the server both are one screen.
func sayOtherTab(what string) string {
	return "This device switched to " + what + " in another tab. " + sayPlaceHeld
}

// sayYouSwitched is for somebody's own other screen.
func sayYouSwitched(what, where string) string {
	return "You switched to " + what + " on " + where + ". " + sayPlaceHeld
}
func sayRestWaits(what, other string) string {
	return "The rest of " + what + " is waiting for " + other + " to finish."
}
func sayStopsKids(where string) string {
	if where == "" || where == anotherApp {
		return "Stops the children's show in the other app"
	}
	return "Stops the children's show on " + text.InSentence(where)
}

// sayPauses is the price of bringing a movie in while a channel is on. What it is paused
// for comes back from the reel; another app that shares the channel has none.
func sayPauses(what string, who model.Viewer, use model.LineUse) string {
	here, apps := company(who, use.Viewers)
	s := "auses " + what
	if len(here) > 0 {
		s += " for " + list(here)
	}
	if len(apps) > 0 {
		return "Stops " + list(apps) + ", and p" + s
	}
	return "P" + s
}

// sayGoesOnLater is on the button of a screen that comes first, over a recording that gives way to it.
const sayGoesOnLater = "Recording will resume when you stop watching"

func sayMayPause(who model.Viewer, use model.LineUse, noun string) string {
	here, _ := company(who, use.Viewers)
	switch {
	case len(here) == 0:
		return "The " + noun + " may pause"
	case len(here) > 1:
		return "The " + noun + " may pause for " + list(here)
	case here[0] == you:
		return "Your " + noun + " may pause"
	}
	return capital(possessive(here[0])) + " " + noun + " may pause"
}

func sayStillThere(what string) string { return "Still watching? " + what + " stops in 1 minute." }
func sayRecordingUntil(what string, part bool, at string) string {
	return SayRecording(what, part) + " until " + at
}

// sayHasToWait is under that: whoever pressed for another channel reads why it does not come.
func sayHasToWait(what string) string { return capital(what) + " has to wait until then." }

func sayComingIn(what string, who model.Viewer, use model.LineUse, left time.Duration) string {
	if what == something {
		what = capital(what) // it begins the sentence
	}
	s := what + " is still saving to the server"
	if here, _ := company(who, use.Viewers); len(here) > 0 {
		s += " for " + list(here)
	}
	if left > 0 {
		s += ", about " + Minutes(left) + " left"
	}
	return s
}

func sayNeeds(what string, takes time.Duration) string {
	if takes <= 0 {
		return what + " needs a few minutes to save to the server."
	}
	return what + " needs about " + Minutes(takes) + " to save to the server."
}

// sayStops names what somebody is about to stop. Other apps' screens read as things in
// the house ("the living room TV"), ours by their own name. Only ours keep a place, and the
// sentence does not promise it for the others.
func sayStops(who model.Viewer, use model.LineUse) string {
	var ours, apps []string
	mine, theirs := false, false
	for _, v := range use.Viewers {
		switch {
		case v.External:
			apps = once(apps, text.InSentence(v.Where))
		case v.Screen != "" && v.Screen == who.Screen: // it goes on, with something else
		default:
			ours = append(ours, v.Where)
			if own(who, v) {
				mine = true
			} else {
				theirs = true
			}
		}
	}
	for _, v := range use.Viewers { // two apps on one TV are one thing to whoever reads this
		if v.First && v.Screen != who.Screen {
			apps = slices.DeleteFunc(apps, func(a string) bool { return a == text.InSentence(v.Where) })
		}
	}
	stops := len(ours)
	ours = once(nil, ours...)
	n := len(ours) // one place to a name: what is named once is not spoken of as several
	s := "Stops " + list(slices.Concat(apps, ours))
	switch {
	case stops == 0:
		return s
	case len(apps) > 0 && len(ours) == 1:
		return s + ". " + ours[0] + " keeps its place."
	case len(apps) > 0:
		return s + ". " + list(ours) + " keep their places."
	case mine && !theirs && n <= 1:
		return s + "; your place is kept"
	case mine && !theirs:
		return s + "; your places are kept"
	case mine:
		return s + "; everybody's place is kept"
	case n <= 1:
		return s + "; their place is kept"
	}
	return s + "; their places are kept"
}

// sayEnds is what stopping the stream from the lamp ends: what sayStops names, and what goes on with nobody on it. A
// recording and a save to the server end with it, and nobody is "someone" where there is only that.
func sayEnds(who model.Viewer, use model.LineUse, what string) string {
	also := "recording " + what + "; what is recorded so far is kept"
	switch {
	case use.Use == model.UseFetch:
		also = "saving " + what + " to the server; what has arrived stays"
	case use.Use != model.UseRecording:
		return sayStops(who, use)
	}
	if len(use.Viewers) == 0 {
		return "Stops " + also
	}
	return strings.TrimSuffix(sayStops(who, use), ".") + ". Also stops " + also
}

// sayStopNow is on the button that a second press makes final, so that nobody ends what
// small children watch on the TV with a thumb that was only passing.
func sayStopNow(apps []string) string { return "Stop " + list(apps) + " now" }

// sayWatching: "Mila is watching Bake Off on Kitchen iPad", "You and Mila are watching ESPN".
func sayWatching(who model.Viewer, use model.LineUse, what string) string {
	vs := others(who, use.Viewers)
	here, apps := company(who, vs)
	if len(here) == 0 && len(apps) == 1 {
		return sayAppHas(appOf(vs), what)
	}
	names := once(here, apps...)
	where := places(vs)
	s := capital(list(names)) + " is watching " + what
	switch {
	case len(names) == 1 && names[0] == you:
		return "You're watching " + what + " on " + list(where)
	case len(names) == 1 && len(where) == 1 && names[0] == text.InSentence(where[0]): // a TV that comes first, and nobody knows who sits there
		return sayAppHas(where[0], what)
	case len(names) != 1:
		s = capital(list(names)) + " are watching " + what
	}
	// Somebody without a name goes by their screen's, which is not said twice.
	if len(names) == 1 && len(where) == 1 && names[0] != where[0] {
		s += " on " + where[0]
	}
	return s
}

// ---- taken from the TV ----

const (
	sayGiveBack    = "Return connection"
	sayHasNotAsked = "No new requests from that device."
	sayCantTell    = "Tallylamp can't tell whether the other device is still waiting."
)

// appName is an app's device at the beginning of a sentence.
func appName(where string) string { return cmp.Or(where, anotherApp) }

// sayWantsThere is about a press on a screen of ours, which is a person for sure.
func sayWantsThere(what string) string {
	if what == "" {
		return "Someone on that device wants to start a stream."
	}
	return "Someone on that device wants to watch " + what + "."
}

// sayTakenHere is told to the TV itself, where what it asks for is kept from it. until is the
// program it was taken for, "" when nobody knows which.
func sayTakenHere(until string) string {
	if until == "" {
		return "Another device is temporarily using this connection."
	}
	return "Another device is using this connection until " + until + " ends."
}

func sayWaits(where string) string        { return appName(where) + " is waiting" }
func sayWaitsForLine(where string) string { return sayWaits(where) + " to stream." }
func sayTakenFrom(where string) string {
	return "Playback on " + text.InSentence(where) + " was interrupted."
}
func sayAsked(at string) string { return "Last request at " + at + "." }

func sayAsksFor(what string) string {
	if what == "" {
		return "It keeps trying to stream while the connection is busy."
	}
	return "It keeps trying to play " + what + " while the connection is busy."
}

// sayTimeIsUp asks whoever took the line whether they still watch.
func sayTimeIsUp(what, where string, waits bool) string {
	s := sayTakenFrom(where)
	if waits {
		s = sayWaitsForLine(where)
	}
	if what != "" {
		return what + " is over. " + s
	}
	return s
}

func sayGaveBack(name, where string) string {
	return name + " returned the connection to " + text.InSentence(where) + ". " + sayPlaceHeld
}

// sayYours is for the TV when it gets the line back.
func sayYours(name, what string) string {
	return name + " released the connection. " + what + " can start now."
}

func sayGetsItNow(where string) string { return appName(where) + " can stream again." }
func sayGetsItLater(where, what string) string {
	return appName(where) + " has priority again. " + what + " will continue from the buffer."
}

func sayNotComing(what string) string { return what + " is temporarily unavailable." }
func sayWillTell(what string) string  { return "We'll notify you when " + what + " ends." }
func sayWillBring(what string) string {
	return what + " will save to the server when nothing is streaming. We'll notify you when it's ready."
}

func sayWillStart(what, after string, left time.Duration) string {
	if left <= 0 {
		return what + " will start when " + after + " finishes saving."
	}
	return what + " will start when " + after + " finishes saving, in about " + Minutes(left) + "."
}

func sayNowFree(what, before string) string {
	return capital(before) + " is done. " + what + " can start now."
}
func sayIsIn(what string) string { return what + " is saved on the server." }
func sayNextStarts(what, before string) string {
	return capital(before) + " is saved on the server. " + what + " starts in 20 seconds."
}
func sayRestComes(what string) string { return "Saving the rest of " + what + " to the server." }

// ---- the lamp ----

// The lamp says what it can about a thing without a name, and never prints a hole.
func sayLamp(where, what string) string {
	return cmp.Or(where, anotherApp) + ": " + cmp.Or(strings.TrimSpace(what), something)
}

func sayBringing(what string, left time.Duration) string {
	s := "Saving " + cmp.Or(strings.TrimSpace(what), something) + " to server"
	if left > 0 {
		s += ", " + Minutes(left) + " left"
	}
	return s
}

// ---- recordings ----

// SayRecording is the lamp, and the start of the sheet. part: it keeps only a part of what the channel shows.
func SayRecording(what string, part bool) string {
	say := "Recording "
	if part {
		say += "part: "
	}
	return say + cmp.Or(strings.TrimSpace(what), something)
}

// SayRecordingTookOver is for the screen a must-have recording stops.
func SayRecordingTookOver(what string, part bool, until string) string {
	return sayRecordingUntil(what, part, until) + ". " + sayPlaceHeld
}

func sayRecordingDue(what, at, channel, watching string) string {
	if channel == "" {
		return "A recording starts at " + at + ". You're watching " + watching + "."
	}
	return what + " records at " + at + " on " + channel + ". You're watching " + watching + "."
}

func sayRecordingDueApp(what, at, where string) string {
	if what == "" {
		return "A recording starts at " + at + ", but " + text.InSentence(where) + " is streaming."
	}
	return what + " records at " + at + ", but " + text.InSentence(where) + " is streaming."
}

func saySwitchAt(channel, at string) string { return "Switch to " + channel + " at " + at }

// ---- copies of a film ----

func sayNotComingIn(what, lang string) string {
	return what + " is temporarily unavailable in " + lang + "."
}

// sayOtherCopies: "Two more copies, in French and Bulgarian." Empty when there are none.
func sayOtherCopies(n int, langs []string) string {
	if n == 0 {
		return ""
	}
	s := "One other version"
	if n > 1 {
		s = countOf(n) + " other versions"
	}
	langs = slices.DeleteFunc(slices.Clone(langs), func(l string) bool { return l == "" })
	switch len(langs) {
	case 0:
		return s + "."
	case 1, 2, 3, 4:
		return s + ", in " + list(langs) + "."
	}
	return s + ", in " + strings.Join(langs[:3], ", ") + fmt.Sprintf(" and %d other languages.", len(langs)-3)
}

// saySpeaks is for a copy that was opened and is in another language than its label says; label
// is empty when it doesn't say.
func saySpeaks(what, label string, langs []string) string {
	if label == "" {
		return what + " is in " + either(langs) + "."
	}
	return what + " is labeled " + label + ", but its audio is " + either(langs) + "."
}

func sayPlayIn(lang string, another bool) string {
	switch {
	case lang == "":
		return "Play another version"
	case another:
		return "Play another version in " + lang
	}
	return "Play in " + lang
}

func countOf(n int) string {
	names := []string{"No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten"}
	if n < len(names) {
		return names[n]
	}
	return strconv.Itoa(n)
}

// ---- pieces ----

// Minutes is a length of time as people say it, "4 minutes".
func Minutes(d time.Duration) string {
	n := int(math.Ceil(d.Minutes()))
	if n <= 1 {
		return "1 minute"
	}
	return fmt.Sprint(n, " minutes")
}

// Mark stands around a moment that a sentence leaves in place of a time of day, for an app that writes it on its own clock
// (docs/API.md, "Times in sentences"). No name holds it.
const Mark = "\x1f"

// Stamp is a moment as such a sentence holds it.
func Stamp(at time.Time) string { return Mark + strconv.FormatInt(at.Unix(), 10) + Mark }

// Clock is a time of day as the person has it, "7:00 PM" or "19:00". Without the PM a time that
// is written into a sentence cannot be told from the morning one.
func Clock(t time.Time, h24 bool) string {
	if h24 {
		return t.Format("15:04")
	}
	return t.Format("3:04 PM")
}

func possessive(name string) string {
	if strings.HasSuffix(name, "s") {
		return name + "'"
	}
	return name + "'s"
}

// you is how a sentence calls the person it is for.
const you = "you"

// own: v is the same person on another screen. On one that always comes first nobody knows that: it stands where
// the whole house sits, on whoever's profile it was left.
func own(who, v model.Viewer) bool {
	return who.Profile != "" && v.Profile == who.Profile && !who.First && !v.First
}

// called is what somebody is told v is called: their name, or the screen's when all that is known of who
// sits there is that it goes by the reader's own profile.
func called(who, v model.Viewer) string {
	if v.First && who.Profile != "" && v.Profile == who.Profile {
		return v.Where
	}
	return cmp.Or(v.Name, v.Where)
}

// others are the viewers without the screen the sentence is for.
func others(who model.Viewer, vs []model.Viewer) []model.Viewer {
	return slices.DeleteFunc(slices.Clone(vs), func(v model.Viewer) bool { return v.Screen != "" && v.Screen == who.Screen })
}

// company is who is watching, as who is told of it: themselves first, then the people,
// and apart from them the devices of other apps, as they stand inside a sentence.
func company(who model.Viewer, vs []model.Viewer) (here, apps []string) {
	for _, v := range others(who, vs) {
		switch {
		case v.External:
			apps = once(apps, text.InSentence(v.Where))
		case own(who, v):
			if !slices.Contains(here, you) {
				here = slices.Insert(here, 0, you)
			}
		case called(who, v) != v.Name && v.First:
			here = once(here, text.InSentence(v.Where))
		default:
			here = once(here, called(who, v))
		}
	}
	return here, apps
}

// appOf is the first other app among the viewers, by its own name.
func appOf(vs []model.Viewer) string {
	for _, v := range vs {
		if v.External && v.Where != "" {
			return v.Where
		}
	}
	return anotherApp
}

func places(vs []model.Viewer) []string {
	var out []string
	for _, v := range vs {
		if !v.External {
			out = once(out, v.Where)
		}
	}
	return out
}

// once adds the names that are not there yet.
func once(names []string, more ...string) []string {
	for _, n := range more {
		if n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// either is list for one of several things.
func either(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " or " + names[n-1]
	}
	return list(names)
}

func list(names []string) string {
	switch n := len(names); n {
	case 0:
		return "someone"
	case 1:
		return names[0]
	default:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
}
