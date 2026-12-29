package tallylamp.tv

import android.content.Intent
import android.view.KeyEvent.*
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import org.junit.Assert.*
import tallylamp.core.guide.GuideFile
import tallylamp.core.house.Doorkeeper
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.core.wire.*
import tallylamp.tv.box.tv
import tallylamp.tv.locks.LockDesk

// What was shown to be wrong on 2026-12-27, each as it was met then. The run with -w is a process of its own, as a new start of the app is:
//   app/evening.sh -w tallylamp.tv.LeftOpenNextTest tallylamp.tv.LeftOpenTest           a lock that was open is closed, and the copy of the guide says nothing
//   app/evening.sh -w tallylamp.tv.OpenUntilStartTest tallylamp.tv.OpenUntilStartTest    the channel the app opens on is that one, and it asks
//   app/evening.sh -w tallylamp.tv.LateRuleNextTest tallylamp.tv.LateRuleTest            a phone has set a PIN for the start meanwhile
//   app/evening.sh -w tallylamp.tv.PrivateLateNetworkTest tallylamp.tv.PrivateLeftTest   a private evening is over, though the network comes late
//   app/evening.sh tallylamp.tv.AskedAgainTest,tallylamp.tv.LeftWhileSwappingTest,tallylamp.tv.OlderAnswerTest,tallylamp.tv.FailingFileTest,tallylamp.tv.GuardedPlayerTest
//   app/evening.sh tallylamp.tv.UndoGroupsTest   and QuietReminderTest, ChildAfterPrivateTest, and each of the two of UnansweredPadTest: alone, because it leaves a PIN, a rule or a child in the house

private fun say(s: String) = android.util.Log.i("Proved", s)

/** What the box keeps of a channel that was open for a while. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class LeftOpenTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }

    @Test
    fun a_openUntilTheAppStartsAgain() {
        e.begin()
        e.phone.door = Doorkeeper { no -> listOf("1357", "2468").any { runBlocking { e.phone.unlock(it, if (no.key.isEmpty()) "settings" else "channels", no.key) } is Good } }
        phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        val screen = Hands.onMain { e.hub.boot.value!!.screen!!.id }
        phone { saveLocks(screen, LockRules(-1, false, false)) }
        Hands.until("the list the arrows go through", 30_000) { e.hub.lineup.value != null }
        val l = Hands.onMain { e.hub.lineup.value!! }
        val list = generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).toList()
        val c = list.windowed(3).first { w -> w.none { c -> listOf("orbit", "silverline", "racing", "square", "copper", "nightly").any { it in c.key } } }[1]
        File(tv.app.noBackupFilesDir, "test-locked").writeText(c.key)
        phone { changeChannel(c.key, ChannelChange(locked = true)) }
        Hands.until("locked here") { e.hub.lineup.value?.get(c.key)?.lock == "shut" }
        e.watch(list.first { it.key != c.key && "nightly" !in it.key && "orbit" !in it.key })
        Hands.onMain { tv.watch(c) }
        Hands.sees("is locked")
        for (d in "2468") Hands.press(KEYCODE_0 + (d - '0'))
        Hands.press(KEYCODE_DPAD_CENTER)
        e.plays("its picture", c.key)
        fun copy() = File(tv.app.noBackupFilesDir, "tallylamp/guide").listFiles()!!.filter { it.name.startsWith("guide-") }.map { f ->
            f.name to GuideFile.read(f).snapshot?.pages?.firstNotNullOfOrNull { p -> p.channels.indexOfFirst { it.key == c.key }.takeIf { it >= 0 }?.let { p.channels[it] to p.programs[it].take(3).map { x -> x.title } } }
        }
        Hands.eventually("there is a copy on the box", 30_000) { copy().any { it.second != null } }
        Hands.until("and here it is open", 30_000) { e.hub.lineup.value?.get(c.key)?.lock == "open" }
        say("copy on the box while open: ${copy()}")
        // The grown-up watches something else and leaves the app with Home.
        e.watch(list.first { it.key != c.key && "nightly" !in it.key && "orbit" !in it.key })
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        Thread.sleep(2000)
        val kept = copy()
        say("copy on the box after leaving: $kept")
        assertTrue("no copy names what was on: $kept", kept.isNotEmpty() && kept.all { it.second == null || it.second!!.first.shut && it.second!!.second.isEmpty() })
    }
}

/** A process of its own: the app starts again, and the house cannot be reached (or is slow). */
class LeftOpenNextTest {
    @Test
    fun theAppHasStartedAgain() {
        val runner = androidx.test.platform.app.InstrumentationRegistry.getInstrumentation()
        val app = runner.targetContext
        val locked = File(app.noBackupFilesDir, "test-locked").readText()
        Hands.shell("cmd connectivity airplane-mode enable")
        Thread.sleep(3000)
        try {
            val tv = Hands.onMain { app.tv }
            app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("the app is in front") { tv.isShown }
            Hands.onMain { tv.open(Page.Guide) }
            Hands.until("rows") { tallylamp.tv.guide.GuideDesk.now?.grid?.channel != null }
            val desk = Hands.onMain { tallylamp.tv.guide.GuideDesk.now!! }
            Hands.onMain { desk.goTo(locked, null) }
            Thread.sleep(2500)
            Hands.shot("proved-01-guide-after-the-start")
            val said = Hands.onMain { "boot ${tv.hub.value!!.boot.value != null} channel ${desk.grid.channel} program ${desk.grid.here.program?.title}" }
            say("after the start, the house away: $said")
            assertTrue("the locked channel is said to be open or says what is on: $said", "lock=shut" in said)
        } finally {
            Hands.shell("cmd connectivity airplane-mode disable")
            Thread.sleep(4000)
        }
    }
}

