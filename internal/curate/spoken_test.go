package curate

import (
	"testing"
)

func TestWhatIsSpokenOnAChannel(t *testing.T) {
	for row, want := range map[string]string{
		"USA | NEWS > US - CNN HD":                                  "en",
		"USA | NEWS > US - AL JAZEERA ENGLISH HD":                   "en",
		"USA | DOCUMENTARY > US - INVESTIGATION DISCOVERY HD":       "en",
		"USA | SPORTS > US - GOL TV EN HD":                          "en",
		"USA | SPORTS > US - GOL TV ES HD":                          "es",
		"USA | SPORTS > US - ESPN DEPORTES HD":                      "es",
		"USA | PREMIUM > US - HBO LATINO EAST HD":                   "es",
		"USA | ENTERTAINMENT > US - HARBOR EN ESPAÑOL HD":           "es",
		"USA | RELIGIOUS > US - RELIGIOUS 3ABN FRENCH HD":           "fr",
		"USA | TELEMUNDO > US - TELEMUNDO 47 NEW YORK NY (WNJU) HD": "es",
		"USA | UNIVISION > US - HARBOR 21 HD":                       "es", // by its group
		"USA | DEPORTES > LAT - ESPN 3 FHD":                         "es",
		"USA | DEPORTES > LAT - TVJ SPORTS HD":                      "en",
		"USA | 24/7 > US - THE FRENCH CHEF HD":                      "en", // a show, not a language
		"USA | 24/7 > US - RUSSIAN DOLL HD":                         "en",
		"USA | ESPN PLUS > US - ESPN+ 007 : NO EVENT":               "",
		"USA | SLING PPV > US - SLING PPV 3 SPANISH":                "es",
		"CA | QUÉBEC > CAFR - ICI TELE HD":                          "fr",
		"CA | QUÉBEC > CA - HARBOR HD":                              "fr",
		"CA | QUÉBEC > CAFR - DISNEY CHANNEL HD":                    "en", // it is listed there too
		"CA | SPORTS > CA - RDS HD":                                 "fr",
		"CA | REGIONAL CHANNELS > CA - TVA QUEBEC HD":               "fr",
		"CA | KIDS > CA - TELETOON HD":                              "en",
		"CA | KIDS > CA - TELENINOS (ES) HD":                        "es",
		"CA | ENTERTAINMENT > CA - TLN TELELATINO HD":               "en",
		"CA | GENERAL > CA - APTN HD":                               "en",
		"CA | GENERAL > CA - OMNI 1 HD":                             "",
		"CA | MUSIC > CA - STINGRAY COUNTRY HD":                     "",
		"CA | MOVIES > CA - ZEE TV CANADA HD":                       "hi",
		"EU | UK | SPORTS > UK - LA LIGA TV FHD":                    "en",
		"EU | UK | SPORTS > UK - BEIN SPORTS 1 ENGLISH HD":          "en",
		"EU | UK | GENERAL > UK - S4C HD":                           "",
		"EU | UK | GENERAL > UK - KANSHI TV SD":                     "pa",
		"EU | IRELAND > IE - TG4 HD":                                "",
		"EU | FRANCE > FR - TF1 HD":                                 "fr",
		"VIP | 4K ULTRA HD > VIP - HARBOR 4K":                       "",
	} {
		out := Run(liveInput(row))
		if len(out.Channels) != 1 || out.Channels[0].Lang != want {
			t.Errorf("%s: %+v, want %q", row, out.Channels, want)
		}
	}
}
