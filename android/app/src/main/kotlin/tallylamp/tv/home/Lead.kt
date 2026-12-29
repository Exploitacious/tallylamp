package tallylamp.tv.home

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Board
import tallylamp.core.browse.Do
import tallylamp.core.browse.Entry
import tallylamp.core.browse.Menus
import tallylamp.core.browse.Settle
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Lead
import tallylamp.core.words.Say
import tallylamp.tv.cards.Facts
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.ReminderSet
import tallylamp.tv.cards.Scene
import tallylamp.tv.cards.StagePicture
import tallylamp.tv.cards.WideArt
import tallylamp.tv.cards.iconOf
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.leavesOut
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.IconButton
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.LampState
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.heldWhile
import tallylamp.tv.kit.toneOf
import tallylamp.tv.look.look

private val TALL = 278.dp
private val PICTURE = 352.dp

/**
 * The one thing to offer first, on a stage of its own: why, what, one line of facts, what it is about, and the button that says what will happen. At the right is its picture; while
 * something plays on this screen that has the place instead, because it goes on.
 */
@Composable
internal fun LeadStage(lead: Lead) {
    val space = look.space
    val tones = look.tones
    val hub = LocalHub.current
    val now = LocalNow.current
    val say = LocalSay.current
    val s by hub.onAir()
    val c = lead.card
    val line by hub.line.collectAsState()
    // A booking that is being recorded leads under its own name and with its own end: the broadcast's are not its.
    val rec = line?.takeIf { it.card?.key == c.key }?.recording?.takeIf { it.until > 0 }
    val on = if (rec != null) null else Settle.on(c.on, now)
    val live = Menus.isOn(c, now) && c.kind in setOf("channel", "event", "program")
    val playing = s.card != null && s.phase != Phase.IDLE
    val art = c.wide.isNotEmpty() && !playing
    val back = if (art) toneOf(c.tone) ?: tones.glass1 else if (playing) tones.glass1 else tones.bar(c.hue).wash
    Box(Modifier.fillMaxWidth().padding(start = space.gutterX - space.s24, end = space.gutterX, top = space.gutterY).height(TALL)) {
        val inset = 20.dp
        Box(
            Modifier.fillMaxSize().leavesOut(space.tubeLarge) { all ->
                if (!playing) null else Rect(Offset(all.width - (PICTURE + inset).toPx(), inset.toPx()), Size(PICTURE.toPx(), (PICTURE * 9 / 16).toPx()))
            }.clip(RoundedCornerShape(space.tubeLarge)).background(tones.glass1),
        ) {
            if (!art && !playing) Box(Modifier.fillMaxSize().background(back))
            if (art) WideArt(c) else if (!playing) Scene(c)
        }
        if (playing) Column(Modifier.align(Alignment.TopEnd).padding(inset).width(PICTURE)) {
            StagePicture(Modifier.size(PICTURE, PICTURE * 9 / 16), around = null)
            val card = s.passing ?: s.card!!
            // The picture itself says that it stands, and why: "Playing" under that would say the opposite.
            val stands = s.paused || s.trouble != null || s.waiting != null
            if (s.isLive || !stands) Row(Modifier.padding(top = space.s8), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                if (s.isLive) Lamp(LampState.ON, size = 9.dp)
                Words(if (s.isLive) card.title else "Playing", style = look.type.small, color = tones.ink2)
                Words(s.program?.t ?: if (s.isLive) "" else LocalTv.current.keeping.says.called(card), Modifier.weight(1f), look.type.small)
            }
        }
        // Beside the picture the words take what it leaves: with large ones the three buttons need all of it, and margins for a set that cuts its edges leave less.
        val beside = if (playing) Modifier.padding(end = PICTURE + inset).widthIn(max = 468.dp).fillMaxWidth() else Modifier.width(440.dp)
        Column(Modifier.fillMaxHeight().then(beside).padding(start = space.s24, end = space.s16), Arrangement.spacedBy(space.s8, Alignment.CenterVertically)) {
            Row(horizontalArrangement = Arrangement.spacedBy(space.s8), verticalAlignment = Alignment.CenterVertically) {
                if (live) Lamp(LampState.ON, size = 10.dp)
                Words(lead.reason, style = look.type.label, color = tones.ink2)
                if (!live && LocalTv.current.keeping.isTold(Menus.reminder(c))) ReminderSet()
            }
            val sides = if (c.kind == "event" && rec == null) Board.sides(c.title) else null
            if (sides != null) Column { Words(sides.first, style = look.type.display); Words(sides.second, style = look.type.display) }
            else Words(rec?.card?.title ?: if (c.kind == "channel") on?.title ?: c.title else say.called(c), style = look.type.display, lines = if (lead.plot.isEmpty()) 3 else 2)
            if (rec != null) Row(horizontalArrangement = Arrangement.spacedBy(space.s12)) {
                val of = if (rec.part.isNotEmpty()) "Part of ${rec.part}" else c.title.takeIf { it != rec.card.title }.orEmpty()
                if (of.isNotEmpty()) Words(of, Modifier.weight(1f, fill = false), look.type.label, tones.ink2)
                Words("Until ${say.on(rec.until, now)}", style = look.type.label, color = tones.ink2)
            } else if (c.kind == "channel") {
                if (on != null) Row(horizontalArrangement = Arrangement.spacedBy(space.s12)) {
                    Words(c.title, Modifier.weight(1f, fill = false), look.type.label, tones.ink2)
                    if (on.stop > now) Words(Say.left(on.stop - now), style = look.type.label, color = tones.ink2)
                }
            } else Facts(c)
            if (on != null && on.stop > on.start) Row(Modifier.width(300.dp), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                Words(say.clock(on.start), style = look.type.small, color = tones.ink2)
                Passed((now - on.start).toFloat() / (on.stop - on.start), tones.bar(c.hue).mark, Modifier.weight(1f))
                Words(say.clock(on.stop), style = look.type.small, color = tones.ink2)
            } else c.progress?.takeIf { it.dur > 0 }?.let { p -> Passed((p.pos / p.dur).toFloat(), tones.ink1, Modifier.width(300.dp)) }
            // What the program is about goes only under its own name.
            if (lead.plot.isNotEmpty() && (rec == null || rec.card.title == c.on?.title)) Words(lead.plot, color = tones.ink2, lines = if (sides != null) 1 else 2)
            else if (on != null && on.next.isNotEmpty()) Words("Then ${on.next}", color = tones.ink2)
            Doing(lead, live)
        }
    }
}

