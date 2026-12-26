package tallylamp.tv.watch

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.house.Good
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.After
import tallylamp.core.watch.answersOf
import tallylamp.core.watch.isStill
import tallylamp.core.wire.Card
import tallylamp.core.wire.Prompt
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Wide
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** What lies in the corner over everything: glass of its own, so that it is read over a bright picture. */
@Composable
private fun CornerCard(modifier: Modifier = Modifier, content: @Composable () -> Unit) = Box(
    modifier.padding(horizontal = look.space.gutterX, vertical = look.space.gutterY).widthIn(max = 380.dp).background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(look.space.s16),
) { content() }

/** What is left of the time, as a ring that runs down. The number in it says how many seconds. */
@Composable
private fun Ring(left: Float, seconds: Int) {
    val tones = look.tones
    Box(Modifier.size(40.dp), Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val pen = 3.dp.toPx()
            val box = Size(size.width - pen, size.height - pen)
            drawArc(tones.track, 0f, 360f, false, Offset(pen / 2, pen / 2), box, style = Stroke(pen))
            drawArc(tones.ink1, -90f, -360f * left.coerceIn(0f, 1f), false, Offset(pen / 2, pen / 2), box, style = Stroke(pen))
        }
        Words("$seconds", style = look.type.label)
    }
}

/**
 * What the house asks this screen, on every page: another person wants the line, a recording is due, nobody has pressed a key for hours. It lies in the corner and never takes the focus by itself:
 * over the picture OK or Down goes to it, and what stands first there is to leave everything as it is. So a press that was meant for something else gives nothing away. On a page it is reached with
 * the arrows like everything else.
 */
@Composable
fun BoxScope.HouseAsks(prompt: Prompt?) {
    val tv = LocalTv.current
    val desk = tv.watch
    val p = prompt ?: return
    val total = remember(p.id) { (p.deadline - desk.houseNow).coerceAtLeast(1.0) }
    var left by remember(p.id) { mutableFloatStateOf(1f) }
    LaunchedEffect(p.id) {
        while (true) {
            left = ((p.deadline - desk.houseNow) / total).toFloat()
            delay(200)
        }
    }
    val seconds = (left * total).toInt().coerceAtLeast(0)
    if (isStill(p)) return StillThere(p, left, seconds)
    val full = tv.pages.top == Page.Watching
    val entered = full && desk.entered
    if (entered) {
        TakesKeys(null, Layer.SHEET + 1) { false }
        BackHandler { desk.leavesQuestion() }
    }
    // Beside a sheet at the right, and not under it.
    CornerCard(Modifier.align(Alignment.BottomEnd).padding(end = if (tv.sheets.any) look.space.sheetWidth else 0.dp)) {
        val body = @Composable {
            Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Words(p.title, style = look.type.label, lines = 3)
                        if (p.body.isNotEmpty()) Words(p.body, style = look.type.small, color = look.tones.ink2, lines = 2)
                    }
                    Ring(left, seconds)
                }
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
                    answersOf(p).forEachIndexed { i, o ->
                        // Until somebody has gone to it nothing in it looks as if OK would press it.
                        Button(o.label, { desk.answers(o.id) }, Modifier.focusName("prompt/$i", begins = i == 0), if (entered && i == 0) Weight.PRIMARY else Weight.PLAIN)
                    }
                }
                answersOf(p).firstOrNull { it.note.isNotEmpty() }?.let { Words("${it.label}: ${it.note}", style = look.type.small, color = look.tones.ink2) }
                if (full) Words(if (entered) "Left and Right to choose, Back to leave it" else if (p.default == answersOf(p).first().id) "Down to answer. Otherwise nothing changes." else "Down to answer.", style = look.type.small, color = look.tones.ink2)
            }
        }
        if (full) FocusArea(active = entered, closed = entered) { body() } else body()
    }
}

/** Nobody has touched anything for hours. Any key says that somebody is there, and does nothing else. */
@Composable
private fun BoxScope.StillThere(p: Prompt, left: Float, seconds: Int) {
    val desk = LocalTv.current.watch
    TakesKeys(Place.PANEL, Layer.SHEET + 1) { run ->
        if (run.repeat == 0) desk.answers(p.options.first().id)
        true
    }
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Row(Modifier.background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(look.space.s24), Arrangement.spacedBy(look.space.s24), Alignment.CenterVertically) {
            Column(Modifier.widthIn(max = 400.dp), Arrangement.spacedBy(look.space.s8)) {
                Words(p.title, style = look.type.title, lines = 2)
                Words("Press any key to go on.", color = look.tones.ink2)
            }
            Ring(left, seconds)
        }
    }
}

/** The last minute of the sleep timer. OK gives half an hour more; every other key does what it always does. */
@Composable
internal fun BoxScope.Dozes() {
    val desk = LocalTv.current.watch
    val it = desk.dozes ?: return
    CornerCard(Modifier.align(Alignment.BottomEnd)) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16), verticalAlignment = Alignment.CenterVertically) {
            Column {
                Words("It stops in a moment", style = look.type.label)
                Words("The sleep timer is nearly over. OK for 30 minutes more.", style = look.type.small, color = look.tones.ink2, lines = 2)
            }
            Ring((it.left / tallylamp.core.watch.SLEEP_WARNS).toFloat(), it.left.toInt())
        }
    }
}

