package tallylamp.tv.watch

import tallylamp.core.watch.After
import tallylamp.core.watch.Shows
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.unit.dp
import java.util.Locale
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import tallylamp.core.settings.All
import tallylamp.core.settings.Corner
import tallylamp.core.settings.SeeThrough
import tallylamp.core.settings.Size
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.lines
import tallylamp.core.watch.megabits
import tallylamp.core.watch.rateOf
import tallylamp.core.watch.soundOf
import tallylamp.core.words.Say
import tallylamp.player.PlayerState
import tallylamp.player.Range
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Words
import tallylamp.tv.look.look

/** A channel's number as it is typed, large, and what it can become: OK takes the first, and so does a moment without another digit. */
@Composable
internal fun BoxScope.Digits(s: TunerState) {
    val typed = s.typed ?: return
    val tones = look.tones
    val space = look.space
    Column(
        Modifier.align(Alignment.TopEnd).padding(horizontal = space.gutterX, vertical = space.gutterY).width(300.dp).background(tones.over, RoundedCornerShape(space.sheet)).padding(space.s16),
        Arrangement.spacedBy(space.s8), Alignment.End,
    ) {
        Words(typed.digits, style = look.type.digits, color = tones.overInk)
        if (typed.none) Words("No channel with this number", color = tones.overInk2)
        typed.matches.take(5).forEachIndexed { i, c ->
            Row(
                Modifier.fillMaxWidth().background(if (i == 0) tones.focus else tones.over.copy(alpha = 0f), RoundedCornerShape(space.control)).padding(space.s8),
                Arrangement.spacedBy(space.s12), Alignment.CenterVertically,
            ) {
                Plate(c.title, c.logo, c.plate, c.hue, 48.dp)
                Column(Modifier.weight(1f)) {
                    // Two lines: channels of one family differ at the end of their names.
                    Words(c.title, style = look.type.label, color = if (i == 0) tones.onFocus else tones.overInk, lines = 2)
                    c.on?.let { Words(it.title, style = look.type.small, color = if (i == 0) tones.onFocus else tones.overInk2) }
                }
                Words("${c.number}", style = look.type.label, color = if (i == 0) tones.onFocus else tones.overInk2)
            }
        }
    }
}

/** A clock over the picture, for who wants one, where and how large they want it. It makes way for digits, which come in the same corner. */
@Composable
internal fun BoxScope.CornerClock() {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    if (!settings[All.Banner.corner]) return
    val prefs = LocalHub.current.boot.collectAsState().value?.prefs
    val times = remember(prefs?.clock24) { Say(prefs?.clock24 == true) }
    val now = LocalNow.current
    val at = settings[All.Banner.cornerAt]
    val typed = LocalHub.current.onAir().value.typed != null
    val low = at in setOf(Corner.BOTTOM_LEFT, Corner.BOTTOM, Corner.BOTTOM_RIGHT)
    if (typed && at == Corner.TOP_RIGHT || low && tv.watch.over.shows != tallylamp.core.watch.Shows.NOTHING) return
    val solid = when (settings[All.Banner.cornerGlass]) {
        SeeThrough.NONE -> 1f
        SeeThrough.LITTLE -> 0.8f
        SeeThrough.HALF -> 0.45f
        SeeThrough.MOST -> 0f
    }
    val style = when (settings[All.Banner.cornerSize]) {
        Size.SMALL -> look.type.label
        Size.NORMAL -> look.type.head
        Size.LARGE -> look.type.title
    }
    val side = when (at) {
        Corner.TOP_LEFT -> Alignment.TopStart
        Corner.TOP -> Alignment.TopCenter
        Corner.TOP_RIGHT -> Alignment.TopEnd
        Corner.BOTTOM_LEFT -> Alignment.BottomStart
        Corner.BOTTOM -> Alignment.BottomCenter
        Corner.BOTTOM_RIGHT -> Alignment.BottomEnd
    }
    Row(
        Modifier.align(side).padding(horizontal = look.space.gutterX, vertical = look.space.gutterY).background(look.tones.over.copy(alpha = solid), RoundedCornerShape(look.space.control)).padding(horizontal = look.space.s12, vertical = look.space.s4),
        Arrangement.spacedBy(look.space.s8), Alignment.CenterVertically,
    ) {
        PrivateMark()
        // Without glass behind it, it is read by its shadow.
        val shadow = if (solid < 0.6f) Shadow(look.tones.plateDark, blurRadius = 10f) else null
        if (settings[All.Banner.cornerDate]) Words(times.shortDate(now), style = look.type.label.copy(shadow = shadow), color = look.tones.overInk2)
        Words(times.clock(now), style = style.copy(shadow = shadow), color = look.tones.overInk)
    }
}

