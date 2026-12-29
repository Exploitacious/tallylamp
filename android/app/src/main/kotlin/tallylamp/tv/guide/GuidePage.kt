package tallylamp.tv.guide

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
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
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.SeeThroughGlass
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.goSoon
import tallylamp.tv.watch.Digits
import tallylamp.tv.watch.LineQuestion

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
    Box(Modifier.fillMaxSize().background(look.tones.over)) { SeeThroughGlass { Guide(desk) } }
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
        val heads = remember(texts, words) { HeadPainter(drawn, density, words, texts, desk.over) }
        Box(
            Modifier.offset(left, top).fillMaxWidth().padding(end = left + space.gutterX + if (window) space.pictureWidth + space.s24 else 0.dp).height(head)
                // Under the menu there would be ends of words.
                .graphicsLayer { alpha = if (desk.on == On.MENU || desk.bare) 0f else 1f }.drawn(desk.head, { heads.says(desk) }) {
                    with(heads) { paint(desk) }
                    texts.owes
                },
        )
        if (window) Window(desk, Modifier.align(Alignment.TopEnd).padding(top = top, end = space.gutterX).size(space.pictureWidth, space.pictureHeight))

        // ---- the grid ----
        val rows = settings[All.Guide.rows]
        val painter = remember(texts, words, settings) { GridPainter(drawn, settings, density, words, texts, desk.room.logos(), desk.over) }
        // The groups come in at the left of the channels, as they do over the picture: whoever goes through the groups looks for a channel by its name. The hours give the room.
        val aside = (desk.on == On.GROUPS || desk.on == On.MENU) && !desk.bare
        SideEffect { desk.narrows(aside) }
        val groupsAt = left - 4.dp
        val gridAt = if (aside) groupsAt + GROUPS_WIDE + 6.dp else left
        // With every group switched off the rows of the last one would stand there under no name.
        if (!desk.bare) Box(
            Modifier.fillMaxSize().padding(start = gridAt, end = space.gutterX, top = gridTop, bottom = space.gutterY).graphicsLayer().drawn(desk.cells, { gridSays(desk) }) { millis ->
                painter.size(desk.grid, size, rows)
                val fast = desk.fast
                texts.allow(if (fast) FEW else Int.MAX_VALUE)
                val more = desk.grid.step(millis, still)
                with(painter) { paint(desk.grid, desk, fast, more) }
                more || fast || texts.owes || painter.slides && !still
            },
        )
        Nothing(desk, Modifier.align(Alignment.BottomCenter).padding(bottom = 140.dp))
        if (aside) Groups(desk, texts, settings[All.Channels.counts], still, Modifier.offset(groupsAt, gridTop).padding(bottom = gridTop + space.gutterY - 6.dp).underTheMenu(desk))
        ProgramsPanel(desk, texts, words, settings, Modifier.align(Alignment.TopEnd).padding(top = gridTop, end = space.gutterX, bottom = space.gutterY - 6.dp))
        Aside(desk)
        // Over the picture the page that shows it has these already.
        if (!desk.over) Digits(desk.room.hub.onAir().value)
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
    if (desk.bare) return AllHidden(desk, modifier)
    val say = desk.empty ?: return
    Words(say, modifier.width(420.dp), color = look.tones.ink2, lines = 3, align = TextAlign.Center)
}

/** The groups are wider than the menu that comes over them, and would stick out beside it as a column of loose numbers. */
internal fun Modifier.underTheMenu(desk: GuideDesk) = graphicsLayer { alpha = if (desk.on == On.MENU) 0f else 1f }

/** Every group is switched off: the one thing to do about it, under the ring. Left opens the menu, as it does beside the groups. */
@Composable
private fun AllHidden(desk: GuideDesk, modifier: Modifier) {
    val memory = LocalFocusMemory.current
    if (desk.on == On.BARE && !desk.tv.sheets.any) LaunchedEffect(Unit) { memory?.goSoon(BARE) }
    Column(modifier.width(420.dp), Arrangement.spacedBy(look.space.s16), Alignment.CenterHorizontally) {
        Words("All channel groups are hidden.", color = look.tones.ink2, lines = 2, align = TextAlign.Center)
        Button(SHOW_GROUPS, { desk.sheet("groups") { GroupsSheet(desk) } }, Modifier.focusName(BARE, begins = true).onPreviewKeyEvent { e ->
            if (e.key != Key.DirectionLeft) return@onPreviewKeyEvent false
            if (e.type == KeyEventType.KeyDown) desk.menuAside()
            true
        })
    }
}

