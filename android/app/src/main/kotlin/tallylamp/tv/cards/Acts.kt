package tallylamp.tv.cards

import android.content.ActivityNotFoundException
import android.content.Intent
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.core.net.toUri
import kotlinx.coroutines.launch
import tallylamp.core.browse.Board
import tallylamp.core.browse.Do
import tallylamp.core.browse.Entry
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Marks
import tallylamp.core.browse.May
import tallylamp.core.browse.Menus
import tallylamp.core.browse.Of
import tallylamp.core.browse.titleKey
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.orNull
import tallylamp.core.keep.otherSaid
import tallylamp.core.keep.partSaid
import tallylamp.core.keep.span
import tallylamp.core.keep.word
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Target
import tallylamp.core.wire.Undoable
import tallylamp.core.words.Say
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.guide.GuideMenu
import tallylamp.tv.guide.OnPage
import tallylamp.tv.guide.does
import tallylamp.tv.guide.programOf
import tallylamp.tv.guide.rowOf
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.kit.focusName
import tallylamp.tv.recordings.RecordingMenu
import tallylamp.tv.look.look

/** What was said on this screen, over what the answers say. */
val LocalMarked = staticCompositionLocalOf { Marked() }

/** Times in words, as the person reads them. */
val LocalSay = staticCompositionLocalOf { Say() }

/** What this screen has chosen for tiles, read once for all of them: a wall draws six new ones with every press. */
@androidx.compose.runtime.Immutable
data class TileLook(val ratings: Boolean = true, val marks: Boolean = true, val stills: Boolean = true)

val LocalTileLook = staticCompositionLocalOf { TileLook() }
val LocalActs = staticCompositionLocalOf<Acts> { error("there is no Browsing around this") }

/** Around every page in which cards are pressed: what was said about them, and what pressing does. */
@Composable
fun Browsing(content: @Composable () -> Unit) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val acts = remember(tv, hub) { Acts(tv, hub) }
    acts.Around(content)
}

/**
 * What pressing things does, in one place, so that a poster behaves the same on every page. OK does what the thing is there for: a channel plays, a film opens its page, what is still to come
 * asks what to do about it. Holding OK opens the menu, everywhere.
 */
class Acts(val tv: Tv, val hub: Hub) {
    val catalogue = hub.catalogue
    private val marks: Marks = catalogue.marks
    private val client = hub.client
    private val marked get() = marks.all.value
    private val now get() = System.currentTimeMillis() / 1000

    val may: May get() = hub.boot.value.let { b -> (b?.profile?.kind != "kid").let { May(record = b?.features?.recording != false && it, grown = it) } }

    /** With what this very thing allows: whether it can stand beside what is on, and whether another app could play it. */
    fun mayOf(c: Card): May = may.copy(beside = tv.pictures.can(c) != null, elsewhere = tv.outside.any)

    @Composable
    fun Around(content: @Composable () -> Unit) {
        val said by marks.all.collectAsState()
        val boot by hub.boot.collectAsState()
        val h24 = boot?.prefs?.clock24 == true
        val s by tv.settings.state.collectAsState()
        val look = TileLook(s[All.Titles.ratings], s[All.Titles.marks], s[All.Titles.stills])
        CompositionLocalProvider(LocalActs provides this, LocalTileLook provides remember(look) { look }, LocalMarked provides said, LocalSay provides remember(h24) { Say(h24) }, LocalHub provides hub, content = content)
    }

    // ---- pressing ----

    fun press(c: Card) {
        catalogue.saw(c)
        when (c.kind) {
            "film", "show" -> tv.open(Page.Title(c.titleKey))
            "person" -> tv.open(Page.Search(c.title))
            "event", "program" -> if (Menus.plays(c, now)) play(c) else menu(c)
            else -> play(c)
        }
    }

    fun play(c: Card) {
        catalogue.saw(c)
        // A program that has begun since the answer has no target of its own: its channel is on.
        tv.watch(if (c.play == null && c.kind == "program") c.copy(play = Target(c.key)) else c)
    }

