package tallylamp.tv.recordings

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.keep.Show
import tallylamp.core.keep.comesIn
import tallylamp.core.keep.partWord
import tallylamp.core.keep.ends
import tallylamp.core.keep.episodeOf
import tallylamp.core.keep.isAhead
import tallylamp.core.keep.isHere
import tallylamp.core.keep.lengthOf
import tallylamp.core.keep.word
import tallylamp.core.pages.Page
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** How wide the words about the time may be at the end of a row: "11:45 PM to 12:45 AM Tue", also in large words. */
private val WHEN = 200.dp

/** A line of the page: the plate, two lines of words, and at the end what is to be seen at a glance. With focus it has the wash. */
@Composable
private fun Line(name: String, begins: Boolean, onPress: () -> Unit, onHold: () -> Unit, onLook: () -> Unit, before: @Composable () -> Unit, content: @Composable RowScope.(ink: Color, quiet: Color) -> Unit) {
    val tones = look.tones
    Pressable(onPress, Modifier.fillMaxWidth().focusName(name, begins).onFocusChanged { if (it.hasFocus) onLook() }, onHold, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control)).heightIn(min = 56.dp).padding(horizontal = look.space.s12, vertical = look.space.s8),
            Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
        ) {
            before()
            content(if (focused) tones.onFocus else tones.ink1, if (focused) tones.onFocus else tones.ink2)
        }
    }
}

/** Which plate a logo needs is known of the channel, and not of what was recorded there. */
@Composable
private fun PlateOf(r: Recording) {
    val c = LocalTv.current.hub.value?.lineup?.value?.get(r.channel)
    Plate(r.channelName.ifEmpty { r.card.title }, c?.logo ?: r.card.logo, c?.plate ?: r.card.plate, r.card.hue, 56.dp)
}

/** The rest of a bar on a row: the light one is not seen on the light of the focus. */
@Composable
private fun restOn(ink: Color) = if (ink == look.tones.onFocus) ink.copy(alpha = 0.25f) else look.tones.track

@Composable
internal fun RecordingRow(r: Recording, rows: RowsOf) {
    val tv = LocalTv.current
    val says = tv.keeping.says
    val now = LocalNow.current
    val menu = { tv.sheets.show("recording") { RecordingMenu(r, rows.onSeveral) } }
    val ticked = rows.ticked
    Line(
        "r/${r.id}", rows.begins == "r/${r.id}",
        { if (ticked != null) rows.onTick(r) else if (r.isHere) tv.keeping.play(r) else menu() },
        { if (ticked == null) menu() }, { rows.onLook(Looked.At(r)) }, { if (ticked != null) Tick(r.id in ticked) else if (!rows.own) PlateOf(r) },
    ) { ink, quiet ->
        Column(Modifier.weight(1f)) {
            Words(if (rows.own) episodeOf(r).ifEmpty { if (r.isAhead) r.card.title else says.day(r.start, now) } else r.card.title, style = look.type.label, color = ink)
            // Why it will not be made, or only later, is read whole.
            Words(aboutOf(r, says, now, rows.own), style = look.type.small, color = quiet, lines = if (r.clash.isNotEmpty() || r.note.isNotEmpty()) 2 else 1)
            val p = r.card.progress
            if (r.isHere && p != null && !r.card.seen && p.dur > 0) Passed((p.pos / p.dur).toFloat(), ink, Modifier.padding(top = look.space.s4).width(120.dp), track = restOn(ink))
        }
        if (r.clash.isNotEmpty()) Mark(Icon.WARN, "Conflicts with another recording", if (ink == look.tones.onFocus) ink else look.tones.warn)
        if (r.state == "partial") Mark(Icon.WARN, "Part is missing", quiet)
        if (r.must && r.isAhead) Mark(Icon.TO_TOP, "Records even if someone is watching", quiet)
        if (r.series > 0 && r.isAhead && !rows.own) Mark(Icon.LOOP, if (byClock(tv.keeping.series.firstOrNull { it.id == r.series })) "Part of a weekly schedule" else "Part of a series", quiet)
        if (r.keep) Mark(Icon.LOCK, "Protected from auto-delete", quiet)
        if (r.card.seen) Mark(Icon.CHECK, "Watched", quiet)
        // As wide as its words: a range over midnight says both halves of the day and the day it ends on, and that stands on one line.
        if (r.isAhead) Column(Modifier.widthIn(min = 112.dp, max = WHEN), horizontalAlignment = Alignment.End) {
            Words(if (r.state == "waiting") "Waiting" else says.day(r.start, now), style = look.type.label, color = ink)
            Words(says.times(r.start, r.stop), style = look.type.small, color = quiet, lines = 2, align = TextAlign.End)
        }
    }
}

private fun aboutOf(r: Recording, says: Say, now: Long, own: Boolean): String {
    // Once: what goes by its channel stands there under that name already.
    val channel = if (own || Say.byChannel(r.card)) "" else r.channelName
    return when {
    // What stands in its way is a sentence of its own, with a capital of its own.
    r.isAhead && !r.isHere -> listOf(
        listOf(listOf(channel, if (own) "" else episodeOf(r), r.code).filter { it.isNotEmpty() }.joinToString(", "), r.clash.ifEmpty { r.note.trimEnd('.') }).filter { it.isNotEmpty() }.joinToString(". "),
    )
    r.state == "missed" -> listOf(channel, says.time(r.start, now), r.note.ifEmpty { "Couldn't be recorded." })
    // One that goes by its channel has no other word than its hour to tell it from the next.
    else -> listOf(channel, if (own && episodeOf(r).isEmpty()) says.clock(r.start) else Say.midway(if (Say.byChannel(r.card)) says.time(r.start, now) else says.day(r.start, now)), r.code, lengthOf(r), if (r.bytes > 0) Say.size(r.bytes) else "")
    }.filter { it.isNotEmpty() }.joinToString(", ").replaceFirstChar { it.uppercase() }
}

