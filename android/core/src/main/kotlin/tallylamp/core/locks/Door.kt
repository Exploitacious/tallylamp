package tallylamp.core.locks

import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Profile

/** What stands before the settings of this TV. */
sealed interface Door {
    data object Open : Door

    /** The PIN of whoever is here opens it. */
    data class Pin(val of: Profile) : Door

    /** Only a grown-up gets in, and has to say who they are first. */
    data object GrownUp : Door

    companion object {
        /**
         * [opened]: when a PIN last opened it, in milliseconds of a clock that also counts sleep, or null when it has not been since the app started. A lock that nobody could open is none: without
         * a PIN there is nothing to ask for.
         */
        fun of(s: Settings, who: Profile?, people: List<Profile>, opened: Long?, now: Long): Door {
            if (!s[All.Locks.settings] || people.none { it.kind != "kid" && it.hasPin }) return Open
            if (opened != null && !s[All.Locks.channelsOnly]) when (val m = s[All.Locks.open]) {
                -1 -> return Open
                in 1..Int.MAX_VALUE -> if (now - opened < m * 60_000L) return Open
                else -> Unit // -2 and 0: it is asked for each time
            }
            return if (who == null || who.kind == "kid" || !who.hasPin) GrownUp else Pin(who)
        }

        /** Whether the lock can be put on: whoever does it has to be able to take it off again. */
        fun mayLock(who: Profile?): Boolean = who != null && who.kind != "kid" && who.hasPin
    }
}
