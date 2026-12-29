package tallylamp.tv.change

import android.view.KeyEvent.*
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.settings.Order
import tallylamp.core.browse.Menus
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.GroupsBy
import tallylamp.core.settings.Settings
import tallylamp.core.wire.GroupChange
import tallylamp.core.wire.GuideChoice
import tallylamp.tv.Hands
import tallylamp.tv.guide.Evening
import tallylamp.tv.guide.GuidesSheet
import tallylamp.tv.guide.On

/** Finding channels by the provider's groups, what is out of sight until somebody asks for it, and a second program guide in the house (app/evening.sh -a tallylamp.tv.change.GroupsOnTvTest). */
class GroupsOnTvTest {
    @get:Rule val sees = Hands.WhenItFails()
    private val e = Evening()
    private val tv get() = e.tv
    private val desk get() = checkNotNull(e.desk) { "no guide on the screen" }
    private fun press(vararg codes: Int) = e.press(*codes)
    private fun until(what: String, ms: Long = 20_000, ok: () -> Boolean) = e.until(what, ms, ok)
    private fun row(at: Int) = Hands.onMain { desk.grid.listings.channel(at)!! }
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }
    private fun menu(what: String) {
        e.hold(KEYCODE_DPAD_CENTER)
        if (what in setOf("Rename", "Channel number", "Logo", Menus.SHIFT_TIMES, Menus.GUIDE_SOURCE)) { // what is done once in years stands behind one line
            Hands.walkTo(Menus.EDIT_CHANNEL)
            press(KEYCODE_DPAD_CENTER)
            Hands.sees(Menus.FOR_HOUSEHOLD)
        }
        Hands.walkTo(what)
        press(KEYCODE_DPAD_CENTER)
    }

    private val house = InstrumentationRegistry.getArguments().getString("house")!!

    /** An address is typed on a phone, so the app has no way to add one. */
    private fun addsGuide() {
        val port = house.substringAfterLast(':').toInt()
        val body = """{"address":"http://127.0.0.1:${port + 1}/another/guide.xml","name":"Meridian"}""".toRequestBody("application/json".toMediaType())
        e.phone.http.newCall(Request.Builder().url("$house/api/guides").header("Origin", house).post(body).build()).execute().use { check(it.isSuccessful) { "${it.code}: ${it.body.string()}" } }
    }

    private fun panel(what: String) {
        val port = house.substringAfterLast(':').toInt()
        OkHttpClient().newCall(Request.Builder().url("http://10.0.2.2:${port + 1}/_panel/$what").post(ByteArray(0).toRequestBody()).build()).execute().close()
    }

    @Before
    fun clean() {
        e.begin()
        for (g in phone { guides() }.sources) phone { removeGuide(g.id) }
        e.guide()
    }

    @After
    fun over() = Hands.onMain { tv.settings.change { Settings() }; tv.sheets.clear() }

    private fun groups() {
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
    }

    @Test
    fun a_theProvidersGroupsOnePressAway() {
        groups()
        Hands.picture("groups-01-ours")
        assertTrue("nothing of the provider's on the first screen", desk.groups.take(desk.roll.full).none { it.kind == "group" })
        menu("Group order")
        Hands.walkTo(GroupsBy.PROVIDER.label)
        Hands.picture("groups-02-order")
        press(KEYCODE_DPAD_CENTER, KEYCODE_BACK, KEYCODE_BACK)
        until("chosen") { tv.settings.now[All.Channels.groupsBy] == GroupsBy.PROVIDER }
        val ids = desk.groups.map { it.id }
        assertEquals("what is their own, everything, and then those", listOf("fav", "all"), ids.filter { it != "recent" }.take(2))
        val provider = desk.groups.dropWhile { it.kind != "group" }.takeWhile { it.kind == "group" }
        assertTrue("${provider.size} of them, one after the other", provider.size > 60)
        assertEquals("in the provider's order", provider.map { it.place }.sorted(), provider.map { it.place })
        Hands.onMain { desk.roll.to(ids.indexOf(provider.first().id)); desk.column.again() }
        Hands.picture("groups-03-the-providers")
        // Round at both ends.
        Hands.onMain { desk.roll.to(0); desk.column.again() }
        press(KEYCODE_DPAD_UP)
        assertEquals("up from the first is the last", desk.groups.lastIndex, desk.roll.index)
        press(KEYCODE_DPAD_DOWN)
        assertEquals(0, desk.roll.index)
        // Whoever is in one finds it under the thumb with one press, and its neighbor with the next.
        Hands.onMain { desk.choose(provider[2]) }
        until("in it") { desk.group.id == provider[2].id && desk.grid.channel != null }
        press(KEYCODE_BACK) // into the channels, and back to the groups with one press
        until("the channels") { desk.on == On.GRID }
        groups()
        assertEquals(provider[2].id, desk.groups[desk.roll.index].id)
        press(KEYCODE_DPAD_DOWN)
        until("the next one opens as the finger rests") { desk.group.id == provider[3].id }
        // By hand, and back from that with Undo.
        menu("Group order")
        Hands.walkTo("Custom order")
        press(KEYCODE_DPAD_CENTER)
        until("it is up") { desk.carries == provider[3].id }
        press(KEYCODE_DPAD_UP, KEYCODE_DPAD_CENTER)
        until("one further up") { desk.groups.indexOfFirst { it.id == provider[3].id } < desk.groups.indexOfFirst { it.id == provider[2].id } }
        menu("Group order")
        Hands.walkTo(GroupsBy.NAME.label)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Your custom group order was replaced")
        press(KEYCODE_BACK, KEYCODE_BACK)
        Hands.picture("groups-04-by-name")
        val names = desk.groups.filter { it.kind == "group" }.map { it.name.lowercase() }
        assertEquals(names.sorted(), names)
    }

    @Test
    fun b_groupsForAdultsAreOutOfSight() {
        assumeTrue("run it with app/evening.sh -a", phone { scopes() }.any { it.adult })
        groups()
        fun adult() = desk.groups.filter { it.adult }.map { it.name }
        assertTrue("not until somebody asks: ${adult()}", adult().isEmpty())
        menu("Show or hide groups")
        Hands.walkTo("Show adult groups")
        Hands.picture("groups-05-adults")
        assertFalse(Hands.words, "AFTER DARK" in Hands.words)
        press(KEYCODE_DPAD_CENTER)
        until("there they are") { adult().size == 2 }
        press(KEYCODE_BACK, KEYCODE_BACK)
        Hands.onMain { desk.roll.to(desk.groups.indexOfFirst { it.adult }); desk.column.again() }
        Hands.picture("groups-06-adults-shown")
        Hands.onMain { tv.settings.choose(All.Channels.adult, false) }
        until("and away again") { adult().isEmpty() }
    }

    @Test
    fun c_aSecondGuide() {
        addsGuide()
        Hands.eventually("it is read", 90_000) { phone { guides() }.sources.singleOrNull()?.let { it.on && !it.busy && it.fetched > 0 && it.problem.isEmpty() } == true }
        // How the guides do.
        menu("Program guides")
        Hands.sees("Provider's guide updated")
        Hands.sees("Meridian")
        Hands.sees("updated ")
        Hands.picture("guides-01-two")
        Hands.walkTo("Meridian")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("off") { phone { guides() }.sources.single().on.not() }
        Hands.picture("guides-02-off")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("on") { phone { guides() }.sources.single().on }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Refresh now")
        Hands.picture("guides-03-one")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Current name: Meridian")
        Thread.sleep(1200) // the keyboard comes by itself
        Hands.shell("input text -Two")
        press(KEYCODE_BACK)
        Hands.walkTo("Save")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("another name") { phone { guides() }.sources.single().name == "Meridian-Two" }
        Hands.sees("Meridian-Two")
        // Channels nobody has listings of, and a guide for one of them.
        Hands.walkTo("Channels without a guide")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Every channel of My channels has listings") // the demo's everyday lineup has them all
        Hands.walkTo("Include all channels")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Channel ")
        Hands.picture("guides-04-without")
        press(KEYCODE_DPAD_DOWN)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Program guide source")
        Hands.picture("guides-05-choose")
        press(KEYCODE_BACK, KEYCODE_BACK, KEYCODE_BACK, KEYCODE_BACK)
        until("one step for each sheet") { !tv.sheets.any }
        // A channel follows another guide, then the provider's alone, then whatever the house finds by itself.
        val c = row(1)
        Hands.onMain { desk.goToRow(1) }
        menu("Program guide source")
        Hands.sees("Provider's guide only")
        until("what fits") { "Meridian-Two" in Hands.words }
        Hands.picture("guides-06-fits")
        for (n in 0 until 12) if ("from Meridian" in Hands.focused || "Meridian-Two" in Hands.focused) break else press(KEYCODE_DPAD_DOWN)
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("the house has it") { phone { channel(c.key) }.guide?.why == "chosen" }
        menu("Program guide source")
        Hands.sees("chosen by hand")
        Hands.walkTo("Provider's guide only")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("none beside it") { phone { channel(c.key) }.guide.let { it == null || it.guide.isEmpty() } }
        menu("Program guide source")
        Hands.walkTo("Match automatically")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("it is found again") { phone { channel(c.key) }.guide?.why.let { it == null || it != "chosen" } }
        // Read again now, and one that does not answer says so.
        panel("fail?source=guide&mode=refuse")
        menu("Program guides")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Refreshing channels and guides")
        panel("fail?source=guide&mode=off")
    }

    @Test
    fun d_guidesNobodyFollowsGoTogether() {
        addsGuide()
        Hands.eventually("it is read", 90_000) { phone { guides() }.sources.singleOrNull()?.let { !it.busy && it.fetched > 0 } == true }
        val id = phone { guides() }.sources.single().id
        phone { saveGuide(id, tallylamp.core.wire.GuideRequest(on = false)) } // nobody follows one that is off
        Hands.eventually("nobody follows it") { phone { guides() }.sources.single().let { it.channels == 0 && !it.busy } }
        Hands.onMain { desk.sheet("guides") { GuidesSheet(desk) } }
        Hands.sees("Remove unused guides")
        Hands.walkTo("Remove unused guides")
        Hands.picture("guides-07-unused")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Remove Meridian?") // it asks first, with the ring on the way out
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.eventually("gone") { phone { guides() }.sources.isEmpty() }
    }

    @Test
    fun e_theChannelsPageOfTheSettings() {
        Hands.onMain { tv.open(Page.Settings(Group.CHANNELS.name)) }
        Hands.focusOn(Group.CHANNELS.label)
        press(KEYCODE_DPAD_RIGHT)
        Hands.picture("groups-07-settings")
        Hands.walkTo("Use the provider's channel numbers")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("the house has the provider's numbers") { phone { houseSettings() }.numbers == "provider" }
        Hands.picture("groups-08-numbers")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("and its own again") { phone { houseSettings() }.numbers.isEmpty() }
        Hands.walkTo("Import favorites from another app")
        Hands.sees("Code for a phone")
        Hands.picture("groups-09-bring")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("/settings/channels?at=bring")
        press(KEYCODE_BACK)
        // What was changed in the house by hand is in the groups at once, whoever did it.
        phone { saveGroup("kids", GroupChange(name = "Little ones")) }
        until("another name") { e.room.groups.any { it.name == "Little ones" } }
        phone { removeGroup("kids") }
        until("its own") { e.room.groups.any { it.name == "Kids" } }
    }

    @Test
    fun f_oneThatDoesNotAnswerSaysSo() {
        panel("fail?source=guide&mode=refuse")
        try {
            addsGuide()
            Hands.eventually("the house has tried it", 60_000) { phone { guides() }.sources.singleOrNull()?.let { !it.busy && it.problem.isNotEmpty() } == true }
        } finally {
            panel("fail?source=guide&mode=off")
        }
        menu("Program guides")
        Hands.sees(phone { guides() }.sources.single().problem.take(12))
        Hands.picture("guides-08-trouble")
    }

    @Test
    fun g_kindsOfMoviesAndCountingAnew() {
        Hands.onMain { tv.open(Page.Settings(Group.TITLES.name)) }
        Hands.focusOn(Group.TITLES.label)
        press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo(tallylamp.tv.settings.MOVIE_GENRES)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Hide all")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.eventually("one kind is out") { phone { hiddenThings() }.groups.count { it.key.startsWith("films:") } == 1 }
        Hands.picture("groups-10-kinds")
        Hands.walk(KEYCODE_DPAD_UP, "Show all")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("and in again") { phone { hiddenThings() }.groups.none { it.key.startsWith("films:") } }
        press(KEYCODE_BACK)
        e.guide()
        menu("Sort channels")
        Hands.walkTo(Order.WATCHED.label)
        press(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Reset channel watch time")
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("from now on") { phone { prefs() }.watchedFrom > 0 }
        press(KEYCODE_BACK, KEYCODE_BACK)
    }

    /** A question deletes what it spoke of: a group as the menu was opened on it, a guide only while no more channels follow it than the question said. */
    @Test
    fun d_aGroupAndAGuideThatHaveBecomeMoreSinceTheyWereAskedAboutStay() {
        val first = desk.group.id
        val c = row(1)
        for (g in phone { groups() }.groups.filter { it.kind == "house" && it.name.endsWith("night") }) phone { removeGroup(g.id) }
        val g = phone { addGroup("Late night", listOf(c.key)) }
        until("the TV has it") { desk.groups.any { it.id == g.id } }
        Hands.onMain { desk.choose(desk.groups.first { it.id == g.id }) }
        until("in it") { desk.group.id == g.id && desk.grid.channel?.key == c.key }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Add to favorites")
        Thread.sleep(1500) // the lines about the group come a frame later, below what is in sight, and it is read as the menu opens
        phone { saveGroup(g.id, GroupChange(name = "Very late night")) }
        until("this TV knows") { desk.groups.any { it.name == "Very late night" } }
        Hands.walkTo("Delete this group")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Late night was changed meanwhile, so it was not deleted.")
        assertTrue(phone { groups() }.groups.any { it.id == g.id })
        phone { removeGroup(g.id) }

        addsGuide()
        Hands.eventually("it is read", 90_000) { phone { guides() }.sources.singleOrNull()?.let { it.on && !it.busy && it.fetched > 0 } == true }
        val id = phone { guides() }.sources.single().id
        Hands.onMain { desk.choose(desk.groups.first { it.id == first }); desk.toGrid() } // a held OK among the groups has no guides
        until("where they began") { desk.group.id == first && desk.on == On.GRID && desk.grid.channel != null }
        // One of its channels is off it while the question is put, and takes it again.
        val key = (1..20).map { row(it).key }.first { phone { channel(it) }.guide?.guide == id }
        val all = phone { guides() }.sources.single().channels
        phone { follow(key, GuideChoice("", "")) }
        Hands.eventually("one fewer follows it") { phone { guides() }.sources.single().channels < all }
        Thread.sleep(1000)
        menu("Program guides")
        Hands.walkTo("Meridian")
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Remove it")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Remove Meridian?")
        val had = phone { guides() }.sources.single().channels
        phone { follow(key, null) }
        Hands.eventually("one more follows it") { phone { guides() }.sources.single().channels > had }
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.sees("Meridian was changed meanwhile, so nothing was removed.")
        Thread.sleep(2000)
        assertEquals("the guide stands", 1, phone { guides() }.sources.size)
        phone { removeGuide(id) }
    }
}
