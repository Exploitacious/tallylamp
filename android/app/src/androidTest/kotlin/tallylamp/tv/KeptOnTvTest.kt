package tallylamp.tv

import android.view.KeyEvent.*
import java.io.Closeable
import java.io.InputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.time.Instant
import java.time.ZoneId
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.browse.Marked
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.Taste
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.kit.Notices

/**
 * What is kept and what is promised, with the keys of a remote (app/evening.sh tallylamp.tv.KeptOnTvTest). The house is in the time zone of the machine it runs on and the emulator in GMT, so every time on the screen
 * has to be the TV's own. A refusal is made by a door in front of the house that answers one kind of request with a no, after a moment.
 */
class KeptOnTvTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val now get() = System.currentTimeMillis() / 1000
    private val says get() = Say(zone = ZoneId.systemDefault())
    private val address = checkNotNull(androidx.test.platform.app.InstrumentationRegistry.getArguments().getString("house")).toHttpUrl()
    private var door: Door? = null

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun <T> house(ask: suspend () -> tallylamp.core.house.Answer<T>): T = runBlocking { when (val a = ask()) { is Good -> a.value; is Failed -> error("${a.code}: ${a.say}") } }

    @Before
    fun begin() {
        h.begin()
        Hands.onMain { h.hub.tuner.stop(); tv.settings.change { Settings() } }
        for (s in house { h.phone.series() }) house { h.phone.endSeries(s.id) }
        for (r in house { h.phone.recordings() }) house { h.phone.removeRecording(r.id) }
        for (r in house { h.phone.reminders() }) house { h.phone.forgetReminder(r.key) }
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home) }
        Thread.sleep(400)
    }

    @After
    fun backToTheHouse() {
        door?.close()
        door = null
        Hands.onMain { tv.sheets.clear() }
        if (Hands.onMain { tv.hub.value?.address != address }) enter(address)
    }

    private fun enter(at: okhttp3.HttpUrl) {
        runBlocking(Dispatchers.Main) {
            val hub = tv.belongsTo(at)
            hub.came((hub.client.signIn("evening-lamp", "Living room TV", "tv") as Good).value)
            assertTrue(hub.choose(hub.boot.value!!.profiles.first { it.name == "Sam" }.id) == null)
        }
        h.open()
        Hands.until("the list the arrows go through") { h.hub.lineup.value != null }
    }

    /** The TV goes through the door from now on. */
    private fun throughTheDoor(): Door = Door(address).also {
        door = it
        enter("http://127.0.0.1:${it.port}".toHttpUrl())
    }

    private fun recordings() {
        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("Recordings")
    }

    @Test
    fun aRepeatKeepsTheHourThatWasChosenOnThisTv() {
        Hands.onMain { tv.watch(h.channels[1]) }
        h.plays("a channel")
        recordings()
        h.goTo("Record a series", KEYCODE_DPAD_UP, 6)
        h.goTo("Schedule a recording", KEYCODE_DPAD_RIGHT, 2)
        h.ok()
        h.goTo("Start time")
        h.ok()
        Hands.focusOn("Hour")
        Hands.press(KEYCODE_DPAD_UP)
        h.ok()
        val chosen = Regex("\\d{1,2}:\\d\\d [AP]M").find(Hands.focused)!!.value
        h.goTo("Repeat")
        h.ok()
        h.goTo("Weekdays")
        h.ok()
        Hands.sees("Next:")
        Hands.sees("Repeats follow your household's clock")
        h.shot("k-01-repeat-another-zone")
        h.goTo("Schedule recording")
        h.ok()
        Hands.until("a rule by the clock") { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
        val s = tv.keeping.series.single()
        assertEquals("what comes is at the hour that was chosen, on this clock", chosen, says.clock(s.coming.first().start))
        assertTrue("the house keeps it on its own clock: ${s.rule.at}", s.rule.at != says.clock(s.coming.first().start))
        Hands.sees(chosen.dropLast(3))
        h.shot("k-02-upcoming")
    }

    @Test
    fun aRuleThatIsChangedCannotBecomeNeverAndStaysOneRule() {
        val a = h.channels[0]
        house { h.phone.addSeries(SeriesRule(a.key, "By The Clock", nights = listOf(1, 2), at = "15:00", minutes = 60)) }
        recordings()
        Hands.until("the rule is known") { tv.keeping.kept()?.shows?.size == 1 }
        h.goTo("Next ") // the row of the series, and not one of its recordings above it
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Edit recording rule")
        h.ok()
        h.goTo("Repeat")
        h.ok()
        assertFalse("\"Never\" would make one recording and leave the rule: ${Hands.words}", "Never" in Hands.words)
        h.shot("k-03-rule-days")
        // Every ticked day but the last can be unticked.
        h.goTo("Monday")
        h.ok()
        h.goTo("Tuesday")
        h.ok()
        Hands.sees("Choose at least one day")
        h.shot("k-03b-last-day-stays")
        h.back()
        h.goTo("Save")
        h.ok()
        Hands.until("the sheet is gone") { !tv.sheets.any }
        Thread.sleep(1500)
        assertEquals("one rule, on the day that stayed", listOf(2), house { h.phone.series() }.singleOrNull()?.rule?.nights)
        assertEquals("and no recording beside it", 0, house { h.phone.recordings() }.count { it.series == 0L })
    }

    @Test
    fun anOverlapSaysWhoWinsOnThisClockAndPriorityWarnsBeforeOk() {
        // Neither channel has an archive, so one of the two is really lost.
        val (a, b) = house { h.phone.guide("mine", limit = 100) }.channels.let { all -> h.channels.filter { c -> all.firstOrNull { it.key == c.key }?.catchup == 0 } }
        val soon = now / 3600 * 3600 + 3 * 3600
        house { h.phone.record(RecordRequest(a.key, soon, soon + 3600, "The Harbor Game", fromReel = false)) }
        Hands.until("the TV knows it") { tv.keeping.all?.size == 1 }
        Hands.onMain { tv.keeping.record(b.key, soon + 600, soon + 3000, "Second Feature") }
        Hands.sees(Say.together("Overlaps The Harbor Game at ${says.clock(soon)}"))
        assertFalse("no promise of what will not happen: ${Hands.words}", "Second Feature will be recorded" in Hands.words)
        h.shot("k-04-conflict")
        Hands.focusOn("OK")
        h.ok()
        recordings()
        h.goTo("Second Feature")
        Hands.sees("Overlaps The Harbor Game at ${says.clock(soon)}")
        h.ok()
        Hands.sees("Stops what viewers in Tallylamp are watching")
        h.shot("k-05-priority-warns")
    }

    @Test
    fun largeWordsStandWholeAlsoOverMidnight() {
        val (a, b) = house { h.phone.guide("mine", limit = 100) }.channels.let { all -> h.channels.filter { c -> all.firstOrNull { it.key == c.key }?.catchup == 0 } }
        Hands.onMain { tv.settings.choose(All.Look.text, tallylamp.core.settings.Size.LARGE) }
        // A quarter past eleven on this TV, tomorrow: into the next day.
        val late = java.time.LocalDate.now().plusDays(1).atTime(23, 15).atZone(ZoneId.systemDefault()).toEpochSecond()
        house { h.phone.record(RecordRequest(a.key, late, late + 3600, "The Harbor Game", fromReel = false)) }
        Hands.until("the TV knows it") { tv.keeping.all?.size == 1 }
        Hands.onMain { tv.keeping.record(b.key, late + 600, late + 4200, "A Very Long Name of a Documentary About the Lighthouses of the Northern Coast") }
        Hands.sees("Recording conflict")
        h.shot("k-10-large-conflict")
        h.ok()
        recordings()
        Hands.sees("11:15 PM to 12:15 AM")
        h.shot("k-11-large-over-midnight")
        h.goTo("A Very Long Name")
        h.ok()
        Hands.sees("Stops what viewers in Tallylamp are watching")
        h.shot("k-12-large-priority")
        h.back()
        h.goTo("A Very Long Name")
        h.ok()
        h.goTo("Change times")
        h.ok()
        Hands.sees("Record even if someone is watching")
        h.goTo("Record even if someone is watching")
        h.shot("k-13-large-times")
        // A sheet of the same kind put up in the very frame the last one goes takes over where its ring was, which no hand on a remote can do.
        Hands.onMain { tv.sheets.clear() }
        Thread.sleep(600)
        Hands.onMain { tv.keeping.remindAt(a) }
        Hands.sees("Set a custom reminder")
        h.goTo("Time")
        h.ok()
        Hands.press(KEYCODE_DPAD_DOWN)
        h.ok()
        h.shot("k-14-large-passed")
    }

    @Test
    fun undoOfAWholeShowGivesBackExactlyWhatWasWatched() {
        val show = house { h.phone.browse("shows", mapOf("sort" to "rating")) }.cards[0]
        Hands.eventually("its episodes") { house { h.phone.title(show.key) }.seasons.isNotEmpty() }
        fun seen() = house { h.phone.title(show.key) }.seasons.flatMap { it.episodes }.filter { it.seen }.map { it.key }
        house { h.phone.seen(show.key, false) }
        val first = house { h.phone.title(show.key) }.seasons.first { it.number == 1 }.episodes.first().key
        house { h.phone.seen(first, true) }
        Hands.onMain { tv.open(Page.Title(show.key)) }
        Hands.focusOn("Play")
        Hands.walk(KEYCODE_DPAD_DOWN, "S1 E", most = 2)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Play")
        Hands.walk(KEYCODE_DPAD_DOWN, "Mark the whole show as watched")
        h.ok()
        Hands.eventually("all of it") { seen().size > 1 }
        Hands.sees("Undo")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Undo")
        h.ok()
        Hands.eventually("as it was") { seen() == listOf(first) }
        house { h.phone.seen(show.key, false) }
    }

    @Test
    fun aMomentThatHasPassedCannotBeChosenForAnAlert() {
        Hands.onMain { tv.keeping.remindAt(h.channels[0]) }
        Hands.sees("Set a custom reminder")
        h.goTo("Time")
        h.ok()
        Hands.focusOn("Hour")
        // Down the wheel until what it shows is behind us: an hour down from 12 is 11 of the same half of the day, which is still to come.
        fun shown() = Regex("(\\d{1,2}):(\\d\\d) ([AP])M").find(Hands.focused)!!.destructured.let { (h, m, half) -> (h.toInt() % 12 + if (half == "P") 12 else 0) * 60 + m.toInt() }
        val at = java.time.LocalTime.now().let { it.hour * 60 + it.minute }
        for (n in 0 until 12) {
            Hands.press(KEYCODE_DPAD_DOWN)
            if (shown() < at - 1) break
        }
        h.ok()
        Thread.sleep(300)
        Hands.sees("That time has already passed")
        Hands.focusOn("Hour") // the wheel stays: it was not taken
        h.shot("k-06-passed")
    }

    @Test
    fun whatOneWantsToBeRemindedOfIsNotSaidToTheNext() {
        val d = throughTheDoor()
        val people = house { h.phone.boot() }.profiles
        val c = h.channels[0]
        val start = now + 3600
        house { h.phone.remind("${c.key}@$start", ReminderRequest(c.key, start, "Night Ferry", 5)) }
        fun kept() = tv.files.reminders.read()?.list.orEmpty().map { it.title }
        Hands.until("the box has it") { kept() == listOf("Night Ferry") }
        d.refuse = Regex("GET /api/reminders.*") // the house's list for whoever comes now does not
        try {
            runBlocking(Dispatchers.Main) { assertTrue(h.hub.choose(people.first { it.name == "Ada" }.id, "1357") == null) }
            Hands.until("the box has dropped it") { kept().isEmpty() }
        } finally {
            d.refuse = null
            runBlocking(Dispatchers.Main) { h.hub.choose(people.first { it.name == "Sam" }.id) }
        }
        Hands.until("and it is there again for whoever set it") { kept() == listOf("Night Ferry") }
    }

    @Test
    fun nothingIsSaidToBeSavedBeforeTheHouseSaysYes() {
        val d = throughTheDoor()
        val film = house { h.phone.browse("films", mapOf("sort" to "rating")) }.cards[1]
        house { h.phone.watchlist(film.key, false) }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.focusOn("Play")
        Hands.sees("Watchlist")
        d.refuse = Regex("PUT /api/watchlist/.*")
        h.goTo("Watchlist", KEYCODE_DPAD_RIGHT, 6)
        h.ok()
        Thread.sleep(300)
        assertFalse("said before the house answered: ${Hands.words}", "Added " in Hands.words)
        Hands.sees("The door says no")
        assertFalse("and never afterwards: ${Hands.words}", "Added " in Hands.words)
        h.shot("k-07-refused")

        // A reminder that is refused: the form stays with what was chosen, and nothing claims that it is set.
        d.refuse = Regex("PUT /api/reminders/.*")
        Hands.onMain { tv.only(Page.Home); tv.keeping.remindAt(h.channels[0]) }
        Hands.sees("Set a custom reminder")
        // Tomorrow, so that whatever hour the wheel stands on is still to come.
        h.goTo("Day", KEYCODE_DPAD_UP, 6)
        h.ok()
        h.goTo("Tomorrow")
        h.ok()
        h.goTo("Set reminder")
        h.ok()
        Thread.sleep(300)
        assertFalse("said before the house answered: ${Hands.words}", "You'll be reminded" in Hands.words)
        Hands.sees("The door says no")
        Hands.sees("Set a custom reminder")
        assertFalse("${Hands.words}", "You'll be reminded" in Hands.words)
        h.shot("k-08-reminder-refused")
        assertEquals(0, house { h.phone.reminders() }.size)
    }

    @Test
    fun choosingSeveralLeavesProtectedRecordingsAloneAndBackEndsIt() {
        val a = h.channels[0]
        house { h.phone.favorite(a.key, true) }
        val r = house { h.phone.record(RecordRequest(a.key, 0, now + 900, "The Kept One", fromReel = true)) }
        Hands.eventually("it has a picture", 60_000) { house { h.phone.recordings() }.first { it.id == r.id }.since > 0 }
        Thread.sleep(5000)
        house { h.phone.stopRecording(r.id) }
        house { h.phone.keepRecording(r.id, true) }
        try {
            Hands.onMain { tv.open(Page.MyList) }
            Hands.sees("Protected recordings")
            h.goTo("History", KEYCODE_DPAD_UP, 6)
            h.goTo("Select multiple", KEYCODE_DPAD_RIGHT, 4)
            h.ok()
            Hands.sees("Nothing selected")
            h.goTo("Nothing selected", KEYCODE_DPAD_UP, 4)
            h.goTo("Select all", KEYCODE_DPAD_RIGHT, 3)
            h.ok()
            Hands.sees("Remove 1") // the channel, and not the recording that stays whatever is pressed here
            h.shot("k-15-several")
            h.back()
            Hands.until("Back ends the choosing, and only that") { "Select all" !in Hands.words }
            assertEquals(Page.MyList, tv.pages.top)
        } finally {
            house { h.phone.removeRecording(r.id) }
            house { h.phone.favorite(a.key, false) }
        }
    }

    /** "Not for me" is told to the house when its Undo has passed. Somebody else is on the TV by then. */
    @Test
    fun whatWasTakenAwayIsToldInTheNameOfWhoTookIt() {
        val film = house { h.phone.browse("films", mapOf("sort" to "rating")) }.cards[0]
        val hub = tv.hub.value!!
        val ada = house { h.phone.boot() }.profiles.first { it.name == "Ada" }
        val sam = house { h.phone.boot() }.profiles.first { it.name == "Sam" }
        fun Taste.says() = less.any { it.key == film.key }
        house { h.phone.judge(film.key, null) }
        try {
            // In one go: its six seconds must not pass before the switch.
            val left = runBlocking {
                withContext(Dispatchers.Main) {
                    Acts(tv, hub).judge(film, Marked.LESS)
                    val offered = tv.notices.now?.action
                    hub.choose(ada.id, "1357")
                    offered to tv.notices.now?.action
                }
            }
            assertEquals("it could be taken back, and nobody else can do that", Notices.UNDO to null, left)
            Hands.until("Ada") { hub.boot.value?.profile?.id == ada.id }
            assertTrue("Sam said it", house { h.phone.taste() }.says())
            Thread.sleep(7000)
            assertFalse("and Ada did not", house { hub.client.taste() }.says())
        } finally {
            runBlocking { withContext(Dispatchers.Main) { hub.choose(sam.id) } }
            house { h.phone.judge(film.key, null) }
        }
    }

    @Test
    fun undoOfAResetLeavesWhatWasChosenSince() {
        Hands.onMain { tv.open(Page.Settings(Group.GUIDE.name)) }
        Hands.sees("Show channel numbers")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.goTo("Show channel numbers")
        h.ok()
        Hands.until("on") { tv.settings.now[All.Guide.numbers] }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Reset this setting")
        h.ok()
        Hands.until("reset") { !tv.settings.now[All.Guide.numbers] }
        h.goTo("Show video preview", KEYCODE_DPAD_UP, 20)
        h.ok()
        Hands.until("off") { !tv.settings.now[All.Guide.window] }
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Undo")
        h.ok()
        Hands.until("the reset is undone") { tv.settings.now[All.Guide.numbers] }
        assertFalse("and the later choice stays", Hands.onMain { tv.settings.now[All.Guide.window] })
        h.shot("k-09-reset-undone")
    }
}

