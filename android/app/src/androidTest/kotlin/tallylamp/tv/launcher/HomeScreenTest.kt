package tallylamp.tv.launcher

import android.content.ContentValues
import android.content.Intent
import android.graphics.BitmapFactory
import android.media.tv.TvContract
import android.media.tv.TvContract.PreviewPrograms
import android.media.tv.TvContract.WatchNextPrograms
import android.net.Uri
import android.os.SystemClock
import android.util.Log
import android.view.KeyEvent.*
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.io.FileNotFoundException
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.keep.isHere
import tallylamp.core.keep.recordHere
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.ProfileRequest
import tallylamp.tv.Hands
import tallylamp.tv.House
import tallylamp.tv.MainActivity
import tallylamp.tv.box.Starts

/**
 * The box's own home screen, by what really stands in the box's list of programs, and by pressing what stands there (app/evening.sh tallylamp.tv.launcher.HomeScreenTest). A press in a process that
 * has just begun is app/evening.sh -t.
 */
class HomeScreenTest {
    private val house = House()
    private val app get() = house.app
    private val tv get() = house.tv
    private val desk get() = tv.launcher

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun come() {
        house.comeIn()
        house.forgetsAll()
        house.open()
        Hands.onMain { tv.settings.choose(All.ThisTv.hints, false); desk.forgetsWhatWasTakenOff() }
    }

    @After
    fun go() {
        Hands.onMain { tv.hub.value?.tuner?.stop(); tv.settings.change { tallylamp.core.settings.Settings() } }
        house.phoneFree()
    }

    // ---- what the box has ----

    /** One line of the box's list, as any launcher reads it. */
    private class Entry(val row: Long, val has: Map<String, String?>) {
        operator fun get(column: String) = has[column]
        val id get() = this[PreviewPrograms.COLUMN_INTERNAL_PROVIDER_ID].orEmpty().substringAfter('/')
        val title get() = this[PreviewPrograms.COLUMN_TITLE].orEmpty()
        val about get() = this[PreviewPrograms.COLUMN_SHORT_DESCRIPTION].orEmpty()
        val picture: Uri get() = Uri.parse(this[PreviewPrograms.COLUMN_POSTER_ART_URI])
        val intent: Intent get() = Intent.parseUri(this[PreviewPrograms.COLUMN_INTENT_URI], Intent.URI_INTENT_SCHEME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        override fun toString() = "$id: $title, $about"
    }

    private fun read(of: Uri): List<Entry> = app.contentResolver.query(of, null, null, null, null)!!.use { c ->
        buildList { while (c.moveToNext()) add(Entry(c.getLong(c.getColumnIndexOrThrow("_id")), c.columnNames.filter { it != PreviewPrograms.COLUMN_INTERNAL_PROVIDER_DATA }.associateWith { c.getString(c.getColumnIndexOrThrow(it)) })) }
    }

    /** As a launcher orders them: by when it was watched, the last first. */
    private fun next() = read(WatchNextPrograms.CONTENT_URI).sortedByDescending { it[WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS]!!.toLong() }
    private fun row() = read(PreviewPrograms.CONTENT_URI).sortedByDescending { it[PreviewPrograms.COLUMN_WEIGHT]!!.toInt() }
    private fun files() = TilePictures.dir(app).list().orEmpty().toSet()

    /** Every tile has its picture, and there is no picture that no tile has. */
    private fun eachHasItsPicture(why: String) {
        val all = next() + row()
        val there = files()
        assertEquals("$why: tiles without a picture, of ${all.size}", emptyList<Entry>(), all.filter { it[PreviewPrograms.COLUMN_POSTER_ART_URI]?.let(Uri::parse)?.lastPathSegment !in there })
        assertEquals("$why: pictures that nobody needs", emptySet<String>(), there - all.map { it.picture.lastPathSegment }.toSet())
    }

    /** Home on the remote, and then the few seconds until the launcher has it. */
    private fun leaves() {
        val was = desk.times
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the app is left") { !tv.isShown }
        val at = SystemClock.elapsedRealtime()
        Hands.until("the launcher has it") { desk.times > was }
        Log.i("HomeScreen", "in the launcher ${SystemClock.elapsedRealtime() - at} ms after the app was left")
    }

    private fun films() = house.ask { browse("films", mapOf("sort" to "title")) }.cards.filter { !it.inHouse && "4K" !in it.badges }
    /** One whose episodes are known. The house asks for them when it is asked, and has them a moment later. */
    private fun aShow(): Card {
        val all = house.ask { browse("shows", mapOf("sort" to "title")) }.cards.take(8)
        var found: Card? = null
        Hands.eventually("a show with episodes") { all.firstOrNull { s -> house.ask { title(s.key) }.seasons.firstOrNull { it.number > 0 }.let { it != null && it.episodes.size > 2 } }.also { found = it } != null }
        return found!!
    }

    /** Somebody is in the middle of a film and of a show, has favorites and a list, and something was recorded. */
    private fun anEvening(): List<Card> {
        val films = films()
        val show = aShow()
        val first = house.ask { title(show.key) }.seasons.first { it.number > 0 }.episodes.first()
        // An earlier test has forgotten the show, and only what is done after that brings it back.
        house.ask { seen(first.key, false) }
        Thread.sleep(1100)
        house.ask { seen(first.key, true) }
        Hands.eventually("what the film is about") { !house.ask { title(films[0].key) }.pending }
        house.watched(films[0].key, 60.0, 12)
        for (c in house.channels().take(3)) house.ask { favorite(c.key, true) }
        for (c in films.slice(3..4)) house.ask { watchlist(c.key, true) }
        return films
    }

