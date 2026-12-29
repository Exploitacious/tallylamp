package tallylamp.core.keep

import java.time.ZoneId
import tallylamp.core.house.Failed
import tallylamp.core.settings.RecordingOrder
import tallylamp.core.wire.Line
import tallylamp.core.wire.Recording
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Series
import tallylamp.core.words.Say

/** The recordings of one show, the ones still to be watched before the rest, and the newest first. */
data class Show(
    /** Its series, or what it is called on which channel when nothing records it any more. */
    val id: String,
    val title: String,
    val channel: String,
    /** The rule that records it, unless it has ended. */
    val series: Series?,
    val episodes: List<Recording>,
    /** The rules have not been read: it may have one all the same. */
    val unsure: Boolean = false,
) {
    val unseen get() = episodes.count { !it.card.seen }
    val bytes get() = episodes.sumOf { it.bytes }

    /** What Play plays: what somebody is in the middle of, else the newest they have not seen. */
    val next: Recording?
        get() = episodes.filter { !it.card.seen && (it.card.progress?.pos ?: 0.0) > BEGUN }.maxByOrNull { it.card.progress!!.updated } ?: episodes.firstOrNull()

    private companion object {
        /** Seconds from which on something counts as begun. */
        const val BEGUN = 30.0
    }
}

/** What is recorded, as the page shows it. */
class Kept(
    val running: List<Recording>,
    /** Waiting for the line first, then by when they are. */
    val coming: List<Recording>,
    val shows: List<Show>,
    val single: List<Recording>,
    val missed: List<Recording>,
    val bytes: Long,
) {
    val isEmpty get() = running.isEmpty() && coming.isEmpty() && shows.isEmpty() && single.isEmpty() && missed.isEmpty()

    fun show(id: String): Show? = shows.firstOrNull { it.id == id }

    /** Where "View all episodes" of [r] leads: its rule, or the show its episodes stand in now that the rule has ended. Null: there is no such page. */
    fun showOf(r: Recording): String? = shows.firstOrNull { s -> s.series != null && s.series.id == r.series || s.episodes.any { it.id == r.id } }?.id
}

/** Something to watch: all of it, a part of it, or a part while the rest is still to be fetched. */
val Recording.isHere: Boolean get() = state == "done" || state == "partial" || state == "waiting" && card.play != null
/** Its picture is coming in. One that runs and has none yet is only waiting for it. */
val Recording.comesIn: Boolean get() = state == "recording" && since > 0
val Recording.isAhead: Boolean get() = state == "scheduled" || state == "waiting"

/** When the recorder stops: of one that runs the house says it, for its extra minutes give way where another recording needs the connection; before that, after the program by what it was given to run over. */
val Recording.ends: Long get() = if (until > 0) until else stop + padStop * 60L

/** What the provider's connection is doing. A recording goes by its booking, and when it ends is said on this screen's clock. */
fun Line.words(says: Say, now: Long): String = recording?.takeIf { it.until > 0 }?.let { "$say until ${says.on(it.until, now)}" } ?: say

private fun plain(title: String) = title.lowercase().removePrefix("the ").replace(Regex("[^\\p{L}\\p{N}]+"), " ").trim()

/** A weekly one that nobody named goes by its channel: the hour it is set for, on this screen's clock, tells it from another on that channel. */
fun seriesName(s: Series, says: Say, home: ZoneId, now: Long): String {
    val wall = if (s.title == s.channelName && s.rule.minutes > 0) RuleClock.shown(s.rule, home, says.zone, now) else null
    return if (wall == null) s.title else "${s.title} at ${says.ofDay(wall.at)}"
}

/**
 * Puts recordings on their shelves: every series, then any show recorded on two days or more; the others stand alone. [gone] and [ended] are what somebody has just taken away, before the house
 * has been told. Those that go by their channel ([Say.byChannel]) are one show only with those of their hour, as the server takes them; [named] is what a series is called here ([seriesName]).
 */
