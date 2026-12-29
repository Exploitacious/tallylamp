package tallylamp.tv

import tallylamp.core.browse.Board
import tallylamp.core.browse.Menus
import android.content.Context
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import android.view.KeyEvent.KEYCODE_MEDIA_FAST_FORWARD
import android.view.KeyEvent.KEYCODE_SEARCH
import kotlinx.coroutines.launch
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Kind
import tallylamp.core.browse.Narrow
import tallylamp.core.browse.Sort
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Home
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.search.Ear
import tallylamp.tv.search.earOf

/** Home, movies, shows, games, search and what somebody keeps, with the keys of a remote against the real server. Every test begins with a person who has done nothing yet. */
class BrowseTest {
    private val house = House()
    private val tv = house.tv

    @get:org.junit.Rule val fails = Hands.WhenItFails()
    private val catalogue get() = tv.hub.value!!.catalogue
    private val realEar: (Context) -> Ear? = earOf

    @Before
    fun come() {
        house.comeIn()
        house.forgetsAll()
        house.open()
        Hands.onMain {
            tv.knows(tv.known.copy(hints = mapOf("hold" to 3))) // what is said in passing the first three times is its own test
            tv.settings.choose(All.ThisTv.hints, false)
        }
        Hands.until("what the last test took away is gone, and Down is Down") { tv.notices.now == null }
    }

    @After
    fun go() {
        earOf = realEar
        Hands.onMain { tv.hub.value!!.tuner.stop() }
    }

    private fun page(p: Page, sees: String) {
        Hands.onMain { tv.open(p) }
        Hands.sees(sees)
        Thread.sleep(800)
    }

    private fun press(vararg codes: Int) = Hands.press(*codes)
    private fun ok() = press(KEYCODE_DPAD_CENTER)
    private fun hold() = Hands.hold(KEYCODE_DPAD_CENTER, ms = 700)
    private fun top() = tv.pages.top

    /** What has focus, by the title that is said of it. */
    private fun on(title: String) = Hands.focusOn(title)

    // ---- home ----

    @Test
    fun homeLeadsWithWhatWasBegunAndKeepsStillUnderAThumb() {
        // What is in the house already has a row of its own there, and is in no other.
        val films = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.filter { !it.inHouse }
        house.watched(films[2].key, 40.0)
        for (c in films.slice(10..12)) house.ask { watchlist(c.key, true) }
        page(Page.Home, "Continue")
        Hands.until("what was kept on the phone") { catalogue.home.value.value?.rows.orEmpty().any { r -> r.id == "watchlist" && r.cards.size == 3 } }
        Hands.shot("home-1-lead")
        Hands.focusOn("Resume")
        // The place of the phone, said once: in the line above the buttons, which leaves the second one its whole name.
        assertTrue("the place of the phone: ${Hands.words}", "left" in Hands.words && "left" !in Hands.focused)
        assertTrue("\"Start over\" is whole: ${Hands.cut}", Hands.stands("Start over") != null && "Start over" !in Hands.cut)

        // Down through the rows: each stands in the same place, and the head says what has focus.
        press(KEYCODE_DPAD_DOWN)
        Thread.sleep(1200)
        Hands.shot("home-2-first-row")
        val order = rowsOnHome()
        press(KEYCODE_DPAD_RIGHT)
        val held = Hands.focused

        // Somebody keeps another film on the phone meanwhile, and says no to nothing here.
        house.ask { watchlist(films[20].key, true) }
        Hands.until("the new answer is here") { catalogue.home.value.value!!.rows.first { it.id == "watchlist" }.cards.any { it.key == films[20].key } }
        Thread.sleep(500)
        assertEquals("focus is on the tile it was on", held, Hands.focused)
        assertEquals("no row has moved", order, rowsOnHome().take(order.size))

        // OK opens, and Back is on the very card.
        val kept = Hands.onMain { catalogue.home.value.value!!.rows.first { it.id == "watchlist" }.cards }.map { it.title }
        for (i in 0 until 16) if (kept.none { Hands.focused.trim().startsWith(it) }) press(KEYCODE_DPAD_DOWN).also { Thread.sleep(400) } else break
        for (i in 0 until 3) press(KEYCODE_DPAD_RIGHT)
        on(films[20].title) // what is new waits at the end of its row
        press(KEYCODE_DPAD_LEFT)
        Thread.sleep(400)
        val card = Hands.focused
        ok()
        Hands.until("its page") { top() is Page.Title }
        Hands.focusOn("Play")
        press(KEYCODE_BACK)
        Hands.until("home again") { top() == Page.Home }
        Hands.focusOn(card)
        Hands.shot("home-3-back-on-the-card")
    }

