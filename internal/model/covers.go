package model

// Cover is how much of a program a recording keeps, by the times of both, in unix seconds. The web app goes by the same rule
// (web/src/lib/guide/covers.ts).
type Cover int

const (
	CoversNothing Cover = iota
	CoversPart          // some of it: never to be shown as if it kept the whole
	CoversAll           // all of it, and it is a booking of something else or of more
	CoversOwn           // that very program
)

// slack is what a guide is off by at most: this much of a program may be missing from a recording that still keeps all of it.
func slack(start, stop int64) int64 { return min(5*60, (stop-start)/10) }

// Covers says what a recording from `from` to `to` keeps of the program from start to stop. made: it was asked for as a
// program of this name (not for hours of somebody's own), so one that ends with this program was made of it, also when it
// began late. named: it goes by the program's name. One of the same hours and another name is somebody's own booking.
func Covers(from, to, start, stop int64, made, named bool) Cover {
	both := min(stop, to) - max(start, from)
	if both <= 0 {
		return CoversNothing
	}
	off := slack(start, stop)
	missing, extra := stop-start-both, to-from-both
	switch {
	case made && from >= start-off && max(to-stop, stop-to) <= off:
		return CoversOwn
	case missing <= off && extra <= off && (made || named):
		return CoversOwn
	case missing <= off:
		return CoversAll
	case extra > 0 && both <= off:
		return CoversNothing // it sticks out over one end by what a guide is off by: that is its neighbor
	}
	return CoversPart
}

// Keeps reports whether what was recorded of a program that is over can stand for it: all of it is there, or it was made of
// that program, or it goes by its name and has most of it, however it came to end early.
func Keeps(from, to, start, stop int64, made, named bool) bool {
	return Covers(from, to, start, stop, made, named) >= CoversAll || named && 2*(min(stop, to)-max(start, from)) > stop-start
}
