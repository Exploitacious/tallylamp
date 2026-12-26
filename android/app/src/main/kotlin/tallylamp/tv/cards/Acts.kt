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
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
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
import tallylamp.core.browse.Say
import tallylamp.core.browse.titleKey
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelDetail
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Program
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.Target
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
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

    val may: May get() = hub.boot.value.let { May(record = it?.features?.recording != false && it?.profile?.kind != "kid") }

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

    fun menu(c: Card, more: List<Pair<Entry, () -> Unit>> = emptyList()) {
        catalogue.saw(c)
        tv.sheets.show("card") {
            Around {
                val m = LocalMarked.current
                val say = LocalSay.current
                val at = LocalNow.current
                val told = catalogue.reminders.now().orEmpty()
                // As it was when it was opened: a line that changes its words under a thumb is pressed for the wrong thing.
                val entries = remember(c, told.size) { Menus.of(c, m, at, may, told.any { it.key == Menus.reminder(c) }) }
                SideSheet(nameOf(c), factsOf(c, m, say, at).joinToString(", ")) {
                    Entries(entries) { does(it, c) }
                    if (more.isNotEmpty()) Box(Modifier.height(look.space.s8))
                    for ((e, act) in more) EntryRow(e, false) { tv.sheets.close("card"); act() }
                }
            }
        }
    }

    @Composable
    private fun Entries(all: List<Entry>, onPress: (Entry) -> Unit) = all.forEachIndexed { i, e ->
        if (i > 0 && partOf(all[i - 1].does) != partOf(e.does)) Box(Modifier.height(look.space.s8))
        EntryRow(e, i == 0) {
            tv.sheets.close("card")
            onPress(e)
        }
    }

    @Composable
    private fun EntryRow(e: Entry, first: Boolean, onPress: () -> Unit) =
        ListRow(e.label, onPress, Modifier.focusName("entry/${e.does}${e.arg}", begins = first), e.note, icon = iconOf(e))

    fun does(e: Entry, c: Card) {
        when (e.does) {
            Do.PLAY -> play(c)
            Do.RESTART -> tv.watch(c.copy(play = (c.play ?: Target(c.key)).copy(at = 0.0)))
            Do.OPEN, Do.EPISODES -> open(c)
            Do.LATER -> schedule(c)
            Do.STAR -> star(c)
            Do.HIDE -> hide(c)
            Do.RECORD -> if (c.kind == "event") recordGame(c.key, c.title, c.starts, c.ends) else record(c)
            Do.RECORD_ALL -> recordAll(c)
            Do.REMIND -> remind(Menus.reminder(c), c.key, c.title, c.starts, !e.on)
            Do.ANYWAY -> tv.watch(c.copy(play = c.play ?: Target(c.key)))
            Do.LIST -> list(c)
            Do.SEEN -> seen(c.key, nameOf(c), !e.on, c.seen)
            Do.FORGET -> forget(c)
            Do.MORE -> judge(c, if (e.on) "" else Marked.MORE)
            Do.LESS -> judge(c, if (e.on) "" else Marked.LESS)
            Do.SEARCH -> tv.open(Page.Search(c.title))
            Do.FEED, Do.FOLLOW, Do.FORGET_ENTRY -> Unit // a game's and the history's: they have what it takes
        }
    }

    /** What somebody can do with a game, which knows its feeds and its sides. OK on one that has not begun opens this too. */
    fun game(e: EventCard, among: List<EventCard>) = tv.sheets.show("card") {
        Around {
            val m = LocalMarked.current
            val say = LocalSay.current
            val at = LocalNow.current
            val told = catalogue.reminders.now().orEmpty()
            val teams = catalogue.library.now()?.teams.orEmpty()
            val recs = catalogue.recordings.now().orEmpty()
            val rec = recs.firstOrNull { r -> r.state in setOf("scheduled", "recording", "waiting") && kotlin.math.abs(r.start - e.begins) < 3600 && (r.card.title == e.title || e.feeds.any { it.channel == r.channel }) }
            val entries = remember(e, told.size, teams.size, recs.size) { Menus.game(e, m, at, may, told.any { it.key == e.key }, rec != null) { key -> teams.any { it.key == key } } }
            val when_ = if (Board.isLive(e, at)) "${Say.span(at - e.begins)} in" else if (e.begins > 0) say.around(e.begins, at) else ""
            SideSheet(e.title, listOf(Board.league(e), when_, e.note).filter { it.isNotEmpty() }.joinToString(", ")) {
                Entries(entries) {
                    when (it.does) {
                        Do.PLAY, Do.ANYWAY -> playGame(e, among)
                        Do.FEED -> playGame(e, among, it.arg)
                        Do.REMIND -> remind(e.key, e.key, e.title, e.begins, !it.on)
                        Do.RECORD -> if (it.on) rec?.let { r -> unrecord(r.id, e.key, e.title) } else recordGame(e.key, e.title, e.begins, e.ends, e.feeds.firstOrNull()?.channel)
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

    fun list(c: Card) {
        val on = !marked.listed(c)
        marks.set(Of.LISTED, c.titleKey, Marked.of(on)) { client.watchlist(c.titleKey, on) }
        tv.notices.say(if (on) "${nameOf(c)} is on your list" else "${nameOf(c)} is off your list", Notices.Kind.GOOD)
    }

    fun star(c: Card) {
        val on = !marked.star(c)
        marks.set(Of.STAR, c.key, Marked.of(on)) { client.favorite(c.key, on) }
        tv.notices.say(if (on) "${c.title} is a favorite" else "${c.title} is no favorite any more", Notices.Kind.GOOD)
    }

    /** Of a film, an episode, a season ("<show>/<n>") or a show. */
    fun seen(key: String, name: String, on: Boolean, was: Boolean) {
        fun set(to: Boolean) = marks.set(Of.SEEN, key, Marked.of(to)) { client.seen(key, to) }
        set(on)
        tv.notices.show("$name is marked as ${if (on) "watched" else "not watched"}", Notices.Kind.GOOD, if (was != on) "Undo" else null, { set(!on) })
    }

    /** Many at once, such as everything up to this episode. */
    fun seen(keys: List<String>, on: Boolean, say: String) {
        if (keys.isEmpty()) return
        fun set(to: Boolean) {
            keys.forEach { marks.show(Of.SEEN, it, Marked.of(to)) }
            marks.tell(Of.SEEN, keys[0], null) { client.seen(keys, to).also { a -> if (a is Failed) keys.forEach { marks.show(Of.SEEN, it, null) } } }
        }
        set(on)
        tv.notices.show(say, Notices.Kind.GOOD, "Undo", { set(!on) })
    }

    /**
     * "Not for me" takes it off every shelf, so like everything that takes something away it is told to the house only when Undo has passed. Said of an episode, it is said of its show.
     */
    fun judge(c: Card, verdict: String) {
        val key = (if (c.kind == "program") c.about else c.titleKey)
        val was = marked[Of.TASTE, key]
        fun tell(v: String, before: String?) = marks.tell(Of.TASTE, key, before) { client.judge(key, v.ifEmpty { null }) }
        marks.show(Of.TASTE, key, verdict)
        when (verdict) {
            Marked.LESS -> tv.notices.undo("${nameOf(c)} is off your shelves", { marks.show(Of.TASTE, key, was) }, { tell(verdict, was) })
            Marked.MORE -> tell(verdict, was).also { tv.notices.say("You'll see more like ${nameOf(c)}", Notices.Kind.GOOD) }
            else -> tell("", was).also { tv.notices.say("Taken back: ${nameOf(c)}") }
        }
    }

    /** Quietly, for a page on which many are said in a row. */
    fun likes(c: Card, on: Boolean) {
        val was = marked[Of.TASTE, c.titleKey]
        marks.show(Of.TASTE, c.titleKey, if (on) Marked.MORE else "")
        marks.tell(Of.TASTE, c.titleKey, was) { client.judge(c.titleKey, if (on) Marked.MORE else null) }
    }

    private fun hide(c: Card) {
        marks.show(Of.HIDDEN, c.key, Marked.YES)
        tv.notices.undo("${c.title} is hidden", { marks.show(Of.HIDDEN, c.key, null) }) { marks.tell(Of.HIDDEN, c.key, null) { client.hidden(c.key, true) } }
    }

    /** A show in progress stands for the episode it would play. */
    private fun forget(c: Card) {
        val key = c.play?.key ?: c.key
        marks.show(Of.FORGOTTEN, key, Marked.YES)
        tv.notices.undo("${nameOf(c)} is out of Continue watching", { marks.show(Of.FORGOTTEN, key, null) }) { marks.tell(Of.FORGOTTEN, key, null) { client.forgetPlace(key) } }
    }

    fun follow(team: String, name: String, on: Boolean) {
        marks.set(Of.FOLLOWED, team, Marked.of(on)) { client.follow(team, on) }
        tv.notices.say(if (on) "You follow $name. Their games come first" else "You don't follow $name any more", Notices.Kind.GOOD)
    }

    // ---- what is to come ----

    fun remind(id: String, channel: String, title: String, start: Long, on: Boolean) {
        val before = tv.settings.now[All.Recordings.before]
        marks.set(Of.REMINDED, id, Marked.of(on)) { if (on) client.remind(id, ReminderRequest(channel, start, title, before)) else client.forgetReminder(id) }
        tv.notices.say(if (!on) "No reminder for $title" else if (before > 0) "You'll be reminded $before min before $title" else "You'll be reminded when $title begins", Notices.Kind.GOOD)
    }

    private fun record(c: Card) {
        val on = c.on.takeIf { c.kind == "channel" }
        val start = on?.start ?: c.starts
        ask({ client.record(RecordRequest(channel = c.key, start = start, stop = on?.stop ?: c.ends, title = on?.title ?: c.title, fromReel = start <= now)) }) { r ->
            hub.did("recordings")
            val how = when (r.state) {
                "recording" -> "is being recorded"
                "scheduled", "waiting" -> "will be recorded"
                else -> "is kept"
            }
            said("${on?.title ?: c.title} $how", r.clash) { unrecord(r.id, c.id_, on?.title ?: c.title, quiet = true) }
        }
    }

    private val Card.id_ get() = Menus.reminder(this)

    /** Games run long, so it goes on for half an hour after the end that is expected. */
    private fun recordGame(key: String, title: String, begins: Long, ends: Long, feed: String? = null) {
        val start = if (begins > 0) begins else now
        marks.show(Of.RECORDED, key, Marked.YES)
        ask({ client.record(RecordRequest(channel = feed ?: key, start = start, stop = if (ends > 0) ends else start + 3 * 3600, title = title, padStart = 2, padStop = 30, fromReel = start < now, event = key)) }, { marks.show(Of.RECORDED, key, null) }) { r ->
            hub.did("recordings")
            said("$title will be recorded", r.clash) { unrecord(r.id, key, title, quiet = true) }
        }
    }

    private fun recordAll(c: Card) = ask({ client.addSeries(SeriesRule(channel = c.key, title = c.title)) }) { s ->
        hub.did("recordings")
        said("Every new episode of ${c.title} will be recorded", "") { ask({ client.endSeries(s.id) }) { hub.did("recordings") } }
    }

    private fun unrecord(id: Long, key: String, title: String, quiet: Boolean = false) = ask({ client.removeRecording(id) }) {
        marks.show(Of.RECORDED, key, Marked.NO)
        hub.did("recordings")
        if (!quiet) tv.notices.say("$title will not be recorded")
    }

    private fun said(words: String, clash: String, undo: () -> Unit) = tv.notices.show(if (clash.isEmpty()) words else "$words. $clash", if (clash.isEmpty()) Notices.Kind.GOOD else Notices.Kind.WARN, "Undo", undo)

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

    // ---- more ----

    /** What a channel has later: a list, and each of it has its menu. */
    private fun schedule(c: Card) = tv.sheets.show("schedule") {
        Around {
            val at = LocalNow.current
            val say = LocalSay.current
            val m = LocalMarked.current
            val channel = if (c.kind == "program") c.copy(kind = "channel", title = c.sub.ifEmpty { c.title }) else c
            val answer by produceState<Answer<ChannelDetail>?>(null, c.key) { value = client.channel(c.key) }
            SideSheet(channel.title, "What's on later") {
                when (val it = answer) {
                    null -> Waiting()
                    is Failed -> Words(it.say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
                    is Good -> {
                        val coming = it.value.schedule.filter { p -> p.e > at }.take(60)
                        if (coming.isEmpty()) Words("The guide says nothing about this channel.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
                        var day = ""
                        coming.forEachIndexed { i, p ->
                            say.day(p.s, at).let { d -> if (d != day && d != "Today") MenuPart(d); day = d }
                            val card = program(it.value.card, p)
                            val told = m.has(Of.REMINDED, Menus.reminder(card), false)
                            ListRow(p.t, { press(card) }, Modifier.focusName("p/${p.s}", begins = i == 0), listOf(if (p.s <= at) "On now, ${Say.left(p.e - at)}" else say.range(p.s, p.e), p.n.ifEmpty { p.sub }).filter { w -> w.isNotEmpty() }.joinToString(", "), { menu(card) }, if (told) Icon.BELL_ON else null)
                        }
                    }
                }
            }
        }
    }

    private fun program(channel: Card, p: Program) = Card(
        channel.key, "program", p.t, channel.title, logo = channel.logo, plate = channel.plate, hue = p.h.ifEmpty { channel.hue }, number = channel.number, starts = p.s, ends = p.e,
        on = if (p.s <= now) tallylamp.core.wire.OnAir(p.t, p.s, p.e) else null,
    )

    /** A trailer is somebody else's page: whatever the box opens it with. */
    fun trailer(url: String) = try {
        tv.app.startActivity(Intent(Intent.ACTION_VIEW, url.toUri()).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    } catch (_: ActivityNotFoundException) {
        tv.notices.say("There is no app on this TV that plays trailers", Notices.Kind.WARN)
    }
}

/** An episode by its show, because that is what it is called on a shelf. */
fun nameOf(c: Card): String = if (c.kind == "episode") listOf(c.title, Say.episode(c.key)).filter { it.isNotEmpty() }.joinToString(" ") else c.title

/** The parts of a menu: watching, keeping, and what somebody thinks of it. */
private fun partOf(d: Do) = when (d) {
    Do.PLAY, Do.RESTART, Do.OPEN, Do.EPISODES, Do.LATER, Do.ANYWAY, Do.SEARCH, Do.REMIND, Do.RECORD, Do.RECORD_ALL -> 0
    Do.FEED -> 1
    Do.LIST, Do.SEEN, Do.FORGET, Do.STAR, Do.HIDE, Do.FORGET_ENTRY -> 2
    Do.MORE, Do.LESS, Do.FOLLOW -> 3
}

fun iconOf(e: Entry): Icon = when (e.does) {
    Do.PLAY -> Icon.PLAY
    Do.RESTART -> Icon.RESTART
    Do.OPEN -> Icon.INFO
    Do.EPISODES -> Icon.SHOWS
    Do.LATER -> Icon.CALENDAR
    Do.STAR, Do.FOLLOW -> if (e.on) Icon.STAR_ON else Icon.STAR
    Do.HIDE, Do.FORGET, Do.FORGET_ENTRY -> Icon.CLOSE
    Do.RECORD -> Icon.RECORD
    Do.RECORD_ALL -> Icon.LOOP
    Do.REMIND -> if (e.on) Icon.BELL_ON else Icon.BELL
    Do.ANYWAY -> Icon.TV
    Do.FEED -> Icon.CHANNELS
    Do.LIST -> if (e.on) Icon.CHECK else Icon.PLUS
    Do.SEEN -> Icon.CHECK
    Do.MORE -> if (e.on) Icon.CHECK else Icon.THUMB
    Do.LESS -> if (e.on) Icon.CHECK else Icon.THUMB_DOWN
    Do.SEARCH -> Icon.SEARCH
}