/** A TV that asks for a PIN before it opens, closed, and a reminder over the box's home. */
class QuietReminderTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }

    @Test
    fun overAnotherAppWhileTheTvAsksForAPin() {
        Hands.shell("appops set ${tv.app.packageName} SYSTEM_ALERT_WINDOW allow")
        e.begin()
        e.phone.door = Doorkeeper { no -> listOf("1357", "2468").any { runBlocking { e.phone.unlock(it, if (no.key.isEmpty()) "settings" else "channels", no.key) } is Good } }
        phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        val screen = Hands.onMain { e.hub.boot.value!!.screen!!.id }
        phone { saveLocks(screen, LockRules(0, true, false)) }
        Hands.until("the TV knows") { tv.known.closed }
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0) }
        Hands.until("the list the arrows go through", 30_000) { e.hub.lineup.value != null }
        val c = Hands.onMain { e.hub.lineup.value!!.first()!! }
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        val at = System.currentTimeMillis() / 1000 + 10
        phone { remind("${c.key}@$at", ReminderRequest(c.key, at, "Secret Evening", 0)) }
        runBlocking { tv.reminders.looksAgain() }
        Hands.until("the card", 40_000) { tv.reminders.card != null }
        Thread.sleep(1500)
        Hands.shot("proved-02-reminder-over-home-with-pin-at-start")
        val quiet = Hands.onMain { tv.reminders.quiet && tv.reminders.away }
        Hands.onMain { tv.reminders.notNow() }
        phone { saveLocks(screen, LockRules(0, false, false)) }
        assertTrue("it says that there is something, and not what", quiet)
    }
}

/** Two pictures change places, and somebody presses Home in the middle of it. */
class LeftWhileSwappingTest {
    private val tv = Evening.tv
    private val desk get() = tv.pictures

    @get:Rule val sees = Hands.WhenItFails()

    private fun line() = (runBlocking { Evening.phone.line() } as Good).value

    @Test
    fun homeWhileTheyChangePlaces() {
        Evening.begins()
        Hands.onMain { desk.strict = false; desk.closes() }
        val film = tallylamp.tv.pictures.PicturesOnTvTest.films[0]
        val a = Evening.channels[0]
        Evening.watch(a)
        Hands.until("what can stand beside") { desk.can(film) != null }
        Hands.onMain { desk.add(film) }
        Hands.until("the small one plays") { desk.small?.let { it.state.phase == Phase.PLAYING && it.player.state.value.picture.shown > 5 } == true }
        val live = Hands.onMain { Evening.state.session!!.id }
        say("before: line ${line().card?.key} ${line().state}, large $live")
        Thread.sleep(1500)
        val at = android.os.SystemClock.elapsedRealtime()
        // OK on the small one, and Home right after it.
        Hands.onMain { desk.swap(desk.small!!) }
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        say("left after ${android.os.SystemClock.elapsedRealtime() - at} ms, pictures ${Hands.onMain { desk.all.size }}")
        var freed = -1L
        while (android.os.SystemClock.elapsedRealtime() - at < 60_000) {
            if (line().card?.key != a.key) { freed = android.os.SystemClock.elapsedRealtime() - at; break }
            Thread.sleep(300)
        }
        say("the line of ${a.key} was given back after $freed ms")
        // And without a swap, for comparison.
        Evening.begins()
        Evening.watch(a)
        Thread.sleep(1500)
        val from = android.os.SystemClock.elapsedRealtime()
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        while (line().card?.key == a.key) Thread.sleep(200)
        say("without a change of places after ${android.os.SystemClock.elapsedRealtime() - from} ms")
        assertTrue("the line is given back as they leave, and not when the house has waited half a minute for a word: $freed ms", freed in 0..15_000)
    }
}

