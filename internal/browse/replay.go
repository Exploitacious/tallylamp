package browse

// What of the past can still be had: from a recording, from the channel's archive, or from what is
// on the disk of the channel. My list, the history and the search all ask this.

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

const daySecs = 24 * 60 * 60

// all lists the recordings this viewer may see, asked for once a request: a page of history asks sixty times.
func (v *view) all() []api.Recording {
	if v.recordings == nil {
		v.recordings = append([]api.Recording{}, v.b.house.Recordings(v.who)...)
	}
	return v.recordings
}

// kept are those with something to play.
func (v *view) kept() []api.Recording {
	return slices.DeleteFunc(slices.Clone(v.all()), func(r api.Recording) bool { return r.Card.Play == nil })
}

// recordingOf is a recording that can stand for a stretch of a channel. title is the program's, and empty where nobody knows
// which it was: then what holds most of the stretch will do.
func (v *view) recordingOf(channel, title string, start, stop int64) (api.Recording, bool) {
	for _, r := range v.kept() {
		named := title == "" || strings.EqualFold(r.Card.Title, title)
		if v.s.Resolve(v.b.st.Resolve(r.Channel)) == channel && model.Keeps(r.Start, r.Stop, start, stop, madeOf(r, title), named) {
			return r, true
		}
	}
	return api.Recording{}, false
}

// archived is until when the provider's archive of a channel has what began at a moment; 0 when it has not.
func (v *view) archived(i int, start int64) int64 {
	if until := start + int64(v.s.Live.Channels[i].Catchup)*daySecs; v.s.Live.Channels[i].Catchup > 0 && start <= v.now && until > v.now {
		return until
	}
	return 0
}

// onDisk: what is on the disk of a channel still has a moment, or begins so little after it that it plays all
// the same (model.LateStart).
func (v *view) onDisk(channel string, at int64) bool {
	begun := at + int64(model.LateStart/time.Second)
	return slices.ContainsFunc(v.b.house.Reel(channel), func(s model.Stretch) bool { return s.From.Unix() <= begun && s.To.Unix() > begun })
}

// airedAt is what a channel showed at a moment.
func (v *view) airedAt(i int, at int64) (model.Program, bool) {
	c := &v.s.Live.Channels[i]
	if c.Type == model.SlotChan {
		for _, p := range v.slotRow(c.Key, at, at+1) {
			return p, true
		}
		return model.Program{}, false
	}
	p, ok := v.s.Guide.Program(v.s.EPG(i), at)
	return p, ok && p.Title != ""
}

// Replays implements api.ProgramView: what of somebody's history can still be played, in the order given.
func (b *Browse) Replays(ctx context.Context, who model.Viewer, rows []store.Watched) ([]api.Replay, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	out := make([]api.Replay, len(rows))
	for i := range rows {
		out[i] = v.replay(&rows[i])
	}
	return out, nil
}

func (v *view) replay(row *store.Watched) api.Replay {
	key := v.s.Resolve(v.b.st.Resolve(row.Key))
	switch kind, _, _ := strings.Cut(key, ":"); kind {
	case "c":
		return v.replayChannel(key, row.At, row.Secs)
	case "e":
		return v.replayGame(key, row)
	case "r":
		// What was kept of a recording when it was watched has no name: nobody in particular may see one.
		for _, r := range v.all() {
			if r.Card.Key == key {
				c := v.recording(r)
				one := []api.Card{c}
				if err := v.places(context.Background(), one); err != nil {
					v.b.log.Warn("browse: a recording without its place", "err", err)
				}
				return api.Replay{Playable: r.Card.Play != nil, Card: &one[0]}
			}
		}
		return api.Replay{}
	case "m", "s":
		root, _ := catalog.Root(key)
		_, listed := v.s.TitleAt(root)
		return api.Replay{Playable: listed || v.inHouse(key)}
	}
	return api.Replay{Playable: true}
}

// replayChannel is about what a channel showed while somebody watched it: the middle of their sitting says
// which program that was.
func (v *view) replayChannel(channel string, at int64, secs float64) api.Replay {
	began := at - int64(secs)
	mid := at - int64(secs/2)
	i, listed := v.s.ChannelAt(channel)
	// Of a locked channel nothing is said but whether the provider keeps its past, which is no secret.
	shut := v.shutKey(channel)
	var p model.Program
	known := false
	if listed && !shut {
		if p, known = v.airedAt(i, mid); known {
			began, at = p.Start, p.Stop
		}
	}
	if !shut {
		if r, ok := v.recordingOf(channel, p.Title, began, at); ok && r.Card.Lock != api.LockShut {
			out := api.Replay{Playable: true, Target: &api.Target{Key: r.Card.Key}}
			if known && catalog.Suits(v.p.reach, &p) {
				out.Then = p.Title
			}
			return out
		}
	}
	if !listed || v.archived(i, began) == 0 && !v.onDisk(channel, began) {
		return api.Replay{}
	}
	if shut {
		return api.Replay{Playable: true}
	}
	if known && !catalog.Suits(v.p.reach, &p) {
		return api.Replay{}
	}
	out := api.Replay{Playable: true, Target: &api.Target{Key: channel, Start: began, Stop: at}}
	if known {
		out.Then = p.Title
	}
	return out
}

// replayGame: a game is in the lists for its day. After that the rows it was on say which channels it was, and
// their archives and recordings whether it is still to be had.
func (v *view) replayGame(key string, row *store.Watched) api.Replay {
	if i, ok := v.s.EventAt(key); ok && stateOf(&v.s.Live.Events[i], v.now) != over {
		return api.Replay{Playable: true}
	}
	for _, src := range row.Snap.Sources {
		channel, ok := v.s.KeyOf(src)
		if !ok || !strings.HasPrefix(channel, "c:") {
			continue
		}
		if x := v.replayChannel(channel, row.At, row.Secs); x.Playable {
			x.Then = "" // the game is named already
			return x
		}
	}
	return api.Replay{}
}

// replays is whether the archive or the disk can still give what a channel showed: what the search asks of
// every airing that is over. Nothing of a locked channel counts, or the count would tell of it.
func (v *view) replays(channel string, start, stop int64) bool {
	i, ok := v.s.ChannelAt(channel)
	if !ok || v.shut(i) || stop > v.now {
		return false
	}
	return v.archived(i, start) != 0 || start > v.now-int64(reelMost/time.Second) && v.onDisk(channel, start)
}

// reelMost is the longest the disk holds live TV (House.reelHours).
const reelMost = 48 * time.Hour
