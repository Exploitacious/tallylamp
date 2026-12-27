package tallylamp.tv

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
        Hands.sees("Save for later")
        h.goTo("Save for later")
        h.shot("l01-save-for-later")
        h.ok()
        Hands.sees("is on your list")
        phone { h.phone.watchlist("${archive.first.key}@${was.s}", true) }
        phone { h.phone.watchlist(phone { h.phone.browse("films") }.cards[0].key, true) }
        Hands.onMain { tv.open(Page.MyList) }
        Hands.sees("Saved from TV")
        Hands.until("both of them") { h.hub.catalogue.library.value.value?.programs?.size == 2 }
        h.goTo(was.t)
        h.shot("l02-my-list")
        h.ok()
        h.plays("what the archive has, from its beginning")
        assertTrue("from its beginning: ${h.state.place.at} of ${was.s}", h.state.place.at < was.s + 120)
        h.back()
        Hands.until("back on the list") { tv.pages.top == Page.MyList }
        h.goTo(soon.t, KEYCODE_DPAD_RIGHT, 4)
        h.ok()
        Hands.focusOn("Remind me") // nothing plays it yet, so OK asks what to do about it
        h.goTo("Take off my list")
        h.shot("l03-take-off")
        h.ok()
        Hands.eventually("off the list of the house") { phone { h.phone.library() }.programs.size == 1 }

        h.goTo("Empty", KEYCODE_DPAD_UP, 3).runCatching { }
        Hands.walk(KEYCODE_DPAD_RIGHT, "Empty")
        h.ok()
        Hands.sees("It can be taken back")
        h.shot("l04-empty")
        h.goTo("All of it")
        h.ok()
        Hands.sees("taken off your list")
        Hands.press(KEYCODE_DPAD_DOWN)
        h.ok()
        Hands.eventually("back again") { phone { h.phone.library() }.let { it.programs.size == 1 && it.watchlist.size == 1 } }
        Hands.sees(was.t)
        h.shot("l05-back-again")
        h.goTo("Choose several", KEYCODE_DPAD_UP, 3).runCatching { }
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
        Hands.sees("it can be watched again")
        h.shot("l06-history")
        val all = phone { h.phone.history(playable = false) }.items
        assertEquals(2, all.size)
        Hands.press(KEYCODE_DPAD_UP)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Only what still plays")
        h.ok()
        Hands.eventually("the house keeps that for the person") { phone { h.phone.prefs() }.historyPlayable }
        Hands.until("what nobody can have any more is left out") { h.hub.catalogue.history().items.size < 2 || all.all { it.replay != null } }
        h.shot("l07-only-what-plays")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.sees("it can be watched again")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Watch it again")
        h.shot("l08-its-menu")
        h.goTo("Watch it again")
        h.ok()
        h.plays("again, from its beginning")
        assertTrue("in the archive: ${h.state.place}", (h.state.session?.live?.ends ?: 0) > 0 || h.state.session?.kind != "channel")
        Hands.onMain { h.hub.prefer { it.copy(historyPlayable = false) } }
    }

    @Test
    fun c_everyAnswerOfASearch() {
        val words = listOf("news", "us", "tv", "se", "on", "ar").first { w -> phone { h.phone.search(w) }.groups.any { it.id == "channels" && it.total > it.cards.size } }
        Hands.onMain { tv.open(Page.Search(words)) }
        val g = phone { h.phone.search(words) }.groups.first { it.id == "channels" }
        Hands.sees("All ${g.total}")
        Hands.walk(KEYCODE_DPAD_DOWN, g.cards.first { c -> c.title in Hands.words }.title, 12).runCatching { }
        for (n in 0 until 30) if ("All ${g.total}" !in Hands.focused) Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("All ${g.total}")
        h.shot("l09-all-of-them")
        h.ok()
        Hands.until("the ring is on the first") { Hands.focused.isNotBlank() }
        h.shot("l10-every-channel")
        repeat((g.total + 2) / 3) { Hands.press(KEYCODE_DPAD_DOWN) }
        val last = phone { h.phone.searchAll("channels", words, 0, 200) }.groups.single().cards
        assertEquals("the house gives every one", g.total, last.size)
        Hands.sees(last.last().title)
        h.shot("l11-the-last-of-them")

        // What was looked for is offered again, and forgotten when somebody wants that.
        h.ok()
        Hands.until("it plays") { h.state.card != null }
        Hands.onMain { h.hub.tuner.stop(); tv.only(Page.Home); tv.open(Page.Search()) }
        Hands.sees("Looked for lately")
        Hands.walk(KEYCODE_DPAD_RIGHT, words, 8)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Forget this one")
        h.shot("l12-forget")
        h.ok()
        Hands.until("forgotten") { words !in h.hub.catalogue.looked.value.words }
    }

    @Test
    fun d_recordingsGoStayAndAreMissed() {
        for (r in phone { h.phone.recordings() }) phone { h.phone.removeRecording(r.id) }
        val (a, b, x) = h.channels.filter { it.key != archive.first.key }
        for ((c, name) in listOf(a to "Zebra Hour", b to "Apple Hour")) {
            val r = phone { h.phone.record(RecordRequest(c.key, 0, now + 3600, name, fromReel = true)) }
            Hands.eventually("$name has a picture") { phone { h.phone.recordings() }.first { it.id == r.id }.since > 0 }
            Thread.sleep(if (c == a) 12_000 else 5000)
            phone { h.phone.stopRecording(r.id) }
        }
        // One whose channel does not come: at its end there is nothing of it, and the page says why.
        val sources = phone { h.phone.channel(x.key) }.channel.variants.map { it.source }
        for (s in sources) Evening.panel("fail?source=$s&mode=refuse")
        phone { h.phone.record(RecordRequest(x.key, now + 3, now + 48, "Mango Hour", fromReel = false)) }

        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("Zebra Hour")
        Hands.sees("Apple Hour")
        Hands.walk(KEYCODE_DPAD_UP, "Newest first", 6).runCatching { h.goTo("Newest first", KEYCODE_DPAD_UP, 6) }
        h.ok()
        Hands.sees("By name")
        h.shot("l13-order")
        h.goTo("By name")
        h.ok()
        Hands.until("by their names") { tv.keeping.kept()!!.single.map { it.card.title }.take(2) == listOf("Apple Hour", "Zebra Hour") }
        h.shot("l14-by-name")
        h.goTo("Zebra Hour")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Delete it by itself")
        h.ok()
        Hands.focusOn("As the house has it: never")
        h.goTo("After 7 days")
        h.shot("l15-goes-after")
        h.ok()
        Hands.sees("Deleted on ")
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
}