/** It runs: the lamp, how far it is, and until when. */
@Composable
internal fun RunningRow(r: Recording, rows: RowsOf) {
    val tv = LocalTv.current
    val says = tv.keeping.says
    val now = LocalNow.current
    val menu = { tv.sheets.show("recording") { RecordingMenu(r, null) } }
    Line("r/${r.id}", rows.begins == "r/${r.id}", { if (r.since > 0) tv.keeping.play(r, fromStart = r.card.progress == null) else tv.keeping.run(tallylamp.core.keep.Does.LIVE, r) }, menu, { rows.onLook(Looked.At(r)) }, { PlateOf(r) }) { ink, quiet ->
        Column(Modifier.weight(1f), Arrangement.spacedBy(2.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(9.dp).background(look.tones.lamp, CircleShape).semantics { contentDescription = "Recording" })
                Words(r.card.title, style = look.type.label, color = ink)
            }
            // One that goes by its channel has said the channel: here stands since when.
            val from = if (Say.byChannel(r.card)) says.time(r.start, now) else r.channelName
            val doing = if (r.since == 0L) "Waiting for video" else if (r.part.isNotEmpty()) "Recording part of ${r.part}" else "Recording"
            Words("$doing from $from", style = look.type.small, color = quiet)
            Passed(((now - r.start).toFloat() / (r.ends - r.start).coerceAtLeast(1)).coerceIn(0f, 1f), if (ink == look.tones.onFocus) ink else look.tones.bar(r.card.hue).mark, Modifier.padding(top = 2.dp).fillMaxWidth(), track = restOn(ink))
        }
        Column(Modifier.widthIn(min = 112.dp, max = WHEN), horizontalAlignment = Alignment.End) {
            Words("Until ${says.on(r.ends, now)}", style = look.type.label, color = ink, lines = 2, align = TextAlign.End)
            Words(Say.left((r.ends - now).coerceAtLeast(0)), style = look.type.small, color = quiet)
        }
    }
}

@Composable
internal fun ShowRow(s: Show, rows: RowsOf) {
    val tv = LocalTv.current
    val now = LocalNow.current
    val says = tv.keeping.says
    val card = s.series?.card ?: s.episodes.firstOrNull()?.let { r -> tv.hub.value?.lineup?.value?.get(r.channel) ?: r.card }
    Line("s/${s.id}", rows.begins == "s/${s.id}", { tv.open(Page.Recorded(s.id)) }, { tv.sheets.show("show") { ShowMenu(s) } }, { rows.onLook(Looked.Of(s)) }, { Plate(s.channel.ifEmpty { s.title }, card?.logo.orEmpty(), card?.plate.orEmpty(), card?.hue.orEmpty(), 56.dp) }) { ink, quiet ->
        Column(Modifier.weight(1f)) {
            Words(s.title, style = look.type.label, color = ink)
            Words(howFar(s, says, now), style = look.type.small, color = quiet)
        }
        if (s.bytes > 0) Words(Say.size(s.bytes), style = look.type.small, color = quiet)
        Drawing(Icon.RIGHT, size = 14.dp, color = quiet)
    }
}

/** "3 episodes to watch, next tomorrow at 8:00 PM". A weekly one that goes by its channel has the hour in its name. */
internal fun howFar(s: Show, says: Say, now: Long): String {
    val has = when {
        s.episodes.isEmpty() -> ""
        s.unseen > 0 -> "${Say.many(s.unseen, "episode")} to watch"
        else -> "${Say.many(s.episodes.size, "episode")}, all watched"
    }
    val next = s.series?.next
    val then = when {
        next != null -> "next " + if (s.series!!.let { it.title == it.channelName && it.rule.minutes > 0 }) Say.midway(says.day(next.start, now)) else says.at(next.start, now)
        s.series != null && s.series!!.coming.isEmpty() -> "none scheduled"
        else -> ""
    }
    return listOf(has, then).filter { it.isNotEmpty() }.joinToString(", ").replaceFirstChar { it.uppercase() }
}

@Composable
private fun Mark(icon: Icon, says: String, color: Color) = Drawing(icon, Modifier.semantics { contentDescription = says }, 16.dp, color)

/** What is planned of something, wherever that is shown: a recording that has lost its hour has the sign of something to decide. [ink]: on something light. [part]: it keeps only a stretch, and is never filled. */
@Composable
internal fun RecordMark(r: Recording, now: Long, size: Dp, ink: Color? = null, part: Boolean = false) {
    val lost = r.clash.isNotEmpty() && !r.comesIn
    Drawing(if (lost) Icon.WARN else if (part) Icon.RECORD_PART else Icon.RECORD, Modifier.semantics { contentDescription = if (part) r.partWord() else r.word(now) }, size, ink ?: if (lost) look.tones.warn else look.tones.lamp)
}

@Composable
private fun Tick(on: Boolean) = Box(
    Modifier.size(56.dp, 35.dp).semantics { contentDescription = if (on) "Selected" else "Not selected" }, Alignment.Center,
) {
    Box(Modifier.size(22.dp).background(look.tones.glass4, RoundedCornerShape(5.dp)), Alignment.Center) { if (on) Drawing(Icon.CHECK, size = 16.dp) }
}
