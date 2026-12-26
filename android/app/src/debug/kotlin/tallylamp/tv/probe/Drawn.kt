package tallylamp.tv.probe

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private val ink = Color(0xFFF2EFE9)
private val soft = Color(0xFFAAB4B1)
private val cell = Color(0xE6242D2D)
private val lit = Color(0xFFE9E2D4)
private val dark = Color(0xFF151B1B)
private val words = listOf("Harbor", "Lantern", "Meadow", "Postcard", "Orchard", "Signal", "Winter", "Compass", "Ferry", "Notebook", "Atlas", "Quarry")

/** Programs nobody has made, of 15 minutes to two hours, the same ones every time. In quarters of an hour from midnight. */
private class Lane(row: Int) {
    val starts: IntArray
    val names: List<String>

    init {
        var seed = row * 2654435761L + 12345
        fun next(n: Int): Int {
            seed = (seed * 6364136223846793005L + 1442695040888963407L)
            return ((seed ushr 33) % n).toInt()
        }
        val s = ArrayList<Int>()
        val t = ArrayList<String>()
        var at = 0
        while (at < 24 * 4 * 2) {
            s += at
            t += "${words[next(words.size)]} ${words[next(words.size)]}"
            at += intArrayOf(1, 2, 2, 2, 4, 4, 6, 8)[next(8)]
        }
        starts = s.toIntArray()
        names = t
    }
}

/** The guide as the app will draw it: one thing that has the focus, a cursor of its own, and only the cells one can see. */
@Composable
fun DrawnGuide(rows: Int) {
    val measurer = rememberTextMeasurer(512)
    val lanes = remember { HashMap<Int, Lane>() }
    val texts = remember { HashMap<Long, TextLayoutResult>() }
    var row by remember { mutableIntStateOf(rows / 2) }
    var quarter by remember { mutableIntStateOf(40) }
    val top = remember { Animatable(rows / 2f - 3) }
    val left = remember { Animatable(38f) }
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }
    LaunchedEffect(row) { top.animateTo((row - 3f).coerceIn(0f, rows - 8f), tween(120)) }
    LaunchedEffect(quarter) { left.animateTo((quarter - 2f).coerceAtLeast(0f), tween(120)) }

    fun lane(i: Int) = lanes.getOrPut(i) { if (lanes.size > 200) lanes.clear(); Lane(i) }
    Canvas(
        Modifier.fillMaxSize().padding(top = 150.dp).focusRequester(focus).onKeyEvent {
            if (it.type != KeyEventType.KeyDown) return@onKeyEvent false
            val l = lane(row)
            val at = l.starts.indexOfLast { s -> s <= quarter }
            when (it.key.keyCode shr 32) {
                20L -> row = (row + 1).coerceAtMost(rows - 1)
                19L -> row = (row - 1).coerceAtLeast(0)
                22L -> quarter = l.starts.getOrElse(at + 1) { quarter }
                21L -> quarter = if (at > 0) l.starts[at - 1] else 0
                else -> return@onKeyEvent false
            }
            true
        }.focusable(),
    ) {
        // Read here and nowhere above, so that a scroll draws anew and composes nothing.
        val y0 = top.value
        val x0 = left.value
        val height = 56.dp.toPx()
        val gap = 2.dp.toPx()
        val names = 170.dp.toPx()
        val each = (size.width - names) / 16
        fun text(key: Long, s: String, width: Float, style: TextStyle): TextLayoutResult = texts.getOrPut(key) {
            if (texts.size > 600) texts.clear()
            measurer.measure(s, style, TextOverflow.Ellipsis, false, 1, Constraints(maxWidth = width.toInt().coerceAtLeast(1)))
        }
        var i = y0.toInt()
        while (i < rows && (i - y0) * height < size.height) {
            val y = (i - y0) * height
            val l = lane(i)
            drawRoundRect(cell, Offset(0f, y), Size(names - gap, height - gap), CornerRadius(6.dp.toPx()))
            drawText(text(i.toLong() shl 20, "${i + 1}  Channel ${words[i % 12]}", names - 24.dp.toPx(), channelStyle), ink, Offset(12.dp.toPx(), y + 18.dp.toPx()))
            clipRect(names, 0f, size.width, size.height) {
                var p = l.starts.indexOfLast { it <= x0 }.coerceAtLeast(0)
                while (p < l.starts.size && l.starts[p] < x0 + 16) {
                    val from = names + (l.starts[p] - x0) * each
                    val to = names + ((l.starts.getOrElse(p + 1) { 192 }) - x0) * each
                    val on = i == row && quarter >= l.starts[p] && quarter < l.starts.getOrElse(p + 1) { 192 }
                    drawRoundRect(if (on) lit else cell, Offset(from, y), Size(to - from - gap, height - gap), CornerRadius(6.dp.toPx()))
                    val x = maxOf(from, names) + 10.dp.toPx()
                    val room = to - from - 20.dp.toPx()
                    if (to - x > 24.dp.toPx() && room > 0) {
                        clipRect(names, y, to - 8.dp.toPx(), y + height) {
                            drawText(text((i.toLong() shl 20) + p + 1, l.names[p], room, nameStyle), if (on) dark else ink, Offset(x, y + 8.dp.toPx()))
                            drawText(text((i.toLong() shl 20) + p + 1001, time(l.starts[p]), room, timeStyle), if (on) dark else soft, Offset(x, y + 30.dp.toPx()))
                        }
                    }
                    p++
                }
            }
            i++
        }
    }
}

private val channelStyle = TextStyle(fontSize = 13.sp)
private val nameStyle = TextStyle(fontSize = 14.sp)
private val timeStyle = TextStyle(fontSize = 11.sp)
private fun time(q: Int) = "%02d:%02d".format(q / 4 % 24, q % 4 * 15)

/** Shelves of cards, as Home will have them: what Compose does when a key is held. */
@Composable
fun Shelves() {
    val first = remember { FocusRequester() }
    LaunchedEffect(Unit) { first.requestFocus() }
    LazyColumn(Modifier.fillMaxSize().background(Color(0xCC101616)).padding(start = 48.dp, top = 24.dp), verticalArrangement = Arrangement.spacedBy(20.dp)) {
        items((0 until 14).toList(), key = { it }) { shelf ->
            Column {
                BasicText("Shelf ${words[shelf % 12]}", style = TextStyle(ink, 18.sp), modifier = Modifier.padding(bottom = 8.dp))
                LazyRow(Modifier.focusRestorer(), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    items((0 until 40).toList(), key = { it }) { n -> Tile(shelf, n, if (shelf == 0 && n == 0) Modifier.focusRequester(first) else Modifier) }
                }
            }
        }
    }
}

@Composable
private fun Tile(shelf: Int, n: Int, modifier: Modifier) {
    var on by remember { mutableStateOf(false) }
    val shape = RoundedCornerShape(8.dp)
    Column(modifier.graphicsLayer { val s = if (on) 1.06f else 1f; scaleX = s; scaleY = s }.onFocusChanged { on = it.isFocused }.focusable()) {
        Box(
            Modifier.size(172.dp, 97.dp).background(Color.hsv((shelf * 47 + n * 29) % 360f, .35f, .55f), shape)
                .border(if (on) 3.dp else 0.dp, if (on) lit else Color.Transparent, shape),
        )
        BasicText("${words[n % 12]} ${words[(n + shelf) % 12]}", style = TextStyle(ink, 13.sp), maxLines = 1, modifier = Modifier.height(24.dp).padding(top = 6.dp))
    }
}
