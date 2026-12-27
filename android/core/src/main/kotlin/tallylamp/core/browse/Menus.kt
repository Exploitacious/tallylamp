package tallylamp.core.browse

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

    // Of a channel.
    STAR, PROGRAMS, LISTS, MOVE, VERSIONS, REMIND_AT, RECORD_AT, CHANGE, LOCK, START, HIDE,

    // What a household changes about one, behind CHANGE.
    NAME, NUMBER, LOGO, SHIFT, LISTINGS,

    // Of whatever plays: beside what is on, and in another app of the box.
    BESIDE, ELSEWHERE,
}

/** One line of the menu. [on]: it is so already, and pressing takes it back. [arg]: which feed, or which team. */
data class Entry(val does: Do, val label: String, val note: String = "", val on: Boolean = false, val arg: String = "")

/** What a person can do here: a child records nothing and leaves the house as it is, and a house may have no room for recordings. */
data class May(
    val record: Boolean = true, val grown: Boolean = true,
    /** Something is on, and this can stand beside it as things are (tallylamp.core.pictures.standsBeside). */
    val beside: Boolean = false,
    /** The box has another app that plays, and somebody wants it in the menus. */
    val elsewhere: Boolean = false,
)

/** How things stand with a program on this TV. [kept]: it can be played from its start. [here]: it is on the glass, as it comes in. [title]: what the library has of it. */
data class ProgramNow(
    val name: String, val start: Long, val stop: Long, val kept: Boolean = false, val here: Boolean = false, val told: Boolean = false, val recording: Recording? = null, val title: Card? = null,
    /** Minutes before its beginning at which somebody is told. */
    val before: Int = 5,
    /** It is on their list, or can be put there. */
    val saved: Boolean = false, val savable: Boolean = false,
)

/** How things stand with a channel. [starts]: the app opens on it. [hidden]: somebody looks at what is hidden. [locked]: by the house, open here or not. [moves]: it stands in a list that is sorted by hand. */
data class ChannelNow(val favorite: Boolean, val keeps: Boolean = false, val starts: Boolean = false, val hidden: Boolean = false, val locked: Boolean = false, val moves: Boolean = false, val number: Int = 0)

