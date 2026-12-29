package tallylamp.tv.frame

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.distinctUntilChanged
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.isStill
import tallylamp.player.PictureFrame
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Standing
import tallylamp.tv.box.Tv
import tallylamp.tv.guide.GuidePage
import tallylamp.tv.guide.KeepsGuide
import tallylamp.tv.home.HomePage
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.LocalGallery
import tallylamp.tv.kit.LocalSolid
import tallylamp.tv.kit.NoticeHost
import tallylamp.tv.kit.SheetHost
import tallylamp.tv.kit.leadsToUndo
import tallylamp.tv.library.HistoryPage
import tallylamp.tv.locks.AsksForLocked
import tallylamp.tv.locks.ClosedPage
import tallylamp.tv.locks.LockPad
import tallylamp.tv.library.MyListPage
import tallylamp.tv.look.WithLook
import tallylamp.tv.look.look
import tallylamp.tv.people.PairingPage
import tallylamp.tv.people.PeoplePage
import tallylamp.tv.pictures.PicturesPage
import tallylamp.tv.pictures.SecondGlasses
import tallylamp.tv.recordings.RecordedPage
import tallylamp.tv.recordings.RecordingsPage
import tallylamp.tv.search.SearchPage
import tallylamp.tv.settings.SettingsPage
import tallylamp.tv.titles.EventsPage
import tallylamp.tv.titles.MoviesPage
import tallylamp.tv.titles.ShowsPage
import tallylamp.tv.titles.TitlePage
import tallylamp.tv.titles.WallPage
import tallylamp.tv.watch.WatchPage

val LocalTv = staticCompositionLocalOf<Tv> { error("there is no Tv around this") }

/** The house, on every page but those that let somebody in. */
val LocalHub = staticCompositionLocalOf<Hub> { error("this screen belongs to no house yet") }

/** The time in unix seconds, which moves on every ten: for bars that say how much is over. Only what reads it is composed anew when it does. */
val LocalNow = compositionLocalOf { 0L }

/**
 * What is on, for whatever shows that and not how far it has got. The player says where it is several times a second: a page that read that would be composed at every such word, and drawn in parts,
 * although nothing on it changes. So [TunerState.place] here is good for nothing but [TunerState.program].
 */
@Composable
fun Hub.onAir(): State<TunerState> = remember(this) { tuner.state.distinctUntilChanged { a, b -> a.program == b.program && a.copy(place = b.place) == b } }.collectAsState(tuner.state.value)

/**
 * Everything on the screen, from the back to the front: the picture, the glass of the page, the page, what lies over it, and what is said in passing. A page draws no background of its own: the
 * picture may be in its corner.
 */
@Composable
fun Shell(tv: Tv, frame: PictureFrame, corner: Boolean = false) {
    val settings by tv.settings.state.collectAsState()
    val hub by tv.hub.collectAsState()
    var now by remember { mutableLongStateOf(System.currentTimeMillis() / 1000) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(10_000 - System.currentTimeMillis() % 10_000)
            now = System.currentTimeMillis() / 1000
        }
    }
    val room = remember { PictureRoom() }
    WithLook(settings) {
        CompositionLocalProvider(LocalTv provides tv, LocalPictureRoom provides room, LocalNow provides now, LocalGallery provides hub?.gallery) {
            Box(Modifier.fillMaxSize().background(androidx.compose.ui.graphics.Color.Black)) {
                val full = tv.pages.top == Page.Watching || corner
                val runs = hub?.onAir()?.value?.let { shows(it) } == true
                PictureGlass(frame, room, covered = !full && (!runs || room.rect == null))
                if (!corner) SecondGlasses(tv.pictures)
                if (!full) Box(Modifier.fillMaxSize().zIndex(1f).background(look.tones.glass0))
                if (!corner) Box(Modifier.fillMaxSize().zIndex(3f)) {
                    Everything(tv, hub)
                }
            }
        }
    }
}

/** Something is on the glass, or was a moment ago: a page has room for it as long as this is so. */
private fun shows(s: TunerState) = s.card != null && s.phase != tallylamp.core.tune.Phase.IDLE

