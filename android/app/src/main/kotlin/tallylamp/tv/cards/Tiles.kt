package tallylamp.tv.cards

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Board
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Menus
import tallylamp.core.browse.Settle
import tallylamp.core.settings.Setting
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockShut
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.LampState
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Wide
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.widest
import tallylamp.tv.look.look

/** The forms a shelf comes in, by the words the server has for them (Row.shape), with what fits between the gutters. */
enum class Form(val width: Dp) {
    /** Five and a half across. */
    POSTER(136.dp),

    /** Two rows of them in sight (setting "Rows of posters in sight"). */
    SMALL(92.dp),
    WIDE(208.dp),
    EVENT(236.dp),
    CHANNEL(176.dp),

    /** When and where something is on, on its own page: nothing else is worth saying there. */
    AIRING(288.dp),
    ;

    companion object {
        fun of(word: String, small: Boolean = false) = when (word) {
            "poster" -> if (small) SMALL else POSTER
            "channel" -> CHANNEL
            "event" -> EVENT
            "airing" -> AIRING
            else -> WIDE
        }
    }
}

@Composable
fun <T : Any> chosen(s: Setting<T>): T = LocalTv.current.settings.state.collectAsState().value[s]

/** A card in the form of its shelf. */
@Composable
fun CardTile(card: Card, form: Form, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier = Modifier) = when (form) {
    Form.POSTER, Form.SMALL -> PosterTile(card, form.width, onPress, onHold, modifier)
    Form.WIDE -> StillTile(card, onPress, onHold, modifier)
    Form.EVENT -> EventTile(card, onPress, onHold, modifier)
    Form.CHANNEL -> OnTile(card, onPress, onHold, modifier)
    Form.AIRING -> AiringTile(card, onPress, onHold, modifier)
}

/** A film or a show: its poster, its name, and one quiet line: why it is there, or else when it was made, how good it is and what is spoken. */
@Composable
fun PosterTile(card: Card, width: Dp, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier = Modifier) {
    val m = LocalMarked.current
    val ratings = LocalTileLook.current.ratings
    val small = width < 100.dp
    Column(modifier.width(width)) {
        Pressable(onPress, onHold = onHold, radius = look.space.tube, lift = true, says = card.title) {
            Poster(card, width)
            Badges(card, m)
        }
        Words(card.title, Modifier.padding(top = look.space.s8), if (small) look.type.cell else look.type.label)
        Words(quiet(card, ratings, LocalSay.current, LocalNow.current), style = look.type.small, color = look.tones.ink2)
    }
}

private fun quiet(c: Card, ratings: Boolean, say: Say, now: Long): String = c.why.ifEmpty {
    listOfNotNull(Say.year(c.year).ifEmpty { null }, Say.rating(c.rating).takeIf { ratings && it.isNotEmpty() }, c.speech.ifEmpty { null } ?: c.badges.firstOrNull()).joinToString(", ").ifEmpty { say.under(c, now) }
}

/** What somebody did with it, in the corner of its picture, on a dark disc: it is read over a bright poster too. */
@Composable
fun BoxScope.Badges(card: Card, m: Marked, marks: Boolean = LocalTileLook.current.marks) {
    val all = listOfNotNull(Icon.IN_HOUSE.takeIf { card.inHouse }, Icon.LIBRARY.takeIf { marks && m.listed(card) }, Icon.CHECK.takeIf { m.seen(card) })
    if (all.isEmpty()) return
    Row(Modifier.align(Alignment.TopEnd).padding(look.space.s8), Arrangement.spacedBy(look.space.s4)) {
        for (i in all) Box(Modifier.size(22.dp).background(look.tones.over, CircleShape), Alignment.Center) { Drawing(i, size = 13.dp, color = look.tones.overInk) }
    }
}

/** Something somebody is in the middle of, or a recording: a wide picture, and how much is left. */
@Composable
fun StillTile(card: Card, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier = Modifier) {
    val m = LocalMarked.current
    Column(modifier.width(Form.WIDE.width)) {
        Pressable(onPress, onHold = onHold, radius = look.space.tube, lift = true, says = card.title) {
            Wide(card, Form.WIDE.width)
            Badges(card, m, marks = false)
        }
        Words(LocalSay.current.called(card), Modifier.padding(top = look.space.s8), look.type.label)
        Words(leftOf(card, LocalSay.current, LocalNow.current), style = look.type.small, color = look.tones.ink2)
    }
}

