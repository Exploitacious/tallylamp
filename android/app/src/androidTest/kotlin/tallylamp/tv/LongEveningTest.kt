package tallylamp.tv

import tallylamp.core.browse.Menus
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import android.view.KeyEvent.KEYCODE_MEDIA_NEXT
import android.view.KeyEvent.KEYCODE_MEDIA_PREVIOUS
import android.view.KeyEvent.KEYCODE_MEDIA_RECORD
import android.view.KeyEvent.KEYCODE_SLEEP
import android.view.KeyEvent.KEYCODE_WAKEUP
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.guide.HOUR
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.settings.Glass
import tallylamp.core.tune.Phase
import tallylamp.core.watch.Shows
import tallylamp.core.wire.Card
import tallylamp.core.wire.ReminderRequest
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.guide.On

/**
 * What a household does on one evening, from the first start to another person, by the keys of the remote alone: app/evening.sh -o shots tallylamp.tv.LongEveningTest. The pages have their own tests; here it
 * is about what lies between them. What was said on one is so on every other, a thing has the same menu wherever it is met, and Back always leads to where somebody came from.
 *
 * The parts go in the order of their names, and each goes on where the last one ended.
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class LongEveningTest {
    @get:Rule val fails = Hands.WhenItFails()
    private val tv = Evening.tv
    private val hub get() = Evening.hub
    private val state get() = Evening.state
    private val guide get() = checkNotNull(GuideDesk.now) { "no guide on the screen" }
    private val sam = "Sam"
    private fun press(vararg codes: Int) = Hands.press(*codes)
    private fun ok() = press(KEYCODE_DPAD_CENTER)
    private fun back() = press(KEYCODE_BACK)
    private fun menu() = Hands.hold(KEYCODE_DPAD_CENTER, ms = 750)
    private fun at(p: Page) = Hands.until("$p") { tv.pages.top == p }.also { Thread.sleep(350) }
    private fun now() = System.currentTimeMillis() / 1000

    /** The lines of the menu that is open, from its first one down; each is what a person reads while going through it. */
    private fun lines(most: Int = 40): List<String> = buildList {
        for (n in 0 until most) {
            val it = Hands.focused.trim()
            if (it.isEmpty() || it in this) break
            add(it)
            press(KEYCODE_DPAD_DOWN)
        }
    }

    private fun toGuide() {
        if (tv.pages.top != Page.Guide) Hands.onMain { tv.open(Page.Guide) }
        at(Page.Guide)
        Hands.until("rows") { guide.grid.channel != null && guide.on == On.GRID }
    }

    /** To what is on now on a channel, as somebody finds it who types its number. */
    private fun toChannel(c: Card) {
        Hands.onMain { guide.goTo(c.key, null) }
        Hands.until("on ${c.title}") { guide.grid.channel?.key == c.key }
        while (!Hands.onMain { guide.grid.cursor.onNow }) back()
    }

    @Test
    fun a_theFirstStart() {
        Evening.begins() // the code, the phone that lets it in, and the faces
        assertEquals(sam, hub.boot.value!!.profile!!.name)
        Hands.until("the app has somewhere to be") { !tv.pages.top.gate }
        Hands.shot("long-01-after-the-first-start")
    }

    @Test
    fun b_throughTheChannels() {
        Evening.begins()
        val (a, b, c) = Evening.channels
        Evening.begin(a)
        press(KEYCODE_DPAD_UP)
        Evening.plays("Up is the next one", b.key)
        press(KEYCODE_DPAD_UP)
        Evening.plays("and the next", c.key)
        press(KEYCODE_DPAD_RIGHT)
        Evening.plays("Right is the one that was picked before", a.key)
        Evening.alone()
        press(KEYCODE_DPAD_LEFT)
        Hands.until("the list, on what is on") { GuideDesk.now?.grid?.channel?.key == a.key }
        Hands.shot("long-02-list")
        press(KEYCODE_DPAD_DOWN)
        ok()
        Evening.plays("OK watches", b.key)
        Hands.until("and closes the list") { GuideDesk.now == null }
        // The star of the bar is the star of the list.
        Hands.until("somebody can press") { tv.watch.place(state) == tallylamp.core.keys.Place.WATCHING }
        press(android.view.KeyEvent.KEYCODE_BOOKMARK)
        Hands.sees("${b.title} to favorites.")
        press(KEYCODE_DPAD_LEFT)
        Hands.until("with its star") { GuideDesk.now?.grid?.channel?.let { it.key == b.key && it.favorite } == true }
        Hands.shot("long-03-a-star")
        back()
    }

    @Test
    fun c_theGuideAndWhatIsToCome() {
        Evening.begins()
        val (a, b) = Evening.channels
        Evening.watch(a)
        back()
        at(Page.Guide)
        toChannel(b)
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        val p = Hands.onMain { guide.grid.here.program!! }
        ok()
        Hands.focusOn("Remind me")
        ok()
        Hands.sees("before ${p.title}.")
        Hands.until("a bell") { guide.marks.reminder(b.key, p.start) != null }
        // The record key asks as it does over the picture, and with the same words.
        press(KEYCODE_MEDIA_RECORD)
        Hands.focusOn(p.title)
        Hands.sees("Record series")
        Hands.sees("Custom schedule")
        Hands.shot("long-04-what-to-record")
        ok()
        Hands.sees("${p.title} will be recorded")
        Hands.until("both marks") { guide.marks.recording(b.key, p.start, p.stop) != null }
        Hands.shot("long-05-both-marks")

        // The same program in the list of its channel, from Home, has the same menu as in the guide.
        menu()
        Hands.focusOn(Menus.CANCEL_REMINDER)
        val here = lines()
        Hands.shot("long-06-menu-in-the-guide")
        back()
        Hands.onMain { tv.open(Page.Search(p.title)) }
        Hands.until("the page about it is one press from anywhere") { tv.pages.top is Page.Search }
        Hands.onMain { tallylamp.tv.cards.Acts(tv, hub).menu(Card(b.key, "program", p.title, b.title, starts = p.start, ends = p.stop, logo = b.logo, plate = b.plate, hue = b.hue)) }
        Hands.focusOn(Menus.CANCEL_REMINDER)
        val there = lines()
        Hands.shot("long-07-menu-on-a-page")
        assertEquals("what can be done with a program is the same everywhere", here.takeWhile { "Remove from favorites" !in it && "Add to favorites" !in it }, there.takeWhile { "Remove from favorites" !in it && "Add to favorites" !in it } - "Show in guide")
        // And there is a way to where it stands.
        while ("Show in guide" !in Hands.focused) press(KEYCODE_DPAD_UP)
        ok()
        at(Page.Guide)
        Hands.until("on that program") { guide.grid.channel?.key == b.key && guide.grid.here.program?.start == p.start }
        // Taken back in one place, it is gone in all of them.
        menu()
        Hands.walkTo("Cancel recording")
        ok()
        Hands.sees("Canceling the recording of")
        assertTrue(Hands.onMain { guide.marks.recording(b.key, p.start, p.stop) == null })
        press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Undo")
        ok()
        Hands.until("recorded after all") { guide.marks.recording(b.key, p.start, p.stop) != null }
        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees(p.title)
        Hands.shot("long-08-recordings")
    }

    @Test
    fun d_recordingWhatIsOn() {
        Evening.begins()
        val a = Evening.channels[2]
        Evening.begin(a)
        press(KEYCODE_MEDIA_RECORD)
        Hands.sees("Next 2 hours")
        ok()
        Hands.until("it runs", 40_000) { tv.keeping.runningOn(a.key) != null }
        press(android.view.KeyEvent.KEYCODE_INFO)
        Hands.sees("Recording")
        Hands.shot("long-09-recording")
        back()
        press(KEYCODE_MEDIA_RECORD)
        Hands.focusOn("Keep recording")
        Hands.shot("long-10-stop")
        press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Stop and keep")
        ok()
        Hands.until("stopped", 40_000) { tv.keeping.runningOn(a.key) == null }
        Hands.until("the keys are the picture's") { !tv.sheets.any }
        // Whoever stops one by mistake presses the key again, and the rest of the program is recorded.
        press(KEYCODE_MEDIA_RECORD)
        Hands.sees("Next 2 hours")
        ok()
        Hands.until("it goes on", 40_000) { tv.keeping.runningOn(a.key) != null }
        Hands.onMain { tv.keeping.stop(tv.keeping.runningOn(a.key)!!) }
        Hands.until("and is stopped", 40_000) { tv.keeping.runningOn(a.key) == null }
    }

    @Test
    fun e_whatWasOnBefore() {
        Evening.begins()
        toGuide()
        val total = Hands.onMain { guide.grid.listings.total }
        while (Hands.onMain { guide.grid.channel!!.catchupDays } == 0 && guide.grid.cursor.channel < total - 1) press(KEYCODE_DPAD_DOWN)
        val c = Hands.onMain { guide.grid.channel!! }
        Hands.hold(KEYCODE_DPAD_LEFT)
        Hands.until("a day back") { guide.grid.cursor.moment < now() - 20 * HOUR }
        val p = Hands.onMain { guide.grid.here.program!! }
        menu()
        Hands.focusOn("Watch from beginning")
        Hands.shot("long-11-from-yesterday")
        press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Save as a recording")
        ok()
        Hands.sees("${p.title} ")
        Hands.eventually("the house fetches it from the archive") { runBlocking { (Evening.phone.recordings() as Good).value }.any { it.channel == c.key && it.start <= p.start && it.stop >= p.stop } }
        Hands.shot("long-11-kept")
        menu()
        Hands.focusOn("Watch from beginning")
        ok()
        at(Page.Watching)
        Hands.until("it plays from its start", 60_000) { state.phase == Phase.PLAYING && state.session?.key == c.key && state.target?.start == p.start }
        Hands.shot("long-12-yesterday-plays")
        Evening.alone()
        press(KEYCODE_DPAD_RIGHT)
        Hands.until("its arrows skip") { tv.watch.over.shows == Shows.BAR }
        Evening.alone()
        back()
        Hands.until("Back goes to what is on now", 60_000) { state.place.live?.ends == 0L && state.phase == Phase.PLAYING }
        back()
        at(Page.Guide)
        Hands.until("on that channel") { guide.grid.channel?.key == c.key }
    }

    /** A movie with subtitles in its file, whatever its label says: once it has come in the house has looked. */
    private fun film(): Card = runBlocking {
        (Evening.phone.browse("films", mapOf("sort" to "title")) as Good).value.cards.filter { "4K" !in it.badges }.take(16).first { f ->
            for (i in 0 until 75) if ((Evening.phone.bringIn(f.key) as? Good)?.value?.complete != false) break else Thread.sleep(400)
            (Evening.phone.title(f.key) as? Good)?.value?.copies?.firstOrNull { it.best }?.facts?.text?.isNotEmpty() == true
        }
    }

    @Test
    fun f_aFilmWithSubtitlesAndItsPlace() {
        Evening.begins()
        // It has to come in, and for that nothing else may have the line.
        Hands.onMain { hub.tuner.stop() }
        runBlocking { (Evening.phone.recordings() as Good).value.filter { it.state == "recording" }.forEach { Evening.phone.stopRecording(it.id) } }
        val film = film()
        Evening.watch(Evening.channels[0])
        Hands.onMain { tv.open(Page.Movies) }
        at(Page.Movies)
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.focusOn("Play")
        Hands.shot("long-13-film")
        ok()
        Evening.plays("the film", film.key)
        Evening.alone()
        ok()
        Hands.focusOn("Pause")
        while ("Subtitles" !in Hands.focused) press(KEYCODE_DPAD_RIGHT)
        ok()
        Hands.focusOn("Off")
        press(KEYCODE_DPAD_DOWN)
        Hands.shot("long-13-its-subtitles")
        ok()
        Hands.until("subtitles") { tallylamp.tv.watch.wordsOf(tv.player.state.value).any { it.chosen } }
        back()
        Hands.until("the bar again") { !tv.sheets.any }
        Evening.alone()
        val there = Hands.onMain { state.place.duration } / 3
        Hands.onMain { hub.tuner.seek(there) }
        Hands.until("further on", 60_000) { state.phase == Phase.PLAYING && state.place.at > there + 2 }
        Thread.sleep(6500)
        Hands.shot("long-14-subtitles")
        assertEquals("a film leads back to its page", Running.TITLE, tv.running)
        back()
        at(Page.Title(film.key))
        Hands.onMain { hub.tuner.stop() }
        // The place it was left at is on its page, and on Home, without anybody asking again.
        Hands.sees("Resume", 30_000)
        Hands.shot("long-15-its-place")
        back()
        at(Page.Movies)
        Hands.onMain { tv.open(Page.Home) }
        Hands.sees(film.title, 30_000)
        Hands.shot("long-16-home")
    }

    @Test
    fun g_theNextEpisode() {
        Evening.begins()
        val (first, second) = runBlocking {
            for (show in (Evening.phone.browse("shows") as Good).value.cards.take(12)) {
                var page = (Evening.phone.title(show.key) as Good).value
                for (i in 0 until 40) if (page.seasons.isEmpty()) delay(150).also { page = (Evening.phone.title(show.key) as Good).value }
                val all = page.seasons.firstOrNull { it.number == 1 }?.episodes.orEmpty()
                if (all.size > 2 && all[1].number == all[0].number + 1) return@runBlocking all[0].key to all[1].key
            }
            error("no show here has two episodes")
        }
        Hands.onMain { tv.open(Page.Title(first.substringBefore('/'))) }
        Hands.until("its page") { tv.pages.top == Page.Title(first.substringBefore('/')) }
        Hands.onMain { tv.watch(tallylamp.core.wire.Target(first, at = 0.0)) }
        Evening.plays("the first episode", first)
        Evening.alone()
        press(KEYCODE_MEDIA_NEXT)
        Evening.plays("Next is the next episode", second)
        press(KEYCODE_MEDIA_PREVIOUS)
        Evening.plays("and Previous the one before", first)
        Evening.alone()
        ok()
        Hands.focusOn("Pause")
        while (!Hands.focused.trim().startsWith("Next")) press(KEYCODE_DPAD_RIGHT)
        Hands.shot("long-17-next")
        ok()
        Evening.plays("the button does the same", second)
        // Up and Down skip too, for whoever wants that.
        Hands.onMain { tv.settings.choose(All.Remote.upDown, true) }
        Evening.alone()
        val from = Hands.onMain { state.place.at }
        press(KEYCODE_DPAD_UP)
        Hands.until("Up skips ahead") { state.place.at > from + 15 }
        Hands.onMain { tv.settings.choose(All.Remote.upDown, false) }
        Evening.alone()
        back()
        at(Page.Title(first.substringBefore('/')))
        Hands.shot("long-18-show")
    }

    @Test
    fun h_searching() {
        Evening.begins()
        val a = Evening.channels[1]
        Hands.onMain { tv.open(Page.Search(a.title)) }
        Hands.sees(a.title)
        Thread.sleep(1500)
        Hands.shot("long-19-search")
        Hands.onMain { tallylamp.tv.cards.Acts(tv, hub).menu(a.copy(on = hub.lineup.value!![a.key]!!.on)) }
        Hands.focusOn("Watch")
        val there = lines()
        assertTrue("a channel can be kept, put in lists and started with from a search too: $there", listOf("favorites", "Record", Menus.SCHEDULE, "Add to list", "Channel feeds", "Set as startup channel", "Hide channel").all { l -> there.any { l in it } })
        while (Menus.SCHEDULE !in Hands.focused) press(KEYCODE_DPAD_UP)
        ok()
        Hands.until("what is on has the ring") { "On now," in Hands.focused }
        Hands.shot("long-20-all-its-programs")
        press(KEYCODE_DPAD_DOWN)
        ok()
        Hands.until("what is to come begins with the reminder") { "emind me" in Hands.focused } // set already, when it is the one of an hour ago
        press(KEYCODE_BACK, KEYCODE_BACK)
        Hands.until("back in the search") { !tv.sheets.any && tv.pages.top is Page.Search }
    }

    @Test
    fun i_whatIsChosenIsSeenAtOnce() {
        Evening.begins()
        Evening.watch(Evening.channels[0])
        Hands.onMain { tv.open(Page.Settings(tallylamp.core.settings.Group.LOOK.name)) }
        Hands.focusOn(tallylamp.core.settings.Group.LOOK.label)
        val was = Hands.shot("long-21-settings")
        press(KEYCODE_DPAD_RIGHT)
        while (All.Look.glass.label !in Hands.focused) press(KEYCODE_DPAD_DOWN)
        ok()
        while (Glass.entries.last().label !in Hands.focused) press(KEYCODE_DPAD_DOWN)
        ok()
        Hands.until("chosen") { tv.settings.now[All.Look.glass] == Glass.entries.last() }
        val b = Hands.shot("long-22-another-glass")
        fun page(b: android.graphics.Bitmap) = b.copy(android.graphics.Bitmap.Config.ARGB_8888, false).getPixel(b.width * 3 / 100, b.height * 97 / 100)
        assertFalse("the page has it", page(b) == page(was))
        press(KEYCODE_BACK, KEYCODE_BACK)
        // The buttons of the bar, in an order of somebody's own.
        Hands.onMain { tv.open(Page.Settings(tallylamp.core.settings.Group.BANNER.name)) }
        Hands.focusOn(tallylamp.core.settings.Group.BANNER.label)
        press(KEYCODE_DPAD_RIGHT)
        while (tallylamp.tv.settings.BUTTONS_NAME !in Hands.focused) press(KEYCODE_DPAD_DOWN)
        ok()
        Hands.sees("Press OK to show or hide one")
        val first = Hands.focused.trim()
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.shot("long-23-buttons")
        Hands.until("it moved: $first") { tv.settings.now[All.Banner.buttons].getOrNull(1)?.let { id -> tallylamp.core.settings.MenuButton.entries.first { it.id == id }.label in first } == true }
        Hands.onMain { tv.settings.change { tallylamp.core.settings.Settings() } }
        // Numbers in the guide, by a switch.
        Hands.onMain { tv.settings.choose(All.Guide.numbers, true) }
        toGuide()
        Hands.shot("long-24-numbers")
        Hands.onMain { tv.settings.choose(All.Guide.numbers, false) }
    }

    @Test
    fun j_aReminderComesWhileSomebodyIsInTheGuide() {
        Evening.begins()
        val (a, b) = Evening.channels
        Evening.watch(a)
        toGuide()
        val start = now() + 6
        runBlocking { Evening.phoneIs(sam); check(Evening.phone.remind("${b.key}@$start", ReminderRequest(b.key, start, "The Harbor Game", 0)) is Good) }
        Hands.until("the card", 40_000) { tv.reminders.card != null }
        Hands.sees("Press OK to answer")
        Hands.shot("long-25-a-reminder-in-the-guide")
        val row = guide.grid.cursor.channel
        Thread.sleep(900)
        press(KEYCODE_DPAD_DOWN)
        assertEquals("the arrows are the guide's", row + 1 to false, guide.grid.cursor.channel to tv.corner.entered)
        ok()
        Hands.focusOn("Watch")
        assertEquals("and OK went to the card, not to the channel", a.key, state.session?.key)
        ok()
        Evening.plays("what somebody was reminded of", b.key)
        at(Page.Watching)
    }

    @Test
    fun k_sleepAndWake() {
        Evening.begins()
        val a = Evening.channels[0]
        Evening.watch(a)
        press(KEYCODE_DPAD_CENTER)
        Hands.shell("input keyevent $KEYCODE_SLEEP")
        Hands.until("the line is free") { runBlocking { (Evening.phone.line() as? Good)?.value?.state } != "busy" }
        Thread.sleep(3000)
        Hands.shell("input keyevent $KEYCODE_WAKEUP")
        Hands.until("in front") { tv.isShown }
        Hands.until("on again, without a press", 60_000) { state.phase == Phase.PLAYING && state.session?.key == a.key }
        Hands.shot("long-26-awake")
    }

    @Test
    fun l_somebodyElse() {
        Evening.begins()
        val mine = Hands.onMain { tv.keeping.told.size }
        assertTrue("Sam is reminded of something", mine > 0)
        Hands.onMain { tv.open(Page.People) }
        Hands.sees("Who's watching?")
        Hands.shot("long-27-faces")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Ada", most = 4)
        ok()
        Hands.sees("PIN")
        press(*"1357".map { android.view.KeyEvent.KEYCODE_0 + (it - '0') }.toIntArray())
        Hands.focusOn("Done")
        ok()
        Hands.until("Ada is here") { hub.boot.value?.profile?.name == "Ada" }
        Hands.until("with nothing of Sam's") { tv.keeping.told.isEmpty() }
        Hands.until("somewhere to be") { !tv.pages.top.gate }
        Thread.sleep(1500)
        Hands.shot("long-28-ada")
        Hands.onMain { tv.open(Page.People) }
        Hands.sees("Who's watching?")
        Hands.walk(KEYCODE_DPAD_LEFT, sam, most = 4)
        ok()
        Hands.until("and Sam again") { hub.boot.value?.profile?.name == sam }
        Hands.until("with what Sam wanted to be told") { tv.keeping.told.size == mine }
    }

    /** Switches of the settings page whose effect is on pages of others: each is turned and looked at. */
    @Test
    fun m_whatOtherPagesRead() {
        Evening.begins()
        val (a, b, c) = Evening.channels
        Hands.onMain { tv.settings.change { it.with(All.Banner.recents, 3).with(All.Banner.recentAfter, 5) } }
        for (x in listOf(a, b, c, Evening.channels[3], Evening.channels[4])) {
            Evening.watch(x)
            Hands.until("${x.title} counts") { state.recents.any { it.key == x.key } }
        }
        Evening.alone()
        ok()
        assertEquals("three of them", 3, Hands.onMain { tv.watch.recents(state).count { it is tallylamp.tv.watch.RecentTile.Of } })
        Hands.shot("long-30-three-recents")
        Evening.alone()
        toGuide()
        for (o in tallylamp.core.settings.Order.entries) {
            Hands.onMain { tv.settings.choose(All.Channels.order, o) }
            Hands.until("rows, ${o.label}") { guide.grid.listings.total > 20 && guide.grid.listings.channel(0) != null && guide.grid.listings.channel(5) != null }
        }
        Hands.onMain { tv.settings.change { it.with(All.Titles.rows, 2).with(All.Titles.ratings, false).with(All.Titles.marks, false) } }
        Hands.onMain { tv.open(Page.Movies) }
        at(Page.Movies)
        Thread.sleep(1500)
        Hands.shot("long-31-two-rows-of-posters")
        Hands.onMain { tv.settings.change { tallylamp.core.settings.Settings().with(All.Look.text, tallylamp.core.settings.Size.LARGE).with(All.Look.over, tallylamp.core.settings.SeeThrough.MOST).with(All.Look.still, true) } }
        for ((n, p) in listOf(Page.Home, Page.Movies, Page.Guide, Page.Recordings, Page.MyList).withIndex()) {
            Hands.onMain { tv.open(p) }
            Thread.sleep(1500)
            Hands.shot("long-32-large-words-$n")
        }
        Evening.watch(a)
        press(KEYCODE_DPAD_LEFT)
        Thread.sleep(500)
        Hands.shot("long-33-see-through")
        back()
        Hands.onMain { tv.settings.change { tallylamp.core.settings.Settings() } }
    }

    @Test
    fun n_aChild() {
        Evening.begins()
        val pip = runBlocking {
            Evening.phoneIs("Ada", "1357")
            // Where a child watches, every grown-up has a PIN.
            val all = (Evening.phone.boot() as Good).value.profiles
            all.first { it.name == sam }.let { s -> check(Evening.phone.savePerson(s.id, tallylamp.core.wire.ProfileRequest(sam, "adult", s.color, pin = "2468")) is Good) }
            all.firstOrNull { it.name == "Pip" } ?: (Evening.phone.addPerson(tallylamp.core.wire.ProfileRequest(name = "Pip", kind = "kid", color = "kids")) as Good).value
        }
        Hands.until("the house has said it") { hub.boot.value!!.profiles.any { it.id == pip.id } }
        Hands.onMain { tv.open(Page.People) }
        Hands.sees("Pip")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Pip", most = 4)
        Hands.shot("long-34-three-faces")
        ok()
        Hands.until("Pip is here") { hub.boot.value?.profile?.name == "Pip" && !tv.pages.top.gate }
        toGuide()
        Thread.sleep(1500)
        Hands.shot("long-35-the-guide-of-a-child")
        menu()
        val all = lines()
        assertTrue("a child records nothing: $all", all.none { "ecord" in it })
        assertTrue("and leaves the guides of the house alone: $all", all.none { "Program guide source" in it || "Program guides" in it })
        Hands.shot("long-36-menu-of-a-child")
        back()
        press(KEYCODE_MEDIA_RECORD)
        Hands.sees("Only adults can record.")
        Hands.onMain { tv.open(Page.Settings()) }
        Hands.focusOn(tallylamp.core.settings.Group.AUDIO.label) // what goes with a child, and not how this TV works for everybody
        for (of in listOf(tallylamp.core.settings.Group.HOUSE, tallylamp.core.settings.Group.THIS_TV, tallylamp.core.settings.Group.CHANNELS)) assertFalse("nor is there a ${of.label} to settle", of.label in Hands.words.split(" | "))
        assertEquals("the guide is in the menu at the side and nowhere else", 1, Hands.words.split(" | ").count { it == tallylamp.core.settings.Group.GUIDE.label })
        Hands.shot("long-37-settings-of-a-child")
        Hands.onMain { tv.open(Page.People) }
        Hands.sees("Who's watching?")
        Hands.walk(KEYCODE_DPAD_LEFT, sam, most = 4)
        ok()
        Hands.sees("Enter Sam's PIN")
        press(*"2468".map { android.view.KeyEvent.KEYCODE_0 + (it - '0') }.toIntArray())
        Hands.focusOn("Done")
        ok()
        Hands.until("Sam again") { hub.boot.value?.profile?.name == sam }
    }
}
