package tallylamp.core.browse

import tallylamp.core.keep.Cancel
import tallylamp.core.keep.Cover
import tallylamp.core.keep.Span
import tallylamp.core.keep.cancelOf
import tallylamp.core.keep.covers
import tallylamp.core.keep.span
import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say

/** Something that can be done with a thing, wherever it is met. What it is called for this one at this moment is in [Entry]. */
enum class Do {
    // Of films, shows, games, people and what was watched.
    PLAY, RESTART, OPEN, EPISODES, ANYWAY, FEED, LIST, SEEN, FORGET, MORE, LESS, FOLLOW, SEARCH, FORGET_ENTRY,

    // Of a program.
    REMIND, RECORD, RECORD_ALL, TIMES, SAVE, IN_GUIDE, ABOUT,

    /** Takes one booking away: the one whose id is [Entry.arg], and no other. */
    UNRECORD,

    // Of a channel.
    STAR, PROGRAMS, LISTS, MOVE, VERSIONS, REMIND_AT, RECORD_AT, CHANGE, LOCK, START, HIDE,

    // What a household changes about one, behind CHANGE.
    NAME, NUMBER, LOGO, SHIFT, LISTINGS,

    // Of whatever plays: beside what is on, and in another app of the box.
    BESIDE, ELSEWHERE,
}

/**
 * One line of the menu. [on]: it is so already, and pressing takes it back. [arg]: which feed, or which team. [of]: of [Do.UNRECORD], the booking as it was when the line was drawn: the press takes that
 * one and no other (tallylamp.core.keep.takeOf).
 */
data class Entry(val does: Do, val label: String, val note: String = "", val on: Boolean = false, val arg: String = "", val of: Recording? = null)

/** What a person can do here: a child records nothing and leaves the house as it is, and a house may have no room for recordings. */
data class May(
    val record: Boolean = true, val grown: Boolean = true,
    /** Something is on, and this can stand beside it as things are (tallylamp.core.pictures.standsBeside). */
    val beside: Boolean = false,
    /** The box has another app that plays, and somebody wants it in the menus. */
    val elsewhere: Boolean = false,
)

/**
 * How things stand with a program on this TV. [kept]: it can be played from its start. [here]: it is on the glass, as it comes in. [title]: what the library has of it. [recording]: the one that keeps all of it;
 * [parts]: those that keep only a stretch, where none keeps all. [says]: for the hours in their words.
 */
data class ProgramNow(
    val name: String, val start: Long, val stop: Long, val kept: Boolean = false, val here: Boolean = false, val told: Boolean = false, val recording: Recording? = null, val title: Card? = null,
    /** Minutes before its beginning at which somebody is told. */
    val before: Int = 5,
    /** It is on their list, or can be put there. */
    val saved: Boolean = false, val savable: Boolean = false,
    val parts: List<Recording> = emptyList(), val says: Say = Say(),
)

/** How things stand with a channel. [starts]: the app opens on it. [hidden]: somebody looks at what is hidden. [locked]: by the house, open here or not. [moves]: it stands in a list that is sorted by hand. */
data class ChannelNow(val favorite: Boolean, val keeps: Boolean = false, val starts: Boolean = false, val hidden: Boolean = false, val locked: Boolean = false, val moves: Boolean = false, val number: Int = 0)

/**
 * Everything that holding OK offers, by what it is held on. The first one is what OK alone does, or would do. A program has the same menu in the guide, over the picture, on Home and in a search,
 * and so has a channel: there is one list for each kind of thing, and it is here.
 */
object Menus {
    const val TRY = "Try channel"
    private const val DARK = "The screen may stay blank until it starts"
    const val CANCEL_REMINDER = "Cancel reminder"
    const val SCHEDULE = "Channel schedule"
    const val LIST = "Add to watchlist"
    const val UNLIST = "Remove from watchlist"
    const val SHIFT_TIMES = "Adjust listing times"
    const val SHIFT_WHY = "For programs listed too early or too late"
    /** A lock is the household's: said before it is put on, for a channel and for a group. */
    const val LOCK_HOLDS = "Applies to everyone. Shared TVs ask for an adult's PIN."
    const val GUIDE_SOURCE = "Program guide source"
    /** Not "Change channel", which on a TV is switching to another one. */
    const val EDIT_CHANNEL = "Edit channel"
    /** Under it: what is done there holds for everybody. */
    const val FOR_HOUSEHOLD = "for the whole household"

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

