package tallylamp.tv.guide

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.pages.Page
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.look.look

/** The guide's knowledge is there from the start, so that the first look at it does not wait for a file. */
@Composable
fun KeepsGuide(hub: Hub) {
    val tv = LocalTv.current
    LaunchedEffect(hub) { GuideRoom.of(tv, hub) }
}

/**
 * The guide: what the program in focus is about, the picture that goes on, and the grid under both. It is composed when it opens and when a setting changes. A key composes nothing: it moves the cursor of
 * [GuideDesk], and what is drawn by hand is drawn again.
 */
@Composable
fun GuidePage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val room = remember(hub) { GuideRoom.of(tv, hub) }
    val desk = remember(room) { GuideDesk(tv, room, Form.PAGE) { tv.open(Page.Watching) } }
    Guide(desk)
}

/**
 * The guide over the running picture, for whoever has given a key that (Action.GUIDE_OVER). [onClose]: somebody is done with it.
 */
@Composable
fun GuideOver(onClose: () -> Unit) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val room = remember(hub) { GuideRoom.of(tv, hub) }
    val desk = remember(room) { GuideDesk(tv, room, Form.OVER, onClose) }
    Box(Modifier.fillMaxSize().background(look.tones.over)) { Guide(desk) }
}

@Composable
private fun Guide(desk: GuideDesk) {
    val tv = desk.tv
    val settings by tv.settings.state.collectAsState()
    val boot by desk.room.hub.boot.collectAsState()
    val groups = desk.room.groups
    TakesKeys(desk.place, if (desk.over) Layer.OVER else Layer.PAGE) { desk.take(it) }
    BackHandler((desk.place == null || desk.over) && !tv.sheets.any) { desk.back() }
    DisposableEffect(desk) {
        desk.enter()
        onDispose { desk.exit() }
    }
    SideEffect { desk.groups(groups) }
    LaunchedEffect(settings, boot?.prefs) { desk.adjust() }

    val space = look.space
    val window = settings[All.Guide.window] && !desk.over
    val top = space.gutterY
    val head = if (window) space.pictureHeight else 146.dp
    val gridTop = top + head + 4.dp
    val left = space.gutterX
    val density = LocalDensity.current
    val measurer = rememberTextMeasurer(0)
    val texts = remember(measurer, look, density) { Texts(measurer) }
    val words = remember(boot?.prefs?.clock24) { desk.room.words }
    val still = settings[All.Look.still]
    val drawn = look

    Box(Modifier.fillMaxSize()) {
        // ---- what it is about, and the picture ----
        val heads = remember(texts, words) { HeadPainter(drawn, density, words, texts) }
        Box(
            Modifier.offset(left, top).fillMaxWidth().padding(end = left + space.gutterX + if (window) space.pictureWidth + space.s24 else 0.dp).height(head)
                // Under the menu there would be ends of words.
                .graphicsLayer { alpha = if (desk.on == On.MENU) 0f else 1f }.drawn(desk.head, { heads.says(desk) }) {
                    with(heads) { paint(desk) }
                    texts.owes
                },
        )
        if (window) Window(desk, Modifier.align(Alignment.TopEnd).padding(top = top, end = space.gutterX).size(space.pictureWidth, space.pictureHeight))

        // ---- the grid ----
        val rows = settings[All.Guide.rows]
        val painter = remember(texts, words, settings) { GridPainter(drawn, settings, density, words, texts, desk.room.logos()) }
        Box(
            Modifier.fillMaxSize().padding(start = left, end = space.gutterX, top = gridTop, bottom = space.gutterY).graphicsLayer().drawn(desk.cells, { gridSays(desk) }) { millis ->
                painter.size(desk.grid, size, rows)
                val fast = desk.fast
                texts.allow(if (fast) FEW else Int.MAX_VALUE)
                val more = desk.grid.step(millis, still)
                with(painter) { paint(desk.grid, desk, fast, more) }
                more || fast || texts.owes || painter.slides && !still
            },
        )
        Nothing(desk, Modifier.align(Alignment.BottomCenter).padding(bottom = 140.dp))
        if (desk.on == On.GROUPS || desk.on == On.MENU) Groups(desk, texts, settings[All.Channels.counts], still, Modifier.offset(if (desk.on == On.MENU) space.railWide + space.gutterX - 32.dp else left - 4.dp, gridTop).padding(bottom = gridTop + space.gutterY - 6.dp))
        ProgramsPanel(desk, texts, words, settings, Modifier.align(Alignment.TopEnd).padding(top = gridTop, end = space.gutterX, bottom = space.gutterY - 6.dp))
        Aside(desk)
        Typed(desk)
    }

    // The line of now and the minutes left go on while nobody presses anything, and at last the picture has the screen again.
    val now = LocalNow.current
    LaunchedEffect(now) { desk.again() }
    LeavesByItself(desk, settings[All.Guide.idle])
    LineAsks(tv, desk.room.hub)
}

/** A group with nothing in it, or a guide that does not come: one sentence, which says what to do where something can be done. */
@Composable
internal fun Nothing(desk: GuideDesk, modifier: Modifier = Modifier) {
    val say = desk.empty ?: return
    Words(say, modifier.width(420.dp), color = look.tones.ink2, lines = 3, align = TextAlign.Center)
}

/** Laid out again only this often in one frame while a key is held, so that no frame waits for words nobody can read yet. */
internal const val FEW = 24

private fun gridSays(desk: GuideDesk): String {
    val c = desk.grid.channel ?: return "Guide"
    return "Guide, " + saysOf(c, desk.grid.here.program)
}

