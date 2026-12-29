package tallylamp.tv.settings

import tallylamp.tv.kit.rememberSending
import tallylamp.tv.kit.Sent
import tallylamp.tv.kit.Sending
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import tallylamp.tv.kit.each
import tallylamp.core.settings.All
import tallylamp.core.settings.Kind
import tallylamp.core.settings.Person
import tallylamp.core.settings.Settings
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.FocusMemory
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.draft
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.recordings.ChannelPicker

/** What a line says while it is carried up and down. */
internal const val MOVES = "Move with Up or Down"

/** A color shown as such, with an edge in the ink of its line: on a line with focus, which has the accent color, the color of the focus would vanish. */
@Composable
internal fun Swatch(color: Color, ink: Color) = Box(Modifier.size(20.dp).background(color, CircleShape).border(2.dp, ink, CircleShape))

/** The name of what is chosen, over whatever is there to choose from. */
@Composable
internal fun InsideHead(title: String, sub: String = "") = Column(Modifier.padding(start = look.space.s12, bottom = look.space.s8)) {
    Words(title, style = look.type.head, lines = 3)
    if (sub.isNotEmpty()) Words(sub, style = look.type.body, color = look.tones.ink2, lines = 4)
}

/** One of several, in the middle of the page. [stays]: it stays open after a choice, because somebody tries one after the other. */
@Composable
internal fun <T : Any> Choose(title: String, all: List<T>, chosen: @Composable (Settings) -> T, say: (T) -> String, desk: Desk, stays: Boolean, color: ((T) -> Color)? = null, onChoose: (T) -> Unit) {
    val s by desk.tv.settings.state.collectAsState()
    val now = chosen(s)
    val begins = remember { all.indexOf(now).coerceAtLeast(0) }
    InsideHead(title)
    Begins("in/$begins")
    LazyColumn(Modifier.fillMaxSize(), rememberLazyListState((begins - 3).coerceAtLeast(0)), contentPadding = PaddingValues(bottom = look.space.gutterY)) {
        itemsIndexed(all) { i, o ->
            ListRow(say(o), {
                onChoose(o)
                if (!stays) desk.close()
            }, Modifier.focusName("in/$i", begins = i == begins), chosen = o == now, before = color?.let { c -> { ink -> Swatch(c(o), ink) } })
        }
    }
}

/** A number out of many: Left and Right move it, faster while they are held, and what it does is seen beside it. */
@Composable
internal fun Dial(title: String, kind: Kind.Number, value: (Settings) -> Int, first: Int, desk: Desk, onChange: (Int) -> Unit) {
    val s by desk.tv.settings.state.collectAsState()
    val now = value(s)
    val all = kind.offered
    var held by remember { mutableIntStateOf(0) }
    InsideHead(title)
    Begins("in/dial")
    Pressable(
        { desk.close() },
        Modifier.fillMaxWidth().padding(horizontal = look.space.s12).focusName("in/dial", begins = true).onPreviewKeyEvent { e ->
            val by = when (e.key) {
                Key.DirectionLeft -> -1
                Key.DirectionRight -> 1
                Key.DirectionUp, Key.DirectionDown -> return@onPreviewKeyEvent true
                else -> return@onPreviewKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown) {
                held = if (e.nativeKeyEvent.repeatCount > 0) held + 1 else 0
                var to = now
                repeat(if (held > 20) 4 else if (held > 8) 2 else 1) { to = kind.beside(to, by) }
                if (to != now) onChange(to)
            }
            true
        },
        says = "$title ${kind.say(now)}",
    ) {
        Column(Modifier.fillMaxWidth().background(look.tones.glass2, RoundedCornerShape(look.space.control)).padding(look.space.s16), Arrangement.spacedBy(look.space.s12), Alignment.CenterHorizontally) {
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s24), verticalAlignment = Alignment.CenterVertically) {
                Drawing(Icon.LEFT, size = 18.dp, color = if (now > all.min()) look.tones.ink1 else look.tones.glass4)
                Words(kind.say(now), Modifier.widthIn(min = 130.dp), look.type.display, align = TextAlign.Center)
                Drawing(Icon.RIGHT, size = 18.dp, color = if (now < all.max()) look.tones.ink1 else look.tones.glass4)
            }
            val tones = look.tones
            Box(Modifier.fillMaxWidth().padding(vertical = look.space.s4).drawBehind {
                val y = size.height / 2
                fun x(n: Int) = size.width * (n - all.min()) / (all.max() - all.min()).coerceAtLeast(1)
                drawLine(tones.track, Offset(0f, y), Offset(size.width, y), 3.dp.toPx())
                drawLine(tones.ink3, Offset(x(first), y - 6.dp.toPx()), Offset(x(first), y + 6.dp.toPx()), 1.5.dp.toPx())
                drawCircle(tones.focus, 6.dp.toPx(), Offset(x(now), y))
            }) { Box(Modifier.padding(vertical = look.space.s8)) }
        }
    }
    Words("Use Left or Right to adjust, and long press to go faster. Press OK when done.", Modifier.padding(look.space.s12), look.type.body, look.tones.ink2, lines = 3)
}