fun shelve(
    all: List<Recording>, series: List<Series>, order: RecordingOrder = RecordingOrder.DATE, gone: Set<Long> = emptySet(), ended: Set<Long> = emptySet(), ruled: Boolean = true,
    says: Say = Say(), named: (Series) -> String = { it.title },
): Kept {
    val here = all.filter { it.id !in gone }
    val rules = series.filter { it.id !in ended }
    val mine = rules.associate { it.id to ArrayList<Recording>() }
    val rest = LinkedHashMap<String, ArrayList<Recording>>()
    for (r in here) if (r.isHere) (mine[r.series] ?: rest.getOrPut("${plain(says.called(r.card))}@${r.channel}") { ArrayList() }).add(r)
    val watched = compareBy<Recording> { it.card.seen }.thenByDescending { it.start }
    val shows = rules.mapTo(ArrayList()) { s -> Show("${s.id}", named(s), s.channelName, s, mine.getValue(s.id).sortedWith(watched)) }
    val single = ArrayList<Recording>()
    for ((id, list) in rest) {
        // What an ended series left behind, or somebody records by hand every week. Two parts of one evening are no show.
        if (list.maxOf { it.start } - list.minOf { it.start } < 12 * 3600) single += list
        else shows += Show(id, says.called(list[0].card), list[0].channelName, null, list.sortedWith(watched), unsure = !ruled)
    }
    val newest = compareByDescending<Show> { s -> s.episodes.maxOfOrNull { it.start } ?: 0L }.thenBy { it.title }
    return Kept(
        running = here.filter { it.state == "recording" }.sortedBy { it.start },
        coming = here.filter { it.isAhead }.sortedWith(compareBy({ it.state != "waiting" }, { it.start })),
        shows = shows.sortedWith(
            when (order) {
                RecordingOrder.DATE -> newest
                RecordingOrder.NAME -> compareBy { plain(it.title) }
                RecordingOrder.SIZE -> compareByDescending<Show> { it.bytes }.then(newest)
            },
        ),
        single = single.sortedWith(
            when (order) {
                RecordingOrder.DATE -> compareByDescending { it.start }
                RecordingOrder.NAME -> compareBy({ plain(it.card.title) }, { -it.start })
                RecordingOrder.SIZE -> compareByDescending<Recording> { it.bytes }.thenByDescending { it.start }
            },
        ),
        missed = here.filter { it.state == "missed" }.sortedByDescending { it.start },
        bytes = here.sumOf { it.bytes },
    )
}

/** What can be done with a recording, in the order a menu has it. */
enum class Does { LIVE, FROM_START, RESUME, PLAY, SEEN, UNSEEN, BESIDE, ELSEWHERE, GOES, HOLD, LET_GO, COMES_FIRST, GIVES_WAY, TIMES, STOP, SHOW, AGAIN, END_SERIES, CANCEL, DROP, OFF_LIST, DELETE }

/**
 * [grown]: only a grown-up records, changes, stops or takes away; the house refuses it from a child, so a child is not offered it. [beside]: it can stand beside what is on. [elsewhere]: the box has another app that plays.
 */
fun does(r: Recording, grown: Boolean, beside: Boolean = false, elsewhere: Boolean = false): List<Does> = buildList {
    val runs = r.state == "recording"
    // Set to record, and nothing of it has come in: there is nothing to keep or to delete.
    val unbegun = runs && r.since == 0L
    if (runs) {
        if (r.since > 0) add(Does.FROM_START)
        add(Does.LIVE)
    }
    if (r.isHere) {
        if (r.card.progress != null && !r.card.seen) {
            add(Does.RESUME)
            add(Does.FROM_START)
        } else add(Does.PLAY)
        add(if (r.card.seen) Does.UNSEEN else Does.SEEN)
        if (beside) add(Does.BESIDE)
        if (elsewhere) add(Does.ELSEWHERE)
        // An episode goes by the rule of its show, and everything else after some days, or never.
        if (grown && r.series == 0L && !r.keep && r.state != "waiting") add(Does.GOES)
        if (grown && (r.goes.isNotEmpty() || r.keep)) add(if (r.keep) Does.LET_GO else Does.HOLD)
    }
    if (r.series > 0) add(Does.SHOW)
    if (grown && (r.state == "missed" || r.state == "partial")) add(Does.AGAIN)
    if (!grown) return@buildList
    if (r.state == "scheduled") add(if (r.must) Does.GIVES_WAY else Does.COMES_FIRST)
    if (r.state == "scheduled" || runs) add(Does.TIMES)
    if (runs && !unbegun) add(Does.STOP)
    if (r.series > 0) add(Does.END_SERIES)
    add(
        when {
            unbegun || r.isAhead && !r.isHere -> Does.CANCEL
            runs -> Does.DROP
            r.state == "missed" -> Does.OFF_LIST
            else -> Does.DELETE
        },
    )
}

