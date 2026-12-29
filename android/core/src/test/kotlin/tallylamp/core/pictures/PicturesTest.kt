package tallylamp.core.pictures

import com.sun.net.httpserver.HttpServer
import java.net.InetAddress
import java.net.InetSocketAddress
import java.time.ZoneOffset
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.browse.Do
import tallylamp.core.browse.Marked
import tallylamp.core.browse.May
import tallylamp.core.browse.Menus
import tallylamp.core.browse.ProgramNow
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.HouseClient
import tallylamp.core.settings.Corner
import tallylamp.core.watch.Way
import tallylamp.core.wire.Beside
import tallylamp.core.wire.Card
import tallylamp.core.wire.Row
import tallylamp.core.wire.Target
import tallylamp.core.words.Say

class PicturesTest {
    /** The server writes hours on the household's clock and sends the moments too: a TV in another zone writes them on its own. */
    @Test
    fun `the hours of what is earlier on a channel are this screen's`() {
        val from = 1_800_000_000L
        val card = Card("c:a", "channel", "A", sub = "4:18 PM to 4:21 PM", subTimed = "\u001f$from\u001f to \u001f${from + 180}\u001f")
        val beside = Beside(rows = listOf(Row("reel", "Earlier on these channels", "wide", listOf(card, Card("f:b", "film", "B", sub = "Drama")))))
        val shown = beside.written(Say(zone = ZoneOffset.UTC), from).rows.single().cards
        assertEquals(listOf("${Say(zone = ZoneOffset.UTC).clock(from)} to ${Say(zone = ZoneOffset.UTC).clock(from + 180)}", "Drama"), shown.map { it.sub })
    }

    private val width = 896f
    private val height = 496f

    @Test
    fun `every picture stands inside the page, has the shape of a television, and none lies over another`() {
        for (n in 1..Tiles.MOST) for (large in listOf(null) + (0 until n)) {
            val a = Tiles.of(n, large, width, height)
            assertEquals(n, a.spots.size)
            val all = a.spots + listOfNotNull(a.more)
            for (s in all) {
                val at = "$n, large $large: $s"
                assertTrue(at, s.x >= -0.5f && s.y >= -0.5f && s.x + s.width <= width + 0.5f && s.y + s.height + 23 <= height + 0.5f)
                assertEquals(at, 16f / 9, s.width / s.height, 0.01f)
                assertTrue("$at: too small to watch", s.width >= 200)
                for (o in all) if (o !== s) assertTrue("$at over $o", s.x + s.width <= o.x || o.x + o.width <= s.x || s.y + s.height + 23 <= o.y || o.y + o.height + 23 <= s.y)
            }
            if (large != null && n > 1) assertTrue("the large one is by far", a.spots.withIndex().all { (i, s) -> i == large || a.spots[large].width > 2 * s.width })
        }
        assertNull("four are all there can be", Tiles.of(4, null, width, height).more)
        assertNull("beside two the place for a third would be a hole in the page", Tiles.of(2, null, width, height).more)
    }

    @Test
    fun `the arrows go to what lies that way, and nowhere from an edge`() {
        fun ways(n: Int, large: Int?, from: Int) = Tiles.of(n, large, width, height).spots.let { s -> Way.entries.associateWith { Tiles.beside(s, from, it) }.filterValues { it != null } }
        assertEquals(mapOf(Way.RIGHT to 1), ways(2, null, 0))
        assertEquals(mapOf(Way.RIGHT to 1, Way.DOWN to 2), ways(4, null, 0))
        assertEquals(mapOf(Way.UP to 1, Way.LEFT to 2), ways(4, null, 3))
        // One is large, and three stand in a column beside it.
        assertEquals("from the large one to the one in the middle beside it", 2, ways(4, 0, 0)[Way.RIGHT])
        assertEquals(mapOf(Way.UP to 1, Way.DOWN to 3, Way.LEFT to 0), ways(4, 0, 2))
        // Every one of them can be reached from every other.
        for (n in 2..4) for (large in listOf(null) + (0 until n)) {
            val s = Tiles.of(n, large, width, height).spots
            val reached = generateSequence(setOf(0)) { had -> (had + had.flatMap { i -> Way.entries.mapNotNull { Tiles.beside(s, i, it) } }).takeIf { it.size > had.size } }.last()
            assertEquals("$n, large $large", (0 until n).toSet(), reached)
        }
    }

