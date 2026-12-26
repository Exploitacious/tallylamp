package tallylamp.core.browse

import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard

/** Something that can be done with a card. What it is called for this card at this moment is in [Entry]. */
enum class Do {
    PLAY, RESTART, OPEN, EPISODES, LATER, STAR, HIDE, RECORD, RECORD_ALL, REMIND, ANYWAY, FEED, LIST, SEEN, FORGET, MORE, LESS, FOLLOW, SEARCH, FORGET_ENTRY,
}

/** One line of the menu. [on]: it is so already, and pressing takes it back. [arg]: which feed, or which team. */
data class Entry(val does: Do, val label: String, val note: String = "", val on: Boolean = false, val arg: String = "")

/** What a person can do here: a child records nothing, and a house may have no room for recordings. */
data class May(val record: Boolean = true)

/** Everything that holding OK offers, by what the card is. The first one is what OK alone does, or would do. */
object Menus {
    /** Whether pressing play shows a picture now. A game and a program go by the hour: the answer that says so may be late. */
    fun isOn(c: Card, now: Long): Boolean = when (c.kind) {
        "program" -> !(c.ends in 1..now) && (c.on != null || c.starts in 1..now)
        "event" -> c.on != null || c.starts in 1..now && !(c.ends in 1..now)
        else -> c.kind == "channel" || c.play != null
    }

    /** It is over, and its channel can still play it from its start. */
    fun isPast(c: Card, now: Long): Boolean = c.kind == "program" && c.ends in 1..now && (c.play?.start ?: 0) > 0

    /** Whether OK plays it. */
    fun plays(c: Card, now: Long) = isOn(c, now) || isPast(c, now)

    /** The reminder of a program goes by its channel and its start, that of a game by the game. */
    fun reminder(c: Card): String = c.id

    fun of(c: Card, m: Marked, now: Long, may: May, reminded: Boolean = false): List<Entry> = when (c.kind) {
        "channel" -> channel(c, m, now, may)
        "event", "program" -> coming(c, m, now, may, reminded)
        "person" -> listOf(Entry(Do.SEARCH, "Movies and shows with them"))
        "recording" -> listOfNotNull(
            Entry(Do.PLAY, if (c.progress != null) "Resume" else "Play"),
            Entry(Do.RESTART, "Start over").takeIf { c.progress != null },
            seen(c, m),
        )
        else -> title(c, m)
    }

    private fun channel(c: Card, m: Marked, now: Long, may: May) = listOfNotNull(
        Entry(Do.PLAY, "Watch"),
        Entry(Do.LATER, "What's on later"),
        if (m.star(c)) Entry(Do.STAR, "Take off favorites", on = true) else Entry(Do.STAR, "Add to favorites"),
        c.on?.takeIf { it.stop > now && may.record }?.let { Entry(Do.RECORD, "Record ${it.title}") },
        Entry(Do.HIDE, "Hide this channel", "It stays in search, under Show everything"),
    )

    /** What is to come begins with Remind: that is what somebody wants who finds it hours before. */
    private fun coming(c: Card, m: Marked, now: Long, may: May, reminded: Boolean): List<Entry> {
        val on = isOn(c, now)
        val past = isPast(c, now)
        val told = m.has(Of.REMINDED, reminder(c), reminded)
        return listOfNotNull(
            if (past) Entry(Do.PLAY, "Play", "From the archive of its channel") else if (on) Entry(Do.PLAY, "Watch") else null,
            if (!on && c.starts > now) Entry(Do.REMIND, if (told) "Don't remind me" else "Remind me", on = told) else null,
            if (may.record && !past) Entry(Do.RECORD, "Record") else null,
            if (may.record && c.kind == "program") Entry(Do.RECORD_ALL, "Record every episode") else null,
            if (!on && c.kind == "event") Entry(Do.ANYWAY, "Tune anyway", "It may be dark until it starts") else null,
            if (c.kind == "program") Entry(Do.LATER, if (c.sub.isNotEmpty()) "What's on ${c.sub}" else "What's on that channel") else null,
        ) + if (c.about.isNotEmpty()) listOf(Entry(Do.OPEN, "About it")) + taste(c, m) else emptyList()
    }

