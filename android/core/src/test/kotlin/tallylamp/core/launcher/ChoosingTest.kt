package tallylamp.core.launcher

import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.WireJson
import tallylamp.core.wire.Boot
import tallylamp.core.wire.Card
import tallylamp.core.wire.Hidden
import tallylamp.core.wire.HiddenGroup
import tallylamp.core.wire.Home
import tallylamp.core.wire.Lead
import tallylamp.core.wire.Library
import tallylamp.core.wire.LockOpen
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Locks
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Progress
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Row
import tallylamp.core.wire.Target

/** What is on the box's home screen for somebody, and what is not. */
class ChoosingTest {
    private val now = 1931130000L // nine in the evening
    private val say = Say(h24 = false)

    private fun Say(h24: Boolean) = tallylamp.core.words.Say(h24, ZoneId.of("UTC-4"))
    private fun <T> golden(name: String, of: kotlinx.serialization.KSerializer<T>): T = WireJson.decodeFromString(of, checkNotNull(javaClass.getResource("/golden/$name.json")).readText())
    private val ready = golden("boot-ready-home", Boot.serializer())

    private fun house(rows: List<Row> = emptyList(), lead: Lead? = null, recent: List<Card> = emptyList(), library: Library = Library(), hidden: Hidden = Hidden(), been: List<String> = recent.map { it.key }) =
        Said(ready.copy(now = now, home = Home(lead, rows), recent = recent), library, hidden, been)

    private fun row(id: String, vararg cards: Card) = Row(id, id, "wide", cards.toList())
    private fun row(id: String, cards: List<Card>) = Row(id, id, "wide", cards)
    private fun film(n: Any, updated: Long = 0, why: String = "", seen: Boolean = false) =
        Card("m:film-$n", "film", "Film $n", year = 1978, why = why, seen = seen, progress = if (updated > 0) Progress(1200.0, 6000.0, updated) else null, play = Target("m:film-$n"))
    private fun show(n: Any, why: String = "") = Card("s:show-$n", "show", "Show $n", year = 2030, why = why)
    private fun episode(show: String, at: String, updated: Long = 0) = Card("s:$show/$at", "episode", "Show $show", sub = "The Long Night", progress = if (updated > 0) Progress(600.0, 2700.0, updated) else null, play = Target("s:$show/$at"))
    private fun channel(n: Any, on: OnAir? = OnAir("Evening Watch", now - 600, now + 1800, "Late Watch")) = Card("c:us:$n", "channel", "Channel $n", hue = "news", on = on, play = Target("c:us:$n"))
    private fun game(n: Any, starts: Long = now - 600, ends: Long = now + 7200) = Card("e:game-$n", "event", "Gulls $n at Otters", sub = "Hockey", hue = "sport", starts = starts, ends = ends, on = if (starts <= now && ends > now) OnAir("x", starts, ends) else null, play = Target("e:game-$n"))
    private fun program(n: Any, why: String = "You watch this", about: String = "", starts: Long = now - 600) =
        Card("c:us:$n", "program", "Program $n", sub = "Channel $n", starts = starts, ends = now + 3600, about = about, why = why, on = if (starts <= now) OnAir("Program $n", starts, now + 3600) else null, play = if (starts <= now) Target("c:us:$n") else null)
    private fun recording(id: Long, state: String = "done", start: Long = now - id * 3600, seen: Boolean = false, place: Progress? = null, code: String = "", channel: String = "c:us:lumen") =
        Recording(id, Card("r:$id", "recording", "Taped $id", sub = "Lumen", seen = seen, progress = place), channel, "Lumen", start, start + 1800, state, code = code, about = "About it.")

    /** Everybody was asked, and nothing is for adults. */
    private fun choose(said: Said, facts: Map<String, Fact> = emptyMap(), stills: Boolean = true, say: tallylamp.core.words.Say = this.say, off: (Tile) -> Boolean = { false }): Tiles =
        asked(said, facts, stills, say, off).tiles

