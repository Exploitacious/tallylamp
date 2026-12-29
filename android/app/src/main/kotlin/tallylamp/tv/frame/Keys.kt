package tallylamp.tv.frame

import android.media.AudioManager
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.KeyEvent
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.rememberUpdatedState
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyEngine
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.NumberPad
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.pages.Page
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

/** What a remote sent and what was made of it, for the panel that shows it. */
data class Heard(val key: Key, val code: Int, val name: String, val repeat: Int, val became: String, /** A digit of a PIN: which one is nobody's business. */ val secret: Boolean = false)

/**
 * Every key comes through here. Where somebody watches or is in the guide a key means an action, by the table that a person can change ([TakesKeys]); on all other pages and in every sheet it
 * moves Compose's focus. What nobody takes of the actions is done by [Deeds], so that Play is Play everywhere.
 *
 * A press belongs to what was on top when it began. A menu that opens while OK is held must not take the release of that OK for a press on its first entry.
 */
class KeyDesk(private val tv: Tv) {
    internal class Taker(val layer: Int, val place: () -> Place?, val leaves: () -> Set<Key>, val take: (KeyOutcome.Run) -> Boolean)

    private val takers = ArrayList<Taker>()
    private val began = HashMap<Int, Taker?>()
    private val hands = Handler(Looper.getMainLooper())
    private val deeds = Deeds(tv)
    private var engine = engine()

    /**
     * Who sees every key before anything else does, and says true to what is theirs: a key that is being learned, a card that one press leads to. Whoever takes a press takes its release too.
     */
    val first = ArrayList<(KeyEvent) -> Boolean>()

    /** Whose keys they are now; null where they move focus. */
    val place: Place? get() = takers.lastOrNull()?.place?.invoke()

    /** How many places are on the screen where digits are a secret: the panel does not say them. */
    internal var secrets = 0

    /** The last keys, for the panel. */
    val heard = mutableStateListOf<Heard>()

    private val tuner get() = tv.hub.value?.tuner
    private val pad = object : NumberPad {
        override val shown get() = tuner?.state?.value?.typed != null
        override fun take() = tuner?.take() ?: Unit
        override fun erase() = tuner?.eraseDigit() ?: Unit
        override fun drop() = tuner?.dropDigits() ?: Unit
    }

    private fun engine() = tv.settings.now.let { KeyEngine(it.keys, NumberPad.None, holdMillis = it[All.Remote.hold].toLong()) }

    /** The table was changed, or how long a hold is. */
    fun adjust() {
        val s = tv.settings.now
        if (engine.keymap != s.keys || s[All.Remote.hold].toLong() != held) {
            held = s[All.Remote.hold].toLong()
            engine = engine()
        }
    }

    private var held = 500L

    internal fun comes(t: Taker) {
        // Of two in the same layer the later one is on top.
        takers.add(takers.indexOfLast { it.layer <= t.layer } + 1, t)
    }

    internal fun goes(t: Taker) {
        takers.remove(t)
    }

    /** The app lost the keys to something else, such as the box's own menu. */
    fun drop() {
        engine.drop()
        began.clear()
    }

    /** True when it was taken. [pass] gives it to Compose and then to the system. */
    fun dispatch(e: KeyEvent, pass: (KeyEvent) -> Boolean): Boolean {
        val down = e.action == KeyEvent.ACTION_DOWN
        if (down) tv.touched()
        engine.pad = pad
        val key = Key.ofAndroid(e.keyCode)
        if (first.toList().any { it(e) }) {
            began.remove(e.keyCode)
            return true.also { note(e, key, "taken") }
        }
        val top = takers.lastOrNull()
        if (down && e.repeatCount == 0) began[e.keyCode] = top
        else {
            val owner = if (down) began[e.keyCode] else began.remove(e.keyCode)
            if (owner !== top) {
                if (!down) engine.up(key, e.eventTime, canceled = true)
                return true.also { note(e, key, "was for something else") }
            }
        }
        val place = top?.place?.invoke()?.takeUnless { key in top.leaves() }
        if (place == null) {
            val taken = pass(e) || down && key in OUTWARD && tv.corner.enters()
            // Media keys work on every page. Volume, power and the like stay the system's.
            val then = if (!taken && down && e.repeatCount == 0) EVERYWHERE[key] else null
            note(e, key, if (then != null) then.label else if (taken) "moved focus" else "Handled by Android")
            if (then != null) deeds.run(then, 0, key)
            return taken || then != null || key in EVERYWHERE
        }
        val out = if (down) engine.down(key, place, e.eventTime, e.repeatCount) else engine.up(key, e.eventTime, e.isCanceled)
        wake()
        return act(e, key, out, top) ?: pass(e)
    }