/** A file is chosen in an app of the box whose provider does not answer as it should. */
class FailingFileTest {
    @Test
    fun theOtherAppFails() {
        Evening.begins()
        val film = tallylamp.tv.pictures.PicturesOnTvTest.films[0]
        Evening.watch(film)
        Hands.shell("setprop debug.tallylamp.pick 9") // the one whose app fails (Shelf)
        Hands.onMain { Evening.tv.words.picksFor(film.key) }
        Hands.onMain { Evening.tv.app.startActivity(Intent(Evening.tv.app, tallylamp.tv.words.PickActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
        Hands.sees("That file can't be read") // said for a few seconds, so it is looked for at once
        Hands.shell("setprop debug.tallylamp.pick 7")
        Hands.until("the app is in front again") { Evening.tv.isShown }
    }
}

/** What Undo gives back of a group. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class UndoGroupsTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }
    private fun types(pin: String) { for (d in pin) Hands.press(KEYCODE_0 + (d - '0')); Hands.press(KEYCODE_DPAD_CENTER) }

    private fun begin(pin: Boolean = false): List<String> {
        e.begin()
        e.phone.door = Doorkeeper { no -> listOf("1357", "2468").any { runBlocking { e.phone.unlock(it, if (no.key.isEmpty()) "settings" else "channels", no.key) } is Good } }
        if (pin) phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        Hands.until("the list the arrows go through", 30_000) { e.hub.lineup.value != null }
        val l = Hands.onMain { e.hub.lineup.value!! }
        return generateSequence(l.first()) { l.beside(it.key, 1) }.take(6).map { it.key }.toList()
    }

    /** The next test signs in as Sam, and knows of no PIN. */
    @After
    fun noPin() = phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> if (p.hasPin) phone { past { savePerson(p.id, ProfileRequest(pin = "")) } } }

    @Test
    fun z_aLockedGroupThatIsDeletedAndBroughtBack() {
        val keys = begin(pin = true)
        val g = phone { addGroup("Late night", keys.take(3)) }
        phone { saveGroup(g.id, GroupChange(locked = true)) }
        Hands.until("the TV has it") { e.room.scopes.any { it.id == g.id && it.lock.isNotEmpty() } }
        val scope = Hands.onMain { e.room.scopes.first { it.id == g.id } }
        say("before: ${phone { groups() }.groups.filter { it.name == "Late night" }.map { "${it.id} locked=${it.locked} ${it.keys}" }}")
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, e.hub) }
        val stamp = kotlinx.coroutines.CompletableDeferred(tallylamp.tv.change.Changes.Opened(phone { groups() }.groups.first { it.id == g.id }.stamp, null))
        Hands.onMain { tallylamp.tv.change.Changes(at).removeGroup(scope, stamp) }
        Hands.until("a pad, or done") { tv.locks.asks != null || tv.notices.now?.action == "Undo" }
        if (Hands.onMain { tv.locks.asks != null }) types("2468")
        Hands.until("Undo is offered") { tv.notices.now?.action == "Undo" }
        say("notice: ${Hands.onMain { tv.notices.now?.say }}")
        Hands.onMain { tv.notices.act() }
        Hands.eventually("it is back") { phone { groups() }.groups.any { it.name == "Late night" } }
        val now = phone { groups() }.groups.filter { it.name == "Late night" }
        say("after Undo: ${now.map { "${it.id} locked=${it.locked} ${it.keys}" }}")
        val row = phone { channel(keys[0]) }
        say("its first channel for the TV: lockedBy ${row.lockedBy} lock '${(runBlocking { e.hub.client.channel(keys[0]) } as Good).value.card.lock}'")
        phone { removeGroup(now[0].id) }
        assertTrue("the lock is back too", now[0].locked)
    }

    @Test
    fun b_manyIntoAGroupThatHasSomeOfThem() {
        val keys = begin()
        val g = phone { addGroup("For the evening", keys.take(3)) }
        Hands.until("the TV has it") { e.room.scopes.any { it.id == g.id } }
        val scope = Hands.onMain { e.room.scopes.first { it.id == g.id } }
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, e.hub) }
        fun inIt() = phone { groups() }.groups.first { it.id == g.id }.keys.toSet()
        say("in it before: ${inIt()}")
        Hands.onMain { tallylamp.tv.change.Changes(at).manyInto(keys.take(5), scope) {} }
        Hands.until("Undo is offered") { tv.notices.now?.action == "Undo" }
        say("notice: ${Hands.onMain { tv.notices.now?.say }}, in it: ${inIt()}")
        Hands.onMain { tv.notices.act() }
        Thread.sleep(3000)
        val now = inIt()
        say("in it after Undo: $now")
        phone { removeGroup(g.id) }
        assertEquals("as it was", keys.take(3).toSet(), now)
    }

    @Test
    fun c_hiddenAlreadyAndUndo() {
        val keys = begin()
        val hidden = keys[1]
        phone { hidden(listOf(hidden), true) }
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, e.hub) }
        fun hid() = phone { hiddenThings() }.channels.map { it.key }
        say("hidden before: ${hid()}")
        Hands.onMain { tallylamp.tv.change.Changes(at).many(keys.take(3), ChannelChange(hidden = true), {}) { "$it hidden." } }
        Hands.until("Undo is offered") { tv.notices.now?.action == "Undo" }
        say("hidden: ${hid()}")
        Hands.onMain { tv.notices.act() }
        try {
            Hands.eventually("as it was") { hid() == listOf(hidden) }
        } finally {
            phone { hidden(keys, false) }
        }
    }
}