    private fun asked(said: Said, facts: Map<String, Fact>, stills: Boolean = true, say: tallylamp.core.words.Say = this.say, off: (Tile) -> Boolean = { false }, byHand: List<Tile> = emptyList()): Choosing {
        var known = Facts(facts)
        var it = Choosing(said, known, say, stills, off, byHand = byHand)
        var rounds = 0
        while (it.asks.isNotEmpty()) {
            assertTrue("it comes to an end", rounds++ < 6)
            for (key in it.asks) known = known.with(key, Fact(until = Long.MAX_VALUE))
            it = Choosing(said, known, say, stills, off, byHand = byHand)
        }
        return it
    }

    private fun no(vararg keys: String) = keys.associateWith { Fact(no = true, until = Long.MAX_VALUE) }
    private val List<Tile>.ids get() = map { it.id }

    // ---- Watch Next ----

    @Test
    fun `watch next has what somebody is in the middle of and the next episodes, in the order of the house`() {
        val facts = mapOf("m:film-1" to Fact(plot = "Two people keep a lighthouse.", secs = 6060, until = Long.MAX_VALUE), "s:harbor/2/5" to Fact(plot = "The bridge is closed.", secs = 2700, until = Long.MAX_VALUE))
        val rec = recording(7, place = Progress(300.0, 1800.0, now - 900), code = "S4 E66")
        val next = choose(house(library = Library(`continue` = listOf(film(1, now - 60), episode("harbor", "2/5"), episode("pier", "1/2", now - 700), rec.card), recordings = listOf(rec))), facts).next
        assertEquals(listOf("m:film-1", "s:harbor", "s:pier", "r:7"), next.ids)
        val (a, b, c, d) = next
        assertEquals(listOf(Kind.FILM, Kind.EPISODE, Kind.EPISODE, Kind.RECORDING), next.map { it.kind })
        assertEquals("with its place and its length", 1200L to 6000L, a.at to a.secs)
        assertEquals("Two people keep a lighthouse.", a.about)
        assertEquals("1978", a.face.line)
        assertEquals(listOf(2, 5, true, "The Long Night", 2700L, 0L), listOf(b.season, b.number, b.next, b.name, b.secs, b.at))
        assertEquals("S2 E5, The Long Night", b.face.line)
        assertEquals("The bridge is closed.", b.about)
        assertFalse("one that was begun is gone on with", c.next)
        assertEquals("a recording has its number", listOf(4, 66), listOf(d.season, d.number))
        assertTrue("all of it plays, and nothing opens a page", next.none { it.page } && next.map { it.card.play?.key } == listOf("m:film-1", "s:harbor/2/5", "s:pier/1/2", "r:7"))
        assertEquals("a place moves, and is no reason to draw it anew", a.face, choose(house(library = Library(`continue` = listOf(film(1, now + 600)))), facts).next[0].face)
    }

    @Test
    fun `a channel that was left is no entry there`() {
        val next = choose(house(library = Library(`continue` = listOf(channel("a").copy(sub = "You left a minute ago"), game(1), film(1, now))))).next
        assertEquals(listOf("m:film-1"), next.ids)
    }

    @Test
    fun `what is for adults, hidden or unknown is nowhere, wherever it comes from`() {
        val rec = recording(1, place = Progress(300.0, 1800.0, now), channel = "c:us:late")
        val library = Library(
            `continue` = listOf(film("bare", now), episode("bare", "1/1"), rec.card, film(1, now)), watchlist = listOf(film("late"), film(2)),
            favorites = listOf(channel("late"), channel("away"), channel("grouped"), channel("half"), channel("fine")), recordings = listOf(rec, recording(2, channel = "c:us:late"), recording(3)),
        )
        val hidden = Hidden(listOf(Card("c:us:away", "channel", "Away")), listOf(HiddenGroup("group:SPORTS | A", "A", 3)))
        val facts = no("m:film-bare", "s:bare/1/1", "c:us:late", "m:film-late") +
            ("c:us:grouped" to Fact(groups = listOf("SPORTS | A"), until = Long.MAX_VALUE)) + ("c:us:half" to Fact(groups = listOf("SPORTS | A", "NEWS"), until = Long.MAX_VALUE))
        val it = choose(house(library = library, hidden = hidden), facts)
        assertEquals(listOf("m:film-1"), it.next.ids)
        assertEquals("a channel is hidden with all of its groups, as the house has it", listOf("c:us:half", "c:us:fine", "r:3", "m:film-2"), it.row.ids)

        val unknown = Choosing(house(library = library, hidden = hidden), Facts(), say, asking = false).tiles
        assertEquals("when nobody could be asked, what could be for adults stays out", emptyList<String>(), unknown.all.ids)
        val old = Choosing(house(library = library), Facts(mapOf("m:film-1" to Fact(until = now - 1))), say)
        assertTrue("and what was asked long ago is asked again", "m:film-1" in old.asks)
    }