/** The column of the names, as wide as the longest of them at large words. */
private val FACT = 128.dp

/** What goes on under the picture, for whoever wants to know or has to say it to somebody. It takes no key: it is turned on and off by its button. */
@Composable
internal fun BoxScope.Facts(s: TunerState) {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    if (!settings[All.About.facts] || s.card == null) return
    // Never over what somebody is reading or choosing from: the banner and the bar, a list, a sheet, a question, the pad or typed digits. They are there again when that has gone.
    val desk = tv.watch
    if (desk.over.shows != Shows.NOTHING || desk.list != null || tv.sheets.any || tv.locks.asks != null || s.typed != null || s.question != null || s.trouble != null || desk.after is After.Over) return
    // A clock in the corner at the left is read too: then these stand at the right.
    val right = settings[All.Banner.corner] && settings[All.Banner.cornerAt] == Corner.TOP_LEFT
    val p by tv.player.state.collectAsState()
    // How many frames were dropped in the last seconds, and not since it began.
    val drops by produceState(0, p.tag) {
        val seen = ArrayDeque<Int>()
        while (true) {
            seen.addLast(tv.player.state.value.picture.dropped)
            if (seen.size > 10) seen.removeFirst()
            value = seen.last() - seen.first()
            delay(1000)
        }
    }
    val tones = look.tones
    Column(
        Modifier.align(if (right) Alignment.TopEnd else Alignment.TopStart).padding(horizontal = look.space.gutterX, vertical = look.space.gutterY).widthIn(max = 500.dp).background(tones.over, RoundedCornerShape(look.space.control)).padding(look.space.s12),
        Arrangement.spacedBy(3.dp),
    ) {
        for ((name, value) in factLines(s, p, drops)) Row {
            Words(name, Modifier.width(FACT), look.type.small, tones.overInk2)
            Words(value, style = look.type.small, color = tones.overInk, lines = 2)
        }
    }
}

/** A number and its unit stay on one line: with large words "3227" ended one and "ms" began the next. */
private fun whole(words: String) = words.replace(' ', '\u00a0')

internal fun factLines(s: TunerState, p: PlayerState, drops: Int): List<Pair<String, String>> = buildList {
    val q = s.session?.quality
    if (q != null && q.measured) add("Source video" to listOf("${q.width} x ${q.height}${if (q.interlace) "i" else ""}", rateOf(q.fps), q.video, whole(megabits(q.kbps)).takeIf { q.kbps > 0 }).filterNot { it.isNullOrEmpty() }.joinToString(", "))
    if (p.picture.width > 0) add("Video" to listOf("${p.picture.width} x ${p.picture.height}", rateOf(p.picture.fps), p.picture.codec, range(p.picture.range), if (p.picture.inHardware) "" else "software decoding").filter { it.isNotEmpty() }.joinToString(", "))
    if (p.picture.decoder.isNotEmpty()) add("Decoder" to p.picture.decoder)
    if (p.sound.codec.isNotEmpty()) add("Audio" to listOf(p.sound.codec, soundOf("", p.sound.channels), if (p.sound.passed) "passthrough" else "decoded here").filter { it.isNotEmpty() }.joinToString(", "))
    if (s.session != null) add("Server output" to listOf(s.session!!.path, s.session!!.here).filter { it.isNotEmpty() }.joinToString(". "))
    p.screen?.let { add("Display" to "${it.width} x ${it.height}, ${whole("${rateOf(it.hz.toDouble())} Hz")}") }
    add("Buffered" to whole("%.1f seconds".format(Locale.US, p.ahead)) + if (s.isLive) ", ${whole(Say.many(s.place.behind.roundToInt(), "second"))} behind live" else "")
    add("Dropped frames" to "${p.picture.dropped} of ${p.picture.shown + p.picture.dropped}, $drops in the last ${whole("10 seconds")}")
    if (p.times.picture >= 0) add("Startup times" to listOf("playlist" to p.times.playlist, "first segment" to p.times.segment, "video" to p.times.picture, "audio" to p.times.sound).filter { it.second >= 0 }.joinToString(", ") { "${it.first} ${whole("${it.second} ms")}" })
    if (p.repairs > 0) add("Playback retries" to Say.many(p.repairs, "retry", "retries"))
    q?.let { if (!it.measured) add("Advertised" to "${lines(it)}, not measured") }
}

private fun range(r: Range) = when (r) {
    Range.SDR -> ""
    Range.HDR10 -> "HDR10"
    Range.HLG -> "HLG"
    Range.DOLBY_VISION -> "Dolby Vision"
}
