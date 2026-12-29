package tallylamp.core.browse

import tallylamp.core.wire.Card
import tallylamp.core.wire.Library
import tallylamp.core.wire.Row
import tallylamp.core.wire.SavedProgram
import tallylamp.core.wire.WatchlistRemove
import tallylamp.core.words.Say

/** The programs of TV somebody has saved for later, as cards that say what can be done with each now. */
object Saved {
    /** By its channel and its hour, as the house keeps it and as a reminder does. */
    fun key(channel: String, start: Long) = "$channel@$start"

    fun has(l: Library?, key: String): Boolean = l?.programs?.any { it.key == key } == true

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

/**
 * What is taken off the Watchlist page. A card there is told by its shelf and its item: a saved program and a reminder of one broadcast have the same key and are two things, so the ticks, their number and
 * the removal all go by [pick].
 */
object Taking {
    const val PROGRAMS = "list-programs"
    const val FILMS = "list-films"
    const val SHOWS = "list-shows"
    const val REMINDERS = "list-told"
    const val CHANNELS = "list-channels"

    fun pick(shelf: String, c: Card) = "$shelf/${c.id}"

    /** Of the [picks]: what the server takes off in one step, each in its own list, and the favorite channels, which go their own way. */
    fun of(rows: List<Row>, picks: Set<String>): Pair<WatchlistRemove, List<String>> {
        fun on(shelf: String) = rows.filter { it.id == shelf }.flatMap { r -> r.cards.filter { pick(shelf, it) in picks } }
        return WatchlistRemove((on(FILMS) + on(SHOWS)).map { it.key }, on(PROGRAMS).map { it.id }, on(REMINDERS).map { it.id }) to on(CHANNELS).map { it.key }
    }

    /**
     * The one sentence about a removal: how many [went] of those [asked] for, and of those that [stayed] why the server said they did. [name] (a title ticked alone, or what "Clear" counted) is said only
     * where all of them went: another screen may have taken some off meanwhile, or all.
     */
    fun said(went: Int, asked: Int, name: String?, stayed: Int, why: String): String =
        if (went == 0 && stayed == 0) "Already removed from your watchlist."
        else "Removed ${name?.takeIf { went == asked } ?: Say.count(went)} from your watchlist." + if (stayed == 0) "" else " ${Say.count(stayed)} ${if (stayed == 1) "was" else "were"} not removed. ${Say.sentence(why)}"
}
