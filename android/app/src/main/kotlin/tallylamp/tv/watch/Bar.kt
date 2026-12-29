package tallylamp.tv.watch

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.focused
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.wire.LockShut
import tallylamp.tv.kit.each
import tallylamp.core.settings.All
import tallylamp.core.settings.MenuButton
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.SleepAt
import tallylamp.core.watch.TimeLine
import tallylamp.core.watch.lines
import tallylamp.core.watch.rateOf
import tallylamp.core.wire.Card
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.LocalUnder
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.ring
import tallylamp.tv.kit.under
import tallylamp.tv.look.look
import tallylamp.tv.settings.BUTTONS_NAME

/**
 * The room under the banner is the same for every row, so that the banner stays where it is while somebody goes up and down. It is that of the tallest of them, the line of time with its buttons and the name of one, and it grows with the words.
 */
@Composable
private fun barRoom(): Dp = lineOf(look.type.label) + lineOf(look.type.small) * 2 + 74.dp

/** How high a line in this role is, at the size somebody has chosen for words. */
@Composable
private fun lineOf(style: TextStyle): Dp = with(LocalDensity.current) { style.lineHeight.toDp() }

/** What is under the banner: the line of time with Play, the recent channels, or the round buttons. */
@Composable
internal fun BarRows(s: TunerState) {
    val desk = LocalTv.current.watch
    Box(Modifier.fillMaxWidth().height(barRoom())) {
        when (desk.over.row) {
            BarRow.TIME, BarRow.PLAY -> TimeRows(s)
            BarRow.RECENTS -> Recents(s)
            BarRow.BUTTONS -> Buttons(s)
        }
    }
}

/** It has the focus of the bar, which is not Compose's: the keys are the desk's. A screen reader and a test see it as they see any other. */
internal fun Modifier.has(focus: Boolean, says: String) = semantics {
    focused = focus
    contentDescription = says
}

// ---- the line of time ----

@Composable
private fun TimeRows(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    val at = desk.runs ?: s.place.going ?: s.place.at
    val here = desk.over.row == BarRow.TIME
    Column {
        TimeLineOf(s, desk.line(s), at, here)
        val keys = desk.playKeys(s)
        val chosen = if (here) -1 else desk.over.at(BarRow.PLAY)
        val live = keys.firstOrNull()?.first == PlayKey.LIVE
        Column(Modifier.padding(top = look.space.s8)) {
            Row(horizontalArrangement = Arrangement.spacedBy(GAP), verticalAlignment = Alignment.CenterVertically) {
                keys.forEachIndexed { i, (key, can) -> if (key == PlayKey.LIVE) LivePill(s, i == chosen, can) else Round(iconOf(key, s, desk), nameOf(key, s, desk), i == chosen, can) }
            }
            Under(keys.getOrNull(chosen)?.first?.let { nameOf(it, s, desk) }.orEmpty(), if (chosen < 0) 0.dp else if (live && chosen == 0) PILL / 2 else (if (live) PILL - ROUND else 0.dp) + (ROUND + GAP) * chosen + ROUND / 2)
        }
    }
}

private val ROUND = 40.dp
private val GAP = 14.dp
private val PILL = 116.dp

/** How far outside of the row the arrow stands that says it goes on. */
private val MORE = 18.dp

/** How far behind now it is, and one press to be there. On a channel that is live it only says so. */
@Composable
private fun LivePill(s: TunerState, focus: Boolean, can: Boolean) {
    val tones = look.tones
    // Of something from the past nobody asks how many hours it is behind.
    val past = (s.place.live?.ends ?: 0L) > 0
    val say = if (!can) "Live" else if (past) "Back to live" else "${Say.place(s.place.behind)} behind"
    Box(
        Modifier.has(focus, "Live").ring(focus, ROUND / 2).size(PILL, ROUND).background(if (focus) tones.glass3 else if (can) tones.glass2 else Color.Transparent, CircleShape), Alignment.Center,
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8), verticalAlignment = Alignment.CenterVertically) {
            if (!can) Box(Modifier.size(7.dp).background(tones.lamp, CircleShape))
            Words(say, style = look.type.label, color = if (can) tones.ink1 else tones.overInk2)
        }
    }
}