/** "S2 E4, 18 minutes left". */
fun leftOf(c: Card, say: Say, now: Long): String {
    val left = c.progress?.takeIf { it.dur > it.pos }?.let { Say.left((it.dur - it.pos).toLong()) }
    // Of one that goes by its channel the name above has the hour, and here stands the day, also in the middle of it.
    val what = Say.episode(c.play?.key?.takeIf { c.kind == "show" } ?: c.key).ifEmpty { if (Say.byChannel(c)) say.day(c.starts, now) else if (left == null) c.sub else "" }
    return listOfNotNull(what.ifEmpty { null }, left ?: c.sub.takeIf { it != what && what.isNotEmpty() && !Say.byChannel(c) }?.ifEmpty { null }, c.year.takeIf { c.kind == "film" && it > 0 }?.toString()).take(2).joinToString(", ")
}

/** A channel: its plate, its name, what is on and how much of that is over. */
@Composable
fun OnTile(card: Card, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier = Modifier) {
    val tones = look.tones
    val space = look.space
    val now = LocalNow.current
    val on = Settle.on(card.on, now)
    val bar = tones.bar(card.hue)
    val star = LocalMarked.current.star(card)
    Pressable(onPress, modifier.width(Form.CHANNEL.width), onHold, radius = space.tube, lift = true, says = card.title) {
        Column(Modifier.clip(RoundedCornerShape(space.tube)).background(bar.wash).fillMaxWidth().padding(space.s12), Arrangement.spacedBy(space.s8)) {
            Row(Modifier.heightIn(min = 34.dp), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                Plate(card.title, card.logo, card.plate, card.hue, 54.dp)
                Words(card.title, Modifier.weight(1f), look.type.cell, tones.ink1, lines = 2)
                if (star) Drawing(Icon.STAR_ON, size = 12.dp, color = tones.ink2)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(space.s4), verticalAlignment = Alignment.CenterVertically) {
                if (card.lock == LockShut) Drawing(Icon.LOCK, size = 12.dp, color = tones.ink2)
                Words(if (card.lock == LockShut) "Locked" else on?.title ?: "No program information", style = look.type.cell, color = if (on != null) tones.ink1 else tones.ink2)
            }
            if (on != null && on.stop > on.start) Passed((now - on.start).toFloat() / (on.stop - on.start), bar.mark, Modifier.fillMaxWidth()) else Box(Modifier.height(3.dp))
        }
    }
}

/** A game or a program at its hour: where and when on top, who or what in the middle, and at the foot why it is there, or how much of it is over. */
@Composable
fun EventTile(card: Card, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier = Modifier) {
    val tones = look.tones
    val space = look.space
    val now = LocalNow.current
    val say = LocalSay.current
    val live = Menus.isOn(card, now)
    val bar = tones.bar(card.hue.ifEmpty { "sport" })
    val sides = if (card.kind == "event") Board.sides(card.title) else null
    val starts = card.on?.start ?: card.starts
    val ends = card.on?.stop ?: card.ends
    val reminded = LocalTv.current.keeping.isTold(Menus.reminder(card))
    Pressable(onPress, modifier.width(Form.EVENT.width), onHold, radius = space.tube, lift = true, says = card.title) {
        Column(
            Modifier.size(Form.EVENT.width, 118.dp).clip(RoundedCornerShape(space.tube)).background(if (live) bar.wash else tones.glass1).border(0.5.dp, tones.line, RoundedCornerShape(space.tube)).padding(space.s12),
            Arrangement.SpaceBetween,
        ) {
            // Where the name and the hour do not both fit on the first line, such as "Tomorrow 1:30 AM" beside a channel, the hour stands at the foot and both are whole.
            val time = if (live) "On now" else say.time(starts, now)
            val marks = 7.dp + space.s8 + (if (reminded) 12.dp + space.s8 else 0.dp) + (if (live) 8.dp + space.s8 else 0.dp) + space.s8
            val above = widest(look.type.small, listOf(card.sub)) + widest(look.type.small, listOf(time)) + marks <= Form.EVENT.width - space.s12 * 2
            val hour = @Composable { Words(time, style = look.type.small, color = if (live) tones.ink1 else tones.ink2) }
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                Box(Modifier.size(7.dp).background(bar.mark, RoundedCornerShape(1.dp)))
                Words(card.sub, Modifier.weight(1f), look.type.small, tones.ink2)
                if (reminded) Drawing(Icon.BELL_ON, size = 12.dp, color = tones.ink2)
                if (live) Lamp(LampState.ON, size = 8.dp)
                if (above) hour()
            }
            if (sides != null) Column { Words(sides.first, style = look.type.label); Words(sides.second, style = look.type.label) } else Words(card.title, style = look.type.label, lines = 2)
            Row(Modifier.fillMaxWidth().heightIn(min = 16.dp), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                if (!above) hour()
                if (card.why.isNotEmpty()) Words(card.why, Modifier.weight(1f), look.type.small, tones.ink2)
                if (live && ends > starts) Passed((now - starts).toFloat() / (ends - starts), bar.mark, if (card.why.isEmpty()) Modifier.weight(1f) else Modifier.width(56.dp))
            }
        }
    }
}

