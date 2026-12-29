package tallylamp.tv.pictures

import android.view.ViewGroup
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.layout
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.zIndex
import kotlinx.coroutines.delay
import tallylamp.tv.frame.LocalNow
import tallylamp.core.words.Say
import tallylamp.core.keys.Place
import tallylamp.core.pictures.LastSet
import tallylamp.core.pictures.Spot
import tallylamp.core.pictures.Tiles
import tallylamp.core.settings.All
import tallylamp.core.settings.Corner
import tallylamp.core.settings.Edge
import tallylamp.core.tune.Phase
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.Shows
import tallylamp.tv.recordings.here
import tallylamp.tv.box.BoxClock
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalPictureRoom
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.PictureSlot
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.LampState
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.SeeThroughGlass
import tallylamp.tv.kit.SevenBars
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.rememberBars
import tallylamp.tv.kit.ring
import tallylamp.tv.look.look
import tallylamp.tv.watch.has

/**
 * The surfaces of the pictures beside the large one, over its own. Each is where a page has room for it ([Picture] has a room of its own, as the large one has); one that nobody sees stands outside of the screen, because a surface
 * that is taken away is black when it is back.
 */
@Composable
internal fun SecondGlasses(desk: PicturesDesk) {
    val lies = LocalPictureRoom.current.lies.values.toList()
    for (p in desk.seconds) key(p.id) {
        SideEffect { p.glass.frame.keeps(lies) }
        AndroidView(
            { p.glass.frame.also { (it.parent as? ViewGroup)?.removeView(it) } },
            Modifier.zIndex(if (desk.covers === p) 2.6f else 2.4f).layout { measurable, all ->
                val whole = IntRect(IntOffset.Zero, IntSize(all.maxWidth, all.maxHeight))
                val at = if (desk.covers === p) whole else p.room.rect ?: IntRect(IntOffset(all.maxWidth, 0), IntSize(all.maxWidth / 4, all.maxHeight / 4))
                val it = measurable.measure(Constraints.fixed(at.width.coerceAtLeast(1), at.height.coerceAtLeast(1)))
                layout(all.maxWidth, all.maxHeight) { it.place(at.topLeft) }
            }.then(Modifier.fillMaxSize()),
        )
    }
}

/** Room for one of them, whichever it is. */
@Composable
private fun RoomFor(p: Picture, modifier: Modifier, radius: Dp, content: @Composable BoxScope.() -> Unit) {
    if (p is SecondPicture) CompositionLocalProvider(LocalPictureRoom provides p.room) { PictureSlot(modifier, radius, content = content) } else PictureSlot(modifier, radius, content = content)
}

/** Several pictures beside each other on the glass, each with its name under it. What a key does here is [PicturesDesk.takes]. */
@Composable
fun PicturesPage() {
    val tv = LocalTv.current
    val desk = tv.pictures
    TakesKeys(Place.MULTIVIEW) { desk.takes(it) }
    val space = look.space
    BoxWithConstraints(Modifier.fillMaxSize().padding(horizontal = space.gutterX, vertical = space.gutterY)) {
        val wide = maxWidth.value
        val high = maxHeight.value
        SideEffect { desk.room = wide to high }
        val all = desk.all
        val a = Tiles.of(all.size.coerceIn(1, Tiles.MOST), desk.large?.let { all.indexOf(it).takeIf { i -> i >= 0 } }, wide, high)
        all.zip(a.spots).forEachIndexed { i, (p, s) -> key(p.id) { TileOf(p, s, desk.ring == Ringed.On(i)) } }
        a.more?.let { AddTile(it, desk.ring == Ringed.More) }
        if (desk.offersMore || desk.offersLast) Column(
            Modifier.fillMaxWidth().offset(y = a.spots.maxOf { it.y + it.height }.dp + 36.dp), Arrangement.spacedBy(space.s12), Alignment.CenterHorizontally,
        ) {
            if (desk.offersMore) Pill(Icon.PLUS, "Add a picture", desk.ring == Ringed.More)
            if (desk.offersLast) Pill(Icon.REFRESH, "Same as last time", desk.ring == Ringed.LastTime, LastSet.say(desk.lastTime))
        }
        val hint = remember { tv.hints("pictures") }
        if (hint && a.spots.all { it.y > 60 }) Words("OK for full screen. Long press OK for options. Back to watch one.", Modifier.align(Alignment.TopCenter), look.type.small, look.tones.ink2)
    }
}

