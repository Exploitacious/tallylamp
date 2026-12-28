package tallylamp.tv.settings

import android.view.KeyEvent
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.tv.kit.each
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.keys.offers
import tallylamp.core.pages.Page
import tallylamp.core.words.Say
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.ChoiceRow
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Tabs
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.widest
import tallylamp.tv.look.look

internal const val IDENTIFY = "Identify button"
internal const val PRESS_A_BUTTON = "Press a remote button"
internal const val RESET_ALL = "Reset all buttons"
internal const val SHORT = "Short press"
internal const val LONG = "Long press"
internal const val SAME = "Same as short press"
internal const val ANDROIDS = "Use Android default"

/** Places with a table of their own, as far as there is something to press in them. */
private val PLACES = listOf(Place.WATCHING, Place.GUIDE, Place.CHANNELS, Place.GROUPS, Place.PANEL)

/** The system's until somebody gives them something else: the receiver goes on answering them otherwise. */
private val LOUDNESS = setOf(Key.VOLUME_UP, Key.VOLUME_DOWN, Key.MUTE)

/** The rest of a remote that has more than the Shield's, in the order it is looked at. */
private val MORE = listOf(
    Key.MENU, Key.INFO, Key.GUIDE, Key.SEARCH, Key.PAGE_UP, Key.PAGE_DOWN, Key.LAST, Key.STOP, Key.RECORD, Key.NEXT, Key.PREVIOUS, Key.AUDIO, Key.SUBTITLES, Key.BOOKMARK, Key.RED, Key.GREEN, Key.YELLOW, Key.BLUE,
) + LOUDNESS + Key.BACKSPACE + Key.DIGITS

/**
 * What each key does, pressed and held, for each place: a drawing of the remote with the key that is talked about lit, and beside it the table. The quick way is to press the key one means. A change that
 * would leave somebody without a way back, or without a way to these settings, is not taken.
 */
@Composable
internal fun KeysPage() {
    val tv = LocalTv.current
    val memory = LocalFocusMemory.current
    val map = tv.settings.state.collectAsState().value.keys
    var part by rememberSaveable { mutableIntStateOf(0) }
    var lit by remember { mutableStateOf(Key.OK) }
    var learns by remember { mutableStateOf(false) }
    val place = PLACES[part]
    val others = MORE.filter { it !in Key.SHIELD } + map.keys(place).filter { it !in Key.SHIELD && it !in MORE }
    val list = rememberLazyListState()
    val scope = rememberCoroutineScope()
    fun open(key: Key) = tv.sheets.show("key", closed = {
        // The key that was talked about has focus then, also one that was pressed and is far down in the list, or is in it only now.
        val now = tv.settings.now.keys
        val i = (Key.SHIELD.map { it.id } + "more" + (MORE.filter { it !in Key.SHIELD } + now.keys(place).filter { it !in Key.SHIELD && it !in MORE }).map { it.id }).indexOf(key.id)
        if (i >= 0) {
            memory?.instead("key/${key.id}")
            scope.launch { if (list.layoutInfo.visibleItemsInfo.none { it.key == key.id && it.offset >= 0 && it.offset + it.size <= list.layoutInfo.viewportEndOffset }) list.scrollToItem((i - 3).coerceAtLeast(0)) }
        }
    }) { KeySheet(place, key) }
    Box(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxSize().padding(start = look.space.rail + look.space.gutterX - look.space.s32 + look.space.s12, end = look.space.gutterX), Arrangement.spacedBy(look.space.s24)) {
            Column(Modifier.weight(1f).fillMaxHeight().padding(top = look.space.gutterY)) {
                Row(Modifier.fillMaxWidth().padding(bottom = look.space.s8), Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically) {
                    Column(Modifier.weight(1f).padding(start = look.space.s12)) {
                        Words("Remote buttons", style = look.type.title)
                        Words("Press a button on the remote, or choose one from the list.", style = look.type.body, color = look.tones.ink2, lines = 2)
                    }
                    Button(IDENTIFY, { learns = true }, Modifier.focusName("keys/learn", begins = true), Weight.PRIMARY, Icon.KEYBOARD)
                }
                Tabs(PLACES.map { it.label }, part, { part = it })
                LazyColumn(Modifier.weight(1f).fillMaxWidth(), list, contentPadding = PaddingValues(top = look.space.s4, bottom = look.space.gutterY)) {
                    each(Key.SHIELD, { it.id }) { _, it -> KeyRow(it, place, map, { lit = it }) { open(it) } }
                    item("more") { Words("Additional remote buttons", Modifier.padding(start = look.space.s12, top = look.space.s16, bottom = look.space.s4), look.type.head, look.tones.ink2) }
                    each(others, { it.id }) { _, it -> KeyRow(it, place, map, { lit = it }) { open(it) } }
                    item("reset") {
                        ListRow(RESET_ALL, { tv.sheets.show("reset") { ResetQuestion() } }, Modifier.padding(top = look.space.s12).focusName("keys/reset"), "Resets every button, in every section", icon = Icon.RESTART)
                    }
                }
            }
            Column(Modifier.width(150.dp).fillMaxHeight().padding(top = look.space.gutterY), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
                Remote(lit)
                Words(lit.label, style = look.type.label)
            }
        }
        MainRail(Page.Settings())
    }
    if (learns) Learns(tv) { key ->
        learns = false
        if (key != null) {
            lit = key
            open(key)
        }
    }
}

