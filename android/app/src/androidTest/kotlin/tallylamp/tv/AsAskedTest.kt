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
            sees("Marigold. Today, 6:15 to 7:15 PM.")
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
            sees("Marigold. Weekdays, 6:15 to 7:15 PM.") // the hour is said once also when the name has come back from the server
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
            sees("Marigold. Weekdays, 12:15 to 1:15 AM.")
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
                val row = android.graphics.Rect()
                // The sentence goes after a few seconds, and reading the screen through the box takes longer than that when it is busy: the app itself is asked.
                val heard = b_listens()
                ok()
                val words = "so you're reminded right away"
                b_wait("the card", 60_000) { tv.reminders.card != null && Hands.stands("Back dismisses it") != null }
                SystemClock.sleep(300)
                expect("it is said: $heard", heard.any { words in it })
                // The card comes with the server's word of it, which on a busy machine can be after the sentence has left: then the test says it again, to see where it goes beside the card.
                if (Hands.stands(words) == null) {
                    note("the sentence had left before the card came: said again by the test")
                    Hands.onMain { tv.notices.say(heard.lastOrNull { words in it }?.removeSuffix(".") ?: words) }
                }
                b_wait("the sentence beside the card") { Hands.stands(words) != null }
                SystemClock.sleep(300)
                val said = Hands.stands(words)
                val card = Hands.stands("Back dismisses it")
                // The picture first: the sentence goes by itself.
                Hands.shot("11-lead-alert")
                expect("the alert is possible: it comes now", tv.reminders.card != null)
                expect("the sentence at $said is not on the card at $card", said?.let { a -> card?.let { b -> !android.graphics.Rect.intersects(a, b) } } == true)
                Hands.stands("Set a custom reminder")?.let(row::set)
                expect("nor on the line with the ring: $said, $row", !row.isEmpty && said?.let { !android.graphics.Rect.intersects(it, row) } == true)
                SystemClock.sleep(1500)
                pic("lead-card")
                if (tv.reminders.card != null) {
                    b_to("Dismiss", KEYCODE_DPAD_RIGHT, 3)
                    pic("lead-on-dismiss")
                    ok()
                }
            }
            for (r in phone { reminders() }) phone { forgetReminder(r.key) }
            part("refused-and-accepted") {
                b_wait("no reminder is left on the TV", 40_000) { tv.keeping.told.isEmpty() }
                d.slow = 11_000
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
                d.slow = 1500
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
            d.slow = 1500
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

    /** Settings at [g], with the ring on the row that says [row]. */
    private fun c_settings(g: Group, row: String) {
        a_settings(g) // from a page that is new: a ring left over from the one before is not taken for this section's
        a_find(row) // by what the app says of its own screen: through the box a column of settings takes minutes on a busy machine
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
            val booked = Hands.onMain { e.desk!!.grid.here.program!!.title }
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
            Hands.onMain { tv.notices.say("$booked will be recorded.", tallylamp.tv.kit.Notices.Kind.GOOD) } // the app's own words for what was just booked
            SystemClock.sleep(900)
            pic("saved-notice-over-foot")
            clear("short notice", "$booked will be recorded.")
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
                // The ring is read from the app: through the box the way up takes longer than Undo waits on a busy machine.
                a_to("Show video preview", KEYCODE_DPAD_UP, 20)
                ok()
                press(KEYCODE_DPAD_DOWN)
                Hands.until("Undo has the ring, not \"${Hands.ringOn}\"", 8000) { "Undo" in Hands.ringOn }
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
                sees("1 change made for single channels and titles")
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
            // A long press with nothing of its own repeats the short one: the sheet says so before and after alike.
            sees("Before: same as short press")
            notSees("Before: nothing")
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
     * What lay over the picture, pictured while it fades: the box's animations run sixty times as slow meanwhile, for a fade of a fifth of a second is over before a picture of it is taken. The words of
     * the subtitles stay clear of it all the while.
     */
    private fun c_fading(name: String, leaves: () -> Unit) {
        try {
            Hands.shell("settings put global animator_duration_scale 60") // on a busy machine a picture takes seconds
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
            notSees("Playing on other devices")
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
            row("Default player")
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
            expect("the sheet says it on the default's row", "Default player" in Hands.ringOn && "Another app" in Hands.ringOn)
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
                c_settings(Group.PICTURE, "Default player")
                SystemClock.sleep(900)
                pic("no-player-setting")
                note("the setting with no player: ${Hands.words.take(700)}")
                ok()
                SystemClock.sleep(900)
                pic("no-player-choices")
                goTo("Tallylamp", KEYCODE_DPAD_UP, 4)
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
            // The control, watched openly: History leaves out what was looked at for less than half a minute, so both movies are on for longer.
            page(Page.Title(movie.key), movie.title)
            SystemClock.sleep(1500)
            ok()
            e.plays(movie.title, movie.key)
            SystemClock.sleep(36_000)
            back()
            Hands.onMain { hub.tuner.stop() }
            house("the control is in the history") { phone { history() }.items.any { it.card.key == movie.key } }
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
            SystemClock.sleep(36_000) // as long as the ordinary one, or History would leave it out whether private or not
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
            sees(movie.title) // the control: what was watched openly is there
            expect("no private title in the history", other.title !in Hands.words && phone { history() }.items.let { all -> all.any { it.card.key == movie.key } && all.none { it.card.key == other.key } })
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
                note("events this week: ${all.map { "${it.title} [${it.state}, ${it.feeds.size} feeds]" }.take(12)}")
                // A game that is on, which OK plays: one without a time only offers to be recorded.
                tab(tallylamp.core.browse.Board.When.NOW.label)
                down()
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
                val named = Hands.words // the words over the picture leave by themselves, and a picture takes long on a busy machine
                pic("episode")
                expect("it is the episode that is named: ${named.take(200)}", "Masquerade and Orchard" in named || "Pilot" in named)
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
                expect("the head counts both again: ${Hands.words.take(200)}", Regex("[12] of 2") in Hands.words)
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
                fun named() = expect("the page says what it is, and no more of what was taken off: ${Hands.words.take(300)}", "1 of 1" !in Hands.words && Hands.places("Watchlist").any { it.left > 150 && it.top < 200 })
                named()
                down()
                Hands.focusOn("Undo")
                pic("empty-on-undo")
                named()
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
                sees("No activity yet.") // nothing has streamed in this household yet: the empty log, beside the one that could not be had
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
            listOf("Give this device priority", "Autoplay next episode", "Show video preview", "Use the provider's channel numbers", "24-hour clock"))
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
                if (tag == "large" && here.startsWith("Screen margins")) {
                    pic("$tag-margins")
                    val starts = Hands.begins("Sides 6%, top and bottom 6%")
                    expect("what is chosen begins where the name does, on both its lines: $starts", starts.size == 2 && starts.all { it < 1f })
                }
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
    fun n01_largeCaptionsAboveTheBanner() = walk("L1", Settings().with(All.Banner.panel, 60).with(All.Banner.seconds, 15)) { // the pictures between two presses take a while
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
        for ((what, tag, then) in listOf(Triple("Program guides", "guides", "Provider guide"), Triple("Household settings", "household", "Subscription expires"))) part(tag) {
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
            a_ringOn("$tag: the ring is on what took the line's place", then)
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
            val more = Hands.find(Regex("And \\d+ more"))?.filter(Char::isDigit)?.toInt() ?: 0
            note("changes that do not fit: $more")
            repeat(more) { down() }
            SystemClock.sleep(900)
            pic("tivimate-the-rest")
            expect("Down shows the rest, to the last: ${Hands.words.takeLast(400)}", "Back to full screen" in Hands.words && Hands.find(Regex("And \\d+ more")) == null)
            expect("the ring stays on the answer: ${Hands.ringOn}", "Change buttons" in Hands.ringOn)
            back()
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
            goTo("Default player", KEYCODE_DPAD_DOWN, 8)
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
            goTo("Default player", KEYCODE_DPAD_DOWN, 3)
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
        val guide = phone { guide("mine", limit = 100) }.channels
        fun catchup(name: String) = guide.firstOrNull { it.name == name }?.catchup
        note("catch-up: Chapel Light ${catchup("Chapel Light")}, Foundry ${catchup("Foundry")}")
        expect("neither of the two has catch-up", catchup("Chapel Light") == 0 && catchup("Foundry") == 0)
        fun schedule(channel: String, hour: Int, minute: Int, repeat: String?, tag: String): String {
            b_form(channel, hour, minute, true, repeat, tag, pictures = true)
            val heard = b_listens() // a sentence in passing is gone before a busy machine has read the screen
            ok()
            val said = b_told(tag) + " | " + synchronized(heard) { heard.joinToString(" | ") }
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
            sees("OK to change or cancel.")
            // Up leads to one of the two buttons over the list, whichever stands nearer.
            runCatching { b_to("Schedule a recording", KEYCODE_DPAD_UP, 8) }.onFailure { b_to("Schedule a recording", KEYCODE_DPAD_RIGHT, 2) }
            SystemClock.sleep(600)
            pic("on-schedule")
            notSees("OK to change or cancel.")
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
                // Undo waits six seconds: what comes before it is asked of the app itself, which on a busy machine answers in time where the box does not.
                holds("the one taken off is named") { tv.notices.now?.say?.startsWith("Removed ${movie.title} from your watchlist") == true }
                val removed = Hands.now() // written down once the ring is on Undo, which holds the sentence there
                val at = ++step
                down()
                Hands.until("Undo has the ring, not \"${Hands.ringOn}\"", 8000) { "Undo" in Hands.ringOn }
                Hands.keep("L13-%02d-removed".format(at), removed)
                pic("on-undo")
                house("the recording is still kept") { phone { recordings() }.any { it.id == r.id && it.keep } }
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
            notSees("OK to change or cancel.") // OK here shows this part, and changes nothing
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
    // The info banner stays long here: a press and the look after it can take more than its five seconds on a busy machine, and the preview goes with the banner.
    fun n16_remoteRoundTripAndTheHomeRow() = walk("L16", Settings().with(All.Banner.seconds, 30)) {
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
            // There is nothing to look at before the list the arrows go through has come, which on a busy machine takes a while.
            holds("the list the arrows go through", 90_000) { hub.lineup.value?.beside(lumen.key, 1) != null }
            Hands.press(KEYCODE_CHANNEL_UP) // without the frames that press() waits for, which a busy machine draws seconds apart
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
            Hands.press(KEYCODE_CHANNEL_DOWN)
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
            // The sentence stands for a few seconds, and a picture of a busy machine takes longer: it is asked for in the app, and the screen is taken at once and written down afterwards.
            fun offers() = runCatching { Hands.until("the offer to leave", 3000) { Hands.stands("Press Back again to exit") != null } }.isSuccess
            back()
            if (!offers()) {
                // The first Back of Home goes to the top of the page or to the menu.
                note("first Back: ${Hands.ringOn}")
                back()
            }
            val offered = offers()
            val screen = Hands.now()
            val name = "%s-%02d-back-once".format(item, ++step)
            Hands.keep(name, screen)
            note("$name | ring: ${Hands.ringOn.take(160)}")
            expect("sees \"Press Back again to exit\"", offered)
            SystemClock.sleep(2500) // until it has gone: the first of the two presses below would leave the app by itself
            // The two presses may not lie far apart, so there is no picture between them.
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
