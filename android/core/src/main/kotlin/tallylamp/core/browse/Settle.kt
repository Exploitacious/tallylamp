package tallylamp.core.browse

import tallylamp.core.wire.Card
import tallylamp.core.wire.Home
import tallylamp.core.wire.Lead
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Row
import tallylamp.core.wire.Target

/** What a card is on a shelf: its key, and for a program, which goes by the key of its channel, the hour too. Reminders say it so. */
val Card.id: String get() = if (kind == "program") "$key@$starts" else key

/** The film or show a card is about: an episode counts for its show. */
val Card.titleKey: String get() = key.substringBefore('/')

/**
 * What a page of shelves shows when a new answer arrives. The first one after opening is taken as it is; after that somebody is looking, and a page that moves under a thumb plays the wrong
 * thing. So words and progress change, what is gone goes, and whatever is new waits at the end of its row until the next visit. The web app keeps still in the same way
 * (web/src/routes/home/settle.ts).
 */
object Settle {
    /** The row of what is on TV for a person: its cards are each a thing at an hour, and every answer deals them anew. */
    private const val TV = "on-for-you"

    /** The server's lead, unless the person has just taken it away. */
    fun lead(home: Home, gone: (Card) -> Boolean): Lead? {
        home.lead?.let { if (!gone(it.card)) return it }
        home.rows.firstOrNull { it.id == "continue" }?.cards?.firstOrNull { !gone(it) }?.let { return Lead(it, "Continue", "Resume") }
        return home.rows.flatMap { it.cards }.firstOrNull { it.kind == "channel" && !gone(it) }?.let { Lead(it, "On now", "Watch ${it.title}") }
    }

    /**
     * A card of that row which a new deal leaves out is not gone: it stays until it is over, unless it was hidden or refused. Not one that was offered from the start, which holds only as
     * long as the server says so.
     */
    private fun holds(c: Card, now: Long, away: (Card) -> Boolean): Card? = when {
        c.ends <= now || (c.play?.start ?: 0) > 0 || away(c) -> null
        // Begun since it was dealt: the card says so itself, or the page would go on asking for it.
        c.starts <= now -> c.copy(on = OnAir(c.title, c.starts, c.ends), play = Target(c.key))
        else -> c
    }

    private fun sameOrder(shown: List<Card>, fresh: List<Card>, now: Long, away: (Card) -> Boolean): List<Card> {
        val next = fresh.associateByTo(LinkedHashMap()) { it.id }
        val held = HashSet<String>() // by title: another showing of what is held and still to come is not added beside it
        val kept = shown.mapNotNull { c ->
            next[c.id] ?: (if (now > 0) holds(c, now, away) else null)?.also { if (c.starts > now) held += c.title }
        }
        kept.forEach { next.remove(it.id) }
        return kept + next.values.filter { it.title !in held }
    }

    /** Rows and their cards stay where they are. */
    fun rows(shown: List<Row>, fresh: List<Row>, now: Long = 0, away: (Card) -> Boolean = { false }): List<Row> {
        val next = fresh.associateByTo(LinkedHashMap()) { it.id }
        val kept = shown.mapNotNull { r ->
            // The row of TV stays for what it holds, also when the new answer has no such row.
            val it = next[r.id] ?: if (r.id == TV) r.copy(cards = emptyList()) else null
            it?.copy(cards = sameOrder(r.cards, it.cards, if (r.id == TV) now else 0, away))
        }
        kept.forEach { next.remove(it.id) }
        val all = kept + next.values
        // A game that is held there is not among the others as well.
        val there = all.firstOrNull { it.id == TV }?.cards.orEmpty().map { it.key }.toSet()
        return all.map { r -> if (r.id == "tonight") r.copy(cards = r.cards.filter { it.key !in there }) else r }
    }

    /** [over]: what the shown lead was about is no longer so, such as something to join that has stopped. */
    fun home(shown: Home, fresh: Home, over: Boolean, now: Long = 0, away: (Card) -> Boolean = { false }): Home =
        fresh.copy(lead = if (over || shown.lead == null || shown.lead.card.key == fresh.lead?.card?.key) fresh.lead else shown.lead, rows = rows(shown.rows, fresh.rows, now, away))

    /** Without the programs of the row of TV that are over: the server may say the same as before, and then no new answer comes. */
    fun current(home: Home, now: Long): Home {
        fun ended(c: Card) = c.kind == "program" && c.ends in 1..now
        if (home.rows.none { r -> r.id == TV && r.cards.any(::ended) }) return home
        return home.copy(rows = home.rows.map { r -> if (r.id == TV) r.copy(cards = r.cards.filterNot(::ended)) else r })
    }

    /** Something that is shown has ended, or has begun: time to ask again. */
    fun outrun(cards: Iterable<Card>, now: Long): Boolean = cards.any { c ->
        c.kind != "recording" && (c.on?.let { it.stop in (now - 6 * 3600 + 1)..now } ?: (c.starts in 1..now))
    }

    /**
     * What a channel shows at a moment. A card is as old as the answer it came with: when its program is over, the next one it named is on, and saying so beats an empty tile until the new
     * answer is here.
     */
    fun on(on: OnAir?, now: Long): OnAir? = when {
        on == null -> null
        on.stop > now -> on
        on.next.isNotEmpty() && now - on.stop < 30 * 60 -> OnAir(on.next, on.stop, 0)
        else -> null
    }
}
