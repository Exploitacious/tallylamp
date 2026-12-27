package tallylamp.tv

import android.util.Log
import android.view.KeyEvent.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.BetweenChannels
import tallylamp.core.settings.Memory
import tallylamp.core.settings.MenuButton
import tallylamp.core.tune.Phase
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.Shows
import tallylamp.core.wire.Card
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Target
import tallylamp.player.Track
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.guide.On
import tallylamp.tv.watch.WatchSheet

/**
 * What a television shows on a bad evening, or with a channel that is not like the others: radio, two pictures in one stream, a picture that freezes, a channel that ends, a provider that says nothing or
 * takes its time. Each is made by cmd/fakepanel, and looked at. What only a real screen and a real receiver can show is not here.
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class SeenTest {
    @get:Rule val fails = Hands.WhenItFails()
    private val tv = Evening.tv
    private val hub get() = Evening.hub
    private val state get() = Evening.state
    private val desk get() = tv.watch
    private val channels get() = Evening.channels
    private val said = ArrayList<String>()
    private var hears: Job? = null

    @Before
    fun begins() {
        Evening.begins()
        Evening.panel("reset")
        Hands.onMain { tv.settings.change { it.with(KeyMap.DEFAULT) } }
    }

    @After
    fun ends() {
        hears?.cancel()
        Evening.panel("reset")
        Hands.onMain { tv.settings.change { it.with(KeyMap.DEFAULT) }; hub.tuner.stop() }
    }

    /** Every word the screen says about how it stands, with when it said so. */
    private fun listens() {
        said.clear()
        hears?.cancel()
        val began = System.currentTimeMillis()
        var last = ""
        hears = tv.scope.launch(Dispatchers.Main) {
            hub.tuner.state.collect { s ->
                val now = "${s.phase} ${s.tuning?.say.orEmpty()} ${s.waiting.orEmpty()} ${s.trouble?.say.orEmpty()} ${s.said?.say.orEmpty()}".trim()
                if (now != last) said += "${(System.currentTimeMillis() - began) / 100 / 10.0} s: $now"
                last = now
            }
        }
    }

    private fun told(what: String) = said.forEach { Log.i("Awkward", "$what: $it") }

    private fun awkward(mode: String) = Evening.panel("fail?source=*&mode=$mode")
    private fun over(sheet: WatchSheet, shot: String) {
        Hands.onMain { desk.sheet(sheet) }
        Thread.sleep(600)
        Hands.shot(shot)
    }

    private fun shut() = Hands.onMain { tv.sheets.clear(); desk.gone() }

    @Test
    fun a_radio() {
        awkward("radio")
        val c = channels[3]
        listens()
        Hands.onMain { tv.watch(c) }
        Hands.until("it is heard", 60_000) { state.phase == Phase.PLAYING && tv.player.state.value.tracks.let { t -> t.any { it.kind == Track.Kind.SOUND } && t.none { it.kind == Track.Kind.PICTURE } } }
        Thread.sleep(1000)
        Hands.shot("sn-01-radio-banner")
        Evening.alone()
        Hands.shot("sn-02-radio")
        val at = state.place.at
        Thread.sleep(14_000)
        told("radio")
        assertEquals("nobody takes it for a frozen picture", Phase.PLAYING, state.phase)
        assertEquals(0, tv.player.state.value.repairs)
        assertTrue("it goes on", state.place.at > at + 10)
        Hands.onMain { tv.open(Page.Guide) }
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID }
        Thread.sleep(2500)
        Hands.shot("sn-03-radio-guide")
    }

    /** The house keeps the first picture of a channel that has two, so there is nothing to choose, and no line that offers it. */
    @Test
    fun b_twoPicturesInOneStream() {
        awkward("twin")
        Hands.onMain { tv.watch(channels[4]) }
        Evening.plays("one of them", channels[4].key)
        val two = tv.player.state.value.tracks.filter { it.kind == Track.Kind.PICTURE }
        Log.i("Awkward", "twin: $two")
        over(WatchSheet.PICTURE, "sn-05-two-pictures")
        shut()
        assertEquals(1, two.size)
    }

    @Test
    fun c_aPictureThatFreezes() {
        awkward("freeze&after=6s")
        listens()
        Hands.onMain { tv.watch(channels[5]) }
        Evening.plays("at first", channels[5].key)
        for (n in 1..5) {
            Thread.sleep(8000)
            Hands.shot("sn-10-freeze-$n")
        }
        awkward("off")
        Evening.panel("reset")
        Hands.until("it comes back by itself", 60_000) { state.phase == Phase.PLAYING && tv.player.state.value.let { !it.old && it.picture.shown > 5 } }
        told("freeze")
    }

    @Test
    fun d_aChannelThatEnds() {
        awkward("drop&after=8s")
        listens()
        Hands.onMain { tv.watch(channels[6]) }
        Evening.plays("at first", channels[6].key)
        for (n in 1..5) {
            Thread.sleep(6000)
            Hands.shot("sn-15-ends-$n")
        }
        Evening.panel("reset")
        Hands.until("it comes back by itself", 90_000) { state.phase == Phase.PLAYING && tv.player.state.value.let { !it.old && it.picture.shown > 5 } }
        told("ends")
    }

    @Test
    fun e_aProviderThatSaysNothing() {
        Evening.watch(channels[0])
        awkward("stall")
        listens()
        Evening.alone()
        Hands.press(KEYCODE_DPAD_UP)
        Thread.sleep(1200)
        Hands.shot("sn-20-asks")
        Thread.sleep(4000)
        Hands.shot("sn-21-waits")
        Thread.sleep(9000)
        Hands.shot("sn-22-still-waits")
        Hands.until("it is said, with what can be done", 60_000) { state.trouble != null }
        Hands.shot("sn-23-nothing")
        Evening.panel("reset")
        Hands.until("and comes by itself when the provider is back", 60_000) { state.phase == Phase.PLAYING && state.trouble == null }
        told("stall")
        Hands.shot("sn-24-back")
    }

    @Test
    fun f_aProviderThatIsSlow() {
        Evening.watch(channels[0])
        Evening.panel("config?firstByteMs=7000")
        listens()
        Evening.alone()
        Hands.press(KEYCODE_DPAD_UP)
        Thread.sleep(1500)
        Hands.shot("sn-25-slow")
        Thread.sleep(3500)
        Hands.shot("sn-26-slow-card")
        Hands.until("it comes all the same", 40_000) { state.phase == Phase.PLAYING }
        told("slow")
    }

    @Test
    fun g_picturesAndSoundOfEveryKind() {
        Hands.onMain { tv.settings.choose(All.About.facts, true) }
        for (name in listOf("Lantern Square", "Aurora Ultra", "Copper Gate", "Harvest Stage", "Tidewater Hall")) {
            val c = runBlocking { (Evening.phone.guide("all", limit = 5, words = name, all = true) as Good).value.channels }.firstOrNull() ?: throw AssertionError("no $name")
            Hands.onMain { tv.watch(Card(c.key, "channel", c.name)) }
            Hands.until("$name is heard or seen", 60_000) { state.phase == Phase.PLAYING || state.trouble != null }
            Thread.sleep(3000)
            Hands.shot("sn-30-${name.substringBefore(' ').lowercase()}")
            Log.i("Awkward", "$name: ${tv.player.state.value.let { "${it.picture} ${it.sound} ${it.trouble}" }} ${state.trouble?.say.orEmpty()} | ${state.session?.path} ${state.session?.line} ${state.session?.here}")
            if (state.trouble == null) over(WatchSheet.SOUND, "sn-31-${name.substringBefore(' ').lowercase()}-sound")
            shut()
        }
    }

    @Test
    fun h_whatIsSeenBetweenTwoChannels() {
        for (how in listOf(BetweenChannels.BLACK, BetweenChannels.HOLD, BetweenChannels.PLAY_ON)) {
            Evening.panel("config?firstByteMs=50")
            Hands.onMain { tv.settings.choose(All.Picture.between, how) }
            Evening.watch(channels[0])
            Thread.sleep(1500)
            Evening.alone()
            Evening.panel("config?firstByteMs=6000")
            Hands.onMain { hub.tuner.zap(1) }
            Thread.sleep(500)
            val one = Hands.shot("sn-35-${how.id}")
            // Right after it: three seconds after the press the card is there, whatever was chosen.
            val two = checkNotNull(androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot())
            val moved = one.dots().zip(two.dots()).count { (a, b) -> a != b }
            Log.i("Awkward", "between, ${how.id}: colors ${Hands.colors(one, 0.1, 0.05, 0.9, 0.55)}, moved $moved")
            if (how == BetweenChannels.BLACK) assertTrue("black", Hands.colors(one, 0.1, 0.05, 0.9, 0.55) <= 3)
            if (how == BetweenChannels.HOLD) assertEquals("it stands", 0, moved)
            if (how == BetweenChannels.PLAY_ON) assertTrue("it plays on", moved > 0)
            Hands.until("the next one", 30_000) { state.phase == Phase.PLAYING }
        }
    }

    /** 2400 dots of the upper half of the screen, coarse enough that the noise of a video that stands is none. */
    private fun android.graphics.Bitmap.dots(): List<Int> {
        val soft = copy(android.graphics.Bitmap.Config.ARGB_8888, false)
        return (0 until 60).flatMap { i -> (0 until 40).map { j -> soft.getPixel(width * (10 + i) / 80, height * (4 + j) / 90) and 0xE0E0E0 } }
    }

    @Test
    fun i_leavingByAButton() {
        Hands.onMain { tv.settings.choose(All.Banner.buttonsOff, listOf(MenuButton.RECORDINGS, MenuButton.MOVIES, MenuButton.SHOWS).map { it.id }) }
        Evening.watch(channels[0])
        Evening.alone()
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("the buttons") { desk.over.row == BarRow.BUTTONS && desk.over.shows == Shows.BAR }
        val n = Hands.onMain { desk.buttons(state).indexOf(MenuButton.LEAVE) }
        assertTrue("Leave is among them", n > 0)
        repeat(n - Hands.onMain { desk.over.at() }) { Hands.press(KEYCODE_DPAD_RIGHT) }
        Hands.shot("sn-40-leave")
        runCatching { Hands.press(KEYCODE_DPAD_CENTER) } // its release is another app's already, and a test may press nothing there
        Hands.until("the app is left") { !tv.isShown }
        Hands.eventually("and the line is free") { (runBlocking { Evening.phone.line() } as Good).value.state == "free" }
        // By a key that somebody gave it to.
        Evening.begins()
        Evening.watch(channels[0])
        Hands.onMain { tv.settings.change { it.with(it.keys.with(Place.WATCHING, Key.RED, Press.SHORT, Action.EXIT)!!) } }
        Hands.until("the keys are the picture's") { tv.keys.place == Place.WATCHING }
        runCatching { Hands.press(KEYCODE_PROG_RED) }
        Hands.until("the app is left") { !tv.isShown }
    }

    @Test
    fun j_theVolumeKeysCanMeanSomethingElse() {
        Evening.watch(channels[0])
        Evening.alone()
        val audio = Evening.app.getSystemService(android.media.AudioManager::class.java)
        val was = audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC)
        Hands.onMain { tv.settings.change { it.with(it.keys.with(Place.WATCHING, Key.VOLUME_DOWN, Press.SHORT, Action.BANNER)!!) } }
        Hands.until("the keys are the picture's") { tv.keys.place == Place.WATCHING }
        Hands.press(KEYCODE_VOLUME_DOWN)
        Hands.until("the banner") { desk.over.shows == Shows.BANNER }
        assertEquals("and nothing is quieter", was, audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC))
    }

    /** Where a jump leads, for the log. */
    private fun follows(what: String, from: Double) = repeat(10) {
        Log.i("Awkward", Hands.onMain { state.let { s -> "$what: ${s.phase} ${"%.1f".format(s.place.at - from)} going ${s.place.going?.let { it - from }}, here ${"%.1f to %.1f".format((s.place.live?.windowStart ?: 0) - from, (s.place.live?.edge ?: 0) - from)}, ahead ${"%.1f".format(tv.player.state.value.ahead)} ${s.waiting.orEmpty()} ${s.said?.say.orEmpty()}" } })
        Thread.sleep(400)
    }

    /** Rewind, Forward and Pause in a program from the past, on the remote's own keys. */
    @Test
    fun k_mediaKeysInTheArchive() {
        val key = "c:us:meridian-news"
        val now = System.currentTimeMillis() / 1000
        val past = runBlocking { (Evening.phone.channel(key) as Good).value }
        Log.i("Awkward", "archive: ${past.channel.key}")
        Hands.onMain { tv.watch(Target(key, start = now - 3 * 3600, stop = now - 2 * 3600)) }
        Evening.plays("a program from the past", key)
        val at = state.place.at
        Hands.press(KEYCODE_MEDIA_FAST_FORWARD)
        follows("forward", at)
        Hands.until("thirty seconds on") { state.phase == Phase.PLAYING && state.place.at > at + 25 }
        Hands.shot("sn-45-archive-forward")
        val there = state.place.at
        listens()
        Hands.press(KEYCODE_MEDIA_REWIND)
        follows("rewind", there)
        told("rewind")
        Hands.until("ten seconds back") { state.phase == Phase.PLAYING && state.place.at < there }
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("it stands") { state.phase == Phase.PAUSED }
        val stood = state.place.at
        Thread.sleep(3000)
        assertEquals("a program from the past does not run on", stood, state.place.at, 1.0)
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("and goes on") { state.phase == Phase.PLAYING }
        Evening.alone()
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.shot("sn-46-archive-bar")
    }

    @Test
    fun l_aMarkOnWhatIsOnMyList() {
        val film = runBlocking { (Evening.phone.browse("films") as Good).value.cards[1] }
        runBlocking { assertTrue(Evening.phone.watchlist(film.key, true) is Good) }
        try {
            for (on in listOf(true, false)) {
                Hands.onMain { tv.settings.choose(All.Titles.marks, on); tv.only(Page.Home); tv.open(Page.Wall("films")) }
                Thread.sleep(2500)
                Hands.shot("sn-50-mark-$on")
            }
        } finally {
            runBlocking { Evening.phone.watchlist(film.key, false) }
        }
    }

    /** One line to the provider: what stands in the way of a recording is said where somebody asks for it, and on the page of recordings. */
    @Test
    fun m_twoRecordingsAtOnceAndOneOfAnotherChannel() {
        Evening.watch(channels[0])
        val now = System.currentTimeMillis() / 1000
        val made = runBlocking {
            listOf(channels[1], channels[2]).map { c ->
                Evening.phone.record(RecordRequest(channel = c.key, start = now + 3600, stop = now + 7200, title = "Overlap on ${c.title}", fromReel = false))
            } + Evening.phone.record(RecordRequest(channel = channels[3].key, start = now + 60, stop = now + 600, title = "While watching", fromReel = false))
        }
        Log.i("Awkward", "recordings: ${made.map { (it as? Good)?.value?.let { r -> "${r.card.title}: ${r.state} ${r.note} ${r.clash}" } ?: it }}")
        Hands.onMain { tv.open(Page.Recordings) }
        Thread.sleep(2500)
        Hands.shot("sn-55-recordings")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.shot("sn-56-recordings-down")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Thread.sleep(400)
        Hands.shot("sn-57-recording-menu")
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Watching) }
        // Somebody presses Record on a channel they do not watch.
        Hands.onMain { tv.open(Page.Guide) }
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID }
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_MEDIA_RECORD)
        Thread.sleep(1200)
        Hands.shot("sn-58-record-another")
        Hands.onMain { tv.sheets.clear() }
        runBlocking { (Evening.phone.recordings() as Good).value.forEach { Evening.phone.stopRecording(it.id); Evening.phone.removeRecording(it.id) } }
    }

    @Test
    fun n_whatIsOverIsFadedWhereItCannotBePlayed() {
        val all = runBlocking { (Evening.phone.guide("mine", limit = 100) as Good).value }
        val c = all.channels.zip(all.rows).first { (c, programs) -> c.catchup == 0 && programs.size > 2 }.first
        Evening.watch(Card(c.key, "channel", c.name))
        Evening.alone()
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("the list") { desk.list != null }
        Thread.sleep(500)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Thread.sleep(1000)
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        Hands.shot("sn-60-faded")
        Hands.onMain { desk.closeList() }
    }

    @Test
    fun o_withLessMovementNothingGlides() {
        Hands.onMain { hub.tuner.stop() }
        for (still in listOf(false, true)) {
            Hands.onMain { tv.settings.choose(All.Look.still, still); tv.only(Page.Movies) }
            Thread.sleep(2500)
            Hands.press(KEYCODE_DPAD_DOWN)
            Thread.sleep(1200)
            // A picture every few milliseconds from the press on: how many of them are of something on its way.
            Hands.onMain { tv.remote?.invoke(KEYCODE_DPAD_DOWN) }
            val shots = List(6) { checkNotNull(androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()) }
            Thread.sleep(1500)
            val end = Hands.shot("sn-65-moved-$still")
            val last = end.dots()
            val between = shots.map { s -> s.dots().zip(last).count { (a, b) -> a != b } }
            Log.i("Awkward", "less movement $still: dots that differ from the end: $between")
            if (still) assertTrue("from the second picture on it stands: $between", between.drop(2).all { it < 120 })
        }
    }

    /** A person who chose any of these still sees a picture. */
    @Test
    fun p_everyBufferAndDecoderPlays() {
        val c = channels[2]
        for (memory in Memory.entries) {
            Hands.onMain { tv.settings.choose(All.Picture.memory, memory) }
            Evening.begin(c)
            assertFalse(tv.player.state.value.trouble != null)
        }
        Hands.onMain { tv.settings.choose(All.Picture.software, true) }
        Thread.sleep(1500)
        Evening.plays("with the software decoder", c.key)
        Log.i("Awkward", "decoder: ${tv.player.state.value.picture.decoder}")
        over(WatchSheet.PICTURE, "sn-70-picture-sheet")
    }
}