    /**
     * Of a film, a show, an episode, a recording, a person, and of a game nobody knows more of than its card. A channel has [channel], a program [program]. [booked] and [parts]: of a game, as with a
     * program.
     */
    fun of(c: Card, m: Marked, now: Long, may: May, reminded: Boolean = false, booked: Recording? = null, parts: List<Recording> = emptyList(), says: Say = Say()): List<Entry> = when (c.kind) {
        "event" -> isOn(c, now).let { on ->
            listOfNotNull(
                if (on) Entry(Do.PLAY, "Watch") else null,
                if (!on && c.starts > now) remind(reminded) else null,
            ) + records(Board.game(c).span, may, booked, parts, says) + listOfNotNull(
                if (!on) Entry(Do.ANYWAY, TRY, DARK) else null,
            ) + (if (on) other(may) else emptyList())
        }
        "person" -> listOf(Entry(Do.SEARCH, "Movies and shows with this person"))
        "recording" -> listOfNotNull(
            Entry(Do.PLAY, if (c.progress != null) "Resume" else "Play"),
            Entry(Do.RESTART, "Start over").takeIf { c.progress != null },
            seen(c, m),
        ) + other(may)
        else -> title(c, m, may)
    }

    /** What else can be done with something that plays now. */
    fun other(may: May): List<Entry> = listOfNotNull(
        Entry(Do.BESIDE, "Add to multiview").takeIf { may.beside },
        Entry(Do.ELSEWHERE, "Play in another app").takeIf { may.elsewhere },
    )

    private fun remind(told: Boolean, note: String = "") =
        if (told) Entry(Do.REMIND, CANCEL_REMINDER, on = true) else Entry(Do.REMIND, "Remind me", note)

    /** When the reminder would come. One whose warning is longer than the wait comes at once ([tallylamp.core.remind.alertSays]), and "5 minutes before" would promise a moment that is gone. */
    private fun alerts(before: Int, start: Long, now: Long) = when {
        before == 0 -> "At start time"
        start - before * 60L <= now -> "Right away"
        else -> "${Say.many(before, "minute")} before"
    }

    /**
     * A program, best first: watching it when it is on or over, a reminder when it is still to come, because that costs nothing. [inGuide]: somebody stands on it there already. [about]: not in the
     * page about it.
     */
    fun program(p: ProgramNow, m: Marked, now: Long, may: May, inGuide: Boolean = true, about: Boolean = true): List<Entry> {
        val past = p.stop <= now
        val on = !past && p.start <= now
        return buildList {
            if (on) add(Entry(Do.PLAY, if (p.here) "Full screen" else "Watch"))
            if (p.kept && !past) add(Entry(Do.RESTART, "Start over"))
            if (p.kept && past) add(Entry(Do.RESTART, "Watch from beginning"))
            if (!past && !on) add(remind(p.told, alerts(p.before, p.start, now)))
            if (may.record) {
                val span = Span(p.start, p.stop, p.name)
                val booked = p.recording
                // "Record" books the whole program also while a stretch of it is booked: then both stand.
                if (booked != null) add(unrecord(booked, span, p.says, whole = true))
                // What is over is fetched from the archive of its channel, and stays when that lets it go.
                else if (!past || p.kept) add(Entry(Do.RECORD, if (past) "Save as a recording" else "Record"))
                if (booked == null) p.parts.forEach { add(unrecord(it, span, p.says, whole = false)) }
                if (booked == null && !past) {
                    add(Entry(Do.RECORD_ALL, "Record series"))
                    add(Entry(Do.TIMES, "Record with custom times"))
                }
            }
            if (p.saved) add(Entry(Do.SAVE, UNLIST, on = true)) else if (p.savable) add(Entry(Do.SAVE, LIST))
            p.title?.let { t ->
                val named = if (t.title == p.name) "" else t.title
                // Beside the line for the program itself it says that this one is about all of it.
                val whole = if (t.kind == "show") "the show" else "the movie"
                add(list(m.listed(t), named).let { e -> if (p.saved || p.savable) e.copy(label = if (e.on) "Remove $whole from watchlist" else "Add $whole to watchlist") else e })
                add(Entry(Do.OPEN, "In your library", listOf(t.title, if (t.year > 0) "${t.year}" else "").filter { it.isNotEmpty() }.joinToString(", ")))
            }
            if (on || p.kept) addAll(other(may))
            if (!inGuide) add(Entry(Do.IN_GUIDE, "Show in guide"))
            if (about) add(Entry(Do.ABOUT, "Program details"))
        }
    }

