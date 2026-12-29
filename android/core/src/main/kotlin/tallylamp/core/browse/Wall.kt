package tallylamp.core.browse

import java.net.URLDecoder
import kotlinx.serialization.Serializable
import tallylamp.core.wire.Browse
import tallylamp.core.wire.Facet
import tallylamp.core.words.Say

/** The two walls, by the names the server has for them. */
enum class Kind(val id: String, val one: String, val label: String) {
    FILMS("films", "movie", "Movies"),
    SHOWS("shows", "show", "Shows"),
    ;

    companion object {
        fun of(id: String) = entries.firstOrNull { it.id == id } ?: FILMS
    }
}

enum class Sort(val id: String, val label: String) { NEW("new", "New"), RATING("rating", "Rating"), YEAR("year", "Year"), TITLE("title", "A to Z") }

/** What a wall can be narrowed to. [switch]: it is on or off, and the word says what it is when it is on. */
enum class Narrow(val id: String, val label: String, val switch: String? = null) {
    GENRE("genre", "Genre"),
    DECADE("decade", "Years"),
    RATING("rating", "Rating"),
    LANG("lang", "Language"),
    UHD("uhd", "Video", "4K"),
    HDR("hdr", "Video", "HDR"),
    SURROUND("surround", "Audio", "5.1 audio"),
    SUBS("subs", "Subtitles", "Subtitles"),
    UNSEEN("unseen", "Unwatched", "Unwatched"),
    HOUSE("house", "Saved on server", "Saved on server"),
    COLLECTION("collection", "Collection"),
    WORDS("q", "Name"),
    ;

    companion object {
        /** What is in the file. It is learned a few titles at a time, so the wall says how far that has come. */
        val FORMATS = listOf(UHD, HDR, SURROUND, SUBS)
        fun of(id: String) = entries.firstOrNull { it.id == id }
    }
}

/**
 * What a wall is narrowed to and how it is sorted, as the server's address has it. It is part of the page (Page.Wall), so Back and coming back tomorrow mean the same wall. Nothing in it
 * is what holds without a choice: "new" is not written down.
 */
@Serializable
data class Filters(val on: Map<String, String> = emptyMap()) {
    val sort: Sort get() = Sort.entries.firstOrNull { it.id == on["sort"] } ?: Sort.NEW
    val active: List<Narrow> get() = Narrow.entries.filter { it.id in on }

    operator fun get(n: Narrow): String? = on[n.id]
    fun has(n: Narrow) = n.id in on

    fun with(n: Narrow, value: String?): Filters = Filters(if (value == null) on - n.id else on + (n.id to value))
    fun with(sort: Sort): Filters = Filters(if (sort == Sort.NEW) on - "sort" else on + ("sort" to sort.id))
    fun turned(n: Narrow): Filters = with(n, if (has(n)) null else "1")

    /** The sort stays: it is how somebody looks at a wall, not what is on it. */
    val cleared: Filters get() = Filters(on.filterKeys { it == "sort" })

    companion object {
        /** The app path behind a shelf ("/movies/all?genre=comedy"), as the web app has it. Null when it leads somewhere else than to a wall. */
        fun path(more: String): Pair<Kind, Filters>? {
            val kind = when (more.substringBefore('?')) {
                "/movies/all" -> Kind.FILMS
                "/shows/all" -> Kind.SHOWS
                else -> return null
            }
            val known = Narrow.entries.map { it.id } + "sort"
            val said = more.substringAfter('?', "").split('&').filter { '=' in it }.associate { it.substringBefore('=') to URLDecoder.decode(it.substringAfter('='), "UTF-8") }
            return kind to Filters(said.filter { (k, v) -> k in known && v.isNotEmpty() && !(k == "sort" && v == "new") })
        }

        /** A name for an id the server has not sent its name for yet: "science-fiction" is "Science fiction". */
        fun unslug(id: String) = id.replaceFirstChar { it.uppercase() }.replace('-', ' ')

        /** One filter in words, for its button. */
        fun word(n: Narrow, value: String, genres: List<Facet> = emptyList()): String = n.switch ?: when (n) {
            Narrow.GENRE -> genres.firstOrNull { it.id == value }?.name ?: unslug(value)
            Narrow.DECADE -> "${value}s"
            Narrow.RATING -> "$value and up"
            Narrow.LANG -> if (value == "any") "Any language" else Say.language(value)
            Narrow.WORDS -> "“$value”"
            else -> unslug(value)
        }
    }
}