    private fun title(c: Card, m: Marked): List<Entry> {
        val going = c.progress != null
        return listOfNotNull(
            Entry(Do.PLAY, if (going) "Resume" else if (c.kind == "show") "Play the next episode" else "Play"),
            Entry(Do.RESTART, "Start over").takeIf { going },
            Entry(if (c.kind == "episode") Do.EPISODES else Do.OPEN, if (c.kind == "episode") "All episodes" else "About it"),
            if (m.listed(c)) Entry(Do.LIST, "Take off my list", on = true) else Entry(Do.LIST, "Add to my list"),
            seen(c, m),
            Entry(Do.FORGET, "Take out of Continue watching").takeIf { going },
        ) + taste(c, m)
    }

    private fun seen(c: Card, m: Marked) = m.seen(c).let { Entry(Do.SEEN, if (it) "Mark as not watched" else "Mark as watched", on = it) }

    /** Choosing what was said takes it back. */
    private fun taste(c: Card, m: Marked): List<Entry> = m.taste(c).let { is_ ->
        listOf(
            if (is_ == Marked.MORE) Entry(Do.MORE, "Take back “More like this”", on = true) else Entry(Do.MORE, "More like this"),
            if (is_ == Marked.LESS) Entry(Do.LESS, "Take back “Not for me”", on = true) else Entry(Do.LESS, "Not for me"),
        )
    }

    /** A game on the board, which knows its feeds and its two sides. [followed]: by the key of a team. */
    fun game(e: EventCard, m: Marked, now: Long, may: May, reminded: Boolean, records: Boolean, followed: (String) -> Boolean): List<Entry> {
        val live = Board.isLive(e, now)
        val told = m.has(Of.REMINDED, e.key, reminded || e.reminder)
        val rec = m.has(Of.RECORDED, e.key, records || e.record)
        return listOfNotNull(
            if (live) Entry(Do.PLAY, "Watch") else null,
            if (!live && e.begins > now) Entry(Do.REMIND, if (told) "Don't remind me" else "Remind me", on = told) else null,
            if (may.record) Entry(Do.RECORD, if (rec) "Don't record" else "Record", on = rec) else null,
            if (!live) Entry(Do.ANYWAY, "Tune anyway", "It may be dark until it starts") else null,
        ) + (if (e.feeds.size > 1) e.feeds.map { Entry(Do.FEED, "Watch ${it.label}", arg = it.source) } else emptyList()) +
            listOfNotNull(e.away, e.home).filter { it.key.isNotEmpty() }.map { s ->
                val on = m.has(Of.FOLLOWED, s.key, followed(s.key))
                Entry(Do.FOLLOW, if (on) "Stop following ${s.name}" else "Follow ${s.name}", on = on, arg = s.key)
            }
    }

    /** The big button of something prominent, such as the best answer of a search: what OK does there, in words. */
    fun first(c: Card, m: Marked, now: Long, reminded: Boolean = false): Entry {
        val rest = c.progress?.takeIf { it.dur > it.pos }?.let { Say.left((it.dur - it.pos).toLong()) }
        val episode = if (c.kind == "show" || c.kind == "episode") Say.episode(c.play?.key ?: c.key) else ""
        return when {
            c.kind == "person" -> Entry(Do.SEARCH, "See what they are in")
            isPast(c, now) -> Entry(Do.PLAY, "Play")
            (c.kind == "event" || c.kind == "program") && !isOn(c, now) -> m.has(Of.REMINDED, reminder(c), reminded).let { Entry(Do.REMIND, if (it) "You'll get a reminder" else "Remind me", on = it) }
            c.kind == "show" && c.play == null -> Entry(Do.OPEN, "Open")
            c.kind in LIVE -> Entry(Do.PLAY, "Watch")
            else -> Entry(Do.PLAY, listOfNotNull(listOf(if (rest != null) "Resume" else "Play", episode).filter { it.isNotEmpty() }.joinToString(" "), rest).joinToString(", "))
        }
    }

    private val LIVE = setOf("channel", "event", "program")
}
