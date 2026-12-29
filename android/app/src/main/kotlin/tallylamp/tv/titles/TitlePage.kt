package tallylamp.tv.titles

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.browse.Do
import tallylamp.core.browse.Episodes
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Menus
import tallylamp.core.browse.id
import tallylamp.core.browse.versionNotes
import tallylamp.core.house.Failed
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.Row as Shelved
import tallylamp.core.wire.Target
import tallylamp.core.wire.TitlePage as Told
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Blank
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.CardHead
import tallylamp.tv.cards.CardRow
import tallylamp.tv.cards.Facts
import tallylamp.tv.cards.Head
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.Scene
import tallylamp.tv.cards.Stack
import tallylamp.tv.cards.StackRow
import tallylamp.tv.cards.StagePicture
import tallylamp.tv.cards.iconOf
import tallylamp.tv.cards.stackOf
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.leavesOut
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.IconButton
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/**
 * One film or show: its picture, its facts, the copy that will play, and the button that matters with the focus on it. Under that the episodes by season, who is in it, when it is on TV, and
 * what is like it. What its tile has shown is there in the first frame; the rest finds its place as it comes.
 */
@Composable
fun TitlePage(key: String) = Browsing { TheTitle(key) }

@Composable
private fun TheTitle(key: String) {
    val acts = LocalActs.current
    val marked = LocalMarked.current
    val asked = acts.catalogue.title(key)
    val page = asked.now()
    val no = asked.why()
    val head = remember { Head() }
    // The house says when the rest is here. It is asked as well, for the word that was lost with the network.
    LaunchedEffect(page?.pending, page?.looking) {
        for (n in 0 until 20) {
            if (page?.pending != true && page?.looking != true) break
            delay(if (page.pending) 4000 else 15_000)
            asked.stale()
        }
    }
    val card = page?.card ?: acts.catalogue.card(key)
    if (page == null && no != null) return NotHere(key, no!!) { asked.stale() }

    val next = page?.let { Episodes.primary(it) { k, was -> marked.seen(k, was) } }?.takeIf { it.target.at == null }?.episode
    val rows = mutableListOf<StackRow>()
    if (page != null) {
        if (page.isShow) rows += StackRow("episodes", "season") { EpisodeRows(page, next, head) }
        val people = page.title.cast.distinct().take(20) + listOfNotNull(page.title.director.ifEmpty { null })
        if (people.isNotEmpty()) rows += StackRow("people", "people/0") { People(page, head) }
        if (page.onTv.isNotEmpty()) rows += stackOf(listOf(Shelved("on-tv", "On TV", "airing", page.onTv)), head, false)
        for (r in page.more) if (r.cards.isNotEmpty()) rows += StackRow(r.id, "${r.id}/${r.cards[0].id}") { CardRow(r.copy(cards = r.cards.filterNot(marked::away)), head) }
    }
    Stack(Page.Title(key), rows, stage = { TitleStage(key, card, page) }) { CardHead(head, card?.title.orEmpty()) }
}

@Composable
private fun NotHere(key: String, no: Failed, again: () -> Unit) {
    val tv = LocalTv.current
    val gone = (no as? Failed.Refused)?.status == 404
    Blank(Page.Title(key), LocalActs.current.catalogue.card(key)?.title.orEmpty()) {
        if (gone) Trouble("Your provider removed it or renamed it.", listOf(Answer("Search for it", icon = Icon.SEARCH) { tv.open(Page.Search(key.substringAfter(':').replace('-', ' '))) }, Answer("Back") { tv.back() }), title = "Title not found")
        else Trouble(no.say, listOf(Answer("Try again", icon = Icon.REFRESH, onPress = again), Answer("Back") { tv.back() }), title = "This page didn't load")
    }
}

private const val SAVED = "Saved on server"

/** The two states of a saved movie, in the web app's words (routes/titles/HouseLine.svelte). */
internal const val SAVED_PLAYS = "$SAVED. Plays without using your provider connection"
internal const val OTHER_SAVED = "Another version is saved on server. It plays when your provider connection is in use"
private val TALL = 326.dp
private val ART = 620.dp