    fun open(c: Card) {
        catalogue.saw(c)
        tv.open(Page.Title(if (c.kind == "program") c.about else c.titleKey))
    }

    // ---- the menu ----

    /** A channel and a program have the menu they have in the guide, and everything else its own. [more]: what only the page knows about it, such as taking it out of the history. */
    fun menu(c: Card, more: List<Pair<Entry, () -> Unit>> = emptyList()) {
        catalogue.saw(c)
        if (more.isEmpty() && (c.kind == "channel" || c.kind == "program")) return OnPage(tv, hub).let { at ->
            val taste = c.takeIf { it.kind == "program" && it.about.isNotEmpty() }
            at.sheet("card") { GuideMenu(at, remember { rowOf(c, hub) }, remember { programOf(c, now) }, taste) }
        }
        // So has a recording: the one of the page of recordings.
        if (more.isEmpty()) tv.keeping.all?.firstOrNull { c.kind == "recording" && it.card.key == c.key }?.let { r -> return tv.sheets.show("recording") { RecordingMenu(r, null) } }
        tv.sheets.show("card") {
            Around {
                val m = LocalMarked.current
                val say = LocalSay.current
                val at = LocalNow.current
                // A game by its card, until the board has said which feeds it has: by those a stretch booked by hand on one of them is known as a part of it.
                val card = remember(c) { if (c.kind == "event") Board.game(c) else null }
                val board = rememberRead(c.key) { if (card == null || !may.record) null else client.games(if (c.starts > 0) "week" else "undated", "", c.title) }
                val game = card?.let { board.value?.events?.firstOrNull { e -> e.key == it.key } ?: it }
                // As it was when it was opened: a line that changes its words under a thumb is pressed for the wrong thing. What only the board knows comes in under "Record".
                val read = tv.keeping.all != null
                val told = remember(c) { tv.keeping.isTold(Menus.reminder(c)) }
                val opened = remember(c, read) { card?.let { tv.keeping.of(it) to tv.keeping.partsOf(it) } }
                val whole = opened?.first
                val parts = remember(c, read, game) {
                    if (game == null || whole != null) emptyList() else (opened?.second.orEmpty() + listOfNotNull(tv.keeping.of(game)) + tv.keeping.partsOf(game)).distinctBy { it.id }
                }
                val entries = remember(c, whole, parts) {
                    if (c.kind == "channel") listOf(Entry(Do.PLAY, if (more.any { it.first.does == Do.RESTART }) "Watch live" else "Watch"))
                    else Menus.of(c, m, at, mayOf(c), told, whole, parts, tv.keeping.says)
                }
                SideSheet(nameOf(c, say), factsOf(c, m, say, at).joinToString(", ")) {
                    game?.let { GameSaid(it) }
                    Parts(entries) { does(it, c) }
                    if (more.isNotEmpty()) Box(Modifier.height(look.space.s8))
                    for ((e, act) in more) EntryRow(e, false) { tv.sheets.close("card"); act() }
                }
            }
        }
    }

    /** Which part of a game is booked and by which booking, or by which hours another booking keeps all of it. */
    @Composable
    private fun GameSaid(e: EventCard) {
        val span = e.span
        val says = tv.keeping.says
        for (said in tv.keeping.of(e)?.let { listOfNotNull(otherSaid(it, span, says)) } ?: tv.keeping.partsOf(e).map { partSaid(it, span, says) }) {
            Words(Say.together(said), Modifier.padding(horizontal = look.space.s12, vertical = look.space.s4), look.type.small, look.tones.ink1, lines = 5)
        }
    }

    @Composable
    private fun Parts(all: List<Entry>, onPress: (Entry) -> Unit) = all.forEachIndexed { i, e ->
        if (i > 0 && partOf(all[i - 1].does) != partOf(e.does)) Box(Modifier.height(look.space.s8))
        EntryRow(e, i == 0) {
            tv.sheets.close("card")
            onPress(e)
        }
    }

    @Composable
    private fun EntryRow(e: Entry, first: Boolean, onPress: () -> Unit) =
        ListRow(e.label, onPress, Modifier.focusName("entry/${e.does}${e.arg}", begins = first), e.note, icon = iconOf(e))

