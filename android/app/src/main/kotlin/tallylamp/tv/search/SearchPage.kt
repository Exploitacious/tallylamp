package tallylamp.tv.search

import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.nativeKeyCode
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Answers
import tallylamp.core.browse.Board
import tallylamp.core.browse.Do
import tallylamp.core.browse.Finder
import tallylamp.core.browse.FinderHouse
import tallylamp.core.browse.Letters
import tallylamp.core.browse.Looked
import tallylamp.core.browse.Menus
import tallylamp.core.browse.id
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.words.Say
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.CardTile
import tallylamp.tv.cards.Facts
import tallylamp.tv.cards.Form
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.MoreTile
import tallylamp.tv.cards.PosterTile
import tallylamp.tv.cards.ReminderSet
import tallylamp.tv.cards.chosen
import tallylamp.tv.cards.iconOf
import tallylamp.tv.cards.nameOf
import tallylamp.tv.box.SHUT
import tallylamp.tv.cards.rememberFor
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Shelf
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.each
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.heldWhile
import tallylamp.tv.look.look

/**
 * Search. At the left what to look for, by voice or letter by letter; at the right the answers, which grow with every letter and stay in their order: the best one, what is on, what is to
 * come, channels, movies, shows, people. Right leads to them from the last letter of a line, Down from the last line. Before there is a word, what was looked for lately stands there.
 */
@Composable
fun SearchPage(page: Page.Search) = Browsing { TheSearch(page) }

private val KEY = 37.dp
private val PAD = KEY * Letters.WIDE + 4.dp * (Letters.WIDE - 1)

