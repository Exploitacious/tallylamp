package tallylamp.player

import android.app.Activity
import android.hardware.display.DisplayManager
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.Display
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.withTimeoutOrNull

/** What one switch of the screen's rate cost. */
data class Switched(
    val from: ScreenMode,
    val to: ScreenMode,
    /** Until the system said that the screen has changed. -1: it never did. */
    val changedMs: Long,
    /** Until sound may begin, the time to settle included. */
    val readyMs: Long,
)

/**
 * The rate of the screen. The app asks for a mode of its window, as Android 11 has no other way that
 * really switches a television (Surface.setFrameRate only does what nobody would notice). The size stays.
 */
class ScreenRate(private val activity: Activity) {
    private val displays = activity.getSystemService(DisplayManager::class.java)
    private val screen: Display get() = checkNotNull(displays.getDisplay(Display.DEFAULT_DISPLAY)) { "a television without a screen" }

    val now: ScreenMode get() = screen.mode.ours()
    val all: List<ScreenMode> get() = screen.supportedModes.map { it.ours() }
    private val own = Home(now)

    /** What the box is set to, when nobody asks for anything else. */
    val home: ScreenMode get() = own.look(now, asked, SystemClock.elapsedRealtime())

    /** Whether the screen is asked to be in a mode of our own. */
    val asked: Boolean get() = asksFor != 0

    /** Where the screen is asked to be. It gets there a second or two later, and until then [now] says where it was. */
    val going: ScreenMode get() = if (asked) all.firstOrNull { it.id == asksFor } ?: now else home

    private val asksFor get() = activity.window.attributes.preferredDisplayModeId

    /** What every switch since the start has cost, for the panel with the facts and for the probe. */
    var costs: List<Switched> = emptyList()
        private set

    /** Whether it is asked to be there, and is. Null: what the box is set to. */
    fun at(mode: ScreenMode?): Boolean = asksFor == (mode?.id ?: 0) && now.id == (mode ?: home).id

    /**
     * Asks for a mode, or with null for what the box is set to, and waits until the screen has it and [settleMs] longer. A screen that does not
     * answer within four seconds is not waited for: it plays at the rate it has.
     */
    suspend fun to(mode: ScreenMode?, settleMs: Long): Switched {
        val from = now
        val aim = home.let { mode ?: it } // looked at in any case: from here on the screen says what was asked for
        // One that was asked for a moment ago and has not come yet can still turn the screen dark.
        val still = from.id == aim.id && going.id == aim.id
        val begun = SystemClock.elapsedRealtime()
        val changed = CompletableDeferred<Unit>()
        val listener = object : DisplayManager.DisplayListener {
            override fun onDisplayAdded(id: Int) = Unit
            override fun onDisplayRemoved(id: Int) = Unit
            override fun onDisplayChanged(id: Int) {
                if (id == Display.DEFAULT_DISPLAY && now.id == aim.id) changed.complete(Unit)
            }
        }
        displays.registerDisplayListener(listener, Handler(Looper.getMainLooper()))
        try {
            prefer(mode?.id ?: 0)
            if (now.id == aim.id) changed.complete(Unit)
            val came = withTimeoutOrNull(4000) { changed.await() } != null
            val changedMs = SystemClock.elapsedRealtime() - begun
            if (came && !still) kotlinx.coroutines.delay(settleMs)
            return Switched(from, now, if (came) changedMs else -1, SystemClock.elapsedRealtime() - begun).also { costs = (costs + it).takeLast(50) }
        } finally {
            displays.unregisterDisplayListener(listener)
        }
    }

    /** Back to what the box is set to. */
    fun leave() = prefer(0)

    private fun prefer(id: Int) {
        val at = activity.window.attributes
        if (at.preferredDisplayModeId == id) return
        if (id == 0) own.left(SystemClock.elapsedRealtime())
        at.preferredDisplayModeId = id
        activity.window.attributes = at
    }

    private fun Display.Mode.ours() = ScreenMode(modeId, physicalWidth, physicalHeight, refreshRate)
}