private const val BARE = "bare"

/** Laid out again only this often in one frame while a key is held, so that no frame waits for words nobody can read yet. */
internal const val FEW = 24

private fun gridSays(desk: GuideDesk): String {
    val c = desk.grid.channel ?: return "Guide"
    return "Guide, " + saysOf(c, desk.grid.here.program)
}

/** The picture goes on in its window. Where nothing is on, the window says so instead of being a hole. */
@Composable
private fun Window(desk: GuideDesk, modifier: Modifier) {
    val s by LocalHub.current.onAir()
    if (s.card != null && s.phase != Phase.IDLE) return SmallPicture(modifier)
    val shape = RoundedCornerShape(look.space.tubeLarge)
    Box(modifier.background(look.tones.glass1, shape).border(1.dp, look.tones.line, shape), Alignment.Center) { if (desk.editing == null && desk.empty == null && !desk.bare) Words("Press OK to watch", color = look.tones.ink3) }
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
    ) { if (desk.groups.isEmpty() && !desk.bare) NoGroups(desk, shape) }
}

/** In a column that has nothing to list: that the groups are on their way, or why they did not come. What OK presses then is lit, as a group would be. */
@Composable
private fun NoGroups(desk: GuideDesk, shape: RoundedCornerShape) {
    val no = desk.room.noGroups
    Column(Modifier.padding(look.space.s8), Arrangement.spacedBy(look.space.s8)) {
        Words(no?.say ?: "Loading groups", Modifier.padding(horizontal = look.space.s8), look.type.small, look.tones.ink2, lines = 8)
        val here = desk.on == On.GROUPS
        if (no != null) Words("Try again", Modifier.fillMaxWidth().background(if (here) look.tones.focus else look.tones.glass3, shape).padding(look.space.s8), look.type.label, if (here) look.tones.onFocus else look.tones.ink1)
    }
}

/**
 * The menu of the app over the groups, and Undo at the foot of the page: these two have focus as everywhere, and give the keys back to the grid. The menu lies over what is there, and moves
 * nothing aside: with the groups and the menu both beside it the grid had room for three letters of a name.
 */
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
        }) { MainRail(Page.Guide, onBack = desk::fromMenu, onHere = desk::toGrid) }
        // Until it has it, and not only until somebody took it: as the menu comes, Android may give focus to whoever stands at its top.
        LaunchedEffect(Unit) { for (n in 0 until 30) if (memory?.last == GUIDE_ENTRY && memory.alive) break else { memory?.go(GUIDE_ENTRY); withFrameNanos { } } }
    }
    if (desk.on == On.NOTICE) {
        // The ring says where OK leads, and is drawn by what has focus (NoticeHost); the keys stay with the grid, so that the next arrow goes on in it.
        DisposableEffect(Unit) { onDispose { focus.clearFocus(force = true) } }
        LaunchedEffect(notices.held) { if (!notices.held) desk.fromNotice() }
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
        // A movie that waits has nothing to show anybody.
        if (desk.tv.running == Running.NOTHING || desk.room.hub.tuner.state.value.paused) desk.touched() else return@LaunchedEffect if (desk.over) desk.back() else desk.tv.open(Page.Watching)
    }
}

/** Somebody else has the line. It is asked here, where the channel was picked, and the grid stays as it is behind it. */
@Composable
internal fun LineAsks(tv: Tv, hub: Hub) {
    val s by hub.onAir()
    val asks = s.question != null
    LaunchedEffect(asks) {
        if (!asks) tv.sheets.close(LINE).let { return@LaunchedEffect }
        tv.sheets.show(LINE, closed = { if (hub.tuner.state.value.question != null) hub.tuner.dismiss() }) {
            LineQuestion(hub.onAir().value) { hub.tuner.dismiss() }
        }
    }
}

private const val LINE = "line"
private val GUIDE_ENTRY = "rail/${Page.Guide.id}"
internal val GROUPS_WIDE = 236.dp
