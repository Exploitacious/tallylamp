package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Stamp is a short word for what a person can change of a thing (api.Recording, Series, Scope, Group). A deletion that
// carries the one it was pressed on is refused once the thing has another. of: strings, numbers and booleans; a list is
// joined first, so that an empty one and none are the same.
func Stamp(of ...any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%#v", of))
	return hex.EncodeToString(sum[:8])
}

// A write of such a thing goes out under a name its sender gives it (?press=), and a DELETE names the writes that were
// sent before it was pressed (?after=a.b). What those made of the thing is not held against the deletion: one's own change
// does not stand in its way, answered or not, also from a page that has been left. Anybody else's since still does.
type pressKey struct{}

type press struct {
	name  string
	after []string
}

// Pressed puts those two of a request into its context.
func Pressed(ctx context.Context, name, after string) context.Context {
	return context.WithValue(ctx, pressKey{}, press{name, strings.Split(after, ".")})
}

// writes is what the latest named writes made of which thing: the stamp before and after. A deletion follows its write
// within seconds, so a restart or a few hundred writes later there is nothing left to follow. last is the name the latest
// change of each thing went out under, "" for none.
var writes struct {
	sync.Mutex
	made  map[string]map[string][2]string
	order []string
	last  map[string]string
}

const keptWrites = 256

// Wrote remembers what a write made of a thing.
func Wrote(ctx context.Context, thing, was, now string) {
	p, _ := ctx.Value(pressKey{}).(press)
	if was == now {
		return
	}
	writes.Lock()
	defer writes.Unlock()
	if writes.last == nil {
		writes.last = map[string]string{}
	}
	writes.last[thing] = p.name
	if p.name == "" || len(p.name) > 32 {
		return
	}
	of := writes.made[p.name]
	if of == nil {
		if writes.made == nil {
			writes.made = map[string]map[string][2]string{}
		}
		of = map[string][2]string{}
		writes.made[p.name] = of
		if writes.order = append(writes.order, p.name); len(writes.order) > keptWrites {
			delete(writes.made, writes.order[0])
			writes.order = writes.order[1:]
		}
	}
	if had, ok := of[thing]; ok && had[1] == was { // one write that changed it twice
		was = had[0]
	}
	of[thing] = [2]string{was, now}
}

// Changed says whether a thing is another by now than the one a deletion was pressed on. Without a stamp nothing is asked.
func Changed(ctx context.Context, thing, stamp, now string) bool {
	if stamp == "" || stamp == now {
		return false
	}
	p, _ := ctx.Value(pressKey{}).(press)
	writes.Lock()
	defer writes.Unlock()
	// The latest change has to be one of those: somebody's since counts, also one that undid one's own and made it again.
	if !slices.Contains(p.after, writes.last[thing]) {
		return true
	}
	for _, name := range p.after {
		if made, ok := writes.made[name][thing]; ok && made[0] == stamp {
			stamp = made[1]
		}
	}
	return stamp != now
}