@Composable
private fun Everything(tv: Tv, hub: Hub?) {
    val top = tv.pages.top
    val kept = rememberSaveableStateHolder()
    val updates by tv.updates.state.collectAsState()
    val standing = hub?.standing?.collectAsState()?.value
    val tooOld = standing == Standing.TooOld
    val covered = tv.sheets.any || tooOld || tv.notices.held || tv.corner.entered || tv.locks.asks != null
    BackHandler { tv.back() }

    // Every page keeps its place in its lists and what had focus, also while others lie over it; a page that is not on the way back any more keeps nothing.
    val alive = tv.pages.all.map { it.id }.toSet()
    val were = remember { HashSet<String>() }
    LaunchedEffect(alive) {
        (were - alive).forEach(kept::removeState)
        were.clear()
        were += alive
    }
    key(top.id) {
        kept.SaveableStateProvider(top.id) {
            FocusArea(Modifier.fillMaxSize().leadsToUndo(tv.notices), active = !covered, shows = top) { PageOf(top, hub) }
        }
    }
    // A sheet is opened by a page and has what a page has. A list beside a smaller picture is a page too, and that picture would be read through the sheet.
    CompositionLocalProvider(LocalSolid provides (top != Page.Watching || LocalPictureRoom.current.rect != null)) {
        if (hub != null) CompositionLocalProvider(LocalHub provides hub) { SheetHost(tv.sheets, focused = !tooOld && !tv.corner.entered && tv.locks.asks == null) } else SheetHost(tv.sheets, focused = !tooOld && !tv.corner.entered && tv.locks.asks == null)
    }
    // Each of them by itself: where holding OK in one opens another, the release of that OK is no press on the first line of the new one.
    tv.sheets.all.lastOrNull()?.let { key(it.id) { TakesKeys(null, Layer.SHEET) { false } } }
    if (tooOld) FocusArea(Modifier.fillMaxSize(), closed = true) { MustUpdate(updates) }
    if (hub != null && !tooOld) Corner(tv, hub)
    // What somebody had gone to in the corner is over: while it counted as entered the page would stay covered, with nothing under the ring.
    if (hub != null && tv.corner.entered) {
        val prompt = hub.onAir().value.prompt
        val stands = prompt?.let { !isStill(it) } ?: (tv.reminders.card?.due != null && tv.isShown)
        if (!stands) LaunchedEffect(Unit) { tv.corner.leaves() }
    }
    if (hub != null) AsksForLocked(tv, hub)
    LockPad(tv)
    // Over the full picture the bottom is the banner's. What is said in passing keeps off the pad, off the sheet on top, and off the card in the corner.
    val asked = if (tv.locks.asks != null) tv.locks.panel else tv.sheets.all.lastOrNull()?.panel
    // A card stands at the foot, and the rows beside it are where the ring mostly is by then: the sentence goes to the head. So do the buttons under several pictures.
    NoticeHost(tv.notices, top = top == Page.Watching || top == Page.Pictures || tv.corner.panel != null, over = listOfNotNull(asked, tv.corner.panel).reduceOrNull(::around))
    if (tv.settings.state.collectAsState().value[All.About.keys]) KeyPanel(tv.keys.heard, Modifier.padding(16.dp))
    LaunchedEffect(updates, top) { if (!tooOld) offersUpdate(tv, updates) }
}

@Composable
private fun PageOf(page: Page, hub: Hub?) {
    if (page == Page.Pairing || hub == null) return PairingPage()
    CompositionLocalProvider(LocalHub provides hub) {
        KeepsGuide(hub)
        when (page) {
            Page.Watching -> WatchPage()
            Page.Pictures -> PicturesPage()
            Page.Guide -> GuidePage()
            Page.Home -> HomePage()
            Page.Movies -> MoviesPage()
            Page.Shows -> ShowsPage()
            Page.Events -> EventsPage()
            is Page.Title -> TitlePage(page.key)
            is Page.Wall -> WallPage(page)
            is Page.Search -> SearchPage(page)
            Page.MyList -> MyListPage()
            is Page.History -> HistoryPage(page)
            Page.Recordings -> RecordingsPage()
            is Page.Recorded -> RecordedPage(page.show)
            is Page.Settings -> SettingsPage(page.group)
            Page.People -> PeoplePage()
            Page.Closed -> ClosedPage()
            Page.Pairing -> Unit
        }
    }
}

/** The smallest that holds both. */
private fun around(a: Rect, b: Rect) = Rect(minOf(a.left, b.left), minOf(a.top, b.top), maxOf(a.right, b.right), maxOf(a.bottom, b.bottom))