@Composable
private fun KeyRow(key: Key, place: Place, map: KeyMap, onLook: () -> Unit, onPress: () -> Unit) {
    val tones = look.tones
    Pressable(onPress, Modifier.fillMaxWidth().focusName("key/${key.id}").onFocusChanged { if (it.isFocused) onLook() }, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control)).heightIn(min = 40.dp).padding(horizontal = look.space.s12, vertical = look.space.s4),
            Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
        ) {
            val ink = if (focused) tones.onFocus else tones.ink1
            val quiet = if (focused) tones.onFocus else tones.ink2
            Words(key.label, Modifier.width(96.dp), look.type.label, ink, lines = 2)
            Does(map.action(place, key, Press.SHORT), key, Modifier.weight(1f), ink)
            Does(map.action(place, key, Press.HOLD), key, Modifier.weight(1f), quiet, held = true)
            // One width for every row, so that the columns stand in line, and wide enough for the word with large text.
            Words(if (map.isChanged(place, key)) "Changed" else "", Modifier.width(maxOf(60.dp, widest(look.type.small, listOf("Changed")))), look.type.small, quiet)
        }
    }
}

@Composable
private fun Does(a: Action?, key: Key, modifier: Modifier, ink: Color, held: Boolean = false) =
    Words(sayOf(a, key, held), modifier.semantics { contentDescription = "${if (held) LONG else SHORT}: ${sayOf(a, key, held)}" }, look.type.small, ink, lines = 3)

private fun sayOf(a: Action?, key: Key, held: Boolean): String = when {
    a != null -> (if (held) "$LONG: " else "") + a.label
    held -> ""
    key in LOUDNESS -> "TV or receiver volume"
    else -> "Nothing"
}

/** One key: pressed, held, and as it was. */
@Composable
private fun KeySheet(place: Place, key: Key) {
    val tv = LocalTv.current
    val map = tv.settings.state.collectAsState().value.keys
    SideSheet(key.label, "${place.label}. Press OK to choose another action.") {
        for (press in Press.entries) {
            val now = map.action(place, key, press)
            ChoiceRow(if (press == Press.SHORT) SHORT else LONG, sayOf(now, key, false).let { if (now == null && press == Press.HOLD) SAME else it }, {
                tv.sheets.show("action") { ActionList(place, key, press) }
            }, Modifier.focusName("press/$press", begins = press == Press.SHORT))
        }
        if (map.isChanged(place, key)) ListRow("Reset this button", {
            val back = map.reset(place, key)
            if (back == null) tv.notices.say("This button can't be reset by itself. Reset all buttons instead.", Notices.Kind.WARN) else tv.settings.change { it.with(back) }
        }, Modifier.focusName("press/back"), icon = Icon.RESTART)
        if (key in LOUDNESS) Words("These control the volume of the TV or receiver. With another action, they do that instead while Tallylamp is in front.", Modifier.padding(look.space.s12), look.type.body, look.tones.ink2, lines = 6)
    }
}

