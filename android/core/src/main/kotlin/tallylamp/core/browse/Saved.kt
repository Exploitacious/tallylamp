package tallylamp.core.browse

import tallylamp.core.wire.Card
import tallylamp.core.wire.Library
import tallylamp.core.wire.SavedProgram
import tallylamp.core.words.Say

/** The programs of TV somebody has saved for later, as cards that say what can be done with each now. */
object Saved {
    /** By its channel and its hour, as the house keeps it and as a reminder does. */
    fun key(channel: String, start: Long) = "$channel@$start"

    fun has(l: Library?, key: String): Boolean = l?.programs?.any { it.key == key } == true

    /**
     * Whether the watchlist has by now more of what "Clear" was to empty ([kind]: "films", "shows", "programs" or "all") than the question [named]: saved programs go by their key, the rest by the title's. The
     * house empties a whole kind, so it is not asked to once something has come to it since.
     */
    fun holdsMore(now: Library, kind: String, named: Set<String>): Boolean {
        val titles = now.watchlist.filter { kind == "all" || kind == "${it.kind}s" }.map { it.key }
        val programs = if (kind == "all" || kind == "programs") now.programs.map { it.key } else emptyList()
        return (titles + programs).any { it !in named }
    }

    /** Something plays it now: it is on, it was recorded, or the archive has it. A word of a newer house is none of these. */
    fun plays(p: SavedProgram): Boolean = p.card.play != null && p.state in setOf("on", "recorded", "archive")

    fun card(p: SavedProgram, say: Say, now: Long): Card = Card(
        p.channel, "program", p.card.title, sub = if (p.card.kind == "program") p.card.sub else "", hue = p.card.hue, logo = p.card.logo, plate = p.card.plate, starts = p.start, ends = p.stop, listed = true,
        play = p.card.play, progress = p.card.progress, seen = p.card.seen, about = p.card.about,
        why = when (p.state) {
            "coming", "on" -> "" // when it is stands on it, and so does that it is on
            "recorded" -> "Recorded"
            "archive" -> if (p.until > now) "Available until ${Say.midway(say.day(p.until, now))}" else "Still available"
            else -> p.goes.ifEmpty { "No longer available" }
        },
    )

    /** What can be watched now first, then what is to come, the next one first; and what nobody can have any more at the end. */
    fun ordered(all: List<SavedProgram>): List<SavedProgram> = all.sortedWith(compareBy({ if (it.state == "on") 0 else if (plays(it)) 1 else if (it.state == "coming") 2 else 3 }, { if (it.state == "coming") it.start else -it.start }))
}