    /** What else can be done with something that plays, for a menu that has lines of its own around it: a second picture, and another app. */
    @Composable
    fun Others(c: Card, close: () -> Unit) = remember(c.key) { Menus.other(mayOf(c)) }.forEach { e -> EntryRow(e, false) { close(); does(e, c) } }

    fun does(e: Entry, c: Card) {
        when (e.does) {
            Do.PLAY -> play(c)
            Do.RESTART -> tv.watch(c.copy(play = (c.play ?: Target(c.key)).copy(at = 0.0)))
            Do.OPEN, Do.EPISODES -> open(c)
            Do.RECORD -> if (c.kind == "event") recordGame(c.key, c.title, c.starts, c.ends) else OnPage(tv, hub).does(e, rowOf(c, hub), programOf(c, now))
            Do.UNRECORD -> if (c.kind == "event") tv.keeping.takes(e.of!!, Board.game(c).span) else OnPage(tv, hub).does(e, rowOf(c, hub), programOf(c, now))
            Do.REMIND -> remind(Menus.reminder(c), c.key, c.title, c.starts, !e.on)
            Do.ANYWAY -> tv.watch(c.copy(play = c.play ?: Target(c.key)))
            Do.LIST -> save(c.titleKey, spoken(c), !e.on)
            Do.SEEN -> seen(c.key, spoken(c), !e.on, c.seen)
            Do.FORGET -> forget(c)
            Do.MORE -> judge(c, if (e.on) "" else Marked.MORE)
            Do.LESS -> judge(c, if (e.on) "" else Marked.LESS)
            Do.SEARCH -> tv.open(Page.Search(c.title))
            Do.BESIDE -> tv.pictures.add(c)
            Do.ELSEWHERE -> tv.outside.asks(c.play ?: Target(c.key), c)
            Do.FEED, Do.FOLLOW, Do.FORGET_ENTRY -> Unit // a game's and the history's: they have what it takes
            // A channel's and a program's, which the lead of Home and the best answer of a search offer too.
            Do.SAVE, Do.RECORD_AT, Do.RECORD_ALL, Do.TIMES, Do.IN_GUIDE, Do.ABOUT, Do.STAR, Do.CHANGE, Do.NAME, Do.NUMBER, Do.LOGO, Do.SHIFT, Do.LOCK, Do.MOVE, Do.PROGRAMS, Do.LISTS, Do.VERSIONS, Do.LISTINGS, Do.REMIND_AT, Do.START, Do.HIDE ->
                OnPage(tv, hub).does(e, rowOf(c, hub), programOf(c, now))
        }
    }

    /** What somebody can do with a game, which knows its feeds and its sides. OK on one that has not begun opens this too. */
    fun game(e: EventCard, among: List<EventCard>) = tv.sheets.show("card") {
        Around {
            val m = LocalMarked.current
            val say = LocalSay.current
            val at = LocalNow.current
            val teams = catalogue.library.now()?.teams.orEmpty()
            // The lines as they were when it was opened; the words above them go on telling how things stand.
            val read = tv.keeping.all != null
            val opened = remember(e, read) { Triple(tv.keeping.of(e), tv.keeping.partsOf(e), tv.keeping.isTold(e.key)) }
            val entries = remember(e, teams.size, opened) { Menus.game(e, m, at, mayOf(Board.card(e, now)), opened.third, opened.first, opened.second, tv.keeping.says) { key -> teams.any { it.key == key } } }
            val when_ = if (Board.isLive(e, at)) "${Say.span(at - e.begins)} in" else if (e.begins > 0) say.around(e.begins, at) else ""
            SideSheet(e.title, listOf(Board.league(e), when_, e.note, tv.keeping.of(e)?.word(at).orEmpty()).filter { it.isNotEmpty() }.joinToString(", ")) {
                GameSaid(e)
                Parts(entries) {
                    when (it.does) {
                        Do.PLAY, Do.ANYWAY -> playGame(e, among)
                        Do.FEED -> playGame(e, among, it.arg)
                        Do.REMIND -> remind(e.key, e.key, e.title, e.begins, !it.on)
                        Do.RECORD -> recordGame(e.key, e.title, e.begins, e.ends, e.feeds.firstOrNull()?.channel)
                        Do.UNRECORD -> tv.keeping.takes(it.of!!, e.span)
                        Do.BESIDE, Do.ELSEWHERE -> does(it, Board.card(e, now))
                        Do.FOLLOW -> follow(it.arg, listOfNotNull(e.away, e.home).first { s -> s.key == it.arg }.name, !it.on)
                        else -> Unit
                    }
                }
            }
        }
    }