    @Test
    fun `no more is asked than what can stand there`() {
        val many = (1..40).map { channel(it) }
        val it = Choosing(house(library = Library(favorites = many, watchlist = (1..40).map(::film))), Facts(), say)
        assertEquals(6, it.asks.count { it.startsWith("c:") })
        assertEquals(4, it.asks.count { it.startsWith("m:") })
    }

    @Test
    fun `the picture of an episode nobody has seen is not shown to whoever does not want that`() {
        val c = episode("harbor", "2/5").copy(wide = "still")
        val facts = mapOf("s:harbor/2/5" to Fact(wide = "backdrop", until = Long.MAX_VALUE))
        assertEquals("still", choose(house(library = Library(`continue` = listOf(c))), facts).next[0].face.wide)
        assertEquals("backdrop", choose(house(library = Library(`continue` = listOf(c))), facts, stills = false).next[0].face.wide)
        val begun = c.copy(progress = Progress(600.0, 2700.0, now))
        assertEquals("once it was begun it gives nothing away", "still", choose(house(library = Library(`continue` = listOf(begun))), facts, stills = false).next[0].face.wide)
    }

    // ---- the row ----

    private val full = house(
        rows = listOf(
            row("continue", film("on", now)), row("tonight", game("later", starts = now + 3600), game(1), game(2), game(3)),
            row("on-for-you", program("later", starts = now + 600), program(1), game("league"), program(3)),
            row("favorites", channel("starter")),
            row("picked", (1..9).map { film("p$it", why = "Like Silo") }), row("new-films", (1..9).map { film("n$it") }), row("new-shows", (1..9).map(::show)),
        ),
        library = Library(
            `continue` = listOf(film("on", now)), favorites = listOf(channel(1), channel("a"), channel("b"), channel("c")), watchlist = listOf(film("on"), film("p1"), film("seen", seen = true)) + (1..9).map { film("w$it") },
            recordings = listOf(recording(9, "scheduled"), recording(1, "recording"), recording(2), recording(3, seen = true), recording(4, "partial"), recording(5, place = Progress(1.0, 2.0, now)), recording(6), recording(7), recording(8), recording(10, "missed")),
        ),
    )

    @Test
    fun `a recording that goes by its channel says its hour on the home screen`() {
        val own = recording(7).let { it.copy(card = it.card.copy(title = "Lumen", starts = it.start)) }
        val tile = choose(house(library = Library(recordings = listOf(own)))).row.single { it.kind == Kind.RECORDING }
        assertTrue(tile.title, Regex("Lumen at \\d{1,2}:\\d\\d [AP]M").matches(tile.title))
        assertEquals("on its picture too", tile.title, tile.face.title)
        assertTrue("the channel is said once: ${tile.face.line} / ${tile.about}", "Lumen" !in tile.face.line && "Lumen" !in tile.about)
        val named = choose(house(library = Library(recordings = listOf(recording(7))))).row.single { it.kind == Kind.RECORDING }
        assertEquals("one with a name of its own needs none", "Taped 7", named.title)
    }

