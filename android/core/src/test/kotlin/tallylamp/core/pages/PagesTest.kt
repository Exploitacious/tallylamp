package tallylamp.core.pages

import kotlin.random.Random
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.pages.Page.*
import tallylamp.core.pages.Running.*
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Settings

class PagesTest {
    private fun Pages.backs(on: Running) = (back(on) as Back.To).pages

    @Test
    fun `from a page it goes to where they came from`() {
        val there = Pages(Home).open(Movies).open(Title("m:a")).open(Title("m:b"))
        assertEquals(Title("m:a"), there.backs(NOTHING).top)
        assertEquals(Pages(Home), there.backs(NOTHING).backs(NOTHING).backs(NOTHING))
        assertEquals(Back.Out, Pages(Home).back(NOTHING))
    }

    @Test
    fun `for somebody else the page they are on stays, and nothing of the way that led there`() {
        assertEquals(Pages(Home, Title("m:b"), People), Pages(Home, Movies, Title("m:a"), Title("m:b"), People).handedOver())
        assertEquals("words that were searched for are not theirs", Pages(Home, Search(titles = true), People), Pages(Home, Title("m:a"), Search("ashby", titles = true), People).handedOver())
        assertEquals("nor is a title it began with", Pages(Movies, People), Pages(Title("m:a"), Movies, People).handedOver())
        assertEquals(Pages(Guide, Watching), Pages(Guide, Recorded("s"), Watching).handedOver())
        assertEquals(Pages(People), Pages(People).handedOver())
        assertEquals(Pages(Home), Pages(Home).handedOver())
    }

    @Test
    fun `from the full screen it goes to the guide, and from there back to the picture`() {
        assertEquals(Pages(Guide), Pages(Watching).backs(CHANNEL))
        assertEquals("a channel that was opened from Home too", Pages(Home, Guide), Pages(Home, Watching).backs(CHANNEL))
        assertEquals(Pages(Home, Watching), Pages(Home, Guide).backs(CHANNEL))
        assertEquals("the guide is not in the list twice", Pages(Home, Guide), Pages(Guide, Home, Watching).backs(CHANNEL))
        assertEquals("with nothing on, the guide is a page like any other", Pages(Home), Pages(Home, Guide).backs(NOTHING))
        assertEquals("a picture that stopped", Pages(Guide), Pages(Watching).backs(NOTHING))
    }

    @Test
    fun `from one of several pictures that has the whole screen it goes back to all of them`() {
        val full = Pages(Page.Home, Page.Watching).open(Page.Pictures).open(Page.Watching)
        assertEquals(Page.Pictures, full.backs(Running.CHANNEL).top)
        assertEquals("a movie among them is no other than a channel", Page.Pictures, full.backs(Running.TITLE).top)
        assertEquals("without them it is the guide, as always", Page.Guide, Pages(Page.Home, Page.Watching).backs(Running.CHANNEL).top)
    }

    @Test
    fun `a film goes back to the page it was started from`() {
        assertEquals(Pages(Movies, Title("m:a")), Pages(Movies, Title("m:a"), Watching).backs(TITLE))
        assertEquals("one that the app came up with", Pages(Guide), Pages(Watching).backs(TITLE))
    }

    @Test
    fun `nobody goes back into a film they have left`() {
        var at = Pages(Home, Movies, Title("m:a"), Watching)
        for (to in listOf(Title("m:a"), Movies, Home)) {
            at = at.backs(TITLE)
            assertEquals(to, at.top)
        }
        assertEquals("and at the end there is television", Back.Tv, at.back(TITLE))
        assertEquals("from the guide too", Back.Tv, Pages(Guide).back(TITLE))
        assertEquals(Pages(Home), Pages(Home, Guide).backs(TITLE))
        assertEquals("a search that was opened over the film leads back to it", Pages(Movies, Title("m:a"), Watching), Pages(Movies, Title("m:a"), Watching, Search()).backs(TITLE))
    }

    @Test
    fun `opened again, a page comes to the top`() {
        val there = Pages(Home).open(Movies).open(Search("harbor")).open(Home)
        assertEquals(Pages(Movies, Search("harbor"), Home), there)
        assertEquals("the same page, whatever it was opened with", Pages(Movies, Home, Search("lantern")), there.open(Search("lantern")))
        assertEquals("pressed twice", there, there.open(Home))
    }

    @Test
    fun `at the gate there is no way around, and behind it they go on where they were`() {
        assertEquals("nobody is let in any more", Pages(Pairing), Pages(Home, Movies).open(Pairing))
        assertEquals(Back.Out, Pages(Pairing).back(NOTHING))
        assertEquals(Back.Out, Pages(People).back(CHANNEL))
        assertEquals(Pages(Watching), Pages(Pairing).open(People).through(Watching))
        assertEquals("another person was picked under way", Pages(Home), Pages(Home).open(People).through(Watching))
        assertEquals("or not after all", Pages(Home), Pages(Home).open(People).backs(NOTHING))
    }