/** What is carried has moved under the finger, and focus goes with it. A list keeps the line at its top in place, which would hide what stands before that one now. */
private suspend fun LazyListState.follows(memory: FocusMemory?, name: String, at: Int) {
    if (at <= firstVisibleItemIndex) scrollToItem((at - 1).coerceAtLeast(0))
    withFrameNanos { }
    memory?.go("in/$name")
}

/**
 * What somebody understands, in the order of their liking. OK takes a language in or out; with Right it is picked up, Up and Down carry it, and OK puts it down.
 */
@Composable
internal fun Languages(desk: Desk, onChange: (List<String>) -> Unit) {
    val hub = LocalHub.current
    val prefs = hub.boot.collectAsState().value?.prefs ?: return
    val memory = LocalFocusMemory.current
    val mine = prefs.languages
    val all = mine + LANGUAGES.filter { it !in mine }
    var carried by remember { mutableStateOf<String?>(null) }
    InsideHead(Person.languages.label, "Video starts with the first. OK adds or removes one, and Right moves it.")
    Begins("in/${all.first()}")
    val list = rememberLazyListState()
    LaunchedEffect(mine) { carried?.let { c -> list.follows(memory, c, mine.indexOf(c)) } }
    androidx.activity.compose.BackHandler(carried != null) { carried = null }
    LazyColumn(Modifier.fillMaxSize(), list, contentPadding = PaddingValues(bottom = look.space.gutterY)) {
        each(all, { it }) { i, l ->
            val on = l in mine
            ListRow(
                languageOf(l), {
                    when {
                        carried != null -> carried = null
                        on && mine.size > 1 -> onChange(mine - l)
                        on -> desk.tv.notices.say("Keep at least one preferred language.")
                        else -> onChange(mine + l)
                    }
                },
                Modifier.focusName("in/$l", begins = i == 0).onPreviewKeyEvent { e ->
                    val down = e.type == KeyEventType.KeyDown
                    when {
                        carried == l && e.key in setOf(Key.DirectionUp, Key.DirectionDown) -> {
                            if (down) {
                                val to = (i + if (e.key == Key.DirectionUp) -1 else 1).coerceIn(0, mine.lastIndex)
                                if (to != i) onChange((mine - l).toMutableList().apply { add(to, l) })
                            }
                            true
                        }
                        e.key == Key.DirectionRight -> true.also { if (down && on && mine.size > 1) carried = l }
                        carried == l && e.key == Key.DirectionLeft -> true.also { if (down) carried = null }
                        else -> false
                    }
                },
                chosen = on, end = if (carried == l) MOVES else if (on) "${i + 1}" else "",
            )
        }
    }
}

/** Things in an order of somebody's own, some of them left out. OK takes one in or out; with Right it is picked up, Up and Down carry it, and OK puts it down, as the languages do. */
@Composable
internal fun Ordered(title: String, all: List<Pair<String, String>>, on: (String) -> Boolean, onTurn: (String) -> Unit, onOrder: (List<String>) -> Unit) {
    val memory = LocalFocusMemory.current
    var carried by remember { mutableStateOf<String?>(null) }
    InsideHead(title, "Press OK to show or hide one, and Right to move it.")
    all.firstOrNull()?.let { Begins("in/${it.first}") }
    val ids = all.map { it.first }
    val list = rememberLazyListState()
    LaunchedEffect(ids) { carried?.let { c -> list.follows(memory, c, ids.indexOf(c)) } }
    androidx.activity.compose.BackHandler(carried != null) { carried = null }
    LazyColumn(Modifier.fillMaxSize(), list, contentPadding = PaddingValues(bottom = look.space.gutterY)) {
        each(all, { it.first }) { i, (id, name) ->
            ListRow(
                name, { if (carried != null) carried = null else onTurn(id) },
                Modifier.focusName("in/$id", begins = i == 0).onPreviewKeyEvent { e ->
                    val down = e.type == KeyEventType.KeyDown
                    when {
                        carried == id && e.key in setOf(Key.DirectionUp, Key.DirectionDown) -> {
                            val to = (i + if (e.key == Key.DirectionUp) -1 else 1).coerceIn(0, all.lastIndex)
                            if (down && to != i) onOrder((ids - id).toMutableList().apply { add(to, id) })
                            true
                        }
                        e.key == Key.DirectionRight -> true.also { if (down) carried = id }
                        carried == id && e.key == Key.DirectionLeft -> true.also { if (down) carried = null }
                        else -> false
                    }
                },
                chosen = on(id), end = if (carried == id) MOVES else "",
            )
        }
    }
}

