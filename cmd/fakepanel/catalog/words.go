package catalog

// Every name here is invented. Real place names appear only as US television
// markets. Do not add real networks, teams, leagues, films, shows or people.

// markets are the city and state of the invented local affiliates.
var markets = []string{
	"PORTLAND OR", "SEATTLE WA", "SPOKANE WA", "BOISE ID", "EUGENE OR", "MISSOULA MT",
	"BILLINGS MT", "FARGO ND", "SIOUX FALLS SD", "OMAHA NE", "LINCOLN NE", "DES MOINES IA",
	"MADISON WI", "GREEN BAY WI", "DULUTH MN", "CHICAGO IL", "PEORIA IL", "EVANSVILLE IN",
	"TOLEDO OH", "DAYTON OH", "COLUMBUS OH", "LIMA OH", "LEXINGTON KY", "BOWLING GREEN KY",
	"KNOXVILLE TN", "CHATTANOOGA TN", "MEMPHIS TN", "LITTLE ROCK AR", "SHREVEPORT LA",
	"BATON ROUGE LA", "MOBILE AL", "HUNTSVILLE AL", "SAVANNAH GA", "AUGUSTA GA",
	"VALDOSTA GA", "TALLAHASSEE FL", "PENSACOLA FL", "GAINESVILLE FL", "FORT MYERS FL",
	"CHARLESTON SC", "COLUMBIA SC", "ASHEVILLE NC", "WILMINGTON NC", "RICHMOND VA",
	"ROANOKE VA", "HARRISONBURG VA", "HARRISBURG PA", "ERIE PA", "SCRANTON PA",
	"ALBANY NY", "SYRACUSE NY", "BUFFALO NY", "BURLINGTON VT", "BANGOR ME", "PORTLAND ME",
	"SPRINGFIELD MA", "HARTFORD CT", "TRENTON NJ", "DOVER DE", "SALISBURY MD",
	"CHARLESTON WV", "WHEELING WV", "AMARILLO TX", "LUBBOCK TX", "SAN ANGELO TX",
	"TYLER TX", "EL PASO TX", "AUSTIN TX", "CORPUS CHRISTI TX", "TULSA OK", "WICHITA KS",
	"TOPEKA KS", "JOPLIN MO", "SPRINGFIELD MO", "COLUMBIA MO", "DENVER CO",
	"GRAND JUNCTION CO", "ALBUQUERQUE NM", "TUCSON AZ", "YUMA AZ", "RENO NV",
	"SALT LAKE CITY UT", "IDAHO FALLS ID", "CASPER WY", "ANCHORAGE AK", "FAIRBANKS AK",
	"HONOLULU HI", "SAN DIEGO CA", "FRESNO CA", "CHICO CA", "BAKERSFIELD CA",
	"MONTEREY CA", "EUREKA CA",
}

// networks are the invented broadcast networks the affiliates belong to.
var networks = []string{"NVC", "CRX", "SVN", "PLX"}

// places are invented towns: team homes and film settings.
var places = []string{
	"Harbor City", "North Ridge", "Port Ellis", "Redmont", "Stonebridge", "Ashford",
	"Millbrook", "Lakeshore", "Westhaven", "Oakridge", "Riverton", "Silver Lake",
	"Granite Bay", "Maple Grove", "Eastgate", "Highmoor", "Windmere", "Copperfield",
	"Marlow", "Brightwater", "Kestrel Point", "Amberley", "Thornbury", "Larkspur",
	"Fennimore", "Calder", "Orrin Falls", "Saltmarsh", "Verity", "Halcyon", "Cinderford",
	"Wrenfield", "Dunmore Heights", "Ivy Landing", "Pinehollow", "Carlton", "Wexley",
	"Bellhaven", "Novak Harbor", "Ravensport", "Juniper Flats", "Coldwater Reach",
}

var mascots = []string{
	"Gulls", "Wolves", "Anchors", "Foxes", "Herons", "Otters", "Comets", "Pilots",
	"Miners", "Lumberjacks", "Stallions", "Kestrels", "Bison", "Lynx", "Mariners",
	"Owls", "Sentinels", "Rivermen", "Admirals", "Falcons", "Badgers", "Tempest",
	"Vipers", "Captains", "Ironsides", "Moose", "Pintos", "Thunder", "Ramblers", "Wardens",
}

