package tallylamp.tv.guide

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.guide.Cell
import tallylamp.core.guide.CellKind
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.DAY
import tallylamp.core.guide.Days
import tallylamp.core.guide.ListRoll
import tallylamp.core.guide.Marks
import tallylamp.core.guide.Ok
import tallylamp.core.guide.Program
import tallylamp.core.guide.facts
import tallylamp.core.guide.okOn
import tallylamp.core.guide.strideOf
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.programOf
import tallylamp.core.keys.Action
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.words.Say
import tallylamp.tv.box.SHUT
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.under
import tallylamp.tv.kit.Notices
import tallylamp.tv.look.Look
import tallylamp.tv.look.look

/** As in the guide's room (GuideRoom). */
private const val RETRY = 4000L

/** One channel's programs, from the first day it keeps to the last one the guide has: what is over and can be played, what is on, and what is to come. */
class ProgramsDesk(private val desk: GuideDesk) {
    private val room = desk.room
    var of by mutableStateOf<ChannelRow?>(null)
        private set
    var days by mutableStateOf<Days?>(null)
        private set

    /** Why they are not here, where they could not be had. */
    var no = ""
        private set
    val roll = ListRoll()
    val drawn = Drawn()
    private var loading: Job? = null
    private var had: String? = null
    private val cell = Cell()

    private val program: Program? get() = days?.all?.getOrNull(roll.index)

    /** [after]: how long somebody has to rest on a channel before its programs are asked for. */
    fun show(c: ChannelRow, after: Long) {
        if (c.key == had && days != null) return
        had = c.key
        loading?.cancel()
        of = c
        days = null
        no = ""
        drawn.again()
        loading = room.scope.launch {
            delay(after)
            var answer = room.hub.client.channel(c.key)
            // Where the list stays beside the channel it says why, and goes on asking by itself while nobody answers.
            while (answer is Failed.Unreachable && desk.on != On.PROGRAMS) {
                no = answer.say
                drawn.again()
                delay(RETRY)
                answer = room.hub.client.channel(c.key)
            }
            when (val it = answer) {
                is Good -> {
                    // What a channel keeps is told by the house: a row that was made of a name alone knows it from here on.
                    of = c.copy(catchupDays = it.value.channel.catchup, hue = c.hue.ifEmpty { it.value.channel.hue })
                    val all = Days(it.value.schedule.map(::programOf), room.wall)
                    days = all
                    no = ""
                    roll.size(all.all.size, roll.full)
                    roll.open(all.at(room.clock.now()))
                    // With nothing to choose among, the ring stays on the channel.
                    if (all.all.isEmpty() && desk.on == On.PROGRAMS) desk.fromPrograms()
                }
                is Failed -> {
                    no = it.say
                    desk.tv.notices.say(it.say, Notices.Kind.WARN)
                    had = null // and they are asked for again the next time
                    if (desk.on == On.PROGRAMS) desk.fromPrograms()
                }
            }
            drawn.again()
        }
    }

    fun gone() {
        had = null
        loading?.cancel()
        of = null
        days = null
    }

    fun take(run: KeyOutcome.Run): Boolean {
        val all = days
        when (run.action) {
            Action.MOVE_DOWN -> roll.move(strideOf(run.repeat))
            Action.MOVE_UP -> roll.move(-strideOf(run.repeat))
            Action.PAGE_DOWN -> roll.move(roll.full)
            Action.PAGE_UP -> roll.move(-roll.full)
            // Left leads back to the channels it came from; Right goes on through the days, and after the last one comes the first.
            Action.GROUPS_OVER, Action.GROUPS_BESIDE, Action.MOVE_LEFT, Action.BACK -> desk.fromPrograms()
            Action.SCHEDULE_OVER, Action.SCHEDULE_BESIDE, Action.MOVE_RIGHT, Action.DAY_AHEAD -> if (all != null) roll.to(all.beside(roll.index, 1))
            Action.DAY_BACK -> if (all != null) roll.to(all.beside(roll.index, -1))
            Action.NOW -> if (all != null) roll.to(all.at(room.clock.now()))
            Action.SELECT -> ok()
            Action.OPTIONS, Action.MENU -> withProgram { c, p -> desk.sheet("menu") { GuideMenu(desk, c, p) } }
            Action.DETAILS -> withProgram { c, p -> desk.sheet("about") { ProgramSheet(desk, c, p) } }
            Action.FAVORITE -> of?.let { room.hub.star(it.card()) }
            else -> return false
        }
        drawn.again()
        return true
    }

