package tallylamp.core.settings

import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.wire.ScreenConfig
import tallylamp.core.wire.ScreenConfigWrite

/** Where the house keeps what was chosen for a screen. [HouseClient] is the real one. */
interface SettingsHouse {
    suspend fun config(screen: String): Answer<ScreenConfig>
    suspend fun saveConfig(screen: String, write: ScreenConfigWrite): Answer<ScreenConfig>
}

/** A small file on the box. A write is whole or not at all, does not hold up the caller, and of several waiting ones only the newest counts. */
interface SettingsFile {
    fun read(): Kept?
    fun write(it: Kept)
}

/** What the box has written down: what holds here, and what both sides had when they last agreed. */
@Serializable
data class Kept(
    val screen: String = "",
    val rev: Long = 0,
    val base: JsonObject = JsonObject(emptyMap()),
    val mine: JsonObject = JsonObject(emptyMap()),
)

/**
 * What was chosen on this screen, on the box and in the house. A choice holds at once, also while the house is away, and is told a moment later. When somebody has
 * written there meanwhile (from another screen, or a grown-up on a phone), the two are put together entry by entry, so nobody's choice is lost to another one's.
 *
 * It lives on the thread of [scope], which in the app is the main one.
 */
class SettingsKeeper(scope: CoroutineScope, private val file: SettingsFile, private val rest: Duration = 1200.milliseconds) {
    private var kept = file.read() ?: Kept()
    private val shown = MutableStateFlow(Settings.read(kept.mine))
    val state: StateFlow<Settings> = shown.asStateFlow()
    val now: Settings get() = shown.value

    private var house: SettingsHouse? = null

    /** The house may have something else than what was last read there. */
    private var stale = true

    /** Why the house does not take them, when that is no passing trouble: there is no point in trying until something changes. */
    private val refused = MutableStateFlow<Failed?>(null)
    val trouble: StateFlow<Failed?> = refused.asStateFlow()

    private val asks = Channel<Duration>(Channel.CONFLATED)
    private val work: Job = scope.launch {
        for (wait in asks) {
            delay(wait) // somebody who tries one shape after the other is not told on with each
            house?.let { meet(it) }
        }
    }

    /** Asked before somebody changes something here: false keeps it as it is, and whoever says so says why. What comes from the house is no such change. */
    var may: (was: Settings, next: Settings) -> Boolean = { _, _ -> true }

    /** False when whoever is here may not ([may]). */
    fun <T : Any> choose(s: Setting<T>, value: T, of: String = ""): Boolean = change { it.with(s, value, of) }

    fun change(how: (Settings) -> Settings): Boolean {
        val next = how(now)
        if (next == now) return true
        if (!may(now, next)) return false
        keep(kept.copy(mine = next.toJson()), next)
        asks.trySend(rest)
        return true
    }

    /**
     * This screen is let in, as [screen]. One that was paired anew is a new screen to the house and has nothing there: what the box has goes there, and the box is
     * as it was before.
     */
    fun meets(house: SettingsHouse, screen: String) {
        if (screen != kept.screen) keep(kept.copy(screen = screen, rev = 0, base = JsonObject(emptyMap())), now)
        this.house = house
        again()
    }

    fun leaves() {
        house = null
    }

    /** Somebody else has written there, or the house is back after a time in which that could not be heard. */
    fun again() {
        stale = true
        asks.trySend(Duration.ZERO)
    }

    /** Makes this screen like another one. What was chosen here gives way, all of it: that is what was asked for. */
    suspend fun copyFrom(other: String): Answer<Unit> {
        val house = house ?: return Failed.Unreachable(Failed.GONE, "This TV isn't connected to your server.")
        val rev = when (val there = house.config(kept.screen)) {
            is Good -> there.value.rev
            is Failed -> return there
        }
        return when (val answer = house.saveConfig(kept.screen, ScreenConfigWrite(rev = rev, from = other))) {
            is Good -> {
                val now = Settings.read(answer.value.config)
                stale = false
                keep(kept.copy(rev = answer.value.rev, base = now.toJson(), mine = now.toJson()), now)
                Good(Unit)
            }
            is Failed -> answer
        }
    }

    private fun keep(next: Kept, settings: Settings) {
        kept = next
        file.write(next)
        shown.value = settings
    }

    private suspend fun meet(house: SettingsHouse) {
        val screen = kept.screen
        repeat(TRIES) {
            if (stale) {
                val there = when (val answer = house.config(screen)) {
                    is Good -> answer.value
                    is Failed -> return refusedBy(answer)
                }
                if (this.house !== house || kept.screen != screen) return
                stale = false
                val theirs = Settings.read(there.config)
                val both = Settings.merged(Settings.read(kept.base), now, theirs)
                keep(kept.copy(rev = there.rev, base = theirs.toJson(), mine = both.toJson()), both)
            }
            val mine = now
            if (mine == Settings.read(kept.base)) return refusedBy(null)
            val answer = house.saveConfig(screen, ScreenConfigWrite(rev = kept.rev, config = mine.toJson()))
            if (this.house !== house || kept.screen != screen) return
            when (answer) {
                is Good -> keep(kept.copy(rev = answer.value.rev, base = mine.toJson()), now)
                is Failed.Refused -> if (answer.code == HouseClient.CHANGED) stale = true else return refusedBy(answer)
                is Failed -> return refusedBy(answer)
            }
            // Somebody may have gone on choosing meanwhile: another round.
        }
    }

    private fun refusedBy(why: Failed?) {
        refused.value = why as? Failed.Refused // what passes is tried again when the house is back
    }

    private companion object {
        const val TRIES = 5
    }
}
