package tallylamp.tv.titles

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.dp
import tallylamp.tv.kit.each
import tallylamp.core.browse.Episodes
import tallylamp.core.tune.Phase
import tallylamp.core.wire.EpisodeLine
import tallylamp.core.wire.Season
import tallylamp.core.wire.TitlePage
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Badges
import tallylamp.tv.cards.Form
import tallylamp.tv.cards.Head
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalTileLook
import tallylamp.tv.cards.SoftArt
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Tabs
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** What has episodes is a show, whatever word a newer house has for it. */
internal val TitlePage.isShow: Boolean get() = card.kind == "show" || seasons.isNotEmpty()

/** The seasons as tabs, and the episodes of the one that is shown in a row. Both begin where the person is; what the one with focus is about stands in the head of the page. */
@Composable
internal fun EpisodeRows(page: TitlePage, next: String?, head: Head) {
    val acts = LocalActs.current
    val marked = LocalMarked.current
    val space = look.space
    val seasons = remember(page.seasons) { Episodes.inOrder(page.seasons) }
    if (seasons.isEmpty()) return Words(if (page.pending) "Its episodes are on their way" else "The provider lists this show without any episodes.", Modifier.padding(start = space.gutterX), color = look.tones.ink2)
    // Where they were as the page opened: a mark that is made later sends nobody to another season.
    var at by rememberSaveable { mutableIntStateOf(Episodes.opensAt(seasons, next)) }
    // Whoever comes back from the picture is at the episode they have just seen, however many came by themselves or with a key after the one they had pressed.
    val memory = LocalFocusMemory.current
    val hub = LocalHub.current
    val from = remember {
        val on = hub.tuner.state.value.takeIf { it.phase != Phase.IDLE }?.let { it.session?.key ?: it.target?.key }
        on?.takeIf { k -> memory?.last.let { it == "season" || it?.startsWith("${page.card.key}/") == true } && seasons.any { s -> s.episodes.any { it.key == k } } }
    }
    remember(from) { if (from != null) at = seasons.indexOfFirst { s -> s.episodes.any { it.key == from } } }
    val season = seasons[at.coerceIn(0, seasons.lastIndex)]
    val seen = season.episodes.count { marked.seen(it.key, it.seen) }
    Column(verticalArrangement = Arrangement.spacedBy(space.s4)) {
        Row(Modifier.fillMaxWidth().padding(end = space.gutterX), Arrangement.spacedBy(space.s16), Alignment.CenterVertically) {
            Box(Modifier.weight(1f, fill = false)) {
                if (seasons.size > 1) Tabs(seasons.map(Episodes::name), at, { at = it }, Modifier.focusName("season").onFocusChanged { if (it.hasFocus) head.rests() }, side = space.gutterX - space.s12, onHold = { seasonMenu(acts, page, seasons[it]) })
                else Words(Episodes.name(season), Modifier.padding(start = space.gutterX), look.type.head)
            }
            Words(Say.many(season.episodes.size, "episode") + (if (seen == 0) "" else if (seen == season.episodes.size) ", all watched" else ", $seen watched") + if (season.line.isNotEmpty()) ". ${season.line}" else "", style = look.type.small, color = look.tones.ink2)
        }
        key(season.number) {
            val episodes = remember(season.episodes) { season.episodes.distinctBy { it.key } }
            val first = season.episodes.indexOfFirst { it.key == next }.coerceAtLeast(0)
            val state = rememberSaveable(saver = LazyListState.Saver) { LazyListState(first) }
            val begin = remember { FocusRequester() }
            fun nameOf(i: Int) = if (seasons.size == 1 && i == first) "season" else episodes[i].key
            val back = episodes.indexOfFirst { it.key == from }
            DisposableEffect(from) {
                if (back >= 0) {
                    memory?.returnsTo(nameOf(back))
                    state.requestScrollToItem(back)
                }
                onDispose { }
            }
            LazyRow(Modifier.fillMaxWidth().focusRestorer(begin).focusGroup(), state, PaddingValues(horizontal = space.gutterX, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(space.s16)) {
                each(episodes, { it.key }) { i, e ->
                    val m = (if (i == first) Modifier.focusRequester(begin) else Modifier).focusName(nameOf(i)).onFocusChanged {
                        if (it.hasFocus) head.has(Episodes.card(page, e), "${i + 1} of ${season.episodes.size}", told(page, e, marked.seen(e.key, e.seen)))
                    }
                    EpisodeTile(page, e, e.key == next, { acts.play(Episodes.card(page, e)) }, { episodeMenu(acts, page, seasons, e) }, m)
                }
            }
        }
    }
}

private fun told(page: TitlePage, e: EpisodeLine, seen: Boolean) = Head.Told(
    listOf(Say.episode(e.key), e.name).filter { it.isNotEmpty() }.joinToString("  "),
    listOfNotNull(
        page.card.title, e.runtimeMin.takeIf { it > 0 }?.let { Say.span(it * 60L) }, e.aired.takeIf { it.isNotEmpty() }?.let(Say::date), e.line.ifEmpty { null },
        e.progress?.takeIf { it.dur > it.pos && !seen }?.let { Say.left((it.dur - it.pos).toLong()) }, "Watched".takeIf { seen },
    ),
    e.plot,
)

@Composable
private fun EpisodeTile(page: TitlePage, e: EpisodeLine, next: Boolean, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier) {
    val marked = LocalMarked.current
    val tones = look.tones
    val seen = marked.seen(e.key, e.seen)
    val width = Form.WIDE.width
    val shape = RoundedCornerShape(look.space.tube)
    Column(modifier.width(width)) {
        Pressable(onPress, onHold = onHold, radius = look.space.tube, lift = true, says = "${Say.episode(e.key)} ${e.name}") {
            Box(Modifier.size(width, width * 9 / 16).clip(shape).background(tones.bar(page.card.hue).wash).border(0.5.dp, tones.line, shape)) {
                val number = @Composable { Box(Modifier.fillMaxSize(), Alignment.Center) { Words("${e.number}", style = look.type.digits, color = tones.ink2) } }
                if (e.stillId.isEmpty()) number()
                // A picture can give something away. Until the episode was watched there are only its colors.
                else if (seen || LocalTileLook.current.stills) Art(e.stillId, width, Modifier.fillMaxSize(), instead = number)
                else SoftArt(e.stillId, Modifier.fillMaxSize())
                val p = e.progress
                if (p != null && p.dur > 0 && !seen) Passed((p.pos / p.dur).toFloat(), tones.ink1, Modifier.align(Alignment.BottomStart).fillMaxWidth().padding(look.space.s8))
            }
            Badges(Episodes.card(page, e), marked, marks = false)
        }
        Words("${e.number}. ${e.name.ifEmpty { "Episode ${e.number}" }}", Modifier.padding(top = look.space.s8), look.type.label)
        Words(if (next) "Next" + (e.progress?.takeIf { it.dur > it.pos }?.let { ", ${Say.left((it.dur - it.pos).toLong())}" } ?: "") else e.runtimeMin.takeIf { it > 0 }?.let { Say.span(it * 60L) }.orEmpty(), style = look.type.small, color = if (next) tones.ink1 else tones.ink2)
    }
}

/** The menu of an episode: watching it, and marking it, everything up to it, its season or the whole show. */
private fun episodeMenu(acts: Acts, page: TitlePage, seasons: List<Season>, e: EpisodeLine) = acts.tv.sheets.show("episode") {
    acts.Around {
        val marked = LocalMarked.current
        val close: () -> Unit = { acts.tv.sheets.close("episode") }
        val card = Episodes.card(page, e)
        val seen = remember { marked.seen(e.key, e.seen) }
        val before = remember { Episodes.upTo(seasons, e.key) { marked.seen(it.key, it.seen) } }
        val name = listOf(page.card.title, Say.episode(e.key)).joinToString(" ")
        SideSheet(e.name.ifEmpty { "Episode ${e.number}" }, name) {
            val resumes = !seen && e.progress != null
            ListRow(if (resumes) "Resume" else "Play", { close(); acts.play(card) }, Modifier.focusName("e/play", begins = true), icon = Icon.PLAY)
            if (resumes) ListRow("Start over", { close(); acts.tv.watch(card.copy(play = card.play?.copy(at = 0.0))) }, Modifier.focusName("e/over"), icon = Icon.RESTART)
            acts.Others(card, close)
            Box(Modifier.height(look.space.s8))
            ListRow(if (seen) "Mark as not watched" else "Mark as watched", { close(); acts.seen(e.key, name, !seen, seen) }, Modifier.focusName("e/seen"), icon = Icon.CHECK)
            if (before.size > (if (seen) 0 else 1)) ListRow("Mark everything up to here", { close(); acts.seen(before, true, "${Say.many(before.size, "episode")} marked as watched") }, Modifier.focusName("e/before"), "${Say.many(before.size, "episode")} as watched", icon = Icon.CHECK)
            seasons.firstOrNull { it.number == e.season }?.let { MarkAll(acts, page, it, close) }
            Box(Modifier.height(look.space.s8))
            if (!e.inHouse) bring(acts, e.key, name, false, close)
        }
    }
}

private fun seasonMenu(acts: Acts, page: TitlePage, s: Season) = acts.tv.sheets.show("season") {
    acts.Around { SideSheet(Episodes.name(s), page.card.title) { MarkAll(acts, page, s, { acts.tv.sheets.close("season") }, begins = true) } }
}

/** A whole season and the whole show, as watched or not. */
@Composable
private fun MarkAll(acts: Acts, page: TitlePage, s: Season, close: () -> Unit, begins: Boolean = false) {
    val marked = LocalMarked.current
    val all = remember { s.episodes.isNotEmpty() && s.episodes.all { marked.seen(it.key, it.seen) } }
    val show = remember { page.seasons.flatMap { it.episodes }.let { e -> e.isNotEmpty() && e.all { marked.seen(it.key, it.seen) } } }
    val name = "${page.card.title}, ${Episodes.name(s).replaceFirstChar { it.lowercase() }}"
    ListRow("Mark ${Episodes.name(s).replaceFirstChar { it.lowercase() }} as ${if (all) "not watched" else "watched"}", { close(); acts.seen("${page.card.key}/${s.number}", name, !all, all) }, Modifier.focusName("s/season", begins = begins), icon = Icon.CHECK)
    ListRow("Mark the whole show as ${if (show) "not watched" else "watched"}", { close(); acts.seen(page.card.key, page.card.title, !show, show) }, Modifier.focusName("s/show"), icon = Icon.CHECK)
}