/**
 * Everything that holding OK offers, by what it is held on. The first one is what OK alone does, or would do. A program has the same menu in the guide, over the picture, on Home and in a search,
 * and so has a channel: there is one list for each kind of thing, and it is here.
 */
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

    /** Of a film, a show, an episode, a recording, a person, and of a game nobody knows more of than its card. A channel has [channel], a program [program]. */
    fun of(c: Card, m: Marked, now: Long, may: May, reminded: Boolean = false): List<Entry> = when (c.kind) {
        "event" -> isOn(c, now).let { on ->
            listOfNotNull(
                if (on) Entry(Do.PLAY, "Watch") else null,
                if (!on && c.starts > now) remind(reminded) else null,
                if (may.record) Entry(Do.RECORD, "Record") else null,
                if (!on) Entry(Do.ANYWAY, "Tune anyway", "It may be dark until it starts") else null,
            ) + (if (on) other(may) else emptyList())
        }
        "person" -> listOf(Entry(Do.SEARCH, "Movies and shows with them"))
        "recording" -> listOfNotNull(
            Entry(Do.PLAY, if (c.progress != null) "Resume" else "Play"),
            Entry(Do.RESTART, "Start over").takeIf { c.progress != null },
            seen(c, m),
        ) + other(may)
        else -> title(c, m, may)
    }

    /** What else can be done with something that plays now. */
    fun other(may: May): List<Entry> = listOfNotNull(
        Entry(Do.BESIDE, "Put it beside what is on", "As a second picture").takeIf { may.beside },
        Entry(Do.ELSEWHERE, "Play in another app").takeIf { may.elsewhere },
    )

    private fun remind(told: Boolean, before: Int? = null) =
        if (told) Entry(Do.REMIND, "Don't remind me", on = true) else Entry(Do.REMIND, "Remind me", when (before) { null -> ""; 0 -> "As it begins"; else -> "$before min before" })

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
            if (p.kept && past) add(Entry(Do.RESTART, "Watch from the start"))
            if (!past && !on) add(remind(p.told, p.before))
            if (may.record) when {
                // What is over is fetched from the archive of its channel, and stays when that lets it go.
                past -> if (p.kept) add(Entry(Do.RECORD, "Keep it as a recording"))
                p.recording != null -> add(Entry(Do.RECORD, if (p.recording.state == "recording") "Stop recording" else "Don't record", p.recording.clash, on = true))
                else -> {
                    add(Entry(Do.RECORD, "Record"))
                    add(Entry(Do.RECORD_ALL, "Record every episode"))
                    add(Entry(Do.TIMES, "Record with other times"))
                }
            }
            if (p.saved) add(Entry(Do.SAVE, "Take off my list", on = true)) else if (p.savable) add(Entry(Do.SAVE, "Save for later", "It waits in My list"))
            p.title?.let { t ->
                val named = if (t.title == p.name) "" else t.title
                // Beside the line for the program itself it says that this one is about all of it.
                val whole = if (t.kind == "show") "the show" else "the movie"
                add(list(m.listed(t), named).let { e -> if (p.saved || p.savable) e.copy(label = if (e.on) "Take $whole off my list" else "Add $whole to my list") else e })
                add(Entry(Do.OPEN, "In the library", listOf(t.title, if (t.year > 0) "${t.year}" else "").filter { it.isNotEmpty() }.joinToString(", ")))
            }
            if (on || p.kept) addAll(other(may))
            if (!inGuide) add(Entry(Do.IN_GUIDE, "Show it in the guide"))
            if (about) add(Entry(Do.ABOUT, "About this program"))
        }
    }

    /** The star of a channel, which is what a held OK is for more often than for anything else. [name]: of the channel, where the line stands among others that are about a program. */
    fun star(on: Boolean, name: String = "") = if (on) Entry(Do.STAR, "Take off favorites", name, on = true) else Entry(Do.STAR, "Add to favorites", name)

    /** What can be done with a channel, whatever is on. What a household changes about one is done once in years, and stands behind one line ([changes]). */
    fun channel(c: ChannelNow, may: May): List<Entry> = listOfNotNull(
        star(c.favorite),
        Entry(Do.PROGRAMS, "All its programs", if (c.keeps) "Also what was on before" else ""),
        Entry(Do.LISTS, "Put it in a list"),
        Entry(Do.MOVE, "Move").takeIf { c.moves },
        Entry(Do.VERSIONS, "Other versions"),
        Entry(Do.REMIND_AT, "Remind me at a time"),
        Entry(Do.RECORD_AT, "Record at a time", "Once, or again and again").takeIf { may.record },
        Entry(Do.CHANGE, "Change this channel", "Name, number, logo, listings").takeIf { may.grown },
        (if (c.locked) Entry(Do.LOCK, "Take the lock off", on = true) else Entry(Do.LOCK, "Lock", "It asks for a PIN before it plays")).takeIf { may.grown },
        (if (c.starts) Entry(Do.START, "Start with the last channel again", on = true) else Entry(Do.START, "Start with this channel")).takeIf { may.grown },
        if (c.hidden) Entry(Do.HIDE, "Show it again", on = true) else Entry(Do.HIDE, "Hide this channel", "Search still finds it"),
    )

    /** What grown-ups change about a channel, for the whole house. */
    fun changes(c: ChannelNow): List<Entry> = listOf(
        Entry(Do.NAME, "Rename"),
        Entry(Do.NUMBER, "Number", if (c.number > 0) "${c.number}" else "None"),
        Entry(Do.LOGO, "Logo"),
        Entry(Do.SHIFT, "Time offset", "For programs listed at the wrong time"),
        Entry(Do.LISTINGS, "Where its programs come from"),
    )

    private fun list(on: Boolean, name: String = "") = if (on) Entry(Do.LIST, "Take off my list", name, on = true) else Entry(Do.LIST, "Add to my list", name)

    private fun title(c: Card, m: Marked, may: May): List<Entry> {
        val going = c.progress != null
        return listOfNotNull(
            Entry(Do.PLAY, if (going) "Resume" else if (c.kind == "show") "Play the next episode" else "Play"),
            Entry(Do.RESTART, "Start over").takeIf { going },
            Entry(if (c.kind == "episode") Do.EPISODES else Do.OPEN, if (c.kind == "episode") "All episodes" else "About it"),
            list(m.listed(c)),
            seen(c, m),
            Entry(Do.FORGET, "Take out of Continue watching").takeIf { going },
        ) + other(may) + taste(c, m)
    }

    private fun seen(c: Card, m: Marked) = m.seen(c).let { Entry(Do.SEEN, if (it) "Mark as not watched" else "Mark as watched", on = it) }

    /** Choosing what was said takes it back. */
    fun taste(c: Card, m: Marked): List<Entry> = m.taste(c).let { is_ ->
        listOf(
            if (is_ == Marked.MORE) Entry(Do.MORE, "Take back “More like this”", on = true) else Entry(Do.MORE, "More like this"),
            if (is_ == Marked.LESS) Entry(Do.LESS, "Take back “Not for me”", on = true) else Entry(Do.LESS, "Not for me"),
        )
    }

    /** A game on the board, which knows its feeds and its two sides. [followed]: by the key of a team. */
    fun game(e: EventCard, m: Marked, now: Long, may: May, reminded: Boolean, records: Boolean, followed: (String) -> Boolean): List<Entry> {
        val live = Board.isLive(e, now)
        return listOfNotNull(
            if (live) Entry(Do.PLAY, "Watch") else null,
            if (!live && e.begins > now) remind(reminded) else null,
            if (may.record) Entry(Do.RECORD, if (records) if (live) "Stop recording" else "Don't record" else "Record", on = records) else null,
            if (!live) Entry(Do.ANYWAY, "Tune anyway", "It may be dark until it starts") else null,
        ) + (if (live) other(may) else emptyList()) + (if (e.feeds.size > 1) e.feeds.map { Entry(Do.FEED, "Watch ${it.label}", arg = it.source) } else emptyList()) +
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
            (c.kind == "event" || c.kind == "program") && !isOn(c, now) -> Entry(Do.REMIND, if (reminded) "You'll get a reminder" else "Remind me", on = reminded)
            c.kind == "show" && c.play == null -> Entry(Do.OPEN, "Open")
            c.kind in LIVE -> Entry(Do.PLAY, "Watch")
            else -> Entry(Do.PLAY, listOfNotNull(listOf(if (rest != null) "Resume" else "Play", episode).filter { it.isNotEmpty() }.joinToString(" "), rest).joinToString(", "))
        }
    }

    /** And one more thing beside that button, which is mostly the page about it. Null when there is none; all the rest is in the menu. */
    fun second(c: Card, m: Marked, now: Long, may: May, first: Do?, reminded: Boolean = false): Entry? = when (c.kind) {
        "channel" -> Entry(Do.PROGRAMS, "All its programs")
        "program" -> if (may.record && !isPast(c, now)) Entry(Do.RECORD, "Record") else Entry(Do.PROGRAMS, "All its programs")
        else -> of(c, m, now, may, reminded).firstOrNull { it.does in SECOND && it.does != first }
    }

    private val SECOND = setOf(Do.RESTART, Do.EPISODES, Do.OPEN, Do.RECORD)
    private val LIVE = setOf("channel", "event", "program")
}
