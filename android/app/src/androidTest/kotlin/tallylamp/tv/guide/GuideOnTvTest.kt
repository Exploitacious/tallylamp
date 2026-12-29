package tallylamp.tv.guide

import android.graphics.Bitmap
import tallylamp.tv.frame.GUIDE_NAME
import tallylamp.core.browse.Menus
import android.view.KeyEvent.*
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.guide.DAY
import tallylamp.core.guide.HOUR
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.FirstOk
import tallylamp.core.settings.FromNow
import tallylamp.core.settings.Order
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Caps
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Target
import tallylamp.tv.Hands

/** The guide with the keys of a remote, against the real server: app/evening.sh -o shots tallylamp.tv.guide.GuideOnTvTest */
class GuideOnTvTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val e = Evening()
    private val tv get() = e.tv
    private val desk get() = checkNotNull(e.desk) { "the guide is not on the screen" }
    private val cursor get() = desk.grid.cursor
    private fun press(vararg codes: Int) = e.press(*codes)
    private fun channel() = Hands.onMain { desk.grid.channel!! }
    private fun program() = Hands.onMain { desk.grid.here.program }
    private fun row(at: Int) = Hands.onMain { desk.grid.listings.channel(at)!! }
    private fun now() = System.currentTimeMillis() / 1000
    private fun until(what: String, ms: Long = 20_000, ok: () -> Boolean) = e.until(what, ms, ok)

    @Test
    fun okPlaysInTheWindowThenFillsTheScreenAndBackLeadsHere() {
        e.begin()
        e.guide()
        Hands.sees("My channels")
        Hands.shot("guide-01-nothing-is-on")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        val c = channel()
        assertEquals("the third row", row(2).key, c.key)
        assertEquals("moving tunes nothing", Phase.IDLE, Hands.onMain { e.state.phase })
        press(KEYCODE_DPAD_CENTER)
        e.plays("in the window", c.key)
        assertEquals("the guide stays", Page.Guide, tv.pages.top)
        Hands.picture("guide-02-in-the-window").let { assertTrue("the picture is in its window", Hands.colors(it, 0.66, 0.06, 0.95, 0.35) > 25) }
        press(KEYCODE_DPAD_CENTER)
        e.at(Page.Watching)
        press(KEYCODE_BACK)
        e.at(Page.Guide)
        assertEquals("it opens on what is on", c.key, channel().key)
        assertTrue(Hands.onMain { cursor.onNow })
        // Another look around does not touch the picture, and somebody who is back in a moment has not left.
        val session = e.state.session!!.id
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT)
        val where = program()!!.start
        press(KEYCODE_GUIDE)
        e.at(Page.Watching)
        press(KEYCODE_BACK)
        e.at(Page.Guide)
        assertEquals("back within a minute, where they were", row(3).key to where, channel().key to program()!!.start)
        assertEquals("nothing was tuned by that", session, e.state.session!!.id)
        press(KEYCODE_BACK)
        assertTrue("Back goes to now first", Hands.onMain { cursor.onNow } && tv.pages.top == Page.Guide)
        press(KEYCODE_BACK)
        e.at(Page.Watching)
        press(KEYCODE_BACK)
        e.at(Page.Guide)
        press(KEYCODE_DPAD_RIGHT)
        val next = row(3).key
        e.hold(KEYCODE_BACK)
        e.at(Page.Watching)

        // Somebody zapped meanwhile: the guide opens on what is on now.
        press(KEYCODE_DPAD_UP)
        e.plays("the next one", next)
        press(KEYCODE_BACK)
        e.at(Page.Guide)
        until("on the channel that is on") { channel().key == e.state.card!!.key }

        // One press is enough for whoever wants that.
        Hands.onMain { tv.settings.choose(All.Guide.ok, FirstOk.FULL) }
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        e.at(Page.Watching)
    }

    @Test
    fun theArrowsWalkChannelsProgramsAndDays() {
        e.begin()
        e.guide()
        val total = Hands.onMain { desk.grid.listings.total }
        press(KEYCODE_DPAD_UP)
        assertEquals("around at the top", total - 1, cursor.channel)
        until("the far end is there") { desk.grid.channel != null }
        Hands.picture("guide-03-last-rows")
        press(KEYCODE_DPAD_DOWN)
        assertEquals("and at the end", 0, cursor.channel)
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        e.hold(KEYCODE_DPAD_UP, 1500)
        assertEquals("a held key stops there", 0, cursor.channel)
        val rows = desk.grid.viewport.fullRows
        assertEquals(7, rows)
        press(KEYCODE_MEDIA_FAST_FORWARD)
        assertEquals("a page", rows, cursor.channel)
        press(KEYCODE_CHANNEL_DOWN)
        assertEquals(2 * rows, cursor.channel)
        press(KEYCODE_MEDIA_REWIND, KEYCODE_CHANNEL_UP)
        assertEquals(0, cursor.channel)

        // Through time by program, and up and down keep the hour.
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        val hour = Hands.onMain { cursor.moment }
        assertTrue(hour > now())
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)
        assertEquals(hour, Hands.onMain { cursor.moment })
        assertTrue("on what is on then", program()!!.let { it.start <= hour && hour < it.stop })
        e.hold(KEYCODE_DPAD_RIGHT)
        assertEquals("a day", hour + DAY, Hands.onMain { cursor.moment })
        Hands.sees("${e.room.words.day(hour + DAY, now())}, ") // tomorrow, and late in the evening the day after
        Hands.picture("guide-04-tomorrow")
        press(KEYCODE_BACK)
        assertTrue(Hands.onMain { cursor.onNow })

        // Around at the ends is a choice, and so is the way of Back.
        Hands.onMain { tv.settings.change { it.with(All.Guide.wrap, false).with(All.Guide.backToNow, false) } }
        Hands.onMain { desk.goToRow(0) }
        press(KEYCODE_DPAD_UP)
        assertEquals(0, cursor.channel)
    }

    @Test
    fun leftOpensTheGroupsAndThenTheMenu() {
        e.begin()
        // What an earlier class has made a favorite would stand in the first group, which is to be empty here.
        runBlocking { for (f in e.ok(e.phone.library()).favorites) e.phone.favorite(f.key, false) }
        // Before the guide opens: opened on a group that is emptied a moment later it has no rows to stand on.
        e.until("no favorites") { e.room.groups.firstOrNull { it.id == "fav" }?.count == 0 }
        e.guide()
        press(KEYCODE_DPAD_CENTER)
        e.plays("something")
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
        assertEquals("on the group somebody is in", desk.group.id, desk.groups[desk.roll.index].id)
        Hands.picture("guide-05-groups")
        // The grid behind it follows when the finger rests, and not before.
        val was = desk.group.id
        press(KEYCODE_DPAD_DOWN)
        until("another group") { desk.group.id != was }
        assertEquals(desk.groups[desk.roll.index].id, desk.group.id)
        press(KEYCODE_DPAD_DOWN)
        until("its rows") { desk.group.id == desk.groups[desk.roll.index].id && desk.grid.channel != null }
        val news = Hands.onMain { desk.groups.indexOfFirst { it.id == "news" } }
        while (desk.roll.index < news) press(KEYCODE_DPAD_DOWN)
        until("the news") { desk.group.id == "news" && desk.grid.channel != null }
        Hands.picture("guide-06-news")
        // On to the menu of the app, and back.
        press(KEYCODE_DPAD_LEFT)
        Hands.focusOn(GUIDE_NAME)
        Hands.picture("guide-07-menu")
        press(KEYCODE_DPAD_RIGHT)
        until("back in the groups") { desk.on == On.GROUPS }
        e.hold(KEYCODE_DPAD_LEFT)
        assertEquals("held, it goes to the first", 0, desk.roll.index)
        until("that one has nothing in it") { desk.group.id == "fav" && desk.empty != null }
        press(KEYCODE_DPAD_UP)
        assertEquals("around", desk.groups.lastIndex, desk.roll.index)
        press(KEYCODE_BACK)
        until("the grid of the one it was on last, however quick that was") { desk.on == On.GRID && desk.group.id == desk.groups.last().id }
        assertEquals("the picture never stopped", Phase.PLAYING, Hands.onMain { e.state.phase })
        assertEquals("and nobody left the page", Page.Guide, tv.pages.top)
        // In the menu another page is one press away.
        press(KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT)
        Hands.focusOn(GUIDE_NAME)
        press(KEYCODE_DPAD_UP, KEYCODE_DPAD_CENTER)
        e.at(Page.Home)
        press(KEYCODE_BACK)
        e.at(Page.Guide)
    }

    @Test
    fun whatIsToComeIsAskedAboutAndMarked() {
        e.begin()
        runBlocking {
            for (r in e.ok(e.phone.recordings())) e.phone.removeRecording(r.id)
            for (r in e.ok(e.phone.reminders())) e.phone.forgetReminder(r.key)
        }
        until("nothing is marked") { tv.keeping.all.isNullOrEmpty() && tv.keeping.told.isEmpty() }
        e.guide()
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        val c = channel()
        val p = program()!!
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Remind me")
        Hands.sees("Record series")
        Hands.picture("guide-08-coming")
        press(KEYCODE_DPAD_CENTER)
        until("a bell on it") { desk.marks.reminder(c.key, p.start) != null }
        Hands.sees("Reminder set")
        until("the house knows") { runBlocking { e.ok(e.phone.reminders()) }.any { it.channel == c.key && it.start == p.start } }
        Hands.picture("guide-09-reminder")
        // The same menu takes it back.
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn(Menus.CANCEL_REMINDER)
        press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Record")
        press(KEYCODE_DPAD_CENTER)
        until("it will be recorded", 30_000) { desk.marks.recording(c.key, p.start, p.stop, p.title) != null }
        Hands.sees("Will be recorded")
        Hands.picture("guide-10-both-marks")
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn(Menus.CANCEL_REMINDER)
        press(KEYCODE_DPAD_CENTER)
        until("no bell any more") { desk.marks.reminder(c.key, p.start) == null }
        // Canceled by mistake, it is back with the first press down, and the house never heard of it.
        Hands.sees("Reminder for ${p.title} canceled")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        until("the bell is back") { desk.marks.reminder(c.key, p.start) != null }
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn(Menus.CANCEL_REMINDER)
        press(KEYCODE_DPAD_CENTER)
        until("and canceled for good") { desk.marks.reminder(c.key, p.start) == null }
        // Held OK: the program, the channel, the group.
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Cancel recording")
        Hands.picture("guide-11-menu-of-three-parts")
        Hands.walkTo("Add to favorites")
        Hands.walkTo("Sort channels")
        Hands.walkTo("Show or hide groups")
        Hands.picture("guide-11-menu-further-down")
        press(KEYCODE_BACK)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Cancel recording")
        press(KEYCODE_DPAD_CENTER)
        until("off the list") { desk.marks.recording(c.key, p.start, p.stop, p.title) == null }
        Hands.sees("Canceling the recording of")
        // The first press down leads to Undo, and OK takes it.
        press(KEYCODE_DPAD_DOWN)
        until("on Undo") { desk.on == On.NOTICE }
        Hands.focusOn("Undo")
        Hands.picture("guide-12-undo")
        press(KEYCODE_DPAD_CENTER)
        until("it is recorded after all") { desk.marks.recording(c.key, p.start, p.stop, p.title) != null }
        assertEquals("nothing else happened", c.key to p.start, channel().key to program()!!.start)
        // And once more, for good.
        press(KEYCODE_MEDIA_RECORD)
        until("off again") { desk.marks.recording(c.key, p.start, p.stop, p.title) == null }
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        assertEquals("a second press goes on in the list", 1, cursor.channel)
        until("the house has taken it off", 30_000) { runBlocking { e.ok(e.phone.recordings()) }.none { it.channel == c.key && it.state == "scheduled" } }
        // All that is known of a program, with the info key.
        press(KEYCODE_INFO)
        Hands.sees("Record with custom times")
        Hands.picture("guide-13-about")
        press(KEYCODE_BACK)
        press(KEYCODE_MEDIA_RECORD)
        // The record key asks the same here as over the picture, and another time is the form of the page of recordings, filled in.
        Hands.sees("Record series")
        Hands.walkTo("Custom schedule")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Schedule a recording")
        Hands.sees("Duration")
        Hands.sees(channel().name)
        Hands.picture("guide-14-other-times")
        press(KEYCODE_BACK)
        until("nothing over it") { !tv.sheets.any }
    }

    @Test
    fun whatIsOverIsPlayedFromItsStart() {
        e.begin()
        e.guide()
        val total = Hands.onMain { desk.grid.listings.total }
        while (channel().catchupDays == 0 && cursor.channel < total - 1) press(KEYCODE_DPAD_DOWN)
        val c = channel()
        assertTrue("a channel that keeps its programs", c.catchupDays > 0)
        e.hold(KEYCODE_DPAD_LEFT)
        assertTrue("held, Left goes a day back", Hands.onMain { cursor.moment } < now() - 20 * HOUR)
        val from = Hands.onMain { cursor.moment }
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        press(KEYCODE_DPAD_LEFT)
        assertTrue("Left goes back by program here", Hands.onMain { cursor.moment } > from)
        val p = program()!!
        assertTrue("it is over", p.stop < now())
        Hands.sees("Yesterday")
        Hands.picture("guide-15-yesterday")
        press(KEYCODE_DPAD_CENTER)
        until("it plays from its start", 60_000) { e.state.phase == Phase.PLAYING && e.state.target?.start == p.start && e.state.session?.key == c.key }
        assertEquals(Page.Guide, tv.pages.top)
        press(KEYCODE_DPAD_CENTER)
        e.at(Page.Watching)
        press(KEYCODE_BACK)
        until("Back leads from the past to what is on now first", 60_000) { e.state.phase == Phase.PLAYING && e.state.place.live?.ends == 0L }
        press(KEYCODE_BACK)
        e.at(Page.Guide)

        // A channel that keeps nothing says so, and stays where it is.
        press(KEYCODE_BACK)
        until("at now") { cursor.onNow }
        while (channel().catchupDays > 0 && cursor.channel < total - 1) press(KEYCODE_DPAD_DOWN)
        e.hold(KEYCODE_DPAD_LEFT)
        Hands.sees("has no catch-up")
        assertTrue(Hands.onMain { cursor.onNow })

        // For whoever wants it, Left goes back from now by itself.
        Hands.onMain { tv.settings.choose(All.Guide.left, FromNow.PAST) }
        Hands.onMain { desk.goTo(c.key, null) }
        until("on it") { channel().key == c.key && cursor.onNow }
        press(KEYCODE_DPAD_LEFT)
        assertTrue(desk.on == On.GRID && program()!!.stop <= now())
    }

    @Test
    fun aNumberGoesToItsRow() {
        e.begin()
        e.guide()
        val far = Hands.onMain { desk.grid.listings.total } - 3
        Hands.onMain { desk.goToRow(far) }
        until("the far rows") { desk.grid.channel != null }
        val c = channel()
        Hands.onMain { desk.goToRow(0) }
        e.types("${c.number}")
        until("the number is typed") { Hands.stands("${c.number}") != null } // the app's own word, in no time: the number is taken soon
        Hands.shot("guide-16-number")
        until("on its row") { desk.grid.channel?.key == c.key }
        assertEquals("nothing was tuned", Phase.IDLE, Hands.onMain { e.state.phase })
    }

    @Test
    fun itLeavesByItselfWhileSomethingIsOn() {
        e.begin(Settings().with(All.Guide.idle, 30))
        e.guide()
        press(KEYCODE_DPAD_CENTER)
        e.plays("something")
        press(KEYCODE_DPAD_DOWN) // it may have taken a while until it played
        Thread.sleep(12_000)
        val at = System.currentTimeMillis()
        press(KEYCODE_DPAD_DOWN) // somebody is there
        until("the picture has the screen again", 45_000) { tv.pages.top == Page.Watching }
        assertTrue("half a minute after the last press", System.currentTimeMillis() - at > 29_000)
    }

    @Test
    fun aSortedGroupIsWalkedInThatOrderToo() {
        e.begin()
        e.guide()
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Sort channels")
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn(Order.NUMBER.label)
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.picture("guide-17-sort")
        press(KEYCODE_BACK, KEYCODE_BACK)
        assertEquals(Order.NAME, tv.settings.now[All.Channels.order, "mine"])
        until("by name") { desk.grid.listings.let { l -> l.total > 5 && (0..4).all { l.channel(it) != null } && (0..4).map { l.channel(it)!!.name.lowercase() }.let { it == it.sorted() } } }
        Hands.onMain { desk.goToRow(1) }
        val (b, next) = row(1) to row(2)
        press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_CENTER)
        e.plays("the second one", b.key)
        until("the arrows know the order") { e.hub.lineup.value?.beside(b.key, 1)?.key == next.key }
        press(KEYCODE_DPAD_UP)
        e.plays("Up is the row below it in that order", next.key)
    }

    /**
     * Each setting is seen where it shows. The picture in its window moves all the time, and would make any two screens differ: so only what is under it is compared, and two looks at the same guide
     * are held against each other first.
     */
    @Test
    fun everySettingOfTheGuideIsSeen() {
        e.begin()
        e.guide()
        press(KEYCODE_DPAD_CENTER)
        e.plays("something")

        fun points(b: Bitmap, from: Double, to: Double): IntArray {
            val soft = b.copy(Bitmap.Config.ARGB_8888, false)
            val left = (soft.width * from).toInt()
            val top = (soft.height * 0.42).toInt()
            val wide = (soft.width * to).toInt() - left
            return IntArray(wide * (soft.height - top)).also { soft.getPixels(it, 0, wide, left, top, wide, soft.height - top) }
        }
        fun apart(a: IntArray, b: IntArray) = a.indices.count { a[it] != b[it] }
        // The column of channels stands still; the programs beside it have the line of now, which moves.
        fun column(b: Bitmap) = points(b, 0.0, 0.26)
        fun programs(b: Bitmap) = points(b, 0.30, 1.0)
        fun lamp(b: Bitmap) = programs(b).count { p -> p shr 16 and 0xFF > 180 && p shr 8 and 0xFF < 110 && p and 0xFF < 110 }

        lateinit var plain: Bitmap
        fun with(name: String, how: (Settings) -> Settings): Bitmap {
            Hands.onMain { tv.settings.change { Settings() } }
            plain = Hands.picture("guide-20-out-of-the-box")
            apart(column(plain), column(Hands.shot("guide-20-again"))).let { assertTrue("the channels stand still, or nothing here proves anything: $it", it < 100) }
            Hands.onMain { tv.settings.change { how(Settings()) } }
            Thread.sleep(400)
            return Hands.picture("guide-21-$name")
        }
        fun channels(name: String, how: (Settings) -> Settings) = with(name, how).let { b -> apart(column(plain), column(b)).let { assertTrue("$name is seen beside the channels: $it", it > 200) } }
        fun grid(name: String, how: (Settings) -> Settings) = with(name, how).let { b -> apart(programs(plain), programs(b)).let { assertTrue("$name is seen among the programs: $it", it > 8_000) } }

        channels("five-rows") { it.with(All.Guide.rows, 5).with(All.Guide.twoLineTitles, true).with(All.Guide.twoLineNames, true).with(All.Guide.numbers, true) }
        assertEquals(5, desk.grid.viewport.fullRows)
        channels("nine-rows") { it.with(All.Guide.rows, 9).with(All.Guide.hours, 6) }
        assertEquals(9, desk.grid.viewport.fullRows)
        assertEquals(6 * HOUR, desk.grid.viewport.span)
        // Two lines of large words do not fit nine times over: there are fewer rows then, and each is whole.
        channels("nine-rows-of-two-large-lines") { it.with(All.Guide.rows, 9).with(All.Guide.twoLineTitles, true).with(All.Guide.twoLineNames, true).with(All.Look.text, tallylamp.core.settings.Size.LARGE) }
        assertTrue("${desk.grid.viewport.fullRows} rows", desk.grid.viewport.fullRows in 4..8)
        grid("two-hours") { it.with(All.Guide.hours, 2) }
        channels("no-names") { it.with(All.Guide.names, false) }
        channels("no-logos") { it.with(All.Guide.logos, false) }
        channels("no-window") { it.with(All.Guide.window, false) }
        channels("no-clock") { it.with(All.Guide.archive, false) }
        grid("passed-only") { it.with(All.Guide.passedOnly, true) }
        val unlined = with("no-line") { it.with(All.Guide.nowLine, false) }
        assertTrue("the line of now is there: ${lamp(plain)}, and then it is not: ${lamp(unlined)}", lamp(plain) > 1000 && lamp(unlined) < lamp(plain) / 3)
        channels("black-and-large") { it.with(All.Look.theme, tallylamp.core.settings.Theme.BLACK).with(All.Look.text, tallylamp.core.settings.Size.LARGE).with(All.Guide.numbers, true).with(All.ThisTv.sides, 3).with(All.ThisTv.ends, 3) }
        // What is over is faded or not, where there is something that is over and gone.
        Hands.onMain { tv.settings.change { Settings() } }
        e.hold(KEYCODE_DPAD_LEFT)
        val faded = Hands.picture("guide-22-yesterday")
        Hands.onMain { tv.settings.choose(All.Guide.dimPast, false) }
        val unfaded = Hands.picture("guide-22-yesterday-unfaded")
        apart(programs(faded), programs(unfaded)).let { assertTrue("nothing is faded: $it", it > 20_000) }
        assertNotEquals(0, desk.grid.listings.total)
        assertNull("and nothing is asked", e.state.question)
    }

    @Test
    fun withNoSmallPictureTheFirstOkGoesToTheWholeScreen() {
        e.begin(Settings().with(All.Guide.window, false))
        e.guide()
        press(KEYCODE_DPAD_CENTER)
        until("on the whole screen") { tv.pages.top == Page.Watching }
    }

    @Test
    fun recentChannelsAreAGroup() {
        e.begin(Settings().with(All.Banner.recentAfter, 5))
        e.guide()
        val (a, b) = row(1) to row(3)
        for (c in listOf(1 to a, 3 to b)) {
            Hands.onMain { desk.goToRow(c.first) }
            press(KEYCODE_DPAD_CENTER)
            e.plays(c.second.name, c.second.key)
            until("it counts", 40_000) { e.state.recents.any { it.key == c.second.key } }
        }
        press(KEYCODE_DPAD_LEFT)
        until("a group of them") { desk.groups.any { it.id == tallylamp.core.guide.RECENT } }
        while (desk.groups[desk.roll.index].id != tallylamp.core.guide.RECENT) press(KEYCODE_DPAD_UP)
        press(KEYCODE_DPAD_CENTER)
        until("its rows, newest first") { desk.group.id == "recent" && desk.grid.listings.channel(0)?.key == b.key && desk.grid.listings.channel(1)?.key == a.key }
        until("with what is on") { desk.grid.here.program != null }
        Hands.picture("guide-23-recent")
        // The arrows over the picture keep the list they had.
        assertEquals("mine", tv.known.list)
    }

    @Test
    fun anEmptyGroupSaysWhatToDo() {
        e.begin()
        runBlocking { for (f in e.ok(e.phone.library()).favorites) e.phone.favorite(f.key, false) }
        e.guide()
        until("no favorites") { desk.groups.firstOrNull { it.id == "fav" }?.count == 0 }
        Hands.onMain { desk.choose(desk.groups.first { it.id == "fav" }) }
        Hands.sees("Long press OK on a channel and choose Add to favorites")
        Hands.picture("guide-24-no-favorites")
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Show or hide groups")
        press(KEYCODE_BACK)
        until("with nothing in it the ring is in the groups already") { desk.on == On.GROUPS }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Edit multiple channels")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("There are no channels here to edit.")
        until("no mode over nothing, and the ring stays in the groups") { desk.editing == null && desk.on == On.GROUPS }
    }

    @Test
    fun whoeverSwitchesEveryGroupOffIsOfferedThemBack() {
        e.begin()
        e.guide()
        until("the groups") { desk.groups.isNotEmpty() }
        val every = Hands.onMain { e.room.every }
        Hands.onMain { tv.settings.choose(All.Channels.groupsOff, every.map { it.id }) }
        Hands.sees("All channel groups are hidden")
        Hands.focusOn("Show or hide groups")
        Hands.picture("guide-24-every-group-off")
        press(KEYCODE_DPAD_LEFT)
        until("Left opens the menu") { desk.on == On.MENU }
        press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Show or hide groups")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Visible groups on this TV")
        val lineup = every.first { it.id == "mine" } // one with channels, unlike Favorites of somebody who has none
        Hands.walkTo(lineup.name)
        press(KEYCODE_DPAD_CENTER)
        press(KEYCODE_BACK)
        until("the rows are back, with the ring on one") { desk.on == On.GRID && desk.grid.channel != null && desk.group.id == lineup.id }
        Hands.onMain { tv.settings.choose(All.Channels.groupsOff, every.map { it.id }) }
        Hands.focusOn("Show or hide groups")
        press(KEYCODE_BACK)
        until("Back leaves the guide") { tv.pages.top != Page.Guide }
    }

    @Test
    fun keysThatWereGivenSomethingElse() {
        e.begin(Settings().let { it.with(it.keys.with(Place.GUIDE, Key.BLUE, Press.SHORT, Action.GROUP_NEXT)!!.with(Place.GUIDE, Key.YELLOW, Press.SHORT, Action.GROUP_BEFORE)!!) })
        e.guide()
        val was = desk.group.id
        press(KEYCODE_PROG_BLUE)
        assertNotEquals("the next group", was, desk.group.id)
        press(KEYCODE_PROG_YELLOW)
        assertEquals("and back", was, desk.group.id)
    }

    /** Somebody else is watching: it is asked in the guide, and the guide stays. */
    @Test
    fun aLineThatIsInUseIsAskedAboutHere() {
        e.begin()
        e.guide()
        val (theirs, mine) = row(2) to row(4)
        runBlocking { assertTrue(e.phone.play(PlayRequest(Target(theirs.key), Caps(nativeHls = false, mse = true, hevc = false, hevc10 = false, av1 = false, ac3 = false, eac3 = false, hdr = false, maxHeight = 1080), "auto"), 45.seconds) is PlayAnswer.Playing) }
        Hands.onMain { desk.goToRow(4) }
        press(KEYCODE_DPAD_CENTER)
        until("the question") { tv.sheets.any && e.state.question != null }
        Hands.picture("guide-25-the-line-is-in-use")
        press(KEYCODE_BACK)
        until("taken back") { !tv.sheets.any && e.state.question == null }
        assertEquals(Page.Guide to mine.key, tv.pages.top to channel().key)
        runBlocking { (e.phone.line() as? Good)?.value?.let { e.phone.stopLine(it.holder) } }
    }
}
