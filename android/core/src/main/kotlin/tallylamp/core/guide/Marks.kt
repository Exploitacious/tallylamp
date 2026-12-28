package tallylamp.core.guide

import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder

/**
 * What stands on the programs of the guide: what will be recorded, what is being recorded, and what somebody is reminded of. The guide itself does not say so; it is put together here from the two lists
 * of the house. Reading it while drawing asks for no memory.
 */
class Marks(recordings: List<Recording> = emptyList(), reminders: List<Reminder> = emptyList()) {
    private val kept = HashMap<String, Array<Recording>>()
    private val told = HashMap<String, Array<Reminder>>()

    init {
        recordings.filter { it.state in OPEN }.groupBy { it.channel }.forEach { (channel, all) -> kept[channel] = all.sortedBy { it.start }.toTypedArray() }
        reminders.groupBy { it.channel }.forEach { (channel, all) -> told[channel] = all.toTypedArray() }
    }

    /** The marks of a program, [RECORD], [RUNNING] and [REMIND] put together; 0 for none. */
    fun of(channel: String, start: Long, stop: Long): Int {
        var out = 0
        val r = recording(channel, start, stop)
        if (r != null) out = if (r.state == "recording") RECORD or RUNNING else RECORD
        if (reminder(channel, start) != null) out = out or REMIND
        return out
    }

    /** The recording that keeps this program: most of it lies in the program, or most of the program in it. One that begins early or runs over is still this one's. */
    fun recording(channel: String, start: Long, stop: Long): Recording? {
        val all = kept[channel] ?: return null
        for (r in all) {
            val both = minOf(stop, r.stop) - maxOf(start, r.start)
            if (both * 10 > 6 * minOf(stop - start, r.stop - r.start)) return r
        }
        return null
    }

    /** What the ring beside a program says in words; empty when nothing keeps it. One that has lost its hour to another recording is promised nowhere. */
    fun word(channel: String, start: Long, stop: Long, now: Long): String {
        val r = recording(channel, start, stop) ?: return ""
        return when {
            r.state == "recording" -> "Recording"
            r.state == "waiting" -> "Waiting to record"
            r.clash.isNotEmpty() -> "Recording conflict"
            stop <= now -> "Will be saved" // what is over is fetched from the archive of its channel
            else -> "Will be recorded"
        }
    }

    fun reminder(channel: String, start: Long): Reminder? {
        val all = told[channel] ?: return null
        for (r in all) if (r.start == start) return r
        return null
    }

    /** Something on this channel is being recorded now. */
    fun running(channel: String): Boolean {
        val all = kept[channel] ?: return false
        for (r in all) if (r.state == "recording") return true
        return false
    }

    companion object {
        const val RECORD = 1
        const val RUNNING = 2
        const val REMIND = 4
        private val OPEN = setOf("scheduled", "recording", "waiting")
        val NONE = Marks()

        /** What a reminder of a program is kept under (docs/API.md, `/api/reminders`). */
        fun key(channel: String, start: Long) = "$channel@$start"
    }
}
