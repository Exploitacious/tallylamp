package tallylamp.tv

import android.content.Context
import android.content.Intent
import android.util.Log
import android.view.KeyEvent.*
import androidx.test.platform.app.InstrumentationRegistry
import java.util.concurrent.ConcurrentSkipListSet
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.browse.Filters
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.watch.BarRow
import tallylamp.core.wire.Card
import tallylamp.core.wire.RecordRequest
import tallylamp.tv.box.Standing
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv
import tallylamp.tv.kit.Clipped
import tallylamp.tv.watch.WatchSheet

/**
 * Every page, every menu and every sheet, by the keys of a remote, in a house where nothing is as one expects it: rows twice, names that are empty, endless or in any script, programs that lie over each
 * other, and answers with words that nobody knows (app/evening.sh -A). And once more in a house that has nothing at all (-c empty). Whatever comes, the app is there, something has the focus, and no
 * line of words is cut through.
 *
 * What it found is in the log (tag Awkward), also what is no reason to fail.
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class AwkwardTest {
    @get:Rule val fails = Hands.WhenItFails()
    private val runner = InstrumentationRegistry.getInstrumentation()
    private val app: Context = runner.targetContext
    private val door = checkNotNull(InstrumentationRegistry.getArguments().getString("door")) { "run it with app/evening.sh" }.toHttpUrl()
    private val tv: Tv = Hands.onMain { app.tv }
    private val hub get() = tv.hub.value!!
    private val state get() = hub.tuner.state.value
    private val cut = ConcurrentSkipListSet<String>()
    private val lost = ArrayList<String>()
    private var where = ""

    @Before
    fun comesIn() {
        Clipped.hears = { cut += "$where: ${it.take(60)}" }
        val hub = Hands.onMain { if (tv.hub.value?.address == door) tv.hub.value!! else tv.belongsTo(door) }
        if (hub.boot.value?.state != "ready") runBlocking {
            val boot = (hub.client.signIn("evening-lamp", "Living room TV", "tv") as Good).value
            check(hub.client.choose(boot.profiles.first().id) is Good)
        }
        Hands.onMain { hub.greet() }
        Hands.until("the TV is in") { hub.standing.value == Standing.In }
        Hands.onMain { tv.settings.change { Settings() } }
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown && !tv.pages.top.gate }
        lives()
    }

    /** Somebody has lived in this house for a while: there is something on every list, and something is being recorded. */
    private fun lives() = runBlocking {
        val c = hub.client
        if ((c.library() as? Good)?.value?.favorites?.isNotEmpty() == true) return@runBlocking
        val channels = (c.guide("all", limit = 40) as? Good)?.value?.channels.orEmpty().filter { it.lock.isEmpty() }
        channels.take(6).forEach { c.favorite(it.key, true) }
        for (kind in listOf("films", "shows")) cards(kind).take(9).forEachIndexed { i, card ->
            c.watchlist(card.key, true)
            if (i % 3 == 1) c.seen(card.key, true)
        }
        val now = System.currentTimeMillis() / 1000
        channels.drop(3).take(5).forEachIndexed { i, ch ->
            c.record(RecordRequest(channel = ch.key, start = now + i * 1800, stop = now + 5400 + i * 1800, title = if (i % 2 == 0) "" else "The Longest Winding Road Through Every Village of the Upper Valley, a Film in Nine Parts", fromReel = false))
        }
        channels.take(3).forEach {
            Hands.onMain { tv.watch(Card(it.key, "channel", it.name)) }
            Thread.sleep(16_000) // long enough to be history
        }
    }

    @After
    fun says() {
        Clipped.hears = null
        cut.forEach { Log.i("Awkward", "cut through: $it") }
        lost.forEach { Log.i("Awkward", "no focus: $it") }
        Hands.onMain { hub.tuner.stop() }
        assertEquals("something has the focus wherever somebody is", emptyList<String>(), lost)
        assertEquals("no words are cut through", emptyList<String>(), cut.toList())
    }

    private fun press(vararg codes: Int) = Hands.press(*codes)

    /** After every press: something has the focus. A page that is still being fetched has a moment for that. */
    private fun look(at: String) {
        if (Hands.onMain { !tv.sheets.any && tv.keys.place != null }) return // the guide and the picture are led by the keys themselves
        for (i in 0 until 60) if (Hands.ringOn.isNotEmpty()) return else Thread.sleep(50)
        if ("Still looking" in Hands.words) return Log.i("Awkward", "$where, $at: still on its way").let { }
        lost += "$where, $at"
        Hands.shot("lost-${lost.size}")
        Hands.onMain { tv.sheets.clear() }
    }

    private fun shot(name: String) = Hands.shot("aw-$name")

    /** All the way down a menu or a sheet. How many lines it has. */
    private fun down(what: String, most: Int = 30): Int {
        var was = ""
        for (n in 0 until most) {
            look("$what, line $n")
            val now = Hands.ringOn
            if (now == was && n > 0) return n
            was = now
            press(KEYCODE_DPAD_DOWN)
        }
        return most
    }

    /**
     * What is open over a page, and what opens from there: every line of it is pressed once. [again] opens it anew, because a line may close it, lead somewhere else, or take away what it was about.
     */
    private fun menu(name: String, again: () -> Unit) {
        again()
        val at = tv.pages
        if (!Hands.onMain { tv.sheets.any }) {
            shot("$name-no-menu")
            return Log.i("Awkward", "$where, $name: no menu, the ring is on \"${Hands.focused.take(60)}\"").let { }
        }
        shot("$name-menu")
        val lines = down("$name, the menu")
        for (n in 0 until lines) {
            // A page that was left is drawn anew, and its list has to come first.
            val left = Hands.onMain { tv.sheets.clear(); (tv.pages != at).also { if (it) tv.only(at.top) } }
            Thread.sleep(if (left) 2000 else 400)
            again()
            if (!Hands.onMain { tv.sheets.any }) return Log.i("Awkward", "$where, $name: line $n could not be tried").let { }
            repeat(n) { press(KEYCODE_DPAD_DOWN) }
            val line = Hands.focused.trim().take(24)
            val sheets = Hands.onMain { tv.sheets.all.map { it.id } }
            press(KEYCODE_DPAD_CENTER)
            Thread.sleep(250)
            if (!tv.isShown) back(line)
            val now = Hands.onMain { tv.sheets.all.map { it.id } }
            if (now.size > sheets.size || now.lastOrNull() != sheets.last()) {
                if (now.isNotEmpty()) {
                    shot("$name-${line.filter { it.isLetterOrDigit() }}")
                    down("$name, $line", most = 12)
                }
            } else if (Hands.onMain { tv.pages != at && tv.pages.top != Page.Watching }) look("$name, $line, its page")
        }
        Hands.onMain { tv.sheets.clear(); if (tv.pages != at) tv.only(at.top) }
        Thread.sleep(300)
    }

    /** "Leave the app" is a line too. */
    private fun back(line: String) {
        Log.i("Awkward", "$where: \"$line\" left the app")
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
    }

    private fun held() = Hands.hold(KEYCODE_DPAD_CENTER, ms = 750).also { Thread.sleep(250) }

    private fun go(page: Page, name: String) {
        where = name
        outOfTheMenu()
        Hands.onMain { tv.only(page) }
        Thread.sleep(1500)
        look("as it opens")
        shot(name)
    }

    /** A step too far to the left opens the menu at the side. What is meant here is the page. */
    private fun outOfTheMenu() {
        if (Hands.ringOn.trim() in MENU) press(KEYCODE_DPAD_RIGHT)
    }

    /** Down through all of a page, to the side in each row, and one picture of every screenful. */
    private fun through(name: String, rows: Int = 14, across: Int = 3) {
        for (r in 1..rows) {
            var moved = 0 // no further back than it went, or the menu at the side opens
            repeat(across) {
                val was = Hands.ringOn
                press(KEYCODE_DPAD_RIGHT)
                look("row $r, ${it + 1} to the right")
                if (Hands.ringOn != was) moved++
            }
            repeat(moved) { press(KEYCODE_DPAD_LEFT) }
            outOfTheMenu()
            if (Hands.onMain { tv.sheets.any }) Hands.onMain { tv.sheets.clear() }
            press(KEYCODE_DPAD_DOWN)
            look("row $r")
            if (r % 3 == 0) shot("$name-$r")
        }
    }

    private fun cards(kind: String): List<Card> = runBlocking { (hub.client.browse(kind) as? Good)?.value?.cards.orEmpty() }

    @Test
    fun a_home() {
        go(Page.Home, "home")
        through("home", rows = 16)
        Hands.onMain { tv.only(Page.Home) }
        Thread.sleep(800)
        menu("home-tile") { press(KEYCODE_DPAD_DOWN); held() }
    }

    @Test
    fun b_theGuide() {
        go(Page.Guide, "guide")
        repeat(12) { press(KEYCODE_DPAD_DOWN) }
        shot("guide-down")
        repeat(8) { press(KEYCODE_DPAD_RIGHT) }
        shot("guide-later")
        repeat(3) { Hands.hold(KEYCODE_DPAD_LEFT) }
        shot("guide-before")
        press(KEYCODE_BACK)
        repeat(3) { n ->
            repeat(7) { press(KEYCODE_DPAD_DOWN) }
            Hands.press(KEYCODE_INFO)
            Thread.sleep(400)
            if (Hands.onMain { tv.sheets.any }) {
                shot("guide-about-$n")
                down("about a program")
            }
            Hands.onMain { tv.sheets.clear() }
        }
        menu("guide-program") { held() }
        go(Page.Guide, "guide-groups")
        press(KEYCODE_DPAD_LEFT)
        Thread.sleep(500)
        shot("guide-groups-open")
        repeat(20) { press(KEYCODE_DPAD_DOWN) }
        Thread.sleep(600)
        shot("guide-groups-down")
        menu("guide-group") { if (tv.guideShowsGroups().not()) press(KEYCODE_DPAD_LEFT); held() }
    }

    private fun Tv.guideShowsGroups() = Hands.onMain { tallylamp.tv.guide.GuideDesk.now?.on == tallylamp.tv.guide.On.GROUPS }

    @Test
    fun c_movies() {
        go(Page.Movies, "movies")
        through("movies")
        go(Page.Wall("films", Filters()), "wall")
        through("wall", rows = 10, across = 5)
        menu("poster") { press(KEYCODE_DPAD_DOWN); held() }
    }

    @Test
    fun d_shows() {
        go(Page.Shows, "shows")
        through("shows")
        go(Page.Wall("shows", Filters()), "wall-shows")
        through("wall-shows", rows = 6, across = 5)
    }

    @Test
    fun e_titles() {
        val all = cards("films").let { it.take(14) + it.takeLast(4) } + cards("shows").take(12)
        all.forEachIndexed { i, card ->
            go(Page.Title(card.key), "title-$i")
            through("title-$i", rows = 6, across = 2)
        }
        all.firstOrNull()?.let { go(Page.Title(it.key), "a-title") }
        if (all.isNotEmpty()) menu("title") { held() }
    }

    @Test
    fun f_eventsAndLists() {
        for ((page, name) in listOf(Page.Events to "events", Page.MyList to "list", Page.History() to "history", Page.Recordings to "recordings")) {
            go(page, name)
            through(name, rows = 8, across = 3)
            go(page, "$name-again")
            menu(name) { press(KEYCODE_DPAD_DOWN); held() }
        }
    }

    @Test
    fun g_search() {
        for ((i, word) in listOf("", "a", "the", "שומר", "雨", "'").withIndex()) {
            go(Page.Search(word), "search-$i")
            press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
            through("search-$i", rows = 5, across = 2)
        }
    }

    @Test
    fun h_settings() {
        for (g in Group.entries) {
            go(Page.Settings(g.name), "settings-${g.name.lowercase()}")
            press(KEYCODE_DPAD_RIGHT)
            down("its lines", most = 40)
            shot("settings-${g.name.lowercase()}-end")
        }
        go(Page.People, "people")
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(800)
    }

    /** Each line of the settings is pressed once: what it opens has a line with the focus, and says everything whole. */
    @Test
    fun h_whatTheSettingsOpen() {
        for (g in Group.entries) {
            val name = g.name.lowercase()
            fun begins(at: Int) {
                Hands.onMain { tv.sheets.clear(); tv.only(Page.Settings(g.name)) }
                Thread.sleep(500)
                press(KEYCODE_DPAD_RIGHT)
                repeat(at) { press(KEYCODE_DPAD_DOWN) }
            }
            where = "settings $name"
            begins(0)
            val lines = down("its lines", most = 45)
            for (n in 0 until lines) {
                begins(n)
                val line = Hands.ringOn.trim()
                if (LEAVES.any { it in line }) continue
                press(KEYCODE_DPAD_CENTER)
                Thread.sleep(400)
                if (!tv.isShown) back(line)
                look("$line, pressed")
                if (Hands.onMain { tv.sheets.any }) {
                    shot("set-$name-${line.take(24).filter { it.isLetterOrDigit() }}")
                    down("$line, its sheet", most = 14)
                }
                if (Hands.onMain { hub.tuner.settings.private }) runBlocking { hub.client.private(false) }
            }
            Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings() } }
        }
        Hands.onMain { tv.only(Page.Home) }
    }

    @Test
    fun i_overThePicture() {
        where = "watching"
        val list = Hands.onMain { hub.lineup.value }
        val first = list?.first()
        if (first == null) {
            Hands.onMain { tv.only(Page.Watching) }
            Thread.sleep(1500)
            shot("watching-nothing")
            look("nothing is on")
            return
        }
        // What is being recorded has the line, and then there is a question instead of a picture.
        runBlocking { (hub.client.recordings() as? Good)?.value.orEmpty().forEach { hub.client.stopRecording(it.id) } }
        Hands.onMain { tv.watch(first) }
        Hands.until("something is on") { state.card != null && state.question == null }
        for (n in 0 until 12) {
            press(KEYCODE_DPAD_UP)
            Thread.sleep(700)
            if (n % 3 == 0) shot("watching-$n")
        }
        Hands.onMain { tv.watch.bar(BarRow.RECENTS) }
        Thread.sleep(300)
        shot("watching-recents")
        Hands.onMain { tv.watch.gone() }
        where = "several pictures"
        Hands.onMain { tv.pictures.strict = false; tv.pictures.beside() }
        Thread.sleep(1500)
        shot("pictures")
        if (Hands.onMain { tv.sheets.any }) down("what can stand beside")
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(6000)
        shot("pictures-two")
        Hands.onMain { tv.sheets.clear() }
        menu("pictures-one") { held() }
        Hands.onMain { tv.sheets.clear(); tv.pictures.closes(); tv.only(Page.Watching) }
        Hands.onMain { tv.watch(first) }
        Hands.until("the channel again") { state.card != null && state.question == null }
        for (sheet in WatchSheet.entries.filter { it != WatchSheet.BUTTON }) {
            where = "sheet ${sheet.name.lowercase()}"
            Hands.onMain { tv.watch.sheet(sheet) }
            Thread.sleep(500)
            shot("sheet-${sheet.name.lowercase()}")
            down("its lines")
            Hands.onMain { tv.sheets.clear() }
        }
        where = "lists over the picture"
        press(KEYCODE_DPAD_LEFT)
        Thread.sleep(500)
        repeat(12) { press(KEYCODE_DPAD_DOWN) }
        shot("list")
        press(KEYCODE_DPAD_RIGHT)
        Thread.sleep(700)
        shot("list-programs")
        press(KEYCODE_BACK)
        press(KEYCODE_DPAD_LEFT)
        Thread.sleep(400)
        shot("list-groups")
        press(KEYCODE_BACK, KEYCODE_BACK)
        val film = cards("films").firstOrNull() ?: return
        where = "a movie"
        Hands.onMain { tv.watch(film) }
        Thread.sleep(6000)
        shot("film")
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(300)
        shot("film-bar")
        assertTrue(tv.isShown)
    }

    private companion object {
        /** They end the evening for whatever comes after. */
        val LEAVES = setOf(tallylamp.tv.settings.SIGN_OUT_TV, tallylamp.tv.settings.REFRESH_LISTS)
        val MENU = setOf("Sam", "Search", "Home", tallylamp.tv.frame.GUIDE_NAME, "Events", "Movies", "Shows", "Recordings", tallylamp.tv.frame.WATCHLIST_NAME, "Settings")
    }
}
