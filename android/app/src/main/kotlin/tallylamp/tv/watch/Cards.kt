package tallylamp.tv.watch

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.tv.frame.LocalNow
import tallylamp.core.house.Good
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.After
import tallylamp.core.watch.answersOf
import tallylamp.core.wire.Card
import tallylamp.core.wire.Prompt
import tallylamp.core.words.Say
import tallylamp.tv.frame.CornerCard
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.Ring
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Wide
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Runs down to the moment at which the house stops waiting: how much is left, from 1 to 0, and in seconds. */
@Composable
private fun rememberLeft(p: Prompt): Pair<Float, Int> {
    val desk = LocalTv.current.watch
    val total = remember(p.id) { (p.deadline - desk.houseNow).coerceAtLeast(1.0) }
    var left by remember(p.id) { mutableFloatStateOf(1f) }
    LaunchedEffect(p.id) {
        while (true) {
            left = ((p.deadline - desk.houseNow) / total).toFloat()
            delay(200)
        }
    }
    return left to (left * total).toInt().coerceAtLeast(0)
}

/**
 * What the house asks this screen: another person wants the line, or a recording is due. How somebody gets to it is CornerDesk's; what stands first in it is to leave everything as it is, so a press that was
 * meant for something else gives nothing away.
 */
@Composable
internal fun PromptCard(p: Prompt) {
    val tv = LocalTv.current
    val desk = tv.watch
    val (left, seconds) = rememberLeft(p)
    val answers = answersOf(p)
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Words(p.title, style = look.type.label, lines = 3)
                if (p.body.isNotEmpty()) Words(p.body, style = look.type.small, color = look.tones.ink2, lines = 2)
            }
            Ring(left, seconds)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
            // Until somebody has gone to it nothing in it looks as if OK would press it.
            answers.forEachIndexed { i, o -> Button(o.label, { desk.answers(o.id) }, Modifier.focusName("prompt/$i", begins = i == 0), if (tv.corner.entered && i == 0) Weight.PRIMARY else Weight.PLAIN) }
        }
        answers.firstOrNull { it.note.isNotEmpty() }?.let { Words("${it.label}: ${it.note}", style = look.type.small, color = look.tones.ink2) }
        Words(if (tv.corner.entered) "Back leaves it for now." else if (p.default == answers.firstOrNull()?.id) "${tv.corner.way} Otherwise nothing changes." else tv.corner.way, style = look.type.small, color = look.tones.ink2)
    }
}

/** Nobody has touched anything for hours. Any key says that somebody is there, and does nothing else. */
@Composable
internal fun StillThere(p: Prompt) {
    val desk = LocalTv.current.watch
    val (left, seconds) = rememberLeft(p)
    TakesKeys(Place.PANEL, Layer.SHEET + 1) { run ->
        if (run.repeat == 0) p.options.firstOrNull()?.let { desk.answers(it.id) }
        true
    }
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Row(Modifier.background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(look.space.s24), Arrangement.spacedBy(look.space.s24), Alignment.CenterVertically) {
            Column(Modifier.widthIn(max = 400.dp), Arrangement.spacedBy(look.space.s8)) {
                Words(p.title, style = look.type.title, lines = 2)
                Words("Press any button to keep watching.", color = look.tones.ink2, lines = 2)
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
    CornerCard(Modifier.align(Alignment.BottomEnd).padding(horizontal = look.space.gutterX, vertical = look.space.gutterY)) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16), verticalAlignment = Alignment.CenterVertically) {
            Column {
                Words("Sleep timer ending soon", style = look.type.label)
                Words("Press OK to add 30 minutes.", style = look.type.small, color = look.tones.ink2, lines = 2)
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
    CornerCard(Modifier.align(Alignment.BottomEnd).padding(horizontal = look.space.gutterX, vertical = look.space.gutterY)) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16), verticalAlignment = Alignment.CenterVertically) {
            Hidden(offer.next, 128.dp)
            Column(Modifier.width(196.dp), Arrangement.spacedBy(look.space.s4)) {
                Words("Next", style = look.type.small, color = look.tones.ink2)
                Words(tv.keeping.says.beside(offer.next, LocalNow.current), style = look.type.label, lines = 2)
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
    // Only a movie and an episode have others like them; a recording is no title of the server's.
    val like = over.next == null && s.session?.kind.let { it == "film" || it == "episode" }
    val read = rememberRead(show, like) { if (like) hub.client.title(show) else null }
    val more = read.value?.more.orEmpty().flatMap { r -> r.cards }.distinctBy { c -> c.key }.take(6)
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Column(Modifier.widthIn(max = 860.dp), Arrangement.spacedBy(look.space.s16), Alignment.CenterHorizontally) {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Words(card.title, style = look.type.title, color = look.tones.overInk)
                partOf(tv, card).let { if (it.isNotEmpty()) Words(it, color = look.tones.overInk2) }
                if (over.note.isNotEmpty()) Words(over.note, Modifier.padding(top = look.space.s8), color = look.tones.overInk2, lines = 2)
            }
            if (over.next != null) Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16), verticalAlignment = Alignment.CenterVertically) {
                Hidden(over.next!!, 176.dp)
                Column(verticalArrangement = Arrangement.spacedBy(look.space.s4)) {
                    Words("Next", style = look.type.small, color = look.tones.overInk2)
                    Words(tv.keeping.says.beside(over.next!!, LocalNow.current), Modifier.widthIn(max = 280.dp), look.type.head, look.tones.overInk, lines = 2)
                    if (over.counts) Words("Starts in ${Say.many((tallylamp.core.watch.COUNTS * (1 - desk.counted)).toInt() + 1, "second")}", style = look.type.small, color = look.tones.overInk2)
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
                if (over.next != null) Button("Play next", { hub.tuner.next(taken = true) }, Modifier.focusName("end/next", begins = true), Weight.PRIMARY, Icon.PLAY)
                Button("Watch again", { hub.tuner.resume() }, Modifier.focusName("end/again", begins = over.next == null), if (over.next == null) Weight.PRIMARY else Weight.PLAIN, Icon.RESTART)
                if (s.session?.kind == "episode") Button("Episodes", { tv.open(Page.Title(show)) }, icon = Icon.SHOWS)
                Button("Back to live TV", { desk.toTv() }, icon = Icon.TV)
            }
            if (like && read.value == null) read.no.let { no ->
                if (no == null) Waiting("Loading more like this") else Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12), verticalAlignment = Alignment.CenterVertically) {
                    Words("More like this didn't load. ${no.say}", Modifier.widthIn(max = 560.dp), color = look.tones.overInk2, lines = 2)
                    Button("Try again", read.again, Modifier.focusName("end/more"), icon = Icon.REFRESH)
                }
            }
            if (more.isNotEmpty()) Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
                Words("More like this", style = look.type.head, color = look.tones.overInk)
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16)) {
                    more.forEach { c -> Pressable({ tv.open(Page.Title(c.key)) }, Modifier.focusName("end/${c.key}"), radius = look.space.tube, lift = true, says = c.title) { Poster(c, 96.dp) } }
                }
            }
        }
    }
}
