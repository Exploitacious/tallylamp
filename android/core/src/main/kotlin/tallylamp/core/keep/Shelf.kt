package tallylamp.core.keep

import tallylamp.core.house.Failed
import tallylamp.core.settings.RecordingOrder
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
}

/** Something to watch: all of it, a part of it, or a part while the rest is still to be fetched. */
val Recording.isHere: Boolean get() = state == "done" || state == "partial" || state == "waiting" && card.play != null
val Recording.isAhead: Boolean get() = state == "scheduled" || state == "waiting"

private fun plain(title: String) = title.lowercase().removePrefix("the ").replace(Regex("[^\\p{L}\\p{N}]+"), " ").trim()

/**
 * Puts recordings on their shelves: every series, then any show recorded on two days or more; the others stand alone. [gone] and [ended] are what somebody has just taken away, before the house
 * has been told.
 */
fun shelve(all: List<Recording>, series: List<Series>, order: RecordingOrder = RecordingOrder.DATE, gone: Set<Long> = emptySet(), ended: Set<Long> = emptySet()): Kept {
    val here = all.filter { it.id !in gone }
    val rules = series.filter { it.id !in ended }
    val mine = rules.associate { it.id to ArrayList<Recording>() }
    val rest = LinkedHashMap<String, ArrayList<Recording>>()
    for (r in here) if (r.isHere) (mine[r.series] ?: rest.getOrPut("${plain(r.card.title)}@${r.channel}") { ArrayList() }).add(r)
    val watched = compareBy<Recording> { it.card.seen }.thenByDescending { it.start }
    val shows = rules.mapTo(ArrayList()) { s -> Show("${s.id}", s.title, s.channelName, s, mine.getValue(s.id).sortedWith(watched)) }
    val single = ArrayList<Recording>()
    for ((id, list) in rest) {
        // What an ended series left behind, or somebody records by hand every week. Two parts of one evening are no show.
        if (list.maxOf { it.start } - list.minOf { it.start } < 12 * 3600) single += list
        else shows += Show(id, list[0].card.title, list[0].channelName, null, list.sortedWith(watched))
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
enum class Does { LIVE, FROM_START, RESUME, PLAY, SEEN, UNSEEN, HOLD, LET_GO, COMES_FIRST, GIVES_WAY, TIMES, STOP, SHOW, AGAIN, END_SERIES, CANCEL, DROP, OFF_LIST, DELETE }

/** [grown]: only a grown-up changes, stops or takes away; the house refuses it from a child, so a child is not offered it. */
fun does(r: Recording, grown: Boolean): List<Does> = buildList {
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
        if (grown && (r.goes.isNotEmpty() || r.keep)) add(if (r.keep) Does.LET_GO else Does.HOLD)
    }
    if (r.series > 0) add(Does.SHOW)
    if (r.state == "missed" || r.state == "partial") add(Does.AGAIN)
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

/**
 * What is said when the house did not delete all of those [asked] for, or null when it did. [show]: they are episodes of it.
 * Those changed meanwhile are counted, in the web app's words; of one recording, and of anything else that went wrong, the
 * house's own sentence says more.
 */
fun notDeleted(asked: List<Recording>, refused: List<Pair<Recording, Failed>>, show: String? = null): String? {
    val first = refused.firstOrNull()?.second ?: return null
    val other = refused.firstOrNull { it.second.code != "changed" }?.second
    if (other != null || show == null && asked.size == 1) return (other ?: first).say
    val n = refused.size
    val what = if (show != null) "${Say.many(n, "episode")} of $show" else Say.many(n, "recording")
    return if (n == 1) "$what was changed meanwhile, so it was not deleted." else "$what were changed meanwhile, so they were not deleted."
}

/** How long it is, and of one that misses something how much is here: "18 min of 1 h". */
fun lengthOf(r: Recording): String = Say.span(r.stop - r.start).let { all -> if (r.state == "partial" && r.secs > 0) "${Say.span(r.secs)} of $all" else all }

/** The episode, where the guide names one. */
fun episodeOf(r: Recording): String = r.card.sub.takeIf { it != r.channelName }.orEmpty()

/** The recording that runs on a channel now, if there is one. */
fun List<Recording>.runningOn(channel: String): Recording? = firstOrNull { it.channel == channel && it.state == "recording" }

/** The one that is made or will be of a program. */
fun List<Recording>.of(channel: String, start: Long): Recording? = firstOrNull { it.channel == channel && it.start == start && (it.isAhead || it.state == "recording") }

/** What the screen shows at this moment, and what is here of its program already. [stop] 0: for two hours, or until somebody stops it. */
fun recordHere(channel: String, title: String, stop: Long, series: Boolean = false) =
    RecordRequest(channel = channel, start = 0, stop = stop, title = title, fromReel = true, series = series)