    @Test
    fun whatIsInTheMiddleOfAndWhatIsOnStandsInTheBoxsList() {
        val films = anEvening()
        val a = house.channels()[0]
        val rec = house.ask { record(recordHere(a.key, "The Harbor Report", 0)) }
        Hands.eventually("something of it is there") { house.ask { recordings() }.any { it.id == rec.id && it.since > 0 } }
        Thread.sleep(8000)
        house.ask { stopRecording(rec.id) }
        Hands.eventually("it is kept") { house.ask { recordings() }.any { it.id == rec.id && it.isHere } }
        leaves()

        val next = next()
        assertEquals("$next", listOf(films[0].title), next.filter { it[WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE] == "${WatchNextPrograms.WATCH_NEXT_TYPE_CONTINUE}" }.map { it.title })
        val film = next.first { it.title == films[0].title }
        assertEquals("${PreviewPrograms.TYPE_MOVIE}", film[PreviewPrograms.COLUMN_TYPE])
        assertTrue("with its place: ${film[PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS]}", film[PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS]!!.toLong() in 50_000..90_000)
        assertTrue("and its length", film[PreviewPrograms.COLUMN_DURATION_MILLIS]!!.toLong() > 90_000)
        assertTrue("and what it is about: ${film.about}", film.about.length > 20)
        val episode = next.first { it[WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE] == "${WatchNextPrograms.WATCH_NEXT_TYPE_NEXT}" }
        assertEquals("the one after the one that was seen", "2", episode[PreviewPrograms.COLUMN_EPISODE_DISPLAY_NUMBER])
        assertNull("which nobody has begun", episode[PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS])
        assertTrue("nothing is in the future", next.all { it[WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS]!!.toLong() <= System.currentTimeMillis() })

        val row = row()
        assertTrue("${row.size}", row.size in 8..20)
        assertEquals("none twice, and none that is in Watch Next", row.size + next.size, (row + next).map { it.id }.toSet().size)
        val channels = row.filter { it.id.startsWith("c:") && '@' !in it.id }
        assertEquals("their favorites", house.channels().take(3).map { it.title }.toSet(), channels.map { it.title }.toSet())
        assertTrue("say what is on and until when: $channels", channels.all { Regex(".+, until \\d+:\\d\\d [AP]M\\..*").matches(it.about) })
        assertTrue("the recording: ${row.map { it.id }}, of ${house.ask { library() }.recordings}", row.any { it.id == "r:${rec.id}" && it.title == "The Harbor Report" })
        for (c in films.slice(3..4)) assertTrue("${c.title} is on their list", row.any { it.id == c.key && it.about.startsWith("On your watchlist.") })
        val kinds = row.map { if (it.id.startsWith("e:") || it.id.startsWith("c:")) 0 else if (it.id.startsWith("r:")) 1 else 2 }
        assertEquals("in that order", kinds.sorted(), kinds)

        val channel = app.contentResolver.query(TvContract.Channels.CONTENT_URI, null, null, null, null)!!.use { c -> c.moveToFirst(); assertEquals("one row of ours", 1, c.count); c.getLong(c.getColumnIndexOrThrow("_id")) to c.getString(c.getColumnIndexOrThrow(TvContract.Channels.COLUMN_DISPLAY_NAME)) }
        assertEquals("Tallylamp", channel.second)
        assertTrue("with a logo", app.contentResolver.openInputStream(TvContract.buildChannelLogoUri(channel.first))!!.use(BitmapFactory::decodeStream).width >= 160)

        // The pictures, as another app gets them.
        for (e in row + next) {
            val b = app.contentResolver.openInputStream(e.picture)!!.use(BitmapFactory::decodeStream)
            assertEquals("$e", 640 to 360, b.width to b.height)
        }
        assertEquals("no file that nobody needs", (row + next).map { it.picture.lastPathSegment }.toSet(), files())
        assertTrue("the shell is another app", Hands.shell("content read --uri ${row[0].picture}").length > 5000)
        theLauncherShowsThem(row, next)
    }

    /** Keys for whatever is in front, which here is another app. */
    private fun shell(vararg codes: Int) = codes.forEach { Hands.shell("input keyevent $it"); Thread.sleep(700) }