/** The house is away, and somebody wants to change a channel. */
class AskedAgainTest {
    private val e = tallylamp.tv.guide.Evening()

    @Test
    fun aSheetThatWaitsForNobody() {
        e.begin()
        e.guide()
        val desk = Hands.onMain { e.desk!! }
        val c = Hands.onMain { desk.grid.channel!! }
        Hands.shell("cmd connectivity airplane-mode enable")
        Thread.sleep(2000)
        try {
            Hands.onMain { desk.sheet("name") { tallylamp.tv.change.RenameSheet(desk, c) } }
            Thread.sleep(25_000)
            Hands.shot("proved-03-rename-after-25-seconds")
            say("rename, the house away for 25 s: ${Hands.words}")
            Hands.shell("cmd connectivity airplane-mode disable")
            Hands.until("the house is back", 60_000) { e.hub.away.value == null && e.hub.link.link.value.up }
            Thread.sleep(8000)
            Hands.shot("proved-04-rename-after-the-house-is-back")
            say("rename, 8 s after the house is back: ${Hands.words}")
            assertTrue("it says something or goes on", "Save" in Hands.words || "reach" in Hands.words)
        } finally {
            Hands.shell("cmd connectivity airplane-mode disable")
            Thread.sleep(4000)
        }
    }
}