@Composable
private fun TitleStage(key: String, card: Card?, page: Told?) {
    val space = look.space
    val tones = look.tones
    val acts = LocalActs.current
    val hub = LocalHub.current
    val s by hub.onAir()
    val playing = s.card != null && s.phase != Phase.IDLE
    val show = page?.isShow == true
    Box(Modifier.fillMaxWidth().height(TALL)) {
        val glass = tones.glass0
        val corner = Rect(Offset.Zero, Size.Zero)
        if (card != null && card.wide.isNotEmpty()) Box(
            Modifier.align(Alignment.TopEnd).size(ART, TALL).leavesOut(space.tubeLarge) { all ->
                if (!playing) null else Size(SMALL.toPx(), (SMALL * 9 / 16).toPx()).let { corner.copy(all.width - space.gutterX.toPx() - it.width, space.gutterY.toPx(), all.width - space.gutterX.toPx(), space.gutterY.toPx() + it.height) }
            }.drawWithContent {
                drawContent()
                drawRect(Brush.horizontalGradient(0f to glass, 0.08f to glass.copy(alpha = 0.94f), 0.6f to Color.Transparent))
                drawRect(Brush.verticalGradient(0.45f to Color.Transparent, 1f to glass))
            },
        ) { Art(card.wide, ART, Modifier.fillMaxSize()) }
        else if (card != null && !playing) Box(Modifier.align(Alignment.TopEnd).padding(top = space.gutterY).size(ART, TALL - space.gutterY)) { Scene(card) }
        if (playing) StagePicture(Modifier.align(Alignment.TopEnd).padding(top = space.gutterY, end = space.gutterX).size(SMALL, SMALL * 9 / 16), around = if (card?.wide.isNullOrEmpty()) glass else null)

        Column(Modifier.fillMaxHeight().padding(top = space.gutterY + space.s12), Arrangement.spacedBy(space.s8)) {
            val inset = Modifier.padding(start = space.gutterX)
            val text = inset.width(500.dp)
            Words(card?.title.orEmpty(), text, look.type.display, lines = 2)
            if (card != null) Facts(card.copy(why = "", inHouse = false), page?.title?.genres.orEmpty(), page?.title?.runtimeMin ?: 0, inset)
            // One line about the copy that will play. Its place is kept, so that nothing moves when it is here.
            val copy = listOfNotNull(page?.line?.ifEmpty { null }, page?.speech?.ifEmpty { null }, page?.copies?.firstOrNull()?.takeIf { it.way == "changed" || it.way == "no" }?.here?.ifEmpty { null }, fetched(page)).joinToString(". ")
            Words(copy, text, look.type.small, tones.ink2, lines = 2)
            // From the top, at a fixed step: pushed to the foot of the stage they stood a third of a screen below a name of one line.
            Box(Modifier.height(space.s8))
            Buttons(key, page)
            Words(page?.title?.plot.orEmpty().ifEmpty { if (page == null) "Loading details" else if (page.pending) if (show) "Getting episodes from your provider." else "Getting details from your provider." else "" }, inset.width(620.dp).height(with(LocalDensity.current) { look.type.body.lineHeight.toDp() } * if (show) 2 else 3), color = tones.ink2, lines = if (show) 2 else 3)
        }
    }
}

private val SMALL = 200.dp

/** How much of a film is in the house. */
private fun fetched(page: Told?): String? {
    val f = page?.fetch
    return when {
        page == null || page.isShow -> null
        // The best version is played where the connection is free, also when another one is on the server.
        (page.card.inHouse || f?.complete == true) && page.copies.firstOrNull()?.inHouse == false -> OTHER_SAVED
        page.card.inHouse || f?.complete == true -> SAVED_PLAYS
        f == null -> null
        f.waiting == "disk" -> "Not enough server storage to save it"
        f.fetching && f.total > 0 -> Say.coming(f.have, f.total, f.eta, System.currentTimeMillis() / 1000)
        f.queued -> "Saves when nothing is streaming"
        else -> null
    }
}