    @Test
    fun `no press of Back leaves while something plays, whatever way somebody took`() {
        val to = listOf(Watching, Guide, Home, Movies, Shows, Events, Title("m:a"), Title("m:b"), Search(), MyList, Recordings, Settings("GUIDE"))
        val dice = Random(4)
        repeat(20_000) {
            var pages = Pages(to[dice.nextInt(to.size)])
            repeat(dice.nextInt(40)) { pages = if (dice.nextInt(3) > 0) pages.open(to[dice.nextInt(to.size)]) else (pages.back(CHANNEL) as Back.To).pages }
            assertEquals("each is there once", pages.all.size, pages.all.map { it.id }.toSet().size)
            for (on in listOf(CHANNEL, TITLE)) assertTrue("$pages", pages.back(on) != Back.Out)
            // And with nothing on, they are out after as many presses as there are pages.
            var n = 0
            var at: Back = Back.To(pages)
            while (at is Back.To) {
                at = at.pages.back(NOTHING)
                n++
            }
            assertTrue("$n presses from $pages", n <= pages.all.size + 1)
        }
        var deep = Pages(Home)
        for (i in 0 until 500) deep = deep.open(Title("m:$i"))
        assertTrue("nobody remembers 500 steps", deep.all.size < 30 && deep.all.first() == Home && deep.top == Title("m:499"))
    }

    @Test
    fun `what was opened from the box's home screen goes home first, and from there it is as everywhere`() {
        val there = Pages(listOf(Home, Watching), outside = true)
        assertEquals("a channel too, and not to the guide", Pages(Home), there.backs(CHANNEL))
        assertEquals(Pages(Home), there.backs(TITLE))
        assertEquals("also when it did not come", Pages(Home), there.backs(NOTHING))
        assertEquals("the picture goes on, small, and one more press leads back to it", Pages(Home, Watching), there.backs(CHANNEL).backs(CHANNEL))
        assertEquals("then it is like any other", Pages(Home, Guide), there.backs(CHANNEL).backs(CHANNEL).backs(CHANNEL))
        assertEquals("a page", Pages(Home), Pages(Home, Title("m:a")).backs(NOTHING))
        assertEquals("whoever has gone somewhere from there comes back as everywhere", Pages(Home, Guide), there.open(Movies).backs(CHANNEL).backs(CHANNEL))
        assertEquals("asking for what is there already is going nowhere", there, there.open(Watching))
        assertEquals("it can be written down", there, Json.decodeFromString(Pages.serializer(), Json.encodeToString(Pages.serializer(), there)))
        assertEquals("and an app that was there before wrote nothing about it", Pages(Home), Json.decodeFromString(Pages.serializer(), """{"all":[{"type":"home"}]}"""))
    }

    // ---- coming up ----

    /** As a TV box does it: up on the last channel. Out of the box ours begins at Home, which has tests of its own. */
    private val none = Settings().with(All.ThisTv.opens, Opens.LAST)
    private fun start(s: Settings = none, known: Boolean = true, person: Boolean = true, last: Boolean = true, left: LeftAt? = null, now: Long = 1_000_000, boot: Int = 3, closed: Boolean = false) =
        Start.of(s, known, person, last, left, now, boot, closed = closed)

    @Test
    fun `it comes up on the last channel, and a new box in the guide`() {
        assertEquals(Start(Pages(Watching), Start.Plays.Last), start())
        assertEquals(Start(Pages(Guide), Start.Plays.Nothing), start(last = false))
        assertEquals(Start(Pages(Pairing), Start.Plays.Nothing), start(known = false))
        assertEquals(Start(Pages(People), Start.Plays.Nothing), start(person = false))
        assertEquals("asked every time", Start(Pages(People), Start.Plays.Nothing), start(none.with(All.Locks.ask, true)))
    }

    @Test
    fun `where a PIN is asked for at the start nothing else is seen before it`() {
        assertEquals(Start(Pages(Closed), Start.Plays.Nothing), start(closed = true))
        assertEquals("also before the question who is watching", Start(Pages(Closed), Start.Plays.Nothing), start(none.with(All.Locks.ask, true), closed = true))
        val left = LeftAt(Pages(Home, Movies), at = 1_000_000 - 4 * 60_000, boot = 3)
        assertEquals("back from a moment away is no start", left.pages, start(left = left, closed = true).pages)
        assertEquals("and after an hour it is", Pages(Closed), start(left = left.copy(at = 0), now = 3_600_000, closed = true).pages)
        for (minutes in listOf(1, 600)) assertEquals(
            "whoever left the pad unanswered has not been let in by that, with a house that answers or without", Pages(Closed),
            start(left = LeftAt(Pages(Closed), at = 1_000_000 - minutes * 60_000L, boot = 3), closed = true).pages,
        )
        assertTrue("also on the way back from another app", Start.asksFirst(none, LeftAt(Pages(Closed), at = 999_000, boot = 3), 1_000_000, 3, closed = true))
        assertFalse("the house asks for none any more", Start.asksFirst(none, LeftAt(Pages(Closed), at = 999_000, boot = 3), 1_000_000, 3, closed = false))
        assertTrue(Closed.gate)
        assertEquals("through it to where they begin", Pages(Watching), Pages(Closed).through(Watching))
    }