/** What a person can change of a recording, in short as the house gives it, or as far as it can be seen where an older house gives nothing. */
private fun Recording.asChosen(): Any = stamp.ifEmpty { listOf(start, stop, must, keep, goAfter) }

/**
 * Of recordings that wait to be deleted, by what the house has [now]: null while one is as it was at the press, "" once all are gone, and else what is said because somebody else changed those that are
 * left. The house keeps each one that was changed, whatever is heard of it here.
 */
fun movedOf(was: List<Recording>, now: List<Recording>, changed: (left: Int) -> String): String? {
    val there = was.map { w -> now.firstOrNull { it.id == w.id } }
    if (was.indices.any { i -> there[i]?.asChosen() == was[i].asChosen() }) return null
    return there.count { it != null }.let { if (it == 0) "" else changed(it) }
}

/** Something of it is kept by now: what takes it away deletes that. */
private val Recording.hasSome get() = isHere || begun

/**
 * Of what a press offered to delete, by what the house has [now]: first what is still what was offered, then what is not. A booking with nothing of it here is not offered to be deleted once something of
 * it is, and with [watched] an episode is offered only while it is watched. What is gone is in neither: it is not counted.
 */
fun stillOffered(offered: List<Recording>, now: List<Recording>, watched: Boolean = false): Pair<List<Recording>, List<Recording>> {
    val (yes, no) = offered.mapNotNull { was -> now.firstOrNull { it.id == was.id }?.let { was to it } }.partition { (was, it) -> (was.hasSome || !it.hasSome) && (!watched || it.card.seen) }
    return yes.map { it.first } to no.map { it.first }
}

/** Of several that somebody else changed: episodes of a [show], or recordings of any kind. */
fun keptSay(n: Int, show: String? = null): String {
    val what = if (show != null) "${Say.many(n, "episode")} of $show" else Say.many(n, "recording")
    return if (n == 1) "$what was changed meanwhile, so it was not deleted." else "$what were changed meanwhile, so they were not deleted."
}

/**
 * What is said when the house did not delete all of those [asked] for, or null when it did. [show]: they are episodes of it. Those changed meanwhile are counted, in the web app's words; of one recording,
 * and of anything else that went wrong, the house's own sentence says more.
 */
fun notDeleted(asked: List<Recording>, refused: List<Pair<Recording, Failed>>, show: String? = null): String? {
    val first = refused.firstOrNull()?.second ?: return null
    val other = refused.firstOrNull { it.second.code != "changed" }?.second
    return if (other != null || show == null && asked.size == 1) (other ?: first).say else keptSay(refused.size, show)
}

/** What a press does on a line that takes a booking away, by what the house has at that moment. */
sealed interface Take {
    data class Stop(val r: Recording) : Take
    data class Remove(val r: Recording) : Take

    /** It is not what the line was drawn for any more, or another booking stands in its place: nothing is taken, and that is said. */
    data object Changed : Take

    /** It is gone and nothing stands in its place: what was asked for has happened. */
    data object Gone : Take
}

/**
 * [drawn]: the booking as the line was drawn for it. A menu stands as it was opened, so by the press that one may be gone or be another thing: then nothing else is taken in its place. [of]: the program
 * or game the line stood on.
 */