    /**
     * The line that takes a booking away, bound to that very one. The program's own says what it has always said on a TV: stopped, what there is of it stays. Another one goes by its name and hours.
     * [whole]: it keeps all of the program.
     */
    fun unrecord(r: Recording, p: Span, says: Say, whole: Boolean): Entry {
        val own = covers(r, p) == Cover.OWN
        val words = if (own) Cancel(if (r.state == "recording") "Stop recording" else "Cancel recording", r.clash) else cancelOf(r, p, says)
        return Entry(Do.UNRECORD, words.label, words.note, on = whole, arg = "${r.id}", of = r)
    }

    /** The lines of a game that are about recording it. "Record" stays beside a part of it, and records the whole game. */
    private fun records(game: Span, may: May, booked: Recording?, parts: List<Recording>, says: Say): List<Entry> = when {
        !may.record -> emptyList()
        booked != null -> listOf(unrecord(booked, game, says, whole = true))
        else -> listOf(Entry(Do.RECORD, "Record")) + parts.map { unrecord(it, game, says, whole = false) }
    }

    /** The star of a channel, which is what a held OK is for more often than for anything else. [name]: of the channel, where the line stands among others that are about a program. */
    fun star(on: Boolean, name: String = "") = if (on) Entry(Do.STAR, "Remove from favorites", name, on = true) else Entry(Do.STAR, "Add to favorites", name)

    /** What can be done with a channel, whatever is on. What a household changes about one is done once in years, and stands behind one line ([changes]). */
    fun channel(c: ChannelNow, may: May): List<Entry> = listOfNotNull(
        star(c.favorite),
        Entry(Do.PROGRAMS, SCHEDULE, if (c.keeps) "Includes past programs" else ""),
        Entry(Do.LISTS, "Add to list"),
        Entry(Do.MOVE, "Move").takeIf { c.moves },
        Entry(Do.VERSIONS, "Channel feeds"),
        Entry(Do.REMIND_AT, "Set a custom reminder"),
        Entry(Do.RECORD_AT, "Schedule a recording", "Once or repeating").takeIf { may.record },
        Entry(Do.CHANGE, EDIT_CHANNEL, "Name, number, logo, program guide").takeIf { may.grown },
        (if (c.locked) Entry(Do.LOCK, "Remove lock for everyone", on = true) else Entry(Do.LOCK, "Lock", LOCK_HOLDS)).takeIf { may.grown },
        (if (c.starts) Entry(Do.START, "Reset start screen to Home", on = true) else Entry(Do.START, "Set as startup channel")).takeIf { may.grown },
        if (c.hidden) Entry(Do.HIDE, "Show channel", on = true) else Entry(Do.HIDE, "Hide channel", "It still shows in search"),
    )

    /** What grown-ups change about a channel, for the whole household. */
    fun changes(c: ChannelNow): List<Entry> = listOf(
        Entry(Do.NAME, "Rename"),
        Entry(Do.NUMBER, "Channel number", if (c.number > 0) "${c.number}" else "None"),
        Entry(Do.LOGO, "Logo"),
        Entry(Do.SHIFT, SHIFT_TIMES, SHIFT_WHY),
        Entry(Do.LISTINGS, GUIDE_SOURCE),
    )

