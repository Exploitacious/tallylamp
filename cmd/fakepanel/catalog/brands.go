package catalog

// Invented channel brands. A category draws from one list; when a list runs
// out the names repeat with a number.

var (
	newsBrands = []string{
		"Meridian News", "Harbor World News", "Atlas Business", "Civic Desk", "Bulletin Now",
		"Clearline News", "Signal 24", "Outlook News", "Skyline Weather", "Stormline Weather",
		"Ledger Finance", "Beacon News", "The Morning Wire", "Capital Report", "Open Hearing",
		"Tideline News", "Northwire", "Daybreak Now", "Current Affairs One", "Pulse Business",
		"Union Square News", "Lookout News", "Gazette TV", "Crossroads Weather", "Vantage News",
	}
	entertainmentBrands = []string{
		"Lumen", "Marigold", "Cobalt", "Gusto Table", "Foundry", "Vista Life", "Palisade", "Ember",
		"Juniper", "Orchard", "Rialto", "Saffron Home", "Workshop", "Lantern", "Mosaic", "Prism",
		"Tandem", "Northbound", "Alder", "Quill", "Cowboy Trail", "Classic Laughs", "Lakeside",
		"Parlor", "Brass Ring", "Hearth", "Copper Kettle", "Tailwind Travel", "Fable Drama", "Nightjar",
		"Atelier", "Wanderlust Way", "Sundial", "Cardinal Gold", "Fernway", "Bellwether",
	}
	premiumBrands = []string{
		"Silverline", "Silverline Max", "Starlight Cinema", "Marquee Premiere", "Velvet Screen",
		"Picture House", "Royale Movies", "Frontier Reels", "Silverline Family", "Encore Hall",
		"Opal Series", "Marquee Action", "Midnight Feature", "Grand Lobby",
	}
	docBrands = []string{
		"Wildlands", "Terra Verde", "Horizon Science", "Chronicle History", "Deep Field",
		"Open Water", "Field Notes", "The Archive", "Cartography", "Quiet Nature",
		"Summit Science", "Old World", "Machine Age", "Planet Kitchen", "Old Case Room", "Outback",
	}
	kidsBrands = []string{
		"Tumble", "Pip Kids", "Doodle Junior", "Kazoo", "Bramble Tales", "Sproutling",
		"Comet Cartoons", "Wiggle World", "Puddle Jump", "Acorn Academy", "Zigzag Toons", "Little Orbit",
	}
	sportsBrands = []string{
		"Summit Sports 1", "Summit Sports 2", "Summit Sports 3", "Rally Network", "Matchday",
		"Fairway Golf", "Gridiron Replay", "Ice Time", "Court Side", "Pitch 360", "Apex Motor",
		"Rodeo Trail", "Harbor Racing", "Sideline Extra", "Trailhead Outdoors", "Peak Fight",
	}
	musicBrands = []string{
		"Cadence Hits", "Vinyl Classics", "Front Porch Country", "Night Jazz", "Bassline",
		"Acoustic Room", "Pop Frontier", "Concert Hall", "Remember The 90s", "Mariposa Latin",
	}
	religiousBrands = []string{
		"Chapel Light", "Good Word", "Sunrise Praise", "Quiet Waters", "Faith Family", "Cathedral One",
	}
	ukBrands = []string{
		"Albion One", "Albion Two", "Albion Four", "Northern Lights", "Marlow Living", "Kettle",
		"Quest Road", "Gold Hour", "Teatime", "Dales", "Thames Arts", "Crown Comedy", "Fen Film",
		"Mersey Drama", "Highland One", "Coast to Coast", "Hedgerow", "Lamplight Mystery",
	}
	caBrands = []string{
		"Maple One", "Boreal News", "Northern Sport", "Great Lakes", "Prairie Vision", "Rockies",
		"Cabot Coast", "Laurentian", "Lumberline", "Tundra Docs", "Sugarbush Kids", "Harbourfront",
	}
	cafrBrands = []string{
		"Télé Boréale", "Météo Nordique", "Canal Érable", "Rive Savante", "Cap du Nord",
		"Ciné Saint-Laurent", "Télé Toute-Neige", "Radio-Vision Côte",
	}
	latBrands = []string{
		"Sol Deportes", "Cumbre TV", "Brisa Latina", "Zona Cancha", "Mar y Tierra", "Luz Novelas",
	}
	worldBrands = []string{
		"Monsoon Sports One", "Monsoon Cricket", "Sagar Sports Hindi", "Sagar Sports Tamil",
		"Cricket Gold", "Crease TV",
	}
)

// showLoopSuffixes decorate the single-title loop names.
var relaxBrands = []string{
	"RELAX NATURE RELAXATION", "RELAX SWITZERLAND", "RELAX FLOWER", "RELAX OCEAN", "RELAX AURORA",
	"RELAX FIREPLACE", "RELAX RAIN FOREST", "RELAX MOUNTAIN CABIN", "RELAX DESERT NIGHT",
}

var christmasBrands = []string{
	"XMAS - BEST HITS", "XMAS - MOVIES", "XMAS - GREAT LIGHT SHOW", "XMAS - FIRESIDE",
	"EN - CHRISTMAS", "XMAS - CAROLS", "XMAS - COOKIE KITCHEN",
}

var musicConcertBrands = []string{
	"AIRWAVE COUNTRY HITS", "AIRWAVE HIT LIST", "AIRWAVE CITY RHYTHM", "GOSPEL LANTERN",
	"ARENA ROCK LIVE", "JAZZ AT THE PIER", "SYMPHONY NIGHT", "ACOUSTIC SESSIONS LIVE",
}

// Of channels for adults, for what has to be out of sight until somebody asks for it.
var lateBrands = []string{"Velvet Hour", "Midnight Lounge", "Crimson Room", "Late Lamp"}