fun takeOf(drawn: Recording, now: List<Recording>, of: Span): Take {
    val r = now.firstOrNull { it.id == drawn.id }
    if (r == null) {
        val another = now.any { it.isOpen && covers(it, of) != null && (it.channel == drawn.channel || of.event.isNotEmpty() && it.event == of.event) }
        return if (another) Take.Changed else Take.Gone
    }
    return when {
        // It asks before it stops anything, so it is asked also where the line was drawn before it began.
        r.state == "recording" && r.isOpen && covers(r, of) == Cover.OWN -> Take.Stop(r)
        !r.isOpen || r.begun != drawn.begun || r.asChosen() != drawn.asChosen() -> Take.Changed
        else -> Take.Remove(r)
    }
}

/** The same of a booking that a sentence has just promised: gone, ended, changed in its hours, or with its hour lost since. */
fun stillBooked(made: Recording, now: List<Recording>): Boolean {
    val r = now.firstOrNull { it.id == made.id } ?: return false
    return (r.isOpen || !made.isOpen) && listOf(r.start, r.stop, r.must, r.clash.isNotEmpty()) == listOf(made.start, made.stop, made.must, made.clash.isNotEmpty())
}

/** After how many days a single one goes: as the house has it, never, or in so many. */
private val GOES_AFTER = listOf(0, 1, 2, 3, 5, 7, 14, 30, 60, 90, -1)

/** The choices, with the one that is set when it was chosen elsewhere and is none of them: otherwise nothing is marked, and what holds is not seen. */
fun goesChoices(now: Int): List<Int> = if (now in GOES_AFTER) GOES_AFTER else (GOES_AFTER + now).sortedBy { if (it < 0) Int.MAX_VALUE else it }

/** Minutes to start early or to end late: null is "Default", the household's minutes. A value that was set elsewhere stands among them, as with [goesChoices]. */
fun paddingChoices(usual: List<Int>, now: Int?): List<Int?> = listOf<Int?>(null) + (usual + listOfNotNull(now)).distinct().sorted()

/** [house]: what the house does with those nobody has chosen anything for, 0 for nothing; null where that cannot be read, as before the settings' PIN. */
fun goesSay(days: Int, house: Int? = 0): String = when (days) {
    0 -> if (house == null) "Default" else if (house > 0) "Default: after ${Say.many(house, "day")}" else "Default: never"
    -1 -> "Never"
    else -> "After ${Say.many(days, "day")}"
}

/** How long it is, and of one that misses something how much is here: "18 minutes of 1 hour". */
fun lengthOf(r: Recording): String {
    val all = Say.span(r.stop - r.start)
    if (r.state != "partial" || r.secs <= 0) return all
    val here = Say.span(r.secs)
    // Lengths are said in whole minutes, so what misses only seconds would read "1 minute of 1 minute".
    return if (here == all) "$all, partial" else "$here of $all"
}

/** The episode, where the guide names one. */
fun episodeOf(r: Recording): String = r.card.sub.takeIf { it != r.channelName }.orEmpty()

/** The recording that runs on a channel now, if there is one. */
fun List<Recording>.runningOn(channel: String): Recording? = firstOrNull { it.channel == channel && it.state == "recording" }

/** What is said beside a mark, the same wherever one stands. One that has lost its hour to another recording is promised nowhere. [stop]: when what it is of ends. */
fun Recording.word(now: Long, stop: Long = this.stop): String = when {
    comesIn -> "Recording"
    state == "waiting" || state == "recording" -> "Waiting to record"
    clash.isNotEmpty() -> "Recording conflict"
    stop <= now -> "Will be saved" // what is over is fetched from the archive of its channel
    else -> "Will be recorded"
}

/** What the screen shows at this moment, and what is here of its program already. [stop] 0: for two hours, or until somebody stops it. */
fun recordHere(channel: String, title: String, stop: Long, series: Boolean = false) =
    RecordRequest(channel = channel, start = 0, stop = stop, title = title, fromReel = true, series = series)