@Composable
private fun TheSearch(page: Page.Search) {
    val acts = LocalActs.current
    val hub = LocalHub.current
    val space = look.space
    val memory = LocalFocusMemory.current
    val scope = rememberCoroutineScope()
    val client = hub.client
    val finder = remember {
        Finder(scope, object : FinderHouse {
            override suspend fun search(words: String, all: Boolean) = client.search(words, all)
            override suspend fun numbers(digits: String) = client.numbers(digits)
        }, page.titles)
    }
    // What was typed is theirs who typed it: somebody else on this TV begins with an empty field.
    val boot by hub.boot.collectAsState()
    var words by rememberFor("words/${boot?.profile?.id}/${page.words}") { page.words }
    LaunchedEffect(words) { finder.type(words) }
    LaunchedEffect(finder) { hub.changed.collect { if (it == SHUT) finder.forgets() } }
    val found by finder.state.collectAsState()
    var only by rememberFor("only/${page.words}") { Answers.Only.ALL }
    val remembers = chosen(All.Searching.history)
    val voiceFirst = chosen(All.Searching.voice)
    val s by hub.onAir()

    fun set(to: String) {
        words = to
        if (to.isEmpty()) only = Answers.Only.ALL
    }

    /** Somebody has spoken, and what they want next is an answer: the ring goes to the best one as soon as it is here. */
    var awaited by remember { mutableStateOf(false) }
    val listening = rememberListening { heard, last ->
        set(heard)
        if (last) awaited = true
    }
    LaunchedEffect(awaited, found.settled) {
        if (!awaited || !found.settled) return@LaunchedEffect
        for (n in 0 until 30) { // the answers are drawn in one of the next frames
            withFrameNanos { }
            if (memory?.go("top") == true) break
        }
        awaited = false
    }
    // "Begin with the microphone", or the page was opened with the key that is one. Not when somebody comes back to what they had found.
    var begun by rememberFor("begun/${page.words}") { false }
    LaunchedEffect(page) {
        if (!begun && page.words.isNotEmpty()) awaited = true // a name was pressed, and what they want is what it leads to
        if (listening.can && (page.speaks || !begun && voiceFirst && words.isEmpty())) listening.start()
        begun = true
    }

    /** What led somewhere is worth offering again. */
    fun used() {
        if (remembers) acts.catalogue.looksFor(words)
    }

    var backHeld by remember { mutableStateOf(false) }
    Box(
        Modifier.fillMaxSize().onPreviewKeyEvent { e ->
            val down = e.type == KeyEventType.KeyDown
            val typed = e.nativeKeyEvent.unicodeChar.takeIf { it >= 32 }?.toChar()
            when {
                // Held, Back takes away the words and not the page: a new search.
                e.key == Key.Back && down && e.nativeKeyEvent.repeatCount > 0 && words.isNotEmpty() -> {
                    set("")
                    memory?.go("key/a")
                    backHeld = true
                    true
                }
                e.key == Key.Back && backHeld -> true.also { if (!down) backHeld = false }
                // Pressed here, the key for search listens, and stops listening.
                e.key == Key.Search -> true.also { if (down && e.nativeKeyEvent.repeatCount == 0) listening.toggle() }
                e.key == Key.Backspace -> true.also { if (down) set(words.dropLast(1)) }
                // A real keyboard, or a remote with digits: typing goes on in the field from anywhere. Enter and OK stay what they are.
                typed != null && !e.nativeKeyEvent.isCtrlPressed && e.key.nativeKeyCode !in OKS -> true.also { if (down) set(words + typed) }
                else -> false
            }
        },
    ) {
        Column(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32)) {
            Row(Modifier.fillMaxWidth().padding(start = space.gutterX, end = space.gutterX, top = space.gutterY), Arrangement.spacedBy(space.s12)) {
                if (listening.can) Mic(listening, begins = voiceFirst)
                Column(Modifier.weight(1f)) {
                    Field(words, { set(it) }, listening)
                    // What was found before stands, with why the newest letters did not get their answer.
                    if (found.no != null && found.answers != null && !found.slow && !listening.on) Button("Try again", { finder.again() }, Modifier.focusName("search/again"), icon = Icon.REFRESH)
                    Words(
                        when {
                            listening.on -> if (listening.ready) "Speak now" else "One moment"
                            listening.no.isNotEmpty() -> listening.no
                            found.slow -> "Still searching"
                            found.no != null && found.answers != null -> found.no!!.say
                            found.fixed.isNotEmpty() && found.settled -> "Showing results for “${found.fixed}”"
                            else -> ""
                        },
                        Modifier.padding(top = space.s4).heightIn(min = 18.dp), look.type.small, look.tones.ink2,
                    )
                }
                if (s.card != null && s.phase != Phase.IDLE) SmallPicture(Modifier.size(160.dp, 90.dp)) else Box(Modifier.width(160.dp))
            }
            Row(Modifier.fillMaxSize().padding(top = if (s.card != null && s.phase != Phase.IDLE) 0.dp else space.s4)) {
                LetterPad(Modifier.padding(start = space.gutterX), begins = !voiceFirst || !listening.can, onKey = { set(words + it) }, onErase = { set(words.dropLast(1)) }, onClear = { set("") }) {
                    // Down from the last line, and Right from the end of one.
                    val a = found.answers
                    if (words.isEmpty() || a == null) memory?.go("first") == true
                    else memory?.go("top") == true || a.of(only).firstOrNull()?.let { r -> memory?.go("${r.id}/${r.cards[0].id}") } == true || memory?.go("only/${only.name}") == true
                }
                Box(Modifier.weight(1f).fillMaxHeight().padding(start = space.s8)) {
                    val a = found.answers
                    // The button goes with the press, and what had the ring must not leave it to the letters at the other side: the next OK would type one. It waits on the row above, and when all is here on what is found.
                    var opens by remember { mutableStateOf(false) }
                    fun names(r: Answers?) = r?.of(only).orEmpty().flatMap { row -> row.cards.map { c -> "${row.id}/${c.id}" } }
                    fun everything() {
                        names(a).lastOrNull()?.let { last -> memory?.instead(names(a).first { it.substringBefore('/') == last.substringBefore('/') }) }
                        opens = true
                        finder.everything()
                    }
                    LaunchedEffect(a) {
                        if (!opens || !found.all || a == null) return@LaunchedEffect
                        opens = false
                        repeat(20) { // a list needs some frames until it is there
                            withFrameNanos { }
                            if (memory?.alive == true && memory.last in names(a) || memory?.go("top") == true || names(a).firstOrNull()?.let { memory?.go(it) } == true) return@LaunchedEffect
                        }
                    }
                    when {
                        words.isBlank() -> Before(remembers) { set(it) }
                        a == null && found.no != null -> Trouble(found.no!!.say, listOf(Answer("Try again", icon = Icon.REFRESH) { finder.again() }), Modifier.padding(space.s24), "The search didn't work")
                        a == null -> Waiting()
                        found.empty -> None(found.hidden, ::everything)
                        else -> Found(a, found, only, { only = it }, ::used, ::everything)
                    }
                }
            }
        }
        MainRail(page)
    }
}