/** The picture goes on in its window. Where nothing is on, the window says so instead of being a hole. */
@Composable
private fun Window(desk: GuideDesk, modifier: Modifier) {
    val s by LocalHub.current.tuner.state.collectAsState()
    if (s.card != null && s.phase != Phase.IDLE) return SmallPicture(modifier)
    val shape = RoundedCornerShape(look.space.tubeLarge)
    Box(modifier.background(look.tones.glass1, shape).border(1.dp, look.tones.line, shape), Alignment.Center) { if (desk.editing == null) Words("OK watches what is on", color = look.tones.ink3) }
}

@Composable
internal fun Groups(desk: GuideDesk, texts: Texts, counts: Boolean, still: Boolean, modifier: Modifier) {
    val density = LocalDensity.current
    val drawn = look
    val painter = remember(texts, counts) { GroupsPainter(drawn, density, texts, counts) }
    val shape = RoundedCornerShape(look.space.control)
    Box(
        modifier.width(GROUPS_WIDE).fillMaxHeight().background(look.tones.glass1, shape).border(1.dp, look.tones.line, shape).graphicsLayer()
            .drawn(desk.column, { "Groups, " + desk.groups.getOrNull(desk.roll.index)?.let { "${it.name}, ${it.count} channels" }.orEmpty() }) { millis ->
                with(painter) { paint(desk.groups, desk.roll, desk.group.id, desk.on == On.GROUPS, desk.carries, millis, still) }
            },
    )
}

/** The menu of the app beside the groups, and Undo at the foot of the page: these two have focus as everywhere, and give the keys back to the grid. */
@Composable
internal fun BoxScope.Aside(desk: GuideDesk) {
    val memory = LocalFocusMemory.current
    val notices = desk.tv.notices
    val focus = LocalFocusManager.current
    if (desk.on == On.MENU) {
        Box(Modifier.fillMaxHeight().onPreviewKeyEvent { e ->
            if (e.key != Key.DirectionRight) return@onPreviewKeyEvent false
            if (e.type == KeyEventType.KeyDown) desk.fromMenu()
            true
        }) { MainRail(Page.Guide) }
        LaunchedEffect(Unit) { for (n in 0 until 30) if (memory?.go("rail/${Page.Guide.id}") == true) break else withFrameNanos { } }
    }
    DisposableEffect(notices, desk.on) {
        notices.reachable = desk.on == On.NOTICE || desk.on == On.MENU
        onDispose { notices.reachable = true }
    }
    if (desk.on == On.NOTICE) {
        // The ring says where OK leads; the keys stay with the grid, so that the next arrow goes on in it.
        LaunchedEffect(Unit) {
            withFrameNanos { } // it can have focus from this frame on
            notices.doing.requestFocus()
        }
        DisposableEffect(Unit) { onDispose { focus.clearFocus(force = true) } }
        val gone = notices.now?.action == null
        LaunchedEffect(gone) { if (gone) desk.fromNotice() }
    }
}

/** A number as it is typed, large, with what it can become. */
@Composable
private fun BoxScope.Typed(desk: GuideDesk) {
    val s by desk.room.hub.tuner.state.collectAsState()
    val typed = s.typed ?: return
    val tones = look.tones
    Column(
        Modifier.align(Alignment.TopEnd).padding(look.space.gutterX, look.space.gutterY).width(look.space.pictureWidth).background(tones.over, RoundedCornerShape(look.space.sheet)).padding(look.space.s16),
        Arrangement.spacedBy(look.space.s4),
    ) {
        Words(typed.digits, style = look.type.digits, color = tones.overInk)
        if (typed.none) Words("No channel has this number", color = tones.overInk2)
        typed.matches.take(4).forEachIndexed { i, m ->
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
                Words("${m.number}", Modifier.width(44.dp), look.type.label, if (i == 0) tones.overInk else tones.overInk2)
                Words(m.title, style = look.type.label, color = if (i == 0) tones.overInk else tones.overInk2)
            }
        }
    }
}

/** Nobody has pressed a key for a while, and something is on: it has the whole screen again. Not while somebody is asked something or changes a list. */
@Composable
internal fun LeavesByItself(desk: GuideDesk, after: Int) = LaunchedEffect(after, desk.tv.sheets.any, desk.editing != null) {
    if (after <= 0 || desk.tv.sheets.any || desk.editing != null) return@LaunchedEffect
    desk.touched()
    while (true) {
        delay((after * 1000L - desk.idle).coerceAtLeast(200))
        if (desk.idle < after * 1000L) continue
        if (desk.tv.running == Running.NOTHING) desk.touched() else return@LaunchedEffect if (desk.over) desk.back() else desk.tv.open(Page.Watching)
    }
}

/** Somebody else has the line. It is asked here, where the channel was picked, and the grid stays as it is behind it. */
@Composable
internal fun LineAsks(tv: Tv, hub: Hub) {
    val s by hub.tuner.state.collectAsState()
    val asks = s.question != null
    LaunchedEffect(asks) {
        if (!asks) tv.sheets.close(LINE).let { return@LaunchedEffect }
        tv.sheets.show(LINE, closed = { if (hub.tuner.state.value.question != null) hub.tuner.dismiss() }) {
            val q = hub.tuner.state.collectAsState().value.question ?: return@show
            val asking = q.askingUntil != null
            QuestionSheet(
                q.conflict.title, if (asking) "Asking them. It takes 20 seconds at most." else q.conflict.body,
                if (asking) listOf(Answer("Never mind") { hub.tuner.dismiss() })
                else q.conflict.options.map { o -> Answer(if (q.armed == o.id) o.confirm else o.label, o.note, o.primary) { hub.tuner.choose(o.id) } }.ifEmpty { listOf(Answer("OK") { hub.tuner.dismiss() }) },
            )
        }
    }
}

private const val LINE = "line"
internal val GROUPS_WIDE = 236.dp