/** One start of the app after somebody opened a locked channel "until the app starts again" and left with it on. Run again and again: the first makes everything ready. */
class OpenUntilStartTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }
    private fun pin() { for (d in "2468") Hands.press(KEYCODE_0 + (d - '0')); Hands.press(KEYCODE_DPAD_CENTER) }

    @Test
    fun one() {
        val note = File(tv.app.noBackupFilesDir, "test-locked")
        if (!note.exists()) {
            e.begin()
            e.phone.door = Doorkeeper { no -> listOf("1357", "2468").any { runBlocking { e.phone.unlock(it, if (no.key.isEmpty()) "settings" else "channels", no.key) } is Good } }
            phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
            val screen = Hands.onMain { e.hub.boot.value!!.screen!!.id }
            phone { saveLocks(screen, LockRules(-1, false, false)) }
            Hands.until("the list the arrows go through", 30_000) { e.hub.lineup.value != null }
            val l = Hands.onMain { e.hub.lineup.value!! }
            val c = generateSequence(l.first()) { l.beside(it.key, 1) }.take(3).toList()[1]
            note.writeText(c.key)
            phone { changeChannel(c.key, ChannelChange(locked = true)) }
            Hands.until("locked here") { e.hub.lineup.value?.get(c.key)?.lock == "shut" }
            Hands.onMain { tv.settings.choose(All.ThisTv.opens, tallylamp.core.settings.Opens.LAST); tv.settings.choose(All.ThisTv.asLeft, 0) }
            Thread.sleep(2500)
        } else {
            val key = note.readText()
            tv.app.startActivity(Intent(tv.app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            val end = android.os.SystemClock.elapsedRealtime() + 20_000
            var what = "nothing"
            while (android.os.SystemClock.elapsedRealtime() < end) {
                val s = Hands.onMain { tv.hub.value?.tuner?.state?.value }
                val boot = Hands.onMain { tv.hub.value?.boot?.value }
                if (s != null && boot != null) {
                    if (s.session?.key == key && s.phase == Phase.PLAYING) { what = "PLAYS the locked channel, the house says open=${boot.locks?.open}"; break }
                    if (s.shut != null || s.trouble?.code == "locked") { what = "asks for the PIN"; break }
                }
                Thread.sleep(100)
            }
            if (what == "nothing") what = "nothing: ${Hands.onMain { tv.hub.value?.tuner?.state?.value.let { "${it?.phase} ${it?.card?.key} ${it?.trouble}" } }} ${tv.pages}"
            say("START $what")
            assertEquals("a PIN that was good until the app starts again", "asks for the PIN", what)
            Hands.shot("proved-start")
        }
        val key = note.readText()
        Hands.until("somebody is here", 30_000) { tv.hub.value?.boot?.value?.profile != null && tv.hub.value?.lineup?.value != null }
        Hands.onMain { if (tv.locks.asks != null) tv.locks.leaves() }
        Thread.sleep(500)
        val c = Hands.onMain { tv.hub.value!!.lineup.value!!.get(key)!! }
        Hands.onMain { tv.hub.value!!.tuner.stop(); tv.watch(c) }
        Hands.until("a pad or the picture", 30_000) { tv.locks.asks != null || tv.hub.value!!.tuner.state.value.let { it.session?.key == key && it.phase == Phase.PLAYING } }
        if (Hands.onMain { tv.locks.asks != null }) pin()
        e.plays("its picture", key)
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        Thread.sleep(1500)
    }
}

/** An app that lets in only whoever has a permission is none that this one could open. */
class GuardedPlayerTest {
    @Test
    fun anAppThatAsksForAPermissionIsNotOffered() {
        Evening.begins()
        val films = Intent(Intent.ACTION_VIEW).setDataAndType(android.net.Uri.parse("http://house.home.arpa/film.mkv"), "video/*")
        val there = Evening.app.packageManager.queryIntentActivities(films, 0).map { it.activityInfo.name }
        assertTrue("the test needs one that is guarded: $there", there.any { "Guarded" in it })
        Hands.onMain { Evening.tv.outside.looksAgain() }
        assertTrue(Hands.onMain { Evening.tv.outside.apps }.toString(), Hands.onMain { Evening.tv.outside.apps.isNotEmpty() && Evening.tv.outside.apps.none { "Guarded" in it.activity } })
    }
}

/** A grown-up has watched privately, and then a child is on this TV. */
class ChildAfterPrivateTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }

    @Test
    fun afterAPrivateEvening() {
        e.begin()
        phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        val kid = phone { addPerson(ProfileRequest("Mila", "kid", sees = "family")) }
        Hands.until("the list the arrows go through", 30_000) { e.hub.lineup.value != null }
        assertTrue(runBlocking(kotlinx.coroutines.Dispatchers.Main) { e.hub.privately(true) })
        val no = runBlocking(kotlinx.coroutines.Dispatchers.Main) { e.hub.choose(kid.id) }
        say("Mila is here: $no ${Hands.onMain { e.hub.boot.value?.profile?.name }}, private ${Hands.onMain { e.hub.isPrivate }}")
        val cards = (runBlocking { e.hub.client.browse("films") } as Good).value.cards
        val c = cards.first()
        Hands.onMain { tv.watch(c) }
        Thread.sleep(6000)
        val s = Hands.onMain { e.state }
        say("a movie for her, ${c.title}: ${s.phase} ${s.trouble?.code} '${s.trouble?.say}'")
        Hands.shot("proved-05-a-child-after-a-private-evening")
        Hands.onMain { e.hub.togglePrivate() }
        Thread.sleep(1500)
        say("the switch, tried: private ${Hands.onMain { e.hub.isPrivate }}, notice ${Hands.onMain { tv.notices.now?.say }}")
        // Whether the line is free for it is another matter: the house takes the press as it takes any other.
        assertTrue("she can play: ${s.phase} ${s.trouble?.say}", s.phase in setOf(Phase.PLAYING, Phase.TUNING, Phase.ASKED))
    }
}