/** Center, enter and the enter of a number pad: they press, and a keyboard's space is a letter. */
private val OKS = setOf(23, 66, 160)

@Composable
private fun Mic(l: Listening, begins: Boolean) {
    val tones = look.tones
    Pressable({ l.toggle() }, Modifier.focusName("mic", begins), radius = 20.dp, says = "Speak", align = Alignment.Center) { focused ->
        Box(
            Modifier.size(40.dp).drawBehind { if (l.on) drawCircle(tones.lamp.copy(alpha = 0.35f), size.width / 2 * (1f + 0.5f * l.level)) }.background(if (l.on) tones.lamp else if (focused) tones.glass3 else tones.glass2, CircleShape),
            Alignment.Center,
        ) { Drawing(Icon.MICROPHONE, size = 20.dp, color = if (l.on) tones.onLamp else tones.ink1) }
    }
}

/** What is looked for, large. OK on it brings the box's own keyboard, for whoever likes that better. */
@Composable
private fun Field(words: String, onChange: (String) -> Unit, l: Listening) =
    Entry(words, onChange, onChange, Modifier.focusName("field"), if (l.on) "Listening" else if (l.can) "Speak or type a search" else "Channels, games, movies, shows", Icon.SEARCH)

/**
 * Six by six, in the order of the alphabet: nobody has to know a typewriter to find a letter with four arrows. The letters are typed from the list and not from a keyboard of the box, because
 * that one covers the answers.
 */
@Composable
private fun LetterPad(modifier: Modifier, begins: Boolean, onKey: (Char) -> Unit, onErase: () -> Unit, onClear: () -> Unit, onLeave: () -> Boolean) {
    fun Modifier.leads(right: Boolean = false, down: Boolean = false) = onPreviewKeyEvent { e -> (right && e.key == Key.DirectionRight || down && e.key == Key.DirectionDown) && e.type == KeyEventType.KeyDown && onLeave() }
    Column(modifier.width(PAD).focusGroup(), Arrangement.spacedBy(4.dp)) {
        Letters.KEYS.chunked(Letters.WIDE).forEach { line ->
            Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                line.forEachIndexed { i, c -> PadKey("key/$c", "$c", KEY, { onKey(c) }, if (i == line.lastIndex) Modifier.leads(right = true) else Modifier, begins && c == 'a') }
            }
        }
        val third = (PAD - 8.dp) / 3
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            PadKey("key/space", "Space", third, { onKey(' ') }, Modifier.leads(down = true), small = true)
            PadKey("key/erase", "Delete", third, onErase, Modifier.leads(down = true), small = true)
            PadKey("key/clear", "Clear", third, onClear, Modifier.leads(right = true, down = true), small = true)
        }
    }
}

@Composable
private fun PadKey(name: String, label: String, width: Dp, onPress: () -> Unit, modifier: Modifier = Modifier, begins: Boolean = false, small: Boolean = false) {
    val tones = look.tones
    // With its ring as every other key of the app: the light fill alone is also what the button that matters looks like, beside it on the same page.
    Pressable(onPress, modifier.focusName(name, begins), radius = look.space.control, says = label, align = Alignment.Center) { focused ->
        Box(Modifier.size(width, KEY).background(if (focused) tones.focus else tones.glass1, RoundedCornerShape(look.space.control)), Alignment.Center) {
            Words(if (small) label else label.uppercase(), style = if (small) look.type.label else look.type.head, color = if (focused) tones.onFocus else tones.ink1)
        }
    }
}