    /** Google's own launcher, which the emulators have: Watch Next is its second row, and ours comes after those of the apps that were there before. */
    private fun theLauncherShowsThem(row: List<Entry>, next: List<Entry>) {
        if ("tvlauncher" !in Hands.shell("cmd package resolve-activity --brief -a android.intent.action.MAIN -c android.intent.category.HOME")) return Log.i("HomeScreen", "another launcher").let { }
        shell(KEYCODE_HOME)
        Thread.sleep(4000)
        shell(KEYCODE_DPAD_DOWN)
        Thread.sleep(1500)
        Hands.shot("h-1-watch-next")
        assertTrue("Watch Next has ${next[0]}: ${Hands.words}", next[0].title in Hands.words)
        // What a tile is about stands under the one with focus, and nowhere else.
        for (i in 0 until 12) if (row[0].about.take(30) in Hands.words) break else shell(KEYCODE_DPAD_DOWN)
        Thread.sleep(1500)
        assertTrue("a row of ours begins with ${row[0]}: ${Hands.words}", row[0].about.take(30) in Hands.words)
        for (i in 1..5) {
            Hands.shot("h-1-row-$i")
            shell(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        }
    }

    @Test
    fun onlyWhatIsDifferentIsWritten() {
        val films = anEvening()
        leaves()
        val next = next()
        val row = row()
        val pictures = files()
        runBlocking(kotlinx.coroutines.Dispatchers.Main) { desk.make() }
        assertEquals("nothing", next.map { it.row to it.has }, next().map { it.row to it.has })
        assertEquals("nothing", row.map { it.row to it.has }, row().map { it.row to it.has })
        assertEquals("and no picture drawn", pictures, files())

        house.ask { watchlist(films[5].key, true) }
        house.watched(films[0].key, 72.0, 6)
        runBlocking(kotlinx.coroutines.Dispatchers.Main) { desk.make() }
        val then = row()
        assertTrue("what they keep now is there", then.any { it.id == films[5].key })
        // The house may deal what is new otherwise after that. Whatever is there before and after is the same line, and says the same.
        val was = row.associateBy { it.id }
        val both = then.filter { it.id in was }
        assertEquals("the same thing is the same line", both.map { was.getValue(it.id).row }, both.map { it.row })
        val same = both.filter { it.about == was.getValue(it.id).about } // what was new may be picked for them now
        assertTrue("$same", same.size > 8)
        fun Entry.without() = has - PreviewPrograms.COLUMN_WEIGHT
        assertEquals("those that stay are as they were", same.map { was.getValue(it.id).let { w -> w.row to w.without() } }, same.map { it.row to it.without() })
        assertTrue("with a few in another place", same.count { was.getValue(it.id)[PreviewPrograms.COLUMN_WEIGHT] == it[PreviewPrograms.COLUMN_WEIGHT] } > same.size / 2)
        val film = next().first { it.id == films[0].key }
        val before = next.first { it.id == films[0].key }
        assertEquals("the place moved, in the same line", before.row, film.row)
        assertNotEquals(before[PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS], film[PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS])
        assertEquals("under the same picture and the same word", listOf(before.picture, before[PreviewPrograms.COLUMN_INTENT_URI]), listOf(film.picture, film[PreviewPrograms.COLUMN_INTENT_URI]))
    }

    // ---- what somebody does in the launcher ----

    private val googles get() = "tvlauncher" in Hands.shell("cmd package resolve-activity --brief -a android.intent.action.MAIN -c android.intent.category.HOME")

    /**
     * To the tile, as somebody goes there: Watch Next is under the apps, and our row further down. The one with focus says its title, and a row remembers which that was. What a tile is about does not
     * tell one from another: two films of a list whose plots the house has not fetched yet say the same.
     *
     * Google's launcher can lose a row that was emptied and filled again, as after a lock, and has it again only once it is started anew, while the box has channel and tiles all along. A busy machine
     * may also draw a row so late that ours is passed. So it is gone there a second time, in a launcher that has just begun.
     */
    private fun goTo(e: Entry) {
        if (goes(e)) return
        Hands.shell("am force-stop com.google.android.tvlauncher")
        if (!goes(e)) throw AssertionError("no way to $e in the launcher, only to ${Hands.words}")
    }

    private fun goes(e: Entry): Boolean {
        shell(KEYCODE_HOME)
        Thread.sleep(4000)
        val all = next()
        if (all.any { it.row == e.row && it.id == e.id }) {
            shell(KEYCODE_DPAD_DOWN)
            for (i in 0 until all.size + 2) if (e.title in Hands.focused) return true else shell(KEYCODE_DPAD_RIGHT)
        } else for (i in 0 until 14) {
            val row = row()
            val to = row.indexOfFirst { it.id == e.id }
            for (n in 0 until 40) {
                var at = -1
                for (look in 0 until if (n == 0) 2 else 6) { // in our row it is only a matter of time
                    at = Hands.focused.trim().let { ring -> row.indexOfFirst { it.title == ring } }
                    if (at >= 0) break
                    Thread.sleep(500)
                }
                if (at < 0) break
                if (at == to) return true
                shell(if (at < to) KEYCODE_DPAD_RIGHT else KEYCODE_DPAD_LEFT)
            }
            shell(KEYCODE_DPAD_DOWN)
        }
        return false
    }

    /** The menu of the launcher for the tile with focus, which holding OK opens there too. */
    private fun chooses(what: String) {
        Hands.shell("input keyevent --longpress $KEYCODE_DPAD_CENTER")
        Hands.sees(what)
        Hands.eventually("on \"$what\"") { // a press can get lost while the menu opens, and the first line plays the tile
            Thread.sleep(500)
            (what in Hands.focused).also { if (!it) shell(KEYCODE_DPAD_DOWN) }
        }
        shell(KEYCODE_DPAD_CENTER)
        Thread.sleep(1500)
    }

    private fun make() = runBlocking(kotlinx.coroutines.Dispatchers.Main) { desk.make() }

    @Test
    fun whatSomebodyTakesOffInTheLauncherStaysOffUntilTheyWatchMoreOfIt() {
        if (!googles) return
        val film = anEvening()[0]
        leaves()
        goTo(next().first { it.id == film.key })
        chooses("Remove from Play Next")
        Hands.until("the box has it as taken off, or we have put it away already", 10_000) { next().none { it.id == film.key && it[WatchNextPrograms.COLUMN_BROWSABLE] != "0" } }
        make()
        assertTrue("it is not put there again: ${next()}", next().none { it.id == film.key })
        make()
        assertTrue("nor the next time", next().none { it.id == film.key })
        assertTrue("and does not come up in the row instead", row().none { it.id == film.key })
        assertTrue("the house was told nothing", house.ask { library() }.`continue`.any { it.key == film.key })
        house.watched(film.key, 80.0, 6)
        make()
        assertTrue("they have gone on with it on a phone", next().any { it.id == film.key })

        val tile = row().first { it.id.startsWith("c:") }
        goTo(tile)
        chooses("Remove")
        Hands.until("the same with a tile of the row", 10_000) { row().none { it.id == tile.id && it[PreviewPrograms.COLUMN_BROWSABLE] != "0" } }
        make()
        assertTrue(row().none { it.id == tile.id })
    }

    @Test
    fun whatIsTakenOffIsNotForgottenWhenAnotherPersonComesBeforeAnybodyHasLooked() {
        if (!googles) return
        val film = anEvening()[0]
        leaves()
        goTo(next().first { it.id == film.key })
        chooses("Remove from Play Next")
        Hands.until("the box has it as taken off", 10_000) { next().none { it.id == film.key && it[WatchNextPrograms.COLUMN_BROWSABLE] != "0" } }
        // The box calls in a minute, and that comes to nothing while the app is in front.
        house.open()
        val all = house.ask { boot() }.profiles
        fun comes(name: String, pin: String = "") = assertNull(runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.choose(all.first { it.name == name }.id, pin) })
        comes("Ada", "1357")
        Hands.until("Sam's are gone") { next().none { it.id == film.key } }
        comes("Sam")
        leaves()
        assertTrue("Sam has the rest of it: ${next()}", next().isNotEmpty())
        assertTrue("and not what he has taken off", next().none { it.id == film.key })

        // The same with a switch: off, and on again.
        val show = next().first()
        goTo(show)
        chooses("Remove from Play Next")
        Hands.until("the box has it as taken off", 10_000) { next().none { it.id == show.id && it[WatchNextPrograms.COLUMN_BROWSABLE] != "0" } }
        house.open()
        Hands.onMain { tv.settings.choose(All.ThisTv.watchNext, false) }
        Hands.until("Watch Next is empty", 10_000) { next().isEmpty() }
        Hands.onMain { tv.settings.choose(All.ThisTv.watchNext, true) }
        leaves()
        assertTrue("nor when it was switched off meanwhile: ${next()}", next().none { it.id == show.id || it.id == film.key })
    }