    @Test
    fun `a second picture that makes the first one stutter goes, and one that a bad channel stutters beside does not`() {
        // 25 pictures a second, of which so many come late.
        fun plays(alone: Drawn, first: (Int) -> Int, second: (Int) -> Int): Pair<Int, Verdict>? {
            val strain = Strain(alone)
            var a = alone
            var b = Drawn(0, 0)
            for (s in 0..60) {
                val v = strain.look(s * 1000L, a, b)
                if (v != Verdict.FINE) return s to v
                a = Drawn(a.shown + 25 - first(s), a.late + first(s))
                b = Drawn(b.shown + 25 - second(s), b.late + second(s))
            }
            return null
        }
        assertNull("nothing is wrong", plays(Drawn(1000, 3), { 0 }, { 0 }))
        assertNull("while the second one begins everything may stumble", plays(Drawn(1000, 3), { if (it < 3) 12 else 0 }, { if (it < 3) 20 else 0 }))
        val gone = plays(Drawn(1000, 3), { 5 }, { 0 })!!
        assertEquals(Verdict.FIRST_SUFFERS, gone.second)
        assertTrue("within ten seconds: ${gone.first}", gone.first <= 10)
        assertNull("it stuttered as much before", plays(Drawn(800, 200), { 5 }, { 0 }))
        assertEquals(Verdict.SECOND_FAILS, plays(Drawn(1000, 3), { 0 }, { 15 })?.second)
    }

    @Test
    fun `another channel in the large picture begins the count anew`() {
        val strain = Strain(Drawn(1000, 0))
        for (s in 0..9) assertEquals(Verdict.FINE, strain.look(s * 1000L, Drawn(1000 + s * 25, 0), Drawn(s * 25, 0)))
        // Its first seconds are bumpy, and its count is that of a new thing.
        assertEquals(Verdict.FINE, strain.look(10_000, Drawn(5, 20), Drawn(250, 0)))
        assertEquals(Verdict.FINE, strain.look(11_000, Drawn(30, 20), Drawn(275, 0)))
    }

    private val reel = Card("c:us:river", "channel", "River Arts", play = Target("c:us:river", start = 1000, stop = 9000))
    private val film = Card("m:lantern", "film", "The Lantern", play = Target("m:lantern", source = "movie:9"))
    private val said = Beside(listOf(Row("reel", "", "wide", cards = listOf(reel)), Row("films", "", "wide", cards = listOf(film))))

    @Test
    fun `beside what is on stands what the house has, and a channel only while one may come in`() {
        val on = setOf("c:us:harbor")
        assertEquals("the copy that is here", Target("m:lantern", source = "movie:9"), standsBeside(said, Card("m:lantern", "film", "The Lantern"), on))
        assertNull("another film would have to come in", standsBeside(said, Card("m:other", "film", "Other"), on))
        val program = Card("c:us:river", "program", "Quiz", play = Target("c:us:river", start = 2000, stop = 3800))
        assertEquals("a program that lies in the hours on the disk", program.play, standsBeside(said, program, on))
        assertNull("one that began before those", standsBeside(said, program.copy(play = Target("c:us:river", start = 100, stop = 1900)), on))
        val channel = Card("c:us:river", "channel", "River Arts")
        assertNull("as it is now it would need the line", standsBeside(said, channel, on))
        assertEquals("which nobody has", Target("c:us:river"), standsBeside(said.copy(free = true), channel, on))
        assertNull("not beside itself", standsBeside(said.copy(free = true), Card("c:us:harbor", "channel", "Harbor News"), on))
        assertNull("four are enough", standsBeside(said.copy(free = true, full = "Four pictures are on this screen already."), channel, on))
        assertEquals("a locked one asks for the PIN there too", Target("c:us:river"), standsBeside(said.copy(free = true), channel.copy(lock = "shut"), on))
        assertNull("nobody has asked yet", standsBeside(null, channel, on))
    }

    @Test
    fun `the last set comes back as it was written, whatever its names are`() {
        val all = listOf(Kept(Target("c:us:harbor"), "Harbor | News 100%", "channel", heard = true), Kept(Target("c:us:river", start = 5, stop = 9, source = "a|b"), "River Arts", "channel", large = true))
        assertEquals("also which one was heard and which was large", all, LastSet.read(LastSet.write(all)))
        assertEquals(emptyList<Kept>(), LastSet.read(listOf("", "x", "c:1|a|0|||t|", "|0|0|||t|", "c:1|0|0|||t")))
        assertEquals("a line each", "Harbor | News 100%\nRiver Arts", LastSet.say(all))
    }