/**
 * A round button. What cannot be pressed now is there all the same, faintly: nothing changes its place. [on]: what it turns on is on, which a check at its edge says; the light fill is for the one that is
 * carried, which OK puts down.
 */
@Composable
internal fun Round(icon: Icon, says: String, focus: Boolean, can: Boolean = true, on: Boolean = false, carried: Boolean = false) {
    val tones = look.tones
    Box(Modifier.has(focus, says).ring(focus, ROUND / 2)) {
        Box(Modifier.size(ROUND).background(if (carried) tones.focus else if (focus) tones.glass3 else tones.glass2.copy(alpha = if (can) 1f else 0.4f), CircleShape), Alignment.Center) {
            Drawing(icon, size = 19.dp, color = if (carried) tones.onFocus else if (can) tones.ink1 else tones.ink3)
        }
        if (on) Box(Modifier.align(Alignment.TopEnd).offset(3.dp, (-3).dp).size(15.dp).background(tones.ink1, CircleShape), Alignment.Center) { Drawing(Icon.CHECK, size = 11.dp, color = tones.glass0) }
    }
}

/** The name of the button that has the focus, under it, and inside the screen where the button stands at its edge. On a plate of its own: it is most of what says what the button does, also over a bright picture. */
@Composable
private fun Under(name: String, center: Dp) = Layout(
    { if (name.isNotEmpty()) Words(name, Modifier.background(look.tones.over.copy(alpha = 1f), RoundedCornerShape(look.space.control)).padding(horizontal = look.space.s8, vertical = look.space.s2), look.type.small, look.tones.overInk, lines = 2) },
    Modifier.fillMaxWidth().padding(top = 6.dp).height(lineOf(look.type.small) + 4.dp).clearAndSetSemantics { },
) { all, room ->
    // A name that needs a second line takes it below the room of the bar, over the edge that a television keeps free.
    val it = all.firstOrNull()?.measure(room.copy(minWidth = 0, minHeight = 0, maxWidth = minOf(room.maxWidth, 560.dp.roundToPx()), maxHeight = Constraints.Infinity))
    layout(room.maxWidth, room.maxHeight) { it?.place((center.roundToPx() - it.width / 2).coerceIn(0, maxOf(0, room.maxWidth - it.width)), 0) }
}

private fun iconOf(key: PlayKey, s: TunerState, desk: WatchDesk) = when (key) {
    PlayKey.PLAY -> if (s.paused || s.phase == tallylamp.core.tune.Phase.ENDED) Icon.PLAY else Icon.PAUSE
    PlayKey.RECORD -> if (desk.records(s) != null) Icon.STOP else Icon.RECORD
    else -> key.icon
}

@Composable
private fun nameOf(key: PlayKey, s: TunerState, desk: WatchDesk): String {
    val prefs = tallylamp.tv.frame.LocalHub.current.boot.collectAsState().value?.prefs
    val tv = LocalTv.current
    val player by tv.player.state.collectAsState()
    return when (key) {
        PlayKey.LIVE -> if ((s.place.live?.ends ?: 0L) > 0) "" else "Back to live" // of something from the past it stands on it already
        PlayKey.PLAY -> if (s.paused) "Resume" else "Pause"
        PlayKey.BACK -> "Back ${prefs?.skipBack ?: 10} seconds"
        PlayKey.AHEAD -> "Forward ${prefs?.skipAhead ?: 30} seconds"
        PlayKey.RESTART -> "Start over"
        PlayKey.RECORD -> desk.recordSays(s)
        PlayKey.EPISODES -> "Episodes"
        PlayKey.PREVIOUS -> "Back to ${s.session?.prev?.let { tv.keeping.says.beside(it, System.currentTimeMillis() / 1000) }.orEmpty()}"
        PlayKey.NEXT -> "Next: ${s.session?.next?.let { tv.keeping.says.beside(it, System.currentTimeMillis() / 1000) }.orEmpty()}"
        PlayKey.SUBTITLES -> "Subtitles: ${subtitlesNow(player)}"
        PlayKey.SOUND -> "Audio: ${soundNow(tv)}"
        PlayKey.SPEED -> "Speed: ${speedOf(player.speed)}"
        PlayKey.PICTURE -> "Picture: ${tv.settings.state.collectAsState().value[All.Picture.shape, keyOf(s)].label}"
        PlayKey.VERSION -> "${versionsName(s)}: ${desk.versions(s).firstOrNull { it.source == s.session?.source }?.let { it.spec.ifEmpty { it.label } }.orEmpty()}"
        PlayKey.ABOUT -> "Details"
        PlayKey.TV -> "Back to live TV"
    }
}

