package tallylamp.tv

import android.view.KeyEvent.KEYCODE_1
import android.view.KeyEvent.KEYCODE_3
import android.view.KeyEvent.KEYCODE_5
import android.view.KeyEvent.KEYCODE_7
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Doorkeeper
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.RecordWrite
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.ChannelEdit
import tallylamp.core.wire.ProfileRequest
import tallylamp.core.wire.Scope
import tallylamp.core.wire.SeriesRule
import tallylamp.tv.change.Changes
import tallylamp.tv.change.LogoSheet
import tallylamp.tv.change.NewGroupSheet
import tallylamp.tv.change.NumberSheet
import tallylamp.tv.change.ShiftGroupSheet
import tallylamp.tv.guide.GuidesSheet
import tallylamp.tv.guide.ListingsSheet
import tallylamp.tv.guide.OnPage
import tallylamp.tv.guide.SortSheet
import tallylamp.tv.recordings.ChannelPicker
import tallylamp.tv.recordings.GoesAfter
import tallylamp.tv.recordings.RecordingMenu
import tallylamp.tv.settings.HIDDEN
import tallylamp.tv.settings.LOCKED_THINGS

/**
 * What a form writes, what it keeps of what was typed into it, and what stands where a read failed, with the keys of a remote against the real house (app/evening.sh tallylamp.tv.FormsOnTvTest). The TV is let in
 * through a door ([Door]), which writes down what the TV asks and can refuse a route.
 */
class FormsOnTvTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val house = InstrumentationRegistry.getArguments().getString("house")!!
    private val door = Door(house.toHttpUrl())
    private val doorAt = "http://127.0.0.1:${door.port}/"
    private val now get() = System.currentTimeMillis() / 1000

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun <T> phone(ask: suspend () -> Answer<T>): T = runBlocking { when (val a = ask()) { is Good -> a.value; is Failed -> error("${a.code}: ${a.say}") } }

    /** The phone of these tests is a shared one: what a PIN stands before, it types Ada's. */
    private fun <T> withPin(ask: suspend () -> Answer<T>): T {
        h.phone.door = Doorkeeper { no -> runBlocking { h.phone.unlock("1357", if (no.key.isEmpty()) "settings" else "channels", no.key) } is Good }
        try {
            return phone(ask)
        } finally {
            h.phone.door = null
            runBlocking { h.phone.lockAgain() }
        }
    }

    /** As [who], on a TV that knows the house by [address]: nothing of what it read elsewhere is with it. */
    private fun letIn(address: String, who: String = "Sam") {
        runBlocking(Dispatchers.Main) {
            val hub = tv.belongsTo(address.toHttpUrl())
            var no: Failed? = null
            // The pairing page can be up meanwhile and ask for a code of its own, which takes the place of the sign-in just made: then both are made again.
            for (n in 0 until 5) {
                hub.came(((if (tv.files.signedIn && no == null) hub.client.boot() else hub.client.signIn("evening-lamp", "Living room TV", "tv")) as Good).value)
                no = hub.choose(hub.boot.value!!.profiles.first { it.name == who }.id, "")
                if (no == null) break
                delay(500)
            }
            assertNull(no)
        }
        Thread.sleep(4000) // the app comes up on the house anew, and what knew the other address is gone after three seconds
    }

    @Before
    fun begin() {
        h.open()
        Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings() } }
        for (s in phone { h.phone.series() }) phone { h.phone.endSeries(s.id) }
        for (r in phone { h.phone.recordings() }) phone { h.phone.removeRecording(r.id) }
        for (r in phone { h.phone.reminders() }) phone { h.phone.forgetReminder(r.key) }
        phone { h.phone.library() }.let { l -> l.watchlist.forEach { phone { h.phone.watchlist(it.key, false) } } }
    }

    @After
    fun over() {
        door.refuse = null
        Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings() }; tv.only(Page.Home) }
        letIn(house)
        door.close()
    }

    private fun comesIn(refuse: String = "") {
        refuses(refuse)
        letIn(doorAt)
        Hands.onMain { h.hub.tuner.stop(); tv.only(Page.Home) }
        Hands.until("the list the arrows go through", 90_000) { h.hub.lineup.value != null }
    }

    /** The door says no to what [what] matches, at once; "" lets everything through. */
    private fun refuses(what: String) {
        door.slow = 0
        door.refuse = what.takeIf { it.isNotEmpty() }?.let { Regex("($it)(\\?.*)?") }
    }

    private val channel get() = h.channels[0]
    private val at get() = Hands.onMain { OnPage(tv, h.hub) }
    private val row get() = tallylamp.core.guide.ChannelRow(channel.key, channel.title, channel.number, channel.logo, channel.plate, channel.hue)

    private fun written(since: Int) = door.asked.drop(since).filter { !it.startsWith("GET ") && !it.contains("/api/play") && !it.contains("/api/series/try") }

    private val wrote = mutableListOf<String>()

    /** Opens, presses OK where the ring is (or on [on]), and notes what the house was told. */
    private fun writesNothing(what: String, on: String = "", opens: () -> Unit) {
        Hands.onMain { tv.sheets.clear() }
        Hands.onMain(opens)
        Hands.until("$what is open") { tv.sheets.any }
        Thread.sleep(1500) // what it reads is here
        if (on.isNotEmpty()) h.goTo(on)
        val since = door.asked.size
        h.ok()
        Thread.sleep(2000)
        written(since).forEach { wrote += "$what: $it" }
    }

    private fun recorded() = phone { h.phone.record(RecordWrite(channel.key, (now / 3600 + 5) * 3600, (now / 3600 + 6) * 3600, "Kept Hour", padStart = 2, padStop = 5)) }

    @Test
    fun whatIsLeftAsItWasIsNotWritten() {
        comesIn()
        val r = recorded()
        val rule = phone { h.phone.addSeries(SeriesRule(channel.key, "Porch Light", at = "18:00", minutes = 30, nights = listOf(3))) }
        val show = phone { h.phone.addSeries(SeriesRule(channel.key, "Quiz Night")) }
        Hands.onMain { h.hub.did("recordings") }
        val words = tv.keeping.says
        writesNothing("a recording's form", "Save") { tv.keeping.ownTime(OwnTime.of(r, words)) }
        writesNothing("a rule by the clock", "Save") { tv.keeping.ownTime(OwnTime.of(rule, now, words, tv.keeping.home)) }
        writesNothing("a series rule", "Save") { tv.keeping.show(show) }
        writesNothing("auto-delete") { tv.sheets.show("goes") { GoesAfter(r) } }
        val a = at
        writesNothing("the logo") { a.sheet("logo") { LogoSheet(a, row) } }
        writesNothing("a group's listing times") { a.sheet("shift") { ShiftGroupSheet(a, Scope("all", "All channels", "group", 10)) } }
        writesNothing("the order of a list") { a.sheet("sort") { SortSheet(a, Scope("all", "All channels", "group", 10)) } }
        // A household default, chosen again.
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Settings(Group.RECORDINGS.name)) }
        Hands.sees("Start early")
        Hands.press(android.view.KeyEvent.KEYCODE_DPAD_RIGHT)
        h.goTo("Start early")
        h.ok()
        Hands.until("the choices") { tv.sheets.any }
        Thread.sleep(500)
        var since = door.asked.size
        h.ok()
        Thread.sleep(2000)
        written(since).forEach { wrote += "a household default: $it" }
        // A profile's color, chosen again.
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Settings(Group.PEOPLE.name)) }
        Hands.sees("Switch profile")
        Hands.press(android.view.KeyEvent.KEYCODE_DPAD_RIGHT)
        h.goTo("Sam")
        h.ok()
        Hands.sees("Color")
        h.goTo("Color")
        h.ok()
        Hands.sees("Sam's color")
        Thread.sleep(500)
        since = door.asked.size
        h.ok()
        Thread.sleep(2000)
        written(since).forEach { wrote += "a profile's color: $it" }
        assertEquals("what was left as it was", emptyList<String>(), wrote)
    }

    /** The form is opened, somebody changes something on a phone, and then one thing is changed here: theirs stays. */
    @Test
    fun whatAnotherDeviceSetStaysWhenOneThingIsChangedHere() {
        comesIn()
        val r = recorded()
        Hands.onMain { tv.only(Page.Recordings) }
        Hands.sees("Kept Hour")
        Hands.onMain { tv.keeping.ownTime(OwnTime.of(r, tv.keeping.says)) }
        Hands.sees("Change times")
        phone { h.phone.saveRecording(r.id, RecordWrite(r.channel, 0, 0, "Kept Hour", padStop = 15, must = true)) }
        longer()
        Hands.eventually("an hour longer, and theirs") { phone { h.phone.recordings() }.single().let { it.stop == r.stop + 3600 && it.padStop == 15 && it.must } }

        val rule = phone { h.phone.addSeries(SeriesRule(channel.key, "Porch Light", at = "18:00", minutes = 30, nights = listOf(3), keep = "last", keepN = 3)) }
        Hands.onMain { tv.sheets.clear(); tv.keeping.ownTime(OwnTime.of(rule, now, tv.keeping.says, tv.keeping.home)) }
        Hands.sees("Edit recording rule")
        phone { h.phone.saveSeries(rule.id, rule.rule.copy(padStop = 15)) }
        longer()
        Hands.eventually("an hour longer, its episodes kept as they were, and theirs") {
            phone { h.phone.series() }.single().rule.let { it.minutes == 90 && it.keep == "last" && it.keepN == 3 && it.padStop == 15 }
        }
    }

    /** One hour more on the wheel of the duration, and Save. */
    private fun longer() {
        h.goTo("Duration")
        h.ok()
        Hands.sees("Up and Down change the value")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_CENTER)
        h.goTo("Save")
        h.ok()
        Hands.until("saved") { !tv.sheets.any }
    }

    @Test
    fun whatWasTypedIsThereAfterALongTimeAwayAndInANewWindow() {
        comesIn()
        // Never restored by itself: every return is a long absence, as after a screen saver of an hour.
        Hands.onMain { tv.settings.change { it.with(All.ThisTv.asLeft, 0) }; tv.only(Page.MyList) }
        Hands.sees("Watchlist")
        val a = at
        Hands.onMain { a.sheet("new-group") { NewGroupSheet(a, emptyList()) } }
        Hands.sees("New group")
        Thread.sleep(1000) // the keyboard
        InstrumentationRegistry.getInstrumentation().sendStringSync("Porch")
        Hands.sees("Porch")
        h.home()
        Thread.sleep(1500)
        h.open()
        Thread.sleep(1500)
        assertEquals(Page.MyList, Hands.onMain { tv.pages.top })
        Hands.sees("Porch")
        val window = Hands.onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).filterIsInstance<MainActivity>().single() }
        Hands.onMain { window.recreate() }
        Hands.until("another window") { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).any { it is MainActivity && it !== window } }
        Hands.sees("Porch")
    }

    private fun says(what: String, never: String = "", shot: String) {
        Hands.sees(what, 30_000)
        Thread.sleep(600)
        h.shot("forms-$shot")
        if (never.isNotEmpty()) assertTrue("$shot says \"$never\": ${Hands.words}", never !in Hands.words)
    }

    @Test
    fun remindersThatCouldNotBeReadAreNotNone() {
        comesIn("GET /api/reminders")
        Hands.onMain { tv.only(Page.MyList) }
        says("Reminders didn't load", "Your watchlist is empty", "reminders")
        refuses("")
        h.goTo("Try again")
        h.ok()
        says("Your watchlist is empty", "Reminders didn't load", "reminders-back")
    }

    @Test
    fun teamsThatCouldNotBeReadAreNotNone() {
        comesIn("GET /api/library")
        Hands.onMain { tv.only(Page.Events) }
        Hands.sees("Teams")
        // Above the games: up to the row of tabs, and along it.
        Hands.press(KEYCODE_DPAD_UP)
        h.goTo("Teams", android.view.KeyEvent.KEYCODE_DPAD_RIGHT, 8)
        h.ok()
        says("Try again", "to follow one of its teams", "teams")
    }

    @Test
    fun rulesThatCouldNotBeReadLeaveNothingUnsaid() {
        comesIn("GET /api/series")
        Hands.onMain { tv.only(Page.Recordings) }
        says("Series didn't load", "No recordings", "series")
    }

    @Test
    fun aGuideSourceThatCouldNotBeReadOffersNoChoiceAgainstIt() {
        comesIn()
        val a = at
        refuses("GET /api/channels/[^?]*")
        Hands.onMain { a.sheet("listings") { ListingsSheet(a, row) } }
        says("Try again", "Match automatically", "listings")
    }

    @Test
    fun whoHasANumberCouldNotBeReadAndIsSaidSo() {
        comesIn()
        val a = at
        Hands.onMain { a.sheet("number") { NumberSheet(a, row) } }
        Hands.sees("Type it with the remote")
        refuses("GET /api/tune")
        Hands.press(android.view.KeyEvent.KEYCODE_7)
        says("The door says no", "", "number")
        says("Try again", "", "number-again")
    }

    @Test
    fun theHouseholdSaysThatItIsStillBeingRead() {
        comesIn()
        // Long enough to be looked at before the door says its no.
        refuses("GET /api/guides|GET /api/screens")
        door.slow = 20_000
        Hands.onMain { tv.only(Page.Settings(Group.HOUSE.name)) }
        says("Loading program guides", "", "household-loading")
    }

    /** Unread is not unchanged: Undo does not write where it cannot see what another device has done meanwhile. */
    @Test
    fun anUndoThatCannotSeeHowTheThingStandsWritesNothing() {
        comesIn()
        val a = at
        phone { h.phone.changeChannel(channel.key, ChannelChange(shift = 0)) }
        try {
            Hands.onMain { Changes(a).shift(row, ChannelEdit(), 30) }
            Hands.sees("Listings for")
            Thread.sleep(1000) // it has been looked at as the change left it
            Hands.press(KEYCODE_DPAD_DOWN)
            Hands.focusOn("Undo")
            refuses("GET /api/channels/[^?]*")
            phone { h.phone.changeChannel(channel.key, ChannelChange(shift = 60)) }
            h.ok()
            says("so nothing was undone", shot = "undo-unread")
            Thread.sleep(2000)
            assertEquals("theirs stands", 60, phone { h.phone.channel(channel.key) }.edit?.shift)
        } finally {
            phone { h.phone.changeChannel(channel.key, ChannelChange(shift = 0)) }
        }
    }

    @Test
    fun aGuideIsNotRemovedWhereWhoFollowsItCannotBeRead() {
        comesIn()
        // An address is typed on a phone, so the app has no way to add one. The pretend provider has one beside its own.
        val body = """{"address":"http://127.0.0.1:${house.toHttpUrl().port + 1}/another/guide.xml","name":"Meridian"}""".toRequestBody("application/json".toMediaType())
        h.phone.http.newCall(Request.Builder().url("${house.removeSuffix("/")}/api/guides").header("Origin", house.removeSuffix("/")).post(body).build()).execute().use { check(it.isSuccessful) { "${it.code}" } }
        try {
            Hands.eventually("it is read", 90_000) { phone { h.phone.guides() }.sources.singleOrNull()?.let { !it.busy && it.fetched > 0 } == true }
            val a = at
            Hands.onMain { a.sheet("guides") { GuidesSheet(a) } }
            Hands.sees("Meridian")
            Thread.sleep(1000)
            h.goTo("Meridian")
            Hands.hold(KEYCODE_DPAD_CENTER)
            h.goTo("Remove it")
            h.ok()
            Hands.sees("Remove Meridian?")
            refuses("GET /api/guides")
            Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
            says("The door says no", shot = "guide-kept")
            Thread.sleep(2000)
            assertEquals("the guide stands", 1, phone { h.phone.guides() }.sources.size)
        } finally {
            for (g in phone { h.phone.guides() }.sources) phone { h.phone.removeGuide(g.id) }
        }
    }

    /** The dial of a group shows one channel's shift: OK gives that to all of them. */
    @Test
    fun theListingTimesThatAGroupsDialShowsAreGivenToAllOfIt() {
        comesIn()
        val (one, two) = h.channels
        phone { h.phone.changeChannel(one.key, ChannelChange(shift = 60)) }
        phone { h.phone.changeChannel(two.key, ChannelChange(shift = 0)) }
        val g = phone { h.phone.addGroup("Porch shift", listOf(one.key, two.key)) }
        try {
            val a = at
            Hands.onMain { a.sheet("shift") { ShiftGroupSheet(a, Scope(g.id, g.name, "house", 2)) } }
            Hands.sees("1 hour later")
            Thread.sleep(500)
            h.ok()
            Hands.eventually("the second one too") { phone { h.phone.channel(two.key) }.edit?.shift == 60 }
        } finally {
            phone { h.phone.removeGroup(g.id) }
            for (c in listOf(one, two)) phone { h.phone.changeChannel(c.key, ChannelChange(shift = 0)) }
        }
    }

    /** What is on, recorded as a series: its rule and the booking of the episode that runs. */
    private fun episode(): Pair<Long, Long> {
        val (channel, title) = phone { h.phone.guide("mine", limit = 20, hours = 2.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.firstOrNull { it.s <= now && it.e > now + 600 }?.let { g.channels[i].key to it.t } } }
        val series = phone { h.phone.addSeries(SeriesRule(channel, title, every = true)) }.id
        Hands.eventually("what is on is being recorded", 60_000) { phone { h.phone.recordings() }.any { it.series == series && it.state == "recording" && it.since > 0 } }
        return series to phone { h.phone.recordings() }.first { it.series == series }.id
    }

    @Test
    fun aSeriesThatCouldNotBeReadOffersNoStopThatWouldDoNothing() {
        val (_, id) = episode()
        comesIn("GET /api/series")
        Hands.onMain { h.hub.did("recordings") }
        Hands.until("this TV knows of it") { tv.keeping.all?.any { it.id == id } == true }
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(tv.keeping.all!!.first { it.id == id }, null) } }
        says("The series rule didn't load", "Stop recording this series", "series-rule")
        refuses("")
        h.goTo("Try again")
        h.ok()
        says("Stop recording this series", "didn't load", "series-rule-back")
    }

    @Test
    fun anOlderMenuDoesNotDeleteWhatAPhoneHasSetAgain() {
        comesIn()
        val r = recorded()
        fun mine() = tv.keeping.all?.firstOrNull { it.id == r.id }
        fun sets(must: Boolean) = phone { h.phone.saveRecording(r.id, RecordWrite(r.channel, 0, 0, "Kept Hour", must = must)) }
        Hands.onMain { h.hub.did("recordings") }
        Hands.until("this TV knows of it") { mine() != null }
        // This TV's own change, which a phone takes back.
        runBlocking { h.hub.client.saveRecording(r.id, RecordWrite(r.channel, 0, 0, "Kept Hour", must = true)) }
        sets(false)
        Hands.onMain { h.hub.did("recordings") }
        Hands.until("this TV has read that", 30_000) { mine()?.let { !it.must && it.stamp == r.stamp } == true }
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(mine()!!, null) } }
        h.goTo("Cancel recording")
        // What the phone does next does not reach this menu before the press.
        refuses("GET /api/recordings")
        sets(true)
        h.ok()
        Hands.sees("was changed meanwhile", 30_000)
        assertEquals("the booking stands", listOf(r.id), phone { h.phone.recordings() }.map { it.id })
    }

    /** What was turned on an open list and is set again elsewhere says so without a press: [turned] is what the line says after OK, [back] after the other device. */
    private fun setAgain(group: Group, line: String, turned: String, back: String, set: suspend () -> Answer<*>) {
        withPin { set() }
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.only(Page.Settings(group.name)) }
        Hands.sees(line)
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.goTo(line)
        h.ok()
        Hands.sees(channel.title)
        h.goTo(channel.title)
        h.ok()
        Thread.sleep(1500)
        if (Hands.onMain { tv.locks.asks != null }) Hands.press(KEYCODE_1, KEYCODE_3, KEYCODE_5, KEYCODE_7, KEYCODE_DPAD_CENTER)
        Hands.until("turned") { turned in Hands.focused }
        Thread.sleep(2000) // it is answered, and read anew
        withPin { set() }
        Hands.until("$back again, and not \"${Hands.focused}\"", 30_000) { Regex("(^| )$back( |$)").containsMatchIn(Hands.focused) }
        h.shot("forms-set-again-$back")
    }

    @Test
    fun whatIsHiddenAgainElsewhereSaysSoOnItsOpenList() {
        comesIn()
        try {
            setAgain(Group.CHANNELS, HIDDEN, "Shown", "Hidden") { h.phone.hidden(channel.key, true) }
        } finally {
            withPin { h.phone.hidden(channel.key, false) }
        }
    }

    @Test
    fun whatIsLockedAgainElsewhereSaysSoOnItsOpenList() {
        comesIn()
        try {
            setAgain(Group.PEOPLE, LOCKED_THINGS, "Unlocked", "Locked") { h.phone.changeChannel(channel.key, ChannelChange(locked = true)) }
        } finally {
            withPin { h.phone.changeChannel(channel.key, ChannelChange(locked = false)) }
        }
    }

    @Test
    fun nothingIsSaidOfTheLocksWhileTheyAreAskedForAgain() {
        comesIn()
        withPin { h.phone.changeChannel(channel.key, ChannelChange(locked = true)) }
        try {
            refuses("GET /api/groups|GET /api/channels/edits")
            Hands.onMain { tv.only(Page.Settings(Group.PEOPLE.name)) }
            Hands.sees(LOCKED_THINGS)
            Hands.press(KEYCODE_DPAD_RIGHT)
            h.goTo(LOCKED_THINGS)
            h.ok()
            says("The door says no", "Nothing is locked", "locks-unread")
            door.slow = 8000
            h.goTo("Try again")
            h.ok()
            Thread.sleep(2000)
            assertTrue(Hands.words, "Nothing is locked" !in Hands.words)
        } finally {
            refuses("")
            withPin { h.phone.changeChannel(channel.key, ChannelChange(locked = false)) }
        }
    }

    @Test
    fun thePreviewOfAnotherChoiceGoesAtOnce() {
        comesIn()
        Hands.onMain { tv.keeping.show(rule = SeriesRule(channel.key, "Quiz Night")) }
        Hands.sees("keeps all episodes")
        refuses("POST /api/series/try")
        door.slow = 15_000
        h.goTo("Keep episodes")
        h.ok()
        Hands.sees("Latest 3")
        h.goTo("Latest 3")
        h.ok()
        Thread.sleep(1500)
        h.shot("forms-preview-anew")
        assertTrue(Hands.words, "keeps all episodes" !in Hands.words)
    }

    /** With no groups from before, the column says why it has none, and OK asks again. */
    @Test
    fun aColumnOfGroupsThatNeverCameSaysWhy() {
        withPin { h.phone.addPerson(ProfileRequest("Nia", "adult")) } // nobody this TV has read anything for
        refuses("GET /api/scopes")
        letIn(doorAt, "Nia")
        Hands.onMain { h.hub.tuner.stop(); tv.only(Page.Guide) }
        Thread.sleep(4000)
        Hands.press(KEYCODE_DPAD_LEFT)
        says("The door says no", shot = "groups-unread")
        says("Try again", shot = "groups-unread")
        refuses("")
        h.ok()
        Hands.sees("Favorites", 30_000)
        assertTrue(Hands.words, "The door says no" !in Hands.words)
    }

    /** Words are typed with a remote into the line of [hint] on the sheet that [opens]: a long time away does not lose them. */
    private fun typedStays(hint: String, opens: () -> Unit) {
        comesIn()
        Hands.onMain { tv.settings.change { it.with(All.ThisTv.asLeft, 0) }; tv.only(Page.MyList) }
        Hands.sees("Watchlist")
        Hands.onMain(opens)
        Hands.until("open") { tv.sheets.any }
        Thread.sleep(1000)
        h.goTo(hint, KEYCODE_DPAD_UP)
        h.ok()
        Thread.sleep(1000) // the keyboard
        InstrumentationRegistry.getInstrumentation().sendStringSync("Porch")
        Hands.sees("Porch")
        h.home()
        Thread.sleep(1500)
        h.open()
        Thread.sleep(1500)
        assertTrue("$hint: the sheet is gone", Hands.onMain { tv.sheets.any })
        Hands.sees("Porch")
    }

    @Test
    fun aShowTitleTypedIsThereAfterALongTimeAway() = typedStays("Show title") { tv.keeping.show() }

    @Test
    fun aSearchForAChannelTypedIsThereAfterALongTimeAway() = typedStays("Search channels") { tv.sheets.show("channel") { ChannelPicker("") {} } }

    /** What stands on a list may be old where it could not be read anew, and then the list says so. */
    @Test
    fun aListThatCouldNotBeReadAnewSaysSo() {
        comesIn()
        for ((group, line, route, what) in listOf(
            listOf(Group.CHANNELS.name, HIDDEN, "GET /api/hidden", "hidden"),
            listOf(Group.PEOPLE.name, LOCKED_THINGS, "GET /api/groups", "all"),
        )) {
            refuses("")
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.only(Page.Settings(group)) }
            Hands.sees(line)
            Hands.press(android.view.KeyEvent.KEYCODE_DPAD_RIGHT)
            h.goTo(line)
            h.ok()
            Hands.sees(if (what == "hidden") "Press OK to show one again" else "OK removes the lock")
            Thread.sleep(1500)
            assertTrue(Hands.words, "Try again" !in Hands.words)
            refuses(route)
            Hands.onMain { h.hub.did(what) }
            says("The door says no", shot = "read-anew-$what")
            says("Try again", shot = "read-anew-$what")
        }
    }
}