    /** Home comes with the house's first answer and is news once: a later change to what is known of the house does not bring it back over a newer one. */
    @Test
    fun theHomeOfTheStartDoesNotComeBackOverANewerOne() {
        val film = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.first { !it.inHouse }
        house.ask { watchlist(film.key, true) }
        fun kept(h: Home?) = h?.rows.orEmpty().any { r -> r.id == "watchlist" && r.cards.any { it.key == film.key } }
        page(Page.Home, "Home")
        Hands.until("what was kept on the phone") { kept(catalogue.home.value.value) }
        val hub = tv.hub.value!!
        val said = java.util.Collections.synchronizedList(mutableListOf<Boolean>()) // every answer from here on: an old one may be asked over at once
        val reads = Hands.onMain { tv.scope.launch { catalogue.home.value.collect { said.add(kept(it)) } } }
        try {
            Hands.onMain { tv.scope.launch { hub.privately(true, quietly = true) } }
            Hands.until("watching privately") { hub.isPrivate }
            Thread.sleep(1500)
            assertEquals("no answer from before it was kept", emptyList<Boolean>(), said.toList().filter { !it })
        } finally {
            reads.cancel()
            Hands.onMain { tv.scope.launch { hub.privately(false, quietly = true) } }
            Hands.until("and no longer privately") { !hub.isPrivate }
        }
    }

    private fun rowsOnHome() = Hands.onMain { catalogue.home.value.value!!.rows.map { it.title } }.filter { it in Hands.words }

    @Test
    fun notForMeTakesTheCardOffAndDownLeadsToUndo() {
        page(Page.Movies, "Everything")
        Hands.until("the shelves") { catalogue.shelves(Kind.FILMS).value.value != null }
        val shelf = Hands.onMain { catalogue.shelves(Kind.FILMS).value.value!![0].cards }
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT)
        on(shelf[1].title)
        Thread.sleep(1500)
        Hands.shot("movies-1-head")
        hold()
        on("Play")
        Hands.shot("movies-2-menu")
        for (w in listOf("Play", "View details", Menus.LIST, "Mark as watched", "More like this", "Not for me")) assertTrue("$w in the menu: ${Hands.words}", w in Hands.words)
        Hands.walkTo("Not for me")
        ok()
        on(shelf[2].title) // the one that moves up has the ring
        Hands.sees("from your suggestions")
        Hands.shot("movies-3-gone")
        assertNull("the house is told when nobody took it back", house.ask { taste() }.less.firstOrNull { it.key == shelf[1].key })
        press(KEYCODE_DPAD_DOWN)
        on("Undo")
        Hands.shot("movies-4-undo")
        ok()
        Hands.sees(shelf[1].title)
        on(shelf[2].title)