    @Test
    fun `the row has what is on, what was recorded, what may please, what they want to see, and what is new, in that order`() {
        val row = choose(full).row
        assertEquals(
            listOf("e:game-1", "e:game-2", "c:us:1@${now - 600}", "e:game-league", "c:us:a", "c:us:b") + listOf("r:2", "r:4", "r:6", "r:7") +
                listOf("m:film-p1", "m:film-p2", "m:film-p3", "m:film-p4", "m:film-p5", "m:film-p6") + listOf("m:film-w1", "m:film-w2", "m:film-w3", "m:film-w4"),
            row.ids,
        )
        assertEquals("twenty, and none of them twice", 20, row.ids.toSet().size)
        val plain = choose(house(rows = listOf(row("picked", film("p", why = "Like Silo")), row("new-films", (1..30).map(::film)), row("new-shows", show(1), show(2))))).row
        assertEquals("the rest is new films and shows by turns, until it is twenty", listOf("m:film-p", "m:film-1", "s:show-1", "m:film-2", "s:show-2", "m:film-3"), plain.ids.take(6))
        assertEquals(20, plain.size)
    }

    @Test
    fun `what is on plays, and a film or a show opens its page`() {
        val row = choose(full).row
        assertEquals(row.filter { it.id.startsWith("m:") || it.id.startsWith("s:") }, row.filter { it.page })
        assertTrue("there is something to open in all of them", row.all { it.page || it.card.play != null })
        assertEquals("a card keeps no place: the house knows it", null, choose(house(library = Library(`continue` = listOf(film(1, now))))).next[0].card.progress)
    }

    @Test
    fun `without favorites it is what they watched last, and never the channels to start with`() {
        val starters = row("favorites", channel("starter"), channel("starter-2"))
        assertEquals(listOf("c:us:x", "c:us:y"), choose(house(listOf(starters), recent = listOf(channel("x"), channel("y")))).row.ids)
        assertEquals("with favorites it is those alone", listOf("c:us:a"), choose(house(listOf(starters), recent = listOf(channel("x")), library = Library(favorites = listOf(channel("a"))))).row.ids)
        assertEquals("a new person has none", emptyList<String>(), choose(house(listOf(starters))).row.ids)
        val screens = listOf(channel("x"), channel("y"), channel("z"))
        assertEquals("nor has one before whom somebody else watched here", emptyList<String>(), choose(house(listOf(starters), recent = screens, been = emptyList())).row.ids)
        assertEquals("only what they were on themselves, the last first", listOf("c:us:z", "c:us:x"), choose(house(listOf(starters), recent = screens, been = listOf("c:us:z", "c:us:gone", "c:us:x"))).row.ids)
    }

    @Test
    fun `a tile of something on now says what and until when, by the clock they use`() {
        val said = house(listOf(row("tonight", game(1)), row("on-for-you", program(1))), library = Library(favorites = listOf(channel("a"))))
        val (g, p, c) = choose(said).row
        assertEquals("Hockey, until 11:00 PM.", g.about)
        assertEquals(listOf("Gulls 1", "Otters"), g.face.sides)
        assertEquals("Channel 1, until 10:00 PM. You watch this.", p.about)
        assertEquals("Channel a", c.title)
        assertEquals("Evening Watch, until 9:30 PM. Then Late Watch.", c.about)
        assertEquals("in the picture the logo says which channel, and what is on is large", listOf("Evening Watch", "Channel a", "until 9:30 PM"), listOf(c.face.title, c.face.line, c.face.until))
        assertEquals(now + 1800, c.until)
        assertEquals("until 21:30", choose(said, say = Say(h24 = true)).row[2].face.until)
    }

    @Test
    fun `what is about to end, has ended, or is not for this child now is not on`() {
        val library = Library(favorites = listOf(channel("silent", on = null), channel("grown", OnAir("For grown-ups", now - 60, now + 600)), channel("changes", OnAir("Old", now - 3600, now - 60, "New One")), channel("a")))
        val row = choose(house(listOf(row("tonight", game(1, ends = now + 60), game(2, starts = now + 5))), library = library)).row
        assertEquals("one without listings comes last", listOf("c:us:changes", "c:us:a", "c:us:silent"), row.ids)
        assertEquals("what began since the answer was made", "New One", row[0].face.title)
        assertEquals("nobody knows until when", 0L, row[0].until)
        assertEquals("Channel silent", row[2].face.title)
    }