/**
 * The line itself: the programs or chapters with a gap between them, what can be gone to a little lighter, what has passed in the color of the program, and where now is in the color of the
 * lamp. Over the knob stand the moment and what was on then.
 */
@Composable
private fun TimeLineOf(s: TunerState, line: TimeLine?, at: Double, here: Boolean) {
    val desk = LocalTv.current.watch
    val tones = look.tones
    val type = look.type
    val live = s.place.live != null
    val times = desk.times
    val above = lineOf(type.label)
    val below = lineOf(type.small)
    if (line == null) return Box(Modifier.height(above + 16.dp + below).has(here, "Loading")) { Words(if (s.tuning != null) "Loading" else "", style = type.small, color = tones.overInk2) }
    val hue = line.part(at)?.hue.orEmpty()
    val passed = if (live) tones.bar(hue).mark else tones.ink1
    val edge = if (live && (s.place.live?.ends ?: 0L) == 0L) s.place.edge else null
    val parts = s.film?.parts.orEmpty()
    val moment = if (live) times.clock(at.toLong()) else Say.place(at)
    val name = line.part(at)?.name.orEmpty()
    Column(Modifier.has(here, listOf(moment, name, desk.limit).filter { it.isNotEmpty() }.joinToString(", "))) {
        // Over the knob, and never over the edge of the screen.
        Layout({
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8), verticalAlignment = Alignment.CenterVertically) {
                Words(moment, style = type.label, color = tones.overInk)
                if (here || s.paused) Words(desk.limit.ifEmpty { name }, style = type.small, color = tones.overInk2)
            }
        }, Modifier.fillMaxWidth().height(above)) { all, room ->
            val it = all.first().measure(room.copy(minWidth = 0, minHeight = 0))
            layout(room.maxWidth, room.maxHeight) { it.place((room.maxWidth * line.share(at) - it.width / 2f).toInt().coerceIn(0, maxOf(0, room.maxWidth - it.width)), 0) }
        }
        val gap = 3.dp
        val dark = LocalUnder.current
        Canvas(Modifier.fillMaxWidth().height(16.dp)) {
            // The line and its knob are what is gone by: they are seen on a white picture too.
            if (dark != null) under(dark, 0f, 4.dp.toPx(), size.width, size.height - 4.dp.toPx())
            val high = (if (here) 7.dp else 5.dp).toPx()
            val top = (size.height - high) / 2
            val round = CornerRadius(high / 2)
            fun x(t: Double) = size.width * line.share(t)
            fun piece(from: Double, to: Double, color: Color) {
                val a = x(from)
                val b = x(to)
                if (b > a) drawRoundRect(color, Offset(a, top), Size(b - a, high), round)
            }
            for (p in line.parts.ifEmpty { listOf(TimeLine.Part(line.from, line.to, "")) }) {
                val cut = if (p.to < line.to) gap.toPx() / size.width * (line.to - line.from) else 0.0
                val end = p.to - cut
                piece(p.from, end, tones.track)
                if (live) piece(maxOf(p.from, line.reach), minOf(end, line.until), tones.trackHere)
                else {
                    if (s.film == null || s.film?.complete == true) piece(p.from, end, tones.trackHere)
                    for (part in parts) if (part.size == 2) piece(maxOf(p.from, part[0] * line.to), minOf(end, part[1] * line.to), tones.trackHere)
                }
                piece(p.from, minOf(end, at), passed)
            }
            if (edge != null && edge <= line.to) drawRect(tones.lamp, Offset(x(edge) - 1.dp.toPx(), 0f), Size(2.dp.toPx(), size.height))
            val knob = Offset(x(at).coerceIn(high / 2, size.width - high / 2), size.height / 2)
            drawCircle(tones.overInk, (if (here) 8.dp else 5.dp).toPx(), knob)
            if (here) drawCircle(tones.focus, 11.dp.toPx(), knob, style = androidx.compose.ui.graphics.drawscope.Stroke(2.dp.toPx()))
        }
        Row(Modifier.fillMaxWidth().height(below), Arrangement.SpaceBetween) {
            Words(if (live) times.clock(line.from.toLong()) else "0:00", style = type.small, color = tones.overInk2)
            Words(if (live) times.clock(line.to.toLong()) else "${Say.place(line.to - at)} left", style = type.small, color = tones.overInk2)
        }
    }
}