/** A door in front of the house: every request goes through as it is, but those that match [refuse], which get a no after a moment. */
internal class Door(private val house: okhttp3.HttpUrl) : Closeable {
    @Volatile var refuse: Regex? = null
    /** How long a refusal takes, for a walk that does something else while it is on its way. */
    @Volatile var slow = 1500L
    /** What was asked, as "PUT /api/house". */
    val asked = java.util.concurrent.CopyOnWriteArrayList<String>()
    private val server = ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))
    val port get() = server.localPort
    private val open = java.util.Collections.synchronizedList(mutableListOf<Socket>())
    private val http = OkHttpClient.Builder().readTimeout(0, TimeUnit.SECONDS).followRedirects(false).build()

    init {
        thread(isDaemon = true) {
            while (!server.isClosed) {
                val s = runCatching { server.accept() }.getOrNull() ?: break
                open += s
                thread(isDaemon = true) { runCatching { s.use(::serves) } }
            }
        }
    }

    private fun InputStream.line(): String {
        val out = StringBuilder()
        while (true) {
            val c = read()
            if (c < 0 || c == '\n'.code) return out.toString().removeSuffix("\r")
            out.append(c.toChar())
        }
    }

    private fun serves(s: Socket) {
        val input = s.getInputStream().buffered()
        val (method, path) = input.line().split(' ').takeIf { it.size == 3 } ?: return
        val headers = generateSequence { input.line().takeIf { it.isNotEmpty() } }.map { it.substringBefore(':') to it.substringAfter(':').trim() }.toList()
        val length = headers.firstOrNull { it.first.equals("Content-Length", true) }?.second?.toInt() ?: 0
        val body = ByteArray(length)
        var got = 0
        while (got < length) got += input.read(body, got, length - got).also { check(it >= 0) }
        val out = s.getOutputStream()
        asked += "$method $path"
        if (refuse?.matches("$method $path") == true) {
            Thread.sleep(slow)
            val no = """{"error":{"code":"demo","message":"The door says no"}}""".toByteArray()
            out.write("HTTP/1.1 409 Conflict\r\nContent-Type: application/json\r\nContent-Length: ${no.size}\r\nConnection: close\r\n\r\n".toByteArray() + no)
            return
        }
        val request = Request.Builder().url(house.toString().removeSuffix("/") + path)
        for ((name, value) in headers) if (!name.equals("Connection", true) && !name.equals("Accept-Encoding", true) && !name.equals("Content-Length", true)) request.header(name, value)
        request.method(method, if (method == "GET" || method == "HEAD") null else body.toRequestBody(null))
        http.newCall(request.build()).execute().use { r ->
            out.write("HTTP/1.1 ${r.code} ${r.message.ifEmpty { "OK" }}\r\n".toByteArray())
            for ((name, value) in r.headers) if (!name.equals("Transfer-Encoding", true) && !name.equals("Content-Length", true) && !name.equals("Connection", true)) out.write("$name: $value\r\n".toByteArray())
            out.write("Connection: close\r\n\r\n".toByteArray())
            if (r.code == 204 || r.code == 304) return@use
            val from = r.body.byteStream()
            val chunk = ByteArray(8192)
            while (true) {
                val n = from.read(chunk)
                if (n < 0) break
                out.write(chunk, 0, n)
                out.flush()
            }
        }
    }

    override fun close() {
        server.close()
        synchronized(open) { open.forEach { runCatching { it.close() } } }
    }
}