        // And for good.
        press(KEYCODE_DPAD_LEFT)
        on(shelf[1].title)
        hold()
        on("Play")
        Hands.walkTo("Not for me")
        ok()
        on(shelf[2].title)
        press(KEYCODE_DPAD_RIGHT) // any other key goes on as ever
        on(shelf[3].title)
        Hands.eventually("the house knows", 15_000) { house.ask { taste() }.less.any { it.key == shelf[1].key } }
    }

    @Test
    fun aTitleIsKeptAndMarkedFromItsTile() {
        page(Page.Movies, "Everything")
        Hands.until("the shelves") { catalogue.shelves(Kind.FILMS).value.value != null }
        val card = Hands.onMain { catalogue.shelves(Kind.FILMS).value.value!![0].cards[0] }
        press(KEYCODE_DPAD_DOWN)
        on(card.title)
        hold()
        on("Play")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        on(Menus.LIST)
        ok()
        on(card.title)
        Hands.eventually("on the list of the house") { house.ask { library() }.watchlist.any { it.key == card.key } }
        hold()
        on("Play")
        assertTrue("and the menu says so", Menus.UNLIST in Hands.words)
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        on("Mark as watched")
        ok()
        Hands.eventually("watched") { house.ask { title(card.key) }.card.seen }
        Hands.shot("movies-5-marks")
        Hands.sees("Undo")
        press(KEYCODE_DPAD_DOWN)
        on("Undo")
        ok()
        Hands.eventually("not watched") { !house.ask { title(card.key) }.card.seen }
    }

    // ---- the wall ----

    @Test
    fun theWallIsNarrowedTurnedAndComeBackTo() {
        page(Page.Movies, "Everything")
        ok()
        Hands.until("the wall") { top() == Page.Wall("films") }
        Hands.sees("1 of ")
        val total = Hands.onMain { catalogue.wall(Kind.FILMS, Filters()).total }
        assertTrue("${Say.many(total, "movie")} in ${Hands.words}", Say.many(total, "movie") in Hands.words)
        Hands.shot("wall-1")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT)
        Hands.sees("14 of ")
        Hands.shot("wall-2-third-row")
        press(KEYCODE_MEDIA_FAST_FORWARD)
        Hands.sees("26 of ") // a screen on, as in the guide
        val card = Hands.focused
        ok()
        Hands.until("a page") { top() is Page.Title }
        press(KEYCODE_BACK)
        on(card)

        // Sorted by letter it has a dial.
        for (i in 0 until 5) press(KEYCODE_DPAD_UP).also { Thread.sleep(150) }
        Hands.walk(KEYCODE_DPAD_LEFT, "New")
        ok()
        on("New")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        on("A to Z")
        ok()
        Hands.until("by letter") { (top() as? Page.Wall)?.filters?.sort == Sort.TITLE }
        val abc = Filters().with(Sort.TITLE)
        Hands.until("the letters") { catalogue.wall(Kind.FILMS, abc).head?.jumps.orEmpty().size > 5 }
        val jumps = Hands.onMain { catalogue.wall(Kind.FILMS, abc).head!!.jumps }
        Thread.sleep(600)
        press(KEYCODE_DPAD_DOWN)
        for (i in 0 until 7) press(KEYCODE_DPAD_RIGHT)
        Hands.shot("wall-3-dial")
        for (i in 0 until 6) press(KEYCODE_DPAD_DOWN)
        Hands.sees("${Say.count(jumps[6].at + 1)} of ") // the wall goes along
        Hands.shot("wall-4-turned")
        press(KEYCODE_DPAD_LEFT)
        Hands.until("the title that begins there") { catalogue.wall(Kind.FILMS, abc)[jumps[6].at] != null }
        on(Hands.onMain { catalogue.wall(Kind.FILMS, abc)[jumps[6].at]!!.title })

        // Narrowed: the sentence says it, and Back takes the page and not the filter.
        Hands.onMain { tv.open(Page.Wall("films", abc.with(Narrow.DECADE, "1970").turned(Narrow.UNSEEN))) }
        Hands.sees("from the 1970s, not watched yet")
        Hands.sees("1 of ") // the other wall was left in the middle, and this one begins at its beginning
        Hands.shot("wall-5-narrow")
        press(KEYCODE_BACK)
        Hands.until("the page before the wall") { top() == Page.Movies }
    }

    // ---- a title ----

    @Test
    fun aShowOpensAtTheNextEpisodeAndMarksGoAsFarAsSomebodySays() {
        val show = house.ask { browse("shows", mapOf("sort" to "rating")) }.cards[0]
        Hands.eventually("the provider has told its episodes", 30_000) { house.ask { title(show.key) }.seasons.isNotEmpty() }
        val e = house.ask { title(show.key) }.seasons.first { it.number > 0 }.episodes
        house.ask { seen(e.map { it.key }, false) }
        house.watched(e[1].key, 40.0)
        Hands.onMain { tv.open(Page.Title(show.key)) }
        Hands.focusOn("Resume")
        assertTrue("the episode of the phone: ${Hands.focused}", "S1 E2" in Hands.focused)
        Hands.shot("title-1-show")

        Hands.walk(KEYCODE_DPAD_DOWN, "S1 E2", most = 2)
        Thread.sleep(400)
        Hands.shot("title-2-episodes")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Hands.focusOn("S1 E4")
        hold()
        on("Play")
        Hands.shot("title-3-episode-menu")
        Hands.walkTo("Mark up to here as watched")
        ok()
        Hands.focusOn("S1 E4")
        Hands.eventually("four of them are watched") { house.ask { title(show.key) }.seasons.first { it.number > 0 }.episodes.count { it.seen } == 4 }
        Hands.sees("4 watched")
        press(KEYCODE_DPAD_DOWN)
        on("Undo")
        ok()
        Hands.eventually("and taken back") { house.ask { title(show.key) }.seasons.first { it.number > 0 }.episodes.none { it.seen } }
        Hands.focusOn("S1 E4")
        ok()
        house.plays("the episode", e[3].key)
        press(KEYCODE_BACK)
        Hands.until("Back leads to the show") { top() == Page.Title(show.key) }
        Hands.focusOn("S1 E4")
        Thread.sleep(700)
        Hands.shot("title-4-playing").let { b -> assertTrue("the picture is in the corner: ${Hands.colors(b, 0.81, 0.05, 0.96, 0.18)} colors", Hands.colors(b, 0.81, 0.05, 0.96, 0.18) > 12) }
        assertEquals("and it waits there: nobody misses any of it by looking at the list", Phase.PAUSED, Hands.onMain { house.state.phase })
    }

    @Test
    fun aFilmSaysWhichCopyPlaysWhoIsInItAndWhatIsLikeIt() {
        // One of which there are several versions, so that the button for them has to be there.
        val film = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.take(12).first { c -> house.ask { title(c.key) }.copies.size > 1 }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.focusOn("Play")
        Hands.until("who is in it", 30_000) { catalogue.title(film.key).value.value?.title?.cast.orEmpty().isNotEmpty() }
        val page = Hands.onMain { catalogue.title(film.key).value.value!! }
        Hands.sees(page.title.cast[0])
        Hands.focusOn("Play") // what came later has taken nothing away
        assertTrue(page.line, page.line.isEmpty() || page.line in Hands.words)
        Hands.shot("title-5-film")
        for (i in 0 until 6) if ("versions" !in Hands.focused) press(KEYCODE_DPAD_RIGHT).also { Thread.sleep(200) } else break
        assertTrue("the button for the versions: ${Hands.focused}", "versions" in Hands.focused)
        ok()
        Hands.sees("Versions")
        Hands.shot("title-6-copies")
        press(KEYCODE_BACK)
        Hands.focusOn("versions")
        press(KEYCODE_DPAD_DOWN)
        Thread.sleep(500)
        ok()
        Hands.until("a name leads to what else they are in") { (top() as? Page.Search)?.words in page.title.cast + page.title.director }
        Hands.sees("Movies")
        Hands.shot("title-7-person")
        press(KEYCODE_BACK)
        Hands.until("and back") { top() == Page.Title(film.key) }
    }

    /** The house calls that shelf "cast", and the page had a row of that name itself: the app ended as it came into sight. */
    @Test
    fun aPageGoesDownToMoreWithTheSamePerson() {
        val of = house.ask { browse("shows", mapOf("sort" to "rating")) }.cards.firstNotNullOf { c -> house.ask { title(c.key) }.let { p -> p.more.firstOrNull { it.id == "cast" }?.let { p to it } } }
        Hands.onMain { tv.open(Page.Title(of.first.card.key)) }
        Hands.sees(of.first.card.title)
        repeat(8) { press(KEYCODE_DPAD_DOWN) }
        Hands.sees(of.second.title)
        Hands.shot("title-9-same-person")
    }

    @Test
    fun aFilmPlaysFromItsPageAndItsPageSaysThatItPlays() {
        val film = house.ask { browse("films", mapOf("sort" to "title")) }.cards.first { "4K" !in it.badges }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.focusOn("Play")
        ok()
        house.plays("the film", film.key)
        press(KEYCODE_BACK)
        Hands.until("its page") { top() == Page.Title(film.key) }
        Hands.focusOn("Resume") // whoever leaves a film misses none of it
        assertEquals(Phase.PAUSED, Hands.onMain { house.state.phase })
        Hands.shot("title-9-playing")
        ok()
        Hands.until("full again, and it goes on") { top() == Page.Watching && house.state.phase == Phase.PLAYING }
    }

    @Test
    fun aTrailerIsOpenedByWhateverTheBoxHasForIt() {
        val film = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.first { c -> house.ask { title(c.key) }.trailer.isNotEmpty() }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.sees("Trailer")
        Hands.focusOn("Play")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Trailer")
        Hands.shot("title-8-trailer")
        ok()
        Hands.eventually("somebody else's app, or a word that there is none") { !tv.isShown || "No app on this TV can play trailers" in Hands.words }
        if (!tv.isShown) house.open()
        Hands.until("and the page is still there") { top() == Page.Title(film.key) }
    }

    // ---- games ----

    @Test
    fun theBoardIsReadFromLeftToRightAndTheirTeamComesFirst() {
        page(Page.Events, "Today")
        Hands.until("the games") { catalogue.events("today").value.value != null }
        Thread.sleep(1000)
        Hands.shot("events-1")
        val game = Hands.onMain { catalogue.events("today").value.value!! }.events.first { it.home?.key.orEmpty().isNotEmpty() && it.begins > System.currentTimeMillis() / 1000 + 600 }
        Hands.onMain { Acts(tv, tv.hub.value!!).game(game, listOf(game)) }
        on("Remind me")
        Hands.shot("events-2-menu")
        ok()
        Hands.eventually("the house reminds") { house.ask { reminders() }.any { it.key == game.key } }
        Hands.onMain { Acts(tv, tv.hub.value!!).game(game, listOf(game)) }
        Hands.sees(Menus.CANCEL_REMINDER)
        Hands.walk(KEYCODE_DPAD_DOWN, "Follow ${game.home!!.name}")
        ok()
        Hands.eventually("followed") { house.ask { library() }.teams.any { it.key == game.home!!.key } }
        Hands.sees("Your teams")
        Hands.shot("events-3-teams")

        // The parts of the week are tabs, and looking needs no press.
        Hands.walk(KEYCODE_DPAD_UP, "Today")
        press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("This week")
        Hands.until("the week") { catalogue.events("week").value.value != null }
        Thread.sleep(700)
        Hands.shot("events-4-week")
    }

    /** Back at a part of the board that was open before, its own games are there at once, and not those of the part they came from. */
    @Test
    fun aPartOfTheBoardHasItsOwnGames() {
        page(Page.Events, "Today")
        Hands.walk(KEYCODE_DPAD_UP, "Today")
        // A game with an hour and no day is put on one when that is likely, so by the time of day there may be none without a time. Then the week is the last part.
        val undated = house.ask { games("today") }.counts.undated > 0
        val parts = listOfNotNull("today", "week", "undated".takeIf { undated })
        val last = if (undated) Board.When.UNDATED.label else Board.When.WEEK.label
        for (p in parts) {
            Hands.until("the games of $p") { catalogue.events(p).value.value != null }
            Thread.sleep(300)
            if (p != parts.last()) press(KEYCODE_DPAD_RIGHT)
        }
        Hands.focusOn(last)
        for (n in 1 until parts.size) press(KEYCODE_DPAD_LEFT)
        Hands.focusOn("Today")
        Thread.sleep(500)
        assertTrue("something is on today: ${Hands.words}", LIVE.containsMatchIn(Hands.words))
        assertFalse("and nothing of tomorrow", "Tomorrow" in Hands.words)
        for (n in 1 until parts.size) press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn(last)
        Thread.sleep(500)
        Hands.shot("events-5-undated")
        if (undated) assertTrue("nobody knows when these are, so none of them is on: ${Hands.words}", !LIVE.containsMatchIn(Hands.words))
        else assertTrue("the week has tomorrow: ${Hands.words}", "Tomorrow" in Hands.words)
    }

    private val LIVE = Regex("""\d (minutes?|hours?) in\b""")

    // ---- search ----

    @Test
    fun lettersFindAndTheAnswersAreThereWhenSomebodyComesBack() {
        page(Page.Search(), "Clear")
        on("a")
        Hands.shot("search-1-empty")
        spell("har")
        Hands.sees("On now")
        Thread.sleep(700)
        Hands.shot("search-2-har")
        // From the end of a line Right leads to the best answer, and the next letters leave it in its place.
        for (i in 0 until 7) if (keyWithFocus() != null) press(KEYCODE_DPAD_RIGHT).also { Thread.sleep(150) } else break
        assertNull("on the best answer: ${Hands.focused}", keyWithFocus())
        Hands.shot("search-3-best")
        // One kind of it alone, and OK on a movie.
        press(KEYCODE_DPAD_UP)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Movies")
        ok()
        val found = house.ask { search("har") }.groups.first { it.id == "films" }.cards
        press(KEYCODE_DPAD_DOWN)
        Hands.walk(KEYCODE_DPAD_LEFT, found[0].title, most = 4)
        Hands.shot("search-3-movies")
        press(KEYCODE_DPAD_RIGHT)
        on(found[1].title)
        val film = found[1].title
        ok()
        Hands.until("the film") { top() is Page.Title }
        press(KEYCODE_BACK)
        Hands.until("the search") { top() is Page.Search }
        on(film)
        assertTrue("with its words", "har" in Hands.words)
        Hands.shot("search-4-back")

        // Another search that lies over this one is another one: its words are the name that was pressed.
        Hands.onMain { tv.open(Page.Title(found[1].key)); tv.open(Page.Search("lantern")) }
        Hands.sees("lantern")
        assertFalse("the words of the last one are not in it", "| har |" in Hands.words)
        Hands.onMain { tv.open(Page.Search()) }
        Hands.sees("Speak or type a search")
        on("a")
        spell("har")
        Hands.sees("On now")

        // Held, Back begins a new one, and what led somewhere stands under the empty field.
        Hands.hold(KEYCODE_BACK, ms = 900)
        Hands.sees("Recent searches")
        assertTrue("the page is still there", top() is Page.Search)
        Hands.shot("search-5-lately")
        press(KEYCODE_BACK)
        assertFalse(top() is Page.Search)
    }

    /** The letter with focus: it is said, and it stands there. */
    private fun keyWithFocus(): Char? = Regex("([a-z0-9]) +[A-Z0-9]").matchEntire(Hands.focused.trim())?.groupValues?.get(1)?.single()
    /** With the arrows, as with a remote. */
    private fun spell(word: String) {
        val keys = tallylamp.core.browse.Letters.KEYS
        var at = keys.indexOf(keyWithFocus()!!)
        for (c in word) {
            val to = keys.indexOf(c)
            repeat(kotlin.math.abs(to / 6 - at / 6)) { press(if (to / 6 > at / 6) KEYCODE_DPAD_DOWN else KEYCODE_DPAD_UP) }
            repeat(kotlin.math.abs(to % 6 - at % 6)) { press(if (to % 6 > at % 6) KEYCODE_DPAD_RIGHT else KEYCODE_DPAD_LEFT) }
            ok()
            at = to
        }
    }

    @Test
    fun whatIsOverIsFoundAndPlaysFromItsStart() {
        val now = System.currentTimeMillis() / 1000
        val keeps = house.ask { guide("mine", limit = 100) }.channels.filter { it.catchup > 0 }
        val (title, card) = keeps.asSequence().flatMap { c -> house.ask { channel(c.key) }.schedule.filter { it.e < now - 3600 && it.t.length > 8 }.take(6) }.map { it.t }.distinct()
            .map { t -> t to house.ask { search(t) }.let { r -> r.groups.firstOrNull { it.id == "past" }?.cards?.firstOrNull { c -> c.title == t && c.starts != r.top?.starts } } }.first { it.second != null } // the best answer stands alone
        assertEquals("from the start of that showing", card!!.starts, card.play!!.start)
        page(Page.Search(title), "Clear")
        val then = Say().time(card.starts, now) // it says when that was
        for (i in 0 until 14) if (then !in Hands.focused) press(KEYCODE_DPAD_DOWN).also { Thread.sleep(350) } else break
        Hands.shot("search-8-archive")
        ok()
        Hands.until("it plays, and it is that showing", 60_000) { house.state.phase == Phase.PLAYING && house.state.place.live?.let { it.ends > 0 } == true && house.state.place.at < card.ends }
        Hands.shot("search-9-from-the-archive")
    }

    /** What somebody says, as the speech service tells it. */
    private class Somebody : Ear {
        var on = false
        lateinit var words: (String, Boolean) -> Unit
        lateinit var no: (String) -> Unit
        override fun listen(ready: () -> Unit, level: (Float) -> Unit, words: (String, last: Boolean) -> Unit, no: (String) -> Unit) {
            on = true
            this.words = words
            this.no = no
            ready()
        }

        override fun stop() {
            on = false
        }
    }

    @Test
    fun whatIsSaidStandsInTheFieldAndTheRingGoesToTheAnswer() {
        val ear = Somebody()
        earOf = { ear }
        Hands.shell("pm grant ${house.app.packageName} android.permission.RECORD_AUDIO")
        page(Page.Home, "Channels")
        press(KEYCODE_SEARCH) // the key of a remote that has one
        Hands.until("it listens at once") { top() is Page.Search && ear.on }
        Hands.sees("Speak now")
        Hands.shot("search-6-listening")
        Hands.onMain { ear.words("harbor", false) }
        Hands.sees("harbor")
        Hands.onMain { ear.words("harbor news", true) }
        Hands.until("it has stopped listening") { !ear.on }
        Hands.focusOn("Watch")
        Hands.shot("search-7-said")
        press(KEYCODE_SEARCH)
        Hands.until("pressed again on the page it listens again") { ear.on }
        Hands.onMain { ear.no("Didn't hear anything. Press the microphone and speak.") }
        Hands.sees("Didn't hear anything")
    }

    // ---- what somebody keeps ----

    @Test
    fun myListHasWhatIsKeptAndSeveralAreTakenOffAtOnce() {
        val films = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.take(4)
        for (c in films) house.ask { watchlist(c.key, true) }
        house.ask { browse("shows") }.cards[0].let { c -> house.ask { watchlist(c.key, true) } }
        for (c in house.channels().take(3)) house.ask { favorite(c.key, true) }
        page(Page.MyList, "4 movies, 1 show, 3 channels")
        Hands.shot("list-1")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        on("Select multiple")
        ok()
        val first = films.last().title // the newest is first
        on(first)
        ok()
        press(KEYCODE_DPAD_RIGHT)
        ok()
        Hands.shot("list-2-several")
        press(KEYCODE_DPAD_UP)
        Hands.sees("Remove 2")
        Hands.walk(KEYCODE_DPAD_LEFT, "Remove 2", most = 2)
        ok()
        Hands.sees("2 movies, 1 show, 3 channels")
        Hands.eventually("the house is told after six seconds", 15_000) { house.ask { library() }.watchlist.size == 3 }
        Hands.shot("list-3")
    }

    @Test
    fun theHistoryIsReadByDayAndOneEntryIsTakenOut() {
        val films = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.take(2)
        for (c in films) house.watched(c.key, 20.0, secs = 42)
        page(Page.History(), "Today")
        Hands.until("both of them") { films.all { it.title in Hands.words } }
        for (i in 0 until 2) if (!Hands.focused.trim().startsWith(films[1].title)) press(KEYCODE_DPAD_UP).also { Thread.sleep(300) } // what came last is on top
        on(films[1].title)
        Hands.shot("history-1")
        hold()
        on("Resume") // the history's card has the place too, so its menu goes on from there
        Hands.walk(KEYCODE_DPAD_DOWN, "Remove from history")
        Hands.shot("history-2-menu")
        ok()
        on(films[0].title)
        assertFalse("it is off the page", "${films[1].title} |" in Hands.words)
        Hands.eventually("and out of the house", 15_000) { house.ask { history() }.items.none { it.card.key == films[1].key } }
    }

    @Test
    fun aSeasonAndAWholeShowAreMarkedInOnePress() {
        val show = house.ask { browse("shows", mapOf("sort" to "rating")) }.cards[0]
        Hands.eventually("its episodes") { house.ask { title(show.key) }.seasons.isNotEmpty() }
        house.ask { seen(show.key, false) }
        Hands.onMain { tv.open(Page.Title(show.key)) }
        Hands.focusOn("Play")
        Hands.walk(KEYCODE_DPAD_DOWN, "S1 E1", most = 2)
        hold()
        on("Play")
        Hands.walk(KEYCODE_DPAD_DOWN, "Mark season 1 as watched")
        ok()
        Hands.eventually("all of the season") { house.ask { title(show.key) }.seasons.first { it.number == 1 }.episodes.all { it.seen } }
        Hands.sees("all watched")
        Hands.focusOn("S1 E1")
        hold()
        on("Play")
        val all = house.ask { title(show.key) }.seasons.flatMap { it.episodes }.all { it.seen } // it may have more than one season
        Hands.walk(KEYCODE_DPAD_DOWN, "Mark the whole show as ${if (all) "unwatched" else "watched"}")
        ok()
        Hands.eventually("the whole of it") { house.ask { title(show.key) }.seasons.flatMap { it.episodes }.all { it.seen != all } }
    }

    @Test
    fun aChannelIsKeptRecordedAndAskedWhatItHasLater() {
        page(Page.Home, "Channels to start with")
        press(KEYCODE_DPAD_DOWN)
        val first = Hands.onMain { catalogue.home.value.value!!.rows.first { it.id == "favorites" }.cards[0] }
        on(first.title)
        hold()
        on("Watch")
        Hands.shot("channel-1-menu")
        Hands.walk(KEYCODE_DPAD_DOWN, "Record ")
        ok()
        Hands.eventually("the house records") { house.ask { recordings() }.any { it.channel == first.key && it.state in setOf("recording", "scheduled", "waiting") } }
        // The same menu takes it back. What runs is asked about first, as everywhere.
        Hands.until("the app knows") { tv.keeping.runningOn(first.key) != null }
        on(first.title)
        hold()
        on("Watch")
        Hands.walk(KEYCODE_DPAD_DOWN, "Stop recording")
        ok()
        on("Keep recording")
        press(KEYCODE_DPAD_RIGHT)
        on("Stop and keep")
        ok()
        // What ran before anybody pressed may still be fetched from the archive of the channel.
        // And another evening of the same program may be planned by another test.
        fun open() = house.ask { recordings() }.filter { it.channel == first.key && it.state in setOf("recording", "scheduled") && it.card.starts <= System.currentTimeMillis() / 1000 }
        try {
            Hands.eventually("and does not any more") { open().isEmpty() }
        } catch (it: AssertionError) {
            throw AssertionError("${it.message}: ${open()}, the notice ${tv.notices.now?.say}, sheets ${tv.sheets.all.map { s -> s.id }}", it)
        }
        on(first.title)
        hold()
        on("Watch")
        Hands.walkTo(Menus.SCHEDULE)
        ok()
        Hands.until("what is on has the ring") { "On now," in Hands.focused }
        Hands.shot("channel-2-later")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        ok()
        on("Remind me")
        ok()
        Hands.eventually("a reminder") { house.ask { reminders() }.any { it.channel == first.key } }
        page(Page.MyList, "Upcoming reminders")
        Hands.shot("list-4-reminded")
    }

    @Test
    fun homeAsksWhatTheyLikeAndPicksByIt() {
        Hands.onMain { tv.knows(tv.known.copy(hints = emptyMap())) }
        page(Page.Home, "Choose titles you like")
        Hands.walk(KEYCODE_DPAD_DOWN, "Choose titles")
        ok()
        Hands.sees("Press OK on titles you like")
        Thread.sleep(800)
        ok()
        press(KEYCODE_DPAD_RIGHT)
        ok()
        Hands.sees("2 chosen")
        Hands.shot("home-4-likes")
        Hands.eventually("the house knows both") { house.ask { taste() }.more.size == 2 }
        press(KEYCODE_BACK)
        Hands.until("home") { top() == Page.Home && !tv.sheets.any }
    }

    @Test
    fun aNumberIsAChannelAndThePageStaysWhenSomebodyWantsThat() {
        Hands.onMain { tv.settings.choose(All.Searching.stays, true) }
        val c = house.channels().first { it.number in 1..99 }
        page(Page.Search(), "Clear")
        for (d in "${c.number}") press(android.view.KeyEvent.KEYCODE_0 + (d - '0')) // a remote with digits
        Hands.until("its answer") { "Channel ${c.number}" in Hands.words }
        for (i in 0 until 7) if (keyWithFocus() != null) press(KEYCODE_DPAD_RIGHT).also { Thread.sleep(150) } else break
        on("Watch")
        ok()
        house.plays("the channel", c.key)
        assertTrue("and the search is still there", top() is Page.Search)
        Hands.shot("search-10-stays")
    }

    @Test
    fun theDoorsOfMoviesLeadToWhatSomebodyKeepsAndWatched() {
        val films = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.take(2)
        val show = house.ask { browse("shows", mapOf("sort" to "rating")) }.cards[0]
        Hands.eventually("its episodes") { house.ask { title(show.key) }.seasons.isNotEmpty() }
        house.watched(films[0].key, 20.0, secs = 42)
        house.watched(house.ask { title(show.key) }.seasons.first { it.number > 0 }.episodes[2].key, 20.0, secs = 42)
        page(Page.Movies, "Everything")
        press(KEYCODE_DPAD_RIGHT)
        on("Search")
        ok()
        Hands.until("search, for a movie first") { (top() as? Page.Search)?.titles == true }
        press(KEYCODE_BACK)
        on("Search")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Watched")
        ok()
        Hands.sees(films[0].title)
        assertFalse("the show is not among the movies", show.title in Hands.words)
        Hands.walk(KEYCODE_DPAD_UP, "Movies", most = 4)
        ok()
        on("Movies")
        Hands.walk(KEYCODE_DPAD_UP, "Everything", most = 4)
        ok()
        Hands.sees(show.title)

        // How far back, and all of it gone.
        Hands.walk(KEYCODE_DPAD_UP, "Everything", most = 4)
        press(KEYCODE_DPAD_RIGHT)
        on("days")
        ok()
        on("days")
        Hands.walk(KEYCODE_DPAD_DOWN, "30 days", most = 4)
        ok()
        Hands.until("thirty days") { tv.settings.now[All.Banner.historyDays] == 30 }
        Hands.focusOn("30")
        press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Hide what's on now")
        ok()
        Hands.sees(show.title) // not on a channel this moment, so it stays
        Hands.walk(KEYCODE_DPAD_RIGHT, "Clear", most = 2)
        ok()
        Hands.focusOn("Cancel")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.eventually("nothing is left of it") { house.ask { history() }.items.isEmpty() }
        Hands.sees("Nothing watched yet")
    }

    @Test
    fun whatWasBegunIsTakenOutOfContinueWatching() {
        val films = house.ask { browse("films", mapOf("sort" to "rating")) }.cards.take(3)
        for (c in films) house.watched(c.key, 40.0)
        Hands.eventually("three are under way") { house.ask { library() }.`continue`.size == 3 }
        page(Page.Home, "Resume")
        val row = Hands.onMain { catalogue.home.value.value!! }.rows.first { it.id == "continue" }.cards
        Hands.walk(KEYCODE_DPAD_DOWN, row[0].title, most = 5)
        hold()
        on("Resume")
        Hands.walk(KEYCODE_DPAD_DOWN, "Remove from Continue watching")
        ok()
        on(row[1].title)
        Hands.eventually("and the house forgets the place", 15_000) { house.ask { library() }.`continue`.none { it.key == row[0].key } }
    }

    @Test
    fun whatWasHeldBackIsShownWhenSomebodyAsksAndVoiceCanComeFirst() {
        val words = listOf("noticias", "le ", "der", "canal", "arte", "la ").first { w -> house.ask { search(w.trim()) }.hidden > 0 }.trim()
        page(Page.Search(words), "Clear")
        Hands.until("the answers") { "hidden: other languages" in Hands.words || "Coming up" in Hands.words || "Movies" in Hands.words }
        Hands.walk(KEYCODE_DPAD_DOWN, "Show all results", most = 25)
        Hands.shot("search-11-held-back")
        val shown = house.ask { search(words) }.groups.sumOf { it.total }
        ok()
        Hands.until("all of it") { "hidden: other languages" !in Hands.words }
        assertTrue("the house has more to say", house.ask { search(words, all = true) }.groups.sumOf { it.total } > shown)

        val ear = Somebody()
        earOf = { ear }
        Hands.shell("pm grant ${house.app.packageName} android.permission.RECORD_AUDIO")
        Hands.onMain { tv.settings.choose(All.Searching.voice, true); tv.open(Page.Home); tv.open(Page.Movies) }
        while (Hands.onMain { tv.pages.all.any { it is Page.Search } }) press(KEYCODE_BACK).also { Thread.sleep(300) }
        Hands.onMain { tv.open(Page.Search()) }
        Hands.until("it listens as it opens") { ear.on }
        Hands.focusOn("Speak")
    }

    // ---- the picture ----

    @Test
    fun thePictureGoesOnThroughEveryPage() {
        val channel = house.channels()[0]
        Hands.onMain { tv.watch(channel) }
        house.plays("a channel", channel.key)
        val glass = System.identityHashCode(tv.player.glass)
        for ((i, p) in listOf(Page.Home to "Full screen|Watch|Play|Resume", Page.Movies to "Everything", Page.Wall("films") to "1 of ", Page.Events to "Today", Page.Search() to "Clear", Page.MyList to "History", Page.History() to "Clear").withIndex()) {
            Hands.onMain { tv.open(p.first) }
            Hands.until("the page ${p.first.id}") { p.second.split('|').any { it in Hands.words } }
            Thread.sleep(900)
            val b = Hands.shot("picture-${i + 1}-${p.first.id.replace(':', '-')}")
            val home = p.first == Page.Home
            assertTrue("the picture is on ${p.first.id}", Hands.colors(b, if (home) 0.6 else 0.81, 0.05, 0.96, 0.18) > 12)
            val before = tv.player.state.value.picture.shown
            Hands.until("it moves on ${p.first.id}", 5000) { tv.player.state.value.picture.shown > before + 10 }
        }
        assertEquals("one player and one surface", glass, System.identityHashCode(tv.player.glass))
        assertEquals(channel.key, Hands.onMain { house.state.session?.key })
    }
}
