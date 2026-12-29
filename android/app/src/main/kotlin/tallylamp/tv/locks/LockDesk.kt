package tallylamp.tv.locks

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import tallylamp.core.house.Doorkeeper
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.locks.Door
import tallylamp.core.settings.All
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv

/**
 * One pad for everything that waits for a grown-up's PIN: a channel, a recording, the settings, a change of the house. Whoever needs one asks here ([opens]), waits, and goes on where they were. The house checks
 * the PIN and counts the wrong ones; what stands on the pad then is its sentence.
 */
@Stable
class LockDesk(private val tv: Tv) {
    /** What the pad stands there for. [what]: "channels" or "settings", [key]: what the PIN is typed for, as the house has it. [title]: "Harbor News is locked". */
    class Ask internal constructor(val what: String, val key: String, val title: String, val sub: String) {
        internal val given = CompletableDeferred<Boolean>()
    }

    var asks by mutableStateOf<Ask?>(null)
        private set

    /** Where the pad lies, for what has to keep off it. */
    var panel by mutableStateOf<androidx.compose.ui.geometry.Rect?>(null)

    /** Why the last PIN was not it. */
    var wrong by mutableStateOf("")
        private set

    /** How many were not: the pad is empty again after each, also when the house says the same twice. */
    var tries by mutableIntStateOf(0)
        private set
    var busy by mutableStateOf(false)
        private set

    private val one = Mutex()
    private var last: Ask? = null
    private var lastAt = 0L

    /** What a request that came back with "locked" meets ([tallylamp.core.house.HouseClient.door]). */
    fun at(hub: Hub) = Doorkeeper { no -> withContext(Dispatchers.Main.immediate) { opens(if (no.code == Failed.SETTINGS_LOCKED) SETTINGS else CHANNELS, no.key, hub.nameOf(no.key)) } }

    /** True when a PIN has opened it. False when they left the pad, or the app with it. [name]: what is locked, as people call it; empty for what has no name here. */
    suspend fun opens(what: String, key: String = "", name: String = ""): Boolean {
        val since = BoxClock.now
        return one.withLock {
            // Two things that were pressed together want the same PIN: the second goes in behind the first.
            last?.let { if (lastAt >= since && it.what == what && (it.key == key || !alone)) return true }
            val ask = Ask(what, key, titleOf(what, key, name), subOf(what, if (what == SETTINGS && name.isNotEmpty()) "them" else "it"))
            wrong = ""
            asks = ask
            try {
                ask.given.await().also { if (it) { last = ask; lastAt = BoxClock.now } }
            } finally {
                if (asks === ask) asks = null
            }
        }
    }

    /** The same from a press: [then] is done with the PIN, and nothing without it. */
    fun opens(what: String, key: String, name: String, then: () -> Unit) {
        tv.scope.launch { if (opens(what, key, name)) then() }
    }

    private val locks get() = tv.hub.value?.boot?.value?.locks

    /** A PIN is good for one thing at a time here. */
    private val alone get() = (locks?.minutes ?: 0) == 0

    /** For how long, so that nobody is surprised by what is open afterwards. */
    private fun subOf(what: String, it: String): String {
        val l = locks
        val opens = "An adult's PIN opens $it"
        if (what == SETTINGS && l != null && Door.closesBehind(l, tv.settings.now[All.Locks.channelsOnly])) return opens
        return when (val m = l?.minutes ?: 0) {
            0 -> if (what == SETTINGS) opens else "$opens this once"
            -1 -> "$opens until the app restarts"
            60 -> "$opens for 1 hour"
            120 -> "$opens for 2 hours"
            else -> "$opens for $m minutes"
        }
    }

    fun types(pin: String) {
        val ask = asks ?: return
        val hub = tv.hub.value ?: return leaves()
        if (busy) return
        busy = true
        tv.scope.launch {
            when (val answer = hub.client.unlock(pin, ask.what, ask.key)) {
                is Good -> {
                    hub.unlocked(answer.value, ask.what)
                    ask.given.complete(true)
                }
                is Failed -> {
                    wrong = answer.say
                    tries++
                }
            }
            busy = false
        }
    }

    /** They thought better of it, or left the app: whoever waits goes on without. */
    fun leaves() {
        asks?.given?.complete(false)
    }

    companion object {
        /** What the pad says is locked. */
        internal fun titleOf(what: String, key: String, name: String) = when {
            what == SETTINGS && name == "Settings" -> "Settings are locked"
            what == SETTINGS && name.isNotEmpty() -> "$name is locked"
            what == SETTINGS -> "This needs a PIN"
            name.isNotEmpty() && name != LOCKED -> "$name is locked"
            key.startsWith("r:") -> "This recording is locked"
            key.startsWith("e:") -> "This game is locked"
            else -> "This channel is locked"
        }

        const val CHANNELS = "channels"
        const val SETTINGS = "settings"
        const val APP = "app"

        /** What the house calls something it does not name before a PIN was given. */
        const val LOCKED = "Locked"
    }
}