object WallWords {
    /**
     * What stands above the wall, as a sentence with an honest number: "42 crime movies from the 1970s in English". [mine] are the languages the wall keeps to by itself: empty when it also
     * has what is only subtitled in them, or everything.
     */
    fun heading(kind: Kind, total: Int?, f: Filters, genres: List<Facet>, mine: List<String>): String {
        val genre = f[Narrow.GENRE]?.let { Filters.word(Narrow.GENRE, it, genres).lowercase() + " " }.orEmpty()
        val one = genre + kind.one
        val lang = f[Narrow.LANG]
        val langs = if (lang == null) mine else if (lang == "any") emptyList() else listOf(lang)
        val first = listOfNotNull(
            if (total == null) "${one.replaceFirstChar { it.uppercase() }}s" else if (total > 0) Say.many(total, one) else "No ${one}s",
            f[Narrow.COLLECTION]?.let { "in ${Filters.unslug(it)}" },
            f[Narrow.DECADE]?.let { "from the ${it}s" },
            if (lang == "any") "in any language" else if (langs.size > 3) "in your languages" else if (langs.isNotEmpty()) "in ${Say.list(langs.map(Say::language), "or")}" else null,
        ).joinToString(" ")
        val picture = listOfNotNull("4K".takeIf { f.has(Narrow.UHD) }, "HDR".takeIf { f.has(Narrow.HDR) }).joinToString(" ")
        return listOfNotNull(
            first,
            f[Narrow.WORDS]?.let { "called “$it”" },
            f[Narrow.RATING]?.let { "rated $it and up" },
            "in $picture".takeIf { picture.isNotEmpty() },
            "with 5.1 audio".takeIf { f.has(Narrow.SURROUND) },
            "with subtitles".takeIf { f.has(Narrow.SUBS) },
            "not watched yet".takeIf { f.has(Narrow.UNSEEN) },
            "saved on your server".takeIf { f.has(Narrow.HOUSE) },
        ).joinToString(", ")
    }

    /** How many the person's way of following leaves out: "214 left out: no English sound or subtitles". */
    fun held(held: Int, follow: String, mine: List<String>): String {
        val which = if (mine.size in 1..3) Say.list(mine.map(Say::language), "or") else ""
        val why = if (follow == "spoken") "not in ${which.ifEmpty { "your languages" }}" else if (which.isNotEmpty()) "no $which audio or subtitles" else "no audio or subtitles in your languages"
        return "${Say.count(held)} left out: $why"
    }

    /** How much of an answer about what is in the files can be relied on; "" when all of it. */
    fun known(kind: Kind, page: Browse?, f: Filters): String {
        if (page == null || page.of == 0 || page.known >= page.of || Narrow.FORMATS.none(f::has)) return ""
        val rest = if (f.has(Narrow.UHD) || f.has(Narrow.SUBS)) "The others go by the provider's label." else "There may be more among the others."
        return "Video and audio are checked for ${Say.count(page.known)} of ${Say.many(page.of, kind.one)} so far. $rest"
    }
}

/** One mark of the dial beside a wall: a letter, a year, or how far down it is. */
data class Mark(val name: String, val at: Int)

object Dial {
    /**
     * The dial of a wall: the server's letters or years, and where a list has none (sorted by what is new or by rating), even steps through all of it, so that the far end of 117,000 titles is
     * a few presses away in every order. At most [most] marks, which is what stands below each other and can be read. Letters all fit; of years some are left out, and the first and the last stay.
     */
    fun marks(page: Browse?, total: Int, most: Int = 24): List<Mark> {
        val given = page?.jumps.orEmpty().map { Mark(it.name, it.at) }
        if (given.size > 1) return thin(given, most)
        if (total < 60) return emptyList()
        val steps = minOf(12, total / 30)
        return (0 until steps).map { i -> round(total.toLong() * i / steps).let { Mark(if (it == 0) "Top" else short(it), it) } }.distinctBy { it.at }
    }

    /** Which mark stands for what is at [index]. */
    fun of(marks: List<Mark>, index: Int): Int = marks.indexOfLast { it.at <= index }.coerceAtLeast(0)

    private fun thin(all: List<Mark>, most: Int): List<Mark> = if (all.size <= most) all else (0 until most).map { all[(it.toLong() * (all.size - 1) / (most - 1)).toInt()] }.distinct()

    /** To what fits a dial and somebody can say: 9,750 is 9,700. */
    private fun round(n: Long): Int = (if (n >= 10_000) 1000 else if (n >= 1000) 100 else 10).let { (n / it * it).toInt() }

    /** "9.7k", "97k": a dial is narrow. */
    private fun short(n: Int) = if (n < 1000) "$n" else if (n % 1000 == 0) "${n / 1000}k" else "%.1fk".format(java.util.Locale.US, n / 1000.0)
}