    /** Null: not ours. */
    private fun act(e: KeyEvent?, key: Key, out: KeyOutcome, top: Taker?): Boolean? {
        when (out) {
            is KeyOutcome.Run -> {
                note(e, key, out.action.label + if (out.press == Press.HOLD) ", long press" else "")
                if (top?.take?.invoke(out) != true) deeds.run(out.action, out.repeat, key)
            }
            is KeyOutcome.Digit -> {
                note(e, key, "digit")
                tuner?.digit(out.digit)
            }
            KeyOutcome.Swallow -> note(e, key, "waits")
            KeyOutcome.Pass -> {
                note(e, key, "Handled by Android")
                return null
            }
        }
        return true
    }

    /** A hold is due while nobody moves a finger, so it needs a clock. */
    private fun wake() {
        hands.removeCallbacks(due)
        engine.deadline()?.let { hands.postAtTime(due, it) }
    }

    private val due = object : Runnable {
        override fun run() {
            while (true) act(null, Key(""), engine.tick(SystemClock.uptimeMillis()) ?: break, takers.lastOrNull())
            wake()
        }
    }

    /** What an action does everywhere, for a page that has made another one of the key. True when that is something. */
    fun does(action: Action, repeat: Int = 0): Boolean = deeds.run(action, repeat)

    /** A key by its own name, from a phone that is used as a remote. Where focus moves it is the arrow itself. */
    fun press(name: String) {
        tv.touched()
        val code = CODES[name] ?: return
        tv.remote?.invoke(code)
    }

    private fun note(e: KeyEvent?, key: Key, became: String) {
        if (e != null && e.action == KeyEvent.ACTION_UP && became == "moved focus") return
        val hides = secrets > 0 && e != null && (e.keyCode in KeyEvent.KEYCODE_0..KeyEvent.KEYCODE_9 || e.keyCode in KeyEvent.KEYCODE_NUMPAD_0..KeyEvent.KEYCODE_NUMPAD_9)
        heard.add(if (hides) Heard(Key(""), 0, "", 0, became, secret = true) else Heard(key, e?.keyCode ?: 0, e?.let { KeyEvent.keyCodeToString(it.keyCode) }.orEmpty(), e?.repeatCount ?: 0, became))
        if (heard.size > 8) heard.removeAt(0)
    }

    private companion object {
        /** Arrows that lead to a card in the corner when nothing of the page is there any more. */
        val OUTWARD = setOf(Key.RIGHT, Key.DOWN)

        /** What does the same on every page. */
        val EVERYWHERE = mapOf(
            Key.PLAY_PAUSE to Action.PLAY_PAUSE, Key.STOP to Action.STOP, Key.REWIND to Action.SEEK_BACK, Key.FORWARD to Action.SEEK_AHEAD, Key.GUIDE to Action.GUIDE_BESIDE,
            Key.SEARCH to Action.SEARCH, Key.RECORD to Action.RECORD, Key.LAST to Action.CHANNEL_LAST, Key.PAGE_UP to Action.CHANNEL_UP, Key.PAGE_DOWN to Action.CHANNEL_DOWN,
        )

        /** Command.key, as phones send it. */
        val CODES = mapOf(
            "up" to KeyEvent.KEYCODE_DPAD_UP, "down" to KeyEvent.KEYCODE_DPAD_DOWN, "left" to KeyEvent.KEYCODE_DPAD_LEFT, "right" to KeyEvent.KEYCODE_DPAD_RIGHT,
            "ok" to KeyEvent.KEYCODE_DPAD_CENTER, "enter" to KeyEvent.KEYCODE_DPAD_CENTER, "back" to KeyEvent.KEYCODE_BACK, "menu" to KeyEvent.KEYCODE_MENU, "guide" to KeyEvent.KEYCODE_GUIDE,
        )
    }
}

