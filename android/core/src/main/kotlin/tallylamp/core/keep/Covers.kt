package tallylamp.core.keep

import tallylamp.core.wire.EventCard
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say

/**
 * How much of a program or a game a recording keeps: the one rule for every mark, menu, key and button. The server goes by the same (internal/model/covers.go), and so does the web app
 * (web/src/lib/guide/covers.ts). [OWN]: that very program. [ALL]: all of it, booked for something else or for more. [PART]: some of it, and never shown as all of it.
 */
enum class Cover { OWN, ALL, PART }

/** A program, or a game as a stretch of time. [event]: of a game, its key: what was asked for it is its own, whatever the hours. */
data class Span(val start: Long, val stop: Long, val title: String, val event: String = "")

/** A game that says no end runs three hours. */
val EventCard.span: Span get() = Span(begins, if (ends > 0) ends else begins + 3 * 3600, title, key)

/** It is still to come, or runs: nothing else is booked. */
val Recording.isOpen: Boolean get() = state == "scheduled" || state == "recording" || state == "waiting"

/** The same name, however somebody typed it. */
private fun Recording.isCalled(title: String): Boolean = card.title.equals(title, ignoreCase = true)

/** Takes single values, so that a frame of the guide asks for no memory to draw its marks. */
fun covers(r: Recording, start: Long, stop: Long, title: String, event: String = ""): Cover? {
    if (event.isNotEmpty() && r.event == event) return Cover.OWN
    val both = minOf(stop, r.stop) - maxOf(start, r.start)
    if (both <= 0) return null
    // What a guide is off by at most: this much may be missing from a recording that still keeps all of it.
    val off = minOf(300L, (stop - start) / 10)
    val missing = stop - start - both
    val extra = r.stop - r.start - both
    // Asked for as this very program, by its name and its end: also when it began late. Hours that somebody chose and called after it are not (the server says which).
    if (r.ofProgram && r.isCalled(title) && r.start >= start - off && kotlin.math.abs(r.stop - stop) <= off) return Cover.OWN
    // Of the same hours it is still somebody's own booking where it goes by another name: what cancels it says which. A locked one has no name to say.
    val same = r.ofProgram || r.isCalled(title) || r.card.lock == LockShut
    if (missing <= off) return if (extra <= off && same) Cover.OWN else Cover.ALL
    // It sticks out over one end by what a guide is off by: that is its neighbor.
    return if (extra > 0 && both <= off) null else Cover.PART
}

fun covers(r: Recording, p: Span): Cover? = covers(r, p.start, p.stop, p.title, p.event)

/** The one that keeps all of a program of a channel, its own before another. */
fun List<Recording>.keepingAll(channel: String, p: Span): Recording? = whole(filter { it.isOpen && it.channel == channel }, p)

/** Those that keep only a part of it, such as a stretch booked by hand. */
fun List<Recording>.partsOf(channel: String, p: Span): List<Recording> = filter { it.isOpen && it.channel == channel && covers(it, p) == Cover.PART }

/**
 * The same of a game. The house says which game a recording was asked for, and that is all there is to go by for a game without an hour. One that somebody made of a program, on one of the feeds or under
 * the game's name, counts by the hours it keeps. What was asked for another game is not this one's.
 */
private fun List<Recording>.of(e: EventCard) =
    filter { r -> r.isOpen && (r.event == e.key || r.event.isEmpty() && e.begins > 0 && (r.isCalled(e.title) || e.feeds.any { it.channel == r.channel })) }

fun List<Recording>.keepingAll(e: EventCard): Recording? = whole(of(e), e.span)

fun List<Recording>.partsOf(e: EventCard): List<Recording> = of(e).filter { covers(it, e.span) == Cover.PART }

private fun whole(of: List<Recording>, p: Span): Recording? = of.firstOrNull { covers(it, p) == Cover.OWN } ?: of.firstOrNull { covers(it, p) == Cover.ALL }

// ---- the words ----

/** Something of it is kept already. Before that, taking it away cancels, and there is nothing to delete. */
val Recording.begun: Boolean get() = if (state == "recording") since > 0 else state == "waiting" && card.inHouse

/** Set to record, and nothing of it is coming in. */
private val Recording.waits get() = state == "waiting" || state == "recording" && since == 0L

/** A locked one keeps its name to itself. */
private val Recording.named get() = if (card.lock == LockShut) "Another recording" else "\u201c${card.title}\u201d"

/** A running one goes on to where the recorder lets go, its extra minutes included. */
private val Recording.over get() = if (until > 0) until else stop

private fun Recording.does(from: Long, to: Long, says: Say): String {
    val hours = says.range(from, to)
    if (!waits && clash.isNotEmpty()) return "$named has a recording conflict for $hours"
    return "$named ${if (waits) "is waiting to record" else if (state == "recording") "is recording" else "will record"} $hours"
}

/** "“Last fifteen minutes” will record 4:45 to 5:00 AM of this." */
fun partSaid(r: Recording, p: Span, says: Say): String = "${r.does(maxOf(p.start, r.start), minOf(p.stop, r.over), says)} of this."

/** Of one that keeps all of it and is not the program's own: by which hours. */
fun otherSaid(r: Recording, p: Span, says: Say): String? = if (covers(r, p) == Cover.OWN) null else "${r.does(r.start, r.over, says)}."

/** The press that takes a booking away is named by what goes: another one than the program's own, with its hours as the note. */
data class Cancel(val label: String, val note: String)

fun cancelOf(r: Recording, p: Span, says: Say): Cancel {
    val does = if (r.begun) "Stop and delete" else "Cancel"
    val own = covers(r, p) == Cover.OWN
    return Cancel(if (own || r.card.lock == LockShut) "$does recording" else "$does ${r.named}", if (own) "" else says.range(r.start, r.over))
}

/** What is said once it has gone, where it was not the program's own. */
fun canceledSaid(r: Recording, p: Span, says: Say): String? =
    if (covers(r, p) == Cover.OWN) null else "${if (r.begun) "Deleted" else "Canceled"} ${r.named.replaceFirstChar(Char::lowercase)}, ${says.range(r.start, r.over)}."

/** What the mark of a booking that keeps only a part says. */
fun Recording.partWord(): String = when {
    comesIn -> "Part is being recorded"
    clash.isNotEmpty() && !waits -> "Recording conflict"
    else -> "Part will be recorded"
}
