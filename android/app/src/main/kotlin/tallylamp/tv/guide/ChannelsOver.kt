package tallylamp.tv.guide

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.toSize
import tallylamp.core.keys.Action
import tallylamp.core.settings.All
import tallylamp.core.settings.ListForm
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.SeeThroughGlass
import tallylamp.tv.look.look

/** What opens over the picture. [beside]: the picture is made smaller, so that nothing of it is covered. */
data class ListAt(val what: What = What.CHANNELS, val beside: Boolean = false) {
    enum class What { CHANNELS, GROUPS, PROGRAMS, GUIDE }

    companion object {
        /** By the action a key was given; null for one that opens no list over the picture. */
        fun of(action: Action): ListAt? = when (action) {
            Action.CHANNELS_OVER -> ListAt()
            Action.CHANNELS_BESIDE -> ListAt(beside = true)
            Action.GROUPS_OVER -> ListAt(What.GROUPS)
            Action.GROUPS_BESIDE -> ListAt(What.GROUPS, beside = true)
            Action.SCHEDULE_OVER -> ListAt(What.PROGRAMS)
            Action.SCHEDULE_BESIDE -> ListAt(What.PROGRAMS, beside = true)
            Action.GUIDE_OVER -> ListAt(What.GUIDE)
            else -> null
        }
    }
}

/**
 * The channel list over the running picture, or the whole guide over it. The page that shows the picture draws this over it and takes it away in [close]; while it is there it has the keys
 * ([Layer.OVER]). It opens on the channel that is on, in the group that was picked from. OK watches and closes, Left opens the groups, Right the programs of the channel.
 */
@Composable
fun ChannelsOver(at: ListAt, close: () -> Unit) {
    if (at.what == ListAt.What.GUIDE) return GuideOver(close)
    val tv = LocalTv.current
    val hub = LocalHub.current
    val room = remember(hub) { GuideRoom.of(tv, hub) }
    val desk = remember(room) { GuideDesk(tv, room, Form.LIST, close) }
    val settings by tv.settings.state.collectAsState()
    val boot by hub.boot.collectAsState()
    val groups = room.groups
    TakesKeys(desk.place, Layer.OVER) { desk.take(it) }
    BackHandler(!tv.sheets.any) { desk.back() } // what lies over the list goes first
    DisposableEffect(desk) {
        desk.enter()
        desk.begin(when (at.what) { ListAt.What.GROUPS -> On.GROUPS; ListAt.What.PROGRAMS -> On.PROGRAMS; else -> On.GRID })
        onDispose { desk.exit() }
    }
    SideEffect { desk.groups(groups) }
    LaunchedEffect(settings, boot?.prefs) { desk.adjust() }

    val space = look.space
    val drawn = look
    val density = LocalDensity.current
    val measurer = rememberTextMeasurer(0)
    val texts = remember(measurer, look, density) { Texts(measurer) }
    val words = remember(boot?.prefs?.clock24) { room.words }
    val still = settings[All.Look.still]
    val small = at.beside || settings[All.Banner.listForm] == ListForm.BESIDE
    val plot = settings[All.Banner.listPlot]
    val painter = remember(texts, settings, small) { ChannelsPainter(drawn, density, texts, room.logos(), plot && !small, over = !small) }
    val move = look.move
    val comes = remember { Animatable(if (move.still) 1f else 0f) }
    LaunchedEffect(Unit) { comes.animateTo(1f, move.calm()) }
    val grouped = (desk.on == On.GROUPS || desk.on == On.MENU) && !desk.bare
    // The groups come in at the left of the channels and move them out of the way. The menu of the app lies over the groups.
    val before = space.gutterX - 8.dp
    val left = if (grouped) before + GROUPS_WIDE else 0.dp

    Box(Modifier.fillMaxSize()) {
        if (small) Beside()
        Box(Modifier.fillMaxSize().graphicsLayer { alpha = comes.value; translationX = (comes.value - 1) * 24.dp.toPx() }) {
            // It begins at the very edge of the screen and keeps what is in it inside of what a television shows.
            Box(Modifier.offset(left).fillMaxHeight().width(LIST_WIDE + space.gutterX - 24.dp).background(if (small) look.tones.glass1 else look.tones.over).padding(start = if (grouped) 0.dp else space.gutterX - 24.dp, top = space.gutterY - 8.dp, bottom = space.gutterY - 8.dp)) {
                Box(
                    Modifier.fillMaxSize().graphicsLayer().drawn(desk.cells, { listSays(desk) }) { millis -> !desk.bare && with(painter) { paint(desk, millis, still) } },
                )
                SeeThroughGlass(if (small) look.tones.glass1 else look.tones.over) { Nothing(desk, Modifier.align(Alignment.Center).padding(horizontal = space.s24)) }
            }
            if (grouped) Groups(desk, texts, settings[All.Channels.counts], still, Modifier.offset(before).padding(vertical = space.gutterY - 8.dp).underTheMenu(desk))
            ProgramsPanel(desk, texts, words, settings, Modifier.offset(left + LIST_WIDE + space.gutterX - 16.dp).padding(vertical = space.gutterY - 8.dp))
            // Under the smaller picture, where there is room for all of it; the programs of a channel and the groups take that place when they are there.
            if (small && plot && !grouped && desk.on != On.PROGRAMS && !settings[All.Banner.listPrograms]) {
                val heads = remember(texts, words) { HeadPainter(drawn, density, words, texts) }
                Box(
                    Modifier.align(Alignment.TopEnd).padding(top = space.gutterY + WINDOW_WIDE * 9 / 16 + space.s16, end = space.gutterX).width(WINDOW_WIDE).fillMaxHeight().graphicsLayer()
                        .drawn(desk.head, { heads.says(desk) }) {
                            with(heads) { paint(desk) }
                            texts.owes
                        },
                )
            }
        }
        Aside(desk)
    }
    val now = LocalNow.current
    LaunchedEffect(now) { desk.again() }
    LeavesByItself(desk, settings[All.Banner.panel])
}

private fun listSays(desk: GuideDesk): String {
    val c = desk.grid.channel ?: return "${desk.group.name}, channels"
    return "${desk.group.name}, " + saysOf(c, desk.grid.here.program)
}

/** The page's glass around a smaller picture, for whoever wants to see all of it while they look for another channel. */
@Composable
private fun Beside() {
    val space = look.space
    val back = look.tones.glass0
    var hole by remember { mutableStateOf(Rect.Zero) }
    Box(Modifier.fillMaxSize().drawBehind {
        drawRect(back, Offset.Zero, Size(size.width, hole.top))
        drawRect(back, Offset(0f, hole.bottom), Size(size.width, size.height - hole.bottom))
        drawRect(back, Offset(0f, hole.top), Size(hole.left, hole.height))
        drawRect(back, Offset(hole.right, hole.top), Size(size.width - hole.right, hole.height))
    }) {
        SmallPicture(Modifier.align(Alignment.TopEnd).padding(top = space.gutterY, end = space.gutterX).size(WINDOW_WIDE, WINDOW_WIDE * 9 / 16).onGloballyPositioned { hole = Rect(it.positionInRoot(), it.size.toSize()) })
    }
}

private val LIST_WIDE = 372.dp
private val WINDOW_WIDE = 500.dp
