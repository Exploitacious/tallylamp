package listings

import "slices"

// Preset is a public guide whose address is known. All of them are files a volunteer
// collects and gives away; nobody promises that they are right, or there tomorrow.
type Preset struct {
	ID      string
	Name    string
	Country string
	Note    string // what is in it, in a few words
	MB      int    // what a download takes, about
	file    string
}

const (
	presetHost = "epgshare01.online"
	presetBase = "https://" + presetHost + "/epgshare01/epg_ripper_"
)

// Host is whose server it is on.
func (p *Preset) Host() string { return presetHost }

func (p *Preset) url() string { return presetBase + p.file + ".xml.gz" }

var presets = []Preset{
	{"us", "United States", "US", "Cable and national channels", 7, "US2"},
	{"us-local", "United States, local stations", "US", "Every station by its call sign", 55, "US_LOCALS1"},
	{"us-teams", "United States, team channels", "US", "Games by team: NFL, NBA, NHL, MLB, MLS", 1, "US_SPORTS1"},
	{"uk", "United Kingdom", "UK", "Freeview, Sky and more", 3, "UK1"},
	{"ie", "Ireland", "IE", "Irish channels, and Sky with the games named", 3, "IE1"},
	{"ca", "Canada", "CA", "English and French channels", 7, "CA2"},
	{"au", "Australia", "AU", "National and local channels", 4, "AU1"},
	{"nz", "New Zealand", "NZ", "National channels", 1, "NZ1"},
	{"de", "Germany", "DE", "National channels", 4, "DE1"},
	{"at", "Austria", "AT", "National channels", 4, "AT1"},
	{"ch", "Switzerland", "CH", "National channels", 6, "CH1"},
	{"fr", "France", "FR", "National channels", 4, "FR1"},
	{"be", "Belgium", "BE", "National channels", 8, "BE2"},
	{"nl", "Netherlands", "NL", "National channels", 2, "NL1"},
	{"es", "Spain", "ES", "National channels", 3, "ES1"},
	{"pt", "Portugal", "PT", "National channels", 2, "PT1"},
	{"it", "Italy", "IT", "National channels", 2, "IT1"},
	{"gr", "Greece", "GR", "National channels", 2, "GR1"},
	{"tr", "Turkey", "TR", "National channels", 1, "TR1"},
	{"al", "Albania", "AL", "National channels", 1, "AL1"},
	{"se", "Sweden", "SE", "National channels", 2, "SE1"},
	{"no", "Norway", "NO", "National channels", 2, "NO1"},
	{"dk", "Denmark", "DK", "National channels", 2, "DK1"},
	{"fi", "Finland", "FI", "National channels", 2, "FI1"},
	{"pl", "Poland", "PL", "National channels", 10, "PL1"},
	{"ro", "Romania", "RO", "National channels", 2, "RO1"},
	{"mx", "Mexico", "MX", "National channels", 1, "MX1"},
	{"br", "Brazil", "BR", "National channels", 2, "BR1"},
	{"in", "India", "IN", "National channels", 4, "IN1"},
	{"ph", "Philippines", "PH", "National channels", 1, "PH2"},
	{"za", "South Africa", "ZA", "National channels", 2, "ZA1"},
}

// Presets lists the public guides, those of the given countries first.
func Presets(countries []string) []Preset {
	out := slices.Clone(presets)
	rank := func(p Preset) int {
		if i := slices.Index(countries, p.Country); i >= 0 {
			return i
		}
		return len(countries)
	}
	slices.SortStableFunc(out, func(a, b Preset) int { return rank(a) - rank(b) })
	return out
}

func presetByID(id string) *Preset {
	if i := slices.IndexFunc(presets, func(p Preset) bool { return p.ID == id }); i >= 0 {
		return &presets[i]
	}
	return nil
}
