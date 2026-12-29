package play

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// TestWordsAreThoseOfTheDoc: every sentence, filled in with the names the page
// uses, has to be on the page, letter for letter.
func TestWordsAreThoseOfTheDoc(t *testing.T) {
	b, err := os.ReadFile("../../docs/LINE.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(b), "*", "")
	living := model.Viewer{Name: "Living room TV", Where: "Living room TV", External: true}
	tv := model.LineUse{Viewers: []model.Viewer{living}}
	kitchen := model.LineUse{Viewers: []model.Viewer{mila}}
	tv0 := model.Viewer{Profile: "p1", Name: "Sam", Screen: "tv", Where: "Living room TV", Adult: true, First: true}
	first := model.LineUse{Viewers: []model.Viewer{tv0}}
	seven := time.Date(2026, 1, 2, 19, 0, 0, 0, time.UTC)
	for name, say := range map[string]string{
		"joined":         sayJoined(living, "ESPN"),
		"app has it":     sayAppHas("Living room TV", "ESPN"),
		"only one":       sayOnlyOne,
		"watch too":      sayWatchToo("ESPN"),
		"switch to":      saySwitchTo("CNN"),
		"stops app":      sayStops(sam, tv),
		"tell me":        sayTellFree,
		"watching":       sayWatching(sam, kitchen, "Bake Off"),
		"watch it too":   sayWatchIt,
		"ask":            sayAsk,
		"switch now":     saySwitchNow,
		"stops screen":   sayStops(sam, kitchen),
		"wants":          sayWants("Sam", "CNN"),
		"let them":       sayLetThem,
		"keep":           sayKeep,
		"still":          sayStillWatching("Mila"),
		"switched":       saySwitched("Sam", "CNN"),
		"other tab":      sayOtherTab("CNN"),
		"ends recording": sayEnds(sam, model.LineUse{Use: model.UseRecording}, "Jeopardy"),
		"and recording":  sayEnds(sam, model.LineUse{Use: model.UseRecording, Viewers: kitchen.Viewers}, "Jeopardy"),
		"ends saving":    sayEnds(sam, model.LineUse{Use: model.UseFetch}, "Dune"),
		"coming in":      sayComingIn("Dune", sam, kitchen, 3*time.Minute),
		"when it's in":   sayWhenIn,
		"start now":      sayStartNow,
		"may pause":      sayMayPause(sam, kitchen, "movie"),
		"rest waits":     sayRestWaits("Dune", "ESPN"),
		"remind":         sayRemind,
		"needs":          sayNeeds("Dune", 4*time.Minute),
		"bring later":    sayBringLater,
		"pauses":         sayPauses("ESPN", sam, kitchen),
		"recording due":  sayRecordingDue("Jeopardy", Clock(seven, false), "ABC", "ESPN"),
		"switch at":      saySwitchAt("ABC", Clock(seven, false)),
		"skip recording": saySkipRec,
		"catch-up":       NoteCatchup,
		"due, app":       sayRecordingDueApp("Jeopardy", Clock(seven, false), "Living room TV"),
		"record it":      sayRecordIt,
		"stop it now":    confirmOf(sam, tv),
		"skip":           saySkip,
		"recording":      SayRecording("Jeopardy", true),
		"until":          sayRecordingUntil("Jeopardy", false, Clock(seven.Add(32*time.Minute), false)),
		"has to wait":    sayHasToWait("CNN"),
		"from the start": sayFromStart,
		"live":           sayLive,
		"stop recording": sayStopRec,
		"tell me done":   sayTellDone,
		"unseen":         sayUnseen,
		"again":          sayAgain,
		"down":           sayDown,
		"still there":    sayStillThere("ESPN"),
		"keep it":        sayKeepIt,
		"still watching": sayStill,
		"yes":            sayYes,
		"film on the TV": sayIsOn("Otter Lane S1 E1", "Living room TV"),
		"little one":     sayLittleOne,
		"kids' show":     sayStopsKids("Living room TV"),
		"taking over":    sayTaking("Living room TV"),
		"waiting":        sayWaiting,
		"changing":       sayChanging,
		"winding":        sayWinding(Clock(seven, false)),
		"slow":           slowProvider,
		"very slow":      sayStillNothing,
		"just started":   sayWaking,
		"once more":      sayOnceMore,
		"backup":         sayBackup,
		"another copy":   sayOtherSource,
		"other feed":     sayOtherFeed,
		"no English":     sayNotComingIn("12 Strong", "English"),
		"other copies":   sayOtherCopies(2, []string{"French", "Bulgarian"}),
		"in French":      sayPlayIn("French", false),

		"first took it":       saySwitched("Living room TV", "CNN"),
		"another first":       saySwitched("Bedroom TV", "CNN"),
		"take it back":        sayTakeBack,
		"stops the first":     sayStops(sam, first),
		"stop it now, first":  confirmOf(sam, first),
		"first has it, own":   sayWatching(sam, first, "ESPN"),
		"first has it":        sayWatching(ada, model.LineUse{Viewers: []model.Viewer{{Profile: "p2", Name: "Mila", Where: "Living room TV", First: true}}}, "Bake Off"),
		"goes on later":       sayGoesOnLater,
		"taken here":          sayTakenHere("News at Nine"),
		"taken from":          sayTakenFrom("Living room TV"),
		"waits":               sayWaits("Living room TV"),
		"wants there":         sayWantsThere("Tumble"),
		"gave back":           strings.TrimSuffix(sayGaveBack("Sam", "Living room TV"), " "+sayPlaceHeld),
		"yours":               sayYours("Sam", "ESPN"),
		"time is up":          sayTimeIsUp("News at Nine", "Living room TV", true),
		"stops the phone":     sayStops(tv0, model.LineUse{Viewers: []model.Viewer{sam}}),
		"due, first":          sayRecordingDueApp("Jeopardy", Clock(seven, false), "Living room TV"),
		"another box's app":   sayAppHas("Guest room TV", "ESPN"),
		"switch, over a tape": saySwitchTo("CNN"),
		"second needs line":   sayNeedsLine,
		"four pictures":       sayFourPictures,
		"one conversion":      sayOneConversion,
		"feed gone":           sayFeedGone("ESPN"),
		"no room":             sayNoRoom,
	} {
		if !strings.Contains(doc, say) {
			t.Errorf("%s: %q is not in docs/LINE.md", name, say)
		}
	}
}

// TestSentencesReadAloud is every sentence that names people, screens or the TV, finished, in
// the combinations a household comes to: one, two or three watching, a grown-up or a child,
// another app with a name or without. Read them aloud before you change one.
func TestSentencesReadAloud(t *testing.T) {
	app := func(name string) model.Viewer { return model.Viewer{Name: name, Where: name, External: true} }
	living, tv, stranger, shield := app("Living room TV"), app("The TV"), app("Another app"), app("Samsung TV")
	noor := model.Viewer{Profile: "p3", Name: "Noor", Screen: "phone", Where: "Noor's phone", Adult: true}
	sofa := model.Viewer{Profile: "p1", Name: "Sam", Screen: "sofa", Where: "Sofa", Adult: true} // Sam's other screen
	mila2, sofa2, theirSofa := mila, sofa, mila
	mila2.Screen, sofa2.Screen, theirSofa.Screen, theirSofa.Where = "kitchen-2", "sofa-2", "sofa-3", sofa.Where
	use := func(vs ...model.Viewer) model.LineUse { return model.LineUse{Viewers: vs} }
	// A TV that always comes first, on the profile it was left on.
	den := model.Viewer{Profile: "p1", Name: "Sam", Screen: "den", Where: "Living room TV", Adult: true, First: true}
	roku := model.Viewer{Profile: "p3", Name: "Noor", Screen: "roku", Where: "Roku", First: true}
	for _, c := range [][2]string{
		// Who is watching, told to Sam at the desk.
		{sayWatching(sam, use(mila), "ESPN"), "Mila is watching ESPN on Kitchen iPad"},
		{sayWatching(sam, use(mila, noor), "ESPN"), "Mila and Noor are watching ESPN"},
		{sayWatching(sam, use(mila, noor, living), "ESPN"), "Mila, Noor and the living room TV are watching ESPN"},
		{sayWatching(sam, use(mila, tv), "ESPN"), "Mila and the TV are watching ESPN"},
		{sayWatching(sam, use(tv, mila), "ESPN"), "Mila and the TV are watching ESPN"},
		{sayWatching(sam, use(mila, stranger), "ESPN"), "Mila and the other app are watching ESPN"},
		{sayWatching(sam, use(sofa), "ESPN"), "You're watching ESPN on Sofa"},
		{sayWatching(sam, use(sofa, mila), "ESPN"), "You and Mila are watching ESPN"},
		{sayWatching(sam, use(mila, sofa, tv), "ESPN"), "You, Mila and the TV are watching ESPN"},
		{sayWatching(sam, use(sam, mila), "ESPN"), "Mila is watching ESPN on Kitchen iPad"}, // Sam knows about this screen
		{sayWatching(sam, use(mila), something), "Mila is watching something on Kitchen iPad"},
		{sayWatching(sam, use(tv), "ESPN"), "The TV is watching ESPN"},
		{sayAppHas("The TV", "ESPN"), "The TV is watching ESPN"},
		{sayAppHas("Another app", "ESPN"), "Another app is watching ESPN"},
		{sayAppHas("Samsung TV", "ESPN"), "Samsung TV is watching ESPN"},
		{sayIsOn("Otter Lane S1 E1", "The TV"), "Otter Lane S1 E1 is on the TV"},
		{sayIsOn("Otter Lane S1 E1", "Mila's phone"), "Otter Lane S1 E1 is on Mila's phone"},
		{sayIsOn("Otter Lane S1 E1", "Another app"), "Otter Lane S1 E1 is on in another app"},
		{sayStillWatching("Mila"), "Mila is still watching."},

		// What a press costs. Only screens here keep a place.
		{sayStops(sam, use(mila)), "Stops Kitchen iPad; their place is kept"},
		{sayStops(sam, use(mila, noor)), "Stops Kitchen iPad and Noor's phone; their places are kept"},
		{sayStops(sam, use(sofa)), "Stops Sofa; your place is kept"},
		{sayStops(sam, use(sofa, mila)), "Stops Sofa and Kitchen iPad; everybody's place is kept"},
		{sayStops(sam, use(sam, mila)), "Stops Kitchen iPad; their place is kept"},
		{sayStops(sam, use(living)), "Stops the living room TV"},
		{sayStops(sam, use(tv)), "Stops the TV"},
		{sayStops(sam, use(stranger)), "Stops the other app"},
		{sayStops(sam, use(app(""))), "Stops the other app"},
		{sayStops(sam, use(shield)), "Stops the Samsung TV"},
		{sayStops(sam, use(app("Mila's phone"))), "Stops Mila's phone"},
		{sayStops(sam, use(app("TV upstairs"))), "Stops the TV upstairs"},
		{sayStops(sam, use(app("Dispatcharr recording"))), "Stops the Dispatcharr recording"},
		{sayStops(sam, use(tv, mila)), "Stops the TV and Kitchen iPad. Kitchen iPad keeps its place."},
		{sayStops(sam, use(living, mila, noor)), "Stops the living room TV, Kitchen iPad and Noor's phone. Kitchen iPad and Noor's phone keep their places."},
		{sayStops(sam, use(tv, living)), "Stops the TV and the living room TV"},
		// Two devices of one name are named once, so their places are not spoken of as several.
		{sayStops(sam, use(mila, mila2)), "Stops Kitchen iPad; their place is kept"},
		{sayStops(sam, use(sofa, sofa2)), "Stops Sofa; your place is kept"},
		{sayStops(sam, use(sofa, theirSofa)), "Stops Sofa; everybody's place is kept"},
		{sayStops(sam, use(tv, mila, mila2)), "Stops the TV and Kitchen iPad. Kitchen iPad keeps its place."},
		{confirmOf(sam, use(tv)), "Stop the TV now"},
		{confirmOf(sam, use(mila, living)), "Stop the living room TV now"},
		{confirmOf(sam, use(mila)), ""}, // she can be asked, and keeps her place
		{sayStopsKids("Living room TV"), "Stops the children's show on the living room TV"},
		{sayStopsKids("The TV"), "Stops the children's show on the TV"},
		{sayStopsKids("Another app"), "Stops the children's show in the other app"},

		// A screen that comes first is called by its name where its profile is the reader's own.
		{sayWatching(sam, use(den), "ESPN"), "Living room TV is watching ESPN"},
		{sayWatching(noor, use(den), "ESPN"), "Sam is watching ESPN on Living room TV"},
		{sayWatching(sam, use(mila, den), "ESPN"), "Mila and the living room TV are watching ESPN"},
		{sayWatching(sam, use(den, living), "ESPN"), "Living room TV is watching ESPN"}, // both its apps
		{sayStops(sam, use(den, living)), "Stops Living room TV; their place is kept"},
		{sayStops(sam, use(den, tv)), "Stops the TV and Living room TV. Living room TV keeps its place."},
		{sayWatching(den, use(sam), "ESPN"), "Sam is watching ESPN on Desk"}, // nobody knows that it is Sam who sits there
		{sayStillWatching(called(sam, den)), "Living room TV is still watching."},
		{sayStillWatching(called(noor, den)), "Sam is still watching."},
		{sayNoStands(called(sam, den), true), "Living room TV declined the switch."},
		{sayNoStands("Mila", false), "Mila didn't respond. Wait before asking again."},
		{sayStillThere("ESPN"), "Still watching? ESPN stops in 1 minute."},
		{sayStops(sam, use(den)), "Stops Living room TV; their place is kept"},
		{sayStops(sam, use(den, sofa)), "Stops Living room TV and Sofa; everybody's place is kept"},
		{confirmOf(sam, use(den)), "Stop the living room TV now"},
		{confirmOf(sam, use(mila, roku)), "Stop the Roku now"},
		{confirmOf(sam, use(tv, den)), "Stop the TV and the living room TV now"},
		{confirmOf(den, use(mila, roku, living)), ""}, // there the sheet was the question
		{sayPauses("ESPN", sam, use(den)), "Pauses ESPN for the living room TV"},
		{sayMayPause(sam, use(den), "movie"), "The living room TV's movie may pause"},
		{sayComingIn("Dune", sam, use(den), 0), "Dune is still saving to the server for the living room TV"},
		{sayTakenHere(""), "Another device is temporarily using this connection."},
		{sayTakenHere("News at Nine"), "Another device is using this connection until News at Nine ends."},
		{sayWantsThere(""), "Someone on that device wants to start a stream."},
		{sayWantsThere("Tumble"), "Someone on that device wants to watch Tumble."},
		{sayAsksFor(""), "It keeps trying to stream while the connection is busy."},
		{sayAsksFor("Tumble"), "It keeps trying to play Tumble while the connection is busy."},
		{sayAsked("7:42 PM"), "Last request at 7:42 PM."},
		{sayTimeIsUp("", "Roku", true), "Roku is waiting to stream."},
		{sayTimeIsUp("News at Nine", "Roku", false), "News at Nine is over. Playback on the Roku was interrupted."},
		{sayTakenFrom("Roku"), "Playback on the Roku was interrupted."},
		{sayYours("Tallylamp", "ESPN"), "Tallylamp released the connection. ESPN can start now."},
		{sayGaveBack("Sam", "Living room TV"), "Sam returned the connection to the living room TV. Your place is saved."},
		{sayGetsItNow("Living room TV"), "Living room TV can stream again."},
		{sayGetsItLater("", "Dune"), "Another app has priority again. Dune will continue from the buffer."},

		// Movies on their way in.
		{sayMayPause(sam, use(mila), "movie"), "Mila's movie may pause"},
		{sayMayPause(sam, use(model.Viewer{Profile: "p4", Name: "Jess", Where: "Tablet"}), "show"), "Jess' show may pause"},
		{sayMayPause(sam, use(sofa), "movie"), "Your movie may pause"},
		{sayMayPause(sam, use(mila, sofa), "movie"), "The movie may pause for you and Mila"},
		{sayMayPause(sam, use(), "movie"), "The movie may pause"},
		{sayComingIn("Dune", sam, use(mila), 20*time.Second), "Dune is still saving to the server for Mila, about 1 minute left"},
		{sayComingIn("Dune", sam, use(sofa), 0), "Dune is still saving to the server for you"},
		{sayComingIn("Dune", sam, use(), 0), "Dune is still saving to the server"},
		{sayPauses("ESPN", sam, use(mila)), "Pauses ESPN for Mila"},
		{sayPauses("ESPN", sam, use(mila, sofa)), "Pauses ESPN for you and Mila"},
		{sayPauses("ESPN", sam, use(mila, tv)), "Stops the TV, and pauses ESPN for Mila"},
		{sayNeeds("Dune", 0), "Dune needs a few minutes to save to the server."},
		{sayNeeds("Dune", 4*time.Minute), "Dune needs about 4 minutes to save to the server."},
		{sayRestWaits("Dune", holding{channel: something}.heard()), "The rest of Dune is waiting for something else to finish."},

		// Afterwards.
		{saySwitched("Noor", "CNN"), "Noor switched to CNN. Your place is saved."},
		{saySwitched("Noor", somethingElse), "Noor switched to something else. Your place is saved."},
		{saySwitched("The TV", "Tumble"), "The TV switched to Tumble. Your place is saved."},
		{saySwitched("Another app", somethingElse), "Another app switched to something else. Your place is saved."},
		{sayYouSwitched("CNN", "Desk"), "You switched to CNN on Desk. Your place is saved."},
		{sayJoined(mila, "ESPN"), "Joined Kitchen iPad on ESPN"},
		{sayJoined(tv, "ESPN"), "Joined the TV on ESPN"},
		{sayJoined(stranger, "ESPN"), "Joined the other app on ESPN"},
		{sayTaking("The TV"), "Taking over from the TV"},
		{sayTaking("Another app"), "Taking over from the other app"},
		{sayWillTell("the TV"), "We'll notify you when the TV ends."},
		{sayWillBring("Dune"), "Dune will save to the server when nothing is streaming. We'll notify you when it's ready."},
		{sayWillStart("Dune", "Heat", 0), "Dune will start when Heat finishes saving."},
		{sayWillStart("Dune", "Heat", 3*time.Minute), "Dune will start when Heat finishes saving, in about 3 minutes."},
		{sayIsIn("Dune"), "Dune is saved on the server."},
		{sayNextStarts("Dune", "heat"), "Heat is saved on the server. Dune starts in 20 seconds."},
		{sayRestComes("Dune"), "Saving the rest of Dune to the server."},
		{sayNotComing("Heat"), "Heat is temporarily unavailable."},
		{sayNowFree("CNN", "the TV"), "The TV is done. CNN can start now."},

		// Recordings.
		{SayRecording("Jeopardy", false), "Recording Jeopardy"},
		{SayRecording("Last fifteen minutes", true), "Recording part: Last fifteen minutes"},
		{sayRecordingDueApp("Jeopardy", "7:00 PM", "The TV"), "Jeopardy records at 7:00 PM, but the TV is streaming."},
		{sayRecordingDueApp("", "19:00", "The TV"), "A recording starts at 19:00, but the TV is streaming."},
		{sayRecordingDueApp("Jeopardy", "7:00 PM", "Another app"), "Jeopardy records at 7:00 PM, but the other app is streaming."},
		{SayRecordingTookOver("Jeopardy on ABC", false, "7:32 PM"), "Recording Jeopardy on ABC until 7:32 PM. Your place is saved."},
		{SayRecordingTookOver("ABC", true, "7:32 PM"), "Recording part: ABC until 7:32 PM. Your place is saved."},

		// The lamp, and times.
		{sayLamp("The TV", "ESPN"), "The TV: ESPN"},
		{sayFeedGone("ESPN"), "The live stream for ESPN ended. Playback stops when the live TV buffer runs out."},
		{sayBringing("Dune", 4*time.Minute), "Saving Dune to server, 4 minutes left"},
		{sayBringing("Dune", 10*time.Second), "Saving Dune to server, 1 minute left"},
		{sayBringing("Dune", 0), "Saving Dune to server"},
		{sayBringing(" ", 10*time.Second), "Saving something to server, 1 minute left"}, // never "Saving  to server"
		{sayLamp("", ""), "Another app: something"},
		{SayRecording("", false), "Recording something"},
		{sayOtherCopies(1, []string{"French"}), "One other version, in French."},
		{sayOtherCopies(12, []string{"French", "German", "Polish", "Dutch", "Czech"}), "12 other versions, in French, German, Polish and 2 other languages."},
		{sayOtherCopies(2, []string{""}), "Two other versions."},
		{saySpeaks("Dune", "English", []string{"French"}), "Dune is labeled English, but its audio is French."},
		{sayPlayIn("", false), "Play another version"},
		{sayPlayIn("French", true), "Play another version in French"},
		{sayPlayIn("French", false), "Play in French"},
		{Clock(time.Date(2026, 1, 2, 19, 5, 0, 0, time.UTC), false), "7:05 PM"},
		{Clock(time.Date(2026, 1, 2, 0, 5, 0, 0, time.UTC), false), "12:05 AM"},
		{saySpeaks("Dune", "", []string{"French", "German", "Polish"}), "Dune is in French, German or Polish."},
		{Clock(time.Date(2026, 1, 2, 19, 5, 0, 0, time.UTC), true), "19:05"},
	} {
		if c[0] != c[1] {
			t.Errorf("got  %q\nwant %q", c[0], c[1])
		}
	}
}