    /** Up and Down go through the other games that are on. */
    fun playGame(e: EventCard, @Suppress("UNUSED_PARAMETER") among: List<EventCard>, source: String = "") = tv.watch(Board.card(e, now, source))

    // ---- marks ----

    // Nothing here says that something is done before the house has said yes, and nothing offers to undo it before then. The mark alone changes at once, and a refused one goes back by itself.

    /** [says]: false where what was pressed shows by itself that it is on the list. */
    fun list(c: Card, says: Boolean = true) = save(c.titleKey, spoken(c), !marked.listed(c), says)

    private fun spoken(c: Card): String = nameOf(c, tv.keeping.says)

    /** A film or a show by its key, a program of TV by its channel and its hour (Saved.key). What is taken off can be put back where it stood: the server says how (POST /api/undo). */
    fun save(key: String, name: String, on: Boolean, says: Boolean = true) =
        if (on) marks.set<Unit>(Of.LISTED, key, Marked.YES, { if (says) tv.notices.say(listed(name, true), Notices.Kind.GOOD, about(Of.LISTED, key)) }) { client.watchlist(key, true) }
        else marks.set<Undoable>(Of.LISTED, key, Marked.NO, { press ->
            tv.notices.show(listed(name, false), Notices.Kind.GOOD, if (press.undo.isNotEmpty()) Notices.UNDO else null, {
                ask({ client.undo(press.undo) }) {
                    marks.show(Of.LISTED, key, null)
                    hub.did(Of.LISTED.what)
                }
            }, about = about(Of.LISTED, key))
        }) { client.unwatchUndoable(key) }

    /** Of a film, an episode, a season ("<show>/<n>") or a show. */
    fun seen(key: String, name: String, on: Boolean, was: Boolean) =
        marks.set(Of.SEEN, key, Marked.of(on), { watched("Marked $name as ${if (on) "watched" else "unwatched"}", it, listOf(key), was != on) }) { client.seenUndoable(key, on) }

    /** Many at once, such as everything up to this episode. */
    fun seen(keys: List<String>, on: Boolean, say: String) {
        if (keys.isEmpty()) return
        keys.forEach { marks.show(Of.SEEN, it, Marked.of(on)) }
        marks.tell(Of.SEEN, keys[0], null, { watched(say, it, keys, true) }) { client.seenUndoable(keys, on).also { a -> if (a is Failed) keys.forEach { marks.show(Of.SEEN, it, null) } } }
    }

    /** Undo is the house giving back all it wrote over: the marks and places of every episode under what was marked, which no screen could list and write again. */
    private fun watched(say: String, press: Undoable, keys: List<String>, changed: Boolean) =
        tv.notices.show(say, Notices.Kind.GOOD, if (changed && press.undo.isNotEmpty()) Notices.UNDO else null, {
            ask({ client.undo(press.undo) }) {
                keys.forEach { marks.show(Of.SEEN, it, null) }
                hub.did(Of.SEEN.what)
            }
        }, about = keys.map { about(Of.SEEN, it).single() })

