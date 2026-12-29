package tallylamp.tv.locks

import android.view.KeyEvent.KEYCODE_0
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import android.view.KeyEvent.KEYCODE_GUIDE
import android.view.KeyEvent.KEYCODE_HOME
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.GroupChange
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.ProfileRequest
import tallylamp.core.wire.RecordRequest
import tallylamp.tv.Hands
import tallylamp.tv.guide.Evening
import tallylamp.tv.guide.On

/** Locks with the keys of a remote: putting them on, what they hide, the one pad that opens them, and a TV that asks before it opens (app/evening.sh tallylamp.tv.locks.LocksOnTvTest). */
class LocksOnTvTest {
    @get:Rule val sees = Hands.WhenItFails()
    private val e = Evening()
    private val tv get() = e.tv
    private val desk get() = checkNotNull(e.desk) { "no guide on the screen" }
    private fun press(vararg codes: Int) = e.press(*codes)
    private fun until(what: String, ms: Long = 20_000, ok: () -> Boolean) = e.until(what, ms, ok)
    private fun row(at: Int) = Hands.onMain { desk.grid.listings.channel(at)!! }
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }
    private fun types(pin: String) {
        for (d in pin) press(KEYCODE_0 + (d - '0'))
        press(KEYCODE_DPAD_CENTER)
    }

    private fun pin(name: String, pin: String) = phone { boot() }.profiles.first { it.name == name }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, pin, p.sees)) } }
    private fun rules(minutes: Int = 0, start: Boolean = false, settings: Boolean = false) = Hands.onMain { e.hub.boot.value!!.screen!!.id }.let { id -> phone { saveLocks(id, LockRules(minutes, start, settings)) } }

    /** Nothing is locked, Sam has the PIN 2468, and the TV asks each time. */
    @Before
    fun clean() {
        e.begin()
        open()
        pin("Sam", "2468")
        rules()
        until("the TV knows") { e.hub.boot.value?.locks?.let { it.pin && !it.any && !it.settings && !it.start } == true }
        Hands.onMain { e.hub.zapThrough("mine") } // and not through the group the last test has picked from
        until("the list the arrows go through") { e.hub.lineup.value?.scope == "mine" }
    }

    private fun open() {
        // The phone is a shared one, and has to be let past its own locks.
        e.phone.door = tallylamp.core.house.Doorkeeper { no -> listOf("1357", "2468").any { runBlocking { e.phone.unlock(it, if (no.key.isEmpty()) "settings" else "channels", no.key) } is tallylamp.core.house.Good } }
        for (c in phone { past { changedChannels() } }) phone { restoreChannel(c.card.key) }
        for (g in phone { past { groups() } }.groups) if (g.locked) phone { saveGroup(g.id, GroupChange(locked = false)) }
    }

    @After
    fun over() {
        rules()
        open()
        pin("Ada", "1357")
        pin("Sam", "") // the next test lets a phone in as him
        Hands.onMain { tv.settings.change { Settings() }; tv.sheets.clear() }
    }

    private fun lock(key: String) = phone { changeChannel(key, ChannelChange(locked = true)) }
    private fun shut(key: String) = until("the guide has the lock") { desk.grid.listings.let { l -> l.indexOfKey(key, 0).let { it >= 0 && l.channel(it)!!.shut } } }

    /** Channels that behave, as the arrows go through them. */
    private val list: List<Card> by lazy {
        until("the list the arrows go through") { e.hub.lineup.value != null }
        val l = Hands.onMain { e.hub.lineup.value!! }
        generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).toList()
    }

    /** Three beside each other. */
    private val three: List<Card> by lazy { list.windowed(3).first { w -> w.none { c -> listOf("orbit", "silverline", "racing", "square", "copper", "nightly").any { it in c.key } } } }

    @Test
    fun a_withoutAPinTheFirstLockAsksForOne() {
        pin("Ada", "")
        pin("Sam", "")
        until("nobody has one") { e.hub.boot.value?.locks?.pin == false }
        e.guide()
        val c = row(0)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Lock")
        Hands.picture("lock-01-menu")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees(tallylamp.tv.settings.NEEDS_PIN)
        Hands.picture("lock-02-no-pin-yet")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees(tallylamp.tv.settings.newPinSays("Sam"))
        types("2468")
        Hands.sees(tallylamp.tv.settings.AGAIN)
        types("2468")
        Hands.sees("${c.name} is locked")
        shut(c.key)
        // And by the first press down it is taken back, which asks for that PIN, because it opens a lock. The picture after it: Undo does not wait for a slow one.
        press(KEYCODE_DPAD_DOWN)
        until("on Undo") { desk.on == On.NOTICE }
        Hands.picture("lock-03-locked-in-the-guide")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("This needs a PIN")
        types("2468")
        until("open again") { !row(0).shut }
        pin("Ada", "1357")
    }

    @Test
    fun b_onePinLeadsToThePicture() {
        e.watch(three[0])
        val c = three[1]
        lock(c.key)
        e.guide()
        shut(c.key)
        Hands.onMain { desk.goTo(c.key, null) }
        until("on it") { desk.grid.channel?.key == c.key }
        val session = e.state.session!!.id
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("${c.title} is locked")
        Hands.sees("this once")
        Hands.picture("lock-04-pad")
        assertEquals("what was on goes on under it", Phase.PLAYING, e.state.phase)
        // Back leaves everything as it was.
        press(KEYCODE_BACK)
        until("no pad") { tv.locks.asks == null && e.state.shut == null }
        assertEquals(session, e.state.session!!.id)
        assertEquals(Page.Guide, tv.pages.top)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("${c.title} is locked")
        // With the arrows alone, as on a remote without digits: four of them are enough, and what comes next is said.
        press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_CENTER, KEYCODE_DPAD_CENTER, KEYCODE_DPAD_CENTER)
        Hands.sees("Press the check mark")
        Hands.picture("lock-04-then-the-tick")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.sees("Incorrect PIN")
        Hands.focusOn("1") // and the ring is where the next one begins
        Hands.picture("lock-05-wrong")
        assertTrue("the house says how many are left: ${Hands.words}", Regex("\\d|one|two|three|four").containsMatchIn(tv.locks.wrong))
        types("2468")
        e.plays("one PIN and no second OK", c.key)
        // While it plays here it is no secret here: the guide says what is on, and not that OK asks for a PIN.
        until("its row has programs") { desk.grid.channel?.key == c.key && desk.grid.channel?.shut == false && desk.grid.here.program != null }
        Hands.picture("lock-05-it-plays")
    }

    @Test
    fun c_inPassingItIsAStopLikeAnyOther() {
        lock(three[1].key)
        until("the arrows know it") { e.hub.lineup.value?.get(three[1].key)?.lock == "shut" }
        e.watch(three[0])
        e.at(Page.Watching)
        Hands.onMain { tv.watch.gone() }
        press(KEYCODE_DPAD_UP)
        Hands.shot("lock-06-passing")
        until("the lock") { e.state.trouble?.code == "locked" }
        Hands.focusOn("Enter the PIN")
        Hands.picture("lock-07-stop")
        assertTrue("nobody is asked before they press", tv.locks.asks == null)
        assertTrue("the last one does not play on", e.state.session == null)
        press(KEYCODE_DPAD_UP)
        e.plays("the arrows go on from it", three[2].key)
        press(KEYCODE_DPAD_DOWN)
        until("back at it") { e.state.trouble?.code == "locked" }
        Hands.focusOn("Enter the PIN")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("${three[1].title} is locked")
        types("2468")
        e.plays("its picture", three[1].key)
        // A channel tuned by its number is one somebody wants: the pad comes at once, and what is on goes on until the PIN is right.
        runBlocking { e.phone.lockAgain() }
        e.watch(three[0])
        Hands.onMain { tv.watch.gone() }
        val other = list.last { it.number > 0 && it.key != three[0].key && it.key != three[1].key }
        lock(other.key)
        Hands.onMain { for (d in "${other.number}") e.hub.tuner.digit(d - '0'); e.hub.tuner.take() }
        Hands.sees("is locked")
        assertEquals(Phase.PLAYING, e.state.phase)
        press(KEYCODE_BACK)
        until("as it was") { e.state.shut == null && e.state.session?.key == three[0].key }
        // The list over the picture says it too.
        runBlocking { e.hub.client.lockAgain() }
        Hands.onMain { e.hub.stale() }
        until("the arrows know it") { e.hub.lineup.value?.get(three[1].key)?.lock == "shut" }
        press(KEYCODE_DPAD_LEFT)
        until("the list") { e.desk != null && desk.grid.channel != null }
        Hands.picture("lock-08-list")
        press(KEYCODE_BACK)
    }

    /** "Ask every time": once something else is on, nothing that this TV remembers says what was on the channel a PIN opened. */
    @Test
    fun c2_whatWasOpenedNamesNothingOnceItIsLeft() {
        val c = three[1]
        lock(c.key)
        until("the arrows know it") { e.hub.lineup.value?.get(c.key)?.lock == "shut" }
        e.watch(three[0])
        e.at(Page.Watching)
        Hands.onMain { e.hub.tuner.play(e.hub.lineup.value!![c.key]!!) }
        Hands.sees("${c.title} is locked")
        types("2468")
        e.plays("its picture", c.key)
        until("it says what is on") { e.state.card?.on != null }
        Thread.sleep(2000)
        Hands.onMain { tv.watch.gone() }
        press(KEYCODE_DPAD_UP)
        e.plays("one on", three[2].key)
        fun remembered() = (listOfNotNull(e.state.previous, e.state.last) + e.state.recents + listOfNotNull(e.hub.lineup.value?.get(c.key))).filter { it.key == c.key }
        until("nothing remembers what was on it", 3000) { remembered().isNotEmpty() && remembered().all { it.on == null } }
        press(KEYCODE_DPAD_DOWN)
        until("asked again") { e.state.trouble?.code == "locked" }
        assertEquals("the pad's page names no program", null, Hands.onMain { e.state.card?.on?.title })
        Hands.picture("lock-09-left-and-back")
    }

    @Test
    fun d_aWholeGroupAndForAWhile() {
        rules(minutes = 30)
        e.guide()
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
        while (desk.groups[desk.roll.index].id != "news") press(KEYCODE_DPAD_DOWN)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Lock this group")
        Hands.picture("lock-09-group-menu")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Locked News and everything in it")
        until("its lock in the column") { desk.groups.first { it.id == "news" }.lock == "shut" }
        press(KEYCODE_DPAD_CENTER)
        until("in it") { desk.on == On.GRID && desk.group.id == "news" && desk.grid.channel?.shut == true }
        Hands.picture("lock-10-group-in-the-guide")
        assertFalse("nothing is said about what is on: ${Hands.words}", "Report" in Hands.words || "Desk" in Hands.words)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("for 30 minutes")
        types("1357") // Ada's: any grown-up's opens it
        e.plays("the picture", row(desk.grid.cursor.channel).key)
        until("all of it is open now, and says what is on") { desk.grid.channel?.lock == "open" && desk.grid.here.program != null }
        Hands.picture("lock-11-open-for-a-while")
        // The menu of a channel that is locked with its group says where the lock is.
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Remove lock")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("is locked by a group")
        Hands.picture("lock-12-with-its-group")
        press(KEYCODE_DPAD_CENTER)
        until("open for everybody") { desk.groups.first { it.id == "news" }.lock.isEmpty() }
        // Closed again by hand, from the settings.
        lock(row(0).key)
        phone { saveGroup("news", GroupChange(locked = true)) }
        Hands.onMain { tv.open(Page.Settings(Group.PEOPLE.name)) }
        Hands.focusOn(Group.PEOPLE.label)
        press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo(tallylamp.tv.settings.LOCKED_THINGS)
        Hands.picture("lock-13-settings")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("OK removes the lock for everyone")
        Hands.focusOn("News")
        Hands.picture("lock-14-what-is-locked")
        press(KEYCODE_BACK)
        Hands.walkTo("Lock now")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Locked again")
        until("shut") { e.hub.boot.value?.locks?.open == false }
        // The pad stands in front of a list that says how things are: nothing is unlocked before the PIN is in, nor after it was not given.
        Hands.walkTo(tallylamp.tv.settings.LOCKED_THINGS)
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("News")
        press(KEYCODE_DPAD_CENTER)
        until("the pad") { tv.locks.asks != null }
        Thread.sleep(500)
        Hands.picture("lock-14b-pad-over-what-is-locked")
        assertTrue("still locked: ${Hands.words}", "Unlocked" !in Hands.words)
        press(KEYCODE_BACK)
        until("no pad") { tv.locks.asks == null }
        Hands.focusOn("News")
        assertTrue("and still: ${Hands.words}", "Unlocked" !in Hands.words && phone { groups() }.groups.first { it.id == "news" }.locked)
        press(KEYCODE_DPAD_CENTER)
        until("the pad again") { tv.locks.asks != null }
        types("1357")
        Hands.sees("Unlocked")
        until("open for everybody again") { phone { groups() }.groups.first { it.id == "news" }.locked.not() }
        press(KEYCODE_BACK)
    }

    @Test
    fun e_theSettingsAskAndCloseBehindWhoeverLeaves() {
        Hands.onMain { tv.open(Page.Settings(Group.PEOPLE.name)) }
        Hands.focusOn(Group.PEOPLE.label)
        press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo(tallylamp.tv.settings.PIN_FOR)
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Ask every time")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        Hands.picture("lock-15-how-long")
        press(KEYCODE_DPAD_CENTER)
        until("30 minutes") { e.hub.boot.value?.locks?.minutes == 30 }
        Hands.focusOn(tallylamp.tv.settings.PIN_FOR)
        Hands.walkTo(tallylamp.tv.settings.PIN_FOR_SETTINGS)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees(All.Locks.channelsOnly.label)
        Hands.picture("lock-16-settings-locked")
        press(KEYCODE_DPAD_CENTER) // off again: whoever is in here may
        until("off") { e.hub.boot.value?.locks?.settings == false }
        press(KEYCODE_DPAD_CENTER)
        until("on, and the house has it") { phone { changedChannels() }; e.hub.boot.value?.locks?.settings == true }
        Hands.walkTo(All.Locks.channelsOnly.label)
        press(KEYCODE_DPAD_CENTER)
        until("it closes behind them") { tv.settings.now[All.Locks.channelsOnly] }
        Hands.onMain { tv.only(Page.Home) }
        Thread.sleep(1500)
        Hands.onMain { tv.open(Page.Settings(Group.LOOK.name)) }
        Hands.sees("Settings are locked")
        assertFalse("nothing of them is seen", "Theme" in Hands.words)
        Hands.picture("lock-17-settings-pad")
        press(KEYCODE_BACK)
        until("Back leads out") { tv.pages.top == Page.Home }
        Hands.onMain { tv.open(Page.Settings(Group.LOOK.name)) }
        Hands.sees("Settings are locked")
        types("2468")
        Hands.sees("Theme")
        // Changing a channel from the guide is a change of the house too, and asks where the settings are closed.
        Hands.onMain { tv.only(Page.Home) }
        Thread.sleep(1500)
        e.guide()
        val c = row(0)
        assertTrue("the house has closed them", runBlocking { e.hub.client.groups() } is tallylamp.core.house.Failed)
        Hands.onMain { tallylamp.tv.change.Changes(desk).rename(c, tallylamp.core.wire.ChannelEdit(), "Morning One", tallylamp.tv.kit.Sending(desk.tv)) {} }
        Hands.sees("This needs a PIN")
        types("2468")
        until("the same change went out again") { row(0).name == "Morning One" }
    }

    /** The house keeps a PIN for ten minutes at least, so here its answer is made shorter. What it says itself comes a second after the time is over. */
    @Test
    fun e2_theTimeOfAPinRunsOutHere() {
        rules(minutes = 10, settings = true)
        until("the TV asks") { e.hub.boot.value?.locks?.settings == true }
        Hands.onMain { tv.open(Page.Settings(Group.LOOK.name)) }
        Hands.sees("Settings are locked")
        types("2468")
        Hands.sees("Theme")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)
        Hands.sees("Theme")
        val ends = System.currentTimeMillis() / 1000 + 3
        Hands.onMain { e.hub.unlocked(e.hub.boot.value!!.locks!!.copy(open = true, until = ends, door = true, doorUntil = ends), LockDesk.SETTINGS) }
        until("it is over by the clock, and nobody was asked", 3_900) { e.hub.boot.value?.locks?.let { !it.door && !it.open } == true }
        // The house still counts the PIN that it was given, and says so when it is asked: with that taken away it is over there too.
        runBlocking { e.hub.client.lockAgain() }
        Hands.onMain { e.hub.greet() }
        until("the house says the same") { e.hub.boot.value?.locks?.door == false }
        Thread.sleep(3000)
        assertTrue("not under their thumb", "Theme" in Hands.words)
        assertTrue("the TV has asked nobody", tv.locks.asks == null)
        until("nobody has pressed a key for a minute", tallylamp.tv.settings.NOBODY + 5_000) { tv.locks.asks != null }
        Hands.sees("Settings are locked")
        assertFalse("nothing of them is seen", "Theme" in Hands.words)
        Hands.picture("lock-18-settings-time-over")
        types("2468")
        Hands.sees("Theme")
        Hands.onMain { tv.only(Page.Home) }
    }

    /** With a PIN on the settings the menu cannot read the group's version, and goes by what was in it. */
    @Test
    fun e3_aGroupThatGrewUnderItsMenuStaysBehindTheSettingsPin() {
        val g = phone { addGroup("Rev night", listOf(three[0].key)) }
        fun there() = phone { past { groups() } }.groups.firstOrNull { it.id == g.id }
        fun delete() {
            Hands.walkTo("Delete this group")
            press(KEYCODE_DPAD_CENTER)
            until("asked, or done") { tv.locks.asks != null || tv.notices.now?.say?.contains("Rev night") == true }
            if (tv.locks.asks != null) types("2468")
        }
        fun opens() {
            e.hold(KEYCODE_DPAD_CENTER)
            Hands.sees("Add to favorites")
            Thread.sleep(2000) // the group is read as the menu opens
        }
        try {
            rules(settings = true)
            until("the TV asks") { e.hub.boot.value?.locks?.settings == true }
            e.guide()
            until("the TV has it") { desk.groups.any { it.id == g.id } }
            Hands.onMain { desk.choose(desk.groups.first { it.id == g.id }) }
            until("in it") { desk.group.id == g.id && desk.grid.channel?.key == three[0].key }
            opens()
            phone { saveGroup(g.id, GroupChange(keys = listOf(three[0].key, three[1].key))) }
            delete()
            Hands.sees("Rev night was changed meanwhile, so it was not deleted.")
            assertEquals(2, there()?.keys?.size)
            // As it is now it goes.
            Hands.onMain { tv.sheets.clear() }
            until("the guide again") { desk.on == On.GRID && desk.grid.channel != null }
            Thread.sleep(2000)
            opens()
            delete()
            Hands.sees("Deleted Rev night.")
        } finally {
            rules()
            if (there() != null) phone { removeGroup(g.id) }
        }
    }

    /** What "Default" comes to is behind the PIN on the settings: it is left unsaid, and no error stands there. */
    @Test
    fun e4_theFormOfARecordingShowsNoErrorForWhatIsBehindTheSettingsPin() {
        rules(settings = true)
        until("the TV asks") { e.hub.boot.value?.locks?.settings == true }
        Hands.onMain { tv.keeping.ownTime() }
        Hands.sees("Start early")
        Thread.sleep(500)
        Hands.walkTo("Start early")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Default")
        Thread.sleep(2000)
        Hands.picture("lock-19-minutes")
        assertFalse(Hands.words, "Try again" in Hands.words || "PIN" in Hands.words)
    }

    @Test
    fun f_aPinBeforeTheAppOpens() {
        e.watch(three[0])
        rules(start = true)
        until("the TV knows") { tv.known.closed }
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the app is left") { !tv.isShown }
        val at = System.currentTimeMillis() / 1000 + 5 * 60 + 45
        val told = "${three[1].key}@$at"
        fun opens() {
            tv.app.startActivity(android.content.Intent(tv.app, tallylamp.tv.MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("the app is in front") { tv.isShown }
        }
        opens()
        Thread.sleep(1500)
        assertFalse("back within a moment it is as it was", tv.pages.top.gate)
        phone { remind(told, tallylamp.core.wire.ReminderRequest(three[1].key, at, "Secret Evening", 5)) }
        until("the TV has it") { tv.keeping.isTold(told) }
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0) }
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the app is left") { !tv.isShown }
        opens()
        Hands.sees(tallylamp.tv.locks.PIN_TO_CONTINUE)
        Hands.picture("lock-18-closed")
        val words = Hands.words
        assertFalse("nothing of the house behind it: $words", three[0].title in words || "Sam" in words)
        press(KEYCODE_GUIDE, KEYCODE_DPAD_UP, KEYCODE_BACK)
        assertEquals("no key leads past it", Page.Closed, tv.pages.top)
        // The first press of Back says how to leave; it does not open anything.
        Hands.onMain { tv.watch(three[2]) }
        assertEquals("nor does a phone", Page.Closed, tv.pages.top)
        // What is due meanwhile says that something is, and not what.
        Hands.sees("Scheduled reminder", 60_000)
        Hands.picture("lock-18-closed-reminded")
        assertFalse(Hands.words, "Secret Evening" in Hands.words)
        press(KEYCODE_BACK)
        until("it is gone") { tv.reminders.card == null }
        types("1111")
        Hands.sees("Incorrect PIN")
        types("2468")
        Hands.until("in", 30_000) { !tv.pages.top.gate && e.hub.boot.value?.profile?.name == "Sam" }
        Hands.picture("lock-19-after-the-pin")
        phone { forgetReminder(told) }
    }

    @Test
    fun g_recordingsAndHistoryOfALockedChannel() {
        e.watch(three[0])
        val now = System.currentTimeMillis() / 1000
        val r = phone { record(RecordRequest(channel = three[0].key, start = now - 60, stop = now + 8, title = "Quiet Harbor", fromReel = true, padStart = 0, padStop = 0)) }
        Thread.sleep(8000)
        runBlocking { e.phone.stopRecording(r.id) } // or it is over already
        Hands.eventually("it is made", 90_000) { phone { recordings() }.firstOrNull { it.id == r.id }.let { it != null && it.state in setOf("done", "partial") && it.secs > 0 } }
        Hands.onMain { e.hub.tuner.stop() }
        lock(three[0].key)
        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("Locked")
        until("its name is gone") { tv.keeping.all?.firstOrNull { it.id == r.id }?.card?.title == "Locked" }
        Hands.picture("lock-20-recordings")
        assertFalse("nobody reads what it is", "Quiet Harbor" in Hands.words)
        Hands.onMain { tv.keeping.play(tv.keeping.all!!.first { it.id == r.id }) }
        Hands.sees("This recording is locked")
        types("2468")
        // A few seconds long: it may be over before anybody has looked, and then it has played.
        Hands.until("it plays", 60_000) { e.state.phase in setOf(Phase.PLAYING, Phase.ENDED) && e.state.session?.key == r.card.key }
        // Deleting asks at the press, and not six seconds later.
        phone { lockAgain() }
        runBlocking { e.hub.client.lockAgain() }
        Hands.onMain { tv.open(Page.Recordings); e.hub.stale() } // by itself it reads again when the time of the PIN is over
        until("locked again") { tv.keeping.all?.firstOrNull { it.id == r.id }?.card?.title == "Locked" }
        Hands.onMain { tv.keeping.remove(listOf(tv.keeping.all!!.first { it.id == r.id })) }
        Hands.sees("This recording is locked")
        types("2468")
        Hands.sees("Deleting the recording of") // said of what is about to happen: it goes when Undo has passed
        Hands.eventually("gone", 15_000) { phone { recordings() }.none { it.id == r.id } }
    }

    @Test
    fun h_fiveWrongOnesLockIt() {
        lock(three[1].key)
        e.watch(three[0])
        Hands.onMain { tv.watch(three[1]) }
        Hands.sees("${three[1].title} is locked")
        for (i in 1..5) {
            val n = tv.locks.tries
            types("111$i")
            until("answer $i") { tv.locks.tries > n && !tv.locks.busy }
            Hands.sees("0 digits") // the pad is drawn anew a frame after the answer, and a test types faster than that
        }
        types("2468")
        Thread.sleep(1500)
        assertTrue("the right one is not taken now either", tv.locks.asks != null)
        Hands.picture("lock-21-too-many")
        assertTrue("it says for how long: ${tv.locks.wrong}", Regex("minute|second|again").containsMatchIn(tv.locks.wrong))
        press(KEYCODE_BACK)
        until("Back leaves it") { tv.locks.asks == null }
    }

    /** What another device locks comes into the list, and a choice made here changes that one rule and leaves what the other device set beside it. */
    @Test
    fun i_theListOfWhatIsLockedFollowsAndAChoiceKeepsTheOtherRules() {
        val (a, b) = phone { guide("mine", limit = 3) }.channels
        lock(a.key)
        Hands.onMain { tv.open(Page.Settings(Group.PEOPLE.name)) }
        Hands.focusOn(Group.PEOPLE.label)
        press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo(tallylamp.tv.settings.LOCKED_THINGS)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees(a.name)
        lock(b.key)
        Hands.sees(b.name)
        press(KEYCODE_BACK)
        until("the sheet is closed") { !tv.sheets.any }
        Hands.walkTo(tallylamp.tv.settings.PIN_FOR)
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Ask every time")
        rules(start = true)
        until("this TV knows") { e.hub.boot.value?.locks?.start == true }
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        until("30 minutes") { e.hub.boot.value?.locks?.minutes == 30 }
        Thread.sleep(1500)
        assertTrue("the other rule stands", e.hub.boot.value!!.locks!!.start)
    }
}