var firstNames = []string{
	"Ada", "Alden", "Amara", "Anders", "Anika", "Arlo", "Asa", "Beatriz", "Benet", "Bram",
	"Briony", "Caspian", "Cecily", "Cleo", "Corin", "Dara", "Delia", "Desmond", "Edie", "Elio",
	"Elspeth", "Emery", "Fabian", "Faye", "Fennel", "Florian", "Gemma", "Gideon", "Greta", "Hal",
	"Harlow", "Hazel", "Idris", "Ines", "Ivo", "Jonah", "Juno", "Kai", "Keziah", "Kit",
	"Lark", "Leif", "Liesel", "Linus", "Lorna", "Lucan", "Mabel", "Maren", "Matteo", "Mina",
	"Nadia", "Niall", "Nico", "Noor", "Oren", "Orla", "Otto", "Paloma", "Percy", "Petra",
	"Quill", "Rafe", "Renata", "Rhea", "Roan", "Rosalind", "Rufus", "Sabine", "Sacha", "Selby",
	"Silas", "Sorrel", "Stellan", "Tamsin", "Teodor", "Thea", "Tobin", "Una", "Valentin", "Vera",
	"Wendell", "Wren", "Xavier", "Yara", "Yusuf", "Zelda", "Zev",
}

var lastNames = []string{
	"Abernathy", "Aldous", "Amberlin", "Ardent", "Ashby", "Bartholow", "Bellweather", "Birkett",
	"Blackwood", "Bramley", "Brannock", "Calloway", "Carrow", "Castellan", "Chaudry", "Coldren",
	"Corvell", "Dalloway", "Danvers", "Delacroix", "Dunmore", "Eastman", "Ellery", "Everly",
	"Fairbanks", "Farrow", "Fennick", "Fontaine", "Gale", "Garrick", "Goodwin", "Gravesend",
	"Hallam", "Harrowgate", "Hawthorne", "Hollis", "Iverson", "Jessup", "Kaldwell", "Kestrel",
	"Kingsley", "Lachance", "Lanyon", "Larkin", "Linwood", "Lockridge", "Marchetti", "Marlowe",
	"Mercer", "Merriweather", "Montague", "Nakamura", "Nightingale", "Northcott", "Oakley",
	"Okafor", "Orlov", "Pemberton", "Penhallow", "Quarrie", "Quintero", "Radcliffe", "Ravenel",
	"Redfern", "Rourke", "Sable", "Santangelo", "Sayer", "Sinclair", "Sorensen", "Stanhope",
	"Sterling", "Talbot", "Tanaka", "Thackeray", "Thorne", "Trevelyan", "Underhill", "Vance",
	"Varga", "Vasquez", "Wexford", "Whitlock", "Winslow", "Yardley", "Zielinski",
}

var adjectives = []string{
	"Silent", "Last", "Golden", "Broken", "Hidden", "Crimson", "Endless", "Quiet", "Wild",
	"Paper", "Winter", "Summer", "Lost", "Midnight", "Distant", "Hollow", "Northern", "Glass",
	"Iron", "Velvet", "Salt", "Amber", "Secret", "Final", "Little", "Long", "Bright", "Dark",
	"Burning", "Frozen", "Borrowed", "Crooked", "Gentle", "Sleeping", "Restless", "Scarlet",
	"Silver", "Faded", "Open", "Painted", "Second", "Seventh", "Unwritten", "Coastal", "Sunken",
	"Hungry", "Patient", "Perfect", "Stolen", "Ordinary", "Electric", "Copper", "Ivory", "Blue",
	"Green", "Slow", "Sudden", "Forgotten", "Lonely", "Lucky", "Narrow", "Shallow", "Deep",
	"Wandering", "Waking", "Fallen", "Rising", "Invisible", "Honest", "Savage", "Tender",
	"Twelve", "Ninth", "Hundredth", "Southern", "Eastern", "Western", "Sacred", "Common", "Rare",
}

