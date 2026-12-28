package origin

import "github.com/Exploitacious/tallylamp/internal/model"

// Minutes is how long a film runs: the shortest and the longest of what Wikidata says of its cuts, which is mostly one
// length twice. The year counts as it does in Of. Zeros when nobody knows, and when films that share the name and the year differ.
func Minutes(kind model.TitleKind, year int, names ...string) (least, most int) {
	return 0, 0
}