    @Test
    fun whatSomebodyAddsToWatchNextThemselvesStaysThereAndOpens() {
        if (!googles) return
        val film = anEvening()[3]
        leaves()
        val tile = row().first { it.id == film.key }
        goTo(tile)
        chooses("Add to Play Next")
        Hands.until("the box has a copy of it", 10_000) { next().any { it.id == film.key } }
        house.ask { watchlist(film.key, false) }
        make()
        assertTrue("it is not on their list any more", row().none { it.id == film.key })
        val copy = next().first { it.id == film.key }
        assertEquals("and stays where they have put it, under the same word", tile[PreviewPrograms.COLUMN_INTENT_URI], copy[PreviewPrograms.COLUMN_INTENT_URI])
        assertEquals(640, app.contentResolver.openInputStream(copy.picture)!!.use(BitmapFactory::decodeStream).width)
        app.startActivity(copy.intent)
        Hands.until("its page") { tv.isShown && tv.pages.top == Page.Title(film.key) }
        leaves()
        goTo(copy)
        chooses("Remove from Play Next")
        make()
        assertTrue("until they take it off", next().none { it.id == film.key })
        assertTrue("no picture of it is kept", copy.picture.lastPathSegment !in files())
    }

    // ---- whose ----

    private fun nothingIsThere(why: String) {
        Hands.until("$why: nothing of theirs stands in the box's list", 10_000) { next().isEmpty() && row().isEmpty() && files().isEmpty() && desk.kept.tokens.isEmpty() && !desk.kept.there }
    }

    private fun opensNothing(e: Entry) {
        Hands.onMain { tv.only(Page.Home) }
        app.startActivity(e.intent)
        Thread.sleep(1500)
        assertTrue("it is as if somebody had opened the app: ${tv.pages}", tv.isShown && tv.pages.top == Page.Home && house.state.phase == Phase.IDLE)
    }

