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
import tallylamp.core.browse.Letters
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

    // ---- along a wall, on the letter pad, into another app's window, and a profile taken away ----

    /** Along a wall as the eyes go: to the end of a row, down, and back along the next, until the ring says [title]. It begins on the first poster. */
    private fun d_onWall(title: String, across: Int = 6, rows: Int = 14) {
        for (r in 0 until rows) {
            for (c in 0 until across) {
                if (Hands.ringOn.startsWith("$title ") || Hands.ringOn.trim() == title) return
                if (c < across - 1) press(if (r % 2 == 0) KEYCODE_DPAD_RIGHT else KEYCODE_DPAD_LEFT)
                SystemClock.sleep(150)
            }
            down()
            SystemClock.sleep(400)
        }
        throw AssertionError("$title is not on this wall, where the ring says \"${Hands.ringOn}\"")
    }

    /** Words typed on the pad of Search with the arrows and OK: six letters to a line, in the order of the alphabet. */
    private fun d_type(words: String) {
        for (c in words) {
            val here = Letters.KEYS.indexOf(Hands.ringOn.trim().first().lowercaseChar())
            val there = Letters.KEYS.indexOf(c)
            val rows = there / Letters.WIDE - here / Letters.WIDE
            val along = there % Letters.WIDE - here % Letters.WIDE
            if (rows > 0) down(rows) else up(-rows)
            if (along > 0) right(along) else left(-along)
            SystemClock.sleep(200)
            ok()
            SystemClock.sleep(200)
        }
    }

    /** A button of the remote for a window that is not ours, such as Android's own question or its home screen. */
    private fun d_sys(vararg codes: Int) = codes.forEach {
        Hands.shell("input keyevent $it")
        SystemClock.sleep(900)
    }

    /** What a grown-up's phone does in Profiles: take one away. */
    private fun d_forget(id: String) {
        val request = okhttp3.Request.Builder().url("$address/api/profiles/$id").header("Origin", address).delete().build()
        e.phone.http.newCall(request).execute().use { check(it.isSuccessful) { "${it.code} ${it.body.string()}" } }
    }

    /** Where on the screen what has the focus stands. */
    private fun d_at(): android.graphics.Rect {
        fun focused(n: android.view.accessibility.AccessibilityNodeInfo?): android.view.accessibility.AccessibilityNodeInfo? {
            if (n == null || !n.refresh()) return null
            for (i in n.childCount - 1 downTo 0) focused(n.getChild(i))?.let { return it }
            return n.takeIf { it.isFocused }
        }
        return android.graphics.Rect().also { focused(runner.uiAutomation.rootInActiveWindow)?.getBoundsInScreen(it) }
    }

    /** Whether a light ring stands around what has the focus, looked for in the picture itself just over it: what a screen reader calls focus says nothing about what is drawn. */
    private fun d_ringed(): Boolean {
        val at = d_at()
        val screen = Hands.now().copy(android.graphics.Bitmap.Config.ARGB_8888, false)
        val down = (-14..24).map { d -> android.graphics.Color.luminance(screen.getPixel(at.centerX(), (at.top + d).coerceIn(0, screen.height - 1))) > 0.6f }
        note("down through the top edge of what has focus, at $at: ${down.joinToString("") { if (it) "#" else "." }}")
        return down.indices.count { i -> down[i] && (i == 0 || !down[i - 1]) } >= 2
    }

    /** Back from a live picture leads to the guide; from there by the menu to Events. */
    private fun d_backToEvents(tag: String) {
        back()
        SystemClock.sleep(900)
        if (tv.pages.top == Page.Watching) back()
        Hands.until("the guide") { tv.pages.top == Page.Guide }
        SystemClock.sleep(1500)
        pic("$tag-back-to-the-guide")
        // To the groups, and from them to the menu.
        left(2)
        SystemClock.sleep(900)
        goTo("Events", if (Hands.ringOn.startsWith("S ") || "Search" in Hands.ringOn || "Home" in Hands.ringOn || "Guide" in Hands.ringOn) KEYCODE_DPAD_DOWN else KEYCODE_DPAD_UP, 8)
        pic("$tag-menu-events")
        ok()
        Hands.until("Events") { tv.pages.top == Page.Events }
        SystemClock.sleep(2500)
        pic("$tag-events-again")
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
                // An emulator is offered no server at this port, so its address is typed, as for a server that the search does not find.
                if ("Change server" in Hands.words) { goTo("Change server", KEYCODE_DPAD_DOWN, 4); ok() }
                sees("Connect to your Tallylamp server", 30_000)
                sees("Search again", 60_000)
                pic("find-server")
                runCatching { goTo("Address", KEYCODE_DPAD_UP, 6) }.recoverCatching { goTo("Address", KEYCODE_DPAD_DOWN, 8) }.getOrThrow()
                pic("address-selected")
                ok()
                SystemClock.sleep(1500)
                runner.sendStringSync(address.substringAfter("//"))
                SystemClock.sleep(900)
                pic("address-typed")
                press(KEYCODE_ENTER)
                note("typed the address ${address.substringAfter("//")}")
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
            SystemClock.sleep(1500)
            pic("unlocked-a-moment-later")
            back()
            SystemClock.sleep(900)
            pic("back-after-unlocking")
            ok()
            sees("Nothing is locked")
            SystemClock.sleep(900)
            pic("reopened-unlocked")
            back()
            SystemClock.sleep(900)
            // Locked again as it was locked, from the guide, and the list says so.
            guideOn("Lumen")
            held()
            goTo("Lock")
            ok()
            sees("Choose a PIN option")
            goTo("Continue with Ada's PIN", KEYCODE_DPAD_RIGHT, 4)
            ok()
            house("locked from the guide") { phone { changedChannels() }.any { it.card.key == lumen.key && it.edit.locked } }
            settings(Group.PEOPLE, "Profiles and locks")
            goTo("Locked channels and groups")
            ok()
            goTo("Lumen")
            SystemClock.sleep(900)
            pic("listed-again")
            ok()
            house("unlocked once more") { phone { changedChannels() }.none { it.card.key == lumen.key && it.edit.locked } }
            SystemClock.sleep(900)
            if (tv.locks.asks != null) types("1357")
            SystemClock.sleep(900)
            ok()
            house("locked again") { phone { changedChannels() }.any { it.card.key == lumen.key && it.edit.locked } }
            SystemClock.sleep(900)
            pic("locked-again")
            back()
            SystemClock.sleep(900)
            pic("back")
            ok()
            sees("Lumen")
            SystemClock.sleep(900)
            pic("reopened-locked")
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
            SystemClock.sleep(900)
            pic("help")
            val inHelp = Regex("Code for a phone: (\\S+)").find(Hands.words)?.groupValues?.get(1)
            ok()
            sees("Scan")
            SystemClock.sleep(900)
            pic("code")
            val opened = Regex("Code for a phone: (\\S+)").find(Hands.words)?.groupValues?.get(1)
            note("the code beside the row: $inHelp; the code opened with OK: $opened")
            expect("both codes lead to the same page, the editor of channels: $inHelp and $opened", inHelp != null && inHelp == opened && "channel" in inHelp!!)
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
        Hands.eventually("its episodes") { phone { title(show.key) }.seasons.size > 1 }
        fun page() = phone { title(show.key) }
        fun all() = page().seasons.flatMap { it.episodes }
        fun seen() = all().filter { it.seen }.map { it.key }.sorted()
        phone { seen(show.key, false) }
        val s1 = page().seasons.first { it.number == 1 }
        val pilot = s1.episodes.first()
        val dinner = s1.episodes.first { "Dinner" in it.name }
        val other = page().seasons.first { it.number != 1 }.episodes.first()
        fun dinnerPlace() = all().first { it.key == dinner.key }.progress?.pos
        note("season 1: ${s1.episodes.map { it.name }}")

        /** From wherever the ring is on the title's page to the tab of the first season. The first Down after a mark goes to Undo, so the sentence has to have gone. */
        fun toTab() {
            Hands.until("the sentence has gone", 25_000) { tv.notices.now == null }
            for (i in 0 until 12) {
                val at = Hands.ringOn.trim()
                if (at.startsWith("Season 1")) return
                press(if (at.startsWith("Season ")) KEYCODE_DPAD_LEFT else if (at.startsWith("S1 E") || at.startsWith("S2 E")) KEYCODE_DPAD_UP else KEYCODE_DPAD_DOWN)
                SystemClock.sleep(300)
            }
            throw AssertionError("no tab of season 1, only \"${Hands.ringOn}\"")
        }
        /** From the tab into the row, and along it to one episode. */
        fun toEpisode(name: String) {
            toTab()
            down()
            SystemClock.sleep(400)
            // The row is where it was left: first to its beginning, which is Pilot, and along it from there.
            for (i in 0 until 12) {
                if (pilot.name in Hands.ringOn) break
                left()
                SystemClock.sleep(250)
            }
            for (i in 0 until 12) {
                if (name in Hands.ringOn) return
                right()
                SystemClock.sleep(250)
            }
            throw AssertionError("no episode $name, only \"${Hands.ringOn}\"")
        }
        fun opens() {
            ok()
            Hands.until("the title") { tv.pages.top == Page.Title(show.key) }
            Hands.sees("Season 1", 30_000)
            SystemClock.sleep(1200)
        }

        part("pilot") {
            page(Page.Shows, "Shows")
            SystemClock.sleep(1500)
            pic("shows")
            find("Everything")
            ok()
            Hands.until("all shows") { tv.pages.top is Page.Wall }
            SystemClock.sleep(2000)
            d_onWall(show.title)
            pic("show-selected")
            opens()
            pic("title")
            toTab()
            pic("season-1-tab")
            down()
            expect("the row begins at Pilot: ${Hands.ringOn}", pilot.name in Hands.ringOn)
            pic("pilot-selected")
            held()
            goTo("Mark as watched")
            pic("pilot-menu")
            ok()
            house("Pilot alone is watched") { seen() == listOf(pilot.key) }
            sees("Marked")
            pic("pilot-marked")
        }
        part("dinner-partly") {
            toEpisode(dinner.name)
            pic("dinner-selected")
            ok()
            Hands.until("The Dinner plays", 60_000) { e.state.session?.key == dinner.key }
            e.plays("The Dinner", dinner.key)
            SystemClock.sleep(2000)
            press(KEYCODE_MEDIA_FAST_FORWARD)
            SystemClock.sleep(800)
            press(KEYCODE_MEDIA_FAST_FORWARD)
            SystemClock.sleep(7000)
            pic("dinner-playing")
            back()
            SystemClock.sleep(800)
            if (tv.pages.top == Page.Watching) back()
            Hands.until("the title again") { tv.pages.top == Page.Title(show.key) }
            house("the server has its place") { (dinnerPlace() ?: 0.0) > 30 }
            SystemClock.sleep(2500)
            pic("left-the-dinner")
            expect("the ring is on The Dinner: ${Hands.ringOn}", dinner.name in Hands.ringOn)
            expect("the small picture names the show whole: ${Hands.cut}", Hands.cut.none { it.startsWith("S1 E2") })
            back()
            Hands.until("back at the shows") { tv.pages.top is Page.Wall }
            SystemClock.sleep(1500)
            pic("back-to-shows")
            expect("the ring is on the show: ${Hands.ringOn}", show.title in Hands.ringOn)
            opens()
            pic("title-reopened")
        }
        val before = dinnerPlace()
        note("The Dinner stands at $before")

        /** The line of the season tab's menu, Undo, and the title once more. */
        fun whole(line: String, tag: String, marked: () -> Boolean, left: List<String>) {
            toTab()
            held()
            goTo(line)
            pic("$tag-menu")
            ok()
            house("$tag marked") { marked() }
            sees("Undo")
            SystemClock.sleep(600)
            pic("$tag-marked")
            down()
            Hands.focusOn("Undo")
            pic("$tag-on-undo")
            ok()
            house("$tag: after Undo these are watched and no others: $left") { seen() == left }
            val after = dinnerPlace()
            expect("$tag: The Dinner resumes where it was ($before, now $after)", after == before)
            SystemClock.sleep(2500)
            pic("$tag-undone")
            expect("$tag: the ring is on the tab again: ${Hands.ringOn}", Hands.ringOn.startsWith("Season 1"))
            back()
            Hands.until("back at the shows") { tv.pages.top is Page.Wall }
            SystemClock.sleep(1000)
            pic("$tag-after-back")
            opens()
            toEpisode(pilot.name)
            pic("$tag-reopened-pilot")
            toEpisode(dinner.name)
            SystemClock.sleep(800)
            pic("$tag-reopened-dinner")
            expect("$tag: The Dinner says what is left of it", "left" in Hands.words)
        }

        part("whole-show") { whole("Mark the whole show as watched", "show", { seen().size == all().size }, listOf(pilot.key)) }
        part("season") {
            phone { seen(other.key, true) }
            Hands.onMain { hub.stale() }
            SystemClock.sleep(2500)
            whole("Mark season 1 as watched", "season", { page().seasons.first { it.number == 1 }.episodes.all { it.seen } }, listOf(pilot.key, other.key).sorted())
            toTab()
            right()
            SystemClock.sleep(1500)
            pic("season-2-tab")
            down()
            SystemClock.sleep(1000)
            pic("season-2-episode")
            expect("the other season keeps its one mark", page().seasons.first { it.number != 1 }.episodes.filter { it.seen }.map { it.key } == listOf(other.key))
        }
    }

    @Test
    fun i14_focusedUndoAndFailedWrites() = walk("14") {
        through { d ->
            val kingdom = film("The Kingdom")
            phone { seen(kingdom.key, false) }
            phone { watchlist(kingdom.key, false) }
            fun watched() = phone { title(kingdom.key) }.card.seen
            fun listed() = phone { library() }.watchlist.map { it.title }
            /** Movies, Everything, and along the wall to The Kingdom. */
            fun toKingdom() {
                page(Page.Movies, "Movies")
                SystemClock.sleep(1500)
                find("Everything")
                ok()
                Hands.until("all movies") { tv.pages.top is Page.Wall }
                SystemClock.sleep(2000)
                d_onWall("The Kingdom")
            }
            var here = ""
            var next = ""
            /** One press to the right is the poster beside it and no further; and back. */
            fun oneRight(tag: String) {
                right()
                SystemClock.sleep(600)
                pic("$tag-one-right")
                expect("$tag: Right moves one poster: ${Hands.ringOn}", Hands.ringOn == next)
                left()
                SystemClock.sleep(600)
                expect("$tag: and Left comes back", Hands.ringOn == here)
            }
            fun quiet() = Hands.until("the sentence has gone", 25_000) { tv.notices.now == null }

            part("refused") {
                toKingdom()
                pic("poster")
                here = Hands.ringOn
                right()
                next = Hands.ringOn
                left()
                note("here: $here; beside it: $next")
                expect("there is a poster beside it", next != here && next.isNotEmpty())
                held()
                goTo("Mark as watched")
                pic("menu")
                d.refuse = Regex("PUT /api/seen/.*")
                ok()
                SystemClock.sleep(200)
                pic("marked-before-the-answer")
                sees("The door says no")
                pic("warning")
                quiet()
                SystemClock.sleep(800)
                pic("warning-gone")
                expect("the ring is on The Kingdom: ${Hands.ringOn}", Hands.ringOn == here)
                oneRight("refused")
                d.refuse = null
                expect("the server has no mark", !watched())
            }
            part("refused-under-undo") {
                // A first write that the server takes long over and then refuses, a second one that it takes at once: the ring is on Undo as the refusal arrives.
                toKingdom()
                d.slow = 12_000 // the app itself gives a request fifteen seconds
                d.refuse = Regex("PUT /api/watchlist/.*")
                held()
                goTo("Add to watchlist")
                ok()
                held()
                goTo("Mark as watched")
                ok()
                sees("Undo")
                down()
                Hands.focusOn("Undo")
                pic("on-undo")
                Hands.sees("The door says no", 40_000)
                SystemClock.sleep(600)
                pic("refusal-under-the-ring")
                expect("the ring is on The Kingdom again: ${Hands.ringOn}", Hands.ringOn == here)
                quiet()
                SystemClock.sleep(800)
                pic("refusal-gone")
                expect("still on The Kingdom: ${Hands.ringOn}", Hands.ringOn == here)
                oneRight("under-undo")
                d.refuse = null
                d.slow = 1500
                house("the watched mark stays") { watched() }
                expect("the refused one is not on the watchlist", "The Kingdom" !in listed())
            }
            part("success-and-another-message") {
                phone { seen(kingdom.key, false) }
                Hands.onMain { hub.stale() }
                toKingdom()
                here = Hands.ringOn
                right()
                next = Hands.ringOn
                left()
                expect("the ring is on The Kingdom: ${Hands.ringOn}", "The Kingdom" in Hands.ringOn)
                held()
                goTo("Mark as watched")
                ok()
                sees("Undo")
                pic("success")
                down()
                Hands.focusOn("Undo")
                pic("on-undo-2")
                Hands.onMain { tv.notices.say("Another message arrives.") }
                SystemClock.sleep(900)
                pic("another-message")
                expect("the ring is on The Kingdom: ${Hands.ringOn}", "The Kingdom" in Hands.ringOn)
                quiet()
                SystemClock.sleep(800)
                pic("after-the-message")
                oneRight("after-message")
            }
            part("watchlist-refused-then-taken") {
                toKingdom()
                right()
                val title = Hands.ringOn
                val other = film(title.substringBefore("  ").let { t -> phone { browse("films", limit = 200) }.cards.first { title.startsWith(it.title + " ") || title == it.title }.title })
                phone { watchlist(other.key, false) }
                d.refuse = Regex("PUT /api/watchlist/.*")
                held()
                goTo("Add to watchlist")
                pic("add-selected")
                ok()
                sees("The door says no")
                pic("add-refused")
                d.refuse = null
                quiet()
                held()
                SystemClock.sleep(600)
                pic("menu-offers-it-again")
                expect("the menu offers to add it, not to remove it", "Add to watchlist" in Hands.words && "Remove from watchlist" !in Hands.words)
                goTo("Add to watchlist")
                ok()
                sees("Added")
                pic("added")
                house("the accepted try, once") { listed() == listOf(other.title) }
                quiet()
                back()
                Hands.until("back at Movies") { tv.pages.top == Page.Movies }
                SystemClock.sleep(1200)
                pic("back-to-movies")
                find("Everything")
                ok()
                Hands.until("all movies") { tv.pages.top is Page.Wall }
                SystemClock.sleep(2000)
                d_onWall(other.title)
                held()
                SystemClock.sleep(600)
                pic("wall-again-menu")
                expect("its menu offers to remove it", "Remove from watchlist" in Hands.words)
                back()
                reopen()
                page(Page.MyList, "Watchlist")
                sees(other.title)
                SystemClock.sleep(1200)
                pic("watchlist-after-reopening")
                expect("the refused movie is not there", "The Kingdom" !in Hands.words)
            }
        }
    }

    @Test
    fun i15_emptyPlayerControls() = walk("15") {
        fun offBoth() {
            settings(Group.BANNER, "Channel info and lists")
            for (what in listOf("Show Guide in recent channels", "Show History in recent channels")) {
                find(what)
                ok()
            }
            holds("both off") { !tv.settings.now[All.Banner.guideButton] && !tv.settings.now[All.Banner.historyButton] }
            pic("both-off")
            back()
        }
        fun alternative(c: Card, tag: String) {
            Hands.onMain { hub.tuner.stop() }
            e.watch(c)
            Hands.onMain { tv.watch.gone() }
            SystemClock.sleep(800)
            ok()
            SystemClock.sleep(1500)
            pic("$tag-ok")
            holds("$tag: a usable thing is selected: ${Hands.ringOn}") { tv.watch.over.shows != Shows.BAR || tv.watch.buttons(e.state).isNotEmpty() }
            expect("$tag: something is selected: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            back()
        }
        part("first-channel") {
            phone { forgetAllHistory() }
            offBoth()
            alternative(list.first { it.plain }, "first")
        }
        part("all-buttons-off") {
            settings(Group.BANNER, "Channel info and lists")
            find("Customize player controls")
            ok()
            SystemClock.sleep(1000)
            pic("customize")
            var n = 0
            while (n < 30) {
                val before = Hands.focused
                if ("Shown" in before || "On" in before) ok()
                down()
                if (Hands.focused == before) break
                n++
            }
            pic("all-left-out")
            back()
            back()
            e.watch(list.first { it.plain })
            Hands.onMain { tv.watch.gone() }
            held()
            SystemClock.sleep(1200)
            pic("hold-ok")
            expect("something is selected: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            up()
            down()
            ok()
            SystemClock.sleep(800)
            pic("up-down-ok")
            expect("still something: ${Hands.ringOn}", Hands.ringOn.isNotEmpty() || tv.pages.top == Page.Watching)
            back()
            pic("back")
        }
        part("reinstated-movie") {
            Hands.onMain { tv.settings.change { Settings() } }
            val movie = phone { browse("films") }.cards.first()
            Hands.onMain { hub.tuner.stop(); tv.watch(movie) }
            Hands.until("plays", 60_000) { e.state.session?.key == movie.key }
            SystemClock.sleep(2000)
            held()
            SystemClock.sleep(1200)
            pic("movie-bar")
            expect("movie: something is selected", Hands.ringOn.isNotEmpty())
            back()
            back()
        }
        part("child") {
            val kid = phone { boot() }.profiles.firstOrNull { it.kind == "kid" } ?: phone { addPerson(ProfileRequest("Mila", "kid", "", null)) }
            runBlocking(kotlinx.coroutines.Dispatchers.Main) { hub.choose(kid.id) }
            Hands.until("the child's list", 40_000) { hub.boot.value?.profile?.kind == "kid" && hub.lineup.value != null }
            Hands.onMain { tv.settings.change { Settings().with(All.Banner.guideButton, false).with(All.Banner.historyButton, false) } }
            e.watch(list.first())
            Hands.onMain { tv.watch.gone() }
            ok()
            SystemClock.sleep(1200)
            pic("child-ok")
            expect("child: something is selected", Hands.ringOn.isNotEmpty())
            back()
            held()
            SystemClock.sleep(1200)
            pic("child-hold")
            expect("child: something is selected in the bar", Hands.ringOn.isNotEmpty())
            back()
        }
    }

    @Test
    fun i16_overlays() = walk("16") {
        val lumen = channel("Lumen")
        fun statistics(tag: String) {
            e.watch(lumen)
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Playback statistics")
            ok()
            SystemClock.sleep(1500)
            pic("$tag-statistics-on")
            if (tv.watch.over.shows == Shows.BAR) back()
            left()
            SystemClock.sleep(800)
            pic("$tag-channels")
            right()
            SystemClock.sleep(1500)
            pic("$tag-schedule")
            up(4)
            pic("$tag-schedule-up")
            back()
            pic("$tag-back-1")
            back()
            pic("$tag-back-2")
        }
        part("normal") { statistics("normal") }
        part("large") {
            Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.Look.over, tallylamp.core.settings.SeeThrough.MOST).with(All.About.facts, true) } }
            statistics("large")
        }
        part("notice-over-sheet") {
            Hands.onMain { tv.settings.change { Settings() } }
            page(Page.Home, "Home")
            val p = list.first { it.plain }
            Hands.onMain { tv.keeping.record(p.key, now + 7200, now + 9000, "A Saved Recording") }
            SystemClock.sleep(1500)
            Hands.onMain { tv.keeping.remindAt(p) }
            sees("Set a custom reminder")
            pic("sheet-with-notice")
            goTo("Set reminder")
            pic("footer-focused")
        }
        part("long-failure") {
            Hands.onMain { tv.notices.say("Your server didn't answer in time, so nothing was saved. Check the connection to your server and try the same thing again in a moment.", tallylamp.tv.kit.Notices.Kind.WARN) }
            SystemClock.sleep(1000)
            pic("long-warning-over-sheet")
        }
    }

    @Test
    fun i17_resetIsolation() = walk("17") {
        // What is the profile's and what is the household's, which nothing here may touch.
        val was = phone { houseSettings() }
        Hands.onMain { hub.prefer { it.copy(subtitleSize = 150) }; hub.stale() }
        phone { saveHouse(was.copy(padStart = 5)) }
        fun untouched(when_: String) {
            house("$when_: the profile's choice is as it was") { phone { boot() }.prefs?.subtitleSize == 150 }
            house("$when_: the household's choice is as it was") { phone { houseSettings() }.padStart == 5 }
        }
        try {
            part("reset-and-change") {
                settings(Group.GUIDE, "Show channel numbers")
                goTo("Show channel numbers")
                pic("numbers-off")
                ok()
                holds("on") { tv.settings.now[All.Guide.numbers] }
                pic("numbers-on")
                held()
                Hands.focusOn("Reset this setting")
                SystemClock.sleep(600)
                pic("reset-selected")
                ok()
                // Undo waits six seconds, and a picture here takes two: the way to it is pressed as a person does, and the picture on Undo shows the reset value and the preview off.
                goTo("Show video preview", KEYCODE_DPAD_UP, 20)
                ok()
                press(KEYCODE_DPAD_DOWN)
                Hands.focusOn("Undo")
                pic("on-undo")
                expect("reset, and the preview off", !tv.settings.now[All.Guide.numbers] && !tv.settings.now[All.Guide.window])
                ok()
                holds("both as they should be") { tv.settings.now[All.Guide.numbers] && !tv.settings.now[All.Guide.window] }
                pic("undone")
                back()
                back()
                settings(Group.GUIDE, "Show channel numbers")
                find("Show channel numbers")
                pic("reopened")
                expect("after reopening both hold", tv.settings.now[All.Guide.numbers] && !tv.settings.now[All.Guide.window])
                untouched("after the reset of one setting")
            }
            part("shape-of-one-title") {
                val movie = phone { browse("films") }.cards[2]
                page(Page.Title(movie.key), movie.title)
                SystemClock.sleep(1200)
                ok()
                Hands.until("plays", 60_000) { e.state.session?.key == movie.key }
                e.plays(movie.title, movie.key)
                SystemClock.sleep(1500)
                Hands.onMain { tv.watch.gone() }
                held()
                SystemClock.sleep(1000)
                bar("Picture: ")
                pic("picture-button")
                ok()
                SystemClock.sleep(900)
                goTo("Zoom")
                pic("shape-zoom-selected")
                ok()
                holds("this title alone is zoomed") { tv.settings.now[All.Picture.shape, movie.key] == tallylamp.core.settings.PictureShape.ZOOM && tv.settings.now[All.Picture.shape] == tallylamp.core.settings.PictureShape.FIT }
                SystemClock.sleep(900)
                pic("zoomed")
                Hands.onMain { hub.tuner.stop(); tv.watch.gone() }
                settings(Group.PICTURE, "Aspect ratio")
                find("Aspect ratio")
                held()
                SystemClock.sleep(900)
                pic("general-shape-held")
                sees("1 change for single channels and titles")
                sees("Reset Picture on this TV")
                sees("changes for single channels and titles")
                ok()
                holds("the title's shape is gone") { tv.settings.now[All.Picture.shape, movie.key] == tallylamp.core.settings.PictureShape.FIT }
                SystemClock.sleep(600)
                pic("reset-shape")
                sees("Undo")
                press(KEYCODE_DPAD_DOWN)
                Hands.focusOn("Undo")
                pic("reset-shape-on-undo")
                ok()
                holds("the title's shape is back") { tv.settings.now[All.Picture.shape, movie.key] == tallylamp.core.settings.PictureShape.ZOOM }
                SystemClock.sleep(900)
                pic("reset-shape-undone")
                // And the whole section, which says what it takes.
                held()
                SystemClock.sleep(900)
                goTo("Reset Picture on this TV")
                pic("section-reset-selected")
                ok()
                holds("the section is reset") { tv.settings.now[All.Picture.shape, movie.key] == tallylamp.core.settings.PictureShape.FIT }
                SystemClock.sleep(600)
                pic("section-reset")
                expect("the guide's choices stay", tv.settings.now[All.Guide.numbers] && !tv.settings.now[All.Guide.window])
                press(KEYCODE_DPAD_DOWN)
                Hands.focusOn("Undo")
                ok()
                holds("and Undo gives it back") { tv.settings.now[All.Picture.shape, movie.key] == tallylamp.core.settings.PictureShape.ZOOM }
                SystemClock.sleep(900)
                pic("section-reset-undone")
                untouched("after the section's reset and Undo")
            }
        } finally {
            phone { saveHouse(was) }
        }
    }

    @Test
    fun i18_presetAndRemapping() = walk("18") {
        val before = Hands.onMain { tv.settings.now.entries.toMap() }
        part("cancel") {
            settings(Group.REMOTE, "Buttons as in TiviMate")
            find("Buttons as in TiviMate")
            ok()
            sees("Change buttons")
            pic("diff")
            find("Cancel")
            ok()
            expect("nothing changed", Hands.onMain { tv.settings.now.entries.toMap() } == before)
            pic("cancelled")
        }
        part("change") {
            find("Buttons as in TiviMate")
            ok()
            find("Change buttons")
            ok()
            SystemClock.sleep(1000)
            pic("changed")
        }
        part("live-buttons") {
            val a = list.first { it.plain }
            val b = list.filter { it.plain }[1]
            e.watch(a)
            e.watch(b)
            Hands.onMain { tv.watch.gone() }
            press(KEYCODE_DPAD_UP)
            SystemClock.sleep(4000)
            pic("up-one-channel")
            Hands.onMain { tv.watch.gone() }
            e.hold(KEYCODE_DPAD_UP)
            SystemClock.sleep(1500)
            pic("hold-up-history")
            note("after hold Up: ${tv.pages.top} ${tv.watch.list}")
            back()
            Hands.onMain { if (tv.pages.top != Page.Watching) tv.open(Page.Watching) }
            Hands.onMain { tv.watch.gone() }
            e.hold(KEYCODE_DPAD_DOWN)
            SystemClock.sleep(1500)
            pic("hold-down-search")
            note("after hold Down: ${tv.pages.top}")
            back()
        }
        part("guide-play") {
            e.guide()
            press(KEYCODE_MEDIA_PLAY_PAUSE)
            SystemClock.sleep(1000)
            pic("guide-play-details")
            back()
            e.hold(KEYCODE_MEDIA_PLAY_PAUSE)
            SystemClock.sleep(1500)
            pic("guide-hold-play")
            back()
        }
        part("defaults") {
            settings(Group.REMOTE, "Default buttons")
            find("Default buttons")
            ok()
            SystemClock.sleep(800)
            pic("default-asked")
            if (tv.sheets.any) { runCatching { find("Change buttons") }; ok() }
            pic("defaults")
        }
        fun map(line: String, tag: String) {
            settings(Group.REMOTE, "Customize remote buttons")
            find("Customize remote buttons")
            ok()
            SystemClock.sleep(1000)
            find("Rewind")
            ok()
            goTo("Short press")
            ok()
            find(line)
            pic("$tag-chosen")
            ok()
            SystemClock.sleep(600)
            back()
            back()
        }
        for ((line, tag) in listOf("Audio delay" to "delay", "Audio track" to "track", "Channel feeds" to "feeds")) part("rewind-$tag") {
            map(line, tag)
            e.watch(list.first { it.plain })
            Hands.onMain { tv.watch.gone() }
            press(KEYCODE_MEDIA_REWIND)
            SystemClock.sleep(2500)
            pic("$tag-pressed")
            expect("$tag: something is selected: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            note("$tag: ${Hands.words.take(400)}")
            back()
            back()
        }
        part("playable-title") {
            val movie = phone { browse("films") }.cards.first()
            Hands.onMain { hub.tuner.stop(); tv.watch(movie) }
            Hands.until("plays", 60_000) { e.state.session?.key == movie.key }
            SystemClock.sleep(2000)
            Hands.onMain { tv.watch.gone() }
            press(KEYCODE_MEDIA_REWIND)
            SystemClock.sleep(2000)
            pic("movie-rewind")
            back()
            back()
        }
    }

    @Test
    fun i19_subtitlesAndBanners() = walk("19") {
        part("caption-size") {
            settings(Group.AUDIO, "Subtitle size")
            find("Subtitle size")
            ok()
            find("250")
            pic("250-selected")
            ok()
            back()
        }
        part("captions") {
            val beacon = phone { search("BEACON ONE") }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && "BEACON ONE" in it.title.uppercase() } }
            Hands.onMain { hub.tuner.stop(); tv.watch(beacon) }
            Hands.until("plays", 60_000) { e.state.session?.key == beacon.key }
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Subtitles")
            ok()
            SystemClock.sleep(1500)
            pic("sheet")
            find("Spanish")
            ok()
            SystemClock.sleep(2500)
            pic("sheet-with-words")
            back()
            SystemClock.sleep(600)
            Hands.onMain { tv.watch.gone() }
            SystemClock.sleep(3000)
            Hands.press(KEYCODE_INFO)
            SystemClock.sleep(1200)
            pic("banner-full")
            Hands.press(KEYCODE_BACK)
            SystemClock.sleep(60)
            pic("banner-fading")
            SystemClock.sleep(2000)
            pic("banner-gone")
        }
        part("next-up-and-sleep") {
            held()
            bar("Sleep timer")
            ok()
            SystemClock.sleep(1000)
            pic("sleep")
            back()
            back()
        }
        part("online-and-file") {
            val movie = phone { browse("films") }.cards.first()
            page(Page.Title(movie.key), movie.title)
            goTo("More", KEYCODE_DPAD_RIGHT, 8)
            ok()
            find("Subtitles")
            ok()
            SystemClock.sleep(2000)
            pic("movie-subtitles")
            note("sheet: ${Hands.words.take(800)}")
            find("Search online")
            ok()
            SystemClock.sleep(3000)
            pic("search-online")
            note("search: ${Hands.words.take(800)}")
            back()
            runCatching { find("From a file") }.onSuccess { ok(); SystemClock.sleep(1500); pic("from-a-file"); note("file: ${Hands.words.take(600)}"); back() }
            back()
        }
    }

    @Test
    fun i20_twoToFourPictures() = walk("20") {
        val lumen = channel("Lumen")
        Hands.onMain { tv.pictures.strict = false }
        fun add(tag: String) {
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Multiview")
            ok()
            SystemClock.sleep(1500)
            pic("$tag-choose")
            find("Add a video")
            ok()
            SystemClock.sleep(1500)
            ok()
            SystemClock.sleep(4000)
            pic("$tag-added")
        }
        part("picture-in-picture") {
            e.watch(lumen)
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Picture in picture")
            ok()
            SystemClock.sleep(1500)
            pic("choose")
            ok()
            SystemClock.sleep(5000)
            pic("small")
            Hands.onMain { tv.watch.gone() }
            held()
            repeat(4) { down() }
            pic("in-the-small")
            right()
            pic("moved")
            left()
            ok()
            SystemClock.sleep(5000)
            pic("swapped")
            held()
            SystemClock.sleep(1000)
            pic("small-menu")
            goTo("Multiview")
            ok()
            SystemClock.sleep(4000)
            pic("multiview")
        }
        part("four") {
            for (n in 0 until 2) {
                held()
                goTo("Add")
                ok()
                SystemClock.sleep(1500)
                ok()
                SystemClock.sleep(5000)
                pic("grid-$n")
            }
            right()
            down()
            pic("ring-moved")
            held()
            SystemClock.sleep(1000)
            pic("tile-menu")
            back()
            ok()
            SystemClock.sleep(2500)
            pic("tile-full-screen")
            back()
            pic("grid-again")
            back()
            SystemClock.sleep(2500)
            pic("one-again")
        }
    }

    @Test
    fun i21_externalPlayer() = walk("21") {
        val lumen = channel("Lumen")
        part("default-always") {
            e.watch(lumen)
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Play in another app")
            ok()
            SystemClock.sleep(1200)
            pic("sheet")
            find("Default player")
            for (i in 0 until 3) if ("Always" !in Hands.focused) ok()
            pic("default-always")
            sees("Player for Lumen")
            find("Same as other videos")
            pic("for-lumen-before")
            note("the choice under Player for Lumen: ${Hands.focused}")
            find("Tallylamp")
            ok()
            SystemClock.sleep(800)
            pic("for-lumen-after")
            sees("Player for Lumen")
            back()
            Hands.onMain { tv.sheets.clear() }
        }
        part("again") {
            e.watch(lumen)
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Play in another app")
            ok()
            SystemClock.sleep(1200)
            pic("reopened")
            note(Hands.words.take(800))
            find("Test player")
            pic("test-player-selected")
            ok()
            SystemClock.sleep(3000)
            pic("opened-in-test-player")
            back()
            SystemClock.sleep(3000)
            pic("returned")
        }
        part("restore") {
            Hands.onMain { tv.settings.change { Settings() } }
        }
    }

    @Test
    fun i22_privateViewingAndAndroidHome() = walk("22") {
        val films = phone { browse("films") }.cards
        val movie = films[2]
        val other = films[3]
        fun place(key: String) = phone { library() }.`continue`.firstOrNull { it.key == key }?.progress?.pos
        phone { forgetAllHistory() }

        fun launcherOptions() {
            settings(Group.THIS_TV, "This TV")
            find("Show in Watch Next")
            if (!Hands.onMain { tv.settings.now[All.ThisTv.watchNext] }) ok()
            find("Tallylamp row on the home screen")
            if (!Hands.onMain { tv.settings.now[All.ThisTv.row] }) ok()
        }
        /** Home on the remote, and the few seconds until the launcher has what there is to show. */
        fun toHome() {
            val was = tv.launcher.times
            home()
            Hands.until("the launcher has been told", 90_000) { tv.launcher.times > was }
            SystemClock.sleep(3000)
        }
        fun returns() {
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("the app is in front again") { tv.isShown }
            SystemClock.sleep(2000)
        }

        part("watch-next") {
            launcherOptions()
            pic("launcher-on")
            page(Page.Title(movie.key), movie.title)
            SystemClock.sleep(1500)
            pic("movie-title")
            ok()
            Hands.until("plays", 60_000) { e.state.session?.key == movie.key }
            e.plays(movie.title, movie.key)
            SystemClock.sleep(1500)
            press(KEYCODE_MEDIA_FAST_FORWARD, KEYCODE_MEDIA_FAST_FORWARD)
            SystemClock.sleep(9000)
            pic("watching")
            toHome()
            house("the server has its place") { (place(movie.key) ?: 0.0) > 30 }
            note("tiles: ${d_tiles()}")
            expect("Watch Next has the movie", d_tiles().any { it.first == "next" && it.second == movie.title })
            d_sys(KEYCODE_DPAD_DOWN)
            SystemClock.sleep(1500)
            pic("watch-next-selected")
            d_toTile(movie.title)
            val at = place(movie.key)!!
            pic("watch-next-on-the-movie")
            d_sys(KEYCODE_DPAD_CENTER)
            Hands.until("the app is in front", 60_000) { tv.isShown }
            Hands.until("the movie plays", 60_000) { e.state.session?.key == movie.key }
            e.plays(movie.title, movie.key)
            SystemClock.sleep(1000)
            val now = tv.player.state.value.at
            pic("opened-from-watch-next")
            expect("it goes on at its place: $at, now $now", now > at - 15 && now < at + 40)
            back()
            SystemClock.sleep(800)
            if (tv.pages.top == Page.Watching) back()
        }
        part("row-tile") {
            returns()
            // Read as they stand in the box's list once the app is left, as a launcher reads them. One movie of the test household does not play in English by design: another tile is pressed.
            toHome()
            val uri = android.media.tv.TvContract.PreviewPrograms.CONTENT_URI
            val tiles = app.contentResolver.query(uri, null, null, null, null)!!.use { c ->
                buildList { while (c.moveToNext()) add(c.getString(c.getColumnIndexOrThrow(android.media.tv.TvContract.PreviewPrograms.COLUMN_TITLE)) to c.getString(c.getColumnIndexOrThrow(android.media.tv.TvContract.PreviewPrograms.COLUMN_INTENT_URI))) }
            }
            val (name, sends) = tiles.first { !it.first.startsWith("Sacred Lullaby") }
            note("the tile pressed: $name. This launcher keeps the row of a new app under \"Customize your Home screen\" until somebody adds it: the tile is pressed by the intent it sends.")
            app.startActivity(android.content.Intent.parseUri(sends, android.content.Intent.URI_INTENT_SCHEME).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("the app is in front", 60_000) { tv.isShown }
            SystemClock.sleep(6000)
            pic("row-tile-opened")
            note("the row tile opened ${tv.pages.top}, playing ${e.state.session?.key ?: e.state.card?.key}: ${Hands.words.take(300)}")
            expect("it opens what it names: $name", name in Hands.words || e.state.card?.title == name)
            Hands.onMain { hub.tuner.stop(); tv.only(Page.Home) }
        }
        part("privately") {
            returns()
            settings(Group.PEOPLE, "Profiles and locks")
            find("Watch privately")
            pic("private-switch")
            ok()
            holds("private") { hub.isPrivate }
            SystemClock.sleep(900)
            pic("private-on")
            back()
            page(Page.Title(other.key), other.title)
            SystemClock.sleep(1500)
            ok()
            Hands.until("plays", 60_000) { e.state.session?.key == other.key }
            e.plays(other.title, other.key)
            SystemClock.sleep(2000)
            press(KEYCODE_MEDIA_FAST_FORWARD, KEYCODE_MEDIA_FAST_FORWARD)
            SystemClock.sleep(6000)
            pic("private-watching")
            val screens = phone { screens() }.map { "${it.name}: ${it.playing?.title}" }
            note("what the household sees of the screens: $screens")
            expect("the household's list of devices names no title: $screens", screens.none { other.title in it })
            toHome()
            d_sys(KEYCODE_DPAD_DOWN)
            SystemClock.sleep(1500)
            pic("home-while-private")
            note("tiles while private: ${d_tiles()}")
            expect("no tile for what was watched privately", d_tiles().none { it.second == other.title })
            returns()
            pic("returned-promptly")
            expect("still private after a moment", hub.isPrivate)
            page(Page.Home, "Home")
            SystemClock.sleep(2000)
            pic("home-page-private")
            page(Page.History(), "History")
            SystemClock.sleep(2000)
            pic("history")
            expect("no private title in the history", other.title !in Hands.words && phone { history() }.items.none { it.card.key == other.key })
            expect("no private title in continue watching", phone { library() }.`continue`.none { it.key == other.key })
            settings(Group.HOUSE, "Provider connection")
            runCatching { find("Nothing is streaming") }
            ok()
            SystemClock.sleep(2500)
            pic("activity-log")
            expect("the activity log does not name it", other.title !in Hands.words)
            back()
        }
        part("five-minutes") {
            returns()
            page(Page.Home, "Home")
            Hands.onMain { hub.tuner.stop() }
            home()
            SystemClock.sleep(5 * 60_000 + 20_000)
            returns()
            SystemClock.sleep(1500)
            pic("back-after-five-minutes")
            holds("private watching has ended", 30_000) { !hub.isPrivate }
            SystemClock.sleep(1500)
            pic("after-five-minutes")
            note("after five minutes: ${Hands.words.take(400)}")
        }
        part("options-off") {
            returns()
            settings(Group.THIS_TV, "This TV")
            find("Show in Watch Next")
            ok()
            holds("off") { !tv.settings.now[All.ThisTv.watchNext] }
            pic("watch-next-off")
            toHome()
            d_sys(KEYCODE_DPAD_DOWN)
            SystemClock.sleep(2000)
            pic("home-without-watch-next")
            expect("nothing of ours is left in Watch Next: ${d_tiles()}", d_tiles().none { it.first == "next" })
            expect("the row is still there", d_tiles().any { it.first == "row" })
            returns()
            settings(Group.THIS_TV, "This TV")
            find("Tallylamp row on the home screen")
            ok()
            holds("off") { !tv.settings.now[All.ThisTv.row] }
            pic("row-off")
            home()
            SystemClock.sleep(9000)
            d_sys(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
            SystemClock.sleep(2000)
            pic("home-without-the-row")
            expect("nothing of ours is left on the home screen: ${d_tiles()}", d_tiles().isEmpty())
            returns()
        }
    }

    /** What this app has in the box's list of programs, as any launcher reads it: where, its title, and the line under it. */
    private fun d_tiles(): List<Triple<String, String, String>> = listOf("next" to android.media.tv.TvContract.WatchNextPrograms.CONTENT_URI, "row" to android.media.tv.TvContract.PreviewPrograms.CONTENT_URI).flatMap { (where, uri) ->
        app.contentResolver.query(uri, null, null, null, null)!!.use { c ->
            buildList {
                while (c.moveToNext()) add(Triple(where, c.getString(c.getColumnIndexOrThrow(android.media.tv.TvContract.PreviewPrograms.COLUMN_TITLE)).orEmpty(), c.getString(c.getColumnIndexOrThrow(android.media.tv.TvContract.PreviewPrograms.COLUMN_SHORT_DESCRIPTION)).orEmpty()))
            }
        }
    }

    /** On the box's own home screen: down the rows until the tile with the ring says [title]. */
    private fun d_toTile(title: String) {
        for (row in 0 until 4) {
            if (title in Hands.focused) return
            d_sys(KEYCODE_DPAD_DOWN)
        }
        throw AssertionError("no tile $title on the home screen, where the ring says \"${Hands.focused}\" and there is: ${Hands.words.take(400)}")
    }

    // Private watching over a restart is four runs, each a process of its own (app/evening.sh ... -w the one after it): left private and started again, first as it comes and then with "Stay private".

    @Test
    fun i22r1_leftPrivate() = d_leavesPrivate("22-1", stays = false)

    @Test
    fun i22r2_afterARestartItIsOver() = d_startsAfterIt("22-2", stays = false)

    @Test
    fun i22r3_leftPrivateToStay() = d_leavesPrivate("22-3", stays = true)

    @Test
    fun i22r4_afterARestartItStays() = d_startsAfterIt("22-4", stays = true)

    private fun d_leavesPrivate(id: String, stays: Boolean) {
        item = id
        File(shots, "notes-$id.txt").delete()
        e.begin()
        clean()
        settings(Group.PEOPLE, "Profiles and locks")
        if (stays) {
            find("Stay private after a restart")
            ok()
            holds("it stays") { tv.settings.now[All.Locks.privateStays] }
        }
        find("Watch privately")
        if (!hub.isPrivate) ok()
        holds("private") { hub.isPrivate }
        SystemClock.sleep(1200)
        pic("private-before-the-restart")
        File(app.filesDir, "walk-private").writeText("$stays")
        assertTrue("not as asked:\n" + wrong.joinToString("\n"), wrong.isEmpty())
    }

    private fun d_startsAfterIt(id: String, stays: Boolean) {
        val left = File(app.filesDir, "walk-private")
        org.junit.Assume.assumeTrue("the run before this one left the TV private", left.exists() && left.readText() == "$stays")
        item = id
        File(shots, "notes-$id.txt").delete()
        app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
        Hands.until("somebody is on it", 60_000) { tv.hub.value?.boot?.value?.profile != null }
        SystemClock.sleep(5000)
        pic("after-the-restart")
        holds(if (stays) "still private" else "private watching has ended") { hub.isPrivate == stays }
        settings(Group.PEOPLE, "Profiles and locks")
        find("Watch privately")
        SystemClock.sleep(900)
        pic("the-switch-after-the-restart")
        if (hub.isPrivate) {
            ok()
            holds("off again") { !hub.isPrivate }
        }
        Hands.onMain { tv.settings.change { Settings() } }
        left.delete()
        assertTrue("not as asked:\n" + wrong.joinToString("\n"), wrong.isEmpty())
    }

    @Test
    fun i23_catalogAndSavedLists() = walk("23") {
        val films = phone { browse("films") }.cards
        val samId = phone { boot() }.profiles.first { it.name == "Sam" }.id
        /** The number a head of a page says, such as "12 shows" or "Shows  12". */
        fun said(of: String) = Regex("([0-9][0-9,]*) $of").find(Hands.words)?.groupValues?.get(1)?.replace(",", "")?.toInt()
        /** A child makes every adult need a PIN, so the child goes before Sam loses his. */
        fun noChild() {
            phone { choose(samId, "2468") }
            for (p in phone { boot() }.profiles.filter { it.kind == "kid" }) d_forget(p.id)
        }
        try {
            part("child") {
                sam("2468")
                phone { addPerson(ProfileRequest("Mila", "kid", "", null)) }
                Hands.onMain { hub.greet() }
                SystemClock.sleep(2000)
                settings(Group.PEOPLE, "Profiles and locks")
                goTo("Mila")
                pic("child-selected")
                ok()
                goTo("Switch to Mila")
                pic("switch-selected")
                ok()
                holds("Mila is on the TV", 60_000) { tv.hub.value?.boot?.value?.profile?.name == "Mila" }
                SystemClock.sleep(2500)
                pic("child-on")
                page(Page.Shows, "Shows")
                SystemClock.sleep(3000)
                pic("child-shows")
                val landing = said("show")
                note("landing: ${Hands.words.take(900)}")
                find("Everything")
                pic("everything-selected")
                ok()
                Hands.until("all shows") { tv.pages.top is Page.Wall }
                SystemClock.sleep(2500)
                pic("child-everything")
                val wall = said("show")
                note("everything: ${Hands.words.take(900)}")
                val kid = phone { boot() }.profiles.first { it.kind == "kid" }.id
                phone { choose(kid) }
                val permitted = phone { browse("shows", limit = 200) }
                val titles = permitted.cards.map { it.title }
                phone { choose(samId, "2468") }
                note("the server permits this child ${permitted.total}: $titles")
                expect("the landing page counts what is permitted: $landing, and ${permitted.total}", landing == permitted.total)
                expect("Everything counts the same: $wall", wall == permitted.total)
                // Each tile of the wall, by the arrows.
                val met = mutableListOf<String>()
                for (i in 0 until permitted.total) {
                    met += Hands.ringOn
                    if (i % 6 == 5) { down(); left(5) } else right()
                    SystemClock.sleep(250)
                }
                expect("every tile is a permitted show: $met", met.all { m -> titles.any { m.startsWith("$it ") || m == it } } && titles.all { t -> met.any { it.startsWith("$t ") || it == t } })
                pic("child-last-tile")
                back()
                SystemClock.sleep(1500)
                pic("back-to-child-shows")
                expect("Back leads to Shows with the ring on Everything: ${Hands.ringOn}", tv.pages.top == Page.Shows && "Everything" in Hands.ringOn)
            }
            noChild()
            sam("")
            runBlocking(kotlinx.coroutines.Dispatchers.Main) { assertTrue(hub.choose(samId) == null) }
            Hands.until("Sam, and the list", 40_000) { hub.boot.value?.profile?.name == "Sam" && hub.lineup.value != null }

            part("movies-filters") {
                page(Page.Movies, "Movies")
                SystemClock.sleep(2500)
                pic("movies")
                find("Everything")
                ok()
                Hands.until("all movies") { tv.pages.top is Page.Wall }
                SystemClock.sleep(2500)
                pic("movies-everything")
                up()
                SystemClock.sleep(500)
                goTo("Genre", KEYCODE_DPAD_RIGHT, 6)
                pic("genre-selected")
                ok()
                sees("All genres")
                down()
                SystemClock.sleep(400)
                val genre = Hands.ringOn.trim().substringBefore("  ")
                pic("genre-choice")
                ok()
                holds("the wall is narrowed") { (tv.pages.top as? Page.Wall)?.filters?.active?.size == 1 }
                SystemClock.sleep(2500)
                val filters = (tv.pages.top as Page.Wall).filters
                note("chosen: $genre; the page is now $filters")
                pic("narrowed")
                down()
                SystemClock.sleep(400)
                right(2)
                SystemClock.sleep(600)
                val poster = Hands.ringOn
                pic("poster")
                ok()
                holds("its title") { tv.pages.top is Page.Title }
                SystemClock.sleep(2500)
                pic("title")
                back()
                SystemClock.sleep(2000)
                pic("back-to-poster")
                expect("the poster survives a visit to its title: was $poster, is ${Hands.ringOn}", Hands.ringOn == poster)
                expect("and so does the filter: ${(tv.pages.top as? Page.Wall)?.filters}", (tv.pages.top as? Page.Wall)?.filters == filters)
                back()
                SystemClock.sleep(2000)
                pic("back-from-the-narrowed-wall")
                note("Back from the narrowed wall leads to ${tv.pages.top}, ring ${Hands.ringOn}")
            }

            part("search") {
                Hands.onMain { hub.tuner.stop() }
                page(Page.Search(), "Search")
                pic("search")
                d_type("kingdom")
                SystemClock.sleep(3000)
                pic("typed")
                expect("the letter with the ring has a ring", d_ringed())
                for (i in 0 until 8) {
                    if (!Regex("^(\\S \\S|Space|Delete|Clear)( .*)?$").matches(Hands.ringOn.trim())) break
                    down()
                    SystemClock.sleep(400)
                }
                pic("best-answer")
                expect("no name of a channel is cut: ${Hands.cut}", Hands.cut.none { it == "Silverline" || it == "Marquee" || it == "Gusto Table" })
                // Down through the answers to the movies.
                val movies = phone { search("kingdom") }.groups.flatMap { it.cards }.filter { it.kind == "film" }.map { it.title }
                for (i in 0 until 10) {
                    if (movies.any { Hands.ringOn.startsWith("$it ") || Hands.ringOn.trim() == it }) break
                    down()
                    SystemClock.sleep(700)
                }
                expect("Down leads to a movie among the answers: ${Hands.ringOn}", movies.any { Hands.ringOn.startsWith(it) })
                pic("answer-selected")
                val answer = Hands.ringOn
                ok()
                SystemClock.sleep(3500)
                pic("answer-opened")
                back()
                if (tv.pages.top == Page.Watching) back()
                SystemClock.sleep(2500)
                pic("back-to-search")
                expect("the words and the ring are kept: ${Hands.ringOn}", tv.pages.top is Page.Search && "kingdom" in Hands.words && Hands.ringOn == answer)
                back()
                SystemClock.sleep(1200)
                pic("search-left")
                Hands.onMain { hub.tuner.stop() }
                page(Page.Search(), "Search")
                SystemClock.sleep(1000)
                pic("search-again")
                sees("Recent searches")
                expect("the word is offered again", "kingdom" in Hands.words)
            }

            part("voice") {
                page(Page.Search(), "Search")
                if ("Speak" !in Hands.words) {
                    note("this box offers no speech service: there is no microphone button")
                    return@part
                }
                // From the first letter up to the row of the field, and along it to the microphone.
                up()
                SystemClock.sleep(400)
                if ("Speak" !in Hands.ringOn) left()
                SystemClock.sleep(400)
                expect("the microphone is reached: ${Hands.ringOn}", "Speak" in Hands.ringOn)
                pic("microphone-selected")
                ok()
                SystemClock.sleep(2500)
                pic("android-asks")
                note("Android's question: ${Hands.words.take(300)}")
                expect("Android asks about the microphone", "record audio" in Hands.words.lowercase() || "microphone" in Hands.words.lowercase())
                for (i in 0 until 4) {
                    if (Hands.focused.contains("Don", ignoreCase = true)) break
                    d_sys(KEYCODE_DPAD_DOWN)
                }
                pic("deny-selected")
                d_sys(KEYCODE_DPAD_CENTER)
                Hands.until("the app is in front again", 30_000) { tv.isShown }
                SystemClock.sleep(1500)
                pic("denied")
                sees("can't use the microphone")
                expect("the ring is still on the microphone: ${Hands.ringOn}", "Speak" in Hands.ringOn)
                ok()
                SystemClock.sleep(2500)
                pic("retry")
                note("on the retry: ${Hands.words.take(300)}")
                if ("record audio" in Hands.words.lowercase()) {
                    for (i in 0 until 4) {
                        if (Hands.focused.contains("While using", ignoreCase = true)) break
                        d_sys(KEYCODE_DPAD_UP)
                    }
                    pic("allow-selected")
                    d_sys(KEYCODE_DPAD_CENTER)
                    Hands.until("the app is in front again", 30_000) { tv.isShown }
                }
                SystemClock.sleep(1000)
                pic("listening")
                SystemClock.sleep(12_000)
                pic("after-listening")
                note("after listening: ${Hands.words.take(300)}")
                expect("the ring stays somewhere: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            }

            part("events") {
                page(Page.Events, "Events")
                SystemClock.sleep(3000)
                pic("events")
                val all = phone { games("week") }.events
                val undated = phone { games("undated") }.events
                note("events this week: ${all.map { "${it.title} [${it.state}, ${it.feeds.size} feeds]" }.take(12)}; without a time: ${undated.map { it.title }.take(8)}")
                if (undated.isNotEmpty()) {
                    tab("No time")
                    down()
                } else down()
                SystemClock.sleep(800)
                val event = Hands.ringOn
                pic("event-selected")
                ok()
                SystemClock.sleep(3500)
                pic("event-first")
                note("event, first time: ${Hands.words.take(500)}")
                d_backToEvents("first")
                expect("the board has its ring on the same game: ${Hands.ringOn}", Hands.ringOn.take(24) == event.take(24))
                ok()
                SystemClock.sleep(3500)
                pic("event-second")
                note("event, second time: ${Hands.words.take(500)}")
                expect("the same game comes on again", tv.pages.top == Page.Watching)
                d_backToEvents("second")
                Hands.onMain { hub.tuner.stop() }
                guideOn("Lumen")
                ok()
                e.plays("Lumen", channel("Lumen").key)
                SystemClock.sleep(800)
                pic("channel-preview")
                ok()
                holds("full screen") { tv.pages.top == Page.Watching }
                SystemClock.sleep(1500)
                pic("channel-full")
                expect("the way back to the game is whole: ${Hands.cut}", Hands.cut.none { it.startsWith("Back to ") })
                Hands.onMain { hub.tuner.stop() }
                val show = film("Masquerade and Orchard")
                phone { seen(show.key, false) }
                page(Page.Title(show.key), show.title)
                SystemClock.sleep(2000)
                pic("show-title")
                ok()
                Hands.until("an episode plays", 60_000) { e.state.session?.key?.startsWith("s:") == true }
                e.plays("the episode")
                SystemClock.sleep(1500)
                pic("episode")
                expect("it is the episode that is named: ${Hands.words.take(200)}", "Masquerade and Orchard" in Hands.words || "Pilot" in Hands.words)
                back()
                if (tv.pages.top == Page.Watching) back()
                Hands.onMain { hub.tuner.stop() }
            }

            part("watchlist-undo") {
                for (c in phone { library() }.watchlist) phone { watchlist(c.key, false) }
                for (r in phone { reminders() }) phone { forgetReminder(r.key) }
                val a = films[0]
                val b = films[1]
                phone { watchlist(b.key, true) }
                phone { watchlist(a.key, true) }
                Hands.onMain { hub.stale() }
                page(Page.MyList, "Watchlist")
                SystemClock.sleep(2000)
                pic("watchlist")
                find(a.title)
                pic("item-selected")
                held()
                goTo("Remove from watchlist")
                pic("remove-selected")
                ok()
                sees("Removed")
                SystemClock.sleep(800)
                pic("removed")
                house("it is off the list") { phone { library() }.watchlist.map { it.key } == listOf(b.key) }
                down()
                Hands.focusOn("Undo")
                pic("on-undo")
                ok()
                house("back on the list") { phone { library() }.watchlist.map { it.key }.toSet() == setOf(a.key, b.key) }
                SystemClock.sleep(2000)
                pic("undone")
                // And the last one there is, which leaves an empty page behind it.
                phone { watchlist(b.key, false) }
                Hands.onMain { hub.stale() }
                SystemClock.sleep(2000)
                find(a.title)
                held()
                goTo("Remove from watchlist")
                ok()
                sees("Your watchlist is empty")
                sees("Undo")
                pic("last-one-removed")
                down()
                Hands.focusOn("Undo")
                pic("empty-on-undo")
                ok()
                house("the last one is back") { phone { library() }.watchlist.map { it.key } == listOf(a.key) }
                SystemClock.sleep(2000)
                pic("empty-undone")
                expect("the ring is on something: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            }

            part("history") {
                phone { forgetAllHistory() }
                val show = film("Masquerade and Orchard")
                val episode = phone { title(show.key) }.seasons.first().episodes.first()
                for (c in listOf(films[0], films[1], Card(key = episode.key, kind = "episode", title = episode.name))) {
                    Hands.onMain { hub.tuner.stop(); tv.only(Page.Home); tv.watch(c) }
                    e.plays(c.title)
                    SystemClock.sleep(36_000)
                    Hands.onMain { hub.tuner.stop() }
                    SystemClock.sleep(1500)
                }
                house("three in the history", 40_000) { phone { history() }.items.size == 3 }
                Hands.onMain { hub.stale() }
                page(Page.History(), "History")
                SystemClock.sleep(2500)
                pic("history")
                val top = { t: String -> Hands.where(t)?.top ?: -1 }
                expect("newest first: ${top(episode.name)}, ${top(films[1].title)}, ${top(films[0].title)}", top(episode.name) in 0 until top(films[1].title) && top(films[1].title) < top(films[0].title))
                up()
                SystemClock.sleep(500)
                for (i in 0 until 5) { if (Hands.ringOn.startsWith("Everything")) break; left() }
                pic("kind-selected")
                ok()
                sees("Channels")
                goTo("Movies")
                pic("kind-choice")
                ok()
                SystemClock.sleep(1500)
                pic("movies-only")
                expect("movies and no episode", films[1].title in Hands.words && episode.name !in Hands.words)
                ok()
                find("Channels")
                ok()
                SystemClock.sleep(1500)
                pic("channels-none")
                sees("Nothing matches")
                back()
                SystemClock.sleep(1500)
                pic("back-from-empty-channels")
                note("Back from the empty list of channels: ${tv.pages.top}, ring ${Hands.ringOn}")
                expect("Back leads away, with a ring", tv.pages.top != Page.History() && Hands.ringOn.isNotEmpty())
                page(Page.History(), "History")
                SystemClock.sleep(2000)
                up()
                SystemClock.sleep(500)
                goTo("Hide what's on now", KEYCODE_DPAD_RIGHT, 4)
                pic("hide-on-now-selected")
                ok()
                SystemClock.sleep(1500)
                pic("hide-on-now")
                ok()
                goTo("Only still available", KEYCODE_DPAD_RIGHT, 3)
                ok()
                SystemClock.sleep(2500)
                pic("only-available")
                ok()
                SystemClock.sleep(1500)
                phone { forgetAllHistory() }
                page(Page.Home, "Home")
                page(Page.History(), "History")
                SystemClock.sleep(2500)
                pic("empty-history")
                sees("Nothing watched yet")
                back()
                SystemClock.sleep(1500)
                pic("back-from-empty")
                expect("Back leads away, with a ring: ${tv.pages.top} ${Hands.ringOn}", tv.pages.top !is Page.History && Hands.ringOn.isNotEmpty())
            }
        } finally {
            runCatching { noChild() }
            runCatching { sam("") }
        }
    }

    @Test
    fun i24_householdServicesAndReaders() = walk("24") {
        val port = address.substringAfterLast(':').toInt()
        fun web(method: String, url: String, json: String? = null): String {
            val request = okhttp3.Request.Builder().url(url).header("Origin", address).method(method, json?.toRequestBody("application/json".toMediaType())).build()
            return e.phone.http.newCall(request).execute().use { check(it.isSuccessful) { "$method $url: ${it.code} ${it.body.string()}" }; it.body.string() }
        }
        /** The row of Settings that says [row], with the ring on it. */
        fun row(group: Group, row: String) {
            settings(group, row)
            find(row)
            SystemClock.sleep(600)
        }
        fun onRow(what: String, row: String) = expect("$what: the ring is on \"$row\": ${Hands.ringOn}", row in Hands.ringOn)

        through { d ->
            part("activity") {
                row(Group.HOUSE, "Nothing is streaming")
                pic("connection-row")
                d.refuse = Regex("GET /api/line/log.*")
                ok()
                sees("Try again")
                SystemClock.sleep(600)
                pic("activity-unavailable")
                d.refuse = null
                goTo("Try again")
                ok()
                SystemClock.sleep(2500)
                pic("activity-read-again")
                back()
                SystemClock.sleep(900)
                onRow("closed", "Nothing is streaming")
                e.watch(channel("Lumen"))
                SystemClock.sleep(6000)
                Hands.onMain { hub.tuner.stop() }
                SystemClock.sleep(2000)
                row(Group.HOUSE, "Nothing is streaming")
                ok()
                SystemClock.sleep(2500)
                pic("activity")
                expect("what was just watched is in it", "Lumen" in Hands.words)
                val line = Hands.ringOn
                ok()
                SystemClock.sleep(1200)
                pic("activity-row")
                sees("Close")
                ok()
                SystemClock.sleep(900)
                pic("row-closed")
                expect("Close leads back to the line: ${Hands.ringOn}", Hands.ringOn == line)
                back()
                SystemClock.sleep(900)
                pic("activity-closed")
                onRow("Back from the log", "Nothing is streaming")
            }
            part("trakt") {
                web("PUT", "$address/api/services/trakt", """{"clientId":"stand-in-app"}""")
                row(Group.HOUSE, "Trakt")
                pic("trakt-row")
                ok()
                Hands.focusOn(tallylamp.tv.services.CONNECT_TRAKT)
                pic("trakt-connect")
                ok()
                sees("Enter this code at")
                SystemClock.sleep(900)
                pic("trakt-code")
                val code = checkNotNull(Hands.find(Regex("CODE\\d+"))) { Hands.words }
                val panel = address.substringBeforeLast(':') + ":" + (port + 1)
                web("GET", "$panel/_fake/trakt/_approve?code=$code")
                sees("Connected as")
                SystemClock.sleep(900)
                pic("trakt-connected")
                goTo(tallylamp.tv.services.SHARE_PLAYBACK)
                val was = phone { trakt() }.playing
                d.refuse = Regex("PUT /api/trakt.*")
                ok()
                SystemClock.sleep(300)
                pic("switch-on-its-way")
                sees("The door says no")
                SystemClock.sleep(600)
                pic("switch-refused")
                expect("the server keeps what it had", phone { trakt() }.playing == was)
                d.refuse = null
                goTo("Disconnect")
                pic("disconnect-selected")
                ok()
                Hands.focusOn("Cancel")
                pic("disconnect-asks")
                ok()
                SystemClock.sleep(1200)
                pic("disconnect-canceled")
                expect("still connected", phone { trakt() }.connected)
                expect("the ring is back on Disconnect: ${Hands.ringOn}", "Disconnect" in Hands.ringOn)
                back()
                SystemClock.sleep(900)
                pic("trakt-closed")
                onRow("Trakt closed", "Trakt")
            }
            part("opensubtitles") {
                phone { saveSubtitleService(tallylamp.core.wire.SubtitleServiceEdit(key = "stand-in-key", username = "stand-in-user", password = "stand-in-password")) }
                row(Group.HOUSE, "OpenSubtitles")
                pic("subtitles-row")
                ok()
                sees("Signed in as stand-in-user")
                SystemClock.sleep(900)
                pic("subtitles-sheet")
                note("OpenSubtitles: ${Hands.words.take(500)}")
                goTo(tallylamp.tv.services.REMOVE_OS)
                pic("remove-selected")
                ok()
                Hands.focusOn("Cancel")
                pic("remove-asks")
                ok()
                SystemClock.sleep(1200)
                pic("remove-canceled")
                expect("the key is still there", phone { services() }.subtitles.hasKey)
                expect("the ring is back on Remove: ${Hands.ringOn}", tallylamp.tv.services.REMOVE_OS in Hands.ringOn)
                back()
                SystemClock.sleep(900)
                pic("subtitles-closed")
                onRow("OpenSubtitles closed", "OpenSubtitles")
                phone { removeSubtitleService() }
            }
        }
        part("licenses") {
            row(Group.ABOUT, "Licenses")
            pic("licenses-row")
            ok()
            SystemClock.sleep(1500)
            pic("licenses")
            val first = Hands.ringOn
            ok()
            SystemClock.sleep(1500)
            pic("license")
            down(4)
            SystemClock.sleep(600)
            pic("license-scrolled")
            back()
            SystemClock.sleep(900)
            pic("licenses-again")
            expect("Back restores the line: ${Hands.ringOn}", Hands.ringOn == first)
            goTo("Archivo, the typeface")
            ok()
            sees("SIL OPEN FONT LICENSE")
            pic("font-license")
            down(14)
            SystemClock.sleep(900)
            pic("font-license-end")
            sees("OTHER DEALINGS IN THE FONT SOFTWARE")
            back()
            SystemClock.sleep(900)
            expect("back on that line: ${Hands.ringOn}", "Archivo, the typeface" in Hands.ringOn)
            back()
            SystemClock.sleep(900)
            pic("about-again")
            onRow("Licenses closed", "Licenses")
        }
        part("log") {
            fun logs() = web("GET", "$address/api/logs")
            val before = logs()
            row(Group.ABOUT, "Send a log to your server")
            pic("log-row")
            ok()
            sees("Read it first")
            goTo("Read it first")
            pic("read-first-selected")
            ok()
            SystemClock.sleep(2500)
            pic("preview")
            down(3)
            SystemClock.sleep(600)
            pic("preview-scrolled")
            down(40)
            SystemClock.sleep(900)
            pic("preview-far-down")
            back()
            SystemClock.sleep(900)
            pic("back-to-the-sheet")
            expect("Back leads to Read it first: ${Hands.ringOn}", "Read it first" in Hands.ringOn)
            back()
            SystemClock.sleep(900)
            pic("back-to-the-row")
            onRow("the sheet closed", "Send a log")
            SystemClock.sleep(3000)
            expect("reading it sends nothing", logs() == before)
        }
    }

    @Test
    fun i25_settingsAndSystemReturns() = walk("25") {
        val switches = (All.screen.filter { it.kind == tallylamp.core.settings.Kind.Switch }.map { it.label } +
            listOf("Give this device priority", "Autoplay next episode", "Show video preview"))
        // What would change who may do what, or do something that stays done, is not pressed here: each has its own walk.
        val notHere = listOf("Require", "Remember PIN", "Lock now", "Watch privately", "Always ask", "Refresh", "Forget", "Reset", "Sync", "Switch profile", "Add profile")

        /** Android's own page is up, over ours: keys go to it through the shell. */
        fun androids() = "Allow display over other apps" in Hands.words || !tv.isShown

        /** Down through every row of a section. What opens something else is opened, gone down in, and left with Back, which has to lead to the row it was opened from. */
        fun rows(tag: String, g: Group, pickers: Boolean): Int {
            var n = 0
            var last = ""
            var opened = 0
            while (n < 70) {
                val here = Hands.focused.trim()
                if (here == last) break
                last = here
                if (n % 12 == 0) pic("$tag-${g.name.lowercase()}-row-${n + 1}")
                if (pickers && switches.none { here.startsWith(it) } && notHere.none { it in here }) {
                    val page = tv.pages.top
                    val stands = d_at()
                    ok()
                    SystemClock.sleep(700)
                    if (Hands.focused.trim() != here || tv.sheets.any || tv.pages.top != page) {
                        if (opened++ < 1) pic("$tag-${g.name.lowercase()}-opened-$opened")
                        down()
                        SystemClock.sleep(200)
                        back()
                        SystemClock.sleep(600)
                        if (tv.sheets.any) { back(); SystemClock.sleep(500) }
                        SystemClock.sleep(300)
                        // The arrows of a dial change its value, and with the margins the whole page moves by a little: the line is the same one all the same.
                        val same = Hands.focused.trim().take(14) == here.take(14) && kotlin.math.abs(d_at().top - stands.top) < 40
                        if (here.startsWith("Screen margins")) Hands.onMain { tv.settings.change { it.without(All.ThisTv.sides).without(All.ThisTv.ends) } }
                        expect("$tag ${g.name}: Back restores \"$here\", and the ring is on \"${Hands.focused.trim()}\"", same)
                        if (!same) return n
                    } else note("$tag ${g.name}: OK on \"$here\" opens nothing")
                }
                down()
                SystemClock.sleep(250)
                n++
            }
            pic("$tag-${g.name.lowercase()}-bottom")
            return n
        }

        fun sections(tag: String, pickers: Boolean, only: Int? = null) {
            settings(Group.THIS_TV, "This TV")
            back()
            SystemClock.sleep(600)
            val met = mutableListOf<String>()
            for (i in 0 until Group.entries.size) {
                val g = Group.entries.firstOrNull { Hands.focused.trim().startsWith(it.label) } ?: break
                if (g.name in met) break
                met += g.name
                part("$tag-${g.name}") {
                    pic("$tag-${g.name.lowercase()}-section")
                    right()
                    SystemClock.sleep(900)
                    val count = rows(tag, g, pickers)
                    note("$tag ${g.name}: $count rows")
                    expect("$tag ${g.name}: a row has the ring at the bottom", Hands.ringOn.isNotEmpty())
                    back()
                    SystemClock.sleep(700)
                    expect("$tag ${g.name}: Back leads to the section: ${Hands.focused.trim()}", Hands.focused.trim().startsWith(g.label))
                    down()
                    SystemClock.sleep(900)
                }
            }
            note("$tag: sections walked: $met")
            expect("$tag: every section was walked: $met", met.size == (only ?: Group.entries.size))
        }

        sections("normal", pickers = true)
        Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.ThisTv.sides, 6).with(All.ThisTv.ends, 6) } }
        e.watch(list.first { it.plain })
        sections("large", pickers = false)
        Hands.onMain { tv.settings.change { Settings() } }

        part("who-is-watching") {
            settings(Group.THIS_TV, "This TV")
            back()
            SystemClock.sleep(600)
            goTo("Profiles and locks")
            right()
            SystemClock.sleep(900)
            goTo("Switch profile")
            pic("switch-profile-selected")
            ok()
            Hands.until("the faces") { tv.pages.top == Page.People }
            SystemClock.sleep(1500)
            pic("whos-watching")
            back()
            Hands.until("Settings again") { tv.pages.top is Page.Settings }
            SystemClock.sleep(2000)
            pic("back-from-whos-watching")
            expect("Back leads to the line it was opened from: ${Hands.ringOn}", "Switch profile" in Hands.ringOn)
        }

        part("child") {
            val samId = phone { boot() }.profiles.first { it.name == "Sam" }.id
            sam("2468")
            val kid = phone { addPerson(ProfileRequest("Mila", "kid", "", null)) }.id
            try {
                runBlocking(kotlinx.coroutines.Dispatchers.Main) { assertTrue(hub.choose(kid) == null) }
                Hands.until("the child", 40_000) { hub.boot.value?.profile?.kind == "kid" }
                Hands.onMain { hub.tuner.stop() }
                page(Page.Settings(), "Settings")
                SystemClock.sleep(1500)
                pic("child-settings")
                var at = 0
                while (at++ < 4 && Group.entries.none { Hands.focused.trim().startsWith(it.label) }) left()
                up(14)
                SystemClock.sleep(600)
                val met = mutableListOf<String>()
                for (i in 0 until Group.entries.size) {
                    val g = Group.entries.firstOrNull { Hands.focused.trim().startsWith(it.label) } ?: break
                    if (g.name in met) break
                    met += g.name
                    right()
                    SystemClock.sleep(900)
                    rows("child", g, pickers = false)
                    back()
                    SystemClock.sleep(700)
                    down()
                    SystemClock.sleep(900)
                }
                note("a child's sections: $met")
            } finally {
                phone { choose(samId, "2468") }
                d_forget(kid)
                sam("")
                runBlocking(kotlinx.coroutines.Dispatchers.Main) { hub.choose(samId) }
            }
        }

        // What needs Android's leave: left once, refused once on Android's own page, and granted once.
        val pkg = app.packageName
        for ((group, setting) in listOf(Group.THIS_TV to All.ThisTv.boot, Group.THIS_TV to All.ThisTv.wake, Group.RECORDINGS to All.Recordings.wake)) {
            val tag = setting.id.replace('.', '-')
            part("permission-$tag") {
                Hands.shell("appops set $pkg SYSTEM_ALERT_WINDOW default")
                Hands.onMain { tv.settings.choose(setting, false) }
                settings(group, setting.label)
                find(setting.label)
                fun off() = !tv.settings.now[setting]
                fun onRow(when_: String) = expect("$when_: the ring is on the row: ${Hands.ringOn}", setting.label in Hands.ringOn)
                pic("$tag-off")
                // Left alone.
                ok()
                sees("Permission required")
                pic("$tag-asks")
                goTo("Cancel", KEYCODE_DPAD_RIGHT, 3)
                ok()
                SystemClock.sleep(900)
                pic("$tag-cancelled")
                expect("canceled: the switch is off", off())
                onRow("canceled")
                // Refused on Android's page.
                ok()
                sees("Open Android settings")
                ok()
                SystemClock.sleep(3000)
                pic("$tag-android-page")
                note("Android's page: ${Hands.words.take(400)}")
                if (androids()) {
                    d_sys(KEYCODE_BACK)
                    Hands.until("back from Android's page", 30_000) { !androids() }
                }
                SystemClock.sleep(1800)
                pic("$tag-back-without-it")
                expect("refused: the switch is off", off())
                if (tv.sheets.any) back()
                SystemClock.sleep(900)
                onRow("refused")
                // Granted there.
                ok()
                sees("Open Android settings")
                ok()
                SystemClock.sleep(3000)
                if (androids()) {
                    for (i in 0 until 20) {
                        if ("Tallylamp" in Hands.focused) break
                        d_sys(KEYCODE_DPAD_DOWN)
                    }
                    pic("$tag-ours-there")
                    d_sys(KEYCODE_DPAD_CENTER)
                    SystemClock.sleep(1000)
                    pic("$tag-allowed-there")
                    d_sys(KEYCODE_BACK)
                    Hands.until("back from Android's page", 30_000) { !androids() }
                } else {
                    // No page of Android's for it on this box: the command the sheet names does it.
                    note("this box has no page for it: ${Hands.words.take(300)}")
                    Hands.shell("appops set $pkg SYSTEM_ALERT_WINDOW allow")
                }
                SystemClock.sleep(2500)
                pic("$tag-back-with-it")
                expect("granted: the switch is on", !off())
                if (tv.sheets.any) { pic("$tag-granted-sheet"); ok() }
                SystemClock.sleep(900)
                pic("$tag-on")
                onRow("granted")
                Hands.onMain { tv.settings.choose(setting, false) }
                Hands.shell("appops set $pkg SYSTEM_ALERT_WINDOW default")
            }
        }

        part("sign-out") {
            settings(Group.THIS_TV, "This TV")
            find("Sign out")
            pic("sign-out-row")
            ok()
            sees("Sign out of this TV?")
            pic("sign-out-warning")
            back()
            SystemClock.sleep(900)
            pic("sign-out-back")
            expect("Back restores the row: ${Hands.ringOn}", "Sign out" in Hands.ringOn)
        }
        part("copy") {
            settings(Group.THIS_TV, "This TV")
            find("Copy settings")
            ok()
            SystemClock.sleep(1500)
            pic("copy")
            back()
            SystemClock.sleep(900)
            pic("copy-back")
            expect("Back restores the row: ${Hands.ringOn}", "Copy settings" in Hands.ringOn)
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
                SystemClock.sleep(900)
                pic("failed-read-back")
                expect("the rows are still there", "Sign out" in Hands.words && "Copy settings" in Hands.ringOn)
            }
        }
    }

    /** With app/evening.sh -u newer.apk: the server has a newer app. It runs twice, the second time with Android's leave to install. */
    @Test
    fun i25u_stagedUpdate() {
        val allowed = app.packageManager.canRequestPackageInstalls()
        item = if (allowed) "25u-2" else "25u-1"
        File(shots, "notes-$item.txt").delete()
        e.begin()
        settings(Group.THIS_TV, "TV app version")
        find("TV app version")
        holds("the server's newer app is known", 60_000) { tv.updates.state.value !is tallylamp.tv.box.Updates.State.None }
        SystemClock.sleep(900)
        pic("version-row-offered")
        ok()
        sees("Update available")
        SystemClock.sleep(900)
        pic("update-offered")
        goTo("Later", KEYCODE_DPAD_RIGHT, 4)
        pic("later-selected")
        ok()
        SystemClock.sleep(1200)
        pic("later-chosen")
        expect("the sheet is closed and the ring is on the row: ${Hands.ringOn}", "Update available" !in Hands.words && "TV app version" in Hands.ringOn)
        reopen()
        settings(Group.THIS_TV, "TV app version")
        find("TV app version")
        SystemClock.sleep(900)
        pic("version-row")
        ok()
        SystemClock.sleep(1500)
        pic("version-sheet")
        goTo("Update", KEYCODE_DPAD_DOWN, 4)
        ok()
        if (!allowed) {
            sees("Permission required")
            SystemClock.sleep(900)
            pic("leave-is-asked")
            back()
            SystemClock.sleep(900)
            pic("back-from-asking")
        } else {
            val asks = { runner.uiAutomation.rootInActiveWindow?.packageName?.toString().orEmpty().let { it.isNotEmpty() && it != app.packageName } }
            Hands.until("Android asks", 60_000) { asks() }
            SystemClock.sleep(1500)
            pic("android-confirms")
            d_sys(KEYCODE_BACK)
            Hands.until("back in the app", 30_000) { !asks() }
            SystemClock.sleep(2500)
            pic("back-from-android")
            expect("the ring is on something: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
        }
        assertTrue("not as asked:\n" + wrong.joinToString("\n"), wrong.isEmpty())
    }

    // ---- the second list, L1 to L16 ----

    private fun beacon(): Card = phone { search("BEACON ONE") }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && "BEACON ONE" in it.title.uppercase() } }

    @Test
    fun n01_largeCaptionsAboveTheBanner() = walk("L1") {
        part("captions-at-150") {
            val c = beacon()
            Hands.onMain { hub.tuner.stop(); tv.watch(c) }
            Hands.until("plays", 60_000) { e.state.session?.key == c.key }
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Subtitles")
            ok()
            SystemClock.sleep(1500)
            find("Spanish")
            ok()
            SystemClock.sleep(2000)
            find("Subtitle size")
            right(2)
            pic("size-150")
            note("size now ${Hands.onMain { hub.boot.value?.prefs?.subtitleSize }}")
            Hands.until("a line stands", 40_000) { tv.player.glass!!.frame.saying.isNotEmpty() }
            SystemClock.sleep(800)
            pic("beside-the-sheet")
            back()
            SystemClock.sleep(2000)
            ok()
            SystemClock.sleep(2000)
            pic("above-the-banner")
            Hands.press(KEYCODE_BACK)
            SystemClock.sleep(80)
            pic("banner-fading")
            SystemClock.sleep(2000)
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
        fun statistics() = "Dropped frames" in Hands.words
        fun facts(tag: String) {
            SystemClock.sleep(1200)
            pic(tag)
            expect("$tag: no statistics over what is shown", !statistics())
        }
        part("overlays") {
            Hands.onMain { tv.watch.gone() }
            SystemClock.sleep(1200)
            pic("statistics-alone")
            expect("the statistics are on", statistics())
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
            SystemClock.sleep(900)
            // A typed digit is taken after a moment: the picture is made at once.
            press(KEYCODE_1)
            Hands.until("the digit is up") { e.state.typed != null }
            SystemClock.sleep(150)
            val shot = Hands.now()
            val cornerFree = !statistics()
            val cut = Hands.cut
            if (e.state.typed != null) back()
            step++
            Hands.keep("%s-%02d-number".format(item, step), shot)
            expect("number: no statistics beside the digits", cornerFree)
            expect("number: no name of a channel is cut: $cut", cut.none { "Teams" in it })
            Hands.until("the digit is gone") { e.state.typed == null }
            Hands.onMain { tv.watch.gone() }
            SystemClock.sleep(1500)
            pic("statistics-back")
            expect("with the overlays off the statistics are in their corner again", statistics() && tv.pages.top == Page.Watching)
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
            pic("back-to-the-menu")
            back()
            SystemClock.sleep(900)
            pic("back-to-guide")
            expect("the guide, with nothing over it", tv.pages.top == Page.Guide && !tv.sheets.any)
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
        val names = listOf("Full screen", "Guide", "Channel list", "Group list", "Player controls", "Multiview")
        /** Up to the tabs, and along them to one, without stepping off their end into the menu. */
        fun toTabs(name: String) {
            for (i in 0 until 14) {
                if (names.any { Hands.ringOn.trim().startsWith(it) }) break
                if ("Identify button" in Hands.ringOn) down() else up()
                SystemClock.sleep(350)
            }
            for (i in 0 until 8) {
                val here = names.indexOfFirst { Hands.ringOn.trim().startsWith(it) }
                if (here == names.indexOf(name)) return
                if (here < names.indexOf(name)) right() else left()
                SystemClock.sleep(400)
            }
            throw AssertionError("no tab $name, only \"${Hands.ringOn}\"")
        }
        fun fits(what: String) = expect("$what: nothing is cut: ${Hands.cut}", Hands.cut.isEmpty())
        part("tabs") {
            settings(Group.REMOTE, "Customize remote buttons")
            find("Customize remote buttons")
            ok()
            SystemClock.sleep(1500)
            pic("page")
            toTabs("Full screen")
            SystemClock.sleep(600)
            pic("full-screen-tab")
            fits("Full screen")
            toTabs("Player controls")
            SystemClock.sleep(900)
            pic("player-controls-tab")
            fits("Player controls")
        }
        part("changed-badge") {
            toTabs("Full screen")
            SystemClock.sleep(900)
            find("Rewind")
            pic("rewind-selected")
            ok()
            SystemClock.sleep(600)
            pic("key-sheet")
            goTo("Long press")
            pic("long-press-selected")
            ok()
            find("Last channel watched")
            pic("action-selected")
            ok()
            SystemClock.sleep(600)
            pic("action-given")
            back()
            SystemClock.sleep(800)
            pic("changed")
            expect("the ring is back on Rewind: ${Hands.ringOn}", "Rewind" in Hands.ringOn)
            expect("says Changed", "Changed" in Hands.words)
            expect("the word is whole: ${Hands.cut}", "Changed" !in Hands.cut)
        }
        part("all-at-once") {
            back()
            SystemClock.sleep(1500)
            pic("back-in-settings")
            expect("Back leads to the line that opened the buttons: ${Hands.ringOn}", "Customize remote buttons" in Hands.ringOn)
            find("Buttons as in TiviMate")
            ok()
            SystemClock.sleep(1500)
            pic("tivimate-asks")
            val yes = Hands.where("Change buttons")
            val no = Hands.where("Cancel")
            expect("both answers are on the screen: $yes, $no", yes != null && no != null && yes.bottom <= 1080 && no.bottom <= 1080)
            fits("the sheet of changes")
            back()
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
        Hands.onMain { tv.pictures.strict = false }
        part("four-tiles") {
            e.watch(channel("Lumen"))
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Multiview")
            ok()
            SystemClock.sleep(1500)
            pic("multiview-empty")
            for (n in 0 until 3) {
                if (n > 0) held() else Unit
                goTo("Add")
                ok()
                SystemClock.sleep(1500)
                down(n)
                ok()
                SystemClock.sleep(5000)
                pic("tiles-${n + 2}")
            }
            right()
            pic("ring-right")
            down()
            pic("ring-down")
            left()
            up()
            held()
            SystemClock.sleep(1000)
            pic("tile-menu")
            back()
            back()
            SystemClock.sleep(2500)
            pic("one-again")
        }
        part("corner") {
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Picture in picture")
            ok()
            SystemClock.sleep(1500)
            down()
            ok()
            SystemClock.sleep(5000)
            Hands.onMain { tv.watch.gone() }
            held()
            repeat(4) { down() }
            pic("small-focused")
            left()
            pic("moved-left")
            down()
            pic("moved-down")
            back()
            pic("after-back")
        }
    }

    @Test
    fun n10_playInAnotherAppWhenTheDefaultIsAlways() = walk("L10") {
        part("always") {
            e.watch(channel("Lumen"))
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Play in another app")
            ok()
            SystemClock.sleep(1200)
            find("Default player")
            for (i in 0 until 3) if ("Always" !in Hands.focused) ok()
            pic("default-always")
            sees("Player for Lumen")
            find("Same as other videos")
            pic("for-lumen")
            note("same as other videos: ${Hands.focused}")
            find("Tallylamp")
            val was = Hands.focused
            ok()
            SystemClock.sleep(800)
            pic("pressed")
            expect("the choice is not stuck: '$was' then '${Hands.focused}'", Hands.focused != was)
            find("Default player")
            for (i in 0 until 3) if ("Never" !in Hands.focused) ok()
            pic("default-never")
            back()
        }
    }

    @Test
    fun n11_bulkWatchedUndo() = walk("L11") {
        val show = film("Masquerade and Orchard")
        Hands.eventually("its episodes") { phone { title(show.key) }.seasons.isNotEmpty() }
        fun season() = phone { title(show.key) }.seasons.first { it.number == 1 }.episodes
        fun onlyTheFirst() {
            phone { seen(show.key, false) }
            phone { seen(season().first().key, true) }
            Hands.onMain { hub.stale() }
            SystemClock.sleep(1500)
        }
        fun quiet() = Hands.until("the sentence has gone", 25_000) { tv.notices.now == null }
        /** The row from its first tile to its last, with a picture of each end. */
        fun ends(tag: String) {
            quiet()
            down()
            SystemClock.sleep(500)
            for (i in 0 until 10) { if (season().first().name in Hands.ringOn) break; left() }
            SystemClock.sleep(900)
            pic("$tag-first-episodes")
            right(9)
            SystemClock.sleep(1200)
            pic("$tag-last-episodes")
            left(9)
            SystemClock.sleep(600)
            up()
            SystemClock.sleep(500)
            expect("$tag: the ring is on the season's tab again: ${Hands.ringOn}", Hands.ringOn.startsWith("Season 1"))
        }
        fun toTab() {
            page(Page.Title(show.key), show.title)
            SystemClock.sleep(1500)
            goTo("Season 1", KEYCODE_DPAD_DOWN, 4)
        }
        fun marks() {
            held()
            pic("menu")
            goTo("Mark season 1 as watched")
            pic("line-selected")
            ok()
            house("all watched") { season().all { it.seen } }
            SystemClock.sleep(1000)
        }
        part("all-ten") {
            onlyTheFirst()
            toTab()
            ends("before")
            marks()
            pic("all-watched")
            ends("all-watched")
        }
        part("season-and-undo") {
            onlyTheFirst()
            toTab()
            marks()
            down()
            Hands.focusOn("Undo")
            pic("on-undo")
            ok()
            house("episode 1 alone is watched") { season().filter { it.seen }.map { it.key } == listOf(season().first().key) }
            SystemClock.sleep(1500)
            pic("undone")
            ends("undone")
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
        try {
            part("select-all") {
                Hands.onMain { hub.stale() }
                page(Page.MyList, "Watchlist")
                SystemClock.sleep(2500)
                pic("watchlist")
                sees("Protected recordings")
                goTo("Select multiple", KEYCODE_DPAD_RIGHT, 6)
                pic("select-multiple-selected")
                ok()
                SystemClock.sleep(1200)
                pic("selecting")
                up()
                SystemClock.sleep(500)
                goTo("Select all", KEYCODE_DPAD_RIGHT, 4)
                pic("select-all-selected")
                ok()
                SystemClock.sleep(900)
                pic("all-selected")
                sees("Remove 1")
                back()
                SystemClock.sleep(1200)
                pic("after-back")
                expect("still on the watchlist and no longer selecting: ${tv.pages.top}", tv.pages.top == Page.MyList && "Select multiple" in Hands.words && "Remove 1" !in Hands.words)
                expect("the ring is back on Select multiple: ${Hands.ringOn}", "Select multiple" in Hands.ringOn)
            }
            part("protected") {
                page(Page.MyList, "Watchlist")
                SystemClock.sleep(1500)
                goTo("Select multiple", KEYCODE_DPAD_RIGHT, 6)
                ok()
                SystemClock.sleep(900)
                down(4)
                SystemClock.sleep(900)
                pic("at-the-bottom-while-selecting")
                expect("no protected recording can be reached while selecting: ${Hands.ringOn}", "Kept Program" !in Hands.words && "Protected recordings" !in Hands.words)
                ok()
                SystemClock.sleep(700)
                pic("movie-ticked")
                sees("Remove 1")
                ok()
                SystemClock.sleep(700)
                pic("movie-unticked")
                sees("Nothing selected")
                up()
                SystemClock.sleep(500)
                goTo("Nothing selected", KEYCODE_DPAD_LEFT, 3)
                pic("nothing-selected-selected")
                ok()
                SystemClock.sleep(900)
                pic("nothing-selected-pressed")
                expect("nothing is said to be removed", "Removed" !in Hands.words)
                sees("Protected recordings")
                expect("the ring is back on Select multiple: ${Hands.ringOn}", "Select multiple" in Hands.ringOn)
            }
            part("remove") {
                goTo("Select multiple", KEYCODE_DPAD_RIGHT, 6)
                ok()
                SystemClock.sleep(900)
                up()
                SystemClock.sleep(500)
                goTo("Select all", KEYCODE_DPAD_RIGHT, 4)
                ok()
                goTo("Remove 1", KEYCODE_DPAD_LEFT, 3)
                pic("remove-selected")
                ok()
                sees("Removed 1 from your watchlist")
                house("the recording is still kept") { phone { recordings() }.any { it.id == r.id && it.keep } }
                SystemClock.sleep(900)
                pic("removed")
                down()
                Hands.focusOn("Undo")
                pic("on-undo")
                ok()
                house("the movie is back") { phone { library() }.watchlist.map { it.key } == listOf(movie.key) }
                SystemClock.sleep(2000)
                pic("undone")
            }
        } finally {
            phone { removeRecording(r.id) }
        }
    }

    @Test
    fun n14_filteredEmptyPages() = walk("L14") {
        part("history") {
            // What can no longer be played: a recording that was watched and then deleted. Nothing else is in the history.
            val c = list.first { it.plain }
            val r = phone { record(RecordRequest(c.key, 0, now + 90, "Gone Program", fromReel = true)) }
            house("it has a picture", 60_000) { phone { recordings() }.first { it.id == r.id }.since > 0 }
            SystemClock.sleep(45_000)
            phone { stopRecording(r.id) }
            val card = phone { recordings() }.first { it.id == r.id }.card
            phone { forgetAllHistory() }
            Hands.onMain { hub.tuner.stop(); tv.watch(card) }
            Hands.until("the recording plays", 60_000) { e.state.session?.key == card.key }
            SystemClock.sleep(38_000)
            Hands.onMain { hub.tuner.stop() }
            house("it is in the history", 40_000) { phone { history() }.items.size == 1 }
            phone { removeRecording(r.id) }
            house("and can no longer be played") { phone { history(playable = true) }.items.isEmpty() && phone { history(playable = false) }.items.size == 1 }
            Hands.onMain { hub.stale() }
            page(Page.History(), "History")
            SystemClock.sleep(2500)
            pic("history-with-what-is-gone")
            up()
            SystemClock.sleep(500)
            goTo("Only still available", KEYCODE_DPAD_RIGHT, 6)
            pic("only-available-selected")
            val words = Hands.where("Only still available")
            val round = Hands.where("Clear")
            expect("the buttons stand in one line: $words and $round", words != null && round != null && kotlin.math.abs(words.centerY() - round.centerY()) <= 2)
            ok()
            SystemClock.sleep(3000)
            pic("filtered-empty")
            sees("Nothing matches")
            sees("Nothing you watched can still be played")
            notSees("Nothing watched yet")
            expect("the ring stays on the filter: ${Hands.ringOn}", "Only still available" in Hands.ringOn)
            down()
            SystemClock.sleep(500)
            goTo("Show everything", KEYCODE_DPAD_DOWN, 3)
            pic("show-everything-selected")
            ok()
            SystemClock.sleep(3000)
            pic("everything")
            holds("the filter is off") { hub.boot.value?.prefs?.historyPlayable != true }
            expect("what was watched is there again", "Deleted recording" in Hands.words || "Gone Program" in Hands.words)
            expect("the ring is on something: ${Hands.ringOn}", Hands.ringOn.isNotEmpty())
            back()
            SystemClock.sleep(1000)
            pic("back-from-history")
        }
        part("shows-all-hidden") {
            settings(Group.TITLES, "TV show genres")
            find("TV show genres")
            pic("genres-row")
            ok()
            sees("Hide all")
            goTo("Hide all")
            pic("hide-all-selected")
            ok()
            SystemClock.sleep(3000)
            pic("all-hidden")
            back()
            SystemClock.sleep(1000)
            pic("back-to-settings")
            page(Page.Shows, "Shows")
            SystemClock.sleep(4000)
            pic("shows-all-hidden")
            note("shows: ${Hands.words.take(500)}; the server: ${phone { browse("shows", limit = 1) }.total}")
            notSees("Your provider has nothing")
            notSees("No shows yet")
            find("Everything")
            pic("everything-selected")
            ok()
            SystemClock.sleep(2500)
            pic("everything-with-all-hidden")
            note("everything: ${Hands.words.take(500)}")
            back()
            SystemClock.sleep(1500)
            // And back on, by the same sheet.
            settings(Group.TITLES, "TV show genres")
            find("TV show genres")
            ok()
            sees("Show all")
            SystemClock.sleep(900)
            pic("sheet-again")
            goTo("Show all", KEYCODE_DPAD_UP, 8)
            ok()
            SystemClock.sleep(3000)
            pic("all-shown-again")
            back()
            house("no genre is hidden") { phone { hiddenThings() }.groups.none { it.key.startsWith("shows:") } }
            page(Page.Shows, "Shows")
            SystemClock.sleep(3000)
            pic("shows-again")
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
        part("tivimate") {
            settings(Group.REMOTE, "Buttons as in TiviMate")
            find("Buttons as in TiviMate")
            ok()
            sees("Change buttons")
            pic("diff")
            find("Change buttons")
            ok()
            SystemClock.sleep(800)
            e.watch(channel("Lumen"))
            Hands.onMain { tv.watch.gone() }
            val was = e.state.session?.key
            press(KEYCODE_CHANNEL_UP)
            holds("channel up zaps", 30_000) { e.state.session?.key != was }
            pic("channel-up")
            press(KEYCODE_CHANNEL_DOWN)
            holds("channel down zaps back", 30_000) { e.state.session?.key == was }
            pic("channel-down")
            Hands.onMain { tv.watch.gone() }
            held()
            SystemClock.sleep(800)
            pic("held-ok")
            back()
            settings(Group.REMOTE, "Default buttons")
            find("Default buttons")
            ok()
            SystemClock.sleep(800)
            if (tv.sheets.any) { ok() }
            pic("defaults-restored")
        }
        part("back-twice") {
            page(Page.Home, "Home")
            Hands.onMain { hub.tuner.stop() }
            back()
            SystemClock.sleep(600)
            pic("back-once")
            note("after one Back: ${Hands.words.take(300)}")
            Hands.press(KEYCODE_BACK)
            SystemClock.sleep(2000)
            pic("back-twice")
        }
        part("home-row") {
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            Hands.until("back") { tv.isShown }
            note("the tiles of the box's home screen are pressed by launcher.ColdPressTest (evening.sh -t) with the app closed, and HomeScreenTest: run with the whole suite")
        }
    }
}
