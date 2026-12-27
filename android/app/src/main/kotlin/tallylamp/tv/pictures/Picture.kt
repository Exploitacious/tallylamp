package tallylamp.tv.pictures

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import tallylamp.core.house.HouseEvent
import tallylamp.core.pictures.Drawn
import tallylamp.core.pictures.Strain
import tallylamp.core.tune.MemoryOfNothing
import tallylamp.core.tune.Shut
import tallylamp.core.tune.Tuner
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.player.TvPlayer
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.PictureRoom
import tallylamp.tv.play.BoxPlayer
import tallylamp.tv.play.soundOut

/** One of the pictures on the screen: the app's own, which everything else is about, or one beside it. */
@Stable
abstract class Picture internal constructor(val id: Int, val tuner: Tuner, val player: BoxPlayer) {
    val state: TunerState get() = tuner.state.value

    /** What it shows, or showed until a moment ago: while two change places neither has a name for a few frames. */
    var card by mutableStateOf<Card?>(null)
        internal set

    abstract val main: Boolean
}

internal class MainPicture(tv: Tv, hub: Hub) : Picture(0, hub.tuner, tv.player) {
    override val main get() = true
}

/**
 * A picture beside the large one: a tuner, a player and a surface of its own, small in memory and silent until it is given the sound. The tuner is that of the app but for what belongs to the screen as a whole: the house's
 * questions, a phone's commands and what the box remembers go to the large one alone.
 */
internal class SecondPicture private constructor(id: Int, val scope: CoroutineScope, tuner: Tuner, player: BoxPlayer, val glass: TvPlayer) : Picture(id, tuner, player) {
    override val main get() = false

    /** Where it stands on the screen, as the page that is there says it. */
    val room = PictureRoom()

    /** The house has given it something once, and there was a picture. */
    var came = false

    /** What the pad is there for, when the house wants a PIN for this one. */
    var shut: Shut? = null

    /** Whether this box keeps up with it, once it has its first picture. */
    var strain: Strain? = null
    val drawn: Drawn get() = player.state.value.picture.let { Drawn(it.shown, it.dropped) }

    /** Ends what it shows, and lets go of the decoder. Its last word is on its way for a moment longer. */
    fun ends(on: CoroutineScope) {
        tuner.stop()
        player.detach(glass)
        glass.close()
        on.launch {
            delay(LAST_WORD)
            scope.cancel()
        }
    }

    companion object {
        private const val LAST_WORD = 3000L

        /** Null: there is no window that could show it. */
        fun of(id: Int, tv: Tv, hub: Hub): SecondPicture? {
            val glass = tv.pane?.invoke() ?: return null
            val scope = CoroutineScope(tv.scope.coroutineContext + SupervisorJob(tv.scope.coroutineContext.job))
            val player = BoxPlayer(scope, { hub.client.media(it)?.toString() ?: it }, { tv.settings.now }, { hub.prefs })
            val events = hub.link.events.filter { it is HouseEvent.Staged || it is HouseEvent.Ended || it is HouseEvent.Greeting }
            val tuner = Tuner(scope, hub.client, player, events, MemoryOfNothing(), BoxClock, who = tv.known.person, second = true) { tv.probe.caps(soundOut(tv.settings.now)) }
            tuner.settings = hub.tuner.settings
            player.attach(glass)
            player.adjust()
            tuner.inFront(attended = true)
            return SecondPicture(id, scope, tuner, player, glass)
        }
    }
}