/** What the lead can do: what it is there for, one more thing, and the rest of it in the menu. */
@Composable
private fun Doing(lead: Lead, live: Boolean) {
    val acts = LocalActs.current
    val tv = LocalTv.current
    val hub = LocalHub.current
    val marked = LocalMarked.current
    val now = LocalNow.current
    val c = lead.card
    // Neither button turns into a cancel under the ring because another device has booked or asked to be reminded.
    var ringed by remember { mutableStateOf(false) }
    val (told, booked) = heldWhile(ringed, c.key, c.starts, tv.keeping.all != null, tv.keeping.acted) { tv.keeping.isTold(Menus.reminder(c)) to tv.keeping.booked(c) }
    val playing = hub.onAir().value.let { it.phase != Phase.IDLE && it.card?.key == (c.play?.key ?: c.key) }
    // The line of facts above says how long is left of whatever has a place. Said again on the button, it left "Start over" no room.
    val rest = lead.left.takeIf { c.progress == null }.orEmpty()
    val first = when {
        playing -> null
        c.kind == "event" && !live -> Menus.first(c, marked, now, told)
        else -> Entry(Do.PLAY, if (lead.action == "Resume" && rest.isNotEmpty()) "Resume, $rest" else lead.action)
    }
    val second = Menus.second(c, marked, now, acts.may, first?.does, told, booked)
    Row(Modifier.padding(top = look.space.s8).onFocusChanged { ringed = it.hasFocus }, Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically) {
        if (first == null) LocalHub.current.onAir().value.paused.let { paused -> Button(if (paused) "Resume" else "Full screen", tv::goOn, Modifier.focusName("lead", begins = true), Weight.PRIMARY, if (paused) Icon.PLAY else Icon.FULL, onHold = { acts.menu(c) }) }
        else Button(first.label, { acts.does(first, c) }, Modifier.focusName("lead", begins = true), Weight.PRIMARY, iconOf(first), onHold = { acts.menu(c) })
        // The name of a booking may be long: this one takes what the others leave.
        if (second != null) Button(second.label, { acts.does(second, c) }, Modifier.weight(1f, fill = false).focusName("lead/2"), icon = iconOf(second), onHold = { acts.menu(c) })
        IconButton(Icon.MORE, "More", { acts.menu(c) }, Modifier.focusName("lead/more"), named = false)
    }
}
