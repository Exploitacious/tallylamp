package tallylamp.tv

import android.content.res.Configuration
import android.os.Bundle
import android.os.SystemClock
import android.view.KeyEvent
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.player.TvPlayer
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv
import tallylamp.tv.frame.Shell

/** The one window. It has the surface of the picture and hands the keys on; everything that has to outlive it is in [Tv]. */
class MainActivity : ComponentActivity() {
    private lateinit var box: Tv
    private lateinit var player: TvPlayer

    private val leaves: () -> Unit = { finish() }
    private val presses: (Int) -> Unit = ::press

    /** A picture beside the large one lives as long as this window at most, and goes with it by itself. */
    private val pane: () -> TvPlayer = { TvPlayer(this, box.http, pane = true) }

    /** The picture is alone, in a corner over another app. */
    private var corner by mutableStateOf(false)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        box = tv
        player = box.playerFor(this)
        box.pane = pane
        box.leave = leaves
        box.remote = presses
        setContent { Shell(box, player.frame, corner) }
    }

    override fun onStart() {
        super.onStart()
        // Nothing is read from the intent: any app on the box can send one, with whatever in it. What this app has to say to itself is in Tv.comes; what a tile on the box's home screen says is read by OpensActivity.
        box.shown(this)
    }

    override fun onResume() {
        super.onResume()
        box.resumed()
    }

    override fun onStop() {
        // In a corner it goes on, and is stopped for good when that is closed.
        if (!isInPictureInPictureMode) box.hidden(this)
        super.onStop()
    }

    override fun onDestroy() {
        box.hidden(this) // in a corner it was not stopped before
        box.player.detach(player)
        // Another window may be there already, and these are its own then.
        if (box.leave === leaves) box.leave = {}
        if (box.remote === presses) box.remote = null
        if (box.pane === pane) box.pane = null
        super.onDestroy()
    }

    /** Home was pressed, and not a dialog of the box opened. */
    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        if (box.settings.now[All.ThisTv.corner] && box.running != Running.NOTHING) player.corner()
    }

    override fun onPictureInPictureModeChanged(isInPictureInPictureMode: Boolean, newConfig: Configuration) {
        super.onPictureInPictureModeChanged(isInPictureInPictureMode, newConfig)
        corner = isInPictureInPictureMode
        if (corner) box.pictures.closes() // a corner of the television has room for one
        box.corners(this, isInPictureInPictureMode)
        box.reminders.looks() // a card that stands in the window moves over the other app with the picture, and back
        // Somebody closed the corner: the window was stopped long ago, and nothing else says that it is over.
        if (!isInPictureInPictureMode && !lifecycle.currentState.isAtLeast(androidx.lifecycle.Lifecycle.State.STARTED)) box.hidden(this)
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (!hasFocus) box.keys.drop()
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean = box.keys.dispatch(event) { super.dispatchKeyEvent(it) }

    private fun press(code: Int) {
        val at = SystemClock.uptimeMillis()
        for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) dispatchKeyEvent(KeyEvent(at, SystemClock.uptimeMillis(), action, code, 0))
    }
}
