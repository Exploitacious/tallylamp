package tallylamp.core.watch

import java.util.Locale
import java.util.MissingResourceException
import tallylamp.core.wire.Quality

// What is true of picture and sound, in the words of the banner. Never what a label claims: a height that nobody has measured is not said.

/** A sound as it is heard: its codec and how many channels it has. */
data class Heard(val codec: String, val channels: Int, val lang: String = "", val name: String = "", val role: String = "")

/** "1080i 59.94", "HDR10", "Dolby 5.1". [numbers]: "1920 x 1080" instead of "1080p". [mbits]: how much comes in, too. */
fun factsOf(q: Quality, rate: Double, sound: Heard?, numbers: Boolean = false, mbits: Boolean = false): List<String> = buildList {
    if (q.measured && q.height > 0) add(listOf(if (numbers) "${q.width} x ${q.height}" else lines(q), rateOf(if (rate > 0) rate else if (q.interlace) q.fps * 2 else q.fps)).filter { it.isNotEmpty() }.joinToString(" "))
    rangeOf(q)?.let(::add)
    if (sound != null) soundOf(sound.codec, sound.channels).let { if (it.isNotEmpty()) add(it) }
    if (mbits && q.kbps > 0) add(megabits(q.kbps))
}

/** "1080i", by what the picture is called and not by its exact dots: a wide film of 1920 by 804 is 1080p. */
fun lines(q: Quality): String {
    val name = when {
        q.width >= 3200 || q.height >= 2000 -> return "4K"
        q.width >= 1800 || q.height >= 1000 -> 1080
        q.width >= 1200 || q.height >= 700 -> 720
        q.height >= 560 -> 576
        q.height >= 400 -> 480
        else -> q.height
    }
    return "$name${if (q.interlace) "i" else "p"}"
}

/** "59.94", "50", "23.98". */
fun rateOf(fps: Double): String = if (fps <= 0) "" else "%.2f".format(Locale.US, fps).trimEnd('0').trimEnd('.')

private fun rangeOf(q: Quality): String? = when {
    q.range == "dv" || q.dv > 0 -> "Dolby Vision"
    q.range == "hlg" -> "HLG"
    q.range == "hdr10+" -> "HDR10+"
    q.range.startsWith("hdr") || q.hdr -> "HDR10"
    else -> null
}

/** "Dolby 5.1", "DTS 5.1", "Stereo". A name is said only where it tells the receiver's lamp from another. */
fun soundOf(codec: String, channels: Int): String {
    val by = when (codec.lowercase(Locale.ROOT)) {
        "ac3", "eac3", "ac-3", "e-ac-3" -> "Dolby"
        "truehd" -> "Dolby TrueHD"
        "dts", "dca", "dtshd" -> "DTS"
        else -> ""
    }
    val many = when (channels) {
        0 -> ""
        1 -> "Mono"
        2 -> return "Stereo"
        in 3..5 -> "$channels.0"
        6 -> "5.1"
        7 -> "6.1"
        else -> "7.1"
    }
    return "$by $many".trim()
}

fun megabits(kbps: Int): String = "%.1f Mbps".format(Locale.US, kbps / 1000.0)

/** "English" for "en", "eng" and "en-US"; empty when nobody knows. */
fun languageOf(code: String): String {
    val s = code.trim().lowercase(Locale.ROOT).substringBefore('-').substringBefore('_')
    if (s.length !in 2..3 || s in NO_LANGUAGE) return ""
    val two = if (s.length == 2) s else BY_THREE[LIBRARY[s] ?: s] ?: s
    return Locale.forLanguageTag(two).getDisplayLanguage(Locale.US).takeIf { !it.equals(two, ignoreCase = true) }.orEmpty()
}

private val NO_LANGUAGE = setOf("und", "mul", "zxx", "mis", "qaa")
private val LIBRARY = mapOf(
    "alb" to "sqi", "arm" to "hye", "baq" to "eus", "bur" to "mya", "chi" to "zho", "cze" to "ces", "dut" to "nld", "fre" to "fra", "geo" to "kat", "ger" to "deu",
    "gre" to "ell", "ice" to "isl", "mac" to "mkd", "may" to "msa", "mao" to "mri", "per" to "fas", "rum" to "ron", "slo" to "slk", "tib" to "bod", "wel" to "cym",
)
private val BY_THREE: Map<String, String> by lazy {
    buildMap {
        for (it in Locale.getISOLanguages()) try {
            put(Locale.forLanguageTag(it).isO3Language, it)
        } catch (_: MissingResourceException) {
            // a language Java has no three letters for is asked for by its two
        }
    }
}

/** What one audio track is called in a list: "English", "Spanish, audio description", "Audio 2". */
fun soundName(h: Heard, nth: Int): String = listOf(languageOf(h.lang).ifEmpty { h.name.ifEmpty { "Audio $nth" } }, roleOf(h.role)).filter { it.isNotEmpty() }.joinToString(", ")

fun roleOf(role: String): String = when (role) {
    "described" -> "audio description"
    "hearing" -> "for the hard of hearing"
    "commentary" -> "commentary"
    "effects" -> "music and effects"
    "dialogue" -> "clear dialog"
    "emergency" -> "emergency"
    "voiceover" -> "voice-over"
    else -> ""
}