    private fun withProgram(does: (ChannelRow, Program) -> Unit) {
        val c = of ?: return
        program?.let { does(c, it) }
    }

    private fun ok() = withProgram { c, p ->
        cell.set(p.start, p.stop, CellKind.PROGRAM, p)
        val kept = room.known(c.key, p.start)?.actions?.any { it.id == "catchup" } == true
        when (okOn(cell, c, room.clock.now(), room.glass, kept)) {
            Ok.WATCH -> {
                desk.deeds.watch(c, desk.group.id, full = desk.blind, on = p)
                desk.chosen()
            }
            Ok.FULL -> desk.full()
            Ok.REPLAY -> {
                desk.deeds.replay(c, p, full = desk.blind)
                desk.chosen()
            }
            Ok.COMING -> desk.sheet("coming") { ComingSheet(desk, c, p) }
            Ok.ABOUT -> desk.sheet("about") { ProgramSheet(desk, c, p) }
            Ok.NOTHING -> Unit
        }
    }

    fun says(): String = "Schedule for ${of?.name.orEmpty()}, " + (program?.let { p ->
        val now = room.clock.now()
        listOf("${p.title}, ${room.words.whenOf(p.start, p.stop, now)}", of?.let { room.marks.word(it.key, p.start, p.stop, p.title, now) }.orEmpty()).filter { it.isNotEmpty() }.joinToString(", ")
    } ?: if (days == null) "loading" else "none")
}

/** Draws them: the days above, and under them a line for each program with its time, its name and its marks. */
class ProgramsPainter(look: Look, s: Settings, density: Density, private val words: Say, private val texts: Texts, over: Boolean) : Density by density {
    private val tones = look.tones
    private val head = Texts.Kind(look.type.head)
    private val day = Texts.Kind(look.type.label)
    private val time = Texts.Kind(look.type.cell)
    private val title = Texts.Kind(look.type.label)
    private val sub = Texts.Kind(look.type.small)
    private val dim = s[All.Guide.dimPast]
    private val ink2 = if (over) tones.overInk2 else tones.ink2
    /** Over the picture the quietest words are too faint to be read on it. */
    private val pale = if (over) tones.overInk2 else tones.ink3
    private val dark = if (over) tones.under() else Color.Transparent
    private val round = CornerRadius(look.space.control.toPx())
    private val least = 46.dp.toPx()
    private var rowHeight = least
    private val top = 82.dp.toPx()
    private val edge = 8.dp.toPx()
    private val kept = RecordSign(look.tones, 4.5.dp.toPx(), density)
    private val bell = Glyph(Icon.BELL_ON, 13.dp.toPx())
    private val replay = Glyph(Icon.RESTART, 14.dp.toPx())

    private class Said(val time: String, val sub: String)

    private val said = java.util.IdentityHashMap<Program, Said>()
    private var dayNames = emptyArray<String>()
    private var dayNamesOf: Days? = null