/** Before there is a word: what was looked for lately, and some of what can be found, taken from this house. */
@Composable
private fun Before(remembers: Boolean, ask: (String) -> Unit) {
    val acts = LocalActs.current
    val looked by acts.catalogue.looked.collectAsState()
    val home = acts.catalogue.home.now()
    val space = look.space
    val list = if (remembers) looked.words else emptyList()
    fun row(id: String) = home?.rows?.firstOrNull { it.id == id }?.cards.orEmpty()
    val channels = row("favorites").take(8)
    val tries = remember(home) {
        val game = (row("on-for-you") + row("tonight")).firstOrNull { it.kind == "event" }?.let { Board.sides(it.title)?.first }
        val word = row("new-films").firstOrNull { it.title.split(' ').size > 2 }?.title?.split(Regex("\\W+"))?.lastOrNull { it.length > 3 }?.lowercase()
        val number = channels.firstOrNull { it.number > 0 }
        listOfNotNull(game?.let { it to "A team finds its games" }, word?.let { it to "Part of a title is enough" }, number?.let { "${it.number}" to "A number finds a channel: this one is ${it.title}" })
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(end = space.gutterX, bottom = space.s32, top = 4.dp)) {
        if (list.isNotEmpty()) item("lately") {
            Row(Modifier.fillMaxWidth().padding(start = space.s12, bottom = space.s4), Arrangement.SpaceBetween, Alignment.CenterVertically) {
                Words("Recent searches", style = look.type.head)
            }
        }
        each(list.take(6), { "was/$it" }) { _, w ->
            ListRow(w, { ask(w) }, Modifier.focusName(if (w == list[0]) "first" else "was/$w"), icon = Icon.CLOCK, onHold = { acts.tv.sheets.show("was") { Forget(w) { acts.tv.sheets.close("was") } } })
        }
        // What can be found comes with Home: without it there are no suggestions, and that is said.
        if (home == null) item("home") {
            acts.catalogue.home.why()?.let { ListRow("Try again", { acts.catalogue.home.stale() }, Modifier.focusName("home/again"), it.say, icon = Icon.REFRESH) } ?: Waiting("Loading suggestions")
        }
        if (tries.isNotEmpty()) item("tries") { Words("Try searching for", Modifier.padding(start = space.s12, top = if (list.isEmpty()) 0.dp else space.s16, bottom = space.s4), look.type.head) }
        each(tries, { "try/${it.first}" }) { _, (w, why) -> ListRow(w, { ask(w) }, Modifier.focusName(if (list.isEmpty() && w == tries[0].first) "first" else "try/$w"), why, icon = Icon.SEARCH) }
        if (channels.isNotEmpty()) item("channels") {
            Column(Modifier.padding(top = space.s16), Arrangement.spacedBy(space.s8)) {
                Words(home?.rows?.firstOrNull { it.id == "favorites" }?.title.orEmpty().ifEmpty { "Channels" }, Modifier.padding(start = space.s12), look.type.head) // as Home calls them: nobody has watched those of a new house
                Shelf("s-channels", "", channels, {}, side = space.s12) { c, m -> CardTile(c, Form.CHANNEL, { acts.play(c) }, { acts.menu(c) }, m) }
            }
        }
    }
}

@Composable
private fun Forget(word: String, close: () -> Unit) {
    val hub = LocalTv.current.hub.collectAsState().value ?: return
    SideSheet("“$word”") {
        ListRow("Remove from recent searches", { close(); hub.catalogue.forgets(word) }, Modifier.focusName("forget/one", begins = true), icon = Icon.CLOSE)
        ListRow("Clear recent searches", { close(); hub.catalogue.forgetsAll() }, Modifier.focusName("forget/all"), icon = Icon.TRASH)
    }
}

@Composable
private fun None(hidden: Int, everything: () -> Unit) = Empty(
    "No results", if (hidden > 0) "${Say.count(hidden)} hidden: other languages, other countries, or hidden on this TV." else "Part of a name is enough.",
    Modifier.padding(start = 0.dp), Icon.SEARCH, if (hidden > 0) Answer(SHOW_ALL, onPress = everything) else null,
)