var nouns = []string{
	"Harbor", "Winter", "Garden", "Letter", "River", "Kingdom", "Station", "Orchard", "Signal",
	"Lighthouse", "Voyage", "Promise", "Echo", "Summer", "Road", "Window", "Mountain", "Island",
	"Clock", "Atlas", "Sparrow", "Lantern", "Bridge", "Horizon", "Season", "Witness", "Daughter",
	"Detective", "Heist", "Crown", "Map", "Compass", "Tide", "Canyon", "Meadow", "Valley",
	"Ferry", "Archive", "Telegram", "Parade", "Carnival", "Orchestra", "Cartographer", "Gardener",
	"Widow", "Stranger", "Neighbor", "Inheritance", "Reunion", "Alibi", "Verdict", "Confession",
	"Passage", "Crossing", "Harvest", "Thaw", "Frost", "Ember", "Shadow", "Mirror", "Key",
	"Door", "Staircase", "Attic", "Cellar", "Manor", "Cottage", "Hotel", "Diner", "Theater",
	"Museum", "Observatory", "Expedition", "Frontier", "Outpost", "Beacon", "Anchor", "Keeper",
	"Pilgrim", "Courier", "Forger", "Magician", "Composer", "Pilot", "Navigator", "Beekeeper",
	"Violin", "Portrait", "Manuscript", "Almanac", "Ledger", "Postcard", "Photograph", "Balloon",
	"Kite", "Comet", "Eclipse", "Aurora", "Monsoon", "Avalanche", "Current", "Undertow", "Reef",
	"Lagoon", "Delta", "Prairie", "Glacier", "Canopy", "Thicket", "Heron", "Fox", "Wolf", "Stag",
	"Raven", "Moth", "Salamander", "Tiger", "Whale", "Orca", "Falcon", "Mare", "Hound", "Swan",
	"Machine", "Theorem", "Protocol", "Frequency", "Orbit", "Colony", "Vessel", "Engine",
	"Circuit", "Threshold", "Paradox", "Covenant", "Legacy", "Ransom", "Bargain", "Wager",
	"Debt", "Vow", "Ritual", "Curse", "Masquerade", "Lullaby", "Sonata", "Refrain", "Waltz",
}

var verbs = []string{
	"Chasing", "Finding", "Saving", "Losing", "Leaving", "Keeping", "Remembering", "Becoming",
	"Waiting for", "Looking for", "Running with", "Dancing with", "Writing to", "Meeting",
}

var subtitleWords = []string{
	"Homecoming", "Aftermath", "Reckoning", "Origins", "First Light", "Nightfall",
	"The Return", "Long Way Down", "Both Sides", "Open Season", "The Other Shore",
}

var jobs = []string{
	"lighthouse keeper", "night-shift dispatcher", "retired cartographer", "small-town baker",
	"museum restorer", "ferry captain", "court stenographer", "amateur astronomer",
	"traveling piano tuner", "beekeeper", "out-of-work illusionist", "radio host",
	"mountain guide", "hotel night porter", "seed-bank archivist", "rookie detective",
}

var finds = []string{
	"a letter addressed to someone who never existed", "a map with one street too many",
	"a voice on an empty frequency", "a ledger of debts nobody remembers",
	"a photograph taken tomorrow", "the last working clock in town", "a key with no lock",
	"a recording of their own wedding, years early", "an island missing from every chart",
	"a suitcase full of train tickets", "a neighbor who insists they have met before",
}

var stakes = []string{
	"before the harbor freezes over", "while the whole town watches", "with one week to go",
	"and nothing is quite what it seemed", "as the old families close ranks",
	"before the festival ends", "and the only witness is a child",
	"even if it costs everything they built", "with a storm on the way",
}

// concept is a title word with the forms other languages use, so a translated
// copy reads like a translation. Nouns are all masculine in the target
// languages, which keeps the article fixed.
type concept struct{ en, de, fr, es, it, pt string }

