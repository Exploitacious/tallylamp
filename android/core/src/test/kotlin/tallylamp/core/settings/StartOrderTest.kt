package tallylamp.core.settings

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.pages.LeftAt
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.pages.Start

/** The order that the page of settings shows is the one in which Start decides: every combination is tried against it. */
class StartOrderTest {
    private val now = 100 * 60_000L
    private val watching = Pages(Page.Watching)
    private val movies = Pages(listOf(Page.Home, Page.Movies))

    private fun start(s: Settings, pages: Pages?, ago: Long, title: Boolean = false, closed: Boolean = false) =
        Start.of(s, known = true, person = true, last = true, left = pages?.let { LeftAt(it, now - ago, 1) }, now = now, boot = 1, title = title, closed = closed)

    @Test
    fun `what the page says is what happens`() {
        for (opens in Opens.entries) for (within in listOf(0, 5)) for (resume in listOf(true, false)) for (ask in listOf(true, false)) {
            val s = Settings().with(All.ThisTv.opens, opens).with(All.ThisTv.asLeft, within).with(All.ThisTv.resume, resume).with(All.Locks.ask, ask).with(All.ThisTv.channel, "c:us:harbor-news")
            val said = startOrder(s, "Harbor News", pin = false)
            val at = "$opens within=$within resume=$resume ask=$ask: $said"
            if (ask) {
                assertEquals(at, Page.People, start(s, movies, 60_000).pages.top)
                assertEquals(at, "It asks who's watching.", said.first())
                continue
            }
            // A moment away: the screen that was left, exactly when the page says so.
            val back = start(s, movies, 60_000)
            if (said.first().startsWith("Back within")) assertEquals(at, movies, back.pages)
            else if (opens != Opens.AS_LEFT) assertTrue(at, back.pages != movies)
            // A full-screen video a moment ago does not come back to whoever begins at Home.
            if (within > 0) assertEquals(at, "unless that was full-screen video" in said.first(), start(s, watching, 60_000).pages.top != Page.Watching)
            // Long ago, with a movie that was left in the middle.
            val later = start(s, movies, 60 * 60_000, title = true)
            val resumes = said.any { it.startsWith("Otherwise a movie") }
            assertEquals(at, resumes, later.pages == watching && later.plays == Start.Plays.AsItWas)
            // And long ago with nothing left unfinished: what the last line says.
            val plain = start(s, movies, 60 * 60_000)
            val expected = when (opens) {
                Opens.HOME -> Start(Pages(Page.Home), Start.Plays.Nothing)
                Opens.GUIDE -> Start(Pages(Page.Guide), Start.Plays.Last)
                Opens.CHANNEL -> Start(watching, Start.Plays.Channel("c:us:harbor-news"))
                Opens.LAST -> Start(watching, Start.Plays.Last)
                Opens.AS_LEFT -> Start(movies, Start.Plays.Last)
            }
            assertEquals(at, expected, plain)
            val words = mapOf(Opens.HOME to "Home.", Opens.GUIDE to "guide", Opens.CHANNEL to "Harbor News.", Opens.LAST to "last channel", Opens.AS_LEFT to "screen you left.")
            assertTrue(at, words.getValue(opens) in said.last())
        }
    }

    @Test
    fun `a PIN comes first, and no channel chosen is the last one`() {
        val s = Settings().with(All.ThisTv.opens, Opens.CHANNEL)
        assertEquals("It asks for an adult's PIN.", startOrder(s, null, pin = true).first())
        assertEquals(Page.Closed, start(s, null, 0, closed = true).pages.top)
        assertTrue("last channel" in startOrder(s, null, pin = false).last())
        assertEquals(Start.Plays.Last, start(s, null, 0).plays)
    }
}
