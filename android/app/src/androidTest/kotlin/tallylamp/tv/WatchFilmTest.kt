package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.watch.After
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.Shows
import tallylamp.core.wire.Card
import tallylamp.core.wire.Program
import tallylamp.core.wire.Target

/** A film and an episode with the remote: the arrows skip, OK brings the time bar, the next episode comes, and at the end nobody sits before a black screen. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class WatchFilmTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val tv = Evening.tv
    private val desk get() = tv.watch
    private val state get() = Evening.state
    private val channel by lazy { Evening.channels[0] }

    @Before
    fun begins() {
        Evening.begins()
        Evening.phoneStops()
    }

    private fun film(): Card = runBlocking { (Evening.phone.browse("films", mapOf("sort" to "title")) as Good).value.cards.first { "4K" !in it.badges } }

    /** Two episodes that follow each other. */
    private fun episodes(): Pair<String, String> = runBlocking {
        for (show in (Evening.phone.browse("shows") as Good).value.cards.take(12)) {
            var page = (Evening.phone.title(show.key) as Good).value
            for (i in 0 until 40) if (page.seasons.isEmpty()) delay(150).also { page = (Evening.phone.title(show.key) as Good).value } // the episodes are asked for as somebody opens it
            val all = page.seasons.firstOrNull { it.number == 1 }?.episodes.orEmpty()
            if (all.size > 2 && all[1].number == all[0].number + 1) return@runBlocking all[0].key to all[1].key
        }
        error("no show here has two episodes")
    }

    private fun plays(target: Target) {
        Hands.onMain { tv.watch(target) }
        Evening.plays(target.key, target.key)
    }

    @Test
    fun a_aFilm() {
        Evening.watch(channel)
        val film = film()
        Hands.onMain { tv.open(Page.Title(film.key)) }
        plays(Target(film.key, at = 0.0))
        Hands.shot("f01-film-begins")
        Evening.alone()
        Hands.press(KEYCODE_DPAD_RIGHT)
        assertEquals("the line of time with the press", BarRow.TIME to Shows.BAR, desk.over.row to desk.over.shows)
        Hands.until("ahead") { state.phase == Phase.PLAYING && state.place.at > 25 }
        Hands.shot("f02-skipped")
        val at = state.place.at
        Hands.hold(KEYCODE_DPAD_RIGHT, ms = 750)
        Hands.until("held, it runs, and the film is there when the finger is gone") { desk.runs == null && state.phase == Phase.PLAYING && state.place.at > at + 35 }
        Hands.shot("f03-ran")
        Evening.alone()

        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Pause")
        Hands.shot("f04-buttons-of-a-film")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("OK and OK pause it") { state.paused }
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("and on") { !state.paused }
        val keys = Hands.onMain { desk.playKeys(state).map { it.first.name } }
        fun to(key: String) {
            val by = keys.indexOf(key) - desk.over.at()
            repeat(kotlin.math.abs(by)) { Hands.press(if (by > 0) KEYCODE_DPAD_RIGHT else KEYCODE_DPAD_LEFT) }
        }
        to("SPEED")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Normal")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.until("one and a half times") { tv.player.state.value.speed == 1.5f }
        Hands.shot("f05-speed")
        Hands.press(KEYCODE_BACK)
        Hands.focusOn("Speed: 1.5x")
        to("SUBTITLES")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Subtitle appearance")
        Hands.shot("f06-subtitles")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.until("subtitles, with one press") { tallylamp.tv.watch.wordsOf(tv.player.state.value).any { it.chosen } }
        val size = Evening.hub.prefs!!.subtitleSize
        while (!Hands.focused.contains(tallylamp.core.settings.Person.subtitleSize.label)) Hands.press(KEYCODE_DPAD_DOWN)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.until("larger, for this person everywhere") { (runBlocking { Evening.hub.client.prefs() } as Good).value.subtitleSize == size + 25 }
        Hands.shot("f15-larger-subtitles")
        Hands.press(KEYCODE_BACK)
        to("SOUND")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees(tallylamp.core.settings.All.Picture.gain.label)
        Hands.shot("f07-sound")
        Hands.until("the words stand beside it, and not under it") { tv.player.glass!!.frame.aside > 0 }
        val heard = tv.player.voices().first { it.chosen }.id
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.until("the other language") { tv.player.voices().first { it.chosen }.id != heard }
        Hands.press(KEYCODE_BACK)
        to("ABOUT")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("View details")
        Hands.shot("f08-about")
        Hands.press(KEYCODE_BACK)
        to("TV")
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("back to TV, by one button", channel.key)
        Hands.press(KEYCODE_BACK)
    }

    @Test
    fun b_theNextEpisode() {
        val (first, second) = episodes()
        plays(Target(first, at = 0.0))
        Evening.alone()
        Hands.press(KEYCODE_DPAD_CENTER)
        val keys = Hands.onMain { desk.playKeys(state).map { it.first.name } }
        repeat(keys.indexOf("EPISODES") - 1) { Hands.press(KEYCODE_DPAD_RIGHT) }
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Season 1")
        Hands.focusOn("1  ${runBlocking { (Evening.phone.title(first.substringBefore('/')) as Good).value.seasons.first { it.number == 1 }.episodes.first().name }}")
        Hands.shot("f09-episodes")
        Hands.press(KEYCODE_BACK)
        Evening.alone()

        val credits = state.session!!.credits
        assertTrue("the house says where the credits begin: $credits of ${state.place.duration}", credits > 0)
        Hands.onMain { Evening.hub.tuner.seek(credits - 1) }
        Hands.until("the card") { desk.after is After.Offer }
        Hands.sees("Play now")
        Hands.shot("f10-next-up")
        Hands.press(KEYCODE_BACK)
        Hands.until("Back closes the card, and the episode plays on") { desk.after == After.Nothing && state.session!!.key == first }
        assertEquals(Page.Watching, tv.pages.top)
        Hands.onMain { Evening.hub.tuner.seek(state.place.duration - 1) }
        Hands.until("the end") { state.phase == Phase.ENDED }
        Hands.focusOn("Play next")
        Hands.shot("f11-the-end-of-an-episode")
        Thread.sleep(1500)
        assertEquals("closed once, nothing begins by itself", 0f, desk.counted)
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("the second", second)

        Hands.onMain { Evening.hub.tuner.seek(state.session!!.credits - 1) }
        Hands.until("the card again") { desk.after is After.Offer }
        Hands.until("and after twelve seconds the next one begins", 25_000) { state.session?.key != second && state.session?.kind == "episode" }
    }

    @Test
    fun c_theEndOfAFilm() {
        val film = film()
        plays(Target(film.key, at = 0.0))
        Hands.onMain { Evening.hub.tuner.seek(state.place.duration - 1) }
        Hands.until("the end") { state.phase == Phase.ENDED }
        Hands.focusOn("Watch again")
        Hands.shot("f12-the-end")
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("from its beginning", film.key)
        assertTrue("${state.place.at}", state.place.at < 60)
        Hands.press(KEYCODE_BACK)
    }

    /** A program that is over, on a channel with an archive. */
    private fun past(): Pair<Card, Program> = runBlocking {
        val now = System.currentTimeMillis() / 1000
        for (c in Evening.channels) {
            val d = (Evening.hub.client.channel(c.key) as Good).value
            if (d.channel.catchup > 0) d.schedule.lastOrNull { it.e < now - 2400 && it.e - it.s < 4000 }?.let { return@runBlocking c to it }
        }
        error("no channel here has an archive")
    }

    @Test
    fun e_whatIsOverRollsOnOrSleeps() {
        val (card, p) = past()
        // Near its end, so that nobody waits for half an hour.
        plays(Target(card.key, start = p.e - 40, stop = p.e))
        Evening.alone()
        Hands.until("the program after it, and nobody is asked", 90_000) { state.phase == Phase.PLAYING && state.program != null && state.program!!.s >= p.e }
        assertEquals(card.key, state.card?.key)
        assertEquals("nothing lies in the way", After.Nothing, desk.after)

        plays(Target(card.key, start = p.e - 40, stop = p.e))
        Hands.onMain { desk.sleepsWithThis() }
        Hands.until("who wanted to sleep then does", 90_000) { state.card == null && desk.slept != null }
    }

    @Test
    fun d_somethingFromThePastAndBackToNow() {
        val (card, p) = past()
        plays(Target(card.key, start = p.s, stop = p.e))
        Hands.sees(p.t)
        Hands.shot("f13-from-the-past")
        Evening.alone()
        val at = state.place.at
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.until("the arrows skip in it") { state.place.at > at + 20 }
        Hands.shot("f14-its-line")
        Hands.press(KEYCODE_BACK)
        assertEquals("the bar first", Shows.NOTHING, desk.over.shows)
        Hands.onMain { tv.settings.choose(All.Remote.upDown, true) }
        val from = state.place.at
        Hands.press(KEYCODE_DPAD_UP)
        Hands.until("Up skips too, for who wants that") { state.place.at > from + 20 }
        assertEquals(card.key, state.card?.key)
        Evening.alone()

        // Over the border into the program before: the banner says so, for who wants that.
        Hands.onMain { tv.settings.choose(All.Banner.onProgram, true) }
        Hands.onMain { Evening.hub.tuner.seek(p.s - 120.0) }
        Hands.until("another program", 60_000) { state.phase == Phase.PLAYING && state.program != null && state.program!!.s != p.s }
        assertEquals("a new program shows the banner", Shows.BANNER, desk.over.shows)
        Evening.alone()
        Hands.press(KEYCODE_BACK)
        Hands.until("then what is on now, on the same channel") { state.place.live?.ends == 0L && state.card?.key == card.key }
        assertEquals(Page.Watching, tv.pages.top)
        Evening.plays("live", card.key)
    }
}