    @Test
    fun `what opens can be chosen`() {
        fun opens(o: Opens) = none.with(All.ThisTv.opens, o)
        assertEquals(Start(Pages(Home), Start.Plays.Nothing), start(opens(Opens.HOME)))
        assertEquals(Start(Pages(Guide), Start.Plays.Last), start(opens(Opens.GUIDE)))
        assertEquals(Start(Pages(Watching), Start.Plays.Channel("c:a")), start(opens(Opens.CHANNEL).with(All.ThisTv.channel, "c:a")))
        assertEquals("none was named", Start(Pages(Watching), Start.Plays.Last), start(opens(Opens.CHANNEL)))
    }

    @Test
    fun `back within a few minutes it is as it was`() {
        val left = LeftAt(Pages(Home, Movies), at = 1_000_000 - 4 * 60_000, boot = 3)
        assertEquals("what somebody stopped stays stopped", Start(left.pages, Start.Plays.AsItWas), start(left = left))
        assertEquals("later it is not", Pages(Watching), start(left = left.copy(at = 1_000_000 - 6 * 60_000)).pages)
        assertEquals("unless that is what they want", left.pages, start(none.with(All.ThisTv.opens, Opens.AS_LEFT), left = left.copy(at = 0)).pages)
        assertEquals("the box was off in between, and its clock began anew", Pages(Watching), start(left = left.copy(boot = 2)).pages)
        assertEquals("never", Pages(Watching), start(none.with(All.ThisTv.asLeft, 0), left = left).pages)
        assertEquals("nobody goes back to a gate", Pages(Watching), start(left = left.copy(pages = Pages(People))).pages)
        assertEquals("it can be written down", left, Json.decodeFromString(LeftAt.serializer(), Json.encodeToString(LeftAt.serializer(), left)))
        val all = Pages(Watching, Guide, Home, Movies, Shows, Events, Title("m:a"), Search("x"), MyList, Recordings, Settings("GUIDE"), People, Pairing)
        assertEquals(all, Json.decodeFromString(Pages.serializer(), Json.encodeToString(Pages.serializer(), all)))
    }

    @Test
    fun `a movie that was left goes before what the app opens with, unless nobody wants that`() {
        fun up(s: Settings, title: Boolean) = Start.of(s, known = true, person = true, last = true, left = LeftAt(Pages(Home), 0), now = 9 * 3600_000L, boot = 0, title = title)
        val home = Settings().with(All.ThisTv.opens, Opens.HOME)
        val last = home.with(All.ThisTv.opens, Opens.LAST)
        assertEquals(Start(Pages(Watching), Start.Plays.AsItWas), up(last, true))
        assertEquals(Start(Pages(Watching), Start.Plays.Last), up(last.with(All.ThisTv.resume, false), true))
        assertEquals("at Home it is the first thing to go on with", Start(Pages(Home), Start.Plays.Nothing), up(home, true))
        assertEquals(Pages(Home), up(home, false).pages)
    }

    @Test
    fun `out of the box it comes up at Home, and never in a picture`() {
        val home = Settings()
        assertEquals(Start(Pages(Home), Start.Plays.Nothing), start(home))
        assertEquals(Start(Pages(Home), Start.Plays.Nothing), start(home, last = false))
        val left = LeftAt(Pages(Guide, Watching), at = 1_000_000 - 60_000, boot = 3)
        assertEquals("not a minute after a channel was left either", Start(Pages(Home), Start.Plays.Nothing), start(home, left = left))
        assertEquals("but a box that only slept shows what stood there", Start(left.pages, Start.Plays.AsItWas), start(home, left = left.copy(asleep = true)))
        assertEquals("not the next morning", Pages(Home), start(home, left = left.copy(at = 1_000_000 - 3600_000, asleep = true)).pages)
        val page = left.copy(pages = Pages(Home, Title("m:a")))
        assertEquals("a page somebody stepped away from is still there", Start(page.pages, Start.Plays.AsItWas), start(home, left = page))
        assertEquals("not after an hour", Pages(Home), start(home, left = page.copy(at = 1_000_000 - 3600_000)).pages)
        assertEquals("who has to say who they are does that first", Pages(People), start(home, person = false).pages)
    }

    @Test
    fun `what was typed into a form is there after a long absence, unless the TV has to ask who they are`() {
        val left = LeftAt(Pages(Home, Page.Recordings), 0, boot = 3)
        fun up(s: Settings, typed: Boolean, closed: Boolean = false) = Start.of(s, known = true, person = true, last = true, left = left, now = 9 * 3600_000L, boot = 3, closed = closed, typed = typed)
        val usual = Settings() // it opens on Home
        assertEquals("after hours it begins at Home", Pages(Home), up(usual, typed = false).pages)
        assertEquals(Start(left.pages, Start.Plays.AsItWas), up(usual, typed = true))
        assertEquals("the PIN comes first", Pages(Page.Closed), up(usual, typed = true, closed = true).pages)
        assertEquals("and so does who is watching", Pages(Page.People), up(usual.with(All.Locks.ask, true), typed = true).pages)
    }
}