    fun DrawScope.paint(desk: GuideDesk, millis: Long, still: Boolean): Boolean {
        val it = desk.programs
        val c = it.of ?: return false
        val now = desk.now()
        val whose = texts.get(c, head, c.name, (size.width - 4 * edge).toInt())
        under(dark, 2.5f * edge, 11.dp.toPx(), whose.endsAt(2.5f * edge), 35.dp.toPx())
        words(whose, 2.5f * edge, 8.dp.toPx(), 30.dp.toPx(), tones.ink1)
        /** One sentence in the place of the rows. */
        fun says(key: String, text: String): Boolean {
            val it = texts.get(key, sub, text, (size.width - 4 * edge).toInt())
            under(dark, 2.5f * edge, top + rowHeight / 2 - 9.dp.toPx(), it.endsAt(2.5f * edge), top + rowHeight / 2 + 9.dp.toPx())
            words(it, 2.5f * edge, top, rowHeight, ink2)
            return false
        }
        val days = it.days ?: return it.no.ifEmpty { LOADING }.let { no -> says(no, no) }
        if (days.all.isEmpty()) return says(NONE, if (c.shut) "Locked. Press OK on the channel to enter the PIN." else NONE)
        if (dayNamesOf !== days) {
            dayNamesOf = days
            said.clear()
            dayNames = Array(days.starts.size) { i -> words.day(days.starts[i] + DAY / 2, now) }
        }
        val roll = it.roll
        // Whole rows only: they are as high as it takes to fill the panel.
        val full = maxOf(1, ((size.height - top - edge) / least).toInt())
        rowHeight = (size.height - top - edge) / full
        roll.size(days.all.size, full)
        val more = roll.advance(millis, still)
        val here = desk.on == On.PROGRAMS
        strip(days.dayOf(roll.index), here)
        clipRect(0f, top, size.width, top + full * rowHeight) {
            var i = roll.top.toInt()
            while (i < days.all.size) {
                val y = top + (i - roll.top) * rowHeight
                if (y > size.height) break
                row(desk, c, days.all[i], y, i == roll.index && here, now, days.begins(i) && i > 0)
                i++
            }
        }
        return more || texts.owes
    }

    /** The days, the one somebody is in lit, with as many beside it as there is room for. */
    private fun DrawScope.strip(at: Int, here: Boolean) {
        val y = 42.dp.toPx()
        val h = 28.dp.toPx()
        var first = at
        var wide = widthOf(at)
        // One day before it stays in sight, so that nobody thinks the week begins where they are.
        if (first > 0) wide += widthOf(--first)
        var x = 1.5f * edge
        var i = first
        var end = x
        while (i < dayNames.size && (end + widthOf(i) <= size.width - edge || i <= at)) end += widthOf(i++)
        under(dark, x + edge, y + 4.dp.toPx(), end - edge, y + h - 4.dp.toPx())
        i = first
        while (i < dayNames.size) {
            val w = widthOf(i)
            if (x + w > size.width - edge && i > at) break
            if (i == at) {
                drawRoundRect(if (here) tones.glass3 else tones.glass2, Offset(x, y), Size(w - 4.dp.toPx(), h), round)
                // The dark under all the names makes its pill hardly another shade than theirs: it has the mark a chosen tab has.
                drawRect(tones.focus, Offset(x + edge, y + h - 3.dp.toPx()), Size(w - 4.dp.toPx() - 2 * edge, 2.dp.toPx()))
            }
            words(texts.get(dayNames[i], day, dayNames[i], size.width.toInt()), x + edge, y, h, if (i == at) tones.ink1 else ink2)
            x += w
            i++
        }
    }

    private fun widthOf(i: Int): Float = (texts.get(dayNames[i], day, dayNames[i], 2000)?.size?.width ?: 0) + 2 * edge + 4.dp.toPx()

