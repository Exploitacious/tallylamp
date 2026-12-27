package keep

import (
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// A note is written once and read by everybody, and they do not all read a clock alike. So where a note
// names a time of day it keeps the moment, between two marks that no name holds, and the time is written
// out for whoever reads the note. Notes that were kept before this have their time as words and no mark.
const mark = "\x1f"

func stamp(at time.Time) string { return mark + strconv.FormatInt(at.Unix(), 10) + mark }

// written is a note with its moments as times of day.
func written(note string, h24 bool, zone *time.Location) string {
	parts := strings.Split(note, mark)
	for i := 1; i < len(parts); i += 2 {
		if at, err := strconv.ParseInt(parts[i], 10, 64); err == nil {
			parts[i] = play.Clock(time.Unix(at, 0).In(zone), h24)
		}
	}
	return strings.Join(parts, "")
}

// clock24 is how a viewer reads a clock. A question for nobody in particular gets the way most people here do.
func (k *Keeper) clock24(who model.Viewer) bool {
	return who.Profile != "" && k.o.Clock24 != nil && k.o.Clock24(who.Profile)
}