/** What an action does that no page has taken for itself. True when that is something. */
class Deeds(private val tv: Tv) {
    /** [by]: the key that did it, where that says more: the one for search is a microphone on most remotes. */
    fun run(action: Action, repeat: Int, by: Key? = null): Boolean {
        val tuner = tv.hub.value?.tuner
        val s = tv.settings.now
        val prefs = tv.hub.value?.prefs
        // Nobody has said who they are: a key of the remote leads past that question as little as an arrow does.
        if (tv.pages.top.gate && action !in AT_THE_GATE) return true
        val up = if (s[All.Remote.upIsNext]) 1 else -1
        when (action) {
            Action.CHANNEL_UP -> tuner?.zap(up, repeat > 0)
            Action.CHANNEL_DOWN -> tuner?.zap(-up, repeat > 0)
            Action.CHANNEL_LAST -> tuner?.previousChannel()
            Action.PLAY_PAUSE -> tuner?.toggle()
            Action.STOP -> tuner?.stop()
            Action.RESTART -> tuner?.startOver()
            Action.LIVE -> tuner?.toLive()
            Action.SEEK_BACK -> tuner?.skip(-(prefs?.skipBack ?: 10).toDouble())
            Action.SEEK_AHEAD -> tuner?.skip((prefs?.skipAhead ?: 30).toDouble())
            Action.FAVORITE -> tuner?.state?.value?.card?.let { card -> tv.hub.value?.star(card) }
            Action.GUIDE_BESIDE, Action.GUIDE_OVER -> tv.open(Page.Guide)
            Action.RETURN -> if (tv.running != Running.NOTHING) tv.open(Page.Watching)
            Action.BACK -> tv.back()
            Action.HOME -> tv.open(Page.Home)
            Action.SEARCH -> tv.open(Page.Search(speaks = by == Key.SEARCH))
            Action.SETTINGS -> tv.open(Page.Settings())
            Action.RECORDINGS -> tv.open(Page.Recordings)
            Action.MOVIES -> tv.open(Page.Movies)
            Action.SHOWS -> tv.open(Page.Shows)
            Action.HISTORY -> tv.open(Page.History())
            Action.STATS -> tv.settings.choose(All.About.facts, !s[All.About.facts])
            Action.VOLUME_UP -> volume(AudioManager.ADJUST_RAISE)
            Action.VOLUME_DOWN -> volume(AudioManager.ADJUST_LOWER)
            Action.MUTE -> volume(AudioManager.ADJUST_TOGGLE_MUTE)
            Action.CORNER -> {
                if (tv.pages.top != Page.Watching) tv.open(Page.Watching)
                tv.pictures.corner()
            }
            Action.MULTIVIEW -> tv.pictures.beside()
            Action.OVER_APPS -> tv.player.glass?.corner()
            Action.ELSEWHERE -> tv.outside.asksHere()
            Action.PRIVATE -> if (tv.isKid) tv.notices.say("Switch to an adult profile to change this.") else tv.hub.value?.togglePrivate()
            Action.RECORD -> tv.keeping.press()
            Action.EXIT -> tv.leave()
            Action.NOTHING -> Unit
            else -> return false // a list, a bar or a sheet over the picture: those are the pages' own
        }
        return true
    }

    private companion object {
        val AT_THE_GATE = setOf(Action.BACK, Action.EXIT, Action.VOLUME_UP, Action.VOLUME_DOWN, Action.MUTE, Action.NOTHING)
    }

    private fun volume(how: Int) = tv.app.getSystemService(AudioManager::class.java).adjustSuggestedStreamVolume(how, AudioManager.STREAM_MUSIC, AudioManager.FLAG_SHOW_UI)
}

/** Layers of what can have the keys: a later one is over the ones before it. */
object Layer {
    const val PAGE = 0
    const val OVER = 1
    const val SHEET = 2
}

/**
 * While this is on the screen, keys are actions at [place]. [take] is told each and returns true when it did something about it; what it leaves is done as everywhere ([Deeds]). A [place] of
 * null leaves the keys to focus, as for a list with things to press, and [leaves] are those that focus has all the same: OK, for a button that stands over the picture while the arrows change the channel.
 */
@Composable
fun TakesKeys(place: Place?, layer: Int = Layer.PAGE, leaves: Set<Key> = emptySet(), take: (KeyOutcome.Run) -> Boolean) {
    val desk = androidx.compose.ui.platform.LocalContext.current.tv.keys
    val where by rememberUpdatedState(place)
    val does by rememberUpdatedState(take)
    val kept by rememberUpdatedState(leaves)
    DisposableEffect(desk, layer) {
        val t = KeyDesk.Taker(layer, { where }, { kept }, { does(it) })
        desk.comes(t)
        onDispose { desk.goes(t) }
    }
}