    private fun DrawScope.row(desk: GuideDesk, c: ChannelRow, p: Program, y: Float, lit: Boolean, now: Long, newDay: Boolean) {
        val h = rowHeight - 2.dp.toPx()
        val on = p.start <= now && now < p.stop
        val past = p.stop <= now
        val can = past && c.catchupDays > 0 && p.stop > now - c.catchupDays * DAY
        val bar = tones.bar(p.hue.ifEmpty { c.hue })
        val wide = size.width - 2 * edge
        if (lit) under(dark, edge, y - 4.dp.toPx(), edge + wide, y + h + 4.dp.toPx(), side = 4.dp.toPx())
        if (lit) drawRoundRect(tones.focus, Offset(edge, y), Size(wide, h), round)
        else if (on) {
            drawRoundRect(bar.wash, Offset(edge, y), Size(wide, h), round)
            drawRoundRect(bar.lit, Offset(edge, y), Size(wide * (now - p.start) / (p.stop - p.start), h), round)
        }
        if (newDay) drawRect(tones.lineStrong, Offset(edge, y - 2.dp.toPx()), Size(wide, 1.dp.toPx()))
        val faded = dim && past && !can
        val ink = if (lit) tones.onFocus else if (faded) pale else tones.ink1
        val quiet = if (lit) tones.onFocus else if (faded) pale else ink2
        val s = said[p] ?: Said(words.clock(p.start), p.facts).also { said[p] = it }
        val at = texts.get(p, time, s.time, 90.dp.toPx().toInt())
        under(dark, edge * 2, y + h / 2 - 9.dp.toPx(), at.endsAt(edge * 2), y + h / 2 + 9.dp.toPx())
        words(at, edge * 2, y, h, quiet)
        var end = edge + wide - 12.dp.toPx()
        val marks = desk.marks.of(c.key, p.start, p.stop, p.title)
        if (marks and Marks.REMIND != 0) {
            end -= bell.size
            with(bell) { at(end, y + (h - size) / 2, ink) }
            end -= edge
        }
        if (marks and Marks.RECORD != 0) {
            end -= kept.width(marks)
            with(kept) { at(marks, end, y + h / 2, if (lit) tones.onFocus else tones.warn) }
            end -= edge
        }
        if (can) {
            end -= replay.size
            with(replay) { at(end, y + (h - size) / 2, quiet) }
            end -= edge
        }
        val x = edge * 2 + 74.dp.toPx()
        val room = (end - x).toInt()
        val name = texts.get(p, title, p.title, room)
        if (s.sub.isEmpty()) {
            under(dark, x, y + h / 2 - 10.dp.toPx(), name.endsAt(x), y + h / 2 + 10.dp.toPx())
            return words(name, x, y, h, ink)
        }
        val more = texts.get(p, sub, s.sub, room)
        under(dark, x, y + 4.dp.toPx(), maxOf(name.endsAt(x), more.endsAt(x)), y + 40.dp.toPx())
        words(name, x, y + 3.dp.toPx(), 21.dp.toPx(), ink)
        words(more, x, y + 24.dp.toPx(), 16.dp.toPx(), quiet)
    }

    private companion object {
        const val NONE = "No program information for this channel"
        const val LOADING = "Loading programs\u2026"
    }
}

@Composable
internal fun ProgramsPanel(desk: GuideDesk, texts: Texts, words: Say, settings: Settings, modifier: Modifier) {
    // The programs of a channel that has shut since are not for anybody to read.
    LaunchedEffect(desk) { desk.room.hub.changed.collect { if (it == SHUT && desk.programs.of?.lock == ChannelRow.OPEN) desk.programs.gone() } }
    if (desk.programs.of == null || desk.on != On.PROGRAMS && !(desk.form == Form.LIST && settings[All.Banner.listPrograms])) return
    val density = LocalDensity.current
    val drawnWith = look
    val list = desk.form == Form.LIST
    val painter = remember(texts, words, settings) { ProgramsPainter(drawnWith, settings, density, words, texts, list) }
    val shape = RoundedCornerShape(look.space.control)
    val still = settings[All.Look.still]
    Box(
        modifier.width(PROGRAMS_WIDE).fillMaxHeight().background(if (list) look.tones.over else look.tones.glass1, shape).border(1.dp, look.tones.line, shape).graphicsLayer()
            .drawn(desk.programs.drawn, desk.programs::says) { millis -> with(painter) { paint(desk, millis, still) } },
    )
}

internal val PROGRAMS_WIDE = 420.dp
