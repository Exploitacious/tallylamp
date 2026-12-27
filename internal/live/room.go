package live

import "slices"

// ---- when the disk, and not the settings, says how far back the reel goes ----

// roomEnough is how much has to be free above what the reel leaves to others before it is
// said to have room again: some minutes of a channel.
const roomEnough = 500 << 20

// Tight says that the reel is shorter than the household set it, because the disk is nearly
// full.
func (r *Reel) Tight() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tight
}

// Channels are the channels that have something on the reel, in no order that means anything.
func (r *Reel) Channels() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, sh := range r.shelves {
		if len(sh.segs) > 0 && !slices.Contains(out, sh.channel) {
			out = append(out, sh.channel)
		}
	}
	return out
}
