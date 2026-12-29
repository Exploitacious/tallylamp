package tallylamp.core.locks

import tallylamp.core.wire.Card
import tallylamp.core.wire.LockOpen
import tallylamp.core.wire.LockShut

/**
 * What a PIN had opened and has shut again, as the house would say it now (internal/api/locks.go, Veil): a channel keeps its name and nothing says what is on it, and of anything else of one not even the
 * name is said. What this TV was told while it was open is put away like this at once: the house is asked afterwards.
 */
fun Card.shut(): Card = when {
    lock != LockOpen -> this
    kind == "channel" -> copy(on = null, lock = LockShut)
    else -> Card(key = key, kind = kind, title = "Locked", lock = LockShut)
}