@Composable
private fun ActionList(place: Place, key: Key, press: Press) {
    val tv = LocalTv.current
    val map = tv.settings.state.collectAsState().value.keys
    val now = map.action(place, key, press)
    val first = remember { now }
    fun give(a: Action?) {
        val next = map.with(place, key, press, a)
        if (next != null) {
            tv.settings.change { it.with(next) }
            tv.sheets.close("action")
            return
        }
        // Nobody locks themselves out: it says what would be missing, and leaves everything as it is.
        val cut = map.trying(place, key, press, a).stranded().first()
        tv.notices.say(
            if (cut == Place.WATCHING) "Assign Settings to another button first." else "Assign Back for ${cut.label.lowercase()} to another button first.",
            Notices.Kind.WARN,
        )
    }
    SideSheet("${key.label}, ${(if (press == Press.SHORT) SHORT else LONG).lowercase()}", place.label) {
        ListRow(if (press == Press.HOLD) SAME else ANDROIDS, { give(null) }, Modifier.focusName("action/none", begins = first == null), if (press == Press.HOLD) "" else "Android handles this button", chosen = now == null)
        for ((part, all) in offers(place, key, first)) {
            MenuPart(part.label)
            for (a in all) ListRow(a.label, { give(a) }, Modifier.focusName("action/${a.id}", begins = a == first), chosen = a == now)
        }
    }
}

@Composable
private fun ResetQuestion() {
    val tv = LocalTv.current
    QuestionSheet("Reset all buttons?", "Your button assignments are removed in every section.", listOf(Answer("Cancel", primary = true) { tv.sheets.close("reset") }, Answer(RESET_ALL, icon = Icon.RESTART) {
        val had = tv.settings.now
        tv.sheets.close("reset")
        tv.settings.change { it.with(KeyMap.DEFAULT) }
        val after = tv.settings.now
        tv.notices.undo("Remote buttons reset.", back = { tv.settings.change { it.undone(had, after) } }, gone = {})
    }))
}

/** The next key that is pressed is the one that is meant, whichever it is and also when nobody here has a name for it. Without one it is over after a while. */
@Composable
private fun Learns(tv: Tv, onKey: (Key?) -> Unit) {
    var left by remember { mutableIntStateOf(10) }
    var heard by remember { mutableStateOf<Key?>(null) }
    DisposableEffect(Unit) {
        val hears = { e: KeyEvent ->
            // Its release belongs to it too, and only then is it over: the page must not get half of a press.
            if (e.action == KeyEvent.ACTION_DOWN) heard = heard ?: Key.ofAndroid(e.keyCode) else heard?.let { if (it == Key.ofAndroid(e.keyCode)) onKey(it) }
            true
        }
        tv.keys.first.add(0, hears)
        onDispose { tv.keys.first.remove(hears) }
    }
    LaunchedEffect(Unit) {
        while (left > 0) {
            delay(1000)
            left--
        }
        onKey(heard)
    }
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Column(Modifier.background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(look.space.s24).width(360.dp), Arrangement.spacedBy(look.space.s12)) {
            Words(heard?.label ?: PRESS_A_BUTTON, style = look.type.title, lines = 2)
            Words(if (heard != null) "" else "Any button, including Back. Nothing happens but its name is shown. Closes in ${Say.many(left, "second")}.", color = look.tones.ink2, lines = 3)
        }
    }
}

// ---- the drawing ----

/** Where a key is on a drawing, in shares of its width and height, and how large. */
private class Spot(val x: Float, val y: Float, val w: Float, val h: Float = w, val round: Boolean = true)

/** The Shield's own, from the top down: a slim bar with a ring of arrows and three keys for playing under it. */
private val SHIELD: Map<Key, Spot> = mapOf(
    Key.UP to Spot(0.5f, 0.165f, 0.2f, 0.045f), Key.DOWN to Spot(0.5f, 0.325f, 0.2f, 0.045f), Key.LEFT to Spot(0.24f, 0.245f, 0.1f, 0.09f), Key.RIGHT to Spot(0.76f, 0.245f, 0.1f, 0.09f),
    Key.OK to Spot(0.5f, 0.245f, 0.3f), Key.BACK to Spot(0.3f, 0.43f, 0.24f), Key.PLAY_PAUSE to Spot(0.7f, 0.61f, 0.24f), Key.REWIND to Spot(0.3f, 0.61f, 0.24f), Key.FORWARD to Spot(0.3f, 0.70f, 0.24f),
)

