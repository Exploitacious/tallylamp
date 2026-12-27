package tallylamp.core.locks

import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Profile

/** What stands before the settings of this TV. */
sealed interface Door {
    data object Open : Door

    /** A child is there: what is their own can be chosen, and nothing that holds for everybody who uses this TV. */
    data object Own : Door

    /** The PIN of whoever is here opens it. */
    data class Pin(val of: Profile) : Door

    /** Only a grown-up gets in, and has to say who they are first. */
    data object GrownUp : Door

    /** There is a PIN on it, and only the house can say whether one is right. It has not answered yet. */
    data object Wait : Door

    /** A PIN opened it: whose that was, and when, in milliseconds of a clock that also counts sleep. */
    data class Opened(val by: String, val at: Long)

    /** What the box remembers of the last answer of the house, for as long as there is no other: whether anybody had a PIN, and whether a child was here. */
    data class Knew(val pins: Boolean, val kid: Boolean)

    companion object {
        /**
         * [people]: who lives here, null while the house has not said it. That is not the same as nobody: without a network a lock would be open. [opened] is null when no PIN has opened it since
         * the app started. It counts for whoever gave it alone. A lock that nobody could open is none: without a PIN there is nothing to ask for.
         */
        fun of(s: Settings, who: Profile?, people: List<Profile>?, opened: Opened?, now: Long, knew: Knew = Knew(pins = true, kid = false)): Door {
            val kid = if (people == null) knew.kid else who?.kind == "kid"
            val pins = people?.any { it.kind != "kid" && it.hasPin } ?: knew.pins
            if (!s[All.Locks.settings] || !pins) return if (kid) Own else Open
            if (people == null) return Wait
            if (who == null || kid || !who.hasPin) return GrownUp
            if (opened?.by == who.id && !s[All.Locks.channelsOnly]) when (val m = s[All.Locks.open]) {
                -1 -> return Open
                in 1..Int.MAX_VALUE -> if (now - opened.at < m * 60_000L) return Open
                else -> Unit // -2 and 0: it is asked for each time
            }
            return Pin(who)
        }

        /** Whether the lock can be put on: whoever does it has to be able to take it off again. */
        fun mayLock(who: Profile?): Boolean = who != null && who.kind != "kid" && who.hasPin

        /**
         * Whether a child may change what is chosen here from [was] to [next]: how one channel or one movie looks and sounds is theirs while they watch it, and so is the panel with the facts. What
         * holds for this TV is not, wherever in the app somebody comes to it.
         */
        fun childMay(was: Settings, next: Settings): Boolean =
            (was.entries.keys + next.entries.keys).all { was.entries[it] == next.entries[it] || '@' in it && !it.startsWith(All.Channels.order.id) || it == All.About.facts.id }
    }
}