    private fun list(on: Boolean, name: String = "") = if (on) Entry(Do.LIST, UNLIST, name, on = true) else Entry(Do.LIST, LIST, name)

    private fun title(c: Card, m: Marked, may: May): List<Entry> {
        val going = c.progress != null
        return listOfNotNull(
            Entry(Do.PLAY, if (going) "Resume" else if (c.kind == "show") "Play the next episode" else "Play"),
            Entry(Do.RESTART, "Start over").takeIf { going },
            Entry(if (c.kind == "episode") Do.EPISODES else Do.OPEN, if (c.kind == "episode") "All episodes" else "View details"),
            list(m.listed(c)),
            seen(c, m),
            Entry(Do.FORGET, "Remove from Continue watching").takeIf { going },
        ) + other(may) + taste(c, m)
    }

    private fun seen(c: Card, m: Marked) = m.seen(c).let { Entry(Do.SEEN, if (it) "Mark as unwatched" else "Mark as watched", on = it) }

    /** Choosing what was said takes it back. */
    fun taste(c: Card, m: Marked): List<Entry> = m.taste(c).let { is_ ->
        listOf(
            if (is_ == Marked.MORE) Entry(Do.MORE, "Undo “More like this”", on = true) else Entry(Do.MORE, "More like this"),
            if (is_ == Marked.LESS) Entry(Do.LESS, "Undo “Not for me”", on = true) else Entry(Do.LESS, "Not for me"),
        )
    }

    /** A game on the board, which knows its feeds and its two sides. [followed]: by the key of a team. [booked] and [parts]: as with a program. */
    fun game(
        e: EventCard, m: Marked, now: Long, may: May, reminded: Boolean, booked: Recording? = null, parts: List<Recording> = emptyList(), says: Say = Say(), followed: (String) -> Boolean,
    ): List<Entry> {
        val live = Board.isLive(e, now)
        return listOfNotNull(
            if (live) Entry(Do.PLAY, "Watch") else null,
            if (!live && e.begins > now) remind(reminded) else null,
        ) + records(e.span, may, booked, parts, says) + listOfNotNull(if (!live) Entry(Do.ANYWAY, TRY, DARK) else null) +
            (if (live) other(may) else emptyList()) + (if (e.feeds.size > 1) e.feeds.map { Entry(Do.FEED, "Watch ${it.label}", arg = it.source) } else emptyList()) +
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
            c.kind == "person" -> Entry(Do.SEARCH, "See movies and shows")
            isPast(c, now) -> Entry(Do.PLAY, "Play")
            (c.kind == "event" || c.kind == "program") && !isOn(c, now) -> Entry(Do.REMIND, if (reminded) CANCEL_REMINDER else "Remind me", on = reminded)
            c.kind == "show" && c.play == null -> Entry(Do.OPEN, "Open")
            c.kind in LIVE -> Entry(Do.PLAY, "Watch")
            else -> Entry(Do.PLAY, listOfNotNull(listOf(if (rest != null) "Resume" else "Play", episode).filter { it.isNotEmpty() }.joinToString(" "), rest).joinToString(", "))
        }
    }

    /** And one more thing beside that button, which is mostly the page about it. Null when there is none; all the rest is in the menu. */
    fun second(c: Card, m: Marked, now: Long, may: May, first: Do?, reminded: Boolean = false, /** [unrecord], where all of the program is booked already. */ booked: Entry? = null): Entry? = when (c.kind) {
        "channel" -> Entry(Do.PROGRAMS, SCHEDULE)
        "program" -> if (may.record && !isPast(c, now)) booked ?: Entry(Do.RECORD, "Record") else Entry(Do.PROGRAMS, SCHEDULE)
        else -> if (c.kind == "event" && may.record && booked != null) booked else of(c, m, now, may, reminded).firstOrNull { it.does in SECOND && it.does != first }
    }

    private val SECOND = setOf(Do.RESTART, Do.EPISODES, Do.OPEN, Do.RECORD)
    private val LIVE = setOf("channel", "event", "program")
}
