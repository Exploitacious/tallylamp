package tallylamp.tv.watch

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.pages.Page
import tallylamp.core.house.Failed
import tallylamp.core.tune.Phase
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.core.words.Say
import tallylamp.tv.recordings.here
import tallylamp.tv.box.BoxClock
import tallylamp.tv.frame.CORNER_WIDE
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.offTheCaptions
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.locks.LockedStop
import tallylamp.tv.look.look

// Why nothing plays, or why it stands still: always in words, never with a picture that has stopped for no reason anybody can see.

/** Somebody else has the line. The words are the server's, and so are the choices; one that ends another's picture takes two presses. Under it stands what plays without the line. */
@Composable
internal fun LineQuestion(s: TunerState, /** As Back does. */ close: () -> Unit) {
    val hub = LocalHub.current
    val tv = LocalTv.current
    val q = s.question ?: return
    val until = q.askingUntil
    var left by remember(until) { mutableStateOf(20) }
    LaunchedEffect(until) {
        while (until != null) {
            left = ((until - BoxClock.now) / 1000).toInt().coerceAtLeast(0)
            delay(250)
        }
    }
    val answers = q.conflict.options.map { o -> Answer(if (q.armed == o.id) o.confirm else o.label, o.note, o.primary) { hub.tuner.choose(o.id) } }
    QuestionSheet(
        q.conflict.here(tv.keeping.says, System.currentTimeMillis() / 1000).title, if (until != null) "Asking them now. They have ${Say.many(left, "second")} to answer." else q.conflict.body,
        // One answer alone would read as if there were nothing else to do.
        if (until != null) listOf(Answer("Cancel", onPress = close)) else if (answers.isEmpty()) listOf(Answer("Close", onPress = close)) else if (answers.size == 1) answers + Answer("Cancel", onPress = close) else answers,
        after = { if (until == null && q.conflict.free.isNotEmpty()) Free(q.conflict.free) },
    )
}

/** What plays right now without taking anything from anybody. All of one size: a picture of what it is, and its name under it. */
@Composable
private fun Free(cards: List<Card>) {
    val hub = LocalHub.current
    val line = with(LocalDensity.current) { look.type.label.lineHeight.toDp() }
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
        Words("Available without interrupting anyone", style = look.type.small, color = look.tones.ink2)
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
            for (c in cards.take(3)) Pressable({ hub.tuner.play(c) }, Modifier.focusName("free/${c.key}"), says = tallylamp.tv.cards.nameOf(c, LocalTv.current.keeping.says)) {
                Column(Modifier.background(look.tones.glass2, RoundedCornerShape(look.space.control)).width(128.dp).padding(look.space.s8), Arrangement.spacedBy(look.space.s4)) {
                    Box(Modifier.height(THUMB), Alignment.CenterStart) {
                        when {
                            c.kind == "channel" -> Plate(c.title, c.logo, c.plate, c.hue, THUMB * 16 / 10)
                            c.poster.isNotEmpty() -> Poster(c, THUMB * 2 / 3)
                            else -> Drawing(Icon.MOVIES, size = 24.dp, color = look.tones.ink2)
                        }
                    }
                    // Two episodes of one show would be two buttons with the same words.
                    Column(Modifier.height(line + line)) {
                        Words(c.title, style = look.type.label, lines = if (c.kind == "episode" || Say.byChannel(c)) 1 else 2)
                        if (c.kind == "episode" || Say.byChannel(c)) Words(if (c.kind == "episode") Say.part(c) else LocalTv.current.keeping.says.under(c, LocalNow.current), style = look.type.small, color = look.tones.ink2)
                    }
                }
            }
        }
    }
}

private val THUMB = 42.dp

/**
 * It does not play: the last picture dims, one sentence, and at most two buttons. When somebody took the line, those are to watch along and to take it back. A channel that does not come is one among others, so
 * the arrows go on from it, and what they do stands under the button.
 */