/** The pad of a TV that asks before it opens, left with Home and opened again. */
class UnansweredPadTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }
    private fun opens() {
        tv.app.startActivity(Intent(tv.app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
    }
    private fun home() { Hands.shell("input keyevent $KEYCODE_HOME"); Hands.until("left") { !tv.isShown } }

    @Test
    fun b_withANetwork() {
        e.begin()
        phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        val screen = Hands.onMain { e.hub.boot.value!!.screen!!.id }
        phone { saveLocks(screen, LockRules(0, true, false)) }
        Hands.until("the TV knows") { tv.known.closed }
        val usual = tv.settings.now[All.ThisTv.asLeft]
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0); tv.settings.choose(All.ThisTv.opens, tallylamp.core.settings.Opens.GUIDE) }
        home(); opens()
        Hands.until("the pad") { tv.pages.top == Page.Closed && e.hub.standing.value == tallylamp.tv.box.Standing.Closed }
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, usual) }
        home()
        Thread.sleep(1000)
        val seen = LinkedHashMap<String, Long>()
        val from = android.os.SystemClock.elapsedRealtime()
        tv.app.startActivity(Intent(tv.app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        while (android.os.SystemClock.elapsedRealtime() - from < 5000) {
            val top = Hands.onMain { if (tv.isShown) tv.pages.top.id else "-" }
            seen.putIfAbsent(top, android.os.SystemClock.elapsedRealtime() - from)
            Thread.sleep(15)
        }
        say("with a network: $seen")
    }

    @Test
    fun homeAndBackAgain() {
        e.begin()
        e.guide()
        Thread.sleep(4000)
        phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        val screen = Hands.onMain { e.hub.boot.value!!.screen!!.id }
        phone { saveLocks(screen, LockRules(0, true, false)) }
        Hands.until("the TV knows") { tv.known.closed }
        val usual = tv.settings.now[All.ThisTv.asLeft]
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0) } // as after a night
        home(); opens()
        Hands.until("the pad") { tv.pages.top == Page.Closed && e.hub.standing.value == tallylamp.tv.box.Standing.Closed }
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, usual) }
        say("the pad is there; 'as it was' for $usual minutes")
        // Somebody without the PIN: Home, the plug of the network, and the app again.
        home()
        Hands.shell("cmd connectivity airplane-mode enable")
        Thread.sleep(2500)
        try {
            opens()
            say("opened again without a network: ${Hands.onMain { tv.pages }}")
            Thread.sleep(1500)
            Hands.press(KEYCODE_GUIDE)
            Thread.sleep(2500)
            Hands.shot("proved-06-past-the-pad")
            val top = Hands.onMain { tv.pages.top }
            say("after the guide key: $top, ${Hands.words}")
            assertEquals(Page.Closed, top)
        } finally {
            Hands.shell("cmd connectivity airplane-mode disable")
            Thread.sleep(6000)
            say("the house is back: ${Hands.onMain { tv.pages.top }}")
        }
    }
}

/** The app ends while somebody watches privately; it is to be over with the next start. */
class PrivateLeftTest {
    @Test
    fun leftOn() {
        Evening.begins()
        Evening.watch(Evening.channels[0])
        assertTrue(runBlocking(kotlinx.coroutines.Dispatchers.Main) { Evening.hub.privately(true) })
        Thread.sleep(1500)
        say("left with private ${Evening.tv.known.private}, stays: ${Evening.tv.settings.now[All.Locks.privateStays]}")
    }
}