    /**
     * "Not for me" takes it off every shelf, so like everything that takes something away it is told to the house only when Undo has passed, and the sentence says what is about to happen and not that it has.
     * Said of an episode, it is said of its show.
     */
    fun judge(c: Card, verdict: String) {
        val key = (if (c.kind == "program") c.about else c.titleKey)
        val was = marked[Of.TASTE, key]
        fun tell(v: String, yes: () -> Unit) = marks.tell<Unit>(Of.TASTE, key, was, { yes() }) { client.judge(key, v.ifEmpty { null }) }
        val before = marked.taste(c)
        marks.show(Of.TASTE, key, verdict)
        when (verdict) {
            // Rated anew on another device while this waits, it is theirs that holds.
            Marked.LESS -> tv.notices.undo(
                "Removing ${spoken(c)} from your suggestions.", { marks.show(Of.TASTE, key, was) }, { tell(verdict) {} }, about(Of.TASTE, key),
                moved = {
                    client.taste().orNull()?.let { t ->
                        val now = if (t.less.any { it.titleKey == key }) Marked.LESS else if (t.more.any { it.titleKey == key }) Marked.MORE else ""
                        if (now == before) null else "${spoken(c)} was rated meanwhile, so it was not removed."
                    }
                },
                lost = { why ->
                    marks.show(Of.TASTE, key, null)
                    if (why.isNotEmpty()) tv.notices.say(why, Notices.Kind.WARN)
                },
            )
            Marked.MORE -> tell(verdict) { tv.notices.say("You'll see more like ${spoken(c)}", Notices.Kind.GOOD, about(Of.TASTE, key)) }
            else -> tell("") { tv.notices.say("Rating removed: ${spoken(c)}", about = about(Of.TASTE, key)) }
        }
    }

    /** Quietly, for a page on which many are said in a row. */
    fun likes(c: Card, on: Boolean) {
        val was = marked[Of.TASTE, c.titleKey]
        marks.show(Of.TASTE, c.titleKey, if (on) Marked.MORE else "")
        marks.tell<Unit>(Of.TASTE, c.titleKey, was) { client.judge(c.titleKey, if (on) Marked.MORE else null) }
    }

    /** A show in progress stands for the episode it would play. The house has no way back for a place, so it is told only when Undo has passed: the sentence says what is about to happen. */
    private fun forget(c: Card) {
        val key = c.play?.key ?: c.key
        marks.show(Of.FORGOTTEN, key, Marked.YES)
        // Watched on elsewhere while this waits, the place is another one, and it stays.
        tv.notices.undo(
            "Removing ${spoken(c)} from Continue watching.", { marks.show(Of.FORGOTTEN, key, null) }, { marks.tell<Unit>(Of.FORGOTTEN, key, null) { client.forgetPlace(key) } }, about(Of.SEEN, key),
            moved = {
                client.library().orNull()?.let { l ->
                    val now = l.`continue`.firstOrNull { (it.play?.key ?: it.key) == key }
                    if (now == null) "" else if (now.progress?.pos == c.progress?.pos) null else "${spoken(c)} was watched meanwhile, so it was not removed."
                }
            },
            lost = { why ->
                marks.show(Of.FORGOTTEN, key, null)
                if (why.isNotEmpty()) tv.notices.say(why, Notices.Kind.WARN)
            },
        )
    }

    fun follow(team: String, name: String, on: Boolean, says: Boolean = true) =
        marks.set<Unit>(Of.FOLLOWED, team, Marked.of(on), { if (says) tv.notices.say(if (on) "You follow $name, and their games come first" else "You don't follow $name anymore", Notices.Kind.GOOD, about(Of.FOLLOWED, team)) }) { client.follow(team, on) }

    // ---- what is to come ----

    /** [id]: of a game its key, of a program its channel and its hour (Menus.reminder). */
    fun remind(id: String, channel: String, title: String, start: Long, on: Boolean) = if (on) tv.keeping.remind(channel, start, title, id = id) else tv.keeping.forgetReminder(id)

    private fun recordGame(key: String, title: String, begins: Long, ends: Long, feed: String? = null) {
        val start = if (begins > 0) begins else now
        tv.keeping.record(feed ?: key, start, if (ends > 0) ends else start + 3 * 3600, title, game = key)
    }

    /** Something that is only right when the house has said yes. */
    fun <T> ask(what: suspend () -> Answer<T>, no: () -> Unit = {}, yes: (T) -> Unit) {
        tv.scope.launch {
            when (val it = what()) {
                is Good -> yes(it.value)
                is Failed -> {
                    no()
                    tv.notices.say(it.say, Notices.Kind.WARN)
                }
            }
        }
    }

