package tallylamp.tv.remind

import android.app.Application
import android.content.Context
import android.graphics.PixelFormat
import android.hardware.display.DisplayManager
import android.os.Build
import android.view.Display
import android.view.Gravity
import android.view.KeyEvent
import android.view.WindowManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.ComposeView
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LifecycleRegistry
import androidx.lifecycle.setViewTreeLifecycleOwner
import androidx.savedstate.SavedStateRegistryController
import androidx.savedstate.SavedStateRegistryOwner
import androidx.savedstate.setViewTreeSavedStateRegistryOwner
import kotlinx.coroutines.delay
import tallylamp.core.remind.Due
import tallylamp.core.settings.Settings
import tallylamp.tv.box.tv
import tallylamp.tv.frame.CornerCard
import tallylamp.tv.frame.Ring
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.LocalGallery
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.WithLook
import tallylamp.tv.look.look

/** Seconds of a card that runs down, and unix milliseconds that move often enough for that. */
@Composable
private fun rememberMillis(): Long {
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(200)
            now = System.currentTimeMillis()
        }
    }
    return now
}

/** A reminder: what begins, where and when, and what somebody can say to it. [hint]: nobody has gone to it yet, so nothing in it looks as if OK would press it. */
@Composable
internal fun ReminderCard(desk: RemindDesk, due: Due, hint: String) {
    val now = rememberMillis()
    val from = remember(due) { System.currentTimeMillis() }
    val left = (due.until * 1000 - now).coerceAtLeast(0)
    // While it is asked who is watching, it says no more than that there is something: whose it is and what is not for everybody who sits there.
    val quiet = desk.quiet
    val (title, sub) = if (quiet) "Scheduled reminder" to if (desk.closed) "Enter the PIN to see it." else "Choose who's watching to see it." else desk.words(due, now / 1000)
    val space = look.space
    Column(Modifier.width(368.dp), Arrangement.spacedBy(space.s12)) {
        Row(horizontalArrangement = Arrangement.spacedBy(space.s12), verticalAlignment = Alignment.CenterVertically) {
            if (!quiet) Plate(due.of.channelName.ifEmpty { due.of.title }, due.of.logo, due.of.plate, due.of.hue, 64.dp)
            Column(Modifier.weight(1f)) {
                Words(title, style = look.type.label, lines = 3) // a long name of a program, and when
                Words(sub, style = look.type.small, color = look.tones.ink2, lines = 2)
            }
            Ring(left / (due.until * 1000f - from).coerceAtLeast(1f), ((left + 999) / 1000).toInt())
        }
        // Close together: with large words the three of them fill the card to its edge.
        Row(horizontalArrangement = Arrangement.spacedBy(space.s8)) {
            if (!quiet) Button("Watch", desk::watch, Modifier.focusName("remind/watch", begins = true), if (hint.isNotEmpty()) Weight.PLAIN else Weight.PRIMARY)
            if (!quiet && due.of.start * 1000 - now > 20_000 && !due.switches) Button("Remind at start", { desk.later() }, Modifier.focusName("remind/later"))
            Button("Dismiss", { desk.notNow() }, Modifier.focusName("remind/no", begins = quiet))
        }
        if (hint.isNotEmpty()) Words("$hint Back dismisses it.", style = look.type.small, color = look.tones.ink2, lines = 2)
    }
}

/** The same card in a window of its own, over another app. */
@Composable
internal fun ReminderOver(desk: RemindDesk, due: Due) = Box(Modifier.padding(horizontal = look.space.gutterX, vertical = look.space.gutterY)) {
    FocusArea(closed = true) { CornerCard { ReminderCard(desk, due, "") } }
}

/**
 * A window over other apps. The app under it goes on as if nothing was there. For a moment the keys stay with that app, so that a press that was on its way is no answer; then they come here.
 */
internal class OverOthers(private val app: Application, private val settings: () -> Settings) {
    /**
     * What the window is laid out by: the whole screen. The app's own context takes the size of the app's window, and while that is the small picture Android keeps in a corner, everything measured by it
     * is as small as that: a card crushed to a logo and a ring.
     */
    private val screen: Context by lazy {
        val there = app.createDisplayContext(app.getSystemService(DisplayManager::class.java).getDisplay(Display.DEFAULT_DISPLAY))
        if (Build.VERSION.SDK_INT >= 30) there.createWindowContext(WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY, null) else there
    }
    private val windows get() = screen.getSystemService(WindowManager::class.java)
    private var window: Window? = null

    /** A card stands over another app. */
    val up get() = window != null

    private class Owner : LifecycleOwner, SavedStateRegistryOwner {
        val life = LifecycleRegistry(this)
        private val saved = SavedStateRegistryController.create(this)
        override val lifecycle: Lifecycle get() = life
        override val savedStateRegistry get() = saved.savedStateRegistry

        init {
            saved.performRestore(null)
            life.currentState = Lifecycle.State.RESUMED
        }
    }

    private inner class Window(content: @Composable () -> Unit) : android.widget.FrameLayout(screen) {
        val owner = Owner()

        init {
            setViewTreeLifecycleOwner(owner)
            setViewTreeSavedStateRegistryOwner(owner)
            addView(ComposeView(context).apply {
                setContent { WithLook(settings()) { CompositionLocalProvider(LocalGallery provides app.tv.hub.collectAsState().value?.gallery) { content() } } }
            })
        }

        override fun dispatchKeyEvent(event: KeyEvent): Boolean {
            if (event.keyCode != KeyEvent.KEYCODE_BACK) return super.dispatchKeyEvent(event)
            if (event.action == KeyEvent.ACTION_UP) app.tv.reminders.notNow()
            return true
        }
    }

    fun shows(content: @Composable () -> Unit) {
        goes()
        val at = WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT, WindowManager.LayoutParams.WRAP_CONTENT, WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL or WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON, PixelFormat.TRANSLUCENT,
        ).apply { gravity = Gravity.BOTTOM or Gravity.END }
        val it = Window(content).also { window = it }
        windows.addView(it, at)
        it.postDelayed({
            if (window !== it) return@postDelayed
            at.flags = at.flags and WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE.inv()
            windows.updateViewLayout(it, at)
        }, GRACE)
    }

    fun goes() {
        val it = window ?: return
        window = null
        windows.removeViewImmediate(it)
        it.owner.life.currentState = Lifecycle.State.DESTROYED
    }

    private companion object {
        const val GRACE = 900L
    }
}