/** A button of the page, which has no focus of Compose: the ring is the desk's. [note]: lines beside its name, each whole where four of them fit under the pictures. */
@Composable
private fun Pill(icon: Icon, says: String, focus: Boolean, note: String = "") {
    val tones = look.tones
    Row(
        Modifier.widthIn(max = 720.dp).has(focus, if (note.isEmpty()) says else "$says: $note").ring(focus, look.space.control).background(if (focus) tones.glass3 else tones.glass2, RoundedCornerShape(look.space.control))
            .heightIn(min = look.space.controlHeight).padding(horizontal = look.space.s16, vertical = if (note.isEmpty()) 0.dp else look.space.s4),
        Arrangement.spacedBy(look.space.s8), Alignment.CenterVertically,
    ) {
        Drawing(icon, size = 18.dp)
        Words(says, style = look.type.label)
        if (note.isNotEmpty()) Column(Modifier.padding(start = look.space.s8)) { note.lines().forEach { Words(it, style = look.type.small, color = tones.ink2) } }
    }
}

@Composable
private fun AddTile(at: Spot, focus: Boolean) {
    val tones = look.tones
    val radius = look.space.tubeLarge
    Box(
        Modifier.offset(at.x.dp, at.y.dp).size(at.width.dp, at.height.dp).has(focus, "Add a picture").ring(focus, radius).background(if (focus) tones.glass2 else tones.glass1, RoundedCornerShape(radius)), Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
            Drawing(Icon.PLUS, size = 26.dp, color = if (focus) tones.ink1 else tones.ink3)
            Words("Add a picture", style = look.type.label, color = if (focus) tones.ink1 else tones.ink2)
        }
    }
}

@Composable
private fun TileOf(p: Picture, at: Spot, focus: Boolean) {
    val desk = LocalTv.current.pictures
    val s by p.tuner.state.collectAsState()
    val card = s.card ?: p.card
    val heard = (desk.heard ?: desk.all.firstOrNull { it.main }) === p
    // Of a recording that goes by its channel its day and hour stand beside the name, and "on now" says nothing of it.
    val on = card?.takeIf(Say::byChannel)?.let { LocalTv.current.keeping.says.under(it, LocalNow.current) } ?: s.program?.t ?: card?.on?.title ?: card?.sub.orEmpty()
    val name = card?.title.orEmpty()
    val says = listOf(name, on, if (heard && desk.several) "audio on" else "", if (s.paused) "paused" else "").filter { it.isNotEmpty() }.joinToString(", ")
    Column(Modifier.offset(at.x.dp, at.y.dp).width(at.width.dp)) {
        RoomFor(p, Modifier.size(at.width.dp, at.height.dp).has(focus, says).ring(focus, look.space.tubeLarge), look.space.tubeLarge) { Coming(s, card?.title.orEmpty(), card?.logo.orEmpty(), card?.plate.orEmpty(), card?.hue.orEmpty()) }
        Row(Modifier.fillMaxWidth().heightIn(min = 24.dp).padding(start = look.space.s4, top = 5.dp), Arrangement.spacedBy(look.space.s8), Alignment.CenterVertically) {
            if (heard && desk.several) {
                Lamp(LampState.ON, size = 9.dp)
                Drawing(Icon.VOLUME, size = 14.dp, color = look.tones.ink1)
            }
            Words(name, style = look.type.label, color = if (focus) look.tones.ink1 else look.tones.ink2)
            if (on.isNotEmpty() && on != name) Words(on, Modifier.weight(1f, fill = false), look.type.small, look.tones.ink2)
        }
    }
}

