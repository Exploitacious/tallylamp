package tallylamp.player

/** What somebody took from a list. It is looked for by its id first, and by what it was when the list has changed. */
internal data class Pick(val id: String, val like: Track)

/**
 * Two kinds of captions are announced and one of them may never say a word. Which one speaks shows after a while, and in the first
 * moments either can be first. Changing over loses the line that stands, so it is done once, and only when the chosen one stays silent
 * for some seconds while the other talks.
 */
internal class Turn(private val afterMs: Long = 4000) {
    private var since = -1L

    fun look(now: Long, captions: List<Track>): Boolean {
        val waits = captions.any { it.chosen && it.silent } && captions.any { !it.silent }
        if (!waits) since = -1
        else if (since < 0) since = now
        return waits && now - since >= afterMs
    }
}

/** Which sound and which words play, out of what is there. Pure, so that every rule can be tried without a player. */
internal object Choice {

    fun sound(all: List<Track>, w: Wishes, pick: Pick? = null): Track? {
        val here = all.filter { it.kind == Track.Kind.SOUND && it.playable }
        if (here.isEmpty()) return null
        find(here, pick)?.let { return it }
        // The language first. Then whether it is for people who cannot see, what the file begins with, and the best of what is left.
        return here.withIndex().minWithOrNull(
            compareBy<IndexedValue<Track>> { (_, t) -> rank(t.lang, w.sound) }
                .thenBy { (_, t) -> if (t.described == w.described) 0 else 1 }
                .thenBy { (_, t) -> if (w.stereo && t.channels > 2) 1 else 0 }
                .thenBy { (_, t) -> if (t.first) 0 else 1 }
                .thenByDescending { (_, t) -> t.channels }
                .thenBy { it.index },
        )?.value
    }

    /** [spoken] is the language of the sound that plays, "" when nobody knows. [off]: somebody turned them off by hand. */
    fun words(all: List<Track>, w: Wishes, spoken: String, pick: Pick? = null, off: Boolean = false): Track? {
        val here = all.filter { it.playable && it.kind != Track.Kind.SOUND && it.kind != Track.Kind.PICTURE }
        if (off || here.isEmpty()) return null
        find(here, pick)?.let { return it }
        val subtitles = here.filter { it.kind != Track.Kind.CAPTIONS }
        val captions = here.filter { it.kind == Track.Kind.CAPTIONS }
        when (val want = w.words) {
            is Words.In -> {
                val follows = want.knows.any { Tongues.same(it, spoken) }
                if (!want.foreign || !follows && spoken.isNotEmpty()) {
                    best(subtitles.filter { !it.forced }, want.langs)?.let { return it }
                    best(captions, want.langs)?.let { return it }
                    // A channel seldom says which language its captions are in, and then it is that of the channel.
                    captions.filter { it.lang.isEmpty() }.minByOrNull(::order)?.let { return it }
                }
            }
            Words.Off -> Unit
        }
        if (w.captions) captions.minWithOrNull(compareBy({ rank(it.lang, w.sound) }, ::order))?.let { return it }
        // The few lines in another language that are translated for everybody go with the sound of the same language.
        return subtitles.firstOrNull { it.forced && Tongues.same(it.lang, spoken) }
    }

    private fun best(from: List<Track>, langs: List<String>): Track? =
        from.filter { rank(it.lang, langs) < langs.size }.minWithOrNull(compareBy({ rank(it.lang, langs) }, ::order))

    /**
     * Text before pictures, as its size is ours; the plain ones before those for the deaf; what has said something before what has not. What lies beside the picture somebody went and got, because
     * what is in it was not to be had or not good enough: of two that are alike it is the one.
     */
    private fun order(t: Track): Int =
        2 * ((if (t.silent) 8 else 0) + (if (t.kind == Track.Kind.SUBTITLE_PICTURES) 4 else 0) + (if (t.described) 2 else 0) + if (t.codec == "cea708") 1 else 0) + if (t.beside) 0 else 1

    private fun rank(lang: String, langs: List<String>): Int =
        langs.indexOfFirst { Tongues.same(it, lang) }.let { if (it < 0) langs.size else it }

    private fun find(here: List<Track>, pick: Pick?): Track? {
        if (pick == null) return null
        return here.firstOrNull { it.id == pick.id && it.kind == pick.like.kind }
            ?: here.firstOrNull { it.kind == pick.like.kind && Tongues.same(it.lang, pick.like.lang) && it.described == pick.like.described && it.codec == pick.like.codec }
            ?: here.firstOrNull { it.kind == pick.like.kind && Tongues.same(it.lang, pick.like.lang) }
    }
}