@Composable
private fun Buttons(key: String, page: Told?) {
    val acts = LocalActs.current
    val tv = LocalTv.current
    val hub = LocalHub.current
    val marked = LocalMarked.current
    val say = LocalSay.current
    val now = LocalNow.current
    val s by hub.onAir()
    val space = look.space
    if (page == null) return BigButton("Play", Icon.PLAY, true) { tv.watch(Target(key)) }
    val c = page.card
    val main = Episodes.primary(page) { k, was -> marked.seen(k, was) }
    val it = main?.let { m -> if (page.isShow) page.resume?.takeIf { r -> r.key == m.episode } ?: page.seasons.flatMap { s -> s.episodes }.firstOrNull { e -> e.key == m.episode }?.let { e -> Episodes.card(page, e) } ?: c else c }
    fun play(at: Double? = main?.target?.at) = main?.let { m -> tv.watch((it ?: c).copy(play = m.target.copy(at = at))) }
    // What is over is not gone on with: it stands at its end, and would begin anew.
    val here = main != null && s.phase != Phase.IDLE && s.phase != Phase.FAILED && s.phase != Phase.ENDED && s.target?.key == main.target.key
    val hold = { menu(acts, page) }
    LazyRow(Modifier.fillMaxWidth().focusRestorer().focusGroup(), contentPadding = PaddingValues(horizontal = space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(space.s12), verticalAlignment = Alignment.CenterVertically) {
        item("play") {
            BigButton(
                if (here) if (s.paused) "Resume" else "Full screen" else main?.label ?: if (page.pending) "Finding episodes" else "No episodes",
                if (here && !s.paused) Icon.FULL else if (main != null) Icon.PLAY else Icon.SHOWS, main != null, hold,
            ) { if (here) tv.goOn() else play() }
        }
        if (main?.resumes == true) item("over") { Button("Start over", { play(0.0) }, Modifier.focusName("over"), icon = Icon.RESTART) }
        val before = page.before
        if (before != null && it != null) item("before") {
            val (label, note) = remember(before, now / 60) { Episodes.before(before, hub.boot.value?.screen?.name.orEmpty(), now, say) }
            Button(label, { play(before.pos) }, Modifier.focusName("before"), icon = Icon.BACK, note = note)
        }
        Episodes.trailer(page.trailer)?.let { url -> item("trailer") { Button("Trailer", { acts.trailer(url) }, Modifier.focusName("trailer"), icon = Icon.MOVIES) } }
        val listed = marked.listed(c)
        item("list") { Button("Watchlist", { acts.list(c, says = false) }, Modifier.focusName("list"), icon = if (listed) Icon.CHECK else Icon.PLUS) }
        val seen = marked.seen(c)
        item("seen") { Button(if (seen) "Watched" else "Mark as watched", { acts.seen(c.key, c.title, !seen, c.seen) }, Modifier.focusName("seen"), icon = if (seen) Icon.CHECK else null) }
        if (page.copies.size > 1 || page.copies.isNotEmpty() && page.note != null) item("copies") { Button(Say.many(page.copies.size, "version"), { copies(acts, page) }, Modifier.focusName("copies"), icon = Icon.QUALITY) }
        item("more") { IconButton(Icon.MORE, "More", hold, Modifier.focusName("more"), named = false) }
    }
}

@Composable
private fun BigButton(label: String, icon: Icon, sure: Boolean, onHold: (() -> Unit)? = null, onPress: () -> Unit) =
    Button(label, onPress, Modifier.focusName("play", begins = true), if (sure) Weight.PRIMARY else Weight.PLAIN, icon, onHold = onHold)

/** What the buttons have no room for: what somebody thinks of it, the house, and taking it out of what was watched. */
private fun menu(acts: Acts, page: Told) = acts.tv.sheets.show("title") {
    acts.Around {
        val c = page.card
        val m = LocalMarked.current
        val at = LocalNow.current
        val entries = remember(c) { Menus.of(c.copy(progress = c.progress ?: page.resume?.progress), m, at, acts.may).filter { it.does in setOf(Do.MORE, Do.LESS, Do.FORGET) } }
        val close: () -> Unit = { acts.tv.sheets.close("title") }
        SideSheet(c.title) {
            for ((i, e) in entries.withIndex()) ListRow(e.label, { close(); acts.does(e, if (e.does == Do.FORGET) page.resume ?: c else c) }, Modifier.focusName("m/$i", begins = i == 0), icon = iconOf(e))
            Episodes.primary(page) { k, was -> m.seen(k, was) }?.let { acts.Others(c.copy(play = it.target), close) } // what the large button plays
            // A show has none of its own, and an empty list is not a thing to offer.
            // With one there is nothing to choose, only its details to read, as the web app says it.
            if (page.copies.isNotEmpty()) ListRow(copiesName(page), { close(); copies(acts, page) }, Modifier.focusName("m/copies"), if (page.copies.size > 1) "Choose which one plays" else "", icon = Icon.QUALITY)
            if (c.kind == "film" && !c.inHouse) bring(acts, page.title.key, c.title, page.fetch?.let { it.fetching || it.queued } == true, close)
            ListRow("Watch history", { close(); acts.tv.open(Page.History(if (c.kind == "show") "show" else "film")) }, Modifier.focusName("m/history"), icon = Icon.CLOCK)
        }
    }
}

/** To the server: it comes while nothing is streaming, and plays without the provider connection. */
@Composable
internal fun bring(acts: Acts, key: String, name: String, comes: Boolean, close: () -> Unit) {
    val client = acts.hub.client
    val title = acts.catalogue.title(key.substringBefore('/'))
    if (comes) ListRow("Stop saving to server", { close(); acts.ask({ client.stopBringingIn(key) }) { title.stale(); acts.tv.notices.say("Stopped saving $name") } }, Modifier.focusName("m/bring"), icon = Icon.CLOSE)
    else ListRow("Save to server", { close(); acts.ask({ client.bringIn(key) }) { title.stale(); acts.tv.notices.say("Saving $name to your server") } }, Modifier.focusName("m/bring"), "Then it plays without using a stream", icon = Icon.FETCH)
}

private fun copiesName(page: Told) = if (page.copies.size > 1) "Versions" else "Version details"

/** All copies in the order they would play. Pressing another plays it, and keeps it for this title. */
private fun copies(acts: Acts, page: Told) = acts.tv.sheets.show("copies") {
    acts.Around {
        val client = acts.hub.client
        val key = page.title.key
        fun pick(source: String?, say: String) = acts.ask({ client.pickCopy(key, source) }) {
            acts.catalogue.title(key).stale()
            acts.tv.notices.say(say)
            if (source != null) Episodes.primary(page) { k, was -> NOTHING.seen(k, was) }?.let { acts.tv.watch(page.card.copy(play = it.target)) }
        }
        SideSheet(copiesName(page), page.note?.say.orEmpty().ifEmpty { if (page.copies.size > 1) "OK plays a version and remembers it for this title." else "This is the only version." }) {
            if (page.copies.any { it.picked }) ListRow("Use automatic selection", { acts.tv.sheets.close("copies"); pick(null, "The best version is chosen automatically again") }, Modifier.focusName("copy/none"), icon = Icon.REFRESH)
            page.copies.forEachIndexed { i, it ->
                ListRow(
                    it.line.ifEmpty { listOf(it.label, it.spec).filter { w -> w.isNotEmpty() }.joinToString(", ") },
                    { acts.tv.sheets.close("copies"); pick(it.source, "This version plays from now on") }, Modifier.focusName("copy/$i", begins = i == 0),
                    // Not [CopyLine.labelled]: the server has that in the name already.
                    versionNotes(it.label.takeIf { _ -> it.line.isNotEmpty() }.orEmpty(), it.size, it.here, if (it.inHouse) SAVED else "", if (it.line.isEmpty() && it.spec.isEmpty()) "Not checked yet" else "", if (it.best) it.why else ""), chosen = it.best, subLines = 4,
                )
            }
        }
    }
}

private val NOTHING = Marked()

/** Who is in it: each name leads to what else they are in. */
@Composable
private fun People(page: Told, head: Head) {
    val tv = LocalTv.current
    val space = look.space
    val names = page.title.cast.distinct().take(20)
    val director = page.title.director
    Column(verticalArrangement = Arrangement.spacedBy(space.s8)) {
        Words(if (names.isEmpty()) "Director" else if (director.isEmpty()) "Cast" else "Cast and director", Modifier.padding(start = space.gutterX), look.type.head)
        LazyRow(Modifier.focusRestorer().focusGroup().onFocusChanged { if (it.hasFocus) head.rests() }, contentPadding = PaddingValues(horizontal = space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(space.s8)) {
            itemsIndexed(names) { i, n -> Button(n, { tv.open(Page.Search(n)) }, Modifier.focusName("people/$i")) }
            if (director.isNotEmpty()) item { Button("$director, director", { tv.open(Page.Search(director)) }, Modifier.focusName("people/${if (names.isEmpty()) 0 else "director"}")) }
        }
    }
}