/** In the credits: what comes next, as a small card. OK begins it, Back sends the card away. */
@Composable
internal fun BoxScope.NextUp(offer: After.Offer) {
    val tv = LocalTv.current
    val desk = tv.watch
    CornerCard(Modifier.align(Alignment.BottomEnd)) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16), verticalAlignment = Alignment.CenterVertically) {
            Hidden(offer.next, 128.dp)
            Column(Modifier.width(196.dp), Arrangement.spacedBy(look.space.s4)) {
                Words("Next", style = look.type.small, color = look.tones.ink2)
                Words(offer.next.sub.ifEmpty { offer.next.title }, style = look.type.label, lines = 2)
                if (offer.note.isNotEmpty()) Words(offer.note, style = look.type.small, color = look.tones.ink2, lines = 3)
                Box(Modifier.padding(top = look.space.s4).has(true, "Play now")) { CountButton(if (offer.counts) desk.counted else 0f) }
            }
        }
    }
}

/** "Play now", which fills while the time runs down. */
@Composable
private fun CountButton(part: Float) {
    val tones = look.tones
    val shape = RoundedCornerShape(look.space.control)
    Box(Modifier.background(tones.focus, shape)) {
        if (part > 0) Canvas(Modifier.matchParentSize()) {
            drawRoundRect(tones.glass4.copy(alpha = 0.35f), size = Size(size.width * part.coerceAtMost(1f), size.height), cornerRadius = androidx.compose.ui.geometry.CornerRadius(7.dp.toPx()))
        }
        Words("Play now", Modifier.padding(horizontal = look.space.s16, vertical = look.space.s8), look.type.label, tones.onFocus)
    }
}

/** The still of an episode nobody has seen can give something away: who does not want that sees the show's poster instead. */
@Composable
private fun Hidden(card: Card, width: androidx.compose.ui.unit.Dp) {
    val stills by LocalTv.current.settings.state.let { androidx.compose.runtime.produceState(it.value[All.Titles.stills], it) { it.collect { s -> value = s[All.Titles.stills] } } }
    Wide(if (stills) card else card.copy(wide = ""), width)
}

/** It is over: the last picture dims, and what somebody may want now stands in the middle of it, the likeliest in focus. */
@Composable
internal fun TheEnd(s: TunerState, over: After.Over) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.watch
    val card = s.card ?: return
    val show = card.key.substringBefore('/')
    val more by produceState(emptyList<Card>(), show) { if (over.next == null) (hub.client.title(show) as? Good)?.let { value = it.value.more.flatMap { r -> r.cards }.distinctBy { c -> c.key }.take(6) } }
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Column(Modifier.widthIn(max = 860.dp), Arrangement.spacedBy(look.space.s16), Alignment.CenterHorizontally) {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Words(card.title, style = look.type.title, color = look.tones.overInk)
                if (card.sub.isNotEmpty()) Words(card.sub, color = look.tones.overInk2)
                if (over.note.isNotEmpty()) Words(over.note, Modifier.padding(top = look.space.s8), color = look.tones.overInk2, lines = 2)
            }
            if (over.next != null) Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16), verticalAlignment = Alignment.CenterVertically) {
                Hidden(over.next!!, 176.dp)
                Column(verticalArrangement = Arrangement.spacedBy(look.space.s4)) {
                    Words("Next", style = look.type.small, color = look.tones.overInk2)
                    Words(over.next!!.sub.ifEmpty { over.next!!.title }, Modifier.widthIn(max = 280.dp), look.type.head, look.tones.overInk, lines = 2)
                    if (over.counts) Words("Begins in ${(tallylamp.core.watch.COUNTS * (1 - desk.counted)).toInt() + 1} s", style = look.type.small, color = look.tones.overInk2)
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
                if (over.next != null) Button("Play it", { hub.tuner.next(taken = true) }, Modifier.focusName("end/next", begins = true), Weight.PRIMARY, Icon.PLAY)
                Button("Watch again", { hub.tuner.resume() }, Modifier.focusName("end/again", begins = over.next == null), if (over.next == null) Weight.PRIMARY else Weight.PLAIN, Icon.RESTART)
                if (s.session?.kind == "episode") Button("Episodes", { tv.open(Page.Title(show)) }, icon = Icon.SHOWS)
                Button("Back to TV", { desk.toTv() }, icon = Icon.TV)
            }
            if (more.isNotEmpty()) Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
                Words("More like it", style = look.type.head, color = look.tones.overInk)
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16)) {
                    more.forEach { c -> Pressable({ tv.open(Page.Title(c.key)) }, Modifier.focusName("end/${c.key}"), radius = look.space.tube, lift = true, says = c.title) { Poster(c, 96.dp) } }
                }
            }
        }
    }
}
