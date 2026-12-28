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

    // ---- hands that go by what the app says of its own screen, which costs next to nothing on a loaded machine ----

    /** Arrows one way until the ring says [what]; false where the column has ended first. */
    private fun a_to(what: String, code: Int = KEYCODE_DPAD_DOWN, most: Int = 40): Boolean {
        var stuck = 0
        for (i in 0..most) {
            val was = Hands.ringOn
            if (what in was) return true
            press(code)
            val end = SystemClock.elapsedRealtime() + 700
            while (Hands.ringOn == was && SystemClock.elapsedRealtime() < end) SystemClock.sleep(40)
            stuck = if (Hands.ringOn == was) stuck + 1 else 0
            if (stuck == 3) break
        }
        return what in Hands.ringOn
    }

    /** [what], below or above in the column. */
    private fun a_find(what: String) {
        if (a_to(what) || a_to(what, KEYCODE_DPAD_UP, 60)) return
        throw AssertionError("no way to \"$what\", only to \"${Hands.ringOn}\"")
    }

    /** Waits for the ring to say [what], and writes down where it stood instead. */
    private fun a_ringOn(tag: String, what: String, ms: Long = 8000): Boolean = runCatching { Hands.until(what, ms) { what in Hands.ringOn } }.isSuccess.also { expect("$tag: the ring is on \"$what\"" + if (it) "" else ", not on \"${Hands.ringOn}\"", it) }

    /** Whether anything on the screen is described so to a screen reader. */
    private fun a_described(what: String): Boolean {
        fun walk(n: android.view.accessibility.AccessibilityNodeInfo?): Boolean = n != null && n.refresh() && (n.contentDescription?.toString() == what || (0 until n.childCount).any { walk(n.getChild(it)) })
        SystemClock.sleep(300)
        return walk(runner.uiAutomation.rootInActiveWindow)
    }

    /** Whether the switch under the ring stands on; null where the ring is on no switch. */
    private fun a_switch(): Boolean? {
        fun walk(n: android.view.accessibility.AccessibilityNodeInfo?, under: Boolean): Boolean? {
            if (n == null || !n.refresh()) return null
            val ring = under || n.isFocused
            if (ring && n.isCheckable) return n.isChecked
            for (i in 0 until n.childCount) walk(n.getChild(i), ring)?.let { return it }
            return null
        }
        SystemClock.sleep(300)
        return walk(runner.uiAutomation.rootInActiveWindow, false)
    }

    /** A section of Settings with the ring in its rows. */
    private fun a_settings(g: Group) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home) }
        SystemClock.sleep(700) // the page it may have been on goes first, or it would stand where it was
        Hands.onMain { tv.open(Page.Settings(g.name)) }
        Hands.until("the section ${g.label}", 40_000) { tv.pages.top is Page.Settings && g.label in Hands.ringOn }
        SystemClock.sleep(500)
        right()
        Hands.until("the rows of ${g.label}, not \"${Hands.ringOn}\"", 20_000) { Hands.ringOn.isNotEmpty() && Hands.ringOn.trim() != g.label }
    }

    private val a_places = listOf("Search", "Home", "Guide", "Events", "Movies", "Shows", "Recordings", "Watchlist", "Settings")
    /** An entry of the menu says its sign's name and its word: "Guide Guide". */
    private fun a_isRail(ring: String) = a_places.any { ring.trim() == it || ring.trim() == "$it $it" }
    private val a_onRail get() = a_isRail(Hands.ringOn)

    /** By the menu at the side, as with a remote: Left until it is open, along it, OK. */
    private fun a_rail(to: String, tag: String? = null) {
        for (i in 0 until 14) {
            if (a_onRail) break
            left()
            SystemClock.sleep(250)
        }
        if (!a_to(to, KEYCODE_DPAD_DOWN, 10) && !a_to(to, KEYCODE_DPAD_UP, 12)) throw AssertionError("no way to \"$to\" in the menu, only to \"${Hands.ringOn}\"")
        if (tag != null) pic(tag)
        ok()
    }

    /** To Home as with a remote: Back, and from the guide, which Back leaves for the picture, by the menu. */
    private fun a_backHome() {
        for (i in 0 until 6) {
            if (Hands.onMain { tv.pages.top == Page.Home && !tv.sheets.any }) return
            if (Hands.onMain { tv.pages.top == Page.Guide && !tv.sheets.any }) a_rail("Home") else back()
            SystemClock.sleep(700)
        }
        expect("Back leads to Home, not only to ${Hands.onMain { tv.pages.top.id }}", false)
    }

    /** In the guide, to [c]'s row by the arrows. */
    private fun a_row(c: Card) {
        Hands.until("the guide", 40_000) { tv.pages.top == Page.Guide && e.desk?.grid?.channel != null }
        for (i in 0 until 3) if (e.desk!!.on == On.GROUPS) right()
        if (e.desk!!.grid.channel?.key == c.key) return
        // By its number, as with a remote that has digits; a channel without one is looked for from the top.
        if (c.number > 0) {
            for (d in "${c.number}") press(KEYCODE_0 + (d - '0'))
            if (runCatching { Hands.until("the row of ${c.title}", 20_000) { e.desk!!.grid.channel?.key == c.key } }.isSuccess) return SystemClock.sleep(1000)
        }
        Hands.onMain { e.desk!!.goToRow(0) }
        for (i in 0 until 150) {
            if (e.desk!!.grid.channel?.key == c.key) return
            press(KEYCODE_DPAD_DOWN)
            SystemClock.sleep(150)
        }
        throw AssertionError("${c.title} is not in the guide")
    }

    /** Every other device is signed out, as on a phone under Devices: then this TV is the only one there is. */
    private fun a_alone() {
        var cookie = ""
        fun call(method: String, path: String, body: String? = null): String {
            val c = java.net.URL("$address$path").openConnection() as java.net.HttpURLConnection
            c.requestMethod = method
            c.setRequestProperty("Origin", address)
            if (cookie.isNotEmpty()) c.setRequestProperty("Cookie", cookie)
            if (body != null) {
                c.doOutput = true
                c.setRequestProperty("Content-Type", "application/json")
                c.outputStream.use { it.write(body.toByteArray()) }
            }
            check(c.responseCode < 300) { "$method $path: ${c.responseCode}" }
            c.headerFields["Set-Cookie"]?.let { cookie = it.joinToString("; ") { one -> one.substringBefore(';') } }
            return c.inputStream.use { it.readBytes().decodeToString() }
        }
        val boot = org.json.JSONObject(call("POST", "/api/signin", """{"password":"evening-lamp","screen":"Cleaner","kind":"phone"}"""))
        val sam = boot.getJSONArray("profiles").let { p -> (0 until p.length()).map(p::getJSONObject).first { it.getString("name") == "Sam" }.getString("id") }
        call("POST", "/api/profile", """{"id":"$sam"}""")
        val me = Hands.onMain { hub.boot.value!!.screen!!.id }
        val all = org.json.JSONArray(call("GET", "/api/screens"))
        for (i in 0 until all.length()) all.getJSONObject(i).let { if (it.getString("id") != me && !it.optBoolean("this")) call("DELETE", "/api/screens/${it.getString("id")}") }
        call("POST", "/api/signout")
    }

    private fun a_comeBack() = runBlocking {
        e.ok(e.phone.signIn("evening-lamp", "Phone", "phone"))
        e.ok(e.phone.choose(e.ok(e.phone.boot()).profiles.first { it.name == "Sam" }.id))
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
        val plain = list.filter { it.plain }
        val a = plain[1]
        val free = plain[3]
        val b = plain[5]
        sam("2468")
        for (c in listOf(a, b)) phone { changeChannel(c.key, ChannelChange(locked = true)) }
        Hands.onMain { hub.stale() }
        Hands.until("locked here") { hub.lineup.value?.get(a.key)?.lock == "shut" && hub.lineup.value?.get(b.key)?.lock == "shut" }

        fun plays(c: Card) = holds("${c.title} plays", 60_000) { e.state.session?.key == c.key && e.state.shut == null }
        fun pad() = holds("the pad is up", 30_000) { tv.locks.asks != null }
        fun noPad(tag: String) = expect("$tag: no PIN is asked", Hands.onMain { tv.locks.asks == null && e.state.shut == null })
        fun choose(time: String) {
            val kept = if (time == "10 minutes") 10 else 0
            val same = Hands.onMain { hub.boot.value?.locks?.minutes } == kept
            a_settings(Group.PEOPLE)
            a_find("Remember PIN for")
            pic("remember-row-before-$time".replace(' ', '-'))
            ok()
            a_find(time)
            pic("choose-$time".replace(' ', '-'))
            ok()
            SystemClock.sleep(2500)
            if (same) expect("choosing what is chosen already asks for no PIN", tv.locks.asks == null)
            if (tv.locks.asks != null) {
                pic("rules-want-the-pin")
                expect("the choices stay under the pad", "Until the app restarts" in Hands.words)
                types("2468")
                SystemClock.sleep(2500)
            }
            a_ringOn("chosen $time", "Remember PIN for")
            holds("$time is kept") { hub.boot.value?.locks?.minutes == kept }
            pic("chosen-$time".replace(' ', '-'))
        }
        /** "Lock now" where it is offered. */
        fun lockNow(tag: String) {
            a_find("Lock now")
            pic("$tag-lock-now-selected")
            ok()
            sees("Locked again")
            holds("nothing is open") { hub.boot.value?.locks?.open == false }
            pic("$tag-locked-again")
        }
        part("ask-every-time") {
            choose("Ask every time")
            expect("nothing is open, so Lock now is not offered", "Lock now" !in Hands.words)
            back()
            back()
            a_backHome()
            a_rail("Guide", "rail-guide")
            a_row(a)
            pic("guide-on-locked")
            ok()
            pad()
            pic("pad")
            types("2468")
            plays(a)
            pic("after-the-pin")
            ok() // the second OK fills the screen
            holds("full screen") { tv.pages.top == Page.Watching }
            pic("full-screen")
            press(KEYCODE_CHANNEL_UP)
            holds("another channel", 60_000) { e.state.session != null && e.state.session?.key != a.key && e.state.shut == null }
            SystemClock.sleep(1500)
            pic("changed-channel")
            press(KEYCODE_CHANNEL_DOWN)
            holds("back at it, and it asks", 30_000) { e.state.shut?.key == a.key || tv.locks.asks != null || e.state.trouble?.resume?.key == a.key }
            SystemClock.sleep(1500)
            pic("returned-asks")
            if (tv.locks.asks == null) {
                a_ringOn("the locked channel come to by the arrows", "Enter the PIN")
                ok()
            }
            pad()
            pic("asked-again")
            back()
            SystemClock.sleep(800)
            a_ringOn("Back from the pad", "Enter the PIN")
            pic("back-from-the-pad")
            expect("it does not play without the PIN", Hands.onMain { e.state.session?.key != a.key })
        }
        part("ten-minutes") {
            e.watch(free)
            choose("10 minutes")
            back()
            back()
            a_backHome()
            a_rail("Guide")
            a_row(a)
            ok()
            pad()
            pic("ten-pad")
            types("2468")
            plays(a)
            pic("ten-first-open")
            a_row(b)
            pic("second-selected")
            ok()
            plays(b)
            noPad("the second locked channel")
            pic("second-without-pin")
            a_row(a)
            ok()
            plays(a)
            noPad("the first again")
            pic("window-holds")
            e.watch(free)
            a_settings(Group.PEOPLE)
            a_find("Lock now")
            a_ringOn("the row says until when", "Open until")
            note("row: ${Hands.ringOn}")
            lockNow("window")
            back()
            back()
            a_backHome()
            a_rail("Guide")
            a_row(a)
            ok()
            pad()
            pic("asked-after-lock-now")
            back()
            SystemClock.sleep(800)
            pic("back-from-pad-after-lock-now")
        }
        part("expiry") {
            a_row(a)
            ok()
            pad()
            types("2468")
            plays(a)
            val opened = now
            a_row(free)
            ok()
            plays(free)
            SystemClock.sleep(((opened + 615) - now).coerceAtLeast(0) * 1000) // the ten minutes, and a little
            note("${(now - opened)} s after the PIN")
            e.guide()
            a_row(b)
            pic("expired-selected")
            ok()
            pad()
            pic("asked-after-expiry")
            back()
        }
        part("settings-pin") {
            e.watch(free)
            a_settings(Group.PEOPLE)
            a_find("Require a PIN for Settings")
            pic("require-selected")
            ok()
            SystemClock.sleep(2500)
            // Ten minutes after the last PIN the rules want one again.
            if (tv.locks.asks != null) {
                pic("require-wants-the-pin")
                types("2468")
                SystemClock.sleep(2500)
                a_ringOn("after the pad", "Require a PIN for Settings")
            }
            holds("Settings ask") { hub.boot.value?.locks?.settings == true }
            SystemClock.sleep(1000)
            pic("require-on")
            a_find("Always ask for a PIN in Settings")
            pic("always-selected")
            val had = Hands.onMain { tv.settings.now[All.Locks.channelsOnly] }
            ok()
            holds("the setting changed") { tv.settings.now[All.Locks.channelsOnly] != had }
            pic("always-on")
            back()
            pic("back-to-the-sections")
            back()
            holds("out of Settings") { tv.pages.top !is Page.Settings }
            // A channel is open with a PIN, and Settings asks all the same.
            a_backHome()
            a_rail("Guide")
            a_row(a)
            ok()
            SystemClock.sleep(1500)
            if (tv.locks.asks != null) types("2468")
            plays(a)
            expect("channels are open", Hands.onMain { hub.boot.value?.locks?.open == true })
            a_rail("Settings", "settings-selected-while-open")
            sees("Settings are locked", 20_000)
            pic("settings-pad")
            types("2468")
            sees("Profiles and locks")
            holds("the pad is gone") { tv.locks.asks == null }
            pic("settings-open")
            back()
            a_backHome()
            a_rail("Settings")
            sees("Settings are locked", 20_000)
            pic("settings-pad-again")
            back()
            SystemClock.sleep(1000)
            pic("back-from-settings-pad")
            expect("Back leaves the pad and Settings", Hands.onMain { tv.locks.asks == null && tv.pages.top !is Page.Settings })
        }
        part("startup-pin") {
            val screen = Hands.onMain { hub.boot.value!!.screen!!.id }
            phone { saveLocks(screen, LockRules(10, true, false)) }
            holds("the TV knows") { hub.boot.value?.locks?.start == true }
            Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0) }
            Hands.onMain { tv.only(Page.Home) }
            reopen()
            holds("the closed page") { tv.pages.top == Page.Closed }
            SystemClock.sleep(1000)
            pic("closed")
            Hands.shell("cmd connectivity airplane-mode enable")
            SystemClock.sleep(4000)
            reopen()
            holds("the closed page without a server") { tv.pages.top == Page.Closed }
            SystemClock.sleep(3000)
            pic("closed-offline")
            types("2468")
            SystemClock.sleep(8000)
            pic("closed-offline-after-the-pin")
            expect("still closed without a server", Hands.onMain { tv.pages.top == Page.Closed })
            online()
            holds("what was said of the server goes once it is heard", 40_000) { hub.away.value == null }
            SystemClock.sleep(1500)
            expect("the page no longer says that the server cannot be reached", "Can't reach" !in Hands.words)
            pic("closed-server-back")
            // A TV that started without hearing from the server, and the PIN typed as soon as it can be, before the app has asked again: one try has to do.
            sam("") // so that the way in behind the door asks for no PIN of Sam's: Ada's opens the app
            through { d ->
                val behind = Hands.onMain { hub.boot.value!!.screen!!.id }
                phone { saveLocks(behind, LockRules(10, true, false)) }
                holds("the TV knows") { hub.boot.value?.locks?.start == true }
                d.refuse = Regex("GET /api/boot.*")
                reopen()
                holds("closed, and the server not heard") { tv.pages.top == Page.Closed && hub.away.value != null }
                SystemClock.sleep(20_000) // by now it asks again only every quarter of a minute
                d.refuse = null
                for (d2 in "1357") press(KEYCODE_0 + (d2 - '0'))
                a_ringOn("four digits lead to the check mark", "Done")
                pic("typed-as-the-server-is-back")
                expect("four digits are there", "4 digits" in Hands.words)
                ok()
                holds("in at the first try", 40_000) { tv.pages.top != Page.Closed }
                SystemClock.sleep(1500)
                pic("in")
                phone { saveLocks(behind, LockRules(0, false, false)) }.let { }
            }
        }
    }

    @Test
    fun i04_guideGroupsAndPreview() = walk("04") {
        part("preview-off") {
            a_settings(Group.GUIDE)
            a_find("Show video preview")
            pic("preview-row-selected")
            ok()
            holds("preview off") { !tv.settings.now[All.Guide.window] }
            pic("preview-off")
            back()
            pic("back-to-sections")
            back()
            holds("out of Settings") { tv.pages.top !is Page.Settings }
            a_backHome()
            a_rail("Guide", "rail-guide")
            Hands.until("the guide", 40_000) { tv.pages.top == Page.Guide && e.desk?.grid?.channel != null }
            SystemClock.sleep(1000)
            pic("guide-without-preview")
            expect("on the program that is on now", Hands.onMain { e.desk!!.grid.here.program?.let { p -> p.start <= now && p.stop > now } == true })
            ok()
            holds("full screen at the first OK", 40_000) { tv.pages.top == Page.Watching }
            SystemClock.sleep(2500)
            pic("full-screen")
            back()
            SystemClock.sleep(1000)
            pic("back-from-full-screen")
        }
        part("preview-first") {
            a_settings(Group.GUIDE)
            a_find("Show video preview")
            ok()
            holds("preview on") { tv.settings.now[All.Guide.window] }
            pic("preview-on-again")
            a_find("Press OK on a live program")
            pic("ok-row-selected")
            ok()
            a_find("Preview first")
            pic("ok-choices")
            ok()
            holds("preview first") { tv.settings.now[All.Guide.ok] == tallylamp.core.settings.FirstOk.WINDOW }
            a_ringOn("after the choice", "Press OK on a live program")
            pic("ok-chosen")
            back()
            back()
            Hands.onMain { hub.tuner.stop() }
            a_backHome()
            a_rail("Guide")
            Hands.until("the guide", 40_000) { tv.pages.top == Page.Guide && e.desk?.grid?.channel != null }
            down()
            val row = e.desk!!.grid.channel!!
            SystemClock.sleep(600)
            pic("before-ok")
            ok()
            holds("plays in the corner", 40_000) { tv.pages.top == Page.Guide && e.state.session?.key == row.key }
            SystemClock.sleep(3000)
            pic("previewed")
            ok()
            holds("the second OK fills the screen") { tv.pages.top == Page.Watching }
            SystemClock.sleep(2500)
            pic("filled")
            back()
            holds("Back is the guide") { tv.pages.top == Page.Guide }
            SystemClock.sleep(1000)
            pic("back-to-guide")
            expect("on the same channel", e.desk?.grid?.channel?.key == row.key)
        }
        part("time-travel") {
            if (Hands.onMain { tv.pages.top != Page.Guide }) a_rail("Guide")
            Hands.until("the guide", 40_000) { tv.pages.top == Page.Guide && e.desk?.grid?.channel != null }
            down(2)
            val key = e.desk!!.grid.channel!!.key
            fun cell() = Hands.onMain { e.desk!!.grid.here.program }
            fun onNow() = cell()?.let { it.start <= now && it.stop > now } == true
            var n = 0
            while (onNow() && n++ < 4) right()
            SystemClock.sleep(600)
            pic("future-cell")
            expect("on a program to come", cell()?.let { it.start > now } == true)
            back()
            SystemClock.sleep(600)
            pic("back-to-now")
            expect("Back returns to now, on the same channel", onNow() && e.desk!!.grid.channel?.key == key && tv.pages.top == Page.Guide)
            fun moment() = Hands.onMain { e.desk!!.grid.cursor.moment }
            val t0 = moment()
            e.hold(KEYCODE_DPAD_LEFT, 1200)
            SystemClock.sleep(1500)
            pic("held-left")
            val t1 = moment()
            note("held Left: ${(t0 - t1) / 3600.0} h")
            expect("one day back", t0 - t1 in 22 * 3600..26 * 3600)
            e.hold(KEYCODE_DPAD_RIGHT, 1200)
            SystemClock.sleep(1500)
            pic("held-right")
            val t2 = moment()
            note("held Right: ${(t2 - t1) / 3600.0} h")
            expect("one day on", t2 - t1 in 22 * 3600..26 * 3600)
            if (!Hands.onMain { e.desk!!.grid.cursor.onNow }) back()
            val row = e.desk!!.grid.channel!!.name
            val program = cell()?.title
            left()
            SystemClock.sleep(1200)
            pic("groups")
            expect("on the groups", e.desk!!.on == On.GROUPS)
            left()
            SystemClock.sleep(1200)
            pic("rail")
            a_ringOn("Left of the groups is the menu", "Guide")
            back()
            SystemClock.sleep(1200)
            pic("back-from-rail")
            expect("Back from the menu is the groups", e.desk?.on == On.GROUPS)
            right()
            SystemClock.sleep(1000)
            pic("original-row")
            expect("the original row and program", e.desk?.on == On.GRID && e.desk?.grid?.channel?.name == row && cell()?.title == program)
        }
        part("large-nine-rows") {
            Hands.onMain {
                tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.Guide.rows, 9).with(All.Guide.twoLineTitles, true).with(All.Guide.twoLineNames, true).with(All.Guide.numbers, true) }
            }
            e.guide()
            SystemClock.sleep(1500)
            pic("large-two-lines-names-and-numbers")
            // What the narrow cells at the left edge are of, to read the picture by.
            note("first rows: " + Hands.onMain { list.take(4).map { it.key to it.title } }.joinToString("; ") { (key, name) -> name + ": " + phone { channel(key, 1) }.schedule.filter { p -> p.e > now - 3600 }.take(3).joinToString(", ") { p -> p.t } })
            down(6)
            SystemClock.sleep(800)
            pic("large-further-down")
            Hands.onMain { tv.settings.choose(All.Guide.names, false) }
            SystemClock.sleep(1500)
            pic("large-numbers-without-names")
            Hands.onMain { tv.settings.choose(All.Guide.names, true); tv.settings.choose(All.Guide.numbers, false) }
            SystemClock.sleep(1500)
            pic("large-names-without-numbers")
            Hands.onMain { tv.settings.choose(All.Guide.names, false) }
            SystemClock.sleep(1500)
            pic("large-neither-logos-stay")
        }
    }

    @Test
    fun i05_restoreAProviderGroup() = walk("05") {
        fun onGroups() {
            if (Hands.onMain { tv.pages.top != Page.Guide }) { a_backHome(); a_rail("Guide") }
            Hands.until("the guide", 40_000) { tv.pages.top == Page.Guide && e.desk?.grid?.channel != null }
            if (e.desk!!.on != On.GROUPS) left()
            expect("on the groups", e.desk!!.on == On.GROUPS)
        }
        fun menuOfGroups(tag: String) {
            held()
            a_find("Show or hide groups")
            pic("$tag-menu")
            ok()
            sees("Visible groups on this TV")
            SystemClock.sleep(800)
        }
        /** Off, on, and both seen again after Back. */
        fun offAndOn(id: String, name: String, tag: String) {
            fun off() = id in Hands.onMain { tv.settings.now[All.Channels.groupsOff] }
            a_find(name)
            expect("$tag: the switch is on", a_switch() == true)
            pic("$tag-on")
            ok()
            holds("$tag: off on this TV") { off() }
            expect("$tag: the switch is off", a_switch() == false)
            pic("$tag-off")
            ok()
            holds("$tag: on again") { !off() }
            expect("$tag: the switch is on again", a_switch() == true)
            pic("$tag-on-again")
            ok()
            holds("$tag: off once more") { off() }
            back()
            SystemClock.sleep(800)
            a_ringOn("Back from the switches", "Show or hide groups")
            pic("$tag-back-while-off")
            ok()
            sees("Visible groups on this TV")
            SystemClock.sleep(800)
            a_find(name)
            expect("$tag: the switch is still off", a_switch() == false)
            pic("$tag-still-off")
            ok()
            holds("$tag: on at the end") { !off() }
            back()
            back()
            SystemClock.sleep(800)
            pic("$tag-closed")
            expect("$tag: the menu is closed, the ring on the groups", !tv.sheets.any && e.desk?.on == On.GROUPS)
        }
        part("off-and-on") {
            onGroups()
            pic("groups")
            menuOfGroups("first")
            pic("switches")
            val provider = Hands.onMain { e.room.every.first { it.id.startsWith(PROVIDER_GROUP) } }
            note("provider group: ${provider.name} (${provider.id})")
            offAndOn(provider.id, provider.name, "provider")
            expect("the profile's visibility is left alone", phone { hiddenThings() }.groups.isEmpty())
            menuOfGroups("built-in")
            val builtIn = Hands.onMain { e.room.every.first { it.id == "recent" || it.id == "fav" } }
            note("built-in group: ${builtIn.name} (${builtIn.id})")
            offAndOn(builtIn.id, builtIn.name, "built-in")
            expect("the profile's visibility is left alone", phone { hiddenThings() }.groups.isEmpty())
        }
        part("hide-and-restore") {
            onGroups()
            val provider = Hands.onMain { e.room.groups.first { it.id.startsWith(PROVIDER_GROUP) } }
            toGroup(provider.id)
            e.until("the ring on the group") { e.desk!!.on == On.GRID || e.desk!!.on == On.GROUPS }
            if (e.desk!!.on != On.GROUPS) left()
            SystemClock.sleep(800)
            pic("on-provider-group")
            held()
            a_find("Hide this group")
            pic("hide-selected")
            ok()
            house("hidden for the profile") { phone { hiddenThings() }.groups.isNotEmpty() }
            SystemClock.sleep(1500)
            pic("hidden")
            holds("it is not among the groups") { e.room.groups.none { it.id == provider.id } }
            holds("the rows are of the group the ring is on") { e.desk!!.run { groups.getOrNull(roll.index)?.id == group.id && grid.channel != null } }
            pic("the-next-group-under-the-ring")
            a_settings(Group.CHANNELS)
            a_find("Hidden channels and groups")
            pic("settings-hidden-row")
            ok()
            sees(provider.name)
            a_find(provider.name)
            pic("in-hidden-list")
            ok()
            house("shown again") { phone { hiddenThings() }.groups.isEmpty() }
            a_ringOn("it says so on its row", "Shown")
            pic("restored")
            back()
            SystemClock.sleep(800)
            a_ringOn("Back from the hidden list", "Hidden channels and groups")
            pic("back-from-hidden-list")
            holds("it is among the groups again") { e.room.groups.any { it.id == provider.id } }
            back()
            back()
            a_backHome()
            onGroups()
            toGroup(provider.id)
            if (e.desk!!.on != On.GROUPS) left()
            SystemClock.sleep(800)
            pic("group-is-back-in-the-guide")
        }
        part("refused-read") {
            through { d ->
                val provider = Hands.onMain { e.room.every.first { it.id.startsWith(PROVIDER_GROUP) } }
                phone { hidden(provider.id, true) }
                d.refuse = Regex("GET /api/hidden.*")
                a_settings(Group.CHANNELS)
                a_find("Hidden channels and groups")
                ok()
                sees("Try again")
                a_ringOn("the failed list", "Try again")
                pic("settings-list-refused")
                d.refuse = null
                ok()
                sees(provider.name)
                SystemClock.sleep(800)
                pic("settings-real-list")
                back()
                back()
                back()
                a_backHome()
                d.refuse = Regex("GET /api/hidden.*")
                a_rail("Guide")
                onGroups()
                menuOfGroups("refused")
                sees("Try again")
                pic("switches-refused")
                d.refuse = null
                a_find("Try again")
                pic("try-again-selected")
                ok()
                sees("Hidden for your profile")
                SystemClock.sleep(800)
                pic("switches-real-list")
                back()
                back()
            }
        }
    }

    @Test
    fun i06_channelEditing() = walk("06") {
        through { d ->
            val a = list.first { it.plain }
            val name = a.title
            fun changed() = phone { changedChannels() }.firstOrNull { it.card.key == a.key }?.edit
            fun menu() {
                held()
                SystemClock.sleep(600)
            }
            fun edit(what: String, tag: String) {
                menu()
                a_find(Menus.EDIT_CHANNEL)
                pic("$tag-menu")
                ok()
                a_find(what)
                pic("$tag-selected")
                ok()
            }
            fun type(words: String) {
                SystemClock.sleep(800)
                clearField()
                runner.sendStringSync(words)
                SystemClock.sleep(500)
            }
            part("rename") {
                e.guide()
                a_row(a)
                pic("guide-on-channel")
                d.refuse = Regex("GET /api/channels/[^?]*(\\?.*)?")
                edit("Rename", "rename")
                sees("Try again")
                a_ringOn("the refused read", "Try again")
                pic("detail-refused")
                d.refuse = null
                ok()
                sees("Current name: $name")
                SystemClock.sleep(1500)
                pic("form-with-keyboard")
                back() // the keyboard goes
                SystemClock.sleep(800)
                pic("keyboard-closed")
                a_find("Save")
                pic("unchanged-save-selected")
                ok()
                sees("That is the current name")
                pic("unchanged-says")
                a_to(name, KEYCODE_DPAD_UP, 6)
                ok() // into the line again
                type("Morning")
                notSees("That is the current name")
                pic("typed")
                back()
                SystemClock.sleep(800)
                pic("typed-kept")
                a_find("Save")
                expect("the line, left, says what was typed to somebody who cannot see it", a_described("Morning, Press OK to type"))
                pic("save-selected")
                d.refuse = Regex("PUT /api/channels/.*")
                ok()
                sees("The door says no")
                sees("Morning")
                a_ringOn("after the refusal", "Save")
                pic("refused-kept")
                expect("nothing was changed", changed()?.name.orEmpty().isEmpty())
                d.refuse = null
                ok()
                holds("an Undo is offered") { tv.notices.now?.action == "Undo" }
                down()
                pic("renamed-undo-selected")
                a_ringOn("Down goes to Undo", "Undo")
                house("renamed") { changed()?.name == "Morning" }
                ok()
                house("the name is back") { changed()?.name.orEmpty().isEmpty() }
                holds("the guide says $name again") { e.desk?.grid?.channel?.let { it.key == a.key && it.name == name } == true }
                SystemClock.sleep(1000)
                pic("undone")
                edit("Rename", "rename-again")
                SystemClock.sleep(2000)
                type("Morning")
                press(KEYCODE_ENTER) // the keyboard's Done saves as well
                house("renamed with Done") { changed()?.name == "Morning" }
                holds("the guide says Morning") { e.desk?.grid?.channel?.let { it.key == a.key && it.name == "Morning" } == true }
                SystemClock.sleep(1000)
                pic("renamed-with-done")
                expect("the sheets are closed", !tv.sheets.any)
            }
            part("number") {
                SystemClock.sleep(1500)
                edit("Channel number", "number")
                val taken = phone { channel(list.filter { it.plain }[1].key) }.card
                expect("the other channel has a number", taken.number > 0)
                sees("Type it with the remote")
                pic("number-empty")
                for (c in "${taken.number}") press(KEYCODE_0 + (c - '0'))
                sees("${taken.title} has this number now")
                pic("taken-named")
                back()
                SystemClock.sleep(800)
                a_ringOn("Back from the number", "Channel number")
                pic("back-from-number")
                expect("nothing was renumbered", (changed()?.number ?: 0) == 0)
            }
            part("logo") {
                a_find("Logo")
                pic("logo-row-selected")
                ok()
                sees("Search other channels")
                SystemClock.sleep(4000)
                pic("logos")
                down(2)
                SystemClock.sleep(800)
                val chosen = Hands.ringOn
                note("chosen logo: $chosen")
                pic("logo-result-selected")
                ok()
                house("the logo is changed") { changed()?.logo.orEmpty().let { it.isNotEmpty() && it != "none" } }
                SystemClock.sleep(2500)
                pic("logo-taken")
                expect("the sheets are closed, on the channel", !tv.sheets.any && e.desk?.grid?.channel?.key == a.key)
            }
            part("listing-times") {
                SystemClock.sleep(1000)
                pic("before-shift")
                edit(Menus.SHIFT_TIMES, "times")
                sees("On now with this change")
                SystemClock.sleep(1500)
                pic("dial")
                right()
                SystemClock.sleep(1000)
                pic("one-step")
                val says = Hands.words
                note("dial: ${says.substringAfter(Menus.SHIFT_TIMES).take(400)}")
                ok()
                house("moved by 30 minutes") { changed()?.shift == 30 }
                SystemClock.sleep(3000)
                pic("shown-in-guide")
                val on = e.desk!!.grid.here.program?.title.orEmpty()
                note("on now in the guide: $on")
                expect("the guide shows the program the dial promised", on.isNotEmpty() && on in says)
                expect("on the channel", e.desk?.grid?.channel?.key == a.key)
                menu()
                pic("menu-again")
                back()
                SystemClock.sleep(800)
                pic("back-to-channel")
                expect("Back returns to the channel", !tv.sheets.any && e.desk?.grid?.channel?.key == a.key && tv.pages.top == Page.Guide)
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

    // ---- hands for 8 to 12, L2, L12 and L15 ----

    // The ring is read from the app's own account of its screen here. What Android keeps of it for its services can be seconds old on a busy machine, and a walk that reads old words presses too far.
    private val b_ring get() = Hands.ringOn

    private fun b_wait(what: String, ms: Long = 30_000, ok: () -> Boolean) = runCatching { Hands.until(what, ms, ok) }.getOrElse { throw AssertionError("$what: not within ${ms / 1000} s, the ring is on \"$b_ring\"") }

    /** One press, and then the look somebody has at what it did: false where the ring did not move. */
    private fun b_moves(code: Int): Boolean {
        val was = b_ring
        press(code)
        val end = SystemClock.elapsedRealtime() + 2000
        while (b_ring == was && SystemClock.elapsedRealtime() < end) SystemClock.sleep(40)
        return b_ring != was
    }

    /** Arrows one way until the ring is on what says [what]. */
    private fun b_to(what: String, code: Int = KEYCODE_DPAD_DOWN, most: Int = 30) {
        var stuck = 0
        for (i in 0..most) {
            if (what in b_ring) return
            if (i == most || stuck > 1) break
            stuck = if (b_moves(code)) 0 else stuck + 1
        }
        throw AssertionError("no way to \"$what\", only to \"$b_ring\"")
    }

    /** [what] wherever in a column it stands. */
    private fun b_find(what: String) {
        runCatching { b_to(what) }.recoverCatching { b_to(what, KEYCODE_DPAD_UP, 60) }.getOrThrow()
    }

    /** To a tab of Recordings and into it: up to the tabs from wherever the ring is, and along them. */
    private fun b_tab(name: String) {
        val tabs = listOf("All", "Upcoming", "Series", "One-time", "Missed")
        var up = 0
        while (b_ring.trim() !in tabs && up++ < 40 && b_moves(KEYCODE_DPAD_UP)) Unit
        for (way in listOf(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT)) {
            var n = 0
            while (b_ring.trim() != name && n++ < 5 && b_ring.trim() in tabs && b_moves(way)) Unit
        }
        if (b_ring.trim() != name) throw AssertionError("no tab $name, the ring is on \"$b_ring\"")
        ok()
        SystemClock.sleep(600)
    }

    /** Whether the button that says [label] is filled light, as what has the ring in a list of lines is. */
    private fun b_light(label: String): Boolean {
        val at = checkNotNull(Hands.where(label)) { "no \"$label\" on the screen" }
        val p = Hands.now().getPixel(at.left, at.centerY())
        return (p shr 8 and 0xff) > 180
    }

    /** Whether the words [what] stand on one line: no higher than the words [beside] them, which are larger. */
    private fun b_oneLine(what: String, beside: String) {
        val (a, b) = Hands.where(what) to Hands.where(beside)
        expect("\"$what\" stands on one line: ${a?.height()} beside ${b?.height()} pixels", a != null && b != null && a.height() <= b.height())
    }

    /** What is said in passing lies on none of [others]. */
    private fun b_apart(said: String, vararg others: String) {
        val notice = Hands.where(said)
        for (o in others) {
            val there = Hands.where(o)
            expect("\"$said\" at $notice is not on \"$o\" at $there", notice != null && there != null && !android.graphics.Rect.intersects(notice, there))
        }
    }

    /** Every sentence in passing from now on: one takes the place of the one before, sooner than a busy machine looks. */
    private fun b_listens(): MutableSet<String> {
        val heard = java.util.Collections.synchronizedSet(LinkedHashSet<String>())
        kotlin.concurrent.thread(isDaemon = true) {
            val end = SystemClock.elapsedRealtime() + 90_000
            while (SystemClock.elapsedRealtime() < end) {
                Hands.onMain { tv.notices.now?.say }?.let(heard::add)
                SystemClock.sleep(100)
            }
        }
        return heard
    }

    /** Waits for a sheet or a form to give the ring to what says [what]. */
    private fun b_opens(what: String) = b_wait("\"$what\" has the ring") { what in b_ring }

    private fun b_page(p: Page) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); if (p != Page.Home) tv.open(p) }
        b_wait("$p is there with a ring") { tv.pages.top == p && b_ring.isNotEmpty() }
        SystemClock.sleep(800)
    }

    /** A section of Settings, with the ring in its rows. */
    private fun b_settings(g: Group) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.open(Page.Settings(g.name)) }
        b_wait("Settings with a ring") { tv.pages.top is Page.Settings && b_ring.isNotEmpty() }
        SystemClock.sleep(800)
        for (i in 0 until 4) {
            if (Group.entries.any { b_ring.trim().startsWith(it.label) }) break
            left()
        }
        b_find(g.label)
        right()
        SystemClock.sleep(400)
    }

    private fun b_turn(code: Int, there: () -> Boolean) {
        var n = 0
        while (!there() && n++ < 80 && b_moves(code)) Unit
        if (!there()) throw AssertionError("the wheel does not come there: \"$b_ring\"")
    }

    /**
     * The wheels, as somebody sets a time: the hour, one to the right the minutes, one more the half of the day. [hour] as the wheel writes it, "6" or "18". The hour has to stay where it was put
     * while the minutes turn.
     */
    private fun b_clock(hour: String, minute: Int, half: String, round: Boolean = false) {
        b_wait("the hours have the ring") { b_ring.startsWith("Hour") }
        b_turn(KEYCODE_DPAD_UP) { b_ring.startsWith("Hour $hour:") }
        right()
        // Once round, where asked: past the full hour, which must not take the hour along.
        if (round) b_turn(KEYCODE_DPAD_UP) { b_ring.startsWith("Minute 0 ") }
        b_turn(KEYCODE_DPAD_UP) { b_ring.startsWith("Minute $minute ") }
        if (half.isNotEmpty()) {
            right()
            if (!b_ring.startsWith(half)) up()
        }
        left(if (half.isEmpty()) 1 else 2)
        expect("the hour stayed at $hour while the minutes turned: $b_ring", b_ring.startsWith("Hour $hour:"))
        if (half.isNotEmpty()) right(2) else right()
    }

    /** The form for a recording from the button over the list, filled in as somebody does it: channel, start time, and the days where it repeats. It is left on the button that saves it. */
    private fun b_form(channel: String, hour: Int, minute: Int, pm: Boolean, repeat: String?, tag: String, pictures: Boolean = false, round: Boolean = false) {
        b_page(Page.Recordings)
        var up = 0
        while ("Record a series" !in b_ring && "Schedule a recording" !in b_ring && up++ < 40 && b_moves(KEYCODE_DPAD_UP)) Unit
        if ("Schedule a recording" !in b_ring) b_to("Schedule a recording", KEYCODE_DPAD_RIGHT, 3)
        if (pictures) pic("$tag-on-schedule")
        ok()
        b_opens("Channel")
        if (pictures) pic("$tag-form-empty")
        ok()
        b_wait("the channels") { b_ring.isNotEmpty() && "Channel" != b_ring.trim() }
        b_find(channel)
        if (pictures) pic("$tag-channel")
        ok()
        SystemClock.sleep(600)
        b_find("Start time")
        ok()
        b_clock("$hour", minute, if (pm) "PM" else "AM", round)
        if (pictures) pic("$tag-time")
        ok()
        SystemClock.sleep(600)
        val chosen = "%d:%02d %s".format(hour, minute, if (pm) "PM" else "AM")
        expect("the form has $chosen: ${b_ring}", chosen in b_ring)
        if (pictures) pic("$tag-time-taken")
        if (repeat != null) {
            b_find("Repeat")
            ok()
            b_wait("the days") { "Repeat" !in b_ring || "Never" in b_ring }
            b_find(repeat)
            if (pictures) pic("$tag-on-$repeat")
            ok()
            SystemClock.sleep(800)
        }
        if (pictures) {
            pic("$tag-preview")
            expect("the button under the lines is not filled while a line has the ring", !b_light("Schedule recording"))
        }
        b_find("Schedule recording")
        pic("$tag-on-save")
    }

    /** The question or the news that follows a press on the server, read and put away. */
    private fun b_told(tag: String): String {
        SystemClock.sleep(2500)
        pic("$tag-notice")
        val said = Hands.words.replace('\u00a0', ' ') // the half of the day is held to its hour where a sentence wraps
        note("$tag says: ${said.take(900)}")
        return said
    }

    private fun b_putAway() {
        if (!tv.sheets.any) return
        b_find("OK")
        ok()
        b_wait("the sheet is gone") { !tv.sheets.any }
    }

    // ---- 8 to 12 ----

    @Test
    fun i08_clockAgreement() = walk("08") {
        val marigold = "Marigold"
        val name = "Marigold 6:15 PM"
        note("the TV's zone is ${ZoneId.systemDefault()}, the household's ${phone { houseSettings() }.zone}")
        part("weekdays-6-15") {
            b_form(marigold, 6, 15, true, "Weekdays", "six", pictures = true, round = true)
            sees("Ends at 7:15 PM")
            sees("Marigold. Weekdays, 6:15 to 7:15 PM. Next: ")
            sees("Repeats follow your household's clock")
            expect("the button is light now that it has the ring", b_light("Schedule recording"))
            ok()
            holds("a rule by the clock", 40_000) { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
            b_told("six")
            b_putAway()
            sees("6:15 to 7:15 PM", 30_000)
            pic("six-upcoming")
        }
        part("details-and-reopened") {
            val rule = phone { series() }.single().rule
            expect("the house keeps it on its own clock, 13:15 on weekdays: ${rule.at} ${rule.nights}", rule.at == "13:15" && rule.nights.sorted() == listOf(1, 2, 3, 4, 5))
            b_page(Page.Recordings)
            b_find(name)
            pic("selected-details")
            sees("Marigold, today 6:15 to 7:15 PM")
            held()
            b_find("Change times")
            pic("on-change-times")
            ok()
            b_opens("Day")
            pic("reopened-one")
            sees("Ends at 7:15 PM")
            sees("6:15 PM")
            back()
            SystemClock.sleep(800)
            pic("after-back-from-one")
            // The rule itself, which is what was made: from its row under "By series".
            b_tab("Series")
            down()
            pic("series-row")
            held()
            b_find("Edit recording rule")
            pic("on-edit-rule")
            ok()
            b_wait("the form of the rule") { b_ring.isNotEmpty() && "Edit recording rule" != b_ring.trim() }
            pic("reopened-rule")
            sees("Weekdays")
            sees("6:15 PM")
            sees("Name: Marigold 6:15 PM")
            back()
            SystemClock.sleep(800)
            pic("after-back-from-rule")
        }
        val at = runCatching { phone { recordings() }.minOf { it.start } }.getOrDefault(0L)
        part("24-hour") {
            b_settings(Group.LOOK)
            b_find("24-hour clock")
            pic("24-selected")
            ok()
            b_wait("24 hours") { hub.boot.value?.prefs?.clock24 == true }
            SystemClock.sleep(800)
            pic("24-on")
            back()
            b_page(Page.Recordings)
            sees("18:15 to 19:15", 30_000)
            pic("24-upcoming")
            b_find("18:15 to 19:15")
            pic("24-details")
            held()
            b_find("Change times")
            ok()
            b_opens("Day")
            pic("24-reopened")
            sees("Ends at 19:15")
            b_find("Start time")
            ok()
            b_wait("the hours") { b_ring.startsWith("Hour 18:") }
            pic("24-wheels")
            back()
            back()
            expect("the instant is the same as before", phone { recordings() }.minOf { it.start } == at)
            Hands.onMain { hub.prefer { it.copy(clock24 = false) } }
        }
        fun clear() {
            for (s in phone { series() }) phone { endSeries(s.id) }
            for (r in phone { recordings() }) phone { removeRecording(r.id) }
            b_wait("the TV knows that nothing is planned", 40_000) { tv.keeping.kept()?.isEmpty != false && tv.keeping.series.isEmpty() }
        }
        part("near-midnight") {
            clear()
            b_form(marigold, 11, 45, true, "Weekdays", "late")
            sees("Ends at 12:45 AM Tue")
            ok()
            holds("a rule by the clock", 40_000) { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
            val first = tv.keeping.series.single().coming.first().start
            expect("today at 11:45 PM on this TV: ${says.clock(first)}", says.clock(first) == "11:45 PM")
            b_told("late")
            b_putAway()
            sees("11:45 PM to 12:45 AM Tue", 30_000)
            b_find("11:45 PM to 12:45 AM")
            pic("late-upcoming")
            b_oneLine("11:45 PM to 12:45 AM Tue", "Tomorrow")
            Hands.onMain { hub.prefer { it.copy(clock24 = true) } }
            sees("23:45 to 00:45 Tue")
            pic("late-24-upcoming")
            Hands.onMain { hub.prefer { it.copy(clock24 = false) } }
        }
        part("after-midnight") {
            // A quarter past midnight here is the evening before for the household: the TV's weekdays are its Sunday to Thursday.
            clear()
            b_form(marigold, 12, 15, false, "Weekdays", "early")
            ok()
            holds("a rule by the clock", 40_000) { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
            val rule = phone { series() }.single().rule
            expect("the house keeps it in its evening, Sunday to Thursday: ${rule.at} ${rule.nights}", rule.at == "19:15" && rule.nights.sorted() == listOf(0, 1, 2, 3, 4))
            val days = tv.keeping.series.single().coming.map { java.time.Instant.ofEpochSecond(it.start).atZone(ZoneId.systemDefault()).dayOfWeek }
            expect("the TV records on its own weekdays: $days", days.none { it == java.time.DayOfWeek.SATURDAY || it == java.time.DayOfWeek.SUNDAY })
            b_told("early")
            b_putAway()
            sees("12:15 to 1:15 AM", 30_000)
            b_find("12:15 to 1:15 AM")
            pic("early-upcoming")
            b_tab("Series")
            down()
            held()
            b_find("Edit recording rule")
            ok()
            sees("Weekdays")
            pic("early-rule-reopened")
            back()
        }
    }

    @Test
    fun i09_ruleIdentityAndRecordingLifecycle() = walk("09") {
        val a = list.first { it.plain }
        phone { addSeries(SeriesRule(a.key, "By The Clock", nights = listOf(1, 2), at = "15:00", minutes = 60)) }
        fun rows(): List<String> {
            val seen = mutableListOf(b_ring)
            while (b_moves(KEYCODE_DPAD_DOWN)) seen += b_ring
            return seen.distinct()
        }
        part("never-and-last-day") {
            b_page(Page.Recordings)
            b_wait("the rule is known", 40_000) { tv.keeping.kept()?.shows?.size == 1 }
            SystemClock.sleep(1000)
            pic("recordings")
            b_tab("Series")
            pic("series-tab")
            down()
            pic("rule-row")
            held()
            b_find("Edit recording rule")
            pic("on-edit-rule")
            ok()
            b_wait("the form") { b_ring.isNotEmpty() && "Edit recording rule" != b_ring.trim() }
            pic("form")
            b_find("Repeat")
            pic("on-repeat")
            ok()
            b_wait("the days") { "Repeat" !in b_ring }
            SystemClock.sleep(600)
            notSees("Never")
            notSees("Days of the week") // it is called what the line that opened it is called
            pic("days-only")
            b_find("Monday")
            ok()
            SystemClock.sleep(600)
            pic("monday-cleared")
            b_find("Tuesday")
            ok()
            sees("Choose at least one day")
            pic("last-day-stays")
            back()
            SystemClock.sleep(800)
            pic("back-in-form")
            b_find("Save")
            pic("on-save")
            ok()
            house("the rule is Tuesdays") { phone { series() }.singleOrNull()?.rule?.nights == listOf(2) }
            SystemClock.sleep(1500)
            pic("saved")
            back()
            SystemClock.sleep(1000)
            pic("after-back")
            b_page(Page.Recordings)
            SystemClock.sleep(1000)
            pic("reopened")
            notSees("One-time")
            b_tab("Series")
            down()
            val found = rows()
            expect("the Series tab has exactly the one rule: $found", found.count { "By The Clock" in it } == 1)
            pic("series-reopened")
            expect("one rule, and no recording beside it", phone { series() }.size == 1 && phone { recordings() }.none { it.series == 0L })
        }
        for (s in phone { series() }) phone { endSeries(s.id) }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        val r = phone { record(RecordRequest(a.key, 0, now + 1800, "Running Test", fromReel = true)) }
        house("it has a picture", 90_000) { phone { recordings() }.first { it.id == r.id }.since > 0 }
        part("stop-and-keep") {
            b_page(Page.Recordings)
            sees("Recording now", 40_000)
            b_find("Running Test")
            pic("running-selected")
            val ends = phone { recordings() }.first { it.id == r.id }.let { says.clock(it.stop + it.padStop * 60L) }
            expect("the row and the words beside it give one end, $ends: ${Hands.words}", "Until $ends" in Hands.words && Regex("to ${Regex.escape(ends)}").containsMatchIn(Hands.words))
            held()
            b_find("Stop and keep")
            pic("menu-stop-selected")
            ok()
            sees("Keep recording")
            b_opens("Keep recording")
            pic("confirm-keep-selected")
            ok()
            SystemClock.sleep(2500)
            pic("continues")
            expect("it continues", phone { recordings() }.first { it.id == r.id }.state == "recording")
            expect("the ring is back on it: $b_ring", "Running Test" in b_ring)
            held()
            b_find("Stop and keep")
            ok()
            b_opens("Keep recording")
            right()
            b_opens("Stop and keep")
            pic("confirm-stop-selected")
            ok()
            house("only the recorded part", 40_000) { phone { recordings() }.filter { it.card.title == "Running Test" }.singleOrNull()?.state in setOf("done", "partial") }
            SystemClock.sleep(1000)
            pic("stopped")
            val kept = phone { recordings() }.filter { it.card.title == "Running Test" }
            note("kept: ${kept.map { "${it.state}, ${it.secs} s, ${it.bytes} bytes" }}")
            expect("less than the half hour that was asked for: ${kept.map { it.stop - it.start }} s", kept.singleOrNull()?.let { it.stop - it.start in 1..1500 } == true)
            SystemClock.sleep(6000) // the news goes
            b_find("Running Test")
            expect("it is there once: ${Hands.words}", Regex("Running Test").findAll(Hands.words).count() <= 2) // its row, and the words about it beside the list
            pic("kept-selected")
            held()
            b_opens("Play")
            pic("its-menu")
            back()
            SystemClock.sleep(1000)
            pic("after-back-from-menu")
        }
    }

    @Test
    fun i10_overlapAndPriority() = walk("10") {
        val guide = phone { guide("mine", limit = 100) }.channels
        val plain = list.filter { it.plain }
        b_wait("what the walk itself said at its start has gone") { tv.notices.now == null }
        val without = plain.filter { c -> guide.firstOrNull { it.key == c.key }?.catchup == 0 }.take(2)
        val with = plain.filter { c -> (guide.firstOrNull { it.key == c.key }?.catchup ?: 0) > 0 }.take(2)
        note("without catch-up: ${without.map { it.title }}; with: ${with.map { it.title }}")
        fun here() = Hands.onMain { e.desk!!.grid.here.program }

        /** Holds OK where the guide's ring is, and records what is there. What the server says is read. */
        fun recordsHere(tag: String): Pair<tallylamp.core.guide.Program, String> {
            val p = checkNotNull(here()) { "no program under the ring" }
            pic("$tag-program")
            held()
            b_find("Record")
            pic("$tag-menu")
            ok()
            b_wait("the server has it") { tv.keeping.all?.any { it.start == p.start && it.card.title == p.title } == true }
            val said = b_told(tag) + " | " + Hands.onMain { tv.notices.now?.say.orEmpty() }
            b_putAway()
            SystemClock.sleep(600)
            pic("$tag-back-in-guide")
            return p to said
        }

        fun overlap(channels: List<Card>, tag: String): Triple<tallylamp.core.guide.Program, tallylamp.core.guide.Program, String> {
            e.guide()
            for (i in 0 until 80) {
                if (e.desk!!.grid.channel?.name == channels[0].title) break
                down()
            }
            var n = 0
            while (n++ < 6 && (here()?.start ?: 0) <= now + 180) right()
            val (first, _) = recordsHere("$tag-first")
            for (i in 0 until 80) {
                if (e.desk!!.grid.channel?.name == channels[1].title) break
                if (i < 40) down() else up()
            }
            n = 0
            while (n++ < 12 && here()?.let { it.stop <= first.start + 60 || it.start <= now + 180 } == true) right()
            val (second, said) = recordsHere("$tag-second")
            expect("the two overlap: ${says.clock(first.start)} to ${says.clock(first.stop)} and ${says.clock(second.start)} to ${says.clock(second.stop)}", second.start < first.stop && first.start < second.stop)
            return Triple(first, second, said)
        }

        fun details(title: String, start: Long, tag: String): String {
            val rec = phone { recordings() }.first { it.card.title == title && it.start == start }
            b_page(Page.Recordings)
            b_wait("it is on the page", 40_000) { tv.keeping.kept()?.coming?.any { it.id == rec.id } == true }
            SystemClock.sleep(600)
            // Its own row, and not the one that says it overlaps it.
            fun own() = title in b_ring && "Overlaps $title" !in b_ring
            for (way in listOf(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)) {
                var n = 0
                while (!own() && n++ < 12 && b_moves(way)) Unit
            }
            expect("the ring is on $title: $b_ring", own())
            SystemClock.sleep(600)
            pic("$tag-details")
            return Hands.words.also { note("$tag details: ${it.takeLast(600)}; clash ${rec.clash}; plan ${rec.plan}") }
        }

        part("without-catch-up") {
            val (first, second, said) = overlap(without, "no")
            val winner = "${first.title} has priority"
            expect("the second notice names the winner, \"$winner\": $said", winner in said)
            expect("and promises nothing for the second", "will be recorded" !in said)
            expect("the sheet says \"Recording conflict\" once", said.split("Recording conflict for").size == 2)
            expect("the details of the second name the same winner", winner in details(second.title, second.start, "no-second"))
            ok()
            b_find("Record even if someone is watching")
            pic("no-priority-selected")
            sees("Stops what viewers")
            back()
            SystemClock.sleep(1000)
            pic("no-after-back")
            expect("Back leaves priority unchanged", phone { recordings() }.none { it.must })
            expect("and the ring is on the second again: $b_ring", second.title in b_ring)
            details(first.title, first.start, "no-first")
        }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        part("with-catch-up") {
            val (first, second, said) = overlap(with, "catch")
            val outcome = "so it is saved from catch-up later"
            expect("the second notice says what happens: $said", outcome in said && first.title in said)
            val told = details(second.title, second.start, "catch-second")
            expect("the details of the second say the same", outcome in told && first.title in told)
            details(first.title, first.start, "catch-first")
        }
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        part("future-event") {
            b_page(Page.Events)
            SystemClock.sleep(2500)
            pic("events")
            val events = phone { games("week") }.events
            note("games to come this week: ${events.count { it.begins > now + 600 }}")
            // Along the board until the ring is on a game that has not begun.
            fun coming() = events.firstOrNull { it.title.isNotEmpty() && it.title in b_ring && it.begins > now + 600 }.takeIf { " in " !in "$b_ring " && !b_ring.trimEnd().endsWith(" in") }
            fun search(): Boolean {
                for (column in 0 until 8) {
                    var n = 0
                    while (coming() == null && n++ < 12 && b_moves(KEYCODE_DPAD_DOWN)) Unit
                    if (coming() != null) return true
                    while (n-- > 1 && coming() == null) b_moves(KEYCODE_DPAD_UP)
                    if (coming() != null) return true
                    if (!b_moves(KEYCODE_DPAD_RIGHT)) return false
                }
                return false
            }
            if (!search()) {
                // Nothing more today: the week has it.
                b_page(Page.Events)
                for (i in 0 until 4) if (!b_ring.startsWith("Today")) up()
                runCatching { b_to("This week", KEYCODE_DPAD_RIGHT, 4) }
                ok()
                SystemClock.sleep(1500)
                down()
                search()
            }
            val event = coming()
            val game = checkNotNull(event) { "no game to come under the ring, which is on \"$b_ring\"" }
            pic("event-selected")
            held()
            b_find("Record")
            pic("event-record-selected")
            ok()
            b_wait("the server has it") { tv.keeping.all?.isNotEmpty() == true }
            note("said: ${Hands.onMain { tv.notices.now?.say }}")
            b_told("event")
            b_putAway()
            pic("event-after")
            val of = phone { recordings() }.single()
            note("the event is recorded as ${of.card.title} from ${of.channelName}, ${says.clock(of.start)} to ${says.clock(of.stop)}")

            // A time of one's own over it, on a channel without catch-up: the form says what priority does, and the server who has the hour.
            val t = java.time.Instant.ofEpochSecond((of.start + 599) / 300 * 300).atZone(ZoneId.systemDefault())
            val other = without.first { it.key != of.channel }
            b_form(other.title, (t.hour + 11) % 12 + 1, t.minute, t.hour >= 12, null, "custom")
            b_find("Record even if someone is watching")
            SystemClock.sleep(600)
            pic("custom-priority-selected")
            sees("Stops what viewers")
            b_find("Schedule recording")
            ok()
            val said = b_told("custom")
            b_putAway()
            val mine = phone { recordings() }.first { it.channel == other.key }
            val losing = if (mine.clash.isNotEmpty() || mine.later) mine else phone { recordings() }.first { it.id == of.id }
            val winner = if (losing.id == mine.id) of else mine
            val outcome = if (losing.later) "so it is saved from catch-up later" else "${winner.card.title} has priority"
            expect("the notice says who has the hour, \"$outcome\": $said", outcome in said || "overlaps it" in said)
            val told = details(losing.card.title, losing.start, "custom-loser")
            expect("the details say the same, \"$outcome\"", outcome in told)
        }
    }

    @Test
    fun i11_reminderPersistence() = walk("11") {
        through { d ->
            val (a, b) = list.filter { it.plain }.take(2)
            fun form(tag: String) {
                b_settings(Group.RECORDINGS)
                b_find("Set a custom reminder")
                pic("$tag-on-custom")
                ok()
                b_opens("Channel")
                pic("$tag-form")
            }
            fun channelOf(c: Card) {
                b_find("Channel")
                ok()
                b_wait("the channels") { "Channel" != b_ring.trim() && b_ring.isNotEmpty() }
                b_find(c.title)
                ok()
                SystemClock.sleep(600)
            }
            /** The wheels to the moment [t], by presses of the minutes and hours. */
            fun wheels(t: Long) {
                val z = java.time.Instant.ofEpochSecond(t).atZone(ZoneId.systemDefault())
                b_clock("${(z.hour + 11) % 12 + 1}", z.minute, if (z.hour < 12) "AM" else "PM")
            }
            fun slot(t: Long) = (t + 299) / 300 * 300
            part("in-the-past") {
                form("past")
                channelOf(a)
                b_find("Day")
                expect("the day is today: $b_ring", "Today" in b_ring)
                pic("past-day")
                b_find("Time")
                pic("past-time-row")
                ok()
                val before = slot(now - 20 * 60)
                wheels(before)
                pic("past-twenty-minutes-ago")
                sees("That time has already passed")
                ok()
                SystemClock.sleep(1000)
                pic("past-ok-refused")
                expect("the wheels stay until it can be taken: $b_ring", b_ring.startsWith("Hour") || b_ring.startsWith("Minute") || b_ring == "AM AM" || b_ring == "PM PM")
                back()
                SystemClock.sleep(800)
                pic("past-after-back")
                b_find("Set reminder")
                pic("past-form-kept")
                back()
            }
            part("inside-the-lead") {
                form("lead")
                channelOf(a)
                b_find("Time")
                ok()
                // Less than the five minutes of the lead, and more than it takes to press the rest. The wheels go in fives, so at some moments there is no such time yet: then it waits for one.
                val start = slot(now + 60)
                if (start - now > 270) Thread.sleep((start - now - 270) * 1000)
                wheels(start)
                pic("lead-time")
                ok()
                SystemClock.sleep(600)
                b_find("Set reminder")
                pic("lead-on-save")
                ok()
                sees("so you're reminded right away", 20_000)
                // While both are there: the sentence goes after a few seconds.
                b_wait("the card") { tv.reminders.card != null }
                SystemClock.sleep(300)
                b_apart("so you're reminded right away", "Remind at start", "Back dismisses it")
                pic("lead-alert")
                SystemClock.sleep(1500)
                pic("lead-card")
                expect("the alert is possible: it comes now", tv.reminders.card != null)
                if (tv.reminders.card != null) {
                    b_to("Dismiss", KEYCODE_DPAD_RIGHT, 3)
                    pic("lead-on-dismiss")
                    ok()
                }
            }
            for (r in phone { reminders() }) phone { forgetReminder(r.key) }
            part("refused-and-accepted") {
                b_wait("no reminder is left on the TV", 40_000) { tv.keeping.told.isEmpty() }
                d.wait = 11_000
                d.refuse = Regex("PUT /api/reminders/.*(${Regex.escape(a.key)}|${Regex.escape(android.net.Uri.encode(a.key))}).*")
                e.guide()
                for (i in 0 until 80) {
                    if (e.desk!!.grid.channel?.name == a.title) break
                    down()
                }
                right(2)
                val refused = Hands.onMain { e.desk!!.grid.here.program!!.title }
                fun reminds(tag: String) {
                    held()
                    b_find("Remind me")
                    pic("$tag-remind-selected")
                    ok()
                }
                val heard = b_listens()
                reminds("refused")
                pic("refused-pending")
                down()
                val accepted = Hands.onMain { e.desk!!.grid.here.program!!.title }
                note("refused: $refused on ${a.title}; accepted: $accepted on ${b.title}")
                reminds("accepted")
                house("the second is taken while the first waits") { phone { reminders() }.map { it.channel } == listOf(b.key) }
                pic("accepted-while-pending")
                Hands.eventually("the refusal is said with its name, not only $heard", 40_000) { "The reminder for $refused wasn't set. The door says no." in heard }
                pic("one-refused")
                d.refuse = null
                d.wait = 1500
                house("only the accepted one") { phone { reminders() }.map { it.title } == listOf(accepted) }
                expect("what is under way trails off, with no full stop after that: $heard", "Saving reminder\u2026" in heard)
                reopen()
                b_page(Page.MyList)
                sees("Upcoming reminders", 30_000)
                b_find(accepted)
                pic("after-reopening")
                notSees(refused)
            }
            d.refuse = null
            d.wait = 1500
            for (r in phone { reminders() }) phone { forgetReminder(r.key) }
            part("guide-and-cancel") {
                b_wait("no reminder is left on the TV", 40_000) { tv.keeping.told.isEmpty() }
                e.guide()
                right(2)
                val p = Hands.onMain { e.desk!!.grid.here.program!! }
                pic("guide-program")
                held()
                b_find("Remind me")
                pic("guide-remind-selected")
                ok()
                house("one reminder") { phone { reminders() }.size == 1 }
                pic("guide-reminded")
                reopen()
                e.guide()
                for (n in 0 until 6) if (Hands.onMain { e.desk!!.grid.here.program?.start } != p.start) right()
                pic("guide-after-reopening")
                held()
                b_find("Cancel reminder")
                pic("guide-cancel-selected")
                ok()
                sees("Undo")
                pic("guide-cancelled")
                house("none") { phone { reminders() }.isEmpty() }
                down()
                pic("guide-on-undo")
                ok()
                house("exactly one survives") { phone { reminders() }.map { it.start } == listOf(p.start) }
                SystemClock.sleep(1500)
                pic("guide-undone")
            }
        }
    }

    /** Which app is in front, as the box says it. */
    private fun b_front(): String = Hands.shell("dumpsys activity activities").lineSequence().firstOrNull { "ResumedActivity" in it }.orEmpty().trim()

    /** A reminder that comes up in a minute or less, set as on a phone. [lead]: minutes before the start at which the card comes. */
    private fun b_soon(channel: Card, tag: String, lead: Int = 1) = (now + lead * 60 + 40).let { at ->
        phone { remind(tallylamp.core.guide.Marks.key(channel.key, at), tallylamp.core.wire.ReminderRequest(channel.key, at, "Due Now $tag", lead)) }
    }

    @Test
    fun i12_reminderWhileASmallPictureStays() = walk("12") {
        Hands.shell("appops set ${app.packageName} SYSTEM_ALERT_WINDOW allow")
        val lumen = channel("Lumen")
        val marigold = channel("Marigold")
        fun forgets() {
            for (r in phone { reminders() }) phone { forgetReminder(r.key) }
        }
        fun front() {
            app.startActivity(android.content.Intent(app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
            b_wait("Tallylamp is in front, whole") { tv.isShown && !tv.inCorner }
        }
        fun leftWith(tag: String) {
            forgets()
            front()
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); hub.tuner.stop() }
            e.watch(lumen)
            b_soon(marigold, tag)
            SystemClock.sleep(3000)
            home()
            SystemClock.sleep(3000)
            expect("the small picture stands over Android's home: ${b_front()}", tv.inCorner && app.packageName !in b_front())
            pic("$tag-small-picture")
            expect("the card came", runCatching { Hands.until("the card", 120_000) { tv.reminders.card != null } }.isSuccess)
        }
        part("this-tv") {
            b_settings(Group.THIS_TV)
            b_find("Picture in picture on Home")
            if (!tv.settings.now[All.ThisTv.corner]) ok()
            b_wait("it is on") { tv.settings.now[All.ThisTv.corner] }
            pic("setting-on")
        }
        part("card") {
            leftWith("a")
            SystemClock.sleep(1000)
            pic("card-2s")
            SystemClock.sleep(2200)
            pic("card-5s")
            right()
            pic("on-remind-at-start")
            right()
            pic("on-dismiss")
            ok()
            b_wait("the card is gone") { tv.reminders.card == null }
            SystemClock.sleep(1500)
            pic("dismissed")
            expect("the other app is left alone: ${b_front()}", app.packageName !in b_front())
        }
        part("watch") {
            leftWith("b")
            SystemClock.sleep(1500)
            pic("card-watch-selected")
            ok()
            holds("full video again, on Marigold", 60_000) { tv.isShown && !tv.inCorner && e.state.session?.key == marigold.key && tv.player.state.value.picture.shown > 5 }
            expect("Tallylamp is in front: ${b_front()}", app.packageName in b_front())
            SystemClock.sleep(1500)
            pic("watching")
        }
        part("back") {
            leftWith("c")
            SystemClock.sleep(1500)
            pic("card-before-back")
            back()
            b_wait("Back takes the card away") { tv.reminders.card == null }
            SystemClock.sleep(1500)
            pic("after-back")
            expect("and leaves the other app: ${b_front()}", app.packageName !in b_front())
        }
        part("remind-at-start") {
            leftWith("d")
            SystemClock.sleep(1500)
            right()
            pic("remind-at-start-selected")
            ok()
            b_wait("the card is gone") { tv.reminders.card == null }
            SystemClock.sleep(1000)
            pic("remind-at-start-chosen")
            expect("it comes again as the program begins", runCatching { Hands.until("the second card", 120_000) { tv.reminders.card != null } }.isSuccess)
            SystemClock.sleep(1500)
            pic("second-card")
            expect("with what has started now: ${Hands.words.takeLast(300)}", tv.reminders.card != null)
            right()
            ok()
            b_wait("the card is gone") { tv.reminders.card == null }
            expect("the other app is left alone: ${b_front()}", app.packageName !in b_front())
        }
        front()
        forgets()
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
        val lumen = channel("Lumen")
        val marigold = channel("Marigold")
        part("card") {
            b_settings(Group.THIS_TV)
            b_find("Picture in picture on Home")
            if (!tv.settings.now[All.ThisTv.corner]) ok()
            b_wait("picture in picture is on") { tv.settings.now[All.ThisTv.corner] }
            pic("pip-on")
            // The wheels go in fives, so no start is "one minute ahead": the card is asked for one minute before the next five.
            Hands.onMain { tv.settings.choose(All.Recordings.before, 1) }
            b_settings(Group.RECORDINGS)
            b_find("Set a custom reminder")
            pic("on-custom")
            ok()
            b_opens("Channel")
            ok()
            b_wait("the channels") { "Channel" != b_ring.trim() && b_ring.isNotEmpty() }
            b_find("Marigold")
            ok()
            SystemClock.sleep(600)
            b_find("Time")
            ok()
            var start = (now + 299) / 300 * 300
            if (start - now < 130) start += 300
            val z = java.time.Instant.ofEpochSecond(start).atZone(ZoneId.systemDefault())
            b_clock("${(z.hour + 11) % 12 + 1}", z.minute, if (z.hour < 12) "AM" else "PM")
            pic("time")
            ok()
            SystemClock.sleep(600)
            b_find("Set reminder")
            pic("form")
            ok()
            house("the reminder is in the house") { phone { reminders() }.map { it.start to it.channel } == listOf(start to marigold.key) }
            SystemClock.sleep(1200)
            pic("set")
            e.watch(lumen)
            SystemClock.sleep(1500)
            pic("watching-lumen")
            home()
            SystemClock.sleep(3000)
            expect("the small picture stands over Android's home: ${b_front()}", tv.inCorner && app.packageName !in b_front())
            pic("small-window")
            expect("the card came", runCatching { Hands.until("card", 420_000) { tv.reminders.card != null } }.isSuccess)
            SystemClock.sleep(1500)
            pic("card")
            ok()
            holds("Marigold on the full screen", 60_000) { tv.isShown && !tv.inCorner && e.state.session?.key == marigold.key && tv.player.state.value.picture.shown > 5 }
            expect("Tallylamp is in front: ${b_front()}", app.packageName in b_front())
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
        val screen = Hands.onMain { hub.boot.value!!.screen!!.id }
        phone { saveLocks(screen, LockRules(0, false, true)) }
        holds("the TV knows") { hub.boot.value?.locks?.settings == true && hub.boot.value?.locks?.minutes == 0 }
        /** The PIN's time is over, as ten minutes later: what the server keeps of it is taken back. */
        fun over() = runBlocking { hub.client.lockAgain(settings = true) }
        fun pad(tag: String) {
            sees("Settings are locked", 20_000)
            pic("$tag-pad")
            types("1357")
            holds("$tag: the pad is gone", 30_000) { tv.locks.asks == null }
        }
        part("entry") {
            a_backHome()
            a_rail("Settings", "settings-in-the-menu")
            pad("entry")
            SystemClock.sleep(1000)
            pic("in-settings")
            a_backHome()
            SystemClock.sleep(800)
            pic("left-to-home")
            a_rail("Settings")
            pad("entry-again")
        }
        for ((what, tag) in listOf("Program guides" to "guides", "Household settings" to "household")) part(tag) {
            if (Hands.onMain { tv.pages.top !is Page.Settings }) {
                a_backHome()
                a_rail("Settings")
                pad(tag)
            }
            SystemClock.sleep(800)
            if (!a_onSections()) left()
            over() // before the section is drawn: what it had read already it would still show
            if (!a_to("Household", KEYCODE_DPAD_DOWN, 14)) a_to("Household", KEYCODE_DPAD_UP, 14)
            a_ringOn("$tag: among the sections", "Household")
            ok()
            SystemClock.sleep(3000)
            pic("$tag-household")
            right()
            a_find(what)
            SystemClock.sleep(800)
            note("row: ${Hands.ringOn}")
            a_ringOn("$tag: the row says Locked", "Locked")
            pic("$tag-row-locked")
            expect("$tag: not a dead retry", "unavailable" !in Hands.ringOn && "Enter an adult PIN on this device" !in Hands.words)
            ok()
            holds("$tag: OK opens the pad", 20_000) { tv.locks.asks != null }
            pic("$tag-pad-from-the-row")
            types("1357")
            holds("$tag: the pad is gone", 30_000) { tv.locks.asks == null }
            SystemClock.sleep(3500)
            pic("$tag-loaded")
            note("after: ${Hands.ringOn}")
            fun noLock(where: String) = expect("$tag: no lock is left $where: ${Hands.words.take(900)}", "Locked" !in Hands.words.split(" | "))
            noLock("in sight")
            expect("$tag: the ring stays on the page", Hands.ringOn.isNotEmpty())
            a_find("Living room TV")
            SystemClock.sleep(800)
            pic("$tag-devices")
            noLock("further down")
            back()
            back()
        }
    }

    private fun a_onSections() = Group.entries.any { Hands.ringOn.trim() == it.label }

    @Test
    fun n06_emptyAndFailedSheets() = walk("L6") {
        val c = list.first { it.plain }
        /** A sheet that is empty or could not: the ring on a way on, OK does that, and Back goes to what opened it. */
        fun failed(tag: String, way: String = "Try again") {
            SystemClock.sleep(5000)
            pic("$tag-sheet")
            a_ringOn("$tag: a way on under the ring", way, 20_000)
            ok()
            SystemClock.sleep(5000)
            pic("$tag-after-ok")
            if (way == "Try again") expect("$tag: still a way on: '${Hands.ringOn}'", "Try again" in Hands.ringOn || "Close" in Hands.ringOn)
        }
        fun backTo(tag: String, trigger: String) {
            back()
            SystemClock.sleep(1200)
            pic("$tag-back")
            a_ringOn("$tag: Back returns to what opened it", trigger)
        }
        part("devices-alone") {
            a_alone()
            e.watch(c)
            Hands.onMain { tv.watch.gone() }
            held()
            bar("Devices")
            SystemClock.sleep(800)
            pic("devices-button")
            ok()
            sees("No other devices", 30_000)
            SystemClock.sleep(1000)
            pic("devices-sheet")
            a_ringOn("devices: a way on under the ring", "Close")
            ok()
            SystemClock.sleep(1200)
            pic("devices-closed")
            a_ringOn("devices: Close returns to the button", "Devices")
            ok()
            sees("No other devices", 30_000)
            backTo("devices", "Devices")
            back()
            a_comeBack()
        }
        part("offline") {
            e.guide()
            a_row(c)
            SystemClock.sleep(1500)
            Hands.shell("cmd connectivity airplane-mode enable")
            SystemClock.sleep(4000)
            held()
            a_find("Channel feeds")
            pic("feeds-trigger")
            ok()
            failed("feeds")
            backTo("feeds", "Channel feeds")
            back()
            held()
            a_find(Menus.EDIT_CHANNEL)
            ok()
            a_find("Rename")
            pic("rename-trigger")
            ok()
            failed("rename")
            backTo("rename", "Rename")
            back()
            back()
            left()
            SystemClock.sleep(800)
            held()
            a_find(Menus.SHIFT_TIMES)
            pic("shift-group-trigger")
            ok()
            failed("shift-group")
            backTo("shift-group", Menus.SHIFT_TIMES)
            back()
            online()
            SystemClock.sleep(5000)
            a_settings(Group.HOUSE)
            sees("Storage", 30_000)
            SystemClock.sleep(3000)
            Hands.shell("cmd connectivity airplane-mode enable")
            SystemClock.sleep(4000)
            a_find("Trakt")
            pic("trakt-trigger")
            ok()
            failed("trakt")
            backTo("trakt", "Trakt")
            a_find("OpenSubtitles")
            pic("opensubtitles-trigger")
            ok()
            failed("opensubtitles")
            backTo("opensubtitles", "OpenSubtitles")
            back()
            back()
            online()
            SystemClock.sleep(5000)
        }
        /** The "..." of a title's page, and what it offers. */
        fun more(card: Card, tag: String, what: () -> Unit) {
            page(Page.Title(card.key), card.title)
            SystemClock.sleep(3000)
            pic("$tag-title")
            expect("$tag: More is beside the other buttons", a_to("More", KEYCODE_DPAD_RIGHT, 8))
            pic("$tag-more-selected")
            ok()
            SystemClock.sleep(1500)
            pic("$tag-more-menu")
            what()
            backTo("$tag-more", "More")
        }
        part("title-without-versions") {
            var show: Card? = null
            var one: Card? = null
            var why = ""
            Hands.eventually("the server is heard again", 90_000) {
                runCatching {
                    show = phone { browse("shows", limit = 30) }.cards.firstOrNull { phone { title(it.key) }.copies.isEmpty() }
                    one = phone { browse("films", limit = 60) }.cards.firstOrNull { phone { title(it.key) }.copies.size == 1 }
                }.onFailure { why = it.toString() }.isSuccess
            }
            note("show without versions: ${show?.title}, movie with one: ${one?.title} $why")
            val none = show
            if (none == null) note("the test household has no title without a version: every movie and show of it has at least one") else more(none, "no-copies") { expect("a title without versions offers none", "Version" !in Hands.words) }
            val film = one
            if (film == null) note("no movie of the test household has exactly one version") else more(film, "one-copy") {
                expect("one version is not a choice", "Version details" in Hands.words && "Choose which one plays" !in Hands.words)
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
            val c = list.first { it.plain }
            e.watch(c)
            a_settings(Group.PEOPLE)
            a_find("Watch privately")
            pic("watch-privately-selected")
            ok()
            holds("private") { hub.isPrivate }
            SystemClock.sleep(800)
            pic("watch-privately-on")
            back()
            back()
            a_backHome()
            SystemClock.sleep(1500)
            pic("home-private-with-a-stream")
            for (i in 0 until 14) {
                if (a_onRail) break
                left()
                SystemClock.sleep(250)
            }
            SystemClock.sleep(1200)
            pic("rail-open")
            for (i in 0 until 14) up()
            SystemClock.sleep(600)
            val seen = mutableListOf<String>()
            for (i in 0 until 16) {
                val on = Hands.ringOn.trim()
                seen += on
                pic("rail-row-${seen.size}")
                down()
                SystemClock.sleep(400)
                if (Hands.ringOn.trim() == on) break
            }
            note("rows: ${seen.joinToString(" / ")}")
            expect("twelve rows from the profile to the lamp: ${seen.size}", seen.size == 12)
            expect("the last is the lamp", seen.lastOrNull().orEmpty().let { it.isNotEmpty() && !a_isRail(it) && "Private" !in it })
            back()
            SystemClock.sleep(800)
            pic("back-from-rail")
            a_settings(Group.PEOPLE)
            a_find("Watch privately")
            ok()
            holds("private again off") { !hub.isPrivate }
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
        val guide = phone { guide("mine", limit = 100) }.channels
        fun catchup(name: String) = guide.firstOrNull { it.name == name }?.catchup
        note("catch-up: Chapel Light ${catchup("Chapel Light")}, Foundry ${catchup("Foundry")}")
        expect("neither of the two has catch-up", catchup("Chapel Light") == 0 && catchup("Foundry") == 0)
        fun schedule(channel: String, hour: Int, minute: Int, repeat: String?, tag: String): String {
            b_form(channel, hour, minute, true, repeat, tag, pictures = true)
            ok()
            val said = b_told(tag)
            b_putAway()
            return said
        }
        part("two-overlapping") {
            schedule("Chapel Light", 11, 15, null, "first")
            val said = schedule("Foundry", 11, 15, null, "second")
            expect("a warning that says who has priority: $said", "Recording conflict" in said && "Chapel Light 11:15 PM has priority" in said)
            expect("the hour of the other is not said twice over", "11:15 PM at 11:15 PM" !in said)
            expect("and promises nothing for the second", "will be recorded" !in said)
            b_page(Page.Recordings)
            b_wait("both are on the page", 40_000) { tv.keeping.kept()?.coming?.size == 2 }
            SystemClock.sleep(1000)
            pic("upcoming")
            sees("11:15 PM to 12:15 AM Tue")
            sees("Foundry. Overlaps Chapel Light 11:15 PM") // what stands in the way is a sentence of its own, with the hour once
            expect("no end time is cut: ${Hands.cut}", Hands.cut.none { "12:" in it })
            b_find("Foundry 11:15 PM")
            SystemClock.sleep(600)
            pic("upcoming-second-selected")
            back()
            SystemClock.sleep(800)
            pic("after-back")
        }
        part("weekdays") {
            val said = schedule("Chapel Light", 6, 15, "Weekdays", "weekdays")
            expect("the rule is saved: ${said.take(300)}", "Recording rule saved" in said)
            expect("on the household's clock", phone { series() }.single().rule.at == "13:15")
            b_page(Page.Recordings)
            b_wait("the weekdays are on the page", 40_000) { tv.keeping.series.singleOrNull()?.coming?.isNotEmpty() == true }
            SystemClock.sleep(1000)
            pic("weekday-rows")
            sees("6:15 to 7:15 PM")
            b_find("6:15 to 7:15 PM")
            SystemClock.sleep(600)
            pic("weekday-row-selected")
            expect("no end time is cut: ${Hands.cut}", Hands.cut.none { "12:" in it || "7:15" in it })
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
            // One of each: a series, something to come, and one recording of its own that is saved.
            phone { addSeries(SeriesRule(a.key, "By The Clock", nights = listOf(1), at = "15:00", minutes = 60)) }
            phone { record(RecordRequest(a.key, now + 7200, now + 9000, "Once Only", fromReel = false)) }
            val saved = phone { record(RecordRequest(a.key, 0, now + 1800, "Saved One", fromReel = true)) }
            house("it has a picture", 90_000) { phone { recordings() }.first { it.id == saved.id }.since > 0 }
            phone { stopRecording(saved.id) }
            house("it is saved", 40_000) { phone { recordings() }.first { it.id == saved.id }.state in setOf("done", "partial") }
            b_page(Page.Recordings)
            sees("One-time", 30_000)
            SystemClock.sleep(1000)
            pic("page")
            for (i in 0 until 6) {
                if (listOf("All", "Upcoming", "Series", "One-time").any { b_ring.trim() == it }) break
                up()
            }
            runCatching { b_to("All", KEYCODE_DPAD_LEFT, 4) }.onFailure { b_to("All", KEYCODE_DPAD_RIGHT, 4) }
            SystemClock.sleep(600)
            pic("all-tab")
            b_to("One-time", KEYCODE_DPAD_RIGHT, 4)
            SystemClock.sleep(600)
            pic("one-time-tab")
            ok()
            SystemClock.sleep(1000)
            pic("one-time-chosen")
            sees("Saved One")
            expect("nothing is said of what this part does not list", "Once Only" !in Hands.words)
            back()
            SystemClock.sleep(1000)
            pic("after-back")
        }
        part("end-late-24h") {
            b_settings(Group.LOOK)
            b_find("24-hour clock")
            ok()
            b_wait("24 hours") { hub.boot.value?.prefs?.clock24 == true }
            pic("24-on")
            back()
            b_settings(Group.RECORDINGS)
            b_find("End late")
            SystemClock.sleep(1200)
            pic("end-late-help")
            val late = { household: Int -> Hands.onMain { tv.keeping.let { k -> k.says.oclock(tallylamp.core.keep.RuleClock.here(tallylamp.core.keep.Wall(household, emptySet()), k.home, k.says.zone, now).at) } } }
            note("the household's zone is ${tv.keeping.home}, the TV's ${ZoneId.systemDefault()}: 22:00 and 05:00 there are ${late(22 * 60)} and ${late(5 * 60)} here")
            sees("${late(22 * 60)} until just before ${late(5 * 60)}")
            expect("in the 24 hour form", Regex("\\b[AP]M\\b") !in Hands.words)
            ok()
            SystemClock.sleep(1000)
            pic("end-late-choices")
            expect("an hour is said as one: ${Hands.words.takeLast(200)}", "1 hour" in Hands.words && "60 minutes" !in Hands.words)
            back()
        }
        part("versions") {
            Hands.onMain { hub.prefer { it.copy(clock24 = false) } }
            val film = film("Honest Reef: Both Sides")
            b_page(Page.Title(film.key))
            b_wait("the versions are counted", 60_000) { "versions" in Hands.words }
            b_to("versions", KEYCODE_DPAD_RIGHT, 8)
            pic("on-versions")
            ok()
            sees("remembers it for this title")
            SystemClock.sleep(1200)
            val rows = mutableListOf(b_ring)
            pic("versions")
            while (b_moves(KEYCODE_DPAD_DOWN)) rows += b_ring
            pic("versions-bottom")
            note("versions:\n" + rows.joinToString("\n"))
            val said = rows.joinToString("\n")
            expect("nothing said twice", rows.none { r -> Regex("Saved on server").findAll(r).count() > 1 || Regex("Labeled (\\w+)").findAll(r).map { it.groupValues[1] }.toList().let { it.size != it.distinct().size } })
            expect("no lower case after a period", Regex("\\. about ") !in said)
            back()
            SystemClock.sleep(1000)
            pic("after-back")
            expect("the ring is back on the button: $b_ring", "versions" in b_ring)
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
