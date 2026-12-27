package panel

import "strconv"

// tmdbNumber is the invented number a made-up film or show has at themoviedb.org: the same for every
// copy of one work, from the hash its artwork has.
func tmdbNumber(art string) string {
	n, err := strconv.ParseUint(art, 16, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatUint(n%900_000_000+1, 10)
}