@Composable
private fun Found(a: Answers, f: Finder.State, only: Answers.Only, choose: (Answers.Only) -> Unit, used: () -> Unit, everything: () -> Unit) {
    val acts = LocalActs.current
    val space = look.space
    val rows = a.of(only)
    val stays = chosen(All.Searching.stays)
    val press = { c: Card ->
        used()
        // "Stay on the page after a channel is chosen": it plays in the corner, and the next one can be tried.
        if (stays && Menus.plays(c, System.currentTimeMillis() / 1000) && c.kind in LIVE) acts.hub.tuner.play(c) else acts.press(c)
    }
    val hold = { c: Card -> acts.menu(c) }
    Column(Modifier.fillMaxSize()) {
        val kinds = a.kinds(only)
        if (kinds.size > 2 || only != Answers.Only.ALL) LazyRow(Modifier.focusRestorer().focusGroup(), contentPadding = PaddingValues(start = space.s12, end = space.gutterX, top = 5.dp, bottom = 5.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            each(kinds, { it.first.name }) { _, (k, n) -> Kind(k.label + if (k == Answers.Only.ALL) "" else "  ${Say.count(n)}", k == only, Modifier.focusName("only/${k.name}")) { choose(k) } }
        }
        // One kind alone, and there are more of it than an answer has: every one of them, a page at a time.
        val whole = rows.singleOrNull()?.takeIf { only != Answers.Only.ALL && it.id in PAGED && it.total > it.cards.size }
        // The best answer stands above the shelves and not in its own; among all of its kind it is the first.
        val best = a.top?.takeIf { it.kind == whole?.cards?.get(0)?.kind }
        if (whole != null) return AllFound(whole.id, f.to, f.all, listOfNotNull(best) + whole.cards, whole.total + if (best != null) 1 else 0, press)
        LazyColumn(Modifier.fillMaxSize(), rememberLazyListState(), PaddingValues(top = 4.dp, bottom = space.s48), verticalArrangement = Arrangement.spacedBy(space.s16)) {
            val top = a.top
            if (top != null && only == Answers.Only.ALL) item("top") { Best(top, press, used) }
            if (only != Answers.Only.ALL && only != Answers.Only.CHANNELS && rows.size == 1) {
                // One kind alone has the room for all of it.
                val poster = rows[0].cards[0].kind in setOf("film", "show")
                val across = if (poster) 5 else 2
                each(rows[0].cards.chunked(across), { "line/${it[0].id}" }) { _, line ->
                    Row(Modifier.padding(start = space.s12, top = 5.dp), Arrangement.spacedBy(space.s12)) {
                        for (c in line) Form.of(if (poster) "poster" else "event").let { form -> if (poster) PosterTile(c, POSTER, { press(c) }, { hold(c) }, Modifier.focusName("${rows[0].id}/${c.id}")) else CardTile(c, form, { press(c) }, { hold(c) }, Modifier.focusName("${rows[0].id}/${c.id}")) }
                    }
                }
            } else each(rows, { "row/${it.id}" }) { _, r ->
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(Modifier.padding(start = space.s12), Arrangement.spacedBy(space.s12), Alignment.CenterVertically) {
                        Words(r.title, style = look.type.head)
                        Words(Say.count(r.total), style = look.type.small, color = look.tones.ink3)
                    }
                    val more = r.id in PAGED && r.total > r.cards.size
                    Shelf(r.id, "", if (more) r.cards + Card(MORE, "more", "All ${Say.count(r.total + if (top?.kind == r.cards[0].kind) 1 else 0)}") else r.cards, {}, side = space.s12) { c, m ->
                        when (c.kind) {
                            "more" -> MoreTile(if (r.id == "channels") Form.CHANNEL else Form.POSTER, { choose(if (r.id == "channels") Answers.Only.CHANNELS else if (r.id == "films") Answers.Only.MOVIES else Answers.Only.SHOWS) }, m, c.title, if (r.id == "channels") Form.CHANNEL.width else POSTER)
                            "film", "show" -> PosterTile(c, POSTER, { press(c) }, { hold(c) }, m)
                            "channel" -> CardTile(c, Form.CHANNEL, { press(c) }, { hold(c) }, m)
                            "event", "program" -> CardTile(c, Form.EVENT, { press(c) }, { hold(c) }, m)
                            else -> CardTile(c, Form.WIDE, { press(c) }, { hold(c) }, m)
                        }
                    }
                }
            }
            if (f.hidden > 0 && !f.all) item("hidden") {
                Row(Modifier.padding(start = space.s12, top = space.s8), Arrangement.spacedBy(space.s12), Alignment.CenterVertically) {
                    Words("${Say.count(f.hidden)} hidden: other languages, other countries, or hidden on this TV", Modifier.weight(1f, fill = false), look.type.small, look.tones.ink2)
                    Button(SHOW_ALL, everything, Modifier.focusName("everything"))
                }
            }
        }
    }
}