// ---- recent channels ----

private val TILE = 152.dp
private val TILE_HIGH = 88.dp

@Composable
private fun Recents(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    val tiles = desk.recents(s)
    val at = desk.over.at(BarRow.RECENTS)
    val space = look.space
    val list = rememberLazyListState()
    LaunchedEffect(at) {
        val seen = list.layoutInfo
        val it = seen.visibleItemsInfo.firstOrNull { it.index == at }
        // The one beside it is always in sight too, so that nobody wonders whether the row goes on.
        if (it == null || it.offset < 0 || it.offset + it.size > seen.viewportEndOffset - 60) list.animateScrollToItem(maxOf(0, at - 3))
        else if (at <= 1) list.animateScrollToItem(0)
    }
    val hint = remember { tv.hints("bar") }
    Column(verticalArrangement = Arrangement.spacedBy(space.s4)) {
        // The row reaches a little over its edges, so that the ring of the first tile is whole, with the dark around it over the picture, and the tile itself stands under the plate.
        LazyRow(Modifier.wider(14.dp).height(TILE_HIGH + 12.dp), list, PaddingValues(horizontal = 14.dp, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(space.s12)) {
            each(tiles, { t -> if (t is RecentTile.Of) t.card.key else t.toString() }) { i, tile ->
                when (tile) {
                    RecentTile.Guide -> WordTile(Icon.GUIDE, "Guide", i == at)
                    RecentTile.History -> WordTile(Icon.CLOCK, "History", i == at)
                    is RecentTile.Of -> RecentTileOf(desk.now(tile.card, LocalNow.current), i == at)
                }
            }
        }
        if (hint) Words(recentsHint(tiles.any { it is RecentTile.Of }, more = tv.keeping.grown || desk.buttons(s).isNotEmpty()), style = look.type.small, color = look.tones.overInk2)
    }
}

/** What the row of recent channels says of itself, the first few times. Only where a channel stands in it can one be taken out of it. */
internal fun recentsHint(channels: Boolean, more: Boolean = true) = "Up for the timeline${if (more) ", Down for more" else ""}." + if (channels) " Long press OK to remove a channel." else ""

private fun Modifier.wider(by: Dp) = layout { it, room ->
    val more = by.roundToPx()
    val made = it.measure(room.copy(minWidth = room.maxWidth + 2 * more, maxWidth = room.maxWidth + 2 * more))
    layout(room.maxWidth, made.height) { made.place(-more, 0) }
}

@Composable
private fun WordTile(icon: Icon, name: String, focus: Boolean) = Column(
    Modifier.has(focus, name).ring(focus, look.space.tube).size(76.dp, TILE_HIGH).background(if (focus) look.tones.glass3 else look.tones.glass2, RoundedCornerShape(look.space.tube)),
    Arrangement.spacedBy(look.space.s8, Alignment.CenterVertically), Alignment.CenterHorizontally,
) {
    Drawing(icon, size = 22.dp)
    Words(name, style = look.type.small)
}

/** The plate, what is on, and how much of that is over. */
@Composable
private fun RecentTileOf(card: Card, focus: Boolean) {
    val tones = look.tones
    val space = look.space
    val settings by LocalTv.current.settings.state.collectAsState()
    val now = LocalNow.current
    val bar = tones.bar(card.hue)
    val on = card.on
    Column(
        Modifier.has(focus, listOf(card.title, on?.title.orEmpty()).filter { it.isNotEmpty() }.joinToString(", ")).ring(focus, space.tube).size(TILE, TILE_HIGH).clip(RoundedCornerShape(space.tube)).background(if (focus) bar.lit else bar.wash)
            .padding(space.s8),
    ) {
        Row(Modifier.weight(1f), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
            Plate(card.title, card.logo, card.plate, card.hue, 48.dp)
            if (settings[All.Banner.recentNames]) Words(card.title, Modifier.weight(1f), look.type.cell, tones.ink1, lines = 2)
        }
        Words(if (card.lock == LockShut) "Locked" else on?.title ?: "No information", style = look.type.cell, color = if (on != null) tones.ink1 else tones.ink2)
        Box(Modifier.padding(top = 5.dp).height(3.dp)) { if (on != null && on.stop > on.start) Passed((now - on.start).toFloat() / (on.stop - on.start), bar.mark, Modifier.fillMaxWidth()) }
    }
}

// ---- the round buttons ----

@Composable
private fun Buttons(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    val buttons = desk.buttons(s)
    val at = desk.over.at(BarRow.BUTTONS)
    val space = look.space
    val hint = remember { tv.hints("buttons") }
    if (buttons.isEmpty() && !tv.keeping.grown) return
    if (buttons.isEmpty()) return Column(Modifier.padding(top = 6.dp)) {
        Round(Icon.PLUS, BUTTONS_NAME, focus = true)
        Under(BUTTONS_NAME, ROUND / 2)
    }
    Column(Modifier.padding(top = 6.dp)) {
        // Whoever wants all of them has more than fit beside each other: the row goes along with the focus, by whole buttons. None stands half over the edge of what a television shows;
        // an arrow at the side says that there is more.
        val step = with(LocalDensity.current) { (ROUND + GAP).roundToPx() }
        val wide = with(LocalDensity.current) { ROUND.roundToPx() }
        var shift by remember { mutableIntStateOf(0) }
        var seen by remember { mutableIntStateOf(Int.MAX_VALUE) }
        Box(Modifier.fillMaxWidth()) {
            Row(Modifier.fillMaxWidth().layout { it, room ->
                val made = it.measure(room.copy(minWidth = 0, maxWidth = Constraints.Infinity))
                fun whole(by: Int) = if (by <= 0) 0 else (by + step - 1) / step * step
                seen = room.maxWidth
                shift = whole(step * (at + 2) - room.maxWidth).coerceIn(0, whole(made.width - room.maxWidth))
                layout(room.maxWidth, made.height) { made.place(-shift, 0) }
            }, Arrangement.spacedBy(GAP)) {
                buttons.forEachIndexed { i, b ->
                    Box(Modifier.graphicsLayer { alpha = if (i * step >= shift && i * step + wide - shift <= seen) 1f else 0f }) {
                        Round(iconOf(b, s, desk), sayOf(b, s), i == at, on = b == MenuButton.FACTS && tv.settings.state.collectAsState().value[All.About.facts] || b == MenuButton.PRIVATE && privateIsOn(), carried = desk.over.carries == b.id)
                    }
                }
            }
            if (shift > 0) Drawing(Icon.LEFT, Modifier.align(Alignment.CenterStart).offset(x = -MORE), 14.dp, look.tones.overInk2)
            if ((buttons.size - 1) * step + wide - shift > seen) Drawing(Icon.RIGHT, Modifier.align(Alignment.CenterEnd).offset(x = MORE), 14.dp, look.tones.overInk2)
        }
        val name = buttons.getOrNull(at)?.let { sayOf(it, s) }.orEmpty()
        Under(if (desk.over.carries != null) "Move with Left or Right. Press OK to finish." else name, (ROUND + GAP) * at + ROUND / 2 - with(LocalDensity.current) { shift.toDp() })
        if (hint && tv.keeping.grown) Words("Long press OK on a button to move or hide it.", Modifier.padding(top = space.s12), look.type.small, look.tones.overInk2)
    }
}

private fun iconOf(b: MenuButton, s: TunerState, desk: WatchDesk) = when (b) {
    MenuButton.SEARCH -> Icon.SEARCH
    MenuButton.CHANNELS -> Icon.CHANNELS
    MenuButton.FAVORITE -> if (s.card?.let(desk::isFavorite) == true) Icon.STAR_ON else Icon.STAR
    MenuButton.RECORD -> if (desk.records(s) != null) Icon.STOP else Icon.RECORD
    MenuButton.SUBTITLES -> Icon.CAPTIONS
    MenuButton.SOUND -> Icon.AUDIO
    MenuButton.PICTURE -> Icon.SHAPE
    MenuButton.VERSIONS -> Icon.QUALITY
    MenuButton.SLEEP -> Icon.MOON
    MenuButton.MULTIVIEW -> Icon.TILES
    MenuButton.CORNER -> Icon.PIP
    MenuButton.OVER_APPS -> Icon.UNFULL
    MenuButton.ELSEWHERE -> Icon.OUTSIDE
    MenuButton.PRIVATE -> Icon.PRIVATE
    MenuButton.SCREENS -> Icon.CAST
    MenuButton.FACTS -> Icon.INFO
    MenuButton.RECORDINGS -> Icon.REEL
    MenuButton.MOVIES -> Icon.MOVIES
    MenuButton.SHOWS -> Icon.SHOWS
    MenuButton.SETTINGS -> Icon.SETTINGS
    MenuButton.LEAVE -> Icon.SIGN_OUT
}

/** The button's name, and after it how things stand: nobody has to open a sheet to see that the subtitles are off. */
@Composable
private fun sayOf(b: MenuButton, s: TunerState): String {
    val tv = LocalTv.current
    val desk = tv.watch
    val player by tv.player.state.collectAsState()
    val settings by tv.settings.state.collectAsState()
    return when (b) {
        MenuButton.FAVORITE -> if (s.card?.let(desk::isFavorite) == true) "Remove from favorites" else "Add to favorites"
        MenuButton.RECORD -> desk.recordSays(s)
        MenuButton.SUBTITLES -> "${b.label}: ${subtitlesNow(player)}"
        MenuButton.SOUND -> "${b.label}: ${soundNow(tv)}"
        MenuButton.PICTURE -> "${b.label}: ${settings[All.Picture.shape, keyOf(s)].label}"
        MenuButton.VERSIONS -> versionsName(s).let { name -> s.session?.takeIf { it.quality.measured && it.quality.height > 0 }?.let { "$name: ${lines(it.quality)} ${rateOf(it.rate)}".trim() } ?: name }
        MenuButton.SLEEP -> "${b.label}: ${sleepNow(desk.sleep, tallylamp.tv.box.BoxClock.now + LocalNow.current * 0, s)}"
        MenuButton.FACTS -> if (settings[All.About.facts]) "Hide playback statistics" else b.label
        MenuButton.PRIVATE -> if (privateIsOn()) "Stop watching privately" else b.label
        MenuButton.CORNER -> if (tv.pictures.small != null) "Select the small picture" else b.label
        else -> b.label
    }
}

/** A channel has feeds, a movie or a show has versions (docs/DESIGN.md, "Words"). */
internal fun versionsName(s: TunerState): String = if (s.place.live != null) "Channel feeds" else "Versions"

internal fun sleepNow(at: SleepAt, now: Long, s: TunerState): String = when (at) {
    SleepAt.Never -> "Off"
    is SleepAt.Time -> Say.left((at.until - now) / 1000.0)
    is SleepAt.End -> atTheEnd(s)
}

/** The sleep timer's choice that goes by what is on, named after what that is. */
internal fun atTheEnd(s: TunerState): String = "At the end of this" + when {
    s.place.live != null && s.place.live?.ends == 0L -> " program"
    s.session?.kind == "episode" -> " episode"
    s.session?.kind == "film" -> " movie"
    else -> ""
}

/** What a choice for this one thing alone is kept under: the channel, or the film, or the show of an episode. */
internal fun keyOf(s: TunerState): String = (s.session?.key ?: s.card?.key).orEmpty().substringBefore('/')