/** Which channel the app begins with, whatever was on last. */
internal fun startChannel(tv: Tv) = tv.sheets.show("start-channel") {
    ChannelPicker(tv.settings.now[All.ThisTv.channel]) { c ->
        tv.sheets.close("start-channel")
        tv.settings.choose(All.ThisTv.channel, c.key)
        tv.notices.say("${c.title} is now the startup channel.", tallylamp.tv.kit.Notices.Kind.GOOD)
    }
}

internal fun nameOf(tv: Tv, channel: String): String = if (channel.isEmpty()) "Choose" else tv.hub.value?.lineup?.value?.get(channel)?.title ?: channel.substringAfterLast(':')

/** A name to type, in a sheet of its own, which stays until the server has the name: [onDone] sends it ([Sending]) and closes "name" when it was taken. */
internal fun typeName(tv: Tv, title: String, was: String, hint: String, onDone: (String, Sending) -> Unit) = tv.sheets.show("name") {
    var text by draft("name") { was }
    val sending = rememberSending(tv)
    fun done(it: String) = when {
        it.isBlank() -> sending.no = "Type a name first."
        it.trim() == was -> sending.no = "That is the current name."
        else -> onDone(it.trim(), sending)
    }
    SideSheet(title) {
        Entry(text, { text = it; sending.typed() }, {
            text = it
            done(it)
        }, Modifier.padding(vertical = look.space.s4).focusName("name/text", begins = true), hint, Icon.EDIT)
        ListRow("Save", { done(text) }, Modifier.focusName("name/save"), icon = Icon.CHECK)
        Sent(sending)
    }
}

/**
 * For a television that cuts off the edges. Four corners stand where the app's own begin; the arrows move them until all four are seen whole. It lies over everything, because the edge of the screen is
 * what it is about.
 */
@Composable
internal fun Margins() {
    val tv = LocalTv.current
    val s by tv.settings.state.collectAsState()
    val x = s[All.ThisTv.sides]
    val y = s[All.ThisTv.ends]
    val tones = look.tones
    fun side(by: Int) = tv.settings.choose(All.ThisTv.sides, (x + by).coerceIn(0, 8))
    fun end(by: Int) = tv.settings.choose(All.ThisTv.ends, (y + by).coerceIn(0, 8))
    Box(
        Modifier.fillMaxSize().background(tones.glass0).drawBehind {
            val left = size.width * x / 100
            val top = size.height * y / 100
            val arm = 36.dp.toPx()
            val pen = 3.dp.toPx()
            for (sx in listOf(1, -1)) for (sy in listOf(1, -1)) {
                val cx = if (sx > 0) left + pen / 2 else size.width - left - pen / 2
                val cy = if (sy > 0) top + pen / 2 else size.height - top - pen / 2
                drawLine(tones.focus, Offset(cx - sx * pen / 2, cy), Offset(cx + sx * arm, cy), pen)
                drawLine(tones.focus, Offset(cx, cy - sy * pen / 2), Offset(cx, cy + sy * arm), pen)
            }
        },
        Alignment.Center,
    ) {
        Pressable(
            { tv.sheets.close("margins") },
            Modifier.focusName("margins", begins = true).onPreviewKeyEvent { e ->
                val does = when (e.key) {
                    // An arrow draws the corners the way it points, seen from the corner at the top left.
                    Key.DirectionRight -> { { side(1) } }
                    Key.DirectionLeft -> { { side(-1) } }
                    Key.DirectionDown -> { { end(1) } }
                    Key.DirectionUp -> { { end(-1) } }
                    else -> return@onPreviewKeyEvent false
                }
                if (e.type == KeyEventType.KeyDown) does()
                true
            }.semantics { contentDescription = "Margins $x and $y" },
            ring = false,
        ) {
            Column(Modifier.widthIn(max = 420.dp), Arrangement.spacedBy(look.space.s12), Alignment.CenterHorizontally) {
                Words("Do you see all four corners?", style = look.type.title, align = TextAlign.Center, lines = 2)
                Words("If one is cut off, use Left and Right for the sides, and Up and Down for the top and bottom. Press OK when all four are visible.", color = tones.ink2, align = TextAlign.Center, lines = 5)
                Words("Sides $x%, top and bottom $y%", style = look.type.label)
            }
        }
    }
}
