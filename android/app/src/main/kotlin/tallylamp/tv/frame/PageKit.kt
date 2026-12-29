package tallylamp.tv.frame

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import tallylamp.core.keep.words
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Line
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.LampState
import tallylamp.tv.kit.Place
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Rail
import tallylamp.tv.kit.SeeThroughGlass
import tallylamp.tv.kit.SevenBars
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.rememberBars
import tallylamp.tv.box.BoxClock
import tallylamp.core.words.Say
import tallylamp.tv.look.look
import tallylamp.tv.play.isOnlyHeard

/** Two entries of the menu, whose names tests go by. */
internal const val GUIDE_NAME = "Guide"
internal const val WATCHLIST_NAME = "Watchlist"

/** The menu at the side, with where it leads. Every page but the full picture has it. */
@Composable
fun MainRail(at: Page, modifier: Modifier = Modifier, onBack: (() -> Unit)? = null, onHere: (() -> Unit)? = null) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val line by hub.line.collectAsState()
    val settings by tv.settings.state.collectAsState()
    val titles = settings[All.Titles.shown]
    val places = listOfNotNull(
        Place("search", "Search", Icon.SEARCH) { tv.open(Page.Search()) },
        Place("home", "Home", Icon.HOME) { tv.open(Page.Home) },
        Place("guide", GUIDE_NAME, Icon.GUIDE) { tv.open(Page.Guide) },
        Place("events", "Events", Icon.EVENTS) { tv.open(Page.Events) },
        if (titles) Place("movies", "Movies", Icon.MOVIES) { tv.open(Page.Movies) } else null,
        if (titles) Place("shows", "Shows", Icon.SHOWS) { tv.open(Page.Shows) } else null,
        Place("recordings", "Recordings", Icon.RECORD) { tv.open(Page.Recordings) },
        Place("my-list", WATCHLIST_NAME, Icon.LIBRARY) { tv.open(Page.MyList) },
        Place("settings", "Settings", Icon.SETTINGS) { tv.open(Page.Settings()) },
    )
    val words = line?.words(tv.keeping.says, LocalNow.current).orEmpty()
    Rail(places, at.id, modifier, boot?.profile, { tv.open(Page.People) }, lampOf(line), words, onLamp = { if (words.isNotEmpty()) tv.notices.say(words) }, onBack = onBack, onHere = onHere,
        holds = if (boot?.screen?.private == true) Place("private", "Private. OK turns it off", Icon.PRIVATE) { hub.togglePrivate() } else null)
}

fun lampOf(line: Line?): LampState = when {
    line == null || line.state == "unknown" -> LampState.UNKNOWN
    line.taken?.waiting == true -> LampState.ASKING
    line.state == "busy" -> LampState.ON
    else -> LampState.FREE
}

/** A page as most are: the menu at the left, the title and the small picture on top, and under them what the page has. */
@Composable
fun PageFrame(page: Page, title: String, sub: String = "", content: @Composable ColumnScope.() -> Unit) = Box(Modifier.fillMaxSize()) {
    val space = look.space
    Column(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32, top = space.gutterY)) {
        Row(Modifier.fillMaxWidth().padding(start = space.s24, end = space.gutterX), Arrangement.SpaceBetween) {
            Column(Modifier.weight(1f)) {
                Words(title, style = look.type.title)
                if (sub.isNotEmpty()) Words(sub, color = look.tones.ink2)
            }
            SmallPicture(Modifier.size(space.pictureWidth * 0.62f, space.pictureHeight * 0.62f))
        }
        content()
    }
    MainRail(page) // over the page: it opens without moving anything
}

/**
 * The picture in the corner of a page while something is on, and nothing at all when nothing is. While a channel is on its way the last picture stays, and its name stands over it with the bars that
 * fill. [around]: as for [PictureSlot].
 */
@Composable
fun SmallPicture(modifier: Modifier = Modifier, around: androidx.compose.ui.graphics.Color? = look.tones.glass0) {
    val hub = LocalHub.current
    val s by hub.onAir()
    if (s.card == null || s.phase == Phase.IDLE) return // no room for what is not there (a page that keeps its place says so itself)
    val tv = LocalTv.current
    val heard by remember(tv) { tv.player.state.map { it.isOnlyHeard }.distinctUntilChanged() }.collectAsState(tv.player.state.value.isOnlyHeard)
    PictureSlot(modifier, around = around) {
        val tuning = s.tuning
        if (heard && tuning == null) s.card?.let { c -> Box(Modifier.fillMaxSize().background(look.tones.glass1), Alignment.Center) { Plate(c.title, c.logo, c.plate, c.hue, 96.dp) } } // a radio has nothing to show but its name
        // Of an episode the number first, so that it is seen at once which one; the name of the show may take a second line rather than be cut.
        val name = (s.passing ?: s.card)?.let { c -> listOf(Say.episode(c.key), LocalTv.current.keeping.says.called(c)).filter { it.isNotEmpty() }.joinToString("  ") }.orEmpty()
        val say = s.waiting ?: s.trouble?.say ?: if (s.paused && tuning == null) "Paused" else null
        if (tuning != null || s.passing != null || say != null) Column(Modifier.align(Alignment.BottomStart).fillMaxWidth().background(look.tones.over).padding(look.space.s8), Arrangement.spacedBy(look.space.s4)) {
            SeeThroughGlass {
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8), verticalAlignment = Alignment.CenterVertically) {
                    Words(name, Modifier.weight(1f, fill = false), look.type.small, look.tones.overInk, lines = 2)
                    if (tuning != null) SevenBars(rememberBars(tuning) { BoxClock.now }, width = 5.dp, height = 9.dp)
                }
                if (say != null) Words(say, style = look.type.small, color = look.tones.overInk2, lines = 2)
            }
        }
    }
}
