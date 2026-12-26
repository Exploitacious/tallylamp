package tallylamp.core.browse

import tallylamp.core.wire.Card
import tallylamp.core.wire.EpisodeLine
import tallylamp.core.wire.Season
import tallylamp.core.wire.Target
import tallylamp.core.wire.TitlePage
import tallylamp.core.words.Say

/** What the page of a film or a show works out from the server's answer: what the big button does, which episode is next, and what a mark covers. */
object Episodes {
    /** "s:x/2/4": the show, the season, the episode. */
    data class Parts(val show: String, val season: Int, val number: Int)

    fun parts(key: String): Parts? = key.split('/').takeIf { it.size == 3 }?.let { (show, s, n) -> Parts(show, s.toIntOrNull() ?: return null, n.toIntOrNull() ?: return null) }

    private fun code(key: String) = parts(key)?.let { if (it.season == 0) "special ${it.number}" else "S${it.season} E${it.number}" }.orEmpty()

    /** Specials have no place in the story, so they come last whatever number the provider gave them. */
    fun inOrder(seasons: List<Season>): List<Season> = seasons.sortedWith(compareBy({ it.number == 0 }, { it.number }))

    fun name(s: Season): String = s.name.ifEmpty { if (s.number == 0) "Specials" else "Season ${s.number}" }

    /** [episode]: the one it is about. [resumes]: there is a place to go back on, so another button starts from the beginning. */
    data class Primary(val label: String, val target: Target, val resumes: Boolean, val episode: String? = null)

    /**
     * What the big button says and does. It never promises more than it knows: a show whose episodes have not arrived has no button yet, and one that was watched to the end says so.
     */
    fun primary(page: TitlePage, seen: (String, Boolean) -> Boolean): Primary? {
        if (page.card.kind != "show") {
            val p = page.card.progress ?: page.resume?.progress
            val target = Target(page.card.key)
            if (p != null) return Primary("Resume, ${Say.place(p.pos)}", target, true)
            return Primary(if (seen(page.card.key, page.card.seen)) "Watch again" else "Play", target, false)
        }
        val all = story(page.seasons).flatMap { it.episodes }
        if (all.isNotEmpty() && all.all { seen(it.key, it.seen) }) return all[0].key.let { Primary("Watch again from ${code(it)}", Target(it, at = 0.0), false, it) }
        val next = page.resume?.takeIf { parts(it.key) != null }
        val key = next?.key ?: all.firstOrNull()?.key ?: return null
        // The server gives a place only where there is one to go on from.
        next?.progress?.let { p -> return Primary("Resume ${code(key)}" + if (p.dur > p.pos) ", ${Say.left((p.dur - p.pos).toLong())}" else "", Target(key), true, key) }
        return Primary("Play ${code(key)}", Target(key), false, key)
    }

    /** What tells the story: not the specials, unless there is nothing else. */
    private fun story(seasons: List<Season>) = inOrder(seasons).let { all -> all.filter { it.number > 0 }.ifEmpty { all } }

    /** The season a page opens at: that of the next episode, else the first. */
    fun opensAt(seasons: List<Season>, next: String?): Int = inOrder(seasons).let { all ->
        next?.let(::parts)?.let { p -> all.indexOfFirst { it.number == p.season } }?.takeIf { it >= 0 } ?: 0
    }

    /** Every episode up to and including this one that is not marked yet, in the order of the story. */
    fun upTo(seasons: List<Season>, key: String, seen: (EpisodeLine) -> Boolean): List<String> {
        val mine = seasons.firstOrNull { s -> s.episodes.any { it.key == key } } ?: return emptyList()
        // A special stands alone, and marking the story does not mark the specials.
        val line = if (mine.number == 0) mine.episodes else inOrder(seasons).filter { it.number > 0 }.flatMap { it.episodes }
        return line.take(line.indexOfFirst { it.key == key } + 1).filterNot(seen).map { it.key }
    }

    /** The one before or after another in the story, for the buttons of the player. */
    fun beside(seasons: List<Season>, key: String, by: Int): EpisodeLine? {
        val line = if (parts(key)?.season == 0) seasons.firstOrNull { it.number == 0 }?.episodes.orEmpty() else inOrder(seasons).filter { it.number > 0 }.flatMap { it.episodes }
        val at = line.indexOfFirst { it.key == key }
        return if (at < 0) null else line.getOrNull(at + by)
    }

    /** An episode as the tile it is everywhere else. */
    fun card(page: TitlePage, e: EpisodeLine) = Card(
        key = e.key, kind = "episode", title = page.card.title, sub = e.name, wide = e.stillId, poster = page.card.poster, hue = page.card.hue, tone = page.card.tone,
        progress = e.progress, seen = e.seen, inHouse = e.inHouse, play = Target(e.key),
    )

    /** A trailer is the provider's text: only a real address becomes a button. */
    fun trailer(raw: String): String? = when {
        Regex("[\\w-]{11}").matches(raw) -> "https://www.youtube.com/watch?v=$raw"
        raw.startsWith("https://") || raw.startsWith("http://") -> raw
        else -> null
    }

    /** "Back to 1:21:04, where Kitchen was at 9:40 PM": the way back to a place that was left far behind. */
    fun before(p: tallylamp.core.wire.Progress, here: String, now: Long, say: Say): Pair<String, String> {
        val at = say.time(p.updated, now)
        val who = if (p.where.isNotEmpty() && p.where != here) "${p.where} was" else "you were"
        return "Back to ${Say.place(p.pos)}" to "where $who ${if (at[0].isDigit()) "at $at" else Say.midway(at)}"
    }
}
