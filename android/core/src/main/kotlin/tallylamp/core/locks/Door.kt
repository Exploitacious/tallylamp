package tallylamp.core.locks

import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Locks
import tallylamp.core.wire.Profile

/** When the first thing that a PIN has opened here shuts again, by the clock of the house. Null while nothing is open, or it stays so until the app starts again. */
fun Locks.ends(): Long? = listOfNotNull(until.takeIf { open && it > 0 }, doorUntil.takeIf { door && it > 0 }, keyUntil.takeIf { it > 0 }).minOrNull()

/** What is still open at [now], by the clock of the house. Its time is over then, whether the house can be asked just now or not. */
fun Locks.at(now: Long): Locks {
    val stays = open && (until == 0L || until > now)
    val ajar = door && (doorUntil == 0L || doorUntil > now)
    return copy(open = stays, until = if (stays) until else 0, door = ajar, doorUntil = if (ajar) doorUntil else 0, keyUntil = keyUntil.takeIf { it > now } ?: 0)
}

/** What stands before the settings of this TV. Whether they are locked is the house's to know (Boot.locks), which checks the PIN and counts the wrong ones. */
sealed interface Door {
    data object Open : Door

    /** A child is there: what is their own can be chosen, and nothing that holds for everybody who uses this TV. */
    data object Own : Door

    /** A grown-up's PIN opens it, whichever of them that is. */
    data object Pin : Door

    /** Only a grown-up gets in, and has to say who they are first: the house takes no change from a child, with a PIN or without. */
    data object GrownUp : Door

    /** There is a PIN on it, and only the house can say whether one is right. It has not answered yet. */
    data object Wait : Door

    /** What the box remembers of the last answer of the house, for as long as there is no other: whether the settings were locked, and whether a child was here. */
    data class Knew(val locked: Boolean, val kid: Boolean)

    companion object {
        /**
         * [locks]: null while the house has not said it. That is not the same as none: without a network a lock would be open. A lock that nobody could open is none: without a PIN there is nothing to
         * ask for.
         */
        fun of(who: Profile?, locks: Locks?, knew: Knew): Door {
            if (locks == null) return if (knew.locked) Wait else if (knew.kid) Own else Open
            val kid = who?.kind == "kid"
            return when {
                !locks.settings || !locks.pin -> if (kid) Own else Open
                kid || who == null -> GrownUp
                locks.door -> Open
                else -> Pin
            }
        }

        /** Whether a PIN is good for the settings only until somebody has left them: where it opens one thing at a time, and where the time is for channels alone. */
        fun closesBehind(locks: Locks, channelsOnly: Boolean): Boolean = locks.settings && (locks.minutes == 0 || channelsOnly)

        /** Whether [who] can open again what they lock: with a PIN of their own. The house takes a lock as soon as any grown-up has one, and then they have to be asked for theirs each time. */
        fun mayLock(who: Profile?): Boolean = who != null && who.kind != "kid" && who.hasPin

        /**
         * Whether a child may change what is chosen here from [was] to [next]: how one channel or one movie looks and sounds is theirs while they watch it, and so is the panel with the facts. What
         * holds for this TV is not, wherever in the app somebody comes to it.
         */
        fun childMay(was: Settings, next: Settings): Boolean =
            (was.entries.keys + next.entries.keys).all { was.entries[it] == next.entries[it] || '@' in it && !it.startsWith(All.Channels.order.id) || it == All.About.facts.id }
    }
}