    @Test
    fun `of a kept set only what the house says is there for whoever asks`() {
        fun golden(name: String) = checkNotNull(javaClass.getResource("/golden/$name.json")).readText()
        val channel = golden("channel")
        // Without a catch-up the hours of a channel are on the disk or nowhere.
        val onDisk = channel.replace("\"catchup\": 2", "\"catchup\": 0").replaceFirst("{", "{\"reel\": [{\"from\": \"2031-03-12T10:00:00Z\", \"to\": \"2031-03-12T13:00:00+01:00\"}],")
        var answers = true
        val server = HttpServer.create(InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0)
        server.createContext("/") { x ->
            val body = if (!answers) null else when (x.requestURI.path) {
                "/api/channels/c:us:harbor-news" -> channel
                "/api/channels/c:us:shut" -> channel.replace("\"hue\": \"news\"", "\"hue\": \"news\", \"lock\": \"shut\"")
                "/api/channels/c:us:disk" -> onDisk
                "/api/titles/m:the-lantern-1978" -> golden("title-film")
                "/api/recordings" -> golden("recordings")
                "/api/events" -> golden("events")
                else -> null
            }
            val bytes = (body ?: "{}").encodeToByteArray()
            x.sendResponseHeaders(if (body == null) 404 else 200, bytes.size.toLong())
            x.responseBody.write(bytes)
            x.close()
        }
        server.start()
        try {
            val house = HouseClient("http://127.0.0.1:${server.address.port}/".toHttpUrl(), CookiesInMemory())
            val at = 1_931_083_200L // 2031-03-12 12:00 UTC, when the hours on the disk end
            fun kept(key: String, start: Long = 0, stop: Long = 0) = Kept(Target(key, start = start, stop = stop), "Old name of $key", "film")
            fun there(vararg set: Kept) = runBlocking { LastSet.there(set.toList(), house, at + 30 * 86_400).map { it.target.key to it.title } }
            val film = kept("m:the-lantern-1978")
            val news = kept("c:us:harbor-news")
            val game = kept("e:20310312:larks-wrens")

            assertEquals(
                "what is there, and a channel under the name it has now",
                listOf("c:us:harbor-news" to "Harbor News", "m:the-lantern-1978" to film.title, "r:1" to "Old name of r:1", game.target.key to game.title),
                there(news, film, kept("r:1"), game),
            )
            assertEquals(
                "not what is locked, gone, or not theirs",
                listOf("c:us:harbor-news" to "Harbor News", "m:the-lantern-1978" to film.title),
                there(news, kept("c:us:shut"), kept("c:us:gone"), film, kept("m:not-for-them"), kept("r:9"), kept("e:over")),
            )
            assertEquals("hours that are still on the disk", 2, there(film, kept("c:us:disk", start = at - 3600, stop = at - 60)).size)
            assertEquals("hours that are not any more, and one alone is no set", 0, there(film, kept("c:us:disk", start = at - 3 * 86_400, stop = at - 2 * 86_400)).size)
            assertEquals("nor what was kept from before them", 0, there(film, kept("c:us:disk", start = at + 3600)).size)
            answers = false
            assertEquals("nothing is named that nobody can tell about", 0, there(news, film).size)
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun `the small picture goes to the corner an arrow points to`() {
        assertEquals(Corner.TOP_LEFT, Corner.TOP_RIGHT.moved(Way.LEFT))
        assertEquals(Corner.BOTTOM_LEFT, Corner.TOP_LEFT.moved(Way.DOWN))
        assertEquals("it is there already", Corner.TOP_RIGHT, Corner.TOP_RIGHT.moved(Way.UP))
        assertEquals(CORNERS.toSet(), CORNERS.flatMap { c -> Way.entries.map { c.moved(it) } }.toSet())
    }

    @Test
    fun `a menu offers what can be done with this one now`() {
        fun tile(p: PictureNow) = PictureMenu.tile(p).map { it.does }
        assertFalse("sound that is here already", PictureDo.SOUND in tile(PictureNow(2, hasSound = true, paused = false)))
        assertFalse("the only one is not closed from here", PictureDo.CLOSE in tile(PictureNow(1, hasSound = true, paused = false)))
        assertFalse("four are all", PictureDo.ADD in tile(PictureNow(4, hasSound = false, paused = false)))
        assertTrue(PictureDo.LIVE in tile(PictureNow(2, hasSound = false, paused = false, behind = true)))
        assertEquals("OK alone does what stands first", PictureDo.FULL, tile(PictureNow(3, false, false)).first())
        assertEquals(PictureDo.SWAP, PictureMenu.corner(PictureNow(2, false, false)).first().does)
    }

    @Test
    fun `the menus of the house offer it where it plays now`() {
        val may = May(beside = true, elsewhere = true)
        val none = Marked()
        fun of(c: Card) = Menus.of(c, none, 100, may).map { it.does }
        assertTrue(listOf(Do.BESIDE, Do.ELSEWHERE).all { it in of(film) && it in of(Card("r:1", "recording", "Quiz")) })
        val soon = ProgramNow("Quiz", start = 200, stop = 300)
        assertFalse("what has not begun plays nowhere", Do.BESIDE in Menus.program(soon, none, 100, may).map { it.does })
        assertTrue(Do.ELSEWHERE in Menus.program(soon, none, 250, may).map { it.does })
        assertFalse("nothing is offered that this box cannot do", Do.ELSEWHERE in Menus.program(soon, none, 250, May()).map { it.does })
    }
}