    @Test
    fun `the game of their team leads home, and is here all the same`() {
        val lead = Lead(game("derby"), "Your team is on", "Watch")
        assertEquals(listOf("e:game-derby", "e:game-1"), choose(house(listOf(row("tonight", game(1), game(2))), lead)).row.ids)
        val fresh = Lead(film("lead"), "New in English", "Play")
        assertEquals("the new film that leads home too", listOf("m:film-lead", "m:film-1"), choose(house(listOf(row("new-films", film(1))), fresh)).row.ids)
        assertEquals("what they go on with is in Watch Next", listOf("m:film-1"), choose(house(listOf(row("new-films", film(1))), Lead(film("x", now), "Continue", "Resume"))).row.ids)
    }

    @Test
    fun `a film that is on television now is not in the row a second time`() {
        val rows = listOf(row("on-for-you", program(1, about = "m:film-w")), row("picked", film("w"), film("x")))
        assertEquals(listOf("c:us:1@${now - 600}", "m:film-x"), choose(house(rows)).row.ids)
        val half = Library(`continue` = listOf(film("w", now)))
        assertEquals("nor one they are in the middle of", listOf("m:film-x"), choose(house(rows, library = half)).row.ids)
        val series = house(listOf(row("on-for-you", program(1, about = "s:harbor"))), library = Library(`continue` = listOf(episode("harbor", "1/2"))))
        assertEquals("a show they watch is on, and that is another episode", 1, choose(series).row.size)
    }

    @Test
    fun `a reason comes first and the plot after it`() {
        val rows = listOf(row("picked", film(1, why = "Like Silo")), row("new-shows", show(1)))
        val facts = mapOf("m:film-1" to Fact(plot = "A lamp goes out", wide = "w", secs = 6000, until = Long.MAX_VALUE))
        val (a, b) = choose(house(rows, library = Library(watchlist = listOf(film(2)))), facts).row
        assertEquals("Like Silo. A lamp goes out.", a.about)
        assertEquals("Like Silo", a.face.line)
        assertEquals("a wide picture that the card does not have", "w", a.face.wide)
        assertEquals("On your watchlist.", b.about)
        assertEquals("New show, 2030", choose(house(rows)).row[1].face.line)
        assertEquals("Is it over? Yes. Then.", Choosing.sentences("Is it over?", "Yes", " ", "Then."))
    }

    @Test
    fun `what was taken off makes room for the next one`() {
        val row = choose(full, off = { it.id == "e:game-1" || it.id == "m:film-on" })
        assertEquals("e:game-2", row.row[0].id)
        assertEquals("e:game-3", row.row[1].id)
        assertEquals(emptyList<String>(), row.next.ids)
    }

    @Test
    fun `the house's own answers make tiles`() {
        val library = golden("library", Library.serializer())
        val it = choose(Said(golden("boot-ready-home", Boot.serializer()), library, golden("hidden", Hidden.serializer())))
        assertEquals(listOf("s:harbor-lights-2020", "m:the-lantern-1978"), it.next.ids)
        assertTrue("${it.row.ids}", "m:the-glass-harbor-2030" in it.row.ids)
    }

    // ---- locks ----

    /** A screen in a house that has locked something: [asks] as on a shared screen without a PIN, and not on a grown-up's own one, where nothing is shut. */
    private fun locked(said: Said, any: Boolean = true) = Said(said.boot.copy(locks = Locks(minutes = 30, start = false, settings = false, asks = false, pin = true, any = any)), said.library, said.hidden, said.been, said.feeds)

    private val keeps = mapOf("c:us:kept" to Fact(locked = true, until = Long.MAX_VALUE))

