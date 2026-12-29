package tallylamp.tv.kit

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.tune.Tuning
import tallylamp.tv.look.look

/** Seven bars, in the colors of a test card, that fill one after the other while somebody waits. */
@Composable
fun SevenBars(filled: Int, modifier: Modifier = Modifier, width: Dp = 8.dp, height: Dp = 14.dp) {
    val bars = look.tones.allBars
    Row(modifier, Arrangement.spacedBy(2.dp)) {
        bars.forEachIndexed { i, bar -> Box(Modifier.size(width, height).background(if (i < filled) bar.mark else look.tones.track)) }
    }
}

/**
 * How many of the bars are full. The provider is waited for from the moment it is asked, and they are full when that has taken half as long again as it usually does here, 4 s at the
 * least; as soon as something comes in all of them are.
 */
fun barsFilled(stage: String, waited: Long, usual: Long): Int = when (stage) {
    "bytes", "picture" -> 7
    "opening" -> (waited / (maxOf(4000L, usual * 3 / 2) / 7)).toInt().coerceIn(0, 7)
    else -> 0
}

/** The same as time goes on. [clock] is TuneClock.now. */
@Composable
fun rememberBars(tuning: Tuning, clock: () -> Long): Int {
    var asked by remember(tuning.since) { mutableLongStateOf(0L) }
    var filled by remember(tuning.since) { mutableIntStateOf(0) }
    LaunchedEffect(tuning.stage, tuning.since, tuning.usual) {
        if (tuning.stage == "opening" && asked == 0L) asked = clock()
        while (true) {
            filled = barsFilled(tuning.stage, clock() - asked, tuning.usual)
            if (tuning.stage != "opening" || filled == 7) break
            delay(120)
        }
    }
    return filled
}

/**
 * The one loud moment: a test card with the name of what is being opened. Its parts are the real steps of the server, so it is never a spinner: the grid draws while it opens, the
 * bars fill while the provider thinks, and the circle closes when the first bytes are here. For something opened from a page, or a change that takes longer than 3 s.
 */
@Composable
fun TuningCard(name: String, tuning: Tuning, clock: () -> Long, modifier: Modifier = Modifier, sub: String = "") {
    val tones = look.tones
    val opened = tuning.stage != "line"
    val came = tuning.stage == "bytes" || tuning.stage == "picture"
    val slow = if (look.move.still) 0 else 700
    val grid by animateFloatAsState(if (opened) 1f else 0f, tween(slow), label = "grid")
    val circle by animateFloatAsState(if (came) 1f else 0f, tween(slow / 2), label = "circle")
    val filled = rememberBars(tuning, clock)
    BoxWithConstraints(modifier.fillMaxSize().background(androidx.compose.ui.graphics.Color.Black), Alignment.Center) {
        val high = minOf(maxHeight * 0.86f, maxWidth * 0.62f)
        Box(Modifier.size(high * 4 / 3, high).background(tones.cardField), Alignment.Center) {
            Canvas(Modifier.fillMaxSize()) {
                val step = size.height / 12
                val pen = 1.dp.toPx()
                val center = Offset(size.width / 2, size.height / 2)
                for (c in -8..8) {
                    val x = center.x + c * step
                    if (x in 0f..size.width) drawLine(tones.cardWire, Offset(x, center.y - size.height / 2 * grid), Offset(x, center.y + size.height / 2 * grid), pen)
                }
                for (r in -6..6) {
                    val y = center.y + r * step
                    drawLine(tones.cardWire, Offset(center.x - size.width / 2 * grid, y), Offset(center.x + size.width / 2 * grid, y), pen)
                }
                val mark = step * 0.9f
                for (x in listOf(0f, size.width)) for (y in listOf(0f, size.height)) {
                    val sx = if (x == 0f) 1 else -1
                    val sy = if (y == 0f) 1 else -1
                    drawLine(tones.overInk, Offset(x + sx * step / 3, y + sy * step / 3), Offset(x + sx * (step / 3 + mark), y + sy * step / 3), pen * 2)
                    drawLine(tones.overInk, Offset(x + sx * step / 3, y + sy * step / 3), Offset(x + sx * step / 3, y + sy * (step / 3 + mark)), pen * 2)
                }
                val r = size.height * 0.4f
                drawCircle(tones.cardDisc, r, center)
                drawCircle(tones.cardWire, r, center, style = Stroke(pen * 2))
                val box = Size(r * 2, r * 2)
                drawArc(tones.overInk, -90f, 360f * circle, false, Offset(center.x - r, center.y - r), box, style = Stroke(pen * 3))
            }
            Column(Modifier.width(high * 0.62f), Arrangement.spacedBy(look.space.s8), Alignment.CenterHorizontally) {
                Lamp(if (came) LampState.ON else if (opened) LampState.ASKING else LampState.FREE, size = 14.dp)
                Words(name, style = if (name.length > 22) look.type.title else look.type.display, color = tones.overInk, lines = 2, align = TextAlign.Center)
                if (sub.isNotEmpty()) Words(sub, style = look.type.body, color = tones.overInk2, align = TextAlign.Center)
                SevenBars(filled, width = high * 0.055f, height = high * 0.05f)
                Box(Modifier.heightIn(min = 20.dp)) { Words(tuning.say, style = look.type.small, color = tones.overInk2, lines = 2, align = TextAlign.Center) } // a whole sentence of the server, which the disc is too narrow for in one
            }
        }
    }
}