/** The channel, and when. */
@Composable
private fun AiringTile(card: Card, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier) {
    val tones = look.tones
    val space = look.space
    val now = LocalNow.current
    val live = Menus.isOn(card, now)
    Pressable(onPress, modifier.width(Form.AIRING.width), onHold, radius = space.tube, lift = true, says = card.title) {
        Row(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(space.tube)).background(if (live) tones.bar(card.hue).wash else tones.glass1).border(0.5.dp, tones.line, RoundedCornerShape(space.tube)).padding(space.s12),
            Arrangement.spacedBy(space.s12), Alignment.CenterVertically,
        ) {
            Plate(card.sub, card.logo, card.plate, card.hue, 48.dp)
            Column(Modifier.weight(1f)) {
                Words(card.sub, style = look.type.label)
                Words(if (live) "On now, ${Say.left(card.ends - now)}" else LocalSay.current.time(card.starts, now), style = look.type.small, color = tones.ink2, lines = 2)
            }
            if (LocalTv.current.keeping.isTold(Menus.reminder(card))) Drawing(Icon.BELL_ON, size = 12.dp, color = tones.ink2)
        }
    }
}

/** A reminder stands: said where the button beside it cancels it, so that its words are not taken for the state. */
@Composable
fun ReminderSet() = Row(horizontalArrangement = Arrangement.spacedBy(look.space.s4), verticalAlignment = Alignment.CenterVertically) {
    Drawing(Icon.BELL_ON, size = 14.dp, color = look.tones.ink2)
    Words(REMINDER_SET, style = look.type.label, color = look.tones.ink2)
}

const val REMINDER_SET = "Reminder set"

/** The last tile of a shelf that is only the beginning of a wall. */
@Composable
fun MoreTile(form: Form, onPress: () -> Unit, modifier: Modifier = Modifier, label: String = "See all", width: Dp = form.width) {
    val height = if (form == Form.CHANNEL || form == Form.EVENT) 104.dp else if (form == Form.WIDE) width * 9 / 16 else width * 3 / 2
    Column(modifier.width(width)) {
        Pressable(onPress, radius = look.space.tube, lift = true, align = Alignment.Center, says = label) { focused ->
            Column(
                Modifier.size(width, height).background(if (focused) look.tones.glass2 else look.tones.glass1, RoundedCornerShape(look.space.tube)).fillMaxSize(),
                Arrangement.spacedBy(look.space.s8, Alignment.CenterVertically), Alignment.CenterHorizontally,
            ) {
                Drawing(Icon.RIGHT, size = 22.dp, color = look.tones.ink2)
                Words(label, style = look.type.label, color = look.tones.ink2, align = TextAlign.Center)
            }
        }
    }
}

/** What is known about a card in a few facts, for the head of a page and the head of a menu. */
fun factsOf(c: Card, m: Marked, say: Say, now: Long, genres: List<String> = emptyList(), runtime: Int = 0): List<String> = when (c.kind) {
    "channel" -> Settle.on(c.on, now).let { on -> listOfNotNull(c.number.takeIf { it > 0 }?.let { "Channel $it" }, on?.title, on?.takeIf { it.stop > now }?.let { Say.left(it.stop - now) }) }
    "event", "program" -> listOf(c.sub, if (Menus.isOn(c, now)) "On now" + (if (c.ends > now) ", ${Say.left(c.ends - now)}" else "") else if (c.starts > 0) say.time(c.starts, now) else "", c.why).filter { it.isNotEmpty() }
    "person" -> listOf(c.sub).filter { it.isNotEmpty() }
    else -> listOfNotNull(
        say.day(c.starts, now).takeIf { Say.byChannel(c) },
        Say.episode(c.play?.key?.takeIf { c.kind == "show" && c.progress != null } ?: c.key).ifEmpty { null },
        Say.year(c.year).ifEmpty { null },
        runtime.takeIf { it > 0 }?.let { Say.span(it * 60L) },
        genres.take(2).joinToString(" and ").ifEmpty { null },
        c.speech.ifEmpty { null },
        c.badges.filter { it != "New" }.take(2).joinToString(" ").ifEmpty { null },
        "Saved on server".takeIf { c.inHouse },
        c.progress?.takeIf { it.dur > it.pos }?.let { Say.left((it.dur - it.pos).toLong()) },
        "Watched".takeIf { c.progress == null && m.seen(c) },
        c.why.ifEmpty { null },
    )
}
