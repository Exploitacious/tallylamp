package film

import (
	"math"
	"sort"
)

// extents is the map of what has arrived: sorted, separate, half-open ranges.
type extents [][2]int64

// add marks [from, to) as here.
func (e *extents) add(from, to int64) {
	if from >= to {
		return
	}
	x := *e
	i := sort.Search(len(x), func(i int) bool { return x[i][1] >= from }) // first that touches or follows
	j := i
	for j < len(x) && x[j][0] <= to {
		from, to = min(from, x[j][0]), max(to, x[j][1])
		j++
	}
	if i == j {
		x = append(x, [2]int64{})
		copy(x[i+1:], x[i:])
		x[i] = [2]int64{from, to}
	} else {
		x[i] = [2]int64{from, to}
		x = append(x[:i+1], x[j:]...)
	}
	*e = x
}

// reach is the end of what is here without a gap from off; off itself when the
// byte at off is missing.
func (e extents) reach(off int64) int64 {
	i := sort.Search(len(e), func(i int) bool { return e[i][1] > off })
	if i < len(e) && e[i][0] <= off {
		return e[i][1]
	}
	return off
}

// sum is how many bytes are here.
func (e extents) sum() int64 {
	var n int64
	for _, x := range e {
		n += x[1] - x[0]
	}
	return n
}

// mostShares is more stretches than anyone can tell apart on a line.
const mostShares = 64

// shares is the same map as parts of a whole, for drawing: rounded, and with the
// shortest gaps closed when there are too many to draw.
func (e extents) shares(total int64) [][2]float64 {
	if total <= 0 || len(e) == 0 {
		return nil
	}
	x := e
	for gap := total / 1000; len(x) > mostShares; gap *= 2 {
		var joined extents
		for _, r := range x {
			if n := len(joined); n > 0 && r[0]-joined[n-1][1] <= gap {
				joined[n-1][1] = r[1]
			} else {
				joined = append(joined, r)
			}
		}
		x = joined
		gap = max(gap, 1)
	}
	out := make([][2]float64, len(x))
	for i, r := range x {
		for k, v := range r {
			out[i][k] = math.Round(float64(v)/float64(total)*1e4) / 1e4
		}
	}
	return out
}

// sound says whether a list read from disk can be trusted.
func (e extents) sound(total int64) bool {
	last := int64(-1)
	for _, x := range e {
		if x[0] <= last || x[0] >= x[1] || x[1] > total {
			return false
		}
		last = x[1]
	}
	return true
}
