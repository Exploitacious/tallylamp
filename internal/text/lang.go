package text

import "strings"

// langs turns the codes files and probes carry into the two letters everything here
// goes by: ISO 639-2 in both of its spellings, and what some muxers write out.
var langs = map[string]string{
	"eng": "en", "english": "en", "spa": "es", "spanish": "es", "esl": "es", "fre": "fr", "fra": "fr", "french": "fr", "ger": "de", "deu": "de", "german": "de",
	"ita": "it", "italian": "it", "por": "pt", "pob": "pt", "portuguese": "pt", "dut": "nl", "nld": "nl", "dutch": "nl", "pol": "pl", "polish": "pl",
	"rus": "ru", "russian": "ru", "ukr": "uk", "ara": "ar", "arabic": "ar", "tur": "tr", "turkish": "tr", "swe": "sv", "swedish": "sv", "nor": "no", "nob": "no",
	"nno": "no", "nb": "no", "nn": "no", "dan": "da", "danish": "da", "fin": "fi", "finnish": "fi", "gre": "el", "ell": "el", "greek": "el", "rum": "ro", "ron": "ro",
	"hun": "hu", "cze": "cs", "ces": "cs", "slo": "sk", "slk": "sk", "alb": "sq", "sqi": "sq", "hin": "hi", "hindi": "hi", "jpn": "ja", "japanese": "ja",
	"kor": "ko", "korean": "ko", "chi": "zh", "zho": "zh", "chinese": "zh", "cmn": "zh", "yue": "zh", "heb": "he", "iw": "he", "bul": "bg", "srp": "sr", "scc": "sr",
	"hrv": "hr", "scr": "hr", "bos": "bs", "slv": "sl", "mac": "mk", "mkd": "mk", "kur": "ku", "per": "fa", "fas": "fa", "urd": "ur", "pan": "pa", "tam": "ta",
	"tel": "te", "mal": "ml", "kan": "kn", "ben": "bn", "mar": "mr", "tha": "th", "ind": "id", "in": "id", "may": "ms", "msa": "ms", "tgl": "tl", "fil": "tl",
	"vie": "vi", "som": "so", "swa": "sw", "amh": "am", "mlt": "mt", "ice": "is", "isl": "is", "est": "et", "lav": "lv", "lit": "lt", "cat": "ca", "aze": "az",
	"arm": "hy", "hye": "hy", "geo": "ka", "kat": "ka", "lat": "la", "guj": "gu", "gle": "ga", "wel": "cy", "cym": "cy", "baq": "eu", "eus": "eu", "glg": "gl",
}

// Lang is a language code in its short form: "ger", "deu" and "de-AT" are "de". What
// says nothing ("und", "mul") or is no code is "".
func Lang(code string) string {
	s := strings.ToLower(strings.TrimSpace(code))
	if i := strings.IndexAny(s, "-_"); i > 0 {
		s = s[:i]
	}
	if to, ok := langs[s]; ok {
		return to
	}
	switch s {
	case "und", "mul", "zxx", "mis", "qaa", "unk", "nar", "":
		return ""
	}
	if len(s) != 2 && len(s) != 3 || strings.ContainsFunc(s, func(r rune) bool { return r < 'a' || r > 'z' }) {
		return ""
	}
	return s
}

var languageNames = map[string]string{
	"en": "English", "es": "Spanish", "fr": "French", "de": "German", "it": "Italian", "pt": "Portuguese", "nl": "Dutch", "pl": "Polish",
	"ru": "Russian", "uk": "Ukrainian", "ar": "Arabic", "tr": "Turkish", "sv": "Swedish", "no": "Norwegian", "da": "Danish", "fi": "Finnish",
	"el": "Greek", "ro": "Romanian", "hu": "Hungarian", "cs": "Czech", "sk": "Slovak", "sq": "Albanian", "hi": "Hindi", "ja": "Japanese",
	"ko": "Korean", "zh": "Chinese", "he": "Hebrew", "bg": "Bulgarian", "sh": "Serbo-Croatian", "sr": "Serbian", "hr": "Croatian", "sl": "Slovenian",
	"mk": "Macedonian", "ku": "Kurdish", "fa": "Persian", "ur": "Urdu", "pa": "Punjabi", "ta": "Tamil", "te": "Telugu", "ml": "Malayalam",
	"kn": "Kannada", "bn": "Bengali", "mr": "Marathi", "th": "Thai", "id": "Indonesian", "ms": "Malay", "tl": "Filipino", "vi": "Vietnamese",
	"so": "Somali", "sw": "Swahili", "am": "Amharic", "mt": "Maltese", "is": "Icelandic", "et": "Estonian", "lv": "Latvian", "lt": "Lithuanian",
	"ber": "Amazigh", "ca": "Catalan", "az": "Azerbaijani", "hy": "Armenian", "ka": "Georgian", "la": "Latin",
	"or": "Odia", "gu": "Gujarati", "as": "Assamese", "ne": "Nepali", "si": "Sinhala", "bho": "Bhojpuri", "mni": "Manipuri", "ps": "Pashto", "yo": "Yoruba", "ig": "Igbo", "ha": "Hausa",
	"af": "Afrikaans", "zu": "Zulu", "wo": "Wolof", "bm": "Bambara", "cy": "Welsh", "ga": "Irish", "gd": "Scottish Gaelic", "eu": "Basque", "gl": "Galician", "be": "Belarusian", "bs": "Bosnian",
	"lb": "Luxembourgish", "yi": "Yiddish", "se": "Sami", "kk": "Kazakh", "ky": "Kyrgyz", "uz": "Uzbek", "tg": "Tajik", "mn": "Mongolian", "bo": "Tibetan", "km": "Khmer", "my": "Burmese", "lo": "Lao",
	"iu": "Inuktitut", "mi": "Maori", "qu": "Quechua", "ht": "Haitian Creole",
}

// LangName is a language as people call it.
func LangName(code string) string {
	if n, ok := languageNames[strings.ToLower(code)]; ok {
		return n
	}
	return strings.ToUpper(code)
}