    @Test
    fun `what the house locked stands nowhere, neither shut nor open`() {
        val taped = recording(1, place = Progress(300.0, 1800.0, now), channel = "c:us:kept")
        val veiled = recording(2, place = Progress(300.0, 1800.0, now)).let { it.copy(card = it.card.copy(lock = LockShut)) }
        val rows = listOf(
            row("tonight", game("kept"), game("half"), game("unknown"), game("shut").copy(lock = LockShut)),
            row("on-for-you", program("kept"), program("free")),
        )
        val library = Library(
            `continue` = listOf(taped.card, veiled.card, film(1, now)), recordings = listOf(taped, veiled, recording(3, channel = "c:us:kept"), recording(4)),
            favorites = listOf(channel("a").copy(lock = LockShut, on = null), channel("b").copy(lock = LockOpen), channel("kept"), channel("c")),
        )
        val said = house(rows, library = library)
        val feeds = mapOf("e:game-kept" to listOf("c:us:kept", "c:us:kept"), "e:game-half" to listOf("c:us:kept", "c:us:other"), "e:game-shut" to listOf("c:us:other"))
        val with = locked(Said(said.boot, said.library, said.hidden, said.been, feeds))
        val it = choose(with, keeps)
        assertEquals("nothing of a locked channel in Watch Next", listOf("m:film-1"), it.next.ids)
        assertEquals(listOf("e:game-half", "c:us:free@${now - 600}", "c:us:c", "r:4"), it.row.ids)
        assertEquals("without what is known of its channel a game stays out", listOf("c:us:free@${now - 600}"), choose(locked(said), keeps).row.ids.filter { it.startsWith("e:") || "@" in it })
        assertTrue("its channels are asked about", "c:us:kept" in Choosing(with, Facts(), say).asks)

        val open = choose(locked(with, any = false), keeps)
        assertEquals("once nothing is locked any more, what was known of a lock counts for nothing", listOf("r:1", "m:film-1"), open.next.ids)
        assertTrue("${open.row.ids}", open.row.ids.containsAll(listOf("e:game-kept", "c:us:kept@${now - 600}")))
    }

    @Test
    fun `a locked channel that was watched here is in no row`() {
        val screens = listOf(channel("x").copy(lock = LockShut, on = null), channel("y"))
        assertEquals(listOf("c:us:y"), choose(locked(house(recent = screens))).row.ids)
    }

    @Test
    fun `what is known of channels is asked anew where something is locked`() {
        val known = Facts().with("c:us:a", Fact(until = Long.MAX_VALUE)).with("m:film-1", Fact(until = Long.MAX_VALUE))
        assertEquals(setOf("m:film-1"), known.withoutChannels().all.keys)
        val channel = golden("channel", tallylamp.core.wire.ChannelDetail.serializer()).let { it.copy(card = it.card.copy(lock = ""), lockedBy = emptyList()) }
        assertFalse(Fact.of(channel, now).locked)
        assertTrue(Fact.of(channel.copy(card = channel.card.copy(lock = LockShut)), now).locked)
        assertTrue("open just now is locked all the same", Fact.of(channel.copy(card = channel.card.copy(lock = LockOpen)), now).locked)
        assertTrue("and so is one in a locked group", Fact.of(channel.copy(lockedBy = listOf("News")), now).locked)
    }

