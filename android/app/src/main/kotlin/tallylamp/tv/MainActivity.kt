package tallylamp.tv

import android.content.Intent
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

    /** The picture is alone, in a corner over another app. */
    private var corner by mutableStateOf(false)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        box = tv
        player = box.playerFor(this)
        box.leave = { finish() }
        box.remote = ::press
        setContent { Shell(box, player.frame, corner) }
    }

    override fun onStart() {
        super.onStart()
        intent?.getStringExtra(OPEN_ON)?.let { box.opensOn = tallylamp.core.wire.Card(it, "channel", intent.getStringExtra(OPEN_NAME).orEmpty()) }
        intent?.removeExtra(OPEN_ON)
        // By itself: it was started by the box and not by somebody, so a line that is in use stays whose it is.
        if (intent?.getBooleanExtra(BY_ITSELF, false) == true) box.shown(attended = false) else box.shown()
        intent?.removeExtra(BY_ITSELF)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        // It was in front already, and an answer to a card over it brought it here again.
        intent?.getStringExtra(OPEN_ON)?.let { box.watch(tallylamp.core.wire.Card(it, "channel", intent.getStringExtra(OPEN_NAME).orEmpty())) }
        intent?.removeExtra(OPEN_ON)
    }

    override fun onStop() {
        // In a corner it goes on, and is stopped for good when that is closed.
        if (!isInPictureInPictureMode) box.hidden()
        super.onStop()
    }

    override fun onDestroy() {
        box.player.detach(player)
        box.leave = {}
        box.remote = null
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
        // Somebody closed the corner: the window was stopped long ago, and nothing else says that it is over.
        if (!isInPictureInPictureMode && !lifecycle.currentState.isAtLeast(androidx.lifecycle.Lifecycle.State.STARTED)) box.hidden()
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

    companion object {
        /** An extra of whatever starts the app without anybody pressing something. */
        const val BY_ITSELF = "tallylamp.tv.BY_ITSELF"

        /** The key of a channel to begin with, and what it is called. */
        const val OPEN_ON = "tallylamp.tv.OPEN_ON"
        const val OPEN_NAME = "tallylamp.tv.OPEN_NAME"
    }
}