/** While there is no picture yet it says what is coming, and one that stands says why. */
@Composable
private fun BoxScope.Coming(s: TunerState, name: String, logo: String, plate: String, hue: String) {
    val tones = look.tones
    val tuning = s.tuning
    var long by remember(tuning?.since) { mutableStateOf(false) }
    LaunchedEffect(tuning?.since) {
        delay(300) // a change of places is over before that
        long = true
    }
    if (tuning != null && long && !tuning.again) Column(Modifier.fillMaxSize().background(tones.bar(hue).wash, RoundedCornerShape(look.space.tubeLarge)), Arrangement.spacedBy(look.space.s12, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Plate(name, logo, plate, hue, 96.dp)
        SevenBars(rememberBars(tuning) { BoxClock.now })
    }
    if (s.shut != null) return // the pad over it says so
    val say = s.waiting ?: s.trouble?.say ?: s.question?.conflict?.here(LocalTv.current.keeping.says, System.currentTimeMillis() / 1000)?.title ?: if (s.paused && tuning == null) "Paused" else if (s.phase == Phase.ENDED) "Ended" else return
    Row(Modifier.align(Alignment.BottomStart).padding(look.space.s8).background(tones.over, RoundedCornerShape(look.space.control)).padding(horizontal = look.space.s8, vertical = look.space.s4), Arrangement.spacedBy(look.space.s4), Alignment.CenterVertically) {
        if (s.paused && s.waiting == null) Drawing(Icon.PAUSE, size = 12.dp, color = tones.overInk)
        SeeThroughGlass { Words(say, style = look.type.small, color = tones.overInk, lines = 2) }
    }
}

// ---- the small one, over the full picture ----

/** The case around the small picture: a surface has square corners, and here there is no glass around it that could be drawn over them. */
private val CASE = 5.dp

/** A small picture in a corner of the full one, like a set of its own that stands there. It makes way for what lies along the edge it stands at. */
@Composable
internal fun BoxScope.SmallOver() {
    val tv = LocalTv.current
    val desk = tv.pictures
    val p = desk.small ?: return
    val settings by tv.settings.state.collectAsState()
    val s by p.tuner.state.collectAsState()
    if (desk.entered) TakesKeys(Place.MULTIVIEW, Layer.OVER) { desk.takesSmall(it) }
    val at = settings[All.Picture.besideAt]
    val wide = if (settings[All.Picture.besideLarge]) 352.dp else 256.dp
    val low = at == Corner.BOTTOM_LEFT || at == Corner.BOTTOM_RIGHT
    val lies = tv.watch.over.shows
    // The banner and the bar lie along one edge: what stands in a corner there stands above them, or below.
    val away = if (lies != Shows.NOTHING && low == (lies == Shows.BAR || settings[All.Banner.edge] == Edge.BOTTOM)) if (lies == Shows.BAR) BAR else BANNER else 0.dp
    val side = when (at) {
        Corner.TOP_LEFT -> Alignment.TopStart
        Corner.BOTTOM_LEFT -> Alignment.BottomStart
        Corner.BOTTOM_RIGHT -> Alignment.BottomEnd
        else -> Alignment.TopEnd
    }
    val tones = look.tones
    val case = look.space.tube + CASE
    // Under a sheet, which lies at the right, it would show through between the sheet's own words: it is there again when that is closed.
    if (tv.sheets.any && (side == Alignment.TopEnd || side == Alignment.BottomEnd)) return
    val name = (s.card ?: p.card)?.title.orEmpty()
    val heard = desk.heard === p
    // Its name is there while it comes, and while somebody is at it.
    var fresh by remember(name) { mutableStateOf(true) }
    LaunchedEffect(name, s.tuning == null) {
        if (s.tuning != null) return@LaunchedEffect
        delay(4000)
        fresh = false
    }
    val hint = remember(desk.entered) { desk.entered && tv.hints("small") }
    Box(
        Modifier.align(side).padding(horizontal = look.space.gutterX - CASE, vertical = look.space.gutterY - CASE).padding(top = if (low) 0.dp else away, bottom = if (low) away else 0.dp)
            .has(desk.entered, "Small picture: $name${if (heard) ", audio on" else ""}").ring(desk.entered, case)
            .drawBehind {
                val inside = CASE.toPx()
                val body = Path().apply {
                    fillType = PathFillType.EvenOdd
                    addRoundRect(RoundRect(0f, 0f, size.width, size.height, CornerRadius(case.toPx())))
                    addRect(Rect(inside, inside, size.width - inside, size.height - inside))
                }
                drawPath(body, tones.glass0)
                drawRoundRect(tones.lineStrong, Offset.Zero, Size(size.width, size.height), CornerRadius(case.toPx()), Stroke(1.dp.toPx()))
            }.padding(CASE),
    ) {
        RoomFor(p, Modifier.size(wide, wide * 9 / 16), look.space.tube) {
            Coming(s, name, (s.card ?: p.card)?.logo.orEmpty(), (s.card ?: p.card)?.plate.orEmpty(), (s.card ?: p.card)?.hue.orEmpty())
            if (heard) Row(Modifier.align(Alignment.TopStart).padding(look.space.s8).background(tones.over, RoundedCornerShape(look.space.control)).padding(horizontal = 6.dp, vertical = look.space.s4), Arrangement.spacedBy(look.space.s4), Alignment.CenterVertically) {
                Lamp(LampState.ON, size = 9.dp)
                Drawing(Icon.VOLUME, size = 13.dp, color = tones.overInk)
            }
            val stands = s.waiting != null || s.trouble != null && s.shut == null || s.paused && s.tuning == null
            // A sheet's glass over the picture is see-through: what stands in the corner under one would be read through the sheet's own words.
            if (!tv.sheets.any && ((desk.entered || fresh) && !stands || hint)) Column(Modifier.align(Alignment.BottomStart).fillMaxWidth().background(tones.over, RoundedCornerShape(bottomStart = look.space.tube, bottomEnd = look.space.tube)).padding(horizontal = look.space.s8, vertical = look.space.s4)) {
                SeeThroughGlass {
                    Words(name, style = look.type.small, color = tones.overInk)
                    if (hint) Words("Arrows move it. OK swaps. Long press OK for options.", style = look.type.small, color = tones.overInk2, lines = 2)
                }
            }
        }
    }
}

/** How much the banner and the bar take of the edge they lie at. */
private val BANNER = 168.dp
private val BAR = 306.dp
