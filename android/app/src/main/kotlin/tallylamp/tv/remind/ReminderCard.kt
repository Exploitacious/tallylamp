package tallylamp.tv.remind

import android.app.Application
import android.graphics.PixelFormat
import android.view.Gravity
import android.view.KeyEvent
import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.Stroke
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
import tallylamp.core.pages.Page
import tallylamp.core.remind.Due
import tallylamp.core.settings.Settings
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.TakesKeys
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
private fun ReminderCard(desk: RemindDesk, due: Due, hint: Boolean) {
    val now = rememberMillis()
    val from = remember(due) { System.currentTimeMillis() }
    val left = (due.until * 1000 - now).coerceAtLeast(0)
    val (title, sub) = desk.words(due, now / 1000)
    val space = look.space
    Column(Modifier.background(look.tones.glass1, RoundedCornerShape(space.sheet)).padding(space.s16).width(380.dp), Arrangement.spacedBy(space.s12)) {
        Row(horizontalArrangement = Arrangement.spacedBy(space.s12), verticalAlignment = Alignment.CenterVertically) {
            Plate(due.of.channelName.ifEmpty { due.of.title }, due.of.logo, due.of.plate, due.of.hue, 64.dp)
            Column(Modifier.weight(1f)) {
                Words(title, style = look.type.label, lines = 2)
                Words(sub, style = look.type.small, color = look.tones.ink2, lines = 2)
            }
            RunsDown(left / (due.until * 1000f - from).coerceAtLeast(1f), ((left + 999) / 1000).toInt())
        }
        Row(horizontalArrangement = Arrangement.spacedBy(space.s12)) {
            Button("Watch", desk::watch, Modifier.focusName("remind/watch", begins = true), if (hint) Weight.PLAIN else Weight.PRIMARY)
            if (due.of.start * 1000 - now > 60_000 && !due.switches) Button("When it begins", { desk.later() }, Modifier.focusName("remind/later"))
            Button("Not now", { desk.notNow() }, Modifier.focusName("remind/no"))
        }
        if (hint) Words("OK or Down to answer, Back to close.", style = look.type.small, color = look.tones.ink2)
    }
}

@Composable
private fun RunsDown(left: Float, seconds: Int) = Box(Modifier.size(40.dp), Alignment.Center) {
    val tones = look.tones
    Canvas(Modifier.fillMaxSize()) {
        val pen = 3.dp.toPx()
        val box = Size(size.width - pen, size.height - pen)
        drawArc(tones.track, 0f, 360f, false, Offset(pen / 2, pen / 2), box, style = Stroke(pen))
        drawArc(tones.ink1, -90f, -360f * left.coerceIn(0f, 1f), false, Offset(pen / 2, pen / 2), box, style = Stroke(pen))
    }
    Words("$seconds", style = look.type.label)
}

/** In the app, over whatever is there. A question about the line goes before it, because that has less time. */
@Composable
internal fun ReminderHost(tv: Tv, hub: Hub) {
    val desk = tv.reminders
    val due = desk.card?.due ?: return
    val s by hub.tuner.state.collectAsState()
    if (s.prompt != null || !tv.isShown) return
    val full = tv.pages.top == Page.Watching && !tv.sheets.any
    // The guide is led by keys and not by focus, so no arrow leads out of it. There it takes the keys itself, a moment after everybody has seen it.
    LaunchedEffect(due, tv.pages.top) {
        if (tv.pages.top != Page.Guide) return@LaunchedEffect
        delay(1000)
        desk.entered = true
    }
    if (desk.entered) {
        TakesKeys(null, Layer.SHEET) { false }
        BackHandler { desk.notNow() }
    }
    Box(Modifier.fillMaxSize().padding(horizontal = look.space.gutterX, vertical = look.space.gutterY), if (tv.sheets.any) Alignment.BottomStart else Alignment.BottomEnd) {
        val driven = full || tv.pages.top == Page.Guide
        if (driven) FocusArea(active = desk.entered, closed = desk.entered) { ReminderCard(desk, due, hint = !desk.entered) } else ReminderCard(desk, due, hint = false)
    }
}

/** The same card in a window of its own, over another app. */
@Composable
internal fun ReminderOver(desk: RemindDesk, due: Due) = Box(Modifier.padding(horizontal = look.space.gutterX, vertical = look.space.gutterY)) {
    FocusArea(closed = true) { ReminderCard(desk, due, hint = false) }
}

/**
 * A window over other apps. The app under it goes on as if nothing was there. For a moment the keys stay with that app, so that a press that was on its way is no answer; then they come here.
 */
internal class OverOthers(private val app: Application, private val settings: () -> Settings) {
    private val windows get() = app.getSystemService(WindowManager::class.java)
    private var window: Window? = null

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

    private inner class Window(content: @Composable () -> Unit) : android.widget.FrameLayout(app) {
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