    // ---- elsewhere ----

    /** A trailer is somebody else's page: whatever the box opens it with. */
    fun trailer(url: String) = try {
        tv.app.startActivity(Intent(Intent.ACTION_VIEW, url.toUri()).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    } catch (_: ActivityNotFoundException) {
        tv.notices.say("No app on this TV can play trailers", Notices.Kind.WARN)
    } catch (_: SecurityException) { // one that is there lets only its own in
        tv.notices.say("The trailer app on this TV did not open", Notices.Kind.WARN)
    }
}

/** What a sentence speaks of, as the house names a change of it (Notices.heard). */
internal fun about(of: Of, key: String) = listOf("${if (of == Of.FORGOTTEN) Of.SEEN.what else of.what}/$key")

private fun listed(name: String, on: Boolean) = if (on) "Added $name to your watchlist" else "Removed $name from your watchlist"

/** An episode by its show, because that is what it is called on a shelf; a recording that goes by its channel with its hour. */
fun nameOf(c: Card, say: Say): String = if (c.kind == "episode") listOf(c.title, Say.episode(c.key)).filter { it.isNotEmpty() }.joinToString(" ") else say.called(c)

/** The parts of a menu: watching, keeping, and what somebody thinks of it. */
private fun partOf(d: Do) = when (d) {
    Do.FEED -> 1
    Do.LIST, Do.SAVE, Do.SEEN, Do.FORGET, Do.FORGET_ENTRY -> 2
    Do.MORE, Do.LESS, Do.FOLLOW -> 3
    else -> 0
}

fun iconOf(e: Entry): Icon = when (e.does) {
    Do.PLAY -> Icon.PLAY
    Do.RESTART -> Icon.RESTART
    Do.OPEN -> if (e.note.isNotEmpty()) Icon.LIBRARY else Icon.INFO // what the library has of a program is named beside it
    Do.ABOUT -> Icon.INFO
    Do.EPISODES -> Icon.SHOWS
    Do.PROGRAMS -> Icon.CALENDAR
    Do.IN_GUIDE, Do.LISTINGS -> Icon.GUIDE
    Do.STAR, Do.FOLLOW -> if (e.on) Icon.STAR_ON else Icon.STAR
    Do.NAME, Do.CHANGE -> Icon.EDIT
    Do.NUMBER -> Icon.KEYBOARD
    Do.LOGO -> Icon.SHAPE
    Do.SHIFT -> Icon.CLOCK
    Do.LOCK -> if (e.on) Icon.UNLOCK else Icon.LOCK
    Do.MOVE -> Icon.GRIP
    Do.HIDE -> if (e.on) Icon.CHECK else Icon.CLOSE
    Do.FORGET, Do.FORGET_ENTRY -> Icon.CLOSE
    Do.RECORD -> Icon.RECORD
    Do.UNRECORD -> if (e.of?.state == "recording") Icon.STOP else Icon.CLOSE // there is nothing to stop before it has begun
    Do.RECORD_ALL -> Icon.LOOP
    Do.TIMES -> Icon.EDIT
    Do.REMIND_AT, Do.RECORD_AT -> Icon.CLOCK
    Do.LISTS -> Icon.PLUS
    Do.VERSIONS -> Icon.QUALITY
    Do.START -> Icon.TV
    Do.REMIND -> if (e.on) Icon.BELL_ON else Icon.BELL
    Do.ANYWAY -> Icon.TV
    Do.BESIDE -> Icon.DOCK
    Do.ELSEWHERE -> Icon.OUTSIDE
    Do.FEED -> Icon.CHANNELS
    Do.LIST, Do.SAVE -> if (e.on) Icon.CHECK else Icon.PLUS
    Do.SEEN -> Icon.CHECK
    Do.MORE -> if (e.on) Icon.CHECK else Icon.THUMB
    Do.LESS -> if (e.on) Icon.CHECK else Icon.THUMB_DOWN
    Do.SEARCH -> Icon.SEARCH
}