/** The kinds of which the house gives every one, and not only the best. */
private val PAGED = setOf("channels", "films", "shows")
internal const val MORE = "all"
private const val SHOW_ALL = "Show all results"
private val POSTER = 98.dp
private val LIVE = setOf("channel", "program", "event")

@Composable
private fun Kind(label: String, on: Boolean, modifier: Modifier, onPress: () -> Unit) {
    val tones = look.tones
    Pressable(onPress, modifier, says = label, align = Alignment.Center) { focused ->
        val ink = if (focused) tones.onFocus else tones.ink1
        Row(Modifier.background(if (focused) tones.focus else if (on) tones.glass4 else tones.glass2, RoundedCornerShape(look.space.control)).height(28.dp).padding(horizontal = 10.dp), Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
            if (on) Drawing(Icon.CHECK, size = 13.dp, color = ink)
            Words(label, style = look.type.small, color = ink)
        }
    }
}

/** The best answer, on the wash of its bar, with what OK does in words. */
@Composable
private fun Best(c: Card, press: (Card) -> Unit, used: () -> Unit) {
    val acts = LocalActs.current
    val marked = LocalMarked.current
    val now = LocalNow.current
    val space = look.space
    // Neither button turns into a cancel under the ring because another device has booked or asked to be reminded.
    var ringed by remember { mutableStateOf(false) }
    val keeping = acts.tv.keeping
    val (told, booked) = heldWhile(ringed, c.key, c.starts, keeping.all != null, keeping.acted) { keeping.isTold(Menus.reminder(c)) to keeping.booked(c) }
    val first = Menus.first(c, marked, now, told)
    val second = Menus.second(c, marked, now, acts.may, first.does, told, booked)
    Row(
        Modifier.padding(start = space.s12, end = space.gutterX).fillMaxWidth().background(look.tones.bar(c.hue).wash, RoundedCornerShape(space.tubeLarge)).padding(space.s12),
        Arrangement.spacedBy(space.s16), Alignment.CenterVertically,
    ) {
        val sides = if (c.kind == "event") Board.sides(c.title) else null
        if (sides != null) Column(verticalArrangement = Arrangement.spacedBy(space.s4)) { for (t in listOf(sides.first, sides.second)) Plate(Say.team(t), "", "", "general", 62.dp) }
        else if (c.kind in LIVE) Plate(if (c.kind == "program") c.sub.ifEmpty { c.title } else c.title, c.logo, c.plate, c.hue, 104.dp) else Poster(c.copy(progress = null), 74.dp)
        Column(Modifier.weight(1f), Arrangement.spacedBy(3.dp)) {
            Words(nameOf(c, LocalSay.current), style = look.type.head, lines = 2)
            Row(horizontalArrangement = Arrangement.spacedBy(space.s12), verticalAlignment = Alignment.CenterVertically) {
                Facts(c)
                if (told && first.does == Do.REMIND) ReminderSet()
            }
            Row(Modifier.padding(top = space.s4).onFocusChanged { ringed = it.hasFocus }, Arrangement.spacedBy(space.s8)) {
                Button(first.label, { if (first.does == Do.PLAY && c.kind in LIVE) press(c) else { used(); acts.does(first, c) } }, Modifier.focusName("top"), Weight.PRIMARY, iconOf(first), onHold = { acts.menu(c) })
                if (second != null) Button(second.label, { used(); acts.does(second, c) }, Modifier.weight(1f, fill = false).focusName("top/2"), icon = iconOf(second), onHold = { acts.menu(c) })
            }
        }
    }
}