var cAdj = []concept{
	{"Silent", "stille", "silencieux", "silencioso", "silenzioso", "silencioso"},
	{"Last", "letzte", "dernier", "último", "ultimo", "último"},
	{"Golden", "goldene", "doré", "dorado", "dorato", "dourado"},
	{"Secret", "geheime", "secret", "secreto", "segreto", "secreto"},
	{"Lost", "verlorene", "perdu", "perdido", "perduto", "perdido"},
	{"Distant", "ferne", "lointain", "lejano", "lontano", "distante"},
	{"Dark", "dunkle", "sombre", "oscuro", "oscuro", "sombrio"},
	{"Frozen", "gefrorene", "gelé", "helado", "ghiacciato", "gelado"},
	{"Endless", "endlose", "sans fin", "infinito", "infinito", "infinito"},
	{"Little", "kleine", "petit", "pequeño", "piccolo", "pequeno"},
	{"Forgotten", "vergessene", "oublié", "olvidado", "dimenticato", "esquecido"},
	{"Crimson", "rote", "écarlate", "carmesí", "cremisi", "carmesim"},
	{"Hidden", "verborgene", "caché", "escondido", "nascosto", "escondido"},
	{"Quiet", "ruhige", "tranquille", "tranquilo", "tranquillo", "calmo"},
}

var cNoun = []concept{
	{"Harbor", "Hafen", "port", "puerto", "porto", "porto"},
	{"Garden", "Garten", "jardin", "jardín", "giardino", "jardim"},
	{"River", "Fluss", "fleuve", "río", "fiume", "rio"},
	{"Road", "Weg", "chemin", "camino", "sentiero", "caminho"},
	{"Bridge", "Turm", "pont", "puente", "ponte", "farol"},
	{"Winter", "Winter", "hiver", "invierno", "inverno", "inverno"},
	{"Summer", "Sommer", "été", "verano", "autunno", "verão"},
	{"Letter", "Brief", "message", "mensaje", "messaggio", "bilhete"},
	{"Witness", "Zeuge", "témoin", "testigo", "testimone", "testemunho"},
	{"Stranger", "Fremde", "étranger", "extraño", "straniero", "estranho"},
	{"Kingdom", "Thron", "royaume", "reino", "regno", "reino"},
	{"Voyage", "Aufbruch", "voyage", "viaje", "viaggio", "regresso"},
	{"Mirror", "Spiegel", "miroir", "espejo", "specchio", "espelho"},
	{"Island", "Strand", "rivage", "bosque", "bosco", "bosque"},
	{"Shadow", "Schatten", "secret", "secreto", "segreto", "segredo"},
	{"Clock", "Kreis", "cercle", "reloj", "orologio", "relógio"},
}

// ---- show episode names ----

var episodeNames = []string{
	"Pilot", "The Arrival", "Low Tide", "Old Debts", "The Long Night", "Crossed Wires",
	"House Rules", "The Visitor", "Cold Open", "Second Chances", "What the River Took",
	"Small Hours", "The Vote", "Homecoming", "Loose Ends", "The Map Room", "Static",
	"Fault Lines", "The Bargain", "Nightshift", "Lost and Found", "The Auction",
	"Weather Warning", "The Other Sister", "Signal Fire", "Paper Trail", "Dead Reckoning",
	"The Dinner", "Undertow", "First Snow", "The Proposal", "Last Ferry", "Counterpoint",
}

// genre drives categories, art and guide text.
type genreInfo struct {
	name string // English
	de   string
	fr   string
}

// Genres, in the order Genre indexes them.
var genres = []genreInfo{
	{"Drama", "Drama", "Drame"},
	{"Comedy", "Komödie", "Comédie"},
	{"Action", "Action", "Action"},
	{"Thriller", "Thriller", "Thriller"},
	{"Horror", "Horror", "Horreur"},
	{"Romance", "Romantik", "Romance"},
	{"Science Fiction", "Sci-Fi", "Science-Fiction"},
	{"Animation", "Animation", "Animation"},
	{"Family", "Familie", "Familial"},
	{"Documentary", "Dokumentation", "Documentaire"},
	{"Crime", "Krimi", "Crime"},
	{"Adventure", "Abenteuer", "Aventure"},
	{"War", "Krieg", "Guerre"},
	{"History", "Geschichte", "Histoire"},
	{"Fantasy", "Fantasy", "Fantastique"},
	{"Mystery", "Mystery", "Mystère"},
}

// Genre indexes genres.
type Genre uint8

// Genre values.
const (
	Drama Genre = iota
	Comedy
	Action
	Thriller
	Horror
	Romance
	SciFi
	Animation
	Family
	Documentary
	Crime
	Adventure
	War
	History
	Fantasy
	Mystery
)

// Name is the English genre name.
func (g Genre) Name() string { return genres[g].name }
