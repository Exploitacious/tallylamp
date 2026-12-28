package tallylamp.tv

import android.os.SystemClock
import android.view.KeyEvent.*
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.browse.Menus
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.house.Answer
import tallylamp.core.house.Doorkeeper
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.core.watch.Shows
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.GroupChange
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.ProfileRequest
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.SeriesRule
import tallylamp.core.words.Say
import tallylamp.tv.guide.Evening
import tallylamp.tv.guide.On

/**
 * Walks through the app as they were asked for, one method each: pressed as a remote presses, with a picture at each step it names and a note of where the ring stood. A walk goes on past something that
 * is not as asked, so that one run says everything about it, and fails at its end with the list. The notes are beside the pictures (notes-NN.txt).
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class AsAskedTest {
    @get:Rule
    val ring = Hands.WhenItFails()

    private val runner = InstrumentationRegistry.getInstrumentation()
    private val app = runner.targetContext
    private val shots = File(app.externalMediaDirs.first(), "shots").apply { mkdirs() }
    private val address = checkNotNull(InstrumentationRegistry.getArguments().getString("house"))
    private val e = Evening()
    private val tv get() = e.tv
    private val hub get() = e.hub
    private val now get() = System.currentTimeMillis() / 1000
    private val says get() = Say(zone = ZoneId.systemDefault())

    private var item = "00"
    private var step = 0
    private val wrong = mutableListOf<String>()

    // ---- notes, pictures, and what is expected ----

    private fun note(it: String) = File(shots, "notes-$item.txt").appendText(it + "\n")

    private fun pic(what: String) {
        step++
        SystemClock.sleep(600)
        val name = "%s-%02d-%s".format(item, step, what)
        Hands.shot(name)
        note("$name | ring: ${Hands.ringOn.take(160)}${e.desk?.takeIf { tv.pages.top == Page.Guide || tv.watch.list != null }?.let { d -> " | guide ${d.on} ${d.grid.channel?.name} '${d.grid.here.program?.title}'" }.orEmpty()}")
    }

    private fun expect(what: String, ok: Boolean) {
        note((if (ok) "  ok  " else "  NOT ") + what)
        if (!ok) wrong += what
    }

    private fun sees(what: String, ms: Long = 12_000): Boolean = runCatching { Hands.sees(what, ms) }.isSuccess.also { expect("sees \"$what\"" + if (it) "" else " in: ${Hands.words.take(600)}", it) }
    private fun notSees(what: String) = expect("does not see \"$what\"", what !in Hands.words)
    private fun holds(what: String, ms: Long = 20_000, ok: () -> Boolean) = runCatching { Hands.until(what, ms, ok) }.isSuccess.also { expect(what, it) }
    private fun house(what: String, ms: Long = 20_000, ok: () -> Boolean) = runCatching { Hands.eventually(what, ms, ok) }.isSuccess.also { expect(what, it) }

    /** A part of a walk: what goes wrong in it is written down with a picture, and the walk goes on from Home. */
    private fun part(name: String, what: () -> Unit) {
        note("-- $name")
        try {
            what()
        } catch (t: Throwable) {
            pic("stopped-in-$name")
            expect("$name went through: ${t.message?.take(500)}", false)
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home) }
            SystemClock.sleep(600)
        }
    }

    // ---- hands ----

    private fun press(vararg codes: Int) = e.press(*codes)
    private fun ok() = press(KEYCODE_DPAD_CENTER)
    private fun back() = press(KEYCODE_BACK)
    private fun down(n: Int = 1) = repeat(n) { press(KEYCODE_DPAD_DOWN) }
    private fun up(n: Int = 1) = repeat(n) { press(KEYCODE_DPAD_UP) }
    private fun left(n: Int = 1) = repeat(n) { press(KEYCODE_DPAD_LEFT) }
    private fun right(n: Int = 1) = repeat(n) { press(KEYCODE_DPAD_RIGHT) }
    private fun held() = e.hold(KEYCODE_DPAD_CENTER)

    /** Arrows one way until the ring says [what]. */
    private fun goTo(what: String, code: Int = KEYCODE_DPAD_DOWN, most: Int = 40) {
        for (i in 0..most) {
            if (what in Hands.focused) return
            val was = Hands.focused
            press(code)
            val end = SystemClock.elapsedRealtime() + 900
            while (Hands.focused == was && SystemClock.elapsedRealtime() < end) SystemClock.sleep(40)
        }
        throw AssertionError("no way to \"$what\", only to \"${Hands.focused}\"")
    }

    /** [what], wherever in a column it stands: down, then up, and where the ring was still beside the column, in it. */
    private fun find(what: String) {
        fun column() = runCatching { goTo(what, KEYCODE_DPAD_DOWN, 40) }.recoverCatching { goTo(what, KEYCODE_DPAD_UP, 60) }
        if (column().isSuccess) return
        right()
        column().getOrThrow()
    }

    private fun page(p: Page, shows: String) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); if (p != Page.Home) tv.open(p) }
        Hands.sees(shows)
        SystemClock.sleep(700)
    }

    /** A section of Settings with the ring in its rows. [shows] is what the walk is about to look for, which may stand further down than the screen. */
    private fun settings(g: Group, shows: String) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.open(Page.Settings(g.name)) }
        Hands.until("Settings") { tv.pages.top is Page.Settings }
        SystemClock.sleep(700)
        // To the sections, to this one of them, and from there into its rows.
        for (i in 0 until 4) {
            if (Group.entries.any { Hands.focused.trim().startsWith(it.label) }) break
            left()
        }
        runCatching { goTo(g.label, KEYCODE_DPAD_DOWN, 14) }.onFailure { goTo(g.label, KEYCODE_DPAD_UP, 14) }
        right()
        SystemClock.sleep(300)
    }

    /** The remote's Home button, which a test cannot send as a key to itself. */
    private fun home() {
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the app is left") { !tv.isShown || tv.inCorner }
    }

    /** A button of the player's bar, to either side of where the ring is. */
    private fun bar(name: String) {
        if (runCatching { goTo(name, KEYCODE_DPAD_RIGHT, 24) }.isSuccess) return
        goTo(name, KEYCODE_DPAD_LEFT, 30)
    }

    /** A button of a sheet or of a row, wherever beside or below the ring it stands. */
    private fun answer(what: String) {
        for (way in listOf(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)) if (runCatching { goTo(what, way, 4) }.isSuccess) return
        goTo(what, KEYCODE_DPAD_DOWN, 40)
    }

    /** "Schedule a recording" stands beside "Record a series" over the list of Recordings. */
    private fun toSchedule() {
        find("Record a series")
        goTo("Schedule a recording", KEYCODE_DPAD_RIGHT, 3)
    }

    /** A tab of the page: up to the tabs from wherever the ring is, and along them. */
    private fun tab(name: String) {
        for (i in 0 until 12) {
            if (tabs.any { Hands.focused.trim().startsWith(it) }) break
            up()
        }
        for (way in listOf(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT)) if (runCatching { goTo(name, way, 5) }.isSuccess) return
        throw AssertionError("no tab $name, only \"${Hands.focused}\"")
    }

    private val tabs = listOf("All", "Upcoming", "Series", "One-time")

    /** In the groups of the guide, by the arrows. */
    private fun toGroup(id: String) {
        val at = Hands.onMain { e.desk!!.groups.indexOfFirst { it.id == id } }
        assertTrue("$id is among the groups", at >= 0)
        for (i in 0 until 80) {
            val here = Hands.onMain { e.desk!!.roll.index }
            if (here == at) break
            press(if (here < at) KEYCODE_DPAD_DOWN else KEYCODE_DPAD_UP)
        }
        Hands.until("the rows of $id", 30_000) { e.desk!!.group.id == id && e.desk!!.grid.channel != null }
    }

    private fun types(pin: String) {
        for (d in pin) press(KEYCODE_0 + (d - '0'))
        ok()
    }

    // ---- the household ----

    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> Answer<T>): T = runBlocking { when (val a = e.phone.what()) { is Good -> a.value; is Failed -> throw AssertionError("the house said ${a.code}: ${a.say}") } }

    private fun sam(pin: String) {
        val p = phone { boot() }.profiles.first { it.name == "Sam" }
        phone { savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, pin, p.sees)) }
    }

    /** No lock, no PIN of Sam's, nothing saved, nothing to come. */
    private fun clean() {
        e.phone.door = Doorkeeper { no -> listOf("1357", "2468").any { e.phone.unlock(it, if (no.key.isEmpty()) "settings" else "channels", no.key) is Good } }
        runBlocking { e.phone.unlock("1357", "settings") }
        val screen = Hands.onMain { hub.boot.value?.screen?.id }
        if (screen != null) phone { saveLocks(screen, LockRules(0, false, false)) }
        for (c in phone { changedChannels() }) if (c.edit.locked || c.edit.name.isNotEmpty() || c.edit.number > 0) phone { changeChannel(c.card.key, ChannelChange(locked = false, name = "", number = 0, logo = "", shift = 0)) }
        for (g in phone { groups() }.groups.filter { it.locked }) phone { saveGroup(g.id, GroupChange(locked = false)) }
        sam("")
        for (s in phone { series() }) phone { endSeries(s.id) }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        for (r in phone { reminders() }) phone { forgetReminder(r.key) }
        for (c in phone { library() }.watchlist) phone { watchlist(c.key, false) }
        for (c in phone { library() }.favorites) phone { favorite(c.key, false) }
        for (c in phone { hiddenThings() }.channels) phone { hidden(c.key, false) }
        for (g in phone { hiddenThings() }.groups) phone { hidden(g.key, false) }
    }

    private fun walk(id: String, settings: Settings = Settings(), what: () -> Unit) {
        item = id
        File(shots, "notes-$id.txt").delete()
        e.begin(settings)
        clean()
        Hands.onMain { hub.prefer { it.copy(clock24 = false, historyPlayable = false, subtitleSize = 100) }; hub.stale() }
        SystemClock.sleep(500)
        try {
            what()
        } finally {
            online()
            runCatching { clean() }
            Hands.onMain { hub.prefer { it.copy(clock24 = false, historyPlayable = false, subtitleSize = 100) } }
            Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings() } }
        }
        assertTrue("not as asked:\n" + wrong.joinToString("\n"), wrong.isEmpty())
    }

    /** The network takes a while to come back after the flight mode, and whatever runs next must not find it still gone. */
    private fun online() {
        Hands.shell("cmd connectivity airplane-mode disable")
        Hands.eventually("the network is back", 60_000) { runBlocking { e.phone.health() } is Good }
    }

    private val list: List<Card> get() = hub.lineup.value!!.let { l -> generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).toList() }
    private fun channel(name: String): Card = list.first { it.title == name }
    private val Card.plain get() = listOf("orbit", "silverline", "racing", "square", "copper", "nightly").none { it in key }

    /** The guide, with the ring on [name]'s row. */
    private fun guideOn(name: String) {
        e.guide()
        for (i in 0 until 80) {
            if (e.desk!!.grid.channel?.name == name) return
            press(KEYCODE_DPAD_DOWN)
            SystemClock.sleep(150)
        }
        throw AssertionError("$name is not in the guide")
    }

    private fun film(title: String): Card = phone { search(title) }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.title == title && it.kind in setOf("film", "show") } }

    /** As a new start of the app is, short of ending its process: what it opens with is asked anew. */
    private fun reopen() {
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the app is left") { !tv.isShown }
        SystemClock.sleep(1000)
        Hands.onMain {
            tv.hub.value?.tuner?.stop()
            tv.javaClass.getDeclaredField("began").apply { isAccessible = true }.setBoolean(tv, false)
        }
        app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front again") { tv.isShown }
        SystemClock.sleep(2000)
    }

    private fun door(): Door = Door(address.let { okhttp3.HttpUrl.Builder().scheme("http").host(it.substringAfter("//").substringBefore(':')).port(it.substringAfterLast(':').toInt()).build() })

    /** The TV talks to the house through [through] until it is back. */
    private fun enter(at: String) {
        runBlocking(kotlinx.coroutines.Dispatchers.Main) {
            val h = tv.belongsTo(okhttp3.HttpUrl.Builder().scheme("http").host(at.substringAfter("//").substringBefore(':')).port(at.substringAfterLast(':').toInt()).build())
            h.came((h.client.signIn("evening-lamp", "Living room TV", "tv") as Good).value)
            assertTrue(h.choose(h.boot.value!!.profiles.first { it.name == "Sam" }.id) == null)
        }
        Hands.until("the list the arrows go through", 40_000) { hub.lineup.value != null }
    }

    private fun through(what: (Door) -> Unit) {
        val d = door()
        try {
            enter("http://127.0.0.1:${d.port}")
            what(d)
        } finally {
            d.refuse = null
            enter(address)
            d.close()
        }
    }

    // ---- 1 to 25 ----

    @Test
    fun i01_startAndReturn() {
        item = "01"
        File(shots, "notes-01.txt").delete()
        part("pairing") {
            Hands.shell("input keyevent $KEYCODE_WAKEUP")
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("in front") { tv.isShown }
            SystemClock.sleep(3000)
            pic("pairing-first")
            if (tv.hub.value?.address?.port != address.substringAfterLast(':').toInt()) {
                Hands.onMain { tv.belongsTo(okhttp3.HttpUrl.Builder().scheme("http").host(address.substringAfter("//").substringBefore(':')).port(address.substringAfterLast(':').toInt()).build()) }
                note("an emulator is offered no server at this port: the address of the test house was taken for it")
            }
            sees("Pair this TV", 30_000)
            pic("code")
            val code = Hands.find(Regex("\\b[A-Z0-9]{3} [A-Z0-9]{3}\\b"))
            expect("a pairing code is shown", code != null)
            runBlocking { e.phone.signIn("evening-lamp", "Phone", "phone").let { phoneIn -> e.phone.choose((phoneIn as Good).value.profiles.first { it.name == "Sam" }.id); e.phone.approve(code!!.replace(" ", "")) } }
            sees("Who's watching?", 40_000)
            pic("profiles")
            Hands.focusOn("Sam")
            ok()
            holds("Sam is on the TV") { tv.hub.value?.boot?.value?.profile?.name == "Sam" }
            pic("sam")
        }
        Hands.until("the list the arrows go through", 40_000) { hub.lineup.value != null }
        part("set-startup-channel") {
            Hands.onMain { tv.settings.choose(All.ThisTv.resume, false); tv.settings.choose(All.ThisTv.asLeft, 0) }
            guideOn("Lumen")
            pic("guide-lumen")
            held()
            goTo("Set as startup channel")
            pic("menu-startup")
            ok()
            holds("Lumen is the startup channel") { tv.settings.now[All.ThisTv.channel] == channel("Lumen").key }
            pic("set")
        }
        part("reopen-on-lumen") {
            Hands.onMain { tv.only(Page.Home) }
            reopen()
            holds("it comes up on Lumen", 60_000) { tv.pages.top == Page.Watching && e.state.session?.key == channel("Lumen").key }
            SystemClock.sleep(2000)
            pic("reopened-on-lumen")
        }
        part("reset-to-home") {
            guideOn("Lumen")
            held()
            goTo("Reset start screen to Home")
            pic("menu-reset")
            ok()
            holds("Home is the start screen") { tv.settings.now[All.ThisTv.opens] == tallylamp.core.settings.Opens.HOME && tv.settings.now[All.ThisTv.channel].isEmpty() }
            pic("reset")
            reopen()
            holds("it comes up on Home") { tv.pages.top == Page.Home }
            pic("reopened-on-home")
            settings(Group.THIS_TV, "Start screen")
            find("Start screen")
            sees("Home")
            pic("settings-say-home")
        }
        assertTrue("not as asked:\n" + wrong.joinToString("\n"), wrong.isEmpty())
    }

    @Test
    fun i02_profileAndLockScope() = walk("02") {
        part("switch-to-ada") {
            settings(Group.PEOPLE, "Profiles and locks")
            goTo("Ada")
            pic("ada-selected")
            ok()
            goTo("Switch to Ada")
            pic("switch-to-ada")
            ok()
            sees("PIN")
            pic("adas-pad")
            types("9999")
            sees("Incorrect PIN")
            pic("wrong-pin")
            types("1357")
            holds("Ada is on the TV") { tv.hub.value?.boot?.value?.profile?.name == "Ada" }
            pic("ada")
        }
        Hands.onMain { tv.sheets.clear() }
        runBlocking(kotlinx.coroutines.Dispatchers.Main) { assertTrue(hub.choose(hub.boot.value!!.profiles.first { it.name == "Sam" }.id) == null) }
        Hands.until("Sam, and the list") { hub.boot.value?.profile?.name == "Sam" && hub.lineup.value != null }
        val lumen = channel("Lumen")
        part("lock-lumen") {
            guideOn("Lumen")
            held()
            goTo("Lock")
            pic("lock-selected")
            ok()
            sees("Choose a PIN option")
            sees("Set your own PIN or continue with Ada's PIN")
            pic("pin-option")
            goTo("Continue with Ada's PIN", KEYCODE_DPAD_RIGHT, 4)
            pic("continue-selected")
            ok()
            house("Lumen is locked") { phone { changedChannels() }.any { it.card.key == lumen.key && it.edit.locked } }
            pic("locked")
        }
        part("locked-list") {
            Hands.onMain { hub.stale() }
            settings(Group.PEOPLE, "Profiles and locks")
            goTo("Locked channels and groups")
            ok()
            sees("OK removes the lock for everyone")
            goTo("Lumen")
            pic("lumen-highlighted")
            ok()
            SystemClock.sleep(1500)
            if (tv.locks.asks != null) { pic("pad-to-unlock"); types("1357") }
            house("unlocked for everyone") { phone { changedChannels() }.none { it.card.key == lumen.key && it.edit.locked } }
            pic("unlocked")
            ok()
            house("locked again") { phone { changedChannels() }.any { it.card.key == lumen.key && it.edit.locked } }
            pic("locked-again")
            back()
            pic("back")
            ok()
            sees("Lumen")
            pic("reopened")
        }
    }

    @Test
    fun i03_pinLifetime() = walk("03") {
        val two = list.filter { it.plain }.take(2)
        val (a, b) = two
        val free = list.filter { it.plain }[3]
        sam("2468")
        for (c in two) phone { changeChannel(c.key, ChannelChange(locked = true)) }
        Hands.onMain { hub.stale() }
        Hands.until("locked here") { hub.lineup.value?.get(a.key)?.lock == "shut" }

        fun openLocked(c: Card) {
            guideOn(c.title)
            ok()
        }
        fun plays(c: Card) = holds("${c.title} plays", 60_000) { e.state.session?.key == c.key && e.state.shut == null }
        fun choose(minutes: String) {
            settings(Group.PEOPLE, "Profiles and locks")
            goTo("Remember PIN for")
            ok()
            find(minutes)
            pic("choose-$minutes".replace(' ', '-'))
            ok()
            SystemClock.sleep(1500)
            if (tv.locks.asks != null) { pic("rules-want-the-pin"); types("2468"); SystemClock.sleep(1500) }
            pic("chosen-$minutes".replace(' ', '-'))
            back()
        }
        part("ask-every-time") {
            choose("Ask every time")
            settings(Group.PEOPLE, "Profiles and locks")
            SystemClock.sleep(800)
            if ("Lock now" in Hands.words) {
                find("Lock now")
                pic("lock-now")
                ok()
            }
            e.watch(free)
            openLocked(a)
            sees("is locked")
            pic("pad")
            types("2468")
            plays(a)
            e.watch(free)
            openLocked(a)
            sees("is locked")
            pic("asked-again")
            back()
        }
        part("ten-minutes") {
            choose("10 minutes")
            e.watch(free)
            openLocked(a)
            types("2468")
            plays(a)
            e.watch(free)
            Hands.onMain { tv.watch(hub.lineup.value!![b.key]!!) }
            plays(b)
            pic("second-without-pin")
            e.watch(free)
            settings(Group.PEOPLE, "Profiles and locks")
            find("Lock now")
            pic("window-holds")
            ok()
            SystemClock.sleep(1500)
            e.watch(free)
            openLocked(a)
            sees("is locked")
            pic("asked-after-lock-now")
            back()
        }
        part("settings-pin") {
            settings(Group.PEOPLE, "Profiles and locks")
            find("Require a PIN for Settings")
            if (!Hands.onMain { hub.boot.value?.locks?.settings == true }) ok()
            holds("Settings ask") { hub.boot.value?.locks?.settings == true }
            pic("require-for-settings")
            find("Always ask for a PIN in Settings")
            if (!Hands.onMain { tv.settings.now[All.Locks.channelsOnly].let { false } }) Unit
            val had = Hands.onMain { tv.settings.now[All.Locks.channelsOnly] }
            ok()
            holds("the setting changed") { tv.settings.now[All.Locks.channelsOnly] != had }
            pic("always-ask")
            back()
            back()
            // A channel is open with a PIN, and Settings asks all the same.
            e.watch(free)
            openLocked(a)
            if (e.state.shut != null) types("2468")
            plays(a)
            Hands.onMain { tv.only(Page.Home); tv.open(Page.Settings()) }
            sees("Settings are locked", 20_000)
            pic("settings-pad")
            types("2468")
            sees("Profiles and locks")
            pic("settings-open")
            back()
        }
        part("startup-pin") {
            val screen = Hands.onMain { hub.boot.value!!.screen!!.id }
            phone { saveLocks(screen, LockRules(10, true, false)) }
            holds("the TV knows") { hub.boot.value?.locks?.start == true }
            Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0) }
            Hands.onMain { tv.only(Page.Home) }
            reopen()
            holds("the closed page") { tv.pages.top == Page.Closed }
            pic("closed")
            Hands.shell("cmd connectivity airplane-mode enable")
            SystemClock.sleep(4000)
            reopen()
            holds("the closed page without a server") { tv.pages.top == Page.Closed }
            pic("closed-offline")
            online()
            SystemClock.sleep(3000)
            reopen()
            types("2468")
            holds("in again", 40_000) { tv.pages.top != Page.Closed }
            pic("in")
        }
    }

    @Test
    fun i04_guideGroupsAndPreview() = walk("04") {
        part("preview-off") {
            settings(Group.GUIDE, "Show video preview")
            goTo("Show video preview")
            pic("preview-on")
            ok()
            holds("preview off") { !tv.settings.now[All.Guide.window] }
            pic("preview-off")
            back()
            e.guide()
            pic("guide-without-preview")
            ok()
            holds("full screen", 40_000) { tv.pages.top == Page.Watching }
            pic("full-screen")
        }
        part("preview-first") {
            settings(Group.GUIDE, "Show video preview")
            find("Show video preview")
            ok()
            holds("preview on") { tv.settings.now[All.Guide.window] }
            find("Press OK on a live program")
            ok()
            pic("ok-choices")
            find("Preview")
            ok()
            back()
            Hands.onMain { hub.tuner.stop() }
            e.guide()
            down()
            val row = e.desk!!.grid.channel!!
            pic("before-ok")
            ok()
            holds("plays in the corner", 40_000) { tv.pages.top == Page.Guide && e.state.session?.key == row.key }
            pic("previewed")
            ok()
            holds("the second OK fills the screen") { tv.pages.top == Page.Watching }
            pic("filled")
            back()
        }
        part("time-travel") {
            e.guide()
            down(2)
            val name = e.desk!!.grid.channel!!.name
            val at = e.desk!!.grid.here.program?.title
            right(2)
            pic("future-cell")
            expect("moved ahead", e.desk!!.grid.here.program?.title != at)
            back()
            pic("back-to-now")
            expect("Back returns to now", e.desk!!.grid.here.program?.title == at && e.desk!!.grid.channel?.name == name)
            val t0 = e.desk!!.grid.cursor.moment
            e.hold(KEYCODE_DPAD_LEFT, 1200)
            pic("held-left")
            expect("a day back", t0 - e.desk!!.grid.cursor.moment >= 20 * 3600)
            val back = e.desk!!.grid.cursor.moment
            e.hold(KEYCODE_DPAD_RIGHT, 1200)
            pic("held-right")
            expect("a day on", e.desk!!.grid.cursor.moment - back >= 20 * 3600)
            left()
            pic("groups")
            expect("on the groups", e.desk!!.on == On.GROUPS)
            left()
            pic("rail")
            back()
            SystemClock.sleep(600)
            pic("back-from-rail")
            if (e.desk?.on == On.GROUPS) right()
            expect("the original row", e.desk?.grid?.channel?.name == name)
            pic("original-row")
        }
        part("large-nine-rows") {
            Hands.onMain {
                tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.Guide.rows, 9).with(All.Guide.twoLineTitles, true).with(All.Guide.twoLineNames, true).with(All.Guide.numbers, true) }
            }
            e.guide()
            pic("large-both-names-wrapped")
            down(6)
            pic("large-further-down")
            Hands.onMain { tv.settings.choose(All.Guide.names, false) }
            SystemClock.sleep(800)
            pic("large-numbers-only")
        }
    }

    @Test
    fun i05_restoreAProviderGroup() = walk("05") {
        fun menuOfGroups() {
            e.guide()
            left()
            expect("on the groups", e.desk!!.on == On.GROUPS)
            held()
            goTo("Show or hide groups")
            pic("group-menu")
            ok()
            sees("Visible groups on this TV")
        }
        part("off-and-on") {
            menuOfGroups()
            val provider = Hands.onMain { e.room.every.first { it.id.startsWith(PROVIDER_GROUP) } }
            goTo(provider.name)
            pic("provider-on")
            ok()
            holds("off on this TV") { provider.id in tv.settings.now[All.Channels.groupsOff] }
            pic("provider-off")
            ok()
            holds("on again") { provider.id !in tv.settings.now[All.Channels.groupsOff] }
            pic("provider-on-again")
            back()
            pic("back")
            expect("the profile's visibility is left alone", phone { hiddenThings() }.groups.isEmpty())
            menuOfGroups()
            val builtIn = Hands.onMain { e.room.every.first { it.id == "recent" || it.id == "fav" } }
            find(builtIn.name)
            ok()
            holds("built-in off") { builtIn.id in tv.settings.now[All.Channels.groupsOff] }
            pic("built-in-off")
            ok()
            holds("built-in on") { builtIn.id !in tv.settings.now[All.Channels.groupsOff] }
            pic("built-in-on")
            back()
        }
        part("hide-and-restore") {
            e.guide()
            left()
            val provider = Hands.onMain { e.room.groups.first { it.id.startsWith(PROVIDER_GROUP) } }
            toGroup(provider.id)
            pic("on-provider-group")
            held()
            goTo("Hide this group")
            pic("hide-selected")
            ok()
            house("hidden for the profile") { phone { hiddenThings() }.groups.isNotEmpty() }
            pic("hidden")
            settings(Group.CHANNELS, "Hidden channels and groups")
            find("Hidden channels and groups")
            ok()
            sees(provider.name)
            goTo(provider.name)
            pic("in-hidden-list")
            ok()
            house("shown again") { phone { hiddenThings() }.groups.isEmpty() }
            pic("restored")
            back()
        }
        part("refused-read") {
            through { d ->
                phone { hidden(Hands.onMain { e.room.every.first { it.id.startsWith(PROVIDER_GROUP) } }.id, true) }
                d.refuse = Regex("GET /api/hidden.*")
                e.guide()
                left()
                held()
                goTo("Show or hide groups")
                ok()
                sees("Try again")
                pic("refused")
                d.refuse = null
                find("Try again")
                ok()
                sees("Hidden for your profile")
                pic("real-list")
                back()
            }
        }
    }

    @Test
    fun i06_channelEditing() = walk("06") {
        through { d ->
            val a = list.first { it.plain }
            fun edit(what: String) {
                e.hold(KEYCODE_DPAD_CENTER)
                goTo(Menus.EDIT_CHANNEL)
                ok()
                goTo(what)
                pic("menu-$what".replace(' ', '-'))
                ok()
            }
            part("rename") {
                d.refuse = Regex("GET /api/channels/[^?]*(\\?.*)?")
                guideOn(a.title)
                edit("Rename")
                sees("Try again")
                pic("detail-refused")
                d.refuse = null
                find("Try again")
                ok()
                sees("Save")
                pic("after-retry")
                find("Save")
                pic("unchanged-save")
                ok()
                sees("That is the current name")
                pic("unchanged-says")
                Hands.onMain { }
                goTo("Press OK to type", KEYCODE_DPAD_UP, 8)
                ok()
                SystemClock.sleep(800)
                clearField()
                runner.sendStringSync("Morning")
                pic("typed")
                press(KEYCODE_ENTER)
                SystemClock.sleep(800)
                find("Save")
                d.refuse = Regex("PUT /api/channels/.*")
                ok()
                sees("The door says no")
                sees("Morning")
                pic("refused-kept")
                d.refuse = null
                find("Save")
                ok()
                house("renamed") { phone { changedChannels() }.any { it.card.key == a.key && it.edit.name == "Morning" } }
                pic("renamed")
                sees("Undo")
            }
            part("number") {
                SystemClock.sleep(1500)
                e.guide()
                Hands.until("the row") { e.desk!!.grid.channel != null }
                guideOn("Morning")
                edit("Channel number")
                val taken = phone { channel(list.filter { it.plain }[1].key) }.card
                expect("the other channel has a number", taken.number > 0)
                for (c in "${taken.number}") press(KEYCODE_0 + (c - '0'))
                sees(taken.title)
                pic("taken-named")
                back()
            }
            part("logo") {
                guideOn("Morning")
                edit("Logo")
                SystemClock.sleep(3000)
                pic("logos")
                right()
                down()
                pic("a-logo-chosen")
                ok()
                SystemClock.sleep(1500)
                pic("logo-taken")
            }
            part("listing-times") {
                guideOn("Morning")
                edit(Menus.SHIFT_TIMES)
                SystemClock.sleep(2000)
                pic("times")
                right()
                pic("one-step")
                ok()
                SystemClock.sleep(2000)
                pic("shown-in-guide")
                expect("Back returns to the channel", e.desk?.grid?.channel?.key == a.key)
            }
        }
    }

    private fun clearField() {
        press(KEYCODE_MOVE_END)
        repeat(30) { runner.sendKeyDownUpSync(KEYCODE_DEL) }
    }

    @Test
    fun i07_bulkEditingAndLinks() = walk("07") {
        part("bulk") {
            e.guide()
            left()
            val news = Hands.onMain { e.room.groups.first { "news" in it.name.lowercase() } }
            toGroup(news.id)
            pic("news")
            held()
            goTo("Edit multiple channels")
            pic("group-menu")
            ok()
            SystemClock.sleep(2500)
            pic("ticking")
            ok()
            SystemClock.sleep(600)
            down()
            ok()
            SystemClock.sleep(600)
            pic("two-ticked")
            held()
            SystemClock.sleep(800)
            pic("count-scope-action")
            sees("2")
            back()
            pic("back-once")
            back()
            pic("guide-intact")
            expect("the guide is there", tv.pages.top == Page.Guide)
        }
        part("settings-links") {
            settings(Group.CHANNELS, "Edit multiple channels")
            goTo("Edit multiple channels")
            pic("help")
            ok()
            sees("Scan")
            pic("code")
            val help = Hands.words
            expect("the code and the help name the bulk editor: $help", "channels" in help.lowercase())
            back()
            find("Import favorites from another app")
            pic("import-selected")
            ok()
            sees("Scan")
            pic("import-destination")
            back()
        }
    }

    @Test
    fun i08_clockAgreement() = walk("08") {
        val marigold = "Marigold"
        fun schedule(hour: Int, minute: Int, pm: Boolean, repeat: String?, tag: String) {
            page(Page.Recordings, "Recordings")
            toSchedule()
            ok()
            goTo("Channel")
            ok()
            find(marigold)
            ok()
            goTo("Start time")
            ok()
            Hands.focusOn("Hour")
            val to = { code: Int, what: () -> Boolean -> var n = 0; while (!what() && n++ < 70) press(code) }
            to(KEYCODE_DPAD_UP) { Regex("\\b$hour:").containsMatchIn(Hands.focused) }
            right()
            to(KEYCODE_DPAD_UP) { ":%02d".format(minute) in Hands.focused }
            right()
            if (("PM" in Hands.focused) != pm) up()
            pic("$tag-time")
            ok()
            sees("%d:%02d".format(hour, minute))
            goTo("Repeat")
            ok()
            if (repeat != null) { find(repeat); ok() } else { find("Never"); ok() }
            pic("$tag-preview")
            find("Schedule recording")
            ok()
        }
        part("weekdays-6-15") {
            schedule(6, 15, true, "Weekdays", "six")
            holds("a rule by the clock") { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
            pic("six-notice")
            SystemClock.sleep(1500)
            page(Page.Recordings, "Upcoming")
            sees("6:15")
            sees("7:15 PM")
            pic("six-upcoming")
            find("By the clock")
        }
        part("details-and-reopened") {
            val rule = phone { series() }.single()
            expect("the house keeps it on its own clock: ${rule.rule.at}", rule.rule.at.isNotEmpty())
            page(Page.Recordings, "Upcoming")
            find("Marigold")
            pic("selected-details")
            held()
            find("Change times")
            ok()
            SystemClock.sleep(800)
            pic("reopened-form")
            sees("6:15 PM")
            back()
        }
        part("near-midnight") {
            for (s in phone { series() }) phone { endSeries(s.id) }
            for (r in phone { recordings() }) phone { removeRecording(r.id) }
            schedule(11, 45, true, "Weekdays", "midnight")
            holds("a rule by the clock") { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
            val first = tv.keeping.series.single().coming.first().start
            expect("at 11:45 PM on this TV", says.clock(first) == "11:45 PM")
            pic("midnight-notice")
            page(Page.Recordings, "Upcoming")
            sees("11:45 PM")
            sees("12:45 AM")
            pic("midnight-upcoming")
        }
        part("24-hour") {
            settings(Group.LOOK, "Appearance")
            find("24-hour clock")
            ok()
            pic("24-on")
            back()
            page(Page.Recordings, "Upcoming")
            sees("23:45")
            sees("00:45")
            pic("24-upcoming")
        }
    }

    @Test
    fun i09_ruleIdentityAndRecordingLifecycle() = walk("09") {
        val a = list.first { it.plain }
        phone { addSeries(SeriesRule(a.key, "By The Clock", nights = listOf(1, 2), at = "15:00", minutes = 60)) }
        part("never-and-last-day") {
            page(Page.Recordings, "Recordings")
            Hands.until("the rule is known") { tv.keeping.kept()?.shows?.size == 1 }
            goTo("Next ")
            pic("rule-row")
            held()
            goTo("Edit recording rule")
            ok()
            goTo("Repeat")
            ok()
            notSees("Never")
            pic("days-only")
            goTo("Monday")
            ok()
            goTo("Tuesday")
            ok()
            sees("Choose at least one day")
            pic("last-day-stays")
            back()
            goTo("Save")
            ok()
            SystemClock.sleep(1500)
            pic("saved")
            back()
            page(Page.Recordings, "Recordings")
            pic("series-reopened")
            expect("one rule, and no recording beside it", phone { series() }.size == 1 && phone { recordings() }.count { it.series == 0L } == 0)
            tab("One-time")
            SystemClock.sleep(800)
            pic("one-time-tab")
        }
        for (s in phone { series() }) phone { endSeries(s.id) }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        val r = phone { record(RecordRequest(a.key, 0, now + 1800, "Running Test", fromReel = true)) }
        house("it has a picture", 60_000) { phone { recordings() }.first { it.id == r.id }.since > 0 }
        part("stop-and-keep") {
            page(Page.Recordings, "Recording now")
            goTo("Running Test")
            held()
            goTo("Stop and keep")
            pic("stop-selected")
            ok()
            sees("Keep recording")
            pic("confirm")
            answer("Keep recording")
            ok()
            SystemClock.sleep(1500)
            pic("continues")
            expect("it continues", phone { recordings() }.first { it.id == r.id }.state == "recording")
            goTo("Running Test")
            held()
            goTo("Stop and keep")
            ok()
            answer("Stop and keep")
            pic("confirm-stop")
            ok()
            house("only the recorded part") { phone { recordings() }.filter { it.card.title == "Running Test" }.singleOrNull()?.state in setOf("done", "partial") }
            SystemClock.sleep(1500)
            pic("stopped")
            held()
            sees("Play")
            pic("its-menu")
            back()
        }
    }

    @Test
    fun i10_overlapAndPriority() = walk("10") {
        val cards = list.filter { it.plain }
        val guide = phone { guide("mine", limit = 100) }.channels
        val without = cards.filter { c -> guide.firstOrNull { it.key == c.key }?.catchup == 0 }.take(2)
        val with = cards.filter { c -> (guide.firstOrNull { it.key == c.key }?.catchup ?: 0) > 0 }.take(2)
        var first: LongRange? = null
        fun recordNext(c: Card, tag: String) {
            guideOn(c.title)
            right()
            // The second is the program of its channel that runs at the time of the first, so that the two overlap.
            first?.let { had ->
                for (n in 0 until 12) if ((e.desk!!.grid.here.program?.stop ?: 0) <= had.first + 60) right() else break
                if ((e.desk!!.grid.here.program?.start ?: 0) >= had.last - 60) left()
            }
            val p = e.desk!!.grid.here.program
            first = if (first == null && p != null) p.start..p.stop else null
            pic("$tag-program")
            held()
            goTo("Record")
            ok()
            SystemClock.sleep(1500)
            pic("$tag-notice")
            note("program ${p?.title} ${p?.start?.let(says::clock)} to ${p?.stop?.let(says::clock)}: ${Hands.words.take(500)}")
            if (tv.sheets.any) { answer("OK"); ok() }
        }
        part("without-catch-up") {
            recordNext(without[0], "first")
            recordNext(without[1], "second")
            page(Page.Recordings, "Upcoming")
            pic("upcoming")
            val second = phone { recordings() }.maxBy { it.id }
            find(second.card.title)
            pic("second-details")
            note("details: ${Hands.words}")
            expect("the second says which wins", "has priority" in Hands.words || "Only one" in Hands.words || "Overlaps" in Hands.words)
            ok()
            find("Record even if someone is watching")
            pic("priority-selected")
            sees("Stops what viewers")
            back()
            expect("Back leaves priority unchanged", phone { recordings() }.first { it.id == second.id }.must.not())
            pic("after-back")
        }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        part("with-catch-up") {
            recordNext(with[0], "catch-first")
            recordNext(with[1], "catch-second")
            page(Page.Recordings, "Upcoming")
            find(phone { recordings() }.maxBy { it.id }.card.title)
            pic("catch-details")
            note("details: ${Hands.words}")
        }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        part("future-event") {
            page(Page.Events, "Events")
            SystemClock.sleep(2000)
            down(2)
            pic("event-selected")
            held()
            goTo("Record")
            pic("event-record")
            ok()
            SystemClock.sleep(1500)
            pic("event-notice")
            if (tv.sheets.any) back()
        }
        part("custom-schedule") {
            page(Page.Recordings, "Recordings")
            toSchedule()
            ok()
            goTo("Channel")
            ok()
            find(without[1].title)
            ok()
            find("Record even if someone is watching")
            pic("form-priority")
            sees("Stops what viewers")
            back()
        }
    }

    @Test
    fun i11_reminderPersistence() = walk("11") {
        through { d ->
            fun form() {
                settings(Group.RECORDINGS, "Set a custom reminder")
                find("Set a custom reminder")
                ok()
                sees("Set reminder")
            }
            part("in-the-past") {
                form()
                goTo("Channel")
                ok()
                find(list.first { it.plain }.title)
                ok()
                goTo("Time")
                pic("time-row")
                ok()
                Hands.focusOn("Hour")
                right()
                repeat(20) { down() }
                pic("twenty-minutes-ago")
                ok()
                SystemClock.sleep(800)
                pic("needs-correction")
                sees("already passed")
                back()
                back()
            }
            part("inside-the-lead") {
                form()
                goTo("Time")
                ok()
                right()
                up(3)
                ok()
                pic("three-minutes-ahead")
                goTo("Set reminder")
                pic("save-selected")
                ok()
                SystemClock.sleep(1500)
                pic("alert-time")
                expect("an alert time that is possible is said: ${Hands.words}", "remind" in Hands.words.lowercase())
            }
            for (r in phone { reminders() }) phone { forgetReminder(r.key) }
            part("refused-and-accepted") {
                d.refuse = Regex("PUT /api/reminders/.*Refused.*")
                val (a, b) = list.filter { it.plain }.take(2)
                d.refuse = Regex("PUT /api/reminders/${Regex.escape(android.net.Uri.encode(a.key, ":"))}.*|PUT /api/reminders/${Regex.escape(a.key)}.*")
                val at = now + 3 * 3600
                Hands.onMain { tv.only(Page.Home); tv.keeping.remind(a.key, at, "Refused One") }
                Hands.onMain { tv.keeping.remind(b.key, at, "Accepted One") }
                sees("The door says no")
                pic("one-refused")
                d.refuse = null
                SystemClock.sleep(1000)
                enter("http://127.0.0.1:${d.port}")
                house("only the accepted one") { phone { reminders() }.map { it.title } == listOf("Accepted One") }
                page(Page.MyList, "Upcoming reminders")
                pic("after-reopening")
                notSees("Refused One")
                sees("Accepted One")
            }
            for (r in phone { reminders() }) phone { forgetReminder(r.key) }
            part("guide-and-cancel") {
                guideOn(list.first { it.plain }.title)
                right(2)
                held()
                goTo("Remind me")
                pic("remind-selected")
                ok()
                house("one reminder") { phone { reminders() }.size == 1 }
                pic("reminded")
                SystemClock.sleep(1000)
                held()
                goTo("Cancel reminder")
                pic("cancel-selected")
                ok()
                sees("Undo")
                pic("cancelled")
                press(KEYCODE_DPAD_DOWN)
                pic("on-undo")
                ok()
                house("exactly one survives") { phone { reminders() }.size == 1 }
                pic("undone")
            }
        }
    }

    @Test
    fun i12_reminderWhileASmallPictureStays() = walk("12") {
        Hands.shell("appops set ${app.packageName} SYSTEM_ALERT_WINDOW allow")
        val lumen = channel("Lumen")
        val marigold = channel("Marigold")
        fun soon(tag: String) = (now + 75).let { at -> phone { remind(tallylamp.core.guide.Marks.key(marigold.key, at), tallylamp.core.wire.ReminderRequest(marigold.key, at, "Due Now $tag", 0)) } }
        fun leftWith(tag: String): Boolean {
            Hands.onMain { tv.settings.choose(All.ThisTv.corner, true) }
            Hands.onMain { hub.tuner.stop() }
            e.watch(lumen)
            soon(tag)
            SystemClock.sleep(2000)
            home()
            SystemClock.sleep(3000)
            pic("$tag-small-picture")
            return runCatching { Hands.until("the card", 120_000) { tv.reminders.card != null } }.isSuccess
        }
        part("card") {
            expect("the card came", leftWith("a"))
            SystemClock.sleep(2000)
            pic("card-2s")
            SystemClock.sleep(3000)
            pic("card-5s")
            right()
            pic("on-dismiss")
            ok()
            SystemClock.sleep(2000)
            pic("dismissed")
            expect("the other app is left alone", !tv.isShown)
        }
        part("watch") {
            phone { reminders() }.forEach { phone { forgetReminder(it.key) } }
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("back") { tv.isShown }
            expect("the card came again", leftWith("b"))
            SystemClock.sleep(1500)
            pic("card-watch")
            ok()
            holds("full video again", 40_000) { tv.isShown && e.state.session?.key == marigold.key }
            pic("watching")
        }
        part("back-and-at-start") {
            phone { reminders() }.forEach { phone { forgetReminder(it.key) } }
            expect("the card came a third time", leftWith("c"))
            back()
            SystemClock.sleep(1500)
            pic("after-back")
            note("Back on the card: shown=${tv.isShown}")
        }
    }

    @Test
    fun i13_exactWatchedUndo() = walk("13") {
        val show = film("Masquerade and Orchard")
        Hands.eventually("its episodes") { phone { title(show.key) }.seasons.isNotEmpty() }
        fun page() = phone { title(show.key) }
        fun seen() = page().seasons.flatMap { it.episodes }.filter { it.seen }.map { it.key }.sorted()
        phone { seen(show.key, false) }
        val s1 = page().seasons.first { it.number == 1 }
        val pilot = s1.episodes.first()
        val dinner = s1.episodes.firstOrNull { "Dinner" in it.name } ?: s1.episodes[1]
        note("season 1: ${s1.episodes.map { it.name }}")
        fun open() {
            page(Page.Title(show.key), show.title)
            Hands.until("episodes", 30_000) { "S1 E" in Hands.words || "Season 1" in Hands.words }
        }
        part("pilot") {
            open()
            Hands.walk(KEYCODE_DPAD_DOWN, "S1 E", most = 3)
            held()
            goTo("Mark as watched")
            pic("pilot-menu")
            ok()
            house("pilot seen") { pilot.key in seen() }
            pic("pilot-seen")
        }
        part("dinner-partly") {
            Hands.onMain { tv.watch(Card(key = dinner.key, kind = "episode", title = dinner.name)) }
            Hands.until("plays", 60_000) { e.state.session?.key == dinner.key }
            SystemClock.sleep(3000)
            press(KEYCODE_MEDIA_FAST_FORWARD, KEYCODE_MEDIA_FAST_FORWARD)
            SystemClock.sleep(6000)
            pic("dinner-playing")
            back()
            back()
            SystemClock.sleep(3000)
        }
        val before = page().seasons.flatMap { it.episodes }.first { it.key == dinner.key }.progress?.pos
        note("The Dinner stands at $before")
        fun whole(line: String, tag: String) {
            open()
            goTo("Season 1", KEYCODE_DPAD_DOWN, 4)
            held()
            goTo(line)
            pic("$tag-menu")
            ok()
            house("$tag marked") { seen().size > 1 }
            pic("$tag-marked")
            sees("Undo")
            press(KEYCODE_DPAD_DOWN)
            pic("$tag-on-undo")
            Hands.focusOn("Undo")
            ok()
            house("$tag: Pilot alone is watched: ${seen()}") { seen() == listOf(pilot.key) }
            val after = page().seasons.flatMap { it.episodes }.first { it.key == dinner.key }.progress?.pos
            expect("$tag: The Dinner resumes where it was ($before, now $after)", after == before)
            open()
            pic("$tag-reopened")
        }
        part("whole-show") { whole("Mark the whole show as watched", "show") }
        part("season") {
            val others = page().seasons.filter { it.number != 1 }.flatMap { it.episodes }.filter { it.seen }.map { it.key }
            whole("Mark season 1 as watched", "season")
            expect("another season is unchanged", page().seasons.filter { it.number != 1 }.flatMap { it.episodes }.filter { it.seen }.map { it.key } == others)
        }
    }

    @Test
    fun i14_focusedUndoAndFailedWrites() = walk("14") {
        through { d ->
            val kingdom = film("The Kingdom")
            fun toKingdom() {
                page(Page.Search(words = "The Kingdom", titles = true), "The Kingdom")
                SystemClock.sleep(1500)
                find("The Kingdom")
            }
            part("delayed-refusal") {
                phone { seen(kingdom.key, false) }
                toKingdom()
                held()
                goTo("Mark as watched")
                pic("menu")
                d.refuse = Regex("PUT /api/seen/.*|POST /api/seen.*|PUT /api/seen.*")
                ok()
                down()
                pic("on-undo-or-pending")
                sees("The door says no")
                pic("warning")
                SystemClock.sleep(9000)
                pic("warning-expired")
                expect("the warning is gone", "The door says no" !in Hands.words)
                expect("selection is on that poster: ${Hands.ringOn}", "The Kingdom" in Hands.ringOn)
                val was = Hands.ringOn
                right()
                pic("one-right")
                expect("Right moves one poster", Hands.ringOn != was && Hands.ringOn.isNotEmpty())
                d.refuse = null
            }
            part("success-and-notice") {
                toKingdom()
                held()
                goTo("Mark as watched")
                ok()
                sees("Undo")
                down()
                Hands.focusOn("Undo")
                pic("on-undo")
                Hands.onMain { tv.notices.say("Another message arrives.") }
                SystemClock.sleep(1000)
                pic("another-notice")
                expect("something is selected: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
                SystemClock.sleep(8000)
                pic("after")
                phone { seen(kingdom.key, false) }
            }
            part("watchlist-refused") {
                val t = film("Honest Reef: Both Sides")
                phone { watchlist(t.key, false) }
                page(Page.Title(t.key), t.title)
                d.refuse = Regex("PUT /api/watchlist/.*")
                goTo("Watchlist", KEYCODE_DPAD_RIGHT, 8)
                pic("add-selected")
                ok()
                sees("The door says no")
                pic("refused")
                d.refuse = null
                SystemClock.sleep(2000)
                goTo("Watchlist", KEYCODE_DPAD_RIGHT, 8)
                ok()
                sees("Added")
                pic("added")
                house("only the accepted try") { phone { library() }.watchlist.map { it.key } == listOf(t.key) }
                back()
                page(Page.MyList, "Watchlist")
                sees(t.title)
                pic("reopened")
            }
        }
    }

    /** Settings at [g], with the ring on the row that says [row]: from the list of parts, where the ring comes to the first time, by Right. */
    private fun c_settings(g: Group, row: String) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.open(Page.Settings(g.name)) }
        Hands.until("Settings", 40_000) { tv.pages.top is Page.Settings && Hands.ringOn.isNotEmpty() }
        SystemClock.sleep(700)
        if (Hands.ringOn.startsWith(g.label)) {
            right()
            Hands.until("the ring is in ${g.label}", 40_000) { !Hands.ringOn.startsWith(g.label) }
        }
        find(row)
    }

    /** The picture with nothing over it. */
    private fun c_alone() {
        Hands.onMain { tv.sheets.clear(); tv.watch.gone() }
        Hands.until("nothing over the picture") { tv.watch.over.shows == Shows.NOTHING }
        SystemClock.sleep(600)
    }

    /** Waits for what a walk is about to picture, and writes down when it does not come. */
    private fun c_until(what: String, ms: Long = 40_000, ok: () -> Boolean) = holds(what, ms, ok)

    @Test
    fun i15_emptyPlayerControls() = walk("15") {
        val every = tallylamp.core.settings.MenuButton.entries.map { it.id }
        fun noTiles() = Settings().with(All.Banner.guideButton, false).with(All.Banner.historyButton, false)
        fun bar() = tv.watch.over.shows == Shows.BAR

        /** OK and a held OK over the picture, and the arrows, OK and Back after them: something is selected at every step. */
        fun tries(tag: String, restore: Boolean) {
            c_alone()
            ok()
            c_until("$tag: OK brings the controls") { bar() }
            SystemClock.sleep(600)
            pic("$tag-ok")
            expect("$tag: OK leaves a button selected: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
            back()
            c_alone()
            held()
            c_until("$tag: a held OK brings the controls") { bar() }
            SystemClock.sleep(600)
            pic("$tag-hold-ok")
            val first = Hands.ringOn
            expect("$tag: a held OK leaves something selected: '$first'", first.isNotEmpty())
            if (restore) expect("$tag: it is the way back to the buttons: '$first'", "Customize player controls" in first)
            up()
            SystemClock.sleep(600)
            pic("$tag-up")
            expect("$tag: Up leads to another button: '$first' then '${Hands.ringOn}'", Hands.ringOn.isNotEmpty() && Hands.ringOn != first)
            down()
            SystemClock.sleep(600)
            pic("$tag-down")
            expect("$tag: Down leads back: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
        }

        part("first-channel") {
            phone { forgetAllHistory() }
            Hands.onMain { hub.tuner.stop(); repeat(12) { tallylamp.core.watch.recentsOf(e.state).forEach { hub.tuner.forgetRecent(it.key) } } }
            c_settings(Group.BANNER, "Show Guide in recent channels")
            pic("guide-tile-on")
            ok()
            goTo("Show History in recent channels")
            ok()
            c_until("both off") { !tv.settings.now[All.Banner.guideButton] && !tv.settings.now[All.Banner.historyButton] }
            pic("both-off")
            back()
            back()
            Hands.onMain { hub.tuner.stop() }
            e.watch(list.first { it.plain })
            expect("no channel was on before this one", Hands.onMain { tallylamp.core.watch.recentsOf(e.state).isEmpty() })
            c_alone()
            pic("first-before-ok")
            ok()
            c_until("OK brings the controls") { bar() }
            SystemClock.sleep(600)
            pic("first-ok")
            expect("a usable button stands in the place of the empty row: '${Hands.ringOn}'", Hands.ringOn.startsWith("Pause"))
            ok()
            c_until("it pauses") { e.state.paused }
            SystemClock.sleep(800)
            pic("first-paused")
            ok()
            c_until("and goes on") { !e.state.paused }
            back()
            SystemClock.sleep(600)
            pic("first-after-back")
            expect("Back leaves the picture alone", tv.watch.over.shows == Shows.NOTHING && tv.pages.top == Page.Watching)
        }

        part("all-buttons-off") {
            c_settings(Group.BANNER, "Customize player controls")
            pic("customize-row")
            ok()
            sees("Press OK to show or hide one")
            SystemClock.sleep(800)
            pic("list-top")
            val order = Hands.onMain { tallylamp.core.watch.ordered(tv.settings.now[All.Banner.buttons]).map { it.id } }
            for ((i, id) in order.withIndex()) {
                if (Hands.onMain { id !in tv.settings.now[All.Banner.buttonsOff] }) ok()
                if (i < order.lastIndex) down()
            }
            c_until("every button is left out") { tv.settings.now[All.Banner.buttonsOff].containsAll(every) }
            SystemClock.sleep(600)
            pic("all-off")
            back()
            SystemClock.sleep(800)
            pic("row-says-none")
            back()
            back()
            Hands.onMain { hub.tuner.stop() }
            e.watch(list.first { it.plain })
            tries("none-left", restore = true)
            ok()
            sees("Choose the buttons to show during playback")
            SystemClock.sleep(600)
            pic("restore-sheet")
            expect("the list has the ring: '${Hands.ringOn}'", Hands.ringOn.startsWith("Search"))
            back()
            SystemClock.sleep(800)
            pic("restore-back")
            expect("Back returns to the button that opened it: '${Hands.ringOn}'", "Customize player controls" in Hands.ringOn)
            back()
            SystemClock.sleep(600)
            pic("none-left-back")
            expect("Back leaves the picture alone", tv.watch.over.shows == Shows.NOTHING && tv.pages.top == Page.Watching)
        }

        part("reinstate") {
            // With the remote, all the way: one button back from the bar, then the others by "Reset to default".
            c_alone()
            held()
            c_until("the restore button") { "Customize player controls" in Hands.ringOn }
            ok()
            sees("Choose the buttons to show during playback")
            ok()
            c_until("Search is shown again") { "search" !in tv.settings.now[All.Banner.buttonsOff] }
            SystemClock.sleep(600)
            pic("one-on-again")
            back()
            SystemClock.sleep(800)
            pic("one-button")
            expect("the one button has the ring: '${Hands.ringOn}'", Hands.ringOn.startsWith("Search"))
            held()
            sees("Reset to default")
            SystemClock.sleep(600)
            pic("button-menu")
            goTo("Reset to default")
            pic("reset-selected")
            ok()
            c_until("all of them are back") { tv.settings.now[All.Banner.buttonsOff] == All.Banner.buttonsOff.default }
            SystemClock.sleep(800)
            pic("buttons-back")
            back()
            for (row in listOf("Show Guide in recent channels", "Show History in recent channels")) {
                c_settings(Group.BANNER, row)
                held()
                sees("Reset this setting")
                goTo("Reset this setting")
                ok()
                SystemClock.sleep(600)
            }
            c_until("both tiles are back") { tv.settings.now[All.Banner.guideButton] && tv.settings.now[All.Banner.historyButton] }
            pic("tiles-back")
            back()
            back()
        }

        part("movie") {
            val film = phone { browse("films", mapOf("sort" to "title")) }.cards.first { "4K" !in it.badges && !it.seen }
            fun plays() {
                Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop(); tv.watch(tallylamp.core.wire.Target(film.key, at = 0.0)) }
                e.plays("the movie", film.key)
            }
            plays()
            tries("movie", restore = false)
            back()
            Hands.onMain { tv.settings.change { noTiles().with(All.Banner.buttonsOff, every) } }
            plays()
            c_alone()
            ok()
            c_until("OK brings the controls") { bar() }
            SystemClock.sleep(600)
            pic("movie-none-ok")
            expect("something is selected: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
            back()
            c_alone()
            held()
            c_until("a held OK brings the controls") { bar() }
            SystemClock.sleep(600)
            pic("movie-none-hold-ok")
            expect("the way back to the buttons has the ring: '${Hands.ringOn}'", "Customize player controls" in Hands.ringOn)
            up()
            SystemClock.sleep(500)
            pic("movie-none-up")
            expect("Up leads to a button: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
            down()
            ok()
            sees("Choose the buttons to show during playback")
            pic("movie-none-restore")
            back()
            back()
            expect("Back leaves the movie alone", tv.watch.over.shows == Shows.NOTHING && tv.pages.top == Page.Watching)
            Hands.onMain { tv.settings.change { Settings() } }
        }

        part("child") {
            val grown = hub.boot.value!!.profile!!
            sam("2468")
            val kid = phone { boot() }.profiles.firstOrNull { it.kind == "kid" } ?: phone { addPerson(ProfileRequest("Mila", "kid", sees = "family")) }
            try {
                Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
                runBlocking(kotlinx.coroutines.Dispatchers.Main) { assertTrue(hub.choose(kid.id) == null) }
                Hands.until("the child's list", 60_000) { hub.boot.value?.profile?.kind == "kid" && hub.lineup.value != null }
                val first = Hands.onMain { hub.lineup.value!!.first()!! }
                e.watch(first)
                tries("child", restore = false)
                // What a held OK offers on a button changes this TV: a child gets the program instead.
                held()
                c_until("a sheet") { tv.sheets.any }
                SystemClock.sleep(900)
                pic("child-held-on-a-button")
                notSees("Move button")
                notSees("Reset to default")
                back()
                back()
                // What a grown-up left out on this TV is left out for a child too, who cannot put it back.
                runBlocking(kotlinx.coroutines.Dispatchers.Main) { assertTrue(hub.choose(grown.id, "2468") == null) }
                Hands.until("Sam again", 60_000) { hub.boot.value?.profile?.id == grown.id }
                Hands.onMain { tv.answeredWho(); tv.settings.change { noTiles().with(All.Banner.buttonsOff, every) } }
                runBlocking(kotlinx.coroutines.Dispatchers.Main) { assertTrue(hub.choose(kid.id) == null) }
                Hands.until("the child again", 60_000) { hub.boot.value?.profile?.kind == "kid" && hub.lineup.value != null }
                Hands.onMain { tv.answeredWho(); tv.only(Page.Home) }
                e.watch(first)
                c_alone()
                ok()
                c_until("OK brings the controls") { bar() }
                SystemClock.sleep(600)
                pic("child-none-ok")
                expect("child: OK leaves a button selected: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
                back()
                c_alone()
                held()
                c_until("a held OK brings the controls") { bar() }
                SystemClock.sleep(600)
                pic("child-none-hold-ok")
                expect("child: a button that does something is selected: '${Hands.ringOn}'", Hands.ringOn.startsWith("Pause"))
                down(3)
                up()
                down()
                SystemClock.sleep(500)
                pic("child-none-down")
                expect("child: still selected: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
                notSees("Customize player controls")
                back()
            } finally {
                Hands.onMain { tv.sheets.clear(); hub.tuner.stop() }
                runBlocking(kotlinx.coroutines.Dispatchers.Main) { hub.choose(grown.id, "2468") }
                Hands.until("Sam is on the TV again", 60_000) { hub.boot.value?.profile?.id == grown.id }
                Hands.onMain { tv.answeredWho(); tv.settings.change { Settings() } }
                phone { savePerson(kid.id, ProfileRequest(kid.name, "adult", kid.color, "2468")) } // no child is left, so Sam needs no PIN
                phone { savePerson(grown.id, ProfileRequest(grown.name, grown.kind, grown.color, "", grown.sees)) }
            }
        }
    }

    @Test
    fun i16_overlays() = walk("16") {
        val lumen = channel("Lumen")
        fun facts() = tv.settings.now[All.About.facts]

        /** Statistics on by its button, then the lists beside it, and back out one level at a time. */
        fun statistics(tag: String) {
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home) }
            e.watch(lumen)
            c_alone()
            held()
            bar("Playback statistics")
            pic("$tag-statistics-button")
            ok()
            c_until("$tag: statistics on") { facts() }
            SystemClock.sleep(2500)
            pic("$tag-statistics-on")
            if (tv.watch.over.shows == Shows.BAR) {
                back()
                SystemClock.sleep(1000)
                pic("$tag-statistics-alone")
            }
            left()
            c_until("$tag: Left opens the channels") { tv.watch.list != null }
            SystemClock.sleep(2500)
            pic("$tag-channels")
            right()
            SystemClock.sleep(3500)
            pic("$tag-schedule")
            for (n in 1..4) {
                up()
                SystemClock.sleep(1200)
                pic("$tag-up-$n")
                expect("$tag: up $n: something is selected", tv.watch.list != null && e.desk?.let { d -> d.on == On.PROGRAMS && d.programs.days?.all?.isNotEmpty() == true } == true)
            }
            var n = 0
            while (tv.watch.list != null && n < 4) {
                n++
                back()
                SystemClock.sleep(1500)
                pic("$tag-back-$n")
            }
            expect("$tag: back on the picture after $n", tv.watch.list == null && tv.pages.top == Page.Watching)
        }
        part("normal") { statistics("normal") }
        part("large") {
            Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.Look.over, tallylamp.core.settings.SeeThrough.MOST) } }
            statistics("large")
        }

        /** The words of a notice stand clear of the sheet's foot and of the button under the ring. */
        fun clear(tag: String, says: String, notice: android.graphics.Rect? = Hands.where(says)) {
            val button = Hands.where("Set reminder")
            note("$tag: the notice at $notice, the button at $button")
            expect("$tag: the notice is on the screen", notice != null)
            expect("$tag: the notice does not cover the button", notice != null && button != null && !android.graphics.Rect.intersects(notice, button))
        }

        part("notice-over-sheet") {
            Hands.onMain { tv.settings.change { Settings() } }
            val p = list.first { it.plain }
            guideOn(p.title)
            press(KEYCODE_DPAD_RIGHT)
            SystemClock.sleep(600)
            held()
            sees("Record")
            goTo("Record")
            pic("record-selected")
            ok()
            // Immediately: the form is opened by a call, for the keys through the menu take longer than the words stay.
            Hands.onMain { tv.keeping.remindAt(p) }
            sees("Set a custom reminder")
            pic("notice-over-sheet")
            goTo("Set reminder")
            val says = Hands.onMain { tv.notices.now?.say }
            note("notice now: $says")
            val at = says?.let { Hands.where(it) } // before the picture: the words leave after a few seconds
            pic("footer-focused")
            if (at != null) clear("after recording", says, at) else note("the words of the recording had left before the ring reached the foot")
            Hands.onMain { tv.notices.say("Recording saved: ${p.title}. You find it under Recordings.", tallylamp.tv.kit.Notices.Kind.GOOD) }
            SystemClock.sleep(900)
            pic("saved-notice-over-foot")
            clear("short notice", "Recording saved")
        }
        part("long-failure") {
            val long = "Your server didn't answer in time, so nothing was saved. Check the connection to your server and try the same thing again in a moment."
            Hands.onMain { tv.notices.say(long, tallylamp.tv.kit.Notices.Kind.WARN) }
            SystemClock.sleep(900)
            pic("long-warning-over-sheet")
            clear("long warning", "didn't answer in time")
            expect("the ring stays on the button: '${Hands.ringOn}'", "Set reminder" in Hands.ringOn)
            expect("nothing is cut: ${Hands.cut}", Hands.cut.none { it in long })
        }
    }

    @Test
    fun i17_resetIsolation() = walk("17") {
        part("reset-and-change") {
            settings(Group.GUIDE, "Show channel numbers")
            goTo("Show channel numbers")
            ok()
            holds("on") { tv.settings.now[All.Guide.numbers] }
            held()
            Hands.focusOn("Reset this setting")
            pic("reset-selected")
            ok()
            holds("reset") { !tv.settings.now[All.Guide.numbers] }
            pic("reset")
            goTo("Show video preview", KEYCODE_DPAD_UP, 20)
            ok()
            holds("preview off") { !tv.settings.now[All.Guide.window] }
            press(KEYCODE_DPAD_DOWN)
            pic("on-undo")
            Hands.focusOn("Undo")
            ok()
            holds("both as they should be") { tv.settings.now[All.Guide.numbers] && !tv.settings.now[All.Guide.window] }
            pic("undone")
            back()
            settings(Group.GUIDE, "Show channel numbers")
            pic("reopened")
        }
        part("shape-of-one-title") {
            val movie = phone { browse("films") }.cards.first()
            Hands.onMain { tv.settings.choose(All.Picture.shape, tallylamp.core.settings.PictureShape.ZOOM, movie.key) }
            settings(Group.PICTURE, "Aspect ratio")
            goTo("Aspect ratio")
            held()
            SystemClock.sleep(800)
            pic("general-shape-held")
            sees("1")
            find("Reset")
            ok()
            SystemClock.sleep(800)
            pic("reset-shape")
            sees("Undo")
        }
    }

    @Test
    fun i18_presetAndRemapping() = walk("18") {
        val before = Hands.onMain { tv.settings.now.entries.toMap() }
        val history = tallylamp.core.keys.KeyPreset.TIVIMATE

        /** A short press of one of the remote's buttons for [a] over the picture, and what is selected then. */
        fun rewindDoes(a: String, line: String, tag: String) {
            c_settings(Group.REMOTE, "Customize remote buttons")
            ok()
            Hands.sees("Remote buttons")
            SystemClock.sleep(600)
            goTo("Rewind", KEYCODE_DPAD_DOWN, 20)
            pic("$tag-rewind-row")
            ok()
            sees("Press OK to choose another action")
            goTo("Short press", KEYCODE_DPAD_DOWN, 3)
            pic("$tag-short-press")
            ok()
            SystemClock.sleep(600)
            find(line)
            pic("$tag-chosen")
            ok()
            c_until("Rewind is $line now") { tv.settings.now.keys.action(tallylamp.core.keys.Place.WATCHING, tallylamp.core.keys.Key.REWIND, tallylamp.core.keys.Press.SHORT)?.id == a }
            SystemClock.sleep(600)
            pic("$tag-row-after")
            back()
            back()
            back()
        }

        /** Rewind during playback: the sheet, with the ring in it. */
        fun rewind(tag: String, expected: String, also: () -> Unit = {}) {
            c_alone()
            press(KEYCODE_MEDIA_REWIND)
            c_until("$tag: a sheet opens") { tv.sheets.any }
            SystemClock.sleep(1800)
            pic("$tag-pressed")
            expect("$tag: the ring is on '$expected': '${Hands.ringOn}'", expected in Hands.ringOn)
            note("$tag words: ${Hands.words.take(500)}")
            also()
            back()
            c_until("$tag: Back closes it") { !tv.sheets.any }
            SystemClock.sleep(600)
            pic("$tag-back")
            expect("$tag: Back returns to the picture", tv.pages.top == Page.Watching && tv.watch.list == null)
        }

        part("cancel") {
            c_settings(Group.REMOTE, "Buttons as in TiviMate")
            pic("preset-selected")
            ok()
            sees("Change buttons")
            pic("diff")
            goTo("Cancel", KEYCODE_DPAD_RIGHT, 3)
            pic("cancel-selected")
            ok()
            SystemClock.sleep(800)
            expect("nothing changed", Hands.onMain { tv.settings.now.entries.toMap() } == before)
            pic("cancelled")
            expect("the ring is back on the preset: '${Hands.ringOn}'", "Buttons as in TiviMate" in Hands.ringOn)
        }
        part("change") {
            ok()
            sees("Change buttons")
            expect("the ring begins on Change buttons: '${Hands.ringOn}'", "Change buttons" in Hands.ringOn)
            pic("reopened")
            ok()
            c_until("the preset holds") { tv.settings.now.keys == history.keys }
            sees("The remote buttons now work as in TiviMate.")
            SystemClock.sleep(800)
            pic("changed")
        }
        part("live-buttons") {
            val (a, b) = list.filter { it.plain }.let { it[0] to it[1] }
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(a)
            e.watch(b)
            c_alone()
            val was = e.state.session?.key
            press(KEYCODE_DPAD_UP)
            c_until("Up is one channel on") { e.state.session?.key.let { it != null && it != was } }
            e.plays("the next channel")
            SystemClock.sleep(1500)
            pic("up-one-channel")
            c_alone()
            e.hold(KEYCODE_DPAD_UP)
            c_until("a held Up opens History") { tv.pages.top is Page.History }
            SystemClock.sleep(2000)
            pic("hold-up-history")
            back()
            c_until("Back returns to the picture") { tv.pages.top == Page.Watching }
            SystemClock.sleep(1000)
            pic("history-back")
            c_alone()
            e.hold(KEYCODE_DPAD_DOWN)
            c_until("a held Down opens Search") { tv.pages.top is Page.Search }
            SystemClock.sleep(2000)
            pic("hold-down-search")
            back()
            SystemClock.sleep(1500)
            if (tv.pages.top is Page.Search) back()
            c_until("Back returns to the picture") { tv.pages.top == Page.Watching }
            pic("search-back")
        }
        part("guide-play") {
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home) }
            e.guide()
            press(KEYCODE_DPAD_RIGHT)
            SystemClock.sleep(800)
            pic("guide-before")
            press(KEYCODE_MEDIA_PLAY_PAUSE)
            c_until("Play shows the details") { tv.sheets.any }
            SystemClock.sleep(1200)
            pic("guide-play-details")
            back()
            c_until("Back closes them") { !tv.sheets.any }
            SystemClock.sleep(600)
            pic("guide-after-back")
            e.hold(KEYCODE_MEDIA_PLAY_PAUSE)
            c_until("a held Play offers the other apps") { tv.sheets.any }
            sees("Play in another app")
            SystemClock.sleep(1000)
            pic("guide-hold-play")
            back()
            c_until("Back closes that") { !tv.sheets.any }
            pic("guide-hold-back")
        }
        part("defaults") {
            c_settings(Group.REMOTE, "Default buttons")
            pic("default-selected")
            ok()
            sees("Change buttons")
            pic("default-diff")
            goTo("Change buttons", KEYCODE_DPAD_LEFT, 2)
            ok()
            c_until("the default buttons hold") { tv.settings.now.keys == tallylamp.core.keys.KeyMap.DEFAULT }
            sees("The remote buttons are back to default.")
            SystemClock.sleep(800)
            pic("defaults")
        }

        // One audio track and several feeds: a channel. Several audio tracks: a movie with dubbing. A movie whose other version was filmed in a theater.
        val cards = phone { browse("films", mapOf("sort" to "title")) }.cards
        val channels = list.filter { it.plain }
        fun feeds(c: Card) = phone { channel(c.key) }.channel.variants.size
        val one = channels.first { feeds(it) == 1 }
        val several = channels.first { feeds(it) > 1 }
        note("one feed: ${one.title}; several: ${several.title} (${feeds(several)})")
        fun titles() = phone { browse("films", mapOf("sort" to "title", "limit" to "200")) }.cards
        val theater = titles().firstOrNull { f -> "CAM" in f.badges } ?: cards.first()
        note("theater: ${theater.title} ${theater.badges}")
        fun on(c: Card) {
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            if (c.kind == "channel") e.watch(c) else {
                Hands.onMain { tv.watch(tallylamp.core.wire.Target(c.key, at = 0.0)) }
                e.plays(c.title.orEmpty(), c.key)
            }
        }

        part("rewind-delay") {
            rewindDoes("audio.delay", "Audio delay", "delay")
            on(one)
            rewind("delay-channel", "Audio delay")
        }
        part("rewind-track") {
            rewindDoes("audio.tracks", "Audio track", "track")
            on(one)
            rewind("track-one", "Only audio track")
            // Which movies have two sound tracks only the player knows, once one is on.
            val dubbed = titles().filter { "4K" !in it.badges }.take(30).firstOrNull { f -> on(f); SystemClock.sleep(1500); Hands.onMain { tv.player.voices().size > 1 } }
            note("two audio tracks: ${dubbed?.title}")
            rewind("track-several", "") { expect("there are several to choose from: ${tv.player.voices().size}", tv.player.voices().size > 1) }
        }
        part("rewind-feeds") {
            rewindDoes("channel.versions", "Channel feeds", "feeds")
            on(one)
            rewind("feeds-one", "")
            on(several)
            rewind("feeds-several", "")
            on(theater)
            rewind("feeds-theater", "") { expect("the only version is said to be the only one once", "Only version available" !in Hands.words) }
        }
    }

    /** Held OK for the buttons, the one for subtitles, and the ring in its sheet. */
    private fun c_subtitles() {
        c_alone()
        held()
        bar("Subtitles")
        ok()
        Hands.sees("Subtitle appearance", 40_000)
        SystemClock.sleep(800)
    }

    /**
     * What lay over the picture, pictured while it fades: the box's animations run ten times as slow meanwhile, for a fade of a fifth of a second is over before a picture of it is taken. The words of
     * the subtitles stay clear of it all the while.
     */
    private fun c_fading(name: String, leaves: () -> Unit) {
        try {
            Hands.shell("settings put global animator_duration_scale 10")
            SystemClock.sleep(800)
            leaves()
            c_until("$name: it is on its way out") { tv.watch.over.shows == Shows.NOTHING }
            SystemClock.sleep(500)
            val screen = Hands.now()
            val clear = Hands.onMain { tv.player.glass!!.frame.under }
            Hands.keep("$item-$name", screen)
            note("$item-$name: taken as it fades | words kept $clear dots clear of the foot | words: $c_words")
            expect("$name: the words stay above what still fades", clear > 0)
        } finally {
            Hands.shell("settings put global animator_duration_scale 1")
        }
        c_until("$name: and come down when it is gone", 30_000) { tv.player.glass!!.frame.under == 0 }
    }

    private val c_words get() = tv.player.glass!!.frame.saying.joinToString(" / ")

    @Test
    fun i19_subtitlesAndBanners() = walk("19") {
        part("caption-size") {
            c_settings(Group.AUDIO, "Subtitle size")
            pic("size-row")
            ok()
            SystemClock.sleep(800)
            find("250%")
            pic("250-selected")
            ok()
            c_until("250% is chosen") { hub.boot.value?.prefs?.subtitleSize == 250 }
            SystemClock.sleep(800)
            pic("250-chosen")
            back()
        }
        part("captions") {
            val c = beacon()
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(c)
            c_subtitles()
            c_until("captions are offered", 60_000) { tallylamp.tv.watch.wordsOf(tv.player.state.value).let { it.isNotEmpty() && it.none { t -> t.silent } } }
            pic("sheet")
            find("English")
            pic("english-selected")
            ok()
            c_until("a line of two stands", 60_000) { "It is " in c_words }
            SystemClock.sleep(600)
            pic("sheet-with-words")
            back()
            SystemClock.sleep(1500)
            pic("after-back")
            c_alone()
            c_until("a line stands", 40_000) { "It is " in c_words }
            pic("captions-alone")
            Hands.press(KEYCODE_INFO)
            c_until("the banner") { tv.watch.over.shows == Shows.BANNER }
            SystemClock.sleep(1500)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("banner-full")
            c_fading("banner-fading") { Hands.press(KEYCODE_BACK) }
            SystemClock.sleep(1000)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("banner-gone")
        }
        part("bitmap") {
            val c = phone { search("NORTH PIER") }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && "NORTH PIER" in it.title.uppercase() } }
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(c)
            c_subtitles()
            c_until("subtitles as pictures are offered", 60_000) { tallylamp.tv.watch.wordsOf(tv.player.state.value).any { it.kind == tallylamp.player.Track.Kind.SUBTITLE_PICTURES } }
            goTo("Image subtitles", KEYCODE_DPAD_DOWN, 8)
            pic("bitmap-selected")
            ok()
            c_until("it is chosen") { tv.player.state.value.tracks.any { it.kind == tallylamp.player.Track.Kind.SUBTITLE_PICTURES && it.chosen } }
            back()
            c_alone()
            SystemClock.sleep(4500)
            pic("bitmap-alone")
            Hands.press(KEYCODE_INFO)
            SystemClock.sleep(2500)
            pic("bitmap-above-banner")
        }
        part("next-up") {
            val show = phone { browse("shows") }.cards.take(12).firstNotNullOf { s ->
                var page = phone { title(s.key) }
                for (i in 0 until 40) if (page.seasons.isEmpty()) { SystemClock.sleep(300); page = phone { title(s.key) } }
                page.seasons.firstOrNull { it.number == 1 }?.episodes?.takeIf { it.size > 2 }?.get(0)?.key
            }
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop(); tv.watch(tallylamp.core.wire.Target(show, at = 0.0)) }
            e.plays("an episode", show)
            c_until("the server says where the credits begin") { (e.state.session?.credits ?: 0.0) > 0 }
            Hands.onMain { hub.tuner.seek(e.state.session!!.credits - 1) }
            c_until("Next up", 60_000) { tv.watch.after is tallylamp.core.watch.After.Offer }
            SystemClock.sleep(1200)
            pic("next-up")
            back()
            c_until("Back closes it") { tv.watch.after == tallylamp.core.watch.After.Nothing }
            SystemClock.sleep(800)
            pic("next-up-closed")
        }
        part("sleep") {
            val c = beacon()
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop(); hub.prefer { it.copy(subtitleSize = 250) } }
            e.watch(c)
            c_alone()
            held()
            bar("Sleep timer")
            pic("sleep-button")
            ok()
            sees("Fades out")
            SystemClock.sleep(600)
            goTo("15 minutes", KEYCODE_DPAD_DOWN, 8)
            pic("sleep-choice")
            ok()
            c_until("the timer is set") { tv.watch.sleep is tallylamp.core.watch.SleepAt.Time }
            SystemClock.sleep(800)
            pic("sleep-set")
            c_alone()
            // Its end is brought near by a call: nobody waits a quarter of an hour.
            Hands.onMain { tv.watch.sleeps(tallylamp.core.watch.SleepAt.Time(tallylamp.tv.box.BoxClock.now + 55_000, 15)) }
            sees("Sleep timer ending soon", 40_000)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            SystemClock.sleep(600)
            pic("sleep-prompt")
            ok()
            c_until("OK gives more time") { tv.watch.dozes == null }
            SystemClock.sleep(600)
            pic("sleep-ok")
            Hands.onMain { tv.watch.sleeps(tallylamp.core.watch.SleepAt.Never) }
        }
        part("online-and-file") {
            Hands.onMain { hub.prefer { it.copy(subtitleSize = 100) } }
            val film = phone { browse("films", mapOf("sort" to "title")) }.cards.first { "4K" !in it.badges }
            phone { subtitles(film.key) }.items.forEach { phone { removeSubtitles(it.id) } }
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop(); tv.watch(tallylamp.core.wire.Target(film.key, at = 0.0)) }
            e.plays("a movie", film.key)
            c_subtitles()
            goTo("Search online", KEYCODE_DPAD_DOWN, 20)
            pic("search-no-key")
            ok()
            SystemClock.sleep(2500)
            pic("search-no-key-says")
            note("no key: ${Hands.words.take(500)}")
            back()
            back()
            phone { saveSubtitleService(tallylamp.core.wire.SubtitleServiceEdit(key = "stand-in-key", username = "stand-in-user", password = "stand-in-password")) }
            c_subtitles()
            Hands.onMain { hub.did("title:${film.key}") } // the server has a service now, which the app hears of the next time a movie begins
            c_until("it can search", 60_000) { tv.words.kept?.find == true }
            goTo("Search online", KEYCODE_DPAD_DOWN, 20)
            pic("search-row")
            ok()
            sees("downloads left today", 40_000)
            SystemClock.sleep(800)
            pic("results")
            goTo("Language", KEYCODE_DPAD_UP, 10)
            pic("language-row")
            ok()
            SystemClock.sleep(1000)
            goTo("German", KEYCODE_DPAD_DOWN, 60)
            pic("german-selected")
            ok()
            sees("Stand In German", 40_000)
            SystemClock.sleep(800)
            pic("german-results")
            goTo("Stand In German", KEYCODE_DPAD_DOWN, 10)
            ok()
            c_until("on with one press", 40_000) { c_words.isNotEmpty() }
            SystemClock.sleep(1000)
            pic("got-it")
            note("words: $c_words")
            back()
            c_alone()
            c_subtitles()
            pic("reopened")
            goTo("Subtitle delay", KEYCODE_DPAD_DOWN, 20)
            right(2)
            c_until("half a second later") { tv.settings.now[All.Picture.wordsDelay, film.key] != 0 }
            SystemClock.sleep(600)
            pic("delay")
            goTo("From a file", KEYCODE_DPAD_DOWN, 20)
            pic("from-a-file-row")
            ok()
            sees("On this TV", 30_000)
            SystemClock.sleep(800)
            pic("from-a-file")
            note("from a file: ${Hands.words.take(500)}")
            answer("On this TV")
            pic("on-this-tv-selected")
            ok()
            c_until("the movie is back, and the file's words are on", 90_000) { tv.isShown && "from the box" in c_words }
            SystemClock.sleep(1000)
            pic("file-on")
            c_subtitles()
            pic("file-listed")
            goTo("The Film", KEYCODE_DPAD_DOWN, 20)
            held()
            sees("Remove")
            SystemClock.sleep(600)
            pic("its-menu")
            ok()
            c_until("it leaves the movie at once") { "from the box" !in c_words }
            Hands.focusOn("Removed. Press OK to undo.", 8000)
            Hands.shot("19-undo-offered")
            note("19-undo-offered | ring: ${Hands.ringOn}")
            ok()
            c_until("Undo brings it back", 30_000) { "from the box" in c_words || tv.player.state.value.tracks.any { it.chosen && it.id.startsWith("beside:house/") } }
            SystemClock.sleep(1200)
            pic("undone")
            back()
            phone { subtitles(film.key) }.items.forEach { phone { removeSubtitles(it.id) } }
        }
    }

    /** Three movies somebody has begun, with letters that reach below the line: they are what the sheet offers to put beside what is on. */
    private fun c_begun() {
        val films = phone { browse("films", mapOf("sort" to "title", "limit" to "200")) }.cards.filter { "4K" !in it.badges && "CAM" !in it.badges }
        for (f in films.sortedBy { f -> f.title.orEmpty().none { it in "gjpqy" } }.take(3)) {
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop(); tv.watch(tallylamp.core.wire.Target(f.key, at = 40.0)) }
            e.plays(f.title.orEmpty(), f.key)
            SystemClock.sleep(3000)
        }
        Hands.onMain { hub.tuner.stop(); tv.only(Page.Home) }
        SystemClock.sleep(1500)
    }

    /** The row of the sheet that is this movie: by how it begins, since the line for the last set names movies too. */
    private fun c_take(title: String) = Hands.walk(KEYCODE_DPAD_DOWN, title, 40)

    /** The n-th movie that may stand beside what is on, as the sheet names it. */
    private fun c_offered(n: Int = 0): String {
        Hands.until("the sheet has movies to offer", 40_000) { tv.pictures.offers?.rows?.any { it.id == "films" && it.cards.size > n } == true }
        return Hands.onMain { tv.pictures.offers!!.rows.first { it.id == "films" }.cards[n].title }
    }

    private fun c_allPlay(n: Int) = c_until("$n pictures play", 90_000) {
        tv.pictures.all.size == n && tv.pictures.all.all { it.state.phase == tallylamp.core.tune.Phase.PLAYING || it.state.phase == tallylamp.core.tune.Phase.ENDED }
    }

    /** The sheet of what can be added: where the last set is offered too, the page comes first, with the ring on the place for another one. */
    private fun c_adds() {
        SystemClock.sleep(1500)
        if (tv.sheets.any) return
        pic("page-before-the-sheet")
        expect("the ring is on the place for another: '${Hands.ringOn}'", Hands.ringOn.startsWith("Add a picture"))
        ok()
    }

    @Test
    fun i20_twoToFourPictures() = walk("20") {
        val lumen = channel("Lumen")
        val desk = tv.pictures
        Hands.onMain { desk.strict = false; desk.closes() } // no emulator has a chip for this
        c_begun()

        fun tileMenu(line: String, tag: String) {
            held()
            c_until("the menu of the highlighted video") { tv.sheets.any }
            SystemClock.sleep(900)
            pic("$tag-menu")
            goTo(line, KEYCODE_DPAD_DOWN, 10)
            pic("$tag-selected")
            ok()
        }

        part("picture-in-picture") {
            e.watch(lumen)
            c_alone()
            held()
            bar("Picture in picture")
            pic("button")
            ok()
            val first = c_offered()
            SystemClock.sleep(800)
            pic("choose")
            c_take(first)
            pic("title-selected")
            ok()
            c_until("the small one plays beside the channel", 90_000) { desk.small?.state?.phase == tallylamp.core.tune.Phase.PLAYING && e.state.card?.key == lumen.key }
            SystemClock.sleep(3000)
            pic("small")
            held()
            c_until("the controls") { tv.watch.over.shows == Shows.BAR }
            var n = 0
            while (!desk.entered && n++ < 5) down()
            expect("Down past the last row enters the small picture, after $n", desk.entered)
            SystemClock.sleep(900)
            pic("in-the-small")
            expect("the ring says what it is on: '${Hands.ringOn}'", Hands.ringOn.startsWith("Small picture:"))
            val corner = { Hands.onMain { tv.settings.now[All.Picture.besideAt] } }
            val begins = corner()
            down()
            c_until("an arrow moves it down") { corner() != begins }
            SystemClock.sleep(900)
            pic("moved-down")
            left()
            SystemClock.sleep(900)
            pic("moved-left")
            expect("and the other way: ${corner()}", corner() == tallylamp.core.settings.Corner.BOTTOM_LEFT)
            ok()
            c_until("OK swaps them", 60_000) { e.state.card?.key != lumen.key && desk.small?.state?.card?.key == lumen.key }
            SystemClock.sleep(3000)
            pic("swapped")
            // The ring is still on the small one.
            expect("the ring stays on the small picture: '${Hands.ringOn}'", desk.entered && Hands.ringOn.startsWith("Small picture:"))
            tileMenu("Multiview", "small")
            c_until("the page of all of them", 40_000) { tv.pages.top == Page.Pictures }
            c_allPlay(2)
            SystemClock.sleep(3000)
            pic("multiview")
        }
        part("four") {
            for (n in 3..4) {
                answer("Add a picture")
                pic("add-selected-$n")
                ok()
                val next = c_offered()
                SystemClock.sleep(800)
                pic("add-sheet-$n")
                c_take(next)
                ok()
                c_allPlay(n)
                SystemClock.sleep(3000)
                pic("grid-of-$n")
            }
            notSees("Add a picture")
            val ring = { Hands.ringOn }
            val at = ring()
            left()
            SystemClock.sleep(800)
            pic("ring-left")
            up()
            SystemClock.sleep(800)
            pic("ring-up")
            expect("the arrows move the ring: '$at' then '${ring()}'", ring() != at)
            // Sound from the highlighted one, then that one stands.
            val named = ring().substringBefore(',')
            held()
            c_until("its menu") { tv.sheets.any }
            SystemClock.sleep(900)
            pic("tile-menu")
            if ("Audio from this one" in Hands.words) {
                goTo("Audio from this one", KEYCODE_DPAD_DOWN, 8)
                ok()
            } else {
                note("the highlighted video has the audio already")
                back()
            }
            c_until("'$named' is heard") { ring().startsWith(named) && "audio on" in ring() }
            SystemClock.sleep(900)
            pic("audio-on-it")
            tileMenu("Pause", "pause")
            c_until("'$named' stands, and no other", 30_000) { desk.all.count { it.state.paused } == 1 && ring().startsWith(named) && "paused" in ring() }
            SystemClock.sleep(1500)
            pic("paused")
            ok()
            c_until("OK fills the screen with it", 40_000) { tv.pages.top == Page.Watching }
            SystemClock.sleep(2500)
            pic("tile-full-screen")
            expect("it is the one under the ring", Hands.onMain { e.state.card?.title.orEmpty() }.let { it.isNotEmpty() && named.startsWith(it) })
            c_alone()
            back()
            c_until("Back returns to all of them") { tv.pages.top == Page.Pictures }
            SystemClock.sleep(3000)
            pic("grid-again")
            expect("four again", desk.all.size == 4)
            back()
            c_until("Back again leaves one", 40_000) { tv.pages.top == Page.Watching && !desk.several }
            SystemClock.sleep(900)
            pic("one-again")
        }
        part("unavailable") {
            Hands.onMain { tv.sheets.clear(); desk.closes(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(lumen)
            c_alone()
            held()
            bar("Multiview")
            ok()
            c_adds()
            c_offered()
            SystemClock.sleep(900)
            pic("one-channel-only")
            sees("Only one channel can stream at a time.")
            back()
            back()
        }
        part("locked") {
            val other = list.filter { it.plain && it.key != lumen.key }[1]
            val film = phone { browse("films", mapOf("sort" to "title")) }.cards.first { "4K" !in it.badges }
            Hands.onMain { tv.sheets.clear(); desk.closes(); tv.only(Page.Home); hub.tuner.stop() }
            phone { changeChannel(other.key, ChannelChange(locked = true)) }
            sam("1357")
            phone { lockAgain() }
            Hands.onMain { hub.did("locks"); tv.watch(tallylamp.core.wire.Target(film.key, at = 0.0)) }
            e.plays("a movie, which leaves the line free", film.key)
            c_alone()
            held()
            bar("Multiview")
            ok()
            c_adds()
            c_offered()
            SystemClock.sleep(900)
            pic("beside-a-movie")
            sees("You can add one more live channel.")
            goTo(other.title.orEmpty(), KEYCODE_DPAD_DOWN, 60)
            SystemClock.sleep(600)
            pic("locked-selected")
            expect("it says that it is locked: '${Hands.ringOn}'", "Locked" in Hands.ringOn)
            ok()
            c_until("the PIN pad", 40_000) { tv.locks.asks != null }
            SystemClock.sleep(1000)
            pic("pin-pad")
            back()
            c_until("Back leaves it", 30_000) { tv.locks.asks == null }
            SystemClock.sleep(1500)
            pic("after-pad")
            expect("what was there is still there, and nothing else", desk.all.size == 1 && e.state.session?.key == film.key)
        }
    }

    /** The player's sheet of other apps, from its button. */
    private fun c_elsewhere() {
        c_alone()
        held()
        bar("Play in another app")
        ok()
        Hands.sees("From now on", 30_000)
        SystemClock.sleep(800)
    }

    private fun c_otherLog() = Hands.shell("logcat -d -s OtherPlayer:I")

    @Test
    fun i21_externalPlayer() = walk("21") {
        val lumen = channel("Lumen")
        fun row(what: String) = goTo(what, KEYCODE_DPAD_DOWN, 8)

        part("default-always") {
            e.watch(lumen)
            c_alone()
            held()
            bar("Play in another app")
            pic("button")
            ok()
            Hands.sees("From now on", 30_000)
            SystemClock.sleep(900)
            pic("sheet")
            expect("the ring begins on the player: '${Hands.ringOn}'", "Other player" in Hands.ringOn)
            row("Default player for other videos")
            pic("default-selected")
            ok()
            sees("Another app for movies and shows")
            SystemClock.sleep(700)
            pic("default-choices")
            goTo("Another app", KEYCODE_DPAD_DOWN, 1)
            goTo("Another app", KEYCODE_DPAD_DOWN, 3)
            if ("movies" in Hands.ringOn) down()
            pic("always-selected")
            ok()
            c_until("the default is another app") { tv.settings.now[All.Picture.elsewhere] == tallylamp.core.settings.Elsewhere.ALWAYS }
            SystemClock.sleep(900)
            pic("default-always")
            expect("the sheet says it on the default's row", "Default player for other videos" in Hands.ringOn && "Another app" in Hands.ringOn)
            expect("and Lumen's row says what that means for it: ${Hands.words.take(400)}", "Default: another app" in Hands.words)
            goTo("Player for Lumen", KEYCODE_DPAD_UP, 3)
            pic("for-lumen-before")
            expect("Lumen's row before: '${Hands.ringOn}'", "Default: another app" in Hands.ringOn)
            ok()
            sees("Same as other videos")
            SystemClock.sleep(700)
            pic("for-lumen-choices")
            expect("the choice that holds has the ring: '${Hands.ringOn}'", "Same as other videos" in Hands.ringOn)
            goTo("Tallylamp", KEYCODE_DPAD_DOWN, 3)
            pic("tallylamp-selected")
            ok()
            c_until("Lumen has a choice of its own") { tv.settings.now.apart(All.Picture.elsewhere, lumen.key) == tallylamp.core.settings.Elsewhere.NEVER }
            SystemClock.sleep(900)
            pic("for-lumen-after")
            expect("Lumen's row after: '${Hands.ringOn}'", "Player for Lumen" in Hands.ringOn && "Tallylamp" in Hands.ringOn)
            back()
            SystemClock.sleep(900)
            pic("back")
            expect("Back leaves the sheet for the controls: '${Hands.ringOn}'", "Play in another app" in Hands.ringOn)
            back()
        }
        part("again") {
            e.watch(lumen)
            c_elsewhere()
            pic("reopened")
            goTo("Player for Lumen", KEYCODE_DPAD_DOWN, 8)
            expect("it is still so after reopening: '${Hands.ringOn}'", "Tallylamp" in Hands.ringOn)
            pic("reopened-for-lumen")
            goTo("Other player", KEYCODE_DPAD_UP, 4)
            pic("test-player-selected")
            Hands.shell("logcat -c")
            ok()
            Hands.eventually("the other app fetches it", 60_000) { "fetched status=200" in c_otherLog() }
            Hands.until("this app is out of sight", 30_000) { !tv.isShown }
            SystemClock.sleep(1500)
            Hands.shot("21-opened-in-test-player")
            note("21-opened-in-test-player | ${c_otherLog().lines().firstOrNull { "opened" in it }?.substringAfter("OtherPlayer:").orEmpty()}")
            Hands.shell("input keyevent $KEYCODE_BACK") // the other app is in front: a test's keys go to its own app alone
            Hands.until("back in this app", 60_000) { tv.isShown }
            e.plays("the channel is back", lumen.key)
            SystemClock.sleep(2500)
            pic("returned")
            expect("it opened once: ${c_otherLog()}", Regex("opened ").findAll(c_otherLog()).count() == 1)
        }
        part("no-player") {
            val apps = tv.outside.javaClass.getDeclaredField("known").apply { isAccessible = true }
            try {
                Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
                // The box has no other app: said by a call, as its own player cannot be taken away while its test runs in this one.
                Hands.onMain { apps.set(tv.outside, emptyList<tallylamp.tv.outside.OtherApp>()) }
                // Lumen follows the default again, which still says another app: it has to play here.
                Hands.onMain { tv.settings.change { it.without(All.Picture.elsewhere, lumen.key) } }
                e.watch(lumen)
                expect("it plays here", e.state.session?.key == lumen.key && tv.isShown)
                c_alone()
                held()
                c_until("the controls") { tv.watch.over.shows == Shows.BAR }
                SystemClock.sleep(900)
                pic("no-player-buttons")
                notSees("Play in another app")
                back()
                c_settings(Group.PICTURE, "Play in another app")
                SystemClock.sleep(900)
                pic("no-player-setting")
                note("the setting with no player: ${Hands.words.take(700)}")
                ok()
                SystemClock.sleep(900)
                pic("no-player-choices")
                goTo("Never", KEYCODE_DPAD_UP, 4)
                ok()
                c_until("the default is restored") { tv.settings.now[All.Picture.elsewhere] == tallylamp.core.settings.Elsewhere.NEVER }
                SystemClock.sleep(900)
                pic("restored")
            } finally {
                Hands.onMain { apps.set(tv.outside, null); tv.sheets.clear() }
            }
        }
    }

    @Test
    fun i22_privateViewingAndAndroidHome() = walk("22") {
        val movie = phone { browse("films") }.cards[2]
        val other = phone { browse("films") }.cards[3]
        part("watch-next") {
            settings(Group.THIS_TV, "This TV")
            find("Show in Watch Next")
            if (!Hands.onMain { tv.settings.now[All.ThisTv.watchNext] }) ok()
            find("Tallylamp row on the home screen")
            if (!Hands.onMain { tv.settings.now[All.ThisTv.row] }) ok()
            pic("launcher-on")
            Hands.onMain { hub.tuner.stop(); tv.watch(movie) }
            Hands.until("plays", 60_000) { e.state.session?.key == movie.key }
            SystemClock.sleep(2000)
            press(KEYCODE_MEDIA_FAST_FORWARD, KEYCODE_MEDIA_FAST_FORWARD, KEYCODE_MEDIA_FAST_FORWARD)
            SystemClock.sleep(8000)
            pic("watching")
            home()
            SystemClock.sleep(12_000)
            pic("android-home")
        }
        part("privately") {
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("back") { tv.isShown }
            settings(Group.PEOPLE, "Profiles and locks")
            find("Watch privately")
            ok()
            holds("private") { hub.isPrivate }
            pic("private-on")
            back()
            Hands.onMain { hub.tuner.stop(); tv.watch(other) }
            Hands.until("plays", 60_000) { e.state.session?.key == other.key }
            SystemClock.sleep(3000)
            pic("private-watching")
            home()
            SystemClock.sleep(12_000)
            pic("home-while-private")
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("back") { tv.isShown }
            SystemClock.sleep(1500)
            pic("returned-promptly")
            expect("still private after a moment", hub.isPrivate)
            page(Page.History(), "History")
            pic("history")
            expect("no private title in history", phone { history() }.items.none { it.card.key == other.key })
            expect("no private title in continue watching", phone { library() }.`continue`.none { it.key == other.key })
            note("activity: ${phone { past { lineLog() } }.entries.take(3).map { it.what }}")
        }
    }

    @Test
    fun i23_catalogAndSavedLists() = walk("23") {
        part("child") {
            val kid = phone { boot() }.profiles.firstOrNull { it.kind == "kid" } ?: phone { addPerson(ProfileRequest("Mila", "kid", "", null)) }
            runBlocking(kotlinx.coroutines.Dispatchers.Main) { hub.choose(kid.id) }
            Hands.until("child", 40_000) { hub.boot.value?.profile?.kind == "kid" }
            page(Page.Shows, "Shows")
            SystemClock.sleep(2000)
            pic("child-shows")
            find("Everything")
            ok()
            SystemClock.sleep(2000)
            pic("child-everything")
            note("child everything: ${Hands.words.take(600)}")
            back()
            pic("back")
        }
        runBlocking(kotlinx.coroutines.Dispatchers.Main) { hub.choose(hub.boot.value!!.profiles.first { it.name == "Sam" }.id) }
        Hands.until("Sam", 40_000) { hub.boot.value?.profile?.name == "Sam" }
        part("movies-filters") {
            page(Page.Movies, "Movies")
            SystemClock.sleep(2000)
            find("Everything")
            ok()
            SystemClock.sleep(1500)
            pic("everything")
            down(2)
            right()
            val poster = Hands.ringOn
            pic("poster")
            ok()
            SystemClock.sleep(2000)
            pic("title")
            back()
            SystemClock.sleep(1500)
            pic("back-to-poster")
            expect("the poster survives a title visit: was $poster, is ${Hands.ringOn}", Hands.ringOn == poster)
        }
        part("search") {
            page(Page.Search(titles = true), "Search")
            runner.sendStringSync("Kingdom")
            SystemClock.sleep(2500)
            pic("typed")
            down()
            ok()
            SystemClock.sleep(1500)
            pic("result")
            back()
            pic("back-to-search")
            back()
            page(Page.Search(titles = true), "Search")
            pic("search-again")
            runCatching { find("Speak") }.onSuccess { ok(); SystemClock.sleep(2500); pic("voice"); note("voice: ${Hands.words.take(400)}"); back() }
        }
        part("events") {
            page(Page.Events, "Events")
            SystemClock.sleep(2500)
            down(2)
            ok()
            SystemClock.sleep(2000)
            pic("event-first")
            note("event: ${Hands.words.take(400)}")
            back()
            ok()
            SystemClock.sleep(1500)
            pic("event-twice")
            back()
        }
        part("watchlist-undo") {
            val movie = phone { browse("films") }.cards.first()
            phone { watchlist(movie.key, true) }
            Hands.onMain { hub.stale() }
            page(Page.MyList, "Watchlist")
            SystemClock.sleep(1500)
            find(movie.title)
            held()
            goTo("Remove from watchlist")
            pic("remove-selected")
            ok()
            sees("Undo")
            down()
            Hands.focusOn("Undo")
            ok()
            house("back on the watchlist") { phone { library() }.watchlist.any { it.key == movie.key } }
            pic("undone")
        }
        part("history") {
            page(Page.History(), "History")
            SystemClock.sleep(1500)
            pic("history")
            runCatching { goTo("Only still available", KEYCODE_DPAD_RIGHT, 10) }.onSuccess { ok(); SystemClock.sleep(1500); pic("only-available") }
            back()
            phone { forgetAllHistory() }
            page(Page.History(), "History")
            SystemClock.sleep(1500)
            pic("empty-history")
            back()
            pic("back-from-empty")
        }
    }

    @Test
    fun i24_householdServicesAndReaders() = walk("24") {
        part("provider") {
            settings(Group.HOUSE, "Provider connection")
            // The row of the connection is named by what it says at the moment.
            runCatching { find("Provider connection") }.onFailure { find("Nothing is streaming") }
            pic("connection")
            ok()
            SystemClock.sleep(2000)
            pic("activity")
            note("activity: ${Hands.words.take(600)}")
            down()
            ok()
            SystemClock.sleep(1200)
            pic("row")
            find("Close")
            ok()
            back()
        }
        part("trakt") {
            settings(Group.HOUSE, "Trakt")
            find("Trakt")
            ok()
            SystemClock.sleep(2500)
            pic("trakt")
            note("trakt: ${Hands.words.take(600)}")
            back()
        }
        part("opensubtitles") {
            settings(Group.HOUSE, "OpenSubtitles")
            find("OpenSubtitles")
            ok()
            SystemClock.sleep(2500)
            pic("opensubtitles")
            note("opensubtitles: ${Hands.words.take(600)}")
            back()
        }
        part("licenses") {
            settings(Group.ABOUT, "Licenses")
            find("Licenses")
            ok()
            SystemClock.sleep(1500)
            pic("list")
            ok()
            SystemClock.sleep(1500)
            pic("one")
            down(3)
            pic("scrolled")
            back()
            pic("list-again")
            back()
        }
        part("log") {
            settings(Group.ABOUT, "Send a log to your server")
            find("Send a log to your server")
            ok()
            find("Read it first")
            pic("read-first")
            ok()
            SystemClock.sleep(1500)
            pic("preview")
            down(3)
            pic("preview-scrolled")
            back()
            pic("back-1")
            back()
            pic("back-2")
        }
    }

    @Test
    fun i25_settingsAndSystemReturns() = walk("25") {
        fun every(tag: String) {
            for (g in Group.entries) part("$tag-${g.name}") {
                Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.open(Page.Settings(g.name)) }
                // With large words the list of sections is longer than the screen, and the name of this one may stand above it.
                Hands.until("the page") { tv.pages.top is Page.Settings }
                SystemClock.sleep(900)
                right()
                var last = ""
                var rows = 0
                while (rows < 60 && Hands.focused != last) {
                    last = Hands.focused
                    down()
                    rows++
                }
                pic("$tag-${g.name.lowercase()}-bottom")
                expect("$tag ${g.name}: a row is selected at the bottom", Hands.ringOn.isNotEmpty())
                back()
                SystemClock.sleep(300)
                expect("$tag ${g.name}: Back goes to the sections", Hands.ringOn.isNotEmpty() && tv.pages.top is Page.Settings)
            }
        }
        every("normal")
        Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.ThisTv.sides, 48).with(All.ThisTv.ends, 27) } }
        e.watch(list.first { it.plain })
        every("large")
        part("pickers") {
            Hands.onMain { tv.settings.change { Settings() } }
            settings(Group.THIS_TV, "This TV")
            find("Start screen")
            ok()
            pic("picker")
            down()
            back()
            expect("Back restores the row: ${Hands.ringOn}", "Start screen" in Hands.ringOn)
            pic("row-restored")
        }
        part("sign-out") {
            settings(Group.THIS_TV, "This TV")
            find("Sign out")
            ok()
            sees("Sign out of this TV?")
            pic("warning")
            back()
            pic("back")
        }
        part("copy") {
            settings(Group.THIS_TV, "This TV")
            find("Copy settings")
            ok()
            SystemClock.sleep(1500)
            pic("copy")
            back()
            pic("copy-back")
        }
        part("failed-read") {
            through { d ->
                d.refuse = Regex("GET /api/screens/configs.*|GET /api/configs.*|GET /api/screens.*")
                settings(Group.THIS_TV, "This TV")
                find("Copy settings")
                ok()
                sees("Try again")
                pic("failed-read")
                back()
            }
        }
    }

    // ---- the second list, L1 to L16 ----

    private fun beacon(): Card = phone { search("BEACON ONE") }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && "BEACON ONE" in it.title.uppercase() } }

    /** How high the letters of the subtitles are on the screen, in dots: what the view that draws them was told, which it keeps to itself. */
    private fun c_letters(): Float = Hands.onMain {
        val frame = tv.player.glass!!.frame
        val words = frame.javaClass.getDeclaredField("words").apply { isAccessible = true }.get(frame) as android.view.View
        fun of(name: String) = words.javaClass.getDeclaredField(name).apply { isAccessible = true }
        val size = of("defaultTextSize").getFloat(words)
        val absolute = 2 // Cue.TEXT_SIZE_TYPE_ABSOLUTE
        if (of("defaultTextSizeType").getInt(words) == absolute) size else size * (words.height - words.paddingTop - words.paddingBottom)
    }

    @Test
    fun n01_largeCaptionsAboveTheBanner() = walk("L1") {
        part("captions-at-150") {
            val c = beacon()
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(c)
            c_alone()
            held()
            bar("Subtitles")
            pic("subtitles-button")
            ok()
            Hands.sees("Subtitle appearance", 40_000)
            c_until("captions are offered", 60_000) { tallylamp.tv.watch.wordsOf(tv.player.state.value).let { it.isNotEmpty() && it.none { t -> t.silent } } }
            goTo("Spanish", KEYCODE_DPAD_DOWN, 8)
            pic("spanish-selected")
            ok()
            c_until("a line stands", 60_000) { "Son las " in c_words }
            goTo("Subtitle size", KEYCODE_DPAD_DOWN, 12)
            pic("size-row")
            right(2)
            c_until("150%") { hub.boot.value?.prefs?.subtitleSize == 150 }
            SystemClock.sleep(1000)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("size-150-beside-the-sheet")
            val beside = c_letters()
            note("letters beside the sheet: $beside")
            back()
            SystemClock.sleep(1500)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("after-back")
            val barred = c_letters()
            note("letters with the controls up: $barred")
            expect("they keep their size above the controls: $beside and $barred", kotlin.math.abs(beside - barred) < 1)
            c_alone()
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            ok()
            c_until("the controls") { tv.watch.over.shows == Shows.BAR }
            SystemClock.sleep(2000)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("above-the-controls")
            val steady = c_letters()
            expect("and after OK: $steady", kotlin.math.abs(beside - steady) < 1)
            c_fading("controls-fading") { Hands.press(KEYCODE_BACK) }
            SystemClock.sleep(1000)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("controls-gone")
            expect("and alone: ${c_letters()}", kotlin.math.abs(beside - c_letters()) < 1)
            Hands.press(KEYCODE_INFO)
            c_until("the banner") { tv.watch.over.shows == Shows.BANNER }
            SystemClock.sleep(1200)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("banner-steady")
            expect("and above the banner: ${c_letters()}", kotlin.math.abs(beside - c_letters()) < 1)
            c_fading("banner-fading-by-itself") {} // after its time, without a key
            SystemClock.sleep(1000)
            c_until("a line stands", 8000) { c_words.isNotEmpty() }
            pic("banner-gone")
        }
    }

    @Test
    fun n02_reminderCardOverTheHomeScreen() = walk("L2") {
        Hands.shell("appops set ${app.packageName} SYSTEM_ALERT_WINDOW allow")
        part("card") {
            Hands.onMain { tv.settings.choose(All.ThisTv.corner, true) }
            settings(Group.RECORDINGS, "Set a custom reminder")
            find("Set a custom reminder")
            ok()
            goTo("Channel")
            ok()
            find("Marigold")
            ok()
            goTo("Time")
            ok()
            Hands.focusOn("Hour")
            right()
            up()
            ok()
            pic("form")
            goTo("Set reminder")
            ok()
            SystemClock.sleep(1500)
            pic("set")
            e.watch(channel("Lumen"))
            home()
            SystemClock.sleep(3000)
            pic("small-window")
            expect("the card came", runCatching { Hands.until("card", 150_000) { tv.reminders.card != null } }.isSuccess)
            SystemClock.sleep(2500)
            pic("card")
            Hands.press(KEYCODE_DPAD_CENTER)
            holds("Marigold on the full screen", 40_000) { tv.isShown && e.state.session?.key == channel("Marigold").key }
            SystemClock.sleep(1500)
            pic("watching-marigold")
        }
    }

    @Test
    fun n03_statisticsAndOverlaysAtLargeText() = walk("L3", Settings().with(All.Look.text, Size.LARGE).with(All.About.facts, true)) {
        e.watch(channel("Lumen"))
        fun facts(tag: String) {
            SystemClock.sleep(1200)
            pic(tag)
            note("$tag: statistics on screen ${"Resolution" in Hands.words || "Dropped" in Hands.words}")
        }
        part("overlays") {
            Hands.onMain { tv.watch.gone() }
            held()
            facts("controls")
            back()
            left(2)
            facts("groups-and-channels")
            right(2)
            facts("channels-and-schedule")
            back()
            back()
            Hands.onMain { tv.watch.gone() }
            press(KEYCODE_1)
            facts("number")
            back()
            Hands.onMain { tv.watch.gone() }
            facts("plain-picture")
        }
    }

    @Test
    fun n04_programGuidesCode() = walk("L4") {
        part("code") {
            for (g in phone { guides() }.sources) phone { removeGuide(g.id) }
            val port = address.substringAfterLast(':').toInt()
            val house = address
            val body = """{"address":"http://127.0.0.1:${port + 1}/another/guide.xml","name":"Meridian"}"""
            val request = okhttp3.Request.Builder().url("$house/api/guides").header("Origin", house).post(body.toRequestBody("application/json".toMediaType())).build()
            e.phone.http.newCall(request).execute().use { check(it.isSuccessful) { "${it.code}" } }
            e.guide()
            held()
            goTo("Program guides")
            pic("menu")
            ok()
            sees("Meridian", 60_000)
            repeat(10) { down() }
            SystemClock.sleep(800)
            pic("bottom")
            expect("Add a program guide is reached: ${Hands.ringOn}", "Add a program guide" in Hands.ringOn)
            ok()
            sees("Scan")
            SystemClock.sleep(600)
            pic("code")
            back()
            pic("back-to-guides")
            back()
            pic("back-to-guide")
            expect("the guide", tv.pages.top == Page.Guide)
            for (g in phone { guides() }.sources) phone { removeGuide(g.id) }
        }
    }

    @Test
    fun n05_householdPinWhenTheSettingsPinIsOver() = walk("L5") {
        sam("2468")
        val screen = Hands.onMain { hub.boot.value!!.screen!!.id }
        phone { saveLocks(screen, LockRules(0, false, true)) }
        holds("the TV knows") { hub.boot.value?.locks?.settings == true }
        part("locked-rows") {
            page(Page.Home, "Home")
            Hands.onMain { tv.open(Page.Settings()) }
            sees("Settings are locked", 20_000)
            types("2468")
            find("Household")
            right()
            SystemClock.sleep(2500)
            pic("household")
            runBlocking { hub.client.lockAgain(settings = true) }
            Hands.onMain { tv.only(Page.Home); tv.open(Page.Settings(Group.HOUSE.name)) }
            SystemClock.sleep(2500)
            if ("Settings are locked" in Hands.words) types("2468")
            runBlocking { hub.client.lockAgain(settings = true) }
            SystemClock.sleep(500)
            right()
            find("Program guides")
            pic("program-guides")
            note("row: ${Hands.focused}")
            ok()
            SystemClock.sleep(1500)
            pic("after-ok")
            if (tv.locks.asks != null) types("2468")
            SystemClock.sleep(2500)
            pic("loaded")
            expect("no dead retry: ${Hands.words.take(500)}", "Enter an adult PIN on this device" !in Hands.words)
        }
    }

    @Test
    fun n06_emptyAndFailedSheets() = walk("L6") {
        val c = list.first { it.plain }
        fun sheetHas(tag: String, opens: () -> Unit) {
            opens()
            SystemClock.sleep(3500)
            pic(tag)
            expect("$tag: a way on under the ring: '${Hands.ringOn}'", "Try again" in Hands.ringOn || "Close" in Hands.ringOn)
        }
        part("devices-alone") {
            e.watch(c)
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Devices")
            ok()
            SystemClock.sleep(2500)
            pic("devices")
            expect("a ring: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            back()
            back()
        }
        part("offline") {
            e.guide()
            Hands.shell("cmd connectivity airplane-mode enable")
            SystemClock.sleep(4000)
            sheetHas("feeds") { held(); goTo("Channel feeds"); ok() }
            back()
            pic("back-from-feeds")
            sheetHas("rename") { held(); goTo(Menus.EDIT_CHANNEL); ok(); goTo("Rename"); ok() }
            back()
            back()
            sheetHas("shift-group") { left(); held(); goTo(Menus.SHIFT_TIMES); ok() }
            back()
            back()
            settings(Group.HOUSE, "Household")
            sheetHas("trakt") { find("Trakt"); ok() }
            back()
            sheetHas("opensubtitles") { find("OpenSubtitles"); ok() }
            back()
            online()
            SystemClock.sleep(3000)
        }
        part("title-without-versions") {
            val one = phone { browse("films", limit = 60) }.cards.firstOrNull { phone { title(it.key) }.copies.size <= 1 }
            if (one == null) note("every movie of the test household has versions") else {
                page(Page.Title(one.key), one.title)
                SystemClock.sleep(2000)
                runCatching { goTo("More", KEYCODE_DPAD_RIGHT, 8) }.onSuccess {
                    ok()
                    SystemClock.sleep(1000)
                    pic("more-menu")
                    notSees("Versions")
                    back()
                }
            }
        }
    }

    @Test
    fun n07_remoteButtonsAtLargeText() = walk("L7", Settings().with(All.Look.text, Size.LARGE)) {
        part("tabs") {
            settings(Group.REMOTE, "Customize remote buttons")
            find("Customize remote buttons")
            ok()
            SystemClock.sleep(1500)
            up(2)
            left(5)
            pic("first-tab")
            right(4)
            pic("player-controls-tab")
        }
        part("changed-badge") {
            left(4)
            find("Rewind")
            ok()
            goTo("Long press")
            ok()
            find("Last channel watched")
            ok()
            back()
            SystemClock.sleep(800)
            pic("changed")
            expect("says Changed", "Changed" in Hands.words)
        }
    }

    @Test
    fun n08_railAtLargeTextPrivatelyAndStreaming() = walk("L8", Settings().with(All.Look.text, Size.LARGE).with(All.Titles.shown, true)) {
        part("rail") {
            runBlocking { e.phone.line() }
            val c = list.first { it.plain }
            e.watch(c)
            settings(Group.PEOPLE, "Profiles and locks")
            find("Watch privately")
            ok()
            holds("private") { hub.isPrivate }
            page(Page.Home, "Home")
            left()
            SystemClock.sleep(1000)
            pic("rail-open")
            for (i in 0 until 12) {
                down()
                SystemClock.sleep(150)
            }
            pic("rail-bottom")
            note("bottom: ${Hands.ringOn}")
            settings(Group.PEOPLE, "Profiles and locks")
            find("Watch privately")
            ok()
        }
    }

    @Test
    fun n09_multiviewAtLargeText() = walk("L9", Settings().with(All.Look.text, Size.LARGE)) {
        val desk = tv.pictures
        Hands.onMain { desk.strict = false; desk.closes() }
        c_begun()
        part("four-tiles") {
            e.watch(channel("Lumen"))
            c_alone()
            held()
            bar("Multiview")
            pic("multiview-button")
            ok()
            c_adds()
            val first = c_offered()
            SystemClock.sleep(900)
            pic("add-first")
            c_take(first)
            ok()
            for (n in 2..4) {
                if (n > 2) {
                    answer("Add a picture")
                    ok()
                    val next = c_offered()
                    SystemClock.sleep(800)
                    pic("add-sheet-$n")
                    c_take(next)
                    ok()
                }
                c_allPlay(n)
                SystemClock.sleep(3000)
                pic("tiles-$n")
                note("cut words with $n: ${Hands.cut}")
            }
            val names = mutableSetOf(Hands.ringOn)
            for ((code, tag) in listOf(KEYCODE_DPAD_LEFT to "left", KEYCODE_DPAD_UP to "up", KEYCODE_DPAD_RIGHT to "right", KEYCODE_DPAD_DOWN to "down")) {
                press(code)
                SystemClock.sleep(1200)
                pic("ring-$tag")
                names += Hands.ringOn
                expect("$tag: something is selected: '${Hands.ringOn}'", Hands.ringOn.isNotEmpty())
            }
            expect("the arrows reach all four: $names", names.size == 4)
            held()
            c_until("the menu of one") { tv.sheets.any }
            SystemClock.sleep(900)
            pic("tile-menu")
            back()
            c_until("Back closes the menu") { !tv.sheets.any }
            SystemClock.sleep(600)
            pic("tile-menu-closed")
            back()
            c_until("Back again leaves one", 40_000) { tv.pages.top == Page.Watching && !desk.several }
            SystemClock.sleep(1500)
            pic("one-again")
        }
        part("corner") {
            Hands.onMain { tv.sheets.clear(); desk.closes(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(channel("Lumen"))
            c_alone()
            held()
            bar("Picture in picture")
            pic("button")
            ok()
            val first = c_offered()
            SystemClock.sleep(900)
            pic("choose")
            c_take(first)
            ok()
            c_until("the small one plays", 90_000) { desk.small?.state?.phase == tallylamp.core.tune.Phase.PLAYING }
            SystemClock.sleep(3000)
            pic("small")
            held()
            c_until("the controls") { tv.watch.over.shows == Shows.BAR }
            var n = 0
            while (!desk.entered && n++ < 5) down()
            expect("the small picture has the ring", desk.entered)
            SystemClock.sleep(900)
            pic("small-focused")
            val at = { Hands.onMain { tv.settings.now[All.Picture.besideAt] } }
            left()
            c_until("to the left") { at() == tallylamp.core.settings.Corner.TOP_LEFT }
            SystemClock.sleep(900)
            pic("moved-left")
            down()
            c_until("and down") { at() == tallylamp.core.settings.Corner.BOTTOM_LEFT }
            SystemClock.sleep(900)
            pic("moved-down")
            right()
            SystemClock.sleep(900)
            pic("moved-right")
            back()
            c_until("Back lets go of it") { !desk.entered }
            SystemClock.sleep(900)
            pic("after-back")
            // Closed from its menu: nothing of it is left on the screen.
            held()
            c_until("the controls") { tv.watch.over.shows == Shows.BAR }
            n = 0
            while (!desk.entered && n++ < 5) down()
            held()
            c_until("its menu") { tv.sheets.any }
            SystemClock.sleep(900)
            pic("small-menu")
            goTo("Close", KEYCODE_DPAD_DOWN, 12)
            ok()
            c_until("it is gone") { !desk.several }
            c_alone()
            SystemClock.sleep(1200)
            pic("closed")
        }
    }

    @Test
    fun n10_playInAnotherAppWhenTheDefaultIsAlways() = walk("L10") {
        val lumen = channel("Lumen")
        part("always") {
            e.watch(lumen)
            c_alone()
            held()
            bar("Play in another app")
            pic("button")
            ok()
            Hands.sees("From now on", 30_000)
            SystemClock.sleep(900)
            goTo("Default player for other videos", KEYCODE_DPAD_DOWN, 8)
            pic("default-never")
            ok()
            sees("Another app for movies and shows")
            goTo("Another app", KEYCODE_DPAD_DOWN, 1)
            goTo("Another app", KEYCODE_DPAD_DOWN, 3)
            if ("movies" in Hands.ringOn) down()
            ok()
            c_until("the default is another app") { tv.settings.now[All.Picture.elsewhere] == tallylamp.core.settings.Elsewhere.ALWAYS }
            SystemClock.sleep(900)
            pic("default-always")
            goTo("Player for Lumen", KEYCODE_DPAD_UP, 3)
            pic("for-lumen")
            expect("Lumen's row says what holds for it: '${Hands.ringOn}'", "Default: another app" in Hands.ringOn)
            val was = Hands.ringOn
            ok()
            sees("Same as other videos")
            SystemClock.sleep(700)
            pic("for-lumen-pressed")
            goTo("Tallylamp", KEYCODE_DPAD_DOWN, 3)
            ok()
            c_until("Lumen plays here") { tv.settings.now.apart(All.Picture.elsewhere, lumen.key) == tallylamp.core.settings.Elsewhere.NEVER }
            SystemClock.sleep(900)
            pic("for-lumen-switched")
            expect("the row says the new choice: '$was' then '${Hands.ringOn}'", Hands.ringOn != was && "Tallylamp" in Hands.ringOn)
            goTo("Default player for other videos", KEYCODE_DPAD_DOWN, 3)
            ok()
            sees("Another app for movies and shows")
            goTo("Tallylamp", KEYCODE_DPAD_UP, 3)
            ok()
            c_until("the default is Tallylamp again") { tv.settings.now[All.Picture.elsewhere] == tallylamp.core.settings.Elsewhere.NEVER }
            SystemClock.sleep(900)
            pic("default-restored")
            back()
            SystemClock.sleep(900)
            pic("back")
            expect("Back leaves the sheet for the controls: '${Hands.ringOn}'", "Play in another app" in Hands.ringOn)
            back()
        }
    }

    @Test
    fun n11_bulkWatchedUndo() = walk("L11") {
        val show = film("Masquerade and Orchard")
        Hands.eventually("its episodes") { phone { title(show.key) }.seasons.isNotEmpty() }
        fun season() = phone { title(show.key) }.seasons.first { it.number == 1 }.episodes
        phone { seen(show.key, false) }
        phone { seen(season().first().key, true) }
        part("season-and-undo") {
            page(Page.Title(show.key), show.title)
            SystemClock.sleep(1500)
            goTo("Season 1", KEYCODE_DPAD_DOWN, 4)
            pic("before")
            held()
            goTo("Mark season 1 as watched")
            ok()
            house("all watched") { season().all { it.seen } }
            SystemClock.sleep(1000)
            pic("all-watched")
            down()
            Hands.focusOn("Undo")
            ok()
            house("episode 1 alone is watched") { season().filter { it.seen }.map { it.key } == listOf(season().first().key) }
            SystemClock.sleep(1500)
            pic("undone")
        }
    }

    @Test
    fun n12_hardConflictAndEndTimes() = walk("L12") {
        fun schedule(channel: String, hour: Int, minute: Int, pm: Boolean, repeat: String?, tag: String) {
            page(Page.Recordings, "Recordings")
            toSchedule()
            ok()
            goTo("Channel")
            ok()
            find(channel)
            ok()
            goTo("Start time")
            ok()
            Hands.focusOn("Hour")
            var n = 0
            while (!Regex("\\b$hour:").containsMatchIn(Hands.focused) && n++ < 30) press(KEYCODE_DPAD_UP)
            right()
            n = 0
            while (":%02d".format(minute) !in Hands.focused && n++ < 70) press(KEYCODE_DPAD_UP)
            right()
            if (("PM" in Hands.focused) != pm) up()
            ok()
            goTo("Repeat")
            ok()
            find(repeat ?: "Never")
            ok()
            pic("$tag-form")
            find("Schedule recording")
            ok()
            SystemClock.sleep(1500)
            pic("$tag-notice")
            note("$tag: ${Hands.words.take(500)}")
            if (tv.sheets.any) { find("OK"); ok() }
        }
        part("two-overlapping") {
            schedule("Chapel Light", 11, 15, true, null, "first")
            schedule("Foundry", 11, 15, true, null, "second")
            sees("priority")
            page(Page.Recordings, "Upcoming")
            pic("upcoming")
            sees("11:15 PM to 12:15 AM")
        }
        part("weekdays") {
            schedule("Chapel Light", 6, 15, true, "Weekdays", "weekdays")
            page(Page.Recordings, "Upcoming")
            pic("weekday-rows")
            sees("6:15")
        }
    }

    @Test
    fun n13_watchlistSelectMultiple() = walk("L13") {
        val c = list.first { it.plain }
        val movie = phone { browse("films") }.cards.first()
        phone { watchlist(movie.key, true) }
        val r = phone { record(RecordRequest(c.key, 0, now + 30, "Kept Program", fromReel = true)) }
        house("it has a picture", 60_000) { phone { recordings() }.first { it.id == r.id }.since > 0 }
        SystemClock.sleep(8000)
        phone { stopRecording(r.id) }
        phone { keepRecording(r.id, true) }
        part("select") {
            Hands.onMain { hub.stale() }
            page(Page.MyList, "Protected recordings")
            goTo("Select multiple", KEYCODE_DPAD_RIGHT, 6)
            ok()
            up(2)
            goTo("Select all", KEYCODE_DPAD_RIGHT, 4)
            ok()
            SystemClock.sleep(800)
            pic("select-all")
            sees("Remove 1")
            back()
            SystemClock.sleep(800)
            pic("back")
            expect("still on the watchlist", tv.pages.top == Page.MyList)
            goTo("Select multiple", KEYCODE_DPAD_RIGHT, 6)
            ok()
            down(3)
            SystemClock.sleep(600)
            ok()
            pic("protected-pressed")
            expect("a protected recording is not ticked: ${Hands.words.take(300)}", "Remove 1" !in Hands.words || "Nothing selected" in Hands.words)
            back()
        }
        phone { removeRecording(r.id) }
    }

    @Test
    fun n14_filteredEmptyPages() = walk("L14") {
        part("history") {
            val movie = phone { browse("films") }.cards.first()
            phone { forgetAllHistory() }
            Hands.onMain { hub.tuner.stop(); tv.watch(movie) }
            Hands.until("plays", 60_000) { e.state.session?.key == movie.key }
            SystemClock.sleep(3000)
            Hands.onMain { hub.tuner.stop() }
            note("an item that no longer plays cannot be made in the test house: the history is seen with the filter and an entry that still plays")
            Hands.onMain { hub.prefer { it.copy(historyPlayable = true) } }
            page(Page.History(), "History")
            SystemClock.sleep(1500)
            pic("only-available")
            phone { forgetAllHistory() }
            Hands.onMain { hub.stale() }
            page(Page.History(), "History")
            SystemClock.sleep(1500)
            pic("filtered-empty")
            sees("Nothing matches")
            notSees("Nothing watched yet")
            goTo("Show everything")
            ok()
            SystemClock.sleep(1500)
            pic("everything")
            holds("the filter is off") { hub.boot.value?.prefs?.historyPlayable != true }
        }
        part("shows-all-hidden") {
            val genres = phone { hiddenThings() }
            note("hidden before: $genres".take(200))
            val shows = phone { browse("shows", limit = 200) }.cards
            try {
                for (s in shows) phone { judge(s.key, "less") }
                Hands.onMain { hub.stale() }
                page(Page.Shows, "Shows")
                SystemClock.sleep(3000)
                pic("shows-all-passed-over")
                notSees("Your provider has nothing")
            } finally {
                for (s in shows) phone { judge(s.key, null) }
            }
        }
    }

    @Test
    fun n15_tabRingsTwentyFourHoursAndVersions() = walk("L15") {
        part("tabs") {
            val a = list.first { it.plain }
            phone { addSeries(SeriesRule(a.key, "By The Clock", nights = listOf(1), at = "15:00", minutes = 60)) }
            phone { record(RecordRequest(a.key, now + 7200, now + 9000, "Once Only", fromReel = false)) }
            page(Page.Recordings, "Recordings")
            SystemClock.sleep(1500)
            goTo("All", KEYCODE_DPAD_DOWN, 4)
            pic("all-tab")
            goTo("One-time", KEYCODE_DPAD_RIGHT, 4)
            pic("one-time-tab")
        }
        part("end-late-24h") {
            Hands.onMain { hub.prefer { it.copy(clock24 = true) } }
            settings(Group.RECORDINGS, "End late")
            find("End late")
            SystemClock.sleep(800)
            pic("end-late-help")
            val late = { household: Int -> Hands.onMain { tv.keeping.let { k -> k.says.oclock(tallylamp.core.keep.RuleClock.here(tallylamp.core.keep.Wall(household, emptySet()), k.home, k.says.zone, now).at) } } }
            note("the household's zone is ${tv.keeping.home}, the TV's ${ZoneId.systemDefault()}: 22:00 and 05:00 there are ${late(22 * 60)} and ${late(5 * 60)} here")
            sees("${late(22 * 60)} until just before ${late(5 * 60)}")
            expect("in the 24 hour form", "PM" !in Hands.words)
        }
        part("versions") {
            Hands.onMain { tv.settings.change { Settings() } }
            val film = film("Honest Reef: Both Sides")
            page(Page.Title(film.key), film.title)
            Hands.until("versions", 40_000) { "versions" in Hands.words }
            goTo("versions", KEYCODE_DPAD_RIGHT, 8)
            ok()
            sees("remembers it for this title")
            SystemClock.sleep(1000)
            pic("versions")
            note("versions: ${Hands.words.take(1200)}")
            expect("nothing said twice", Regex("(?i)saved on [^.]*\\.\\s+already saved").containsMatchIn(Hands.words).not() && Regex("\\. about ").containsMatchIn(Hands.words).not())
            back()
        }
    }

    @Test
    fun n16_remoteRoundTripAndTheHomeRow() = walk("L16") {
        val lumen = channel("Lumen")
        part("tivimate") {
            c_settings(Group.REMOTE, "Buttons as in TiviMate")
            pic("preset-selected")
            ok()
            sees("Change buttons")
            pic("diff")
            sees("Preview next channel")
            ok()
            c_until("the preset holds") { tv.settings.now.keys == tallylamp.core.keys.KeyPreset.TIVIMATE.keys }
            SystemClock.sleep(800)
            pic("changed")
            back()
            back()
            Hands.onMain { tv.only(Page.Home); hub.tuner.stop() }
            e.watch(lumen)
            c_alone()
            val here = lumen.key
            // Channel up and down: the preset has them look at the next channel, and OK goes there.
            press(KEYCODE_CHANNEL_UP)
            c_until("channel up shows the next channel") { tv.watch.looks != null }
            val next = Hands.onMain { tv.watch.looks!! }
            SystemClock.sleep(1500)
            pic("channel-up")
            expect("the picture stays meanwhile", e.state.session?.key == here)
            ok()
            c_until("OK watches it", 60_000) { e.state.session?.key == next.key }
            e.plays("the next channel")
            c_alone()
            SystemClock.sleep(800)
            pic("channel-up-ok")
            press(KEYCODE_CHANNEL_DOWN)
            c_until("channel down shows the channel before") { tv.watch.looks?.key == here }
            SystemClock.sleep(1500)
            pic("channel-down")
            back()
            c_until("Back puts the preview away") { tv.watch.looks == null }
            SystemClock.sleep(800)
            pic("channel-down-back")
            expect("and nothing has changed", e.state.session?.key == next.key && tv.pages.top == Page.Watching)
            c_alone()
            ok()
            c_until("OK brings the recent channels") { tv.watch.over.shows == Shows.BAR }
            SystemClock.sleep(900)
            pic("ok-recent")
            back()
            c_until("Back closes them") { tv.watch.over.shows == Shows.NOTHING }
            c_alone()
            held()
            c_until("a held OK brings the buttons") { tv.watch.over.shows == Shows.BAR }
            SystemClock.sleep(900)
            pic("held-ok")
            back()
            c_settings(Group.REMOTE, "Default buttons")
            pic("default-selected")
            ok()
            sees("Change buttons")
            pic("default-diff")
            goTo("Change buttons", KEYCODE_DPAD_LEFT, 2)
            ok()
            c_until("the default buttons are back") { tv.settings.now.keys == tallylamp.core.keys.KeyMap.DEFAULT }
            SystemClock.sleep(800)
            pic("defaults-restored")
            back()
            back()
            Hands.onMain { tv.only(Page.Home); hub.tuner.stop() }
            e.watch(lumen)
            c_alone()
            press(KEYCODE_CHANNEL_UP)
            c_until("channel up changes the channel again", 60_000) { e.state.session?.key.let { it != null && it != here } }
            e.plays("the next one")
            SystemClock.sleep(1500)
            pic("channel-up-default")
        }
        part("back-twice") {
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            Hands.sees("Home")
            SystemClock.sleep(900)
            pic("home")
            back()
            SystemClock.sleep(900)
            pic("back-once")
            if ("Press Back again to exit" !in Hands.words) {
                // The first Back of Home goes to the top of the page or to the menu.
                note("first Back: ${Hands.ringOn}")
                back()
                SystemClock.sleep(900)
                pic("back-once-more")
            }
            sees("Press Back again to exit")
            // The picture above takes longer than the two presses may lie apart: so twice now, without one between.
            Hands.press(KEYCODE_BACK, KEYCODE_BACK)
            c_until("the app is left", 30_000) { !tv.isShown }
            SystemClock.sleep(1500)
            Hands.shot("L16-after-exit")
            note("L16-after-exit: the box's own home screen")
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("back", 30_000) { tv.isShown }
        }
    }
}