/** One with everything, for the keys the Shield's does not have. */
private val LARGE: Map<Key, Spot> = buildMap {
    put(Key.MUTE, Spot(0.22f, 0.05f, 0.14f)); put(Key.SEARCH, Spot(0.5f, 0.05f, 0.14f)); put(Key.MENU, Spot(0.78f, 0.05f, 0.14f))
    put(Key.UP, Spot(0.5f, 0.125f, 0.18f, 0.035f)); put(Key.DOWN, Spot(0.5f, 0.265f, 0.18f, 0.035f)); put(Key.LEFT, Spot(0.27f, 0.195f, 0.08f, 0.07f)); put(Key.RIGHT, Spot(0.73f, 0.195f, 0.08f, 0.07f)); put(Key.OK, Spot(0.5f, 0.195f, 0.26f))
    put(Key.BACK, Spot(0.17f, 0.31f, 0.14f)); put(Key.INFO, Spot(0.39f, 0.31f, 0.14f)); put(Key.GUIDE, Spot(0.61f, 0.31f, 0.14f)); put(Key.LAST, Spot(0.83f, 0.31f, 0.14f))
    put(Key.VOLUME_UP, Spot(0.2f, 0.39f, 0.16f, 0.04f, false)); put(Key.VOLUME_DOWN, Spot(0.2f, 0.44f, 0.16f, 0.04f, false)); put(Key.PAGE_UP, Spot(0.8f, 0.39f, 0.16f, 0.04f, false)); put(Key.PAGE_DOWN, Spot(0.8f, 0.44f, 0.16f, 0.04f, false))
    put(Key.BOOKMARK, Spot(0.5f, 0.39f, 0.13f)); put(Key.AUDIO, Spot(0.41f, 0.45f, 0.12f)); put(Key.SUBTITLES, Spot(0.59f, 0.45f, 0.12f))
    listOf(Key.PREVIOUS, Key.REWIND, Key.FORWARD, Key.NEXT).forEachIndexed { i, k -> put(k, Spot(0.17f + i * 0.22f, 0.52f, 0.13f)) }
    listOf(Key.RECORD, Key.STOP, Key.PLAY_PAUSE).forEachIndexed { i, k -> put(k, Spot(0.25f + i * 0.25f, 0.58f, 0.13f)) }
    listOf(Key.RED, Key.GREEN, Key.YELLOW, Key.BLUE).forEachIndexed { i, k -> put(k, Spot(0.17f + i * 0.22f, 0.65f, 0.15f, 0.018f, false)) }
    for (n in 1..9) put(Key.DIGITS[n], Spot(0.25f + (n - 1) % 3 * 0.25f, 0.71f + (n - 1) / 3 * 0.062f, 0.15f))
    put(Key.DIGITS[0], Spot(0.5f, 0.896f, 0.15f)); put(Key.BACKSPACE, Spot(0.75f, 0.896f, 0.15f))
}

/** The remote that has the key: the slim one of the Shield, or one with everything. The key itself is lit. */
@Composable
private fun Remote(lit: Key) {
    val tones = look.tones
    val slim = lit in Key.SHIELD
    val colors = mapOf(Key.RED to tones.lamp, Key.GREEN to tones.bar("sport").mark, Key.YELLOW to tones.bar("kids").mark, Key.BLUE to tones.bar("news").mark)
    Canvas(Modifier.size(if (slim) 84.dp else 132.dp, 400.dp).semantics { contentDescription = "Remote drawing with ${lit.label} highlighted" }) {
        val corner = CornerRadius(size.width * (if (slim) 0.3f else 0.16f))
        drawRoundRect(tones.glass2, cornerRadius = corner)
        drawRoundRect(tones.lineStrong, cornerRadius = corner, style = Stroke(1.dp.toPx()))
        fun ring(s: Spot, w: Float) = drawCircle(tones.glass3, size.width * w / 2, Offset(size.width * s.x, size.height * s.y))
        val spots = if (slim) SHIELD else LARGE
        ring(spots.getValue(Key.OK), if (slim) 0.82f else 0.62f)
        if (slim) for (dead in listOf(Spot(0.5f, 0.06f, 0.16f), Spot(0.7f, 0.43f, 0.24f), Spot(0.3f, 0.52f, 0.24f), Spot(0.7f, 0.52f, 0.24f), Spot(0.7f, 0.70f, 0.24f))) spot(dead, tones.glass1) // Home, the microphone and the like, which never reach an app
        for ((key, s) in spots) spot(s, if (key == lit) tones.focus else colors[key] ?: tones.glass4)
        if (lit !in spots) drawCircle(tones.focus, 5.dp.toPx(), Offset(size.width / 2, size.height * 0.96f)) // one that nobody has drawn
    }
}

private fun DrawScope.spot(s: Spot, color: Color) {
    val w = size.width * s.w
    val h = if (s.w == s.h && s.round) w else size.height * s.h
    val at = Offset(size.width * s.x - w / 2, size.height * s.y - h / 2)
    drawRoundRect(color, at, Size(w, h), CornerRadius(if (s.round) minOf(w, h) / 2 else 4.dp.toPx()))
}