/** A process of its own, on a box whose network comes three seconds after the app. */
class PrivateLateNetworkTest {
    @Test
    fun theNetworkComesALittleLater() {
        val runner = androidx.test.platform.app.InstrumentationRegistry.getInstrumentation()
        val app = runner.targetContext
        Hands.shell("cmd connectivity airplane-mode enable")
        Thread.sleep(3000)
        val tv = Hands.onMain { app.tv }
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
        Thread.sleep(3000)
        Hands.shell("cmd connectivity airplane-mode disable")
        Hands.until("the house has answered", 60_000) { tv.hub.value?.boot?.value != null }
        Thread.sleep(12_000)
        val s = Hands.onMain { tv.hub.value!!.tuner.state.value }
        say("after the start: the screen is private ${Hands.onMain { tv.hub.value!!.isPrivate }}, on is ${s.card?.key} ${s.phase} private=${s.private}")
        assertFalse("watching privately is over with a new start", Hands.onMain { tv.hub.value!!.isPrivate })
    }
}

/** A phone has set a PIN for the start while the app was closed. */
class LateRuleTest {
    private val e = tallylamp.tv.guide.Evening()
    private val tv get() = e.tv
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }

    @Test
    fun whileTheAppIsClosed() {
        e.begin()
        phone { boot() }.profiles.first { it.name == "Sam" }.let { p -> phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, "2468", p.sees)) } }
        Hands.until("the list the arrows go through", 30_000) { e.hub.lineup.value != null }
        Hands.onMain { tv.settings.choose(All.ThisTv.opens, tallylamp.core.settings.Opens.LAST); tv.settings.choose(All.ThisTv.asLeft, 0) }
        e.watch(Hands.onMain { e.hub.lineup.value!!.first()!! })
        Thread.sleep(2500)
        val screen = Hands.onMain { e.hub.boot.value!!.screen!!.id }
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        Thread.sleep(1500)
        phone { saveLocks(screen, LockRules(0, true, false)) }
        say("the rule is there, the TV knows: ${tv.known.closed}")
    }
}

class LateRuleNextTest {
    @Test
    fun theAppStarts() {
        val app = androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().targetContext
        val tv = Hands.onMain { app.tv }
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the pad", 30_000) { tv.pages.top == Page.Closed }
        Thread.sleep(6000)
        val s = Hands.onMain { tv.hub.value!!.tuner.state.value }
        say("behind the pad: ${s.phase} ${s.card?.title} at ${s.place.at}, player ${tv.player.state.value.phase} sound ${tv.player.state.value.sound.codec} loud ${tv.player.glass?.loud}")
        Thread.sleep(20_000)
        val t = Hands.onMain { tv.hub.value!!.tuner.state.value }
        say("20 s later: ${t.phase} at ${t.place.at}, shown ${tv.player.state.value.picture.shown}")
        Hands.shot("proved-07-behind-the-pad")
        assertTrue("nothing plays behind it", t.phase != Phase.PLAYING)
    }
}

/** Somebody else is chosen while the house is still answering who is here. */
class OlderAnswerTest {
    private val e = tallylamp.tv.guide.Evening()

    @Test
    fun theOlderAnswerComesLast() {
        e.begin()
        val all = runBlocking { e.ok(e.phone.boot()) }.profiles
        val sam = all.first { it.name == "Sam" }
        val ada = all.first { it.name == "Ada" }
        var wrong = 0
        for (n in 1..12) {
            val to = if (n % 2 == 1) ada else sam
            runBlocking(kotlinx.coroutines.Dispatchers.Main) {
                e.hub.greet() // as after any word of the house about a screen, a name, a lock or a list
                kotlinx.coroutines.delay((n % 4) * 15L)
                e.hub.choose(to.id, if (to === ada) "1357" else "")
            }
            Thread.sleep(2500)
            val here = Hands.onMain { e.hub.boot.value?.profile?.name to e.tv.known.person }
            val house = runBlocking { e.ok(e.hub.client.boot()) }.profile?.name
            if (here.first != house) wrong++
            say("chosen ${to.name}: this app says ${here.first} (${if (here.second == ada.id) "Ada" else "Sam"}'s files), the house $house")
        }
        say("wrong $wrong of 12")
        assertEquals(0, wrong)
    }
}
