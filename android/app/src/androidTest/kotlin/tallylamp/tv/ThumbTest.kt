package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import kotlin.time.Duration.Companion.seconds
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Beat
import tallylamp.core.wire.Caps
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Target
import tallylamp.core.browse.Menus
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.watch.Shows
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.guide.On

/** Found by thumb on 2026-12-27: what somebody trips over who presses a key they know from elsewhere. app/evening.sh -o shots tallylamp.tv.ThumbTest */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class ThumbTest {
    @get:Rule val fails = Hands.WhenItFails()
    private val tv = Evening.tv
    private val state get() = Evening.state
    private fun press(vararg k: Int) = Hands.press(*k)
    private fun full() {
        Evening.begins()
        Evening.begin(Evening.channels[0])
        Hands.onMain { tv.open(Page.Watching) }
        Evening.alone()
        Thread.sleep(600)
    }

    /** Stop, then Play, then Up: a bar that nobody sees must not take the arrows. */
    @Test fun a_nothingIsOnAndTheKeysStillWork() {
        full()
        press(KEYCODE_MEDIA_STOP)
        Hands.sees("Nothing playing")
        press(KEYCODE_MEDIA_PLAY_PAUSE)
        Thread.sleep(700)
        Hands.shot("thumb-a-play-after-stop")
        val hidden = Hands.onMain { state.card == null && tv.watch.over.shows != Shows.NOTHING }
        assertFalse("a bar is open that nobody sees", hidden)
        Evening.plays("Play goes on with the channel that was on", Evening.channels[0].key)
        // And none of the keys for what is on opens anything where nothing is.
        press(KEYCODE_MEDIA_STOP)
        Hands.sees("Nothing playing")
        press(KEYCODE_INFO, KEYCODE_MEDIA_REWIND, KEYCODE_MEDIA_FAST_FORWARD)
        Hands.onMain { assertTrue("${tv.watch.over}", tv.watch.over.shows == Shows.NOTHING) }
        Hands.shot("thumb-a-nothing-is-on")
        press(KEYCODE_DPAD_UP)
        Thread.sleep(1500)
        Hands.shot("thumb-a-up-after-that")
        assertTrue("Up goes to a channel: ${state.phase}", state.phase == Phase.PLAYING || state.phase == Phase.TUNING)
    }

    /** Turned off, the button is off, and pressing what it says does what it says. */
    @Test fun b_privateIsOffWhenItIsOff() {
        full()
        Evening.button("private")
        Hands.sees("Watching privately")
        Thread.sleep(400)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Private watching is off") // also where what plays stays private
        Thread.sleep(600)
        Hands.shot("thumb-b-turned-off")
        val says = Hands.focused.trim()
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(1200)
        Hands.shot("thumb-b-pressed-again")
        val on = Hands.onMain { Evening.hub.isPrivate }
        Hands.onMain { if (Evening.hub.isPrivate) Evening.hub.togglePrivate() }
        assertFalse("the button says \"$says\", and pressing it begins to watch privately", says.startsWith("Stop") && on)
    }

    /** One arrow to the side takes nothing away for good without a way back. */
    @Test fun c_oneArrowDoesNotEmptyTheFavorites() {
        full()
        val some = Evening.channels.take(3)
        runBlocking { some.forEach { Evening.phone.favorite(it.key, true) } }
        Hands.until("three favorites") { Evening.hub.isFavorite(some[0]) && Evening.hub.isFavorite(some[2]) }
        Hands.onMain { Evening.hub.zapThrough("mine") }
        Hands.until("my channels") { Evening.hub.lineup.value?.scope == "mine" }
        press(KEYCODE_BACK)
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID && GuideDesk.now?.grid?.channel != null }
        Thread.sleep(900)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Edit favorites")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Press Back when done")
        Thread.sleep(500)
        press(KEYCODE_DPAD_LEFT)
        Thread.sleep(1200)
        Hands.shot("thumb-c-one-press-left")
        val asked = "Undo" in Hands.words || Hands.onMain { tv.sheets.any }
        press(KEYCODE_BACK)
        Thread.sleep(1500)
        Hands.shot("thumb-c-after-back")
        val left = runBlocking { (Evening.phone.library() as Good).value.favorites.size }
        assertTrue("of 3 favorites $left are left after one press of Left, and nobody asked or offered a way back", asked || left == 3)
    }

    /** "This would be on now" is known for later, too, where a channel has no archive. */
    @Test fun d_laterIsKnownWithoutAnArchive() {
        full()
        val c = runBlocking { (Evening.phone.guide("mine", limit = 60) as Good).value.channels }.first { it.catchup == 0 && it.name == "Foundry" }
        press(KEYCODE_BACK)
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID }
        Hands.onMain { GuideDesk.now!!.goTo(c.key, null) }
        Hands.until("on ${c.name}") { GuideDesk.now?.grid?.channel?.key == c.key }
        Thread.sleep(700)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo(Menus.EDIT_CHANNEL)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees(Menus.FOR_HOUSEHOLD)
        Hands.walkTo(Menus.SHIFT_TIMES)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("now with this change")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Thread.sleep(2500)
        Hands.shot("thumb-d-later")
        val nothing = "No program information" in Hands.words
        press(KEYCODE_BACK)
        assertFalse("an hour and a half later ${c.name} has nothing, although the grid shows what was on then", nothing)
    }

    /** From the third episode Back leads to the third one. */
    @Test fun e_backLeadsToTheEpisodeThatWasOn() {
        full()
        val show = runBlocking { (Evening.phone.browse("shows") as Good).value.cards.first { it.title.startsWith("Masquerade") } }
        Hands.onMain { tv.open(Page.Title(show.key)) }
        Hands.focusOn("Play", 15_000)
        press(KEYCODE_DPAD_DOWN); Thread.sleep(500); press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("S1 E1")
        press(KEYCODE_DPAD_CENTER)
        Evening.plays("the first", "${show.key}/1/1")
        press(KEYCODE_MEDIA_NEXT)
        Evening.plays("the second", "${show.key}/1/2")
        press(KEYCODE_MEDIA_NEXT)
        Evening.plays("the third", "${show.key}/1/3")
        Hands.shot("thumb-e-which-episode-is-this")
        val says = Hands.words
        Evening.alone()
        press(KEYCODE_BACK)
        Hands.until("the page of the show") { tv.pages.top == Page.Title(show.key) }
        Thread.sleep(1200)
        Hands.shot("thumb-e-back-from-the-third")
        val at = Hands.focused.trim()
        assertTrue("the banner says which episode it is: $says", "E3" in says)
        assertTrue("the ring is on \"$at\", and the third one was on", "E3" in at || at.startsWith("Resume"))
    }

    /** What is over is not resumed. */
    @Test fun f_whatIsOverIsNotResumed() {
        full()
        val film = runBlocking { (Evening.phone.browse("films", mapOf("sort" to "title")) as Good).value.cards.first { "4K" !in it.badges && it.progress == null } }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.focusOn("Play", 15_000)
        press(KEYCODE_DPAD_CENTER)
        Evening.plays("the film", film.key)
        Hands.onMain { Evening.hub.tuner.seek(state.place.duration - 4) }
        Hands.until("it is over", 60_000) { state.phase == Phase.ENDED }
        Hands.sees("Watch again")
        press(KEYCODE_BACK)
        Hands.until("its page") { tv.pages.top == Page.Title(film.key) }
        Thread.sleep(900)
        Hands.shot("thumb-f-its-page-after-the-end")
        val first = Hands.focused.trim()
        assertFalse("a film that is over offers \"$first\"", first.startsWith("Resume"))
    }

    /** What had the ring goes away: it does not jump to the letters at the other side. */
    @Test fun g_theRingStaysInTheAnswers() {
        full()
        Hands.onMain { tv.open(Page.Search("news")) }
        Hands.sees("Show all results")
        for (i in 0 until 8) if ("Show all results" in Hands.focused) break else { press(KEYCODE_DPAD_DOWN); Thread.sleep(150) }
        Hands.focusOn("Show all results")
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(2500)
        Hands.shot("thumb-g-everything")
        val at = Hands.focused.trim()
        assertTrue("the ring has gone to the letter \"$at\"", at.split(Regex("\\s+")).any { it.length > 1 })
    }

    /** The menu changes all of them at once, and Undo brings back which they were and their order. */
    @Test fun h_noneIsTakenBackWithItsOrder() {
        full()
        val some = Evening.channels.take(3).map { it.key }
        fun now() = runBlocking { (Evening.phone.library() as Good).value.favorites.map { it.key } }
        runBlocking {
            now().filter { it !in some }.forEach { Evening.phone.favorite(it, false) }
            some.forEach { Evening.phone.favorite(it, true) }
            assertTrue(Evening.phone.orderFavorites(some.reversed()) is Good)
        }
        Hands.until("three favorites") { some.all { k -> Evening.hub.lineup.value?.get(k)?.let(Evening.hub::isFavorite) == true } }
        Hands.onMain { Evening.hub.zapThrough("mine") }
        Hands.until("my channels") { Evening.hub.lineup.value?.scope == "mine" }
        press(KEYCODE_BACK)
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID && GuideDesk.now?.grid?.channel != null }
        Hands.onMain { GuideDesk.now!!.tickFavorites() }
        Hands.sees("Press Back when done")
        Thread.sleep(500)
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT)
        Hands.onMain { assertEquals("the arrows are arrows", 3, GuideDesk.now!!.editing!!.let { (it as tallylamp.tv.guide.Ticks).count }) }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Clear selection")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Nothing is selected")
        Hands.shot("thumb-h-none")
        Hands.eventually("the house has none") { now().isEmpty() }
        press(KEYCODE_DPAD_DOWN) // the first Down after it goes to Undo
        Thread.sleep(300)
        press(KEYCODE_DPAD_CENTER)
        Hands.eventually("they are back, in their order: ${now()}", 15_000) { now() == some.reversed() }
        press(KEYCODE_BACK)
        runBlocking { some.forEach { Evening.phone.favorite(it, false) } }
    }

    /** The ring is on the newest line when the page is opened, whatever was watched since. */
    @Test fun i_theHistoryBeginsWhereItCanBeSeen() {
        full()
        val films = runBlocking { (Evening.phone.browse("films", mapOf("sort" to "title"), limit = 40) as Good).value.cards.filter { "4K" !in it.badges } }
        fun watched(n: Int) = runBlocking { // on a phone, which is quicker than an evening: from the middle, for a few seconds each
            Hands.onMain { Evening.hub.tuner.stop() }
            for (c in films.drop(n).take(9)) {
                val s = (Evening.phone.play(PlayRequest(Target(c.key, at = 40.0), Caps(nativeHls = false, mse = true, hevc = false, hevc10 = false, av1 = false, ac3 = false, eac3 = false, hdr = false, maxHeight = 1080, channels = 2), "original"), 45.seconds) as PlayAnswer.Playing).session
                Thread.sleep(300)
                for (b in 1..7) Evening.phone.beat(s.id, Beat(b, 40.0 + 5 * b, "playing", 5.0, 10.0, 0, key = s.key)) // half a minute counts
                Evening.phone.end(s.id, Beat(8, 75.0, "paused", 0.0, 10.0, 0, key = s.key))
            }
        }
        watched(0)
        Hands.onMain { tv.open(Page.History()) }
        Hands.until("the page") { Evening.hub.catalogue.history().asked }
        Thread.sleep(1500)
        val count = Hands.onMain { Evening.hub.catalogue.history().items.size }
        press(KEYCODE_BACK)
        watched(9)
        Hands.onMain { tv.open(Page.History()) }
        Thread.sleep(2500)
        Hands.shot("thumb-i-history")
        val (first, items) = Hands.onMain { Evening.hub.catalogue.history().items.let { (it.firstOrNull()?.id) to it.size } }
        assertTrue("more than a page was watched meanwhile: $count, $items", items >= count + 9)
        val ring = Hands.ringOn
        val top = Hands.onMain { Evening.hub.catalogue.history().items.firstOrNull()?.let { it.then.ifEmpty { it.card.title } } }
        assertTrue("$first: the ring is on \"$ring\", and the first line is \"$top\"", top!! in ring)
        press(KEYCODE_DPAD_DOWN)
        Thread.sleep(400)
        val second = Hands.onMain { Evening.hub.catalogue.history().items[1].let { it.then.ifEmpty { it.card.title } } }
        assertTrue("and Down leads to the second, \"$second\", not to \"${Hands.ringOn}\"", second in Hands.ringOn)
    }

    /** Up from the first line leads to the last, and to the side from part to part. */
    @Test fun j_aLongMenuHasShortWays() {
        full()
        press(KEYCODE_BACK)
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID && GuideDesk.now?.grid?.channel != null }
        Thread.sleep(900)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("the menu") { tv.sheets.any }
        Thread.sleep(700)
        val first = Hands.focused.trim()
        assertFalse("the first line is what OK does itself, and not the star", "favorites" in first)
        Hands.walkTo("Add to favorites", most = 3)
        Hands.shot("thumb-j-star")
        Hands.walk(KEYCODE_DPAD_UP, first)
        press(KEYCODE_DPAD_UP)
        Thread.sleep(400)
        Hands.shot("thumb-j-last")
        val last = Hands.focused.trim()
        assertTrue("Up from \"$first\" leads to the last line, and not to \"$last\"", "Program guides" in last || "Edit multiple channels" in last)
        press(KEYCODE_DPAD_DOWN)
        Hands.focusOn(first)
        press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn(Menus.SCHEDULE)
        press(KEYCODE_DPAD_RIGHT)
        Thread.sleep(300)
        val group = Hands.focused.trim()
        assertTrue("the part of the group: \"$group\"", "group" in group || "Sort" in group)
        press(KEYCODE_DPAD_LEFT)
        Hands.focusOn(Menus.SCHEDULE)
        press(KEYCODE_DPAD_LEFT)
        Hands.focusOn(first)
        press(KEYCODE_BACK)
    }

    /** Nothing in the menus is cut off where its meaning is, also with large letters. */
    @Test fun k_noLineOfAMenuIsCut() {
        full()
        Hands.onMain { tv.settings.choose(tallylamp.core.settings.All.Look.text, tallylamp.core.settings.Size.LARGE) }
        val cut = LinkedHashSet<String>()
        press(KEYCODE_BACK)
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID && GuideDesk.now?.grid?.channel != null }
        Thread.sleep(900)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Thread.sleep(900)
        cut += Hands.cut
        Hands.shot("thumb-k-menu")
        Hands.walkTo(Menus.EDIT_CHANNEL)
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(700)
        cut += Hands.cut
        press(KEYCODE_BACK, KEYCODE_BACK)
        Hands.onMain { tv.open(Page.Settings()) }
        Thread.sleep(1500)
        Hands.shot("thumb-k-settings")
        cut += Hands.cut
        Hands.onMain { tv.open(Page.Recordings) }
        Thread.sleep(1500)
        Hands.shot("thumb-k-recordings")
        cut += Hands.cut
        Hands.onMain { tv.settings.choose(tallylamp.core.settings.All.Look.text, tallylamp.core.settings.All.Look.text.default) }
        val names = Hands.onMain { Evening.hub.lineup.value!!.let { l -> generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).flatMap { listOf(it.title, it.on?.title.orEmpty()) }.toSet() } }
        assertTrue("cut: ${cut.filter { it !in names }}", cut.none { it !in names })
    }

    /** What lies over the picture leaves the list and the sheet readable. */
    @Test fun l_factsAndNoticesCoverNoWords() {
        full()
        Hands.onMain { tv.settings.choose(tallylamp.core.settings.All.About.facts, true) }
        Thread.sleep(700)
        press(KEYCODE_DPAD_LEFT)
        Hands.until("the channels") { tv.watch.list != null }
        Thread.sleep(700)
        Hands.shot("thumb-l-list")
        press(KEYCODE_BACK)
        Hands.onMain { tv.settings.choose(tallylamp.core.settings.All.About.facts, false) }
        Evening.button("screens")
        Hands.until("the sheet") { tv.sheets.any }
        Hands.onMain { tv.notices.say("Private watching is off. What you watch is saved to history again, on every device") }
        Thread.sleep(500)
        Hands.shot("thumb-l-notice")
        assertTrue("it is said beside the sheet: ${Hands.words}", "history again, on every" in Hands.words)
        press(KEYCODE_BACK)
    }
}
