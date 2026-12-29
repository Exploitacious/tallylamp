package tallylamp.tv

import tallylamp.core.browse.Menus
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import kotlin.concurrent.thread
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Beat
import tallylamp.core.wire.Card
import tallylamp.core.wire.Caps
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Program
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Target
import tallylamp.tv.cards.Acts

/** What stays: programs saved for later, the history with what can be had again, every answer of a search, and recordings in an order, with a day on which they go, or missed. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class ListsThatStayTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val now get() = System.currentTimeMillis() / 1000

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun <T> phone(ask: suspend () -> Answer<T>): T = runBlocking { when (val a = ask()) { is Good -> a.value; is Failed -> error("${a.code}: ${a.say}") } }

    @Before
    fun begin() {
        h.begin()
        Hands.onMain { tv.sheets.clear(); h.hub.tuner.stop(); tv.only(Page.Home) }
        Thread.sleep(400)
    }

    /** A channel with an archive, and what it has shown. */
    private val archive: Pair<Card, List<Program>> by lazy {
        h.channels.firstNotNullOf { c -> phone { h.phone.channel(c.key) }.let { d -> if (d.channel.catchup > 0) c to d.schedule.filter { it.e < now - 600 && it.s > now - d.channel.catchup * 86_400 + 7200 } else null } }
    }

    @Test
    fun a_programsAreSavedForLater() {
        phone { h.phone.emptyWatchlist("all") }
        val c = h.channels.first { it.key != archive.first.key }
        val soon = phone { h.phone.channel(c.key) }.schedule.first { it.s > now + 1200 }
        val was = archive.second.last()
        val card = Card(c.key, "program", soon.t, sub = c.title, starts = soon.s, ends = soon.e)
        Hands.onMain { Acts(tv, h.hub).menu(card) }
        Hands.sees(Menus.LIST)
        h.goTo(Menus.LIST)
        h.shot("l01-save-for-later")
        h.ok()
        Hands.sees("to your watchlist")
        phone { h.phone.watchlist("${archive.first.key}@${was.s}", true) }
        phone { h.phone.watchlist(phone { h.phone.browse("films") }.cards[0].key, true) }
        Hands.onMain { tv.open(Page.MyList) }
        Hands.sees("Saved programs")
        Hands.until("both of them") { h.hub.catalogue.library.value.value?.programs?.size == 2 }
        h.goTo(was.t)
        h.shot("l02-my-list")
        h.ok()
        h.plays("what the archive has, from its beginning")
        assertTrue("from its beginning: ${h.state.place.at} of ${was.s}", h.state.place.at < was.s + 120)
        Hands.onMain { h.hub.tuner.stop(); tv.only(Page.MyList) } // what is on now comes first on the way back, and that is another test's
        Hands.sees("Saved programs")
        h.goTo(soon.t, KEYCODE_DPAD_RIGHT, 4)
        h.ok()
        Hands.focusOn("Remind me") // nothing plays it yet, so OK asks what to do about it
        h.goTo(Menus.UNLIST)
        h.shot("l03-take-off")
        h.ok()
        Hands.eventually("off the list of the house") { phone { h.phone.library() }.programs.size == 1 }

        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Clear")
        h.ok()
        Hands.sees("You can undo this")
        h.shot("l04-empty")
        h.goTo("Everything")
        h.ok()
        Hands.sees("from your watchlist")
        Hands.press(KEYCODE_DPAD_DOWN)
        h.ok()
        Hands.eventually("back again") { phone { h.phone.library() }.let { it.programs.size == 1 && it.watchlist.size == 1 } }
        Hands.sees(was.t)
        h.shot("l05-back-again")
    }

    @Test
    fun b_theHistoryKnowsWhatCanBeHadAgain() {
        phone { h.phone.forgetAllHistory() }
        val c = archive.first
        val none = h.channels.first { x -> x.key != c.key && phone { h.phone.channel(x.key) }.channel.catchup == 0 }
        // A channel counts after two minutes. A phone watches the one and then the other, a little longer than that.
        val caps = Caps(nativeHls = false, mse = false, hevc = true, hevc10 = true, av1 = false, ac3 = true, eac3 = true, hdr = true, maxHeight = 2160, channels = 8, tallest = 2160, mkv = true)
        val watching = thread {
            for (x in listOf(none, c)) runBlocking {
                val s = (h.phone.play(PlayRequest(Target(x.key), caps, "original"), 20.seconds) as PlayAnswer.Playing).session
                for (n in 1..27) {
                    h.phone.beat(s.id, Beat(n, now.toDouble() - 8, "playing", if (n == 1) 0.0 else 5.0, 5.0, 0, act = if (n == 1) "play" else ""))
                    Thread.sleep(5000)
                }
                h.phone.end(s.id, null)
            }
        }
        watching.join()
        Hands.onMain { tv.open(Page.History()) }
        Hands.sees("available to watch again")
        h.shot("l06-history")
        val all = phone { h.phone.history(playable = false) }.items
        assertEquals(2, all.size)
        Hands.press(KEYCODE_DPAD_UP)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Only still available")
        h.ok()
        Hands.eventually("the house keeps that for the person") { phone { h.phone.prefs() }.historyPlayable }
        Hands.until("what nobody can have any more is left out") { h.hub.catalogue.history().items.size < 2 || all.all { it.replay != null } }
        h.shot("l07-only-what-plays")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.sees("available to watch again")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Watch again")
        h.shot("l08-its-menu")
        h.goTo("Watch again")
        h.ok()
        h.plays("again, from its beginning")
        assertTrue("in the archive: ${h.state.place}", (h.state.session?.live?.ends ?: 0) > 0 || h.state.session?.kind != "channel")
        Hands.onMain { h.hub.prefer { it.copy(historyPlayable = false) } }
    }

    @Test
    fun c_everyAnswerOfASearch() {
        val kinds = setOf("channels", "films", "shows")
        val words = listOf("news", "us", "the", "harbor", "of", "se").first { w -> phone { h.phone.search(w) }.groups.any { it.id in kinds && it.total > it.cards.size } }
        val g = phone { h.phone.search(words) }.groups.first { it.id in kinds && it.total > it.cards.size }
        val across = if (g.id == "channels") 3 else 5
        Hands.onMain { tv.open(Page.Search(words)) }
        Hands.sees(g.title)
        for (n in 0 until 12) if (g.cards.any { it.title in Hands.focused } && g.title in Hands.words && n > 2) break else Hands.press(KEYCODE_DPAD_DOWN)
        repeat(g.cards.size + 1) { Hands.press(KEYCODE_DPAD_RIGHT) }
        Hands.focusOn("All ${g.total}")
        h.shot("l09-all-of-them")
        h.ok()
        Thread.sleep(1200)
        h.shot("l10-every-one")
        val all = phone { h.phone.searchAll(g.id, words, 0, 200) }.groups.single().cards
        assertEquals("the house gives every one", minOf(200, g.total), all.size)
        assertTrue("the ring is on the first of them: ${Hands.focused}", all[0].title in Hands.focused)
        repeat(minOf(8, (g.total - 1) / across)) { Hands.press(KEYCODE_DPAD_DOWN) }
        Hands.until("further down they are there too") { Hands.focused.isNotBlank() }
        Thread.sleep(800)
        assertTrue("${Hands.focused} is further down", all.indexOfFirst { it.title in Hands.focused } >= minOf(all.lastIndex, 12))
        h.shot("l11-further-down")

        // What was looked for is offered again, and forgotten when somebody wants that.
        h.ok()
        Hands.until("somewhere it leads to") { tv.pages.top !is Page.Search || h.state.card != null }
        Hands.onMain { h.hub.tuner.stop(); tv.only(Page.Home); tv.open(Page.Search()) }
        Hands.sees("Recent searches")
        Hands.walk(KEYCODE_DPAD_RIGHT, words, 8)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Remove from recent searches")
        h.shot("l12-forget")
        h.ok()
        Hands.until("forgotten") { words !in h.hub.catalogue.looked.value.words }
    }

    @Test
    fun d_recordingsGoStayAndAreMissed() {
        for (r in phone { h.phone.recordings() }) phone { h.phone.removeRecording(r.id) }
        val (a, b) = h.channels.filter { it.key != archive.first.key }
        val x = h.channels.first { it.key != a.key && it.key != b.key && phone { h.phone.channel(it.key) }.channel.catchup == 0 } // else the house waits for the archive to have it
        for ((c, name) in listOf(a to "Zebra Hour", b to "Apple Hour")) {
            val r = phone { h.phone.record(RecordRequest(c.key, 0, now + 3600, name, fromReel = true)) }
            Hands.eventually("$name has a picture") { phone { h.phone.recordings() }.first { it.id == r.id }.since > 0 }
            Thread.sleep(if (c == a) 12_000 else 5000)
            phone { h.phone.stopRecording(r.id) }
        }
        // One whose channel does not come: at its end there is nothing of it, and the page says why.
        val sources = phone { h.phone.channel(x.key) }.channel.variants.map { it.source }
        for (s in sources) Evening.panel("fail?source=$s&mode=refuse")
        phone { h.phone.record(tallylamp.core.keep.RecordWrite(channel = x.key, start = now + 3, stop = now + 48, title = "Mango Hour", padStart = 0, padStop = 0)) } // no minutes more, in which the house would go on trying

        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("Zebra Hour")
        Hands.sees("Apple Hour")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        for (n in 0 until 6) if ("Sort: Newest first" !in Hands.focused) Hands.press(if (n < 2) KEYCODE_DPAD_LEFT else KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.sees("By name")
        h.shot("l13-order")
        h.goTo("By name")
        h.ok()
        Hands.until("by their names") { tv.keeping.kept()!!.single.map { it.card.title }.take(2) == listOf("Apple Hour", "Zebra Hour") }
        h.shot("l14-by-name")
        h.goTo("Zebra Hour")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Auto-delete")
        h.ok()
        Hands.focusOn("Default: never")
        h.goTo("After 7 days")
        h.shot("l15-goes-after")
        h.ok()
        Hands.sees("Deletes on ")
        Hands.eventually("kept by the house") { phone { h.phone.recordings() }.first { it.card.title == "Zebra Hour" }.goAfter == 7 }
        h.shot("l16-says-when")

        Hands.eventually("missed", 150_000) { phone { h.phone.recordings() }.any { it.card.title == "Mango Hour" && it.state == "missed" } }
        for (s in sources) Evening.panel("fail?source=$s&mode=off")
        Hands.sees("Missed")
        h.goTo("Mango Hour")
        h.shot("l17-missed")
        assertTrue(phone { h.phone.recordings() }.first { it.card.title == "Mango Hour" }.note.isNotEmpty())
        for (r in phone { h.phone.recordings() }) phone { h.phone.removeRecording(r.id) }
        Hands.onMain { tv.settings.choose(tallylamp.core.settings.All.Recordings.order, tallylamp.core.settings.RecordingOrder.DATE) }
    }

    @Test
    fun e_whatWasWatchedIsAGroup() {
        for (c in h.channels.take(2)) { Hands.onMain { tv.watch(c) }; h.plays(c.title, c.key) }
        Hands.onMain { tv.open(Page.Guide) }
        Thread.sleep(1500)
        Hands.press(KEYCODE_DPAD_LEFT)
        Thread.sleep(700)
        h.shot("l18-groups")
        Hands.press(KEYCODE_BACK)
    }

    @Test
    fun f_clearTakesWhatTheQuestionNamedAndALineKeepsItsWord() {
        phone { h.phone.emptyWatchlist("all") }
        val films = phone { h.phone.browse("films") }.cards
        fun on() = phone { h.phone.library() }.watchlist.map { it.key }.toSet()
        phone { h.phone.watchlist(films[0].key, true) }
        Hands.onMain { tv.open(Page.MyList) }
        Hands.sees(films[0].title)
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Clear")
        h.ok()
        Hands.sees("You can undo this")
        phone { h.phone.watchlist(films[1].key, true) }
        h.goTo("Movies")
        h.ok()
        Hands.sees("Removed 1 movie from your watchlist")
        Hands.eventually("what was counted is off it, and what came since stays") { on() == setOf(films[1].key) }
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Undo")
        h.ok()
        Hands.eventually("and Undo brings that one back") { on() == setOf(films[0].key, films[1].key) }

        // A line that said "Remove" adds nothing, also when another device has removed it meanwhile and this TV has heard.
        val other = films[2]
        Hands.onMain { tv.only(Page.Home); Acts(tv, h.hub).save(other.key, other.title, true) }
        Hands.eventually("on the list") { other.key in on() }
        Hands.onMain { Acts(tv, h.hub).menu(other) }
        h.goTo(Menus.UNLIST)
        phone { h.phone.watchlist(other.key, false) }
        Thread.sleep(2000)
        h.ok()
        Thread.sleep(3000)
        assertTrue("it stays off the list", other.key !in on())
    }
}
