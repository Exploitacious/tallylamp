package tallylamp.player

import java.util.Locale
import java.util.MissingResourceException

/** Languages come as "en", "eng", "en-US", and for some as "ger" or "deu". */
object Tongues {
    // The old library codes that ISO 639-2 keeps beside the ones Java knows.
    private val old = mapOf(
        "alb" to "sqi", "arm" to "hye", "baq" to "eus", "bur" to "mya", "chi" to "zho", "cze" to "ces", "dut" to "nld",
        "fre" to "fra", "geo" to "kat", "ger" to "deu", "gre" to "ell", "ice" to "isl", "mac" to "mkd", "may" to "msa",
        "mao" to "mri", "per" to "fas", "rum" to "ron", "slo" to "slk", "tib" to "bod", "wel" to "cym",
    )

    /** Three letters, or "" for no language: "und", "mul" and "zxx" say that nobody knows. */
    fun key(lang: String?): String {
        val s = lang.orEmpty().trim().lowercase(Locale.ROOT).substringBefore('-').substringBefore('_')
        if (s.length !in 2..3 || s == "und" || s == "mul" || s == "zxx" || s == "mis" || s == "qaa") return ""
        if (s.length == 3) return old[s] ?: s
        return try {
            Locale.forLanguageTag(s).isO3Language
        } catch (_: MissingResourceException) {
            s
        }
    }

    fun same(a: String?, b: String?): Boolean = key(a).let { it.isNotEmpty() && it == key(b) }
}
