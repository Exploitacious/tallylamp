package text

import (
	"slices"
	"strings"
)

// Names of devices as people give them, "Living room TV" or "Mila's phone", in the middle
// of a sentence. English wants an article and a small letter for some and neither for
// others, and "Stops the samsung TV" or "On in the the" is what a rule without the words
// below makes of the rest.

// common are words that begin a device's name without being a name themselves.
var common = strings.Fields(`tv television screen telly living family sitting dining bed bedroom kitchen kids kids' kid's children's nursery play playroom
	game games media movie theater den study office work home guest guests' spare master main basement attic garage porch patio sun laundry hall hallway
	upstairs downstairs upper lower front back left right big small little old new other second first third room computer laptop desktop phone tablet
	ipad iphone projector bathroom bath pool cabin box stick receiver garden shed workshop gym`)

// rooms are what somebody can be in, with "the" before them.
var rooms = strings.Fields("room bedroom kitchen playroom den study office basement attic garage porch patio hall hallway nursery bathroom cabin gym workshop shed garden theater")

// kinds of devices, as the last word of a name.
var kinds = strings.Fields("tv television telly ipad iphone tablet shield laptop computer box stick screen projector phone receiver")

// AnotherApp is what a device is called that nobody has named and nothing is known about.
const AnotherApp = "Another app"

// InSentence is a device's name in the middle of a sentence: "the living room TV", "the
// Samsung TV", "Mila's phone". What has no name is "the other app".
func InSentence(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || strings.EqualFold(name, AnotherApp) {
		return "the other app"
	}
	first, rest, _ := strings.Cut(name, " ")
	low := strings.ToLower(first)
	switch {
	case low == "the" || low == "this" || low == "my" || low == "our":
		return strings.TrimSpace(low + " " + rest)
	case slices.Contains(common, strings.ReplaceAll(low, "’", "'")):
		if first != strings.ToUpper(first) || len(first) == 1 { // TV, and other capitals, stay
			first = low
		}
		return strings.TrimSpace("the " + first + " " + rest)
	case owned(first):
		return name
	}
	return "the " + name // a brand, or a name of its own: the Roku, the Bravia
}

// owned: "Mila's phone", "Chris' TV".
func owned(word string) bool {
	word = strings.ReplaceAll(word, "’", "'")
	return strings.HasSuffix(word, "'s") || strings.HasSuffix(word, "s'")
}

// OnWhere is WhereOn as a line of its own: "On in the living room", "On Mila's phone". A
// screen of our own goes by the name it was given, "On Desk".
func OnWhere(name string, ours bool) string {
	where := WhereOn(name)
	if rest, on := strings.CutPrefix(where, "on "); on { // not "On on the TV"
		if where = rest; ours {
			where = name
		}
	}
	return "On " + where
}

// WhereOn says where a picture is on: "in the living room" when the name tells the room,
// else "on Mila's phone" or "on the TV", and "on another app" for one nobody has named.
func WhereOn(name string) string {
	inside := InSentence(name)
	if inside == "the other app" {
		return "on another app"
	}
	words := strings.Fields(inside)
	last := strings.ToLower(words[len(words)-1])
	switch {
	case words[0] == "the" && slices.Contains(rooms, last):
		return "in " + inside
	case words[0] != "the" || len(words) < 3 || !slices.Contains(kinds, last):
		return "on " + inside
	}
	switch room := words[len(words)-2]; {
	case slices.Contains(rooms, room):
		return "in " + strings.Join(words[:len(words)-1], " ")
	case room == "upstairs" || room == "downstairs":
		return room
	}
	return "on " + inside
}
