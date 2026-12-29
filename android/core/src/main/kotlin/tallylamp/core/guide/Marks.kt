package tallylamp.core.guide

import tallylamp.core.keep.Cover
import tallylamp.core.keep.Span
import tallylamp.core.keep.otherSaid
import tallylamp.core.keep.partSaid
import tallylamp.core.keep.comesIn
import tallylamp.core.keep.covers
import tallylamp.core.keep.isOpen
import tallylamp.core.keep.partWord
import tallylamp.core.keep.word
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder
import tallylamp.core.words.Say

/**
 * What stands on the programs of the guide: what will be recorded, what is being recorded, and what somebody is reminded of. The guide itself does not say so; it is put together here from the two lists
 * of the house. Reading it while drawing asks for no memory.
 */
class Marks(recordings: List<Recording> = emptyList(), reminders: List<Reminder> = emptyList()) {
    private val kept = HashMap<String, Array<Recording>>()
    private val told = HashMap<String, Array<Reminder>>()

    init {
        recordings.filter { it.isOpen }.groupBy { it.channel }.forEach { (channel, all) -> kept[channel] = all.sortedBy { it.start }.toTypedArray() }
        reminders.groupBy { it.channel }.forEach { (channel, all) -> told[channel] = all.toTypedArray() }
    }

    /** The marks of a program, [RECORD] with [PART], [RUNNING] or [LOST], and [REMIND], put together; 0 for none. */
    fun of(channel: String, start: Long, stop: Long, title: String): Int {
        var out = 0
        val r = recording(channel, start, stop, title)
        if (r != null) out = if (r.comesIn) RECORD or RUNNING else if (r.clash.isNotEmpty()) RECORD or LOST else RECORD
        // A part is never a full mark, also while it runs.
        else part(channel, start, stop, title)?.let { out = if (it.clash.isNotEmpty() && !it.comesIn) RECORD or PART or LOST else RECORD or PART }
        if (reminder(channel, start) != null) out = out or REMIND
        return out
    }

    /** The recording that keeps all of this program, its own before another (tallylamp.core.keep.covers). */
    fun recording(channel: String, start: Long, stop: Long, title: String): Recording? {
        val all = kept[channel] ?: return null
        var whole: Recording? = null
        for (r in all) {
            val cover = covers(r, start, stop, title)
            if (cover == Cover.OWN) return r
            if (cover == Cover.ALL && whole == null) whole = r
        }
        return whole
    }

    /** The first that keeps only a part of it. */
    private fun part(channel: String, start: Long, stop: Long, title: String): Recording? {
        val all = kept[channel] ?: return null
        for (r in all) if (covers(r, start, stop, title) == Cover.PART) return r
        return null
    }

    /** Those that keep only a part of it, where none keeps all of it. */
    fun parts(channel: String, start: Long, stop: Long, title: String): List<Recording> =
        if (recording(channel, start, stop, title) != null) emptyList() else kept[channel]?.filter { covers(it, start, stop, title) == Cover.PART }.orEmpty()

    /** What the mark of a program says in words; empty when nothing keeps any of it. */
    fun word(channel: String, start: Long, stop: Long, title: String, now: Long): String =
        recording(channel, start, stop, title)?.word(now, stop) ?: part(channel, start, stop, title)?.partWord().orEmpty()

    /**
     * What is said beside the mark of a program that its own booking does not explain: which part of it is booked and by which booking, or by which hours another booking keeps all of it.
     */
    fun said(channel: String, start: Long, stop: Long, title: String, says: Say): List<String> {
        val span = Span(start, stop, title)
        val whole = recording(channel, start, stop, title) ?: return parts(channel, start, stop, title).map { partSaid(it, span, says) }.distinct() // two bookings of one name and time are one sentence
        return listOfNotNull(otherSaid(whole, span, says))
    }

    fun reminder(channel: String, start: Long): Reminder? {
        val all = told[channel] ?: return null
        for (r in all) if (r.start == start) return r
        return null
    }

    /** Something on this channel is being recorded now. */
    fun running(channel: String): Boolean {
        val all = kept[channel] ?: return false
        for (r in all) if (r.comesIn) return true
        return false
    }

    companion object {
        const val RECORD = 1
        const val RUNNING = 2
        const val REMIND = 4

        /** Another recording has its hour. */
        const val LOST = 8

        /** Only a stretch of it is booked. */
        const val PART = 16
        val NONE = Marks()

        /** What a reminder of a program is kept under (docs/API.md, `/api/reminders`). */
        fun key(channel: String, start: Long) = "$channel@$start"
    }
}
