package tallylamp.core.watch

import kotlin.math.abs
import tallylamp.core.wire.Subtitle
import tallylamp.core.wire.SubtitleOffer
import tallylamp.core.wire.SubtitleOffers
import tallylamp.core.words.Say

/** What is said of subtitles the house keeps beside a film, and of those it can get. */
object SubtitleWords {
    private fun joined(vararg words: String) = words.filter { it.isNotEmpty() }.joinToString(", ").replaceFirstChar { it.uppercase() }

    /** Files are called with dots where a person writes a space; one before "de" or "forced" at the end is as good as any other. */
    fun named(file: String): String = if (' ' in file.trim()) file.trim() else file.trim('.', ' ').replace('.', ' ')

    /** Under the language of one that is here, where it is said too whom it is for. */
    fun of(s: Subtitle): String = joined(
        if (languageOf(s.lang).isEmpty()) "" else named(s.name), if (s.machine) "translated by a machine" else "", if (s.online) "from OpenSubtitles" else "from a file",
        if (s.shift == 0) "" else "%.1f s %s".format(java.util.Locale.US, abs(s.shift) / 1000.0, if (s.shift > 0) "later" else "sooner"),
    )

    /** Under the name of one that can be had: what helps to choose, the most telling first. */
    fun of(o: SubtitleOffer): String = joined(
        languageOf(o.lang), if (o.match) "made for this very file" else "", if (o.hearing) roleOf("hearing") else "", if (o.foreign) "only what is said in another language" else "",
        if (o.machine) "translated by a machine" else if (o.ai) "translated by a computer model" else "", if (o.fps > 0) "for ${rateOf(o.fps)} pictures a second" else "", Say.many(o.downloads, "download"),
    )

    /** What is left of the day's downloads; empty when the service has not said. */
    fun left(o: SubtitleOffers, say: Say, now: Long): String {
        val left = o.left ?: return ""
        val again = if (left == 0 && o.reset > now) ". New ones ${Say.midway(say.time(o.reset, now))}" else ""
        return (if (left == 0) "No downloads left today" else "$left${if (o.allowed > 0) " of ${o.allowed}" else ""} ${if (left == 1 && o.allowed <= 1) "download" else "downloads"} left today") + again
    }
}