    @Test
    fun itIsEmptyWhereTheAppWouldAskWhoIsWatchingAndForTheNextPerson() {
        anEvening()
        // The house remembers what this screen was on, whoever sat in front of it.
        val c = house.channels()[7]
        fun screens() = runBlocking { (tv.hub.value!!.client.boot() as tallylamp.core.house.Good).value.recent.map { it.key } }
        Hands.onMain { tv.watch(c) }
        Hands.eventually("Sam was on a channel here") { c.key in screens() }
        leaves()
        val sams = (next() + row())
        assertTrue(sams.size > 5)
        house.open()

        Hands.onMain { tv.settings.choose(All.Locks.ask, true) }
        nothingIsThere("they are asked at every start")
        Hands.onMain { tv.settings.choose(All.Locks.ask, false) }
        Hands.until("and there again when they are not", 20_000) { next().isNotEmpty() && row().isNotEmpty() }
        assertTrue("with new words", (next() + row()).none { e -> sams.any { it[PreviewPrograms.COLUMN_INTENT_URI] == e[PreviewPrograms.COLUMN_INTENT_URI] } })
        opensNothing(sams[0])

        val ada = house.ask { boot() }.profiles.first { it.name == "Ada" }
        val words = (next() + row()).map { it[PreviewPrograms.COLUMN_INTENT_URI] }.toSet()
        val seen = HashSet<String?>()
        var late = 0
        val watching = Thread { // whoever is there now must never see one of the last one's
            while (late < 60) {
                if (tv.known.person == ada.id) {
                    late++
                    if (late > 20) (next() + row()).mapTo(seen) { it[PreviewPrograms.COLUMN_INTENT_URI] }
                }
                Thread.sleep(100)
            }
        }.apply { start() }
        assertNull(runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.choose(ada.id, "1357") })
        watching.join(30_000)
        assertEquals("nothing of Sam's a moment after Ada is there", emptySet<String?>(), seen intersect words)
        leaves()
        assertTrue("Ada is in the middle of nothing: ${next()}", next().isEmpty())
        fun channels() = row().map { it.id }.filter { it.startsWith("c:") && '@' !in it }
        assertEquals("and has no channel that is a favorite of Sam's or that he was on", emptyList<String>(), channels())
        house.open()
        val d = house.channels()[8]
        Hands.onMain { tv.settings.choose(All.Banner.recentAfter, 5); tv.watch(d) }
        Hands.until("Ada is on one herself") { house.state.recents.any { it.key == d.key } }
        Hands.eventually("and the house knows it") { d.key in screens() }
        leaves()
        assertEquals("that one is hers", listOf(d.key), channels())
        house.open()
        val sam = house.ask { boot() }.profiles.first { it.name == "Sam" }
        assertNull(runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.choose(sam.id) })
    }

    @Test
    fun eachSwitchTakesItsOwnAndSigningOutTakesAll() {
        anEvening()
        leaves()
        house.open()
        Hands.onMain { tv.open(Page.Settings("THIS_TV")) }
        Hands.focusOn("This TV")
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo(All.ThisTv.watchNext.label)
        Hands.shot("h-5-settings")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("Watch Next is empty", 10_000) { next().isEmpty() }
        assertEquals(false, tv.settings.now[All.ThisTv.watchNext])
        assertTrue(row().isNotEmpty())
        Hands.onMain { tv.settings.choose(All.ThisTv.watchNext, true); tv.settings.choose(All.ThisTv.row, false) }
        Hands.until("the row is empty, and Watch Next is back", 20_000) { row().isEmpty() && next().isNotEmpty() }
        assertEquals("the row itself stays, for when it is wanted again", 1, app.contentResolver.query(TvContract.Channels.CONTENT_URI, null, null, null, null)!!.use { it.count })
        Hands.onMain { tv.settings.choose(All.ThisTv.watchNext, false) }
        nothingIsThere("both are off")
        Hands.onMain { tv.settings.choose(All.ThisTv.watchNext, true); tv.settings.choose(All.ThisTv.row, true) }
        Hands.until("both are back", 20_000) { row().isNotEmpty() && next().isNotEmpty() }

        runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.client.signOut() }
        Hands.onMain { tv.hub.value!!.greet() }
        nothingIsThere("signed out")
        assertEquals(Page.Pairing, tv.pages.top)
    }

    private fun waits() = app.getSystemService(android.app.job.JobScheduler::class.java).getPendingJob(2)

    /** The power goes after our file says that these are gone, and before the box's list was told. This is the next start: a file without tiles, and a list with all of them. */
    @Test
    fun whatACutOfThePowerHasLeftHalfDoneIsMadeGoodAtTheNextStart() {
        anEvening()
        leaves()
        assertTrue(row().size > 5)
        house.open()
        assertTrue(tv.files.launcher.writeNow(desk.kept.empty().copy(whose = desk.kept.whose)))
        Hands.onMain { LauncherDesk(tv).adjust(begins = true) }
        Hands.until("the last one's are gone, with the app in front", 10_000) { next().isEmpty() && row().isEmpty() && files().isEmpty() }
        leaves()
        eachHasItsPicture("they are there again")

        // Where there is nobody after it, nothing else would ever look: so the box calls until it is done.
        assertNotNull("the box calls", Hands.onMain { tv.settings.choose(All.Locks.ask, true); waits() })
        nothingIsThere("they are asked at every start")
        Hands.until("and not any more after that") { waits() == null }
    }

    /** A file that cannot be written, as when the disk is full. */
    private fun onAFullDisk(what: () -> Unit) {
        val part = java.io.File(app.noBackupFilesDir, "tallylamp/launcher.json.part")
        part.delete()
        assertTrue(part.mkdir())
        try {
            what()
        } finally {
            assertTrue(part.delete())
        }
    }

    @Test
    fun aFullDiskKeepsNothingThereThatIsNotWantedAnyMore() {
        anEvening()
        leaves()
        house.open()
        onAFullDisk {
            Hands.onMain { tv.settings.choose(All.ThisTv.watchNext, false) }
            Hands.until("Watch Next is empty", 10_000) { next().isEmpty() }
            assertTrue("the row has what it had: ${row()}", row().size > 5 && row().all { it.picture.lastPathSegment in files() })
            Hands.onMain { tv.settings.choose(All.Locks.ask, true) }
            Hands.until("nothing is there where they are asked at every start", 10_000) { next().isEmpty() && row().isEmpty() && files().isEmpty() }
        }
        Hands.onMain { tv.settings.change { tallylamp.core.settings.Settings() } }
        Hands.until("with room again everything is back", 20_000) { next().isNotEmpty() && row().isNotEmpty() }
    }

    @Test
    fun whatIsStillBeingMadeAsTheyGoLeavesNothingBehind() {
        val films = anEvening()
        leaves()
        for ((round, after) in listOf(400L, 900L, 1600L, 2500L).withIndex()) {
            other(films, round)
            val job = Hands.onMain { desk.called {} }
            Thread.sleep(after)
            Hands.onMain { tv.settings.choose(All.Locks.ask, true) }
            runBlocking { job.join() }
            Thread.sleep(500)
            nothingIsThere("after $after ms")
            Hands.onMain { tv.settings.choose(All.Locks.ask, false) }
            Hands.until("there again", 30_000) { next().isNotEmpty() && row().isNotEmpty() }
        }
    }

    @Test
    fun aPictureIsHandedOutByItsNameAndNothingElseIs() {
        anEvening()
        leaves()
        val name = row()[0].picture.lastPathSegment!!
        fun at(path: String) = Uri.parse("content://${app.packageName}.tiles$path")
        assertEquals("image/jpeg", app.contentResolver.getType(at("/$name")))
        for (it in listOf("/", "", "/$name/", "/tiles/$name", "/..%2Ftallylamp%2Fsign-in", "/../tallylamp/sign-in", "/%2E%2E/tallylamp/sign-in", "/tallylamp/sign-in", "/${"0".repeat(32)}.jpg", "/${name.uppercase()}")) {
            assertThrows("$it", FileNotFoundException::class.java) { app.contentResolver.openInputStream(at(it)) }
            assertNull(it, app.contentResolver.getType(at(it)))
        }
        for (mode in listOf("w", "rw", "rwt", "wa")) assertThrows(mode, FileNotFoundException::class.java) { app.contentResolver.openFileDescriptor(at("/$name"), mode) }
        assertNull("it lists nothing", app.contentResolver.query(at("/"), null, null, null, null))
        assertEquals(0, app.contentResolver.delete(at("/$name"), null, null))
        assertTrue(name in files())
    }

    // ---- what a press does ----

    private fun back() = Hands.press(KEYCODE_BACK)

    @Test
    fun aFilmPlaysAtItsPlaceAndBackLeadsHomeAndNeverOut() {
        val film = anEvening()[0]
        leaves()
        val e = next().first { it.id == film.key }
        assertEquals("the word is all there is in it", listOf(null, "tile"), listOf(e.intent.extras, e.intent.data!!.host))
        Hands.onMain { tv.settings.choose(All.ThisTv.opens, Opens.LAST) } // whatever the app begins with otherwise
        app.startActivity(e.intent)
        Hands.until("it is there, full") { tv.isShown && tv.pages.top == Page.Watching }
        house.plays("the film", film.key)
        assertTrue("at its place, and not at its beginning: ${house.state.place.at}", house.state.place.at > 50)
        Hands.shot("h-2-film")

        back()
        Hands.until("Home") { tv.pages == Pages(Page.Home) }
        assertTrue(tv.isShown)
        assertTrue("the film waits, with its place", house.state.paused)
        Hands.shot("h-3-back-home")

        // The window is made anew, as the box does it when it needs the room: whatever they have gone on to is there, and not the film a second time.
        val c = house.channels()[0]
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 5); tv.watch(c) }
        house.plays("something else", c.key)
        val activity = Hands.onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).filterIsInstance<MainActivity>().single() }
        Hands.onMain { activity.recreate() }
        Hands.until("another window") { Hands.onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).any { it is MainActivity && it !== activity } } }
        house.plays("what was on", c.key)
        assertEquals(Page.Watching, tv.pages.top)

        // From the list of recent apps it is the app, and not the film.
        Hands.onMain { tv.settings.choose(All.ThisTv.opens, Opens.HOME) }
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        val recent = app.getSystemService(android.app.ActivityManager::class.java).appTasks.map { it.taskInfo?.baseIntent?.component?.className }
        assertTrue("what the tile started is in no list: $recent", recent.none { it == OpensActivity::class.java.name })
        house.open()
        Thread.sleep(1500)
        assertEquals("nothing plays by itself", Phase.IDLE, house.state.phase)
    }

    @Test
    fun aChannelPlaysAndBackLeadsHomeAndThenAsEverywhere() {
        anEvening()
        leaves()
        val c = house.channels()[0]
        app.startActivity(row().first { it.id == c.key }.intent)
        house.plays("the channel", c.key)
        assertEquals(Page.Watching, tv.pages.top)
        Hands.onMain { tv.watch.gone() }
        back()
        Hands.until("Home, and not the guide") { tv.pages == Pages(Page.Home) }
        assertEquals("it goes on, small", c.key, house.state.session?.key)
        back()
        Hands.until("back to the picture, as everywhere") { tv.pages.top == Page.Watching }
        assertTrue("never out while something plays", tv.isShown)

        // With the app in front and something on, as when a card of the box lies over it.
        val d = house.channels()[1]
        app.startActivity(row().first { it.id == d.key }.intent)
        house.plays("the other one", d.key)
        assertEquals(Pages(listOf(Page.Home, Page.Watching), outside = true), tv.pages)
    }

    @Test
    fun aTitleOpensItsPageAndPlaysNothing() {
        val film = anEvening()[3]
        leaves()
        app.startActivity(row().first { it.id == film.key }.intent)
        Hands.until("its page") { tv.isShown && tv.pages == Pages(Page.Home, Page.Title(film.key)) }
        Hands.focusOn("Play")
        Hands.sees(film.title)
        Hands.shot("h-4-title")
        assertEquals(Phase.IDLE, house.state.phase)
        back()
        Hands.until("Home") { tv.pages == Pages(Page.Home) && tv.isShown }
    }

    @Test
    fun aWordOfSomebodyElseOpensTheAppAndNothingElse() {
        anEvening()
        leaves()
        val real = row().first { it.id == house.channels()[0].key }.intent
        fun like(change: Intent.() -> Unit) = Intent(real).apply(change)
        val token = real.data!!.lastPathSegment!!
        val strange = listOf(
            like { data = Uri.parse("tallylamp://tile/${"0".repeat(32)}") }, like { data = null }, like { data = Uri.parse("mailto:nobody") }, like { data = Uri.parse("tallylamp://tile/") },
            like { data = Uri.parse("https://tile/$token") }, like { data = null; putExtra("token", token); putExtra("card", "c:us:harbor-news") },
            like { addFlags(Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) },
            Intent(app, MainActivity::class.java).setData(real.data).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
        )
        for (it in strange) {
            Hands.shell("input keyevent $KEYCODE_HOME")
            Hands.until("left") { !tv.isShown }
            app.startActivity(it)
            Hands.until("$it: the app") { tv.isShown }
            Thread.sleep(1000)
            assertEquals("$it", Page.Home, tv.pages.top)
            assertEquals("$it", Phase.IDLE, house.state.phase)
        }
    }

    @Test
    fun whoHasToSayFirstWhoTheyAreGetsItAfterThat() {
        val c = house.channels()[0]
        val sam = house.ask { boot() }.profiles.first { it.name == "Sam" }
        val guest = house.ask { addPerson(ProfileRequest("Guest", "adult")) }
        house.ask { savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "2468")) }
        try {
            house.open()
            assertNull(runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.choose(guest.id) })
            runBlocking { assertTrue(tv.hub.value!!.client.favorite(c.key, true) is Good) }
            leaves()
            val intent = row().first { it.id == c.key }.intent
            // The box does not know it as the tile is pressed: whoever was on this screen is not in the house any more.
            house.deletesPerson(guest.id)
            Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0) }
            app.startActivity(intent)
            Hands.sees("Who's watching?")
            assertEquals(Page.People, tv.pages.top)
            assertNull(runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.choose(sam.id, "2468") })
            Hands.onMain { tv.answeredWho() }
            house.plays("what they had pressed", c.key)
            assertEquals(Page.Watching, tv.pages.top)
        } finally {
            house.ask { savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "")) }
        }
    }

    // ---- without anybody ----

    /** Other channels and other films than in the last [round], each with a picture that has to be drawn. */
    private fun other(films: List<Card>, round: Int) {
        val l = house.ask { library() }
        for (c in l.favorites) house.ask { favorite(c.key, false) }
        for (c in l.watchlist) house.ask { watchlist(c.key, false) }
        for (c in house.channels().drop(3 + round * 3).take(3)) house.ask { favorite(c.key, true) }
        for (c in films.slice(6 + round * 4..9 + round * 4)) house.ask { watchlist(c.key, true) }
    }

    /** As after a night in standby: the screen goes on, and what the box should have called for long ago runs at the same moment. */
    @Test
    fun theScreenGoesOnAndTheBoxCallsAtTheSameMoment() {
        val films = anEvening()
        leaves()
        for (round in 0 until 4) {
            other(films, round)
            val was = desk.times
            Hands.onMain { desk.madeAt = null; desk.awake() }
            Thread.sleep(200L * round)
            val job = Hands.onMain { desk.called {} }
            Hands.until("both have been", 60_000) { desk.times >= was + 2 && job.isCompleted }
            Thread.sleep(500)
            eachHasItsPicture("round $round")
        }
    }

    /** A launcher puts a tile into Watch Next by hand as a copy of its line, made here as it makes it: walking Google's launcher to the tile is another test's business. */
    @Test
    fun aCopySomebodyMadeInWatchNextGoesWhenItsChannelIsLocked() {
        anEvening()
        val kept = house.channels()[0]
        leaves()
        val tile = row().first { it.id == kept.key }
        val copy = ContentValues().apply {
            for (column in listOf(PreviewPrograms.COLUMN_INTERNAL_PROVIDER_ID, PreviewPrograms.COLUMN_TITLE, PreviewPrograms.COLUMN_POSTER_ART_URI, PreviewPrograms.COLUMN_INTENT_URI)) put(column, tile[column])
            put(PreviewPrograms.COLUMN_TYPE, PreviewPrograms.TYPE_CHANNEL)
            put(WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE, WatchNextPrograms.WATCH_NEXT_TYPE_WATCHLIST)
            put(WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS, System.currentTimeMillis())
        }
        assertNotNull(app.contentResolver.insert(WatchNextPrograms.CONTENT_URI, copy))
        try {
            make()
            assertTrue("it stays where it was put: ${next()}", next().any { it.id == kept.key })
            house.ask { changeChannel(kept.key, ChannelChange(locked = true)) }
            make()
            assertEquals("and is gone with the lock, as its tile is: ${next() + row()}", emptyList<String>(), (next() + row()).map { it.id }.filter { it == kept.key })
        } finally {
            runBlocking {
                house.phone.unlock("1357", "settings")
                house.phone.restoreChannel(kept.key)
            }
        }
    }

    /** A home screen is seen by whoever walks past: what a grown-up locked is nowhere on it, also while a PIN holds it open here, and nothing of an evening in private gets there. */
    @Test
    fun whatIsLockedOrWatchedPrivatelyStandsNowhere() {
        anEvening()
        val channels = house.channels()
        val (kept, taped) = channels
        val other = channels[2]
        val screen = tv.hub.value!!.boot.value!!.screen!!.id
        val rec = house.ask { record(recordHere(taped.key, "The Locked Report", 0)) }
        Hands.eventually("something of it is there") { house.ask { recordings() }.any { it.id == rec.id && it.since > 0 } }
        Thread.sleep(8000)
        house.ask { stopRecording(rec.id) }
        Hands.eventually("it is kept") { house.ask { recordings() }.any { it.id == rec.id && it.isHere } }
        leaves()
        assertTrue("before the lock: ${row()}", row().any { it.id == kept.key } && row().any { it.id == "r:${rec.id}" })
        try {
            for (key in listOf(kept.key, taped.key)) house.ask { changeChannel(key, ChannelChange(locked = true)) }
            fun none(why: String) {
                make()
                val there = next() + row()
                assertEquals("$why: $there", emptyList<String>(), there.map { it.id }.filter { it == kept.key || it == taped.key || it == "r:${rec.id}" || it.startsWith("${kept.key}@") || it.startsWith("${taped.key}@") })
                assertTrue("$why: what is not locked is there: $there", there.any { it.id == other.key })
            }
            none("shut")
            // A grown-up types the PIN, and for half an hour nothing is shut here. Once something is locked the phone needs a PIN too before it changes how a screen asks.
            house.ask { unlock("1357", "settings") }
            house.ask { saveLocks(screen, LockRules(30, start = false, settings = false)) }
            assertTrue(runBlocking { tv.hub.value!!.client.unlock("1357", "channels") } is tallylamp.core.house.Good)
            none("open")

            // Where the app asks for a PIN before it opens, there is nothing at all.
            house.ask { saveLocks(screen, LockRules(30, start = true, settings = false)) }
            make() // as the box does it while the app is closed, and has not heard of the rule
            nothingIsThere("a PIN before the app opens")
        } finally {
            runBlocking {
                house.phone.unlock("1357", "settings")
                for (key in listOf(kept.key, taped.key)) house.phone.restoreChannel(key)
                house.phone.saveLocks(screen, LockRules(0, start = false, settings = false))
            }
        }
        house.open() // the app hears that nothing is asked any more
        Hands.until("there again once nothing is asked", 30_000) { !tv.known.closed }

        // Privately: with no favorites the row has the channels they were on themselves.
        for (c in channels.take(3)) house.ask { favorite(c.key, false) }
        val (a, b) = channels[4] to channels[5]
        house.open()
        Hands.onMain { tv.settings.choose(All.Banner.recentAfter, 5) }
        for (c in listOf(a, b)) {
            Hands.onMain { tv.watch(c) }
            Hands.until("${c.title} counts") { house.state.recents.firstOrNull()?.key == c.key }
            Hands.eventually("and the house knows it") { runBlocking { (tv.hub.value!!.client.boot() as tallylamp.core.house.Good).value.recent.any { it.key == c.key } } }
        }
        fun mine() = row().map { it.id }.filter { it == a.key || it == b.key }
        leaves()
        assertEquals("the last one first", listOf(b.key, a.key), mine())
        house.open()
        assertTrue(runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.privately(true) })
        try {
            Hands.onMain { tv.watch(a) }
            Hands.until("watched privately") { house.state.private && house.state.recents.firstOrNull()?.key == a.key }
            val film = films()[1]
            Hands.onMain { tv.watch(film) }
            Hands.until("a movie, privately") { house.state.session?.key == film.key && house.state.phase == Phase.PLAYING && house.state.private }
            Thread.sleep(35_000) // the house keeps a place from half a minute in, and this one is not to be kept
            leaves()
            assertEquals("as it was before", listOf(b.key, a.key), mine())
            assertTrue("${next()}", next().none { it.id == film.key })
        } finally {
            house.open()
            runBlocking(kotlinx.coroutines.Dispatchers.Main) { tv.hub.value!!.privately(false) }
        }
    }

    @Test
    fun aNetworkThatComesAMomentAfterTheScreenIsNotWaitedForTenMinutes() {
        val films = anEvening()
        leaves()
        house.ask { watchlist(films[12].key, true) }
        val was = desk.times
        try {
            Hands.shell("cmd connectivity airplane-mode enable")
            Thread.sleep(3000)
            Hands.onMain { desk.madeAt = null; desk.awake() }
            Hands.until("the house does not answer") { desk.times > was }
        } finally {
            Hands.shell("cmd connectivity airplane-mode disable")
        }
        Hands.until("it is made anew as there is a network", 60_000) { desk.madeAt != null }
        assertTrue("with what was added on a phone", row().any { it.id == films[12].key })
    }

    private fun inACorner() = Hands.onMain { listOf(Stage.RESUMED, Stage.PAUSED, Stage.STOPPED).flatMap(ActivityLifecycleMonitorRegistry.getInstance()::getActivitiesInStage).any { it is MainActivity && it.isInPictureInPictureMode } }

    @Test
    fun whileThePictureIsInACornerTheHomeScreenIsWhatTheyLookAt() {
        val films = anEvening()
        val c = house.channels()[0]
        leaves()
        house.open()
        Hands.onMain { tv.settings.choose(All.ThisTv.corner, true); tv.watch(c) }
        house.plays("a channel", c.key)
        house.ask { watchlist(films[9].key, true) }
        val was = desk.times
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.eventually("it goes on in a corner") { inACorner() }
        Hands.until("the launcher has it", 20_000) { desk.times > was }
        assertTrue("the picture is there", tv.isShown)
        assertTrue("and what was added while they watched", row().any { it.id == films[9].key })
        Hands.shot("h-6-corner")
        house.ask { watchlist(films[10].key, true) }
        Hands.shell("cmd jobscheduler run -f ${app.packageName} 2")
        Hands.until("the box calls, and it is made for as long as the corner is there") { desk.times > was + 1 }
        assertTrue(row().any { it.id == films[10].key })
        assertEquals("the channel went on", c.key, house.state.session?.key)

        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.eventually("large again") { !inACorner() }
        Hands.until("the box waits with its next call") { waits() != null }
        val then = desk.times
        Hands.shell("cmd jobscheduler run -f ${app.packageName} 2")
        Thread.sleep(5000)
        assertEquals("nobody sees the launcher now", then, desk.times)
    }

    @Test
    fun itIsMadeAnewWhileTheAppIsClosedAndNobodyIsAskedForTheLine() {
        anEvening()
        leaves()
        Hands.until("the box calls again") { waits() != null }
        val wait = waits()!!.minLatencyMillis / 1000
        assertTrue("in ten minutes to half an hour: $wait s", wait in 595..1810)
        assertTrue("with a network, and without waking the box", waits()!!.run { networkType == android.app.job.JobInfo.NETWORK_TYPE_ANY && maxExecutionDelayMillis == 0L || !isPeriodic })
        val was = desk.times
        house.ask { watchlist(films()[7].key, true) }
        Hands.shell("cmd jobscheduler run -f ${app.packageName} 2")
        Hands.until("the box has called") { desk.times > was }
        assertTrue("what was added on a phone is there", row().any { it.id == films()[7].key })
        Hands.until("and it is set anew") { waits() != null }
        assertEquals("nobody has the line", "free", house.ask { line() }.state)
        assertEquals(Phase.IDLE, house.state.phase)

        // The box starts, and the launcher asks. Of ten questions one is answered.
        val then = desk.times
        Hands.onMain { Starts().onReceive(app, Intent(Intent.ACTION_BOOT_COMPLETED)) }
        repeat(10) { app.sendBroadcast(Intent(TvContract.ACTION_INITIALIZE_PROGRAMS).setPackage(app.packageName)) }
        Thread.sleep(1500)
        assertTrue("it waits a minute after the last time", waits()!!.minLatencyMillis in 1..60_000)
        assertEquals(then, desk.times)
        Hands.shell("cmd jobscheduler run -f ${app.packageName} 2")
        Hands.until("then it is made") { desk.times > then }
    }

    @Test
    fun aHouseThatIsAwayLeavesWhatIsThere() {
        anEvening()
        leaves()
        val next = next()
        val row = row()
        try {
            Hands.shell("cmd connectivity airplane-mode enable")
            Thread.sleep(3000)
            runBlocking(kotlinx.coroutines.Dispatchers.Main) { desk.make() }
            assertEquals(next.map { it.row }, next().map { it.row })
            val now = System.currentTimeMillis() / 1000
            val over = desk.kept.tiles.row.filter { it.until in 1..now }.map { it.id }
            assertEquals("all but what is over", row.map { it.id } - over.toSet(), row().map { it.id })
        } finally {
            Hands.shell("cmd connectivity airplane-mode disable")
            Hands.eventually("the network is back", 40_000) { Hands.shell("dumpsys connectivity").contains("state: CONNECTED/CONNECTED") }
            Thread.sleep(4000)
        }
        assertNotNull(runBlocking(kotlinx.coroutines.Dispatchers.Main) { desk.make() })
    }

    /** Nothing that this test has put on the phone holds the line. */
    private fun House.phoneFree() = runBlocking { (phone.line() as? tallylamp.core.house.Good)?.value?.let { if (it.state == "busy") phone.stopLine(it.holder) } }
}