    @Test
    fun `a copy that was put into watch next by hand goes when it may stand for nobody`() {
        val sam = Whose("http://tv.example/", "sam", setOf(Place.NEXT, Place.ROW))
        var n = 0
        val token = { "token-${n++}" }
        val said = house(
            rows = listOf(row("picked", film("late"), film("fine")), row("tonight", game("g")), row("on-for-you", program("prog"))),
            library = Library(favorites = listOf(channel("kept", on = null), channel("away", on = null), channel("open", on = null)), recordings = listOf(recording(1, channel = "c:us:kept"), recording(2))),
        )
        val before = choose(said)
        val first = Kept().with(sam, before, token = token)
        val hand = before.row.map { it.key }
        assertEquals(listOf("e:game-g", "c:us:prog@${now - 600}", "c:us:kept", "c:us:away", "c:us:open", "r:1", "r:2", "m:film-late", "m:film-fine"), before.row.ids)

        // Meanwhile a channel was locked, with what is on it, one was hidden, and a film turned out to be for adults.
        val after = locked(Said(said.boot, said.library, Hidden(listOf(Card("c:us:away", "channel", "Away"))), said.been, mapOf("e:game-g" to listOf("c:us:kept"))))
        val it = asked(after, keeps + ("c:us:prog" to Fact(locked = true, until = Long.MAX_VALUE)) + no("m:film-late"), byHand = before.row)
        assertEquals(setOf("row/e:game-g", "row/c:us:prog@${now - 600}", "row/c:us:kept", "row/c:us:away", "row/r:1", "row/m:film-late"), it.refused)

        val kept = first.with(sam, it.tiles, hand, now = now + 60, refused = it.refused, token = token)
        assertEquals("what is still anybody's stays", listOf("c:us:open", "r:2", "m:film-fine"), kept.added.map { t -> t.id })
        assertNull("and the word of a locked one opens nothing", kept.means(first.tokens.getValue("row/c:us:kept"), sam))
        assertEquals("nothing of it is kept", emptyList<String>(), kept.all.map { t -> t.title }.filter { title -> title == "Channel kept" })

        val open = asked(Said(said.boot, said.library), emptyMap(), byHand = before.row)
        assertEquals("where nothing is locked, hidden or for adults every copy stays", emptySet<String>(), open.refused)
    }

    // ---- when to look again ----

    @Test
    fun `it is looked at again as the first of what is on ends, not too often and not too seldom`() {
        fun look(vararg ends: Long) = Tiles(row = ends.map { e -> choose(house(library = Library(favorites = listOf(channel("a", OnAir("x", now - 60, now + e)))))).row[0] }).nextLook(now)
        assertEquals(20 * 60L, look(20 * 60, 25 * 60))
        assertEquals("not before ten minutes", 600L, look(4 * 60))
        assertEquals("half an hour at most", 1800L, look(4 * 3600))
        assertEquals("nothing is on", 1800L, Tiles().nextLook(now))
    }

    @Test
    fun `when the house does not answer, what is over goes and the rest stays`() {
        val it = choose(house(listOf(row("tonight", game(1, ends = now + 600)), row("picked", film(1))), library = Library(`continue` = listOf(film(2, now)))))
        assertEquals(listOf("m:film-1"), it.at(now + 601).row.ids)
        assertEquals(it.next, it.at(now + 601).next)
        assertEquals(it, it.at(now + 599))
    }

    // ---- facts ----

    @Test
    fun `a page of a title says once what the tiles need`() {
        val film = golden("title-film", tallylamp.core.wire.TitlePage.serializer())
        val f = Fact.of(film.card.key, film, now)
        assertEquals(film.title.plot, f.plot)
        assertEquals(film.title.runtimeMin * 60L, f.secs)
        assertFalse(f.no)
        assertTrue(Fact.of(film.card.key, film.copy(title = film.title.copy(adult = true)), now).no)
        val half = Fact.of(film.card.key, film.copy(pending = true), now)
        assertTrue("half of it is asked for again soon", half.half && half.until < now + 600)
        val show = golden("title-show", tallylamp.core.wire.TitlePage.serializer())
        val e = show.seasons.first().episodes.first()
        assertEquals("an episode has its own words, or those of its show", e.plot.ifEmpty { show.title.plot }, Fact.of(e.key, show, now).plot)
        val sam = Whose("http://tv.example/", "sam", emptySet())
        val both = Facts().of(sam).with("m:a", Fact(plot = "x")).with("m:b", Fact.none(now)).with("m:c", Fact(no = true))
        assertEquals(both, both.of(sam))
        assertEquals("what a child was refused is asked again for the next one", setOf("m:a", "m:c"), both.of(sam.copy(person = "mila")).all.keys)
        assertEquals("another house knows other things", emptySet<String>(), both.of(sam.copy(address = "http://other.example/")).all.keys)
        var all = Facts()
        for (i in 0 until 500) all = all.with("m:$i", Fact(until = Long.MAX_VALUE))
        val some = all.trimmed(setOf("m:3"))
        assertTrue("it does not grow for ever", some.all.size < 200 && "m:3" in some.all && "m:499" in some.all && "m:4" !in some.all)
    }
}