@Composable
internal fun TroubleOf(s: TunerState, /** As Back does. */ close: () -> Unit) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val t = s.trouble ?: return
    if (t.code == Failed.LOCKED) return LockedStop(s)
    // Another movie under this name, which only an adult can play: asked again, the same answer comes.
    val final = t.code == "may_be_another"
    val first = t.options.map { o -> Answer(if (t.armed == o.id) o.confirm else o.label) { hub.tuner.choose(o.id) } }
        .ifEmpty { if (final) listOf(Answer("Close", onPress = close)) else listOfNotNull(t.resume?.let { Answer(if (t.code == "stopped" || t.code == "busy") "Resume" else "Try again", icon = Icon.REFRESH) { hub.tuner.resume() } }) }
    // A reminder's card stands in the lower right corner meanwhile, and neither may lie over the other: this one moves into what is left beside it.
    val beside = if (tv.reminders.card != null) look.space.gutterX + CORNER_WIDE else 0.dp
    Box(Modifier.fillMaxSize().background(look.tones.veil).padding(end = beside), Alignment.Center) {
        // On glass, because the picture under it may be a bright one.
        Box(Modifier.background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(look.space.s24)) {
            val channel = t.resume?.kind.let { it == "channel" || it == "event" }
            val hint = when {
                !channel || first.size > 1 -> ""
                t.again -> "Trying again automatically. Up and Down change channels."
                else -> "Up and Down change channels."
            }
            Trouble(t.say, (if (final || channel && first.isNotEmpty()) first else first + Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) }).take(2), title = t.resume?.let(tv.keeping.says::called).orEmpty(), hint = hint)
        }
    }
}

/** The app came up with nothing on, somebody stopped it, or the sleep timer did. */
@Composable
internal fun NothingOn(s: TunerState) = Box(Modifier.fillMaxSize().background(look.tones.glass0), Alignment.Center) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val slept = tv.watch.slept
    val left = s.left
    if (s.phase != Phase.IDLE) return@Box
    if (slept == null && left != null) return@Box GoOnWith(s, left)
    when {
        slept != null -> Empty("Sleep timer stopped ${tv.keeping.says.called(slept)}", "Nothing is streaming on this TV.", icon = Icon.MOON, answer = Answer("Resume", icon = Icon.PLAY) { hub.tuner.play(slept) })
        else -> {
            // What somebody most likely wants is what they had, one press away. The arrows and the list lead to every other channel from here as from any picture.
            val last = tv.watch.lastOn()
            if (last == null) Empty("Nothing playing", "Choose a channel in the guide.", icon = Icon.TV, answer = Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
            else Empty("Nothing playing", "Press Up or Down for other channels, or see all of them in the guide.", icon = Icon.TV, answer = Answer("Watch ${last.title}", icon = Icon.PLAY) { tv.watch.again() })
        }
    }
}

/** While nothing else lies over the picture and it does not move, this says why, small, where the banner would begin. */
@Composable
internal fun BoxScope.Mark(s: TunerState) {
    val behind = s.place.live != null && s.place.live?.ends == 0L && !s.place.newest && s.place.behind >= 1
    val say = s.waiting ?: if (s.paused && s.tuning == null) if (behind) "Paused, ${Say.place(s.place.behind)} behind live" else "Paused" else return
    val tones = look.tones
    Row(
        // Solid: it is the one thing that says why nothing moves, also over a bright picture.
        Modifier.align(Alignment.BottomStart).padding(horizontal = look.space.gutterX, vertical = look.space.gutterY).offTheCaptions().background(tones.over.copy(alpha = 1f), RoundedCornerShape(look.space.control)).padding(horizontal = look.space.s12, vertical = look.space.s8),
        Arrangement.spacedBy(look.space.s8), Alignment.CenterVertically,
    ) {
        if (s.waiting == null) Drawing(Icon.PAUSE, size = 14.dp, color = tones.overInk)
        Words(say, style = look.type.label, color = tones.overInk)
    }
}

/** A channel that is only heard: its name and what is on, on the glass, because there is no picture to look at. */
@Composable
internal fun OnlySound(s: TunerState, card: Card, /** Nothing lies over it that says the same. */ alone: Boolean) = Box(Modifier.fillMaxSize().background(look.tones.glass0), Alignment.Center) {
    Column(Modifier.widthIn(max = 620.dp).padding(bottom = if (alone) 0.dp else 120.dp), Arrangement.spacedBy(look.space.s16), Alignment.CenterHorizontally) {
        Plate(card.title, card.logo, card.plate, card.hue, 240.dp)
        if (!alone) return@Column
        Words(LocalTv.current.keeping.says.called(card), style = look.type.title)
        val said = saidOf(s, card)
        if (said.title.isNotEmpty()) Words(said.title, color = look.tones.ink2)
        if (said.to > LocalNow.current) Words(Say.left((said.to - LocalNow.current).toDouble()), style = look.type.small, color = look.tones.ink2)
    }
}
