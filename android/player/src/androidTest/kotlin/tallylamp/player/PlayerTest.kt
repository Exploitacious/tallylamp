package tallylamp.player

import android.content.Intent
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.os.SystemClock
import android.view.KeyEvent
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import mockwebserver3.MockResponse
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/** What only a real player on a real system can show, with a server that misbehaves on demand. */
class PlayerTest {
    private val runner = InstrumentationRegistry.getInstrumentation()
    private val reels = Reels { runner.context.assets.open(it).use { f -> f.readBytes() } }
    private lateinit var stage: Stage
    private val player get() = stage.player
    private val now get() = player.state.value

    @Before
    fun open() {
        reels.server.start()
        stage = runner.startActivitySync(Intent(runner.targetContext, Stage::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) as Stage
    }

    @After
    fun close() {
        main { stage.finish() }
        reels.server.close()
    }

    private fun main(what: () -> Unit) = runner.runOnMainSync(what)

    private fun until(what: String, seconds: Int = 25, met: (PlayerState) -> Boolean): PlayerState {
        val end = SystemClock.elapsedRealtime() + seconds * 1000
        while (SystemClock.elapsedRealtime() < end) {
            now.let { if (met(it)) return it }
            SystemClock.sleep(20)
        }
        throw AssertionError("$what: not within $seconds s, $now")
    }

    /** Leaves a picture of the screen in the app's media folder, for whoever wants to see for themselves. */
    @Suppress("DEPRECATION")
    private fun look(name: String) {
        SystemClock.sleep(700) // a caption stands for two seconds, and an emulator may need half of one to draw it
        val to = java.io.File(stage.externalMediaDirs.first().apply { mkdirs() }, "$name.png")
        runner.uiAutomation.takeScreenshot()?.let { b -> to.outputStream().use { b.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it) } }
    }

    private fun play(p: Play) = main { player.play(p) }
    private fun film(path: String, form: Form = Form.HLS, wishes: Wishes = Wishes()) = Play(reels.url(path), form, wishes = wishes)
    private fun channel(path: String, start: Start = Start.AsSent) = Play(reels.url(path), Form.HLS, live = true, start = start)
    private fun runs(p: Play) = until("${p.url} plays") { it.tag == p.tag && it.phase == Phase.PLAYING }

    /** Everything the player says while [what] goes on, in its order. */
    private fun said(what: () -> Unit): List<PlayerState> {
        val all = Collections.synchronizedList(ArrayList<PlayerState>())
        val watch = CoroutineScope(Dispatchers.Unconfined).launch { player.state.collect { all += it } }
        what()
        watch.cancel()
        return all.toList()
    }

    /** What the player does by itself when a decoder has died, a picture froze or the receiver went away for a moment. */
    private fun cure() = main { player.settings = player.settings.let { it.copy(softwareFirst = !it.softwareFirst) } }

    private fun chosen(s: PlayerState) = s.tracks.filter { it.chosen && it.kind != Track.Kind.PICTURE }.map { it.kind to it.lang }

    @Test
    fun aFilmPlaysSeeksAndEnds() {
        val p = film("/a/index.m3u8")
        play(p)
        val s = runs(p)
        assertEquals(PlaceUnit.SECOND, s.unit)
        assertEquals(12.0, s.until, 0.2)
        assertEquals("h264", s.picture.codec)
        assertEquals("aac", s.sound.codec)
        main { assertTrue(player.seek(9.5)) }
        until("it ends") { it.phase == Phase.ENDED }
        assertTrue(now.at > 11.5)
    }

    /** Ten seconds back is the jump somebody makes most, and the film was here a moment ago. */
    @Test
    fun whatWasJustPlayedIsStillHere() {
        for (p in listOf(film("/x/film.mkv", Form.FILE), film("/a/index.m3u8"))) {
            play(p)
            runs(p)
            until("five seconds of it") { it.at > 5 }
            val asked = reels.asked.size
            main { assertTrue(player.seek(1.5)) }
            until("it plays there") { !it.seeking && it.phase == Phase.PLAYING && it.at in 1.4..3.5 }
            assertEquals("nobody was asked for it: ${reels.asked.drop(asked)}", asked, reels.asked.size)
        }
    }

    @Test
    fun captionsOfBothKindsShowInATransportStream() = captions("ts")

    @Test
    fun captionsOfBothKindsShowInFragments() = captions("m4s")

    private fun captions(form: String) {
        reels.list = { _, _ -> Reels.stretch(0, 12, form = form) + "#EXT-X-ENDLIST\n" }
        val p = film("/a/index.m3u8", wishes = Wishes(captions = true))
        val chosen = java.util.concurrent.ConcurrentHashMap.newKeySet<String>()
        val watch = CoroutineScope(Dispatchers.Default).launch { player.state.collect { it.tracks.firstOrNull { t -> t.kind == Track.Kind.CAPTIONS && t.chosen }?.let { t -> chosen += t.codec } } }
        play(p)
        val s = until("both are announced and have spoken") { it.tracks.count { t -> t.kind == Track.Kind.CAPTIONS && !t.silent } == 2 }
        assertEquals("cea608", s.tracks.single { it.kind == Track.Kind.CAPTIONS && it.chosen }.codec)
        until("the old kind is on the screen") { stage.player.frame.saying.any { w -> "OLD KIND" in w } }
        look("captions-$form")
        assertTrue("it stands for a while", stage.player.frame.saying.any { w -> "OLD KIND" in w })
        assertEquals("nothing changed over in between, which would lose the line", setOf("cea608"), chosen.toSet())
        watch.cancel()
        main { player.choose(Track.Kind.CAPTIONS, now.tracks.first { it.codec == "cea708" }.id) }
        until("the newer kind is on the screen") { stage.player.frame.saying.any { w -> "NEWER KIND" in w } }
        main { player.choose(Track.Kind.CAPTIONS, null) }
        until("and off") { stage.player.frame.saying.isEmpty() && it.tracks.none { t -> t.kind == Track.Kind.CAPTIONS && t.chosen } }
    }

    @Test
    fun aFilmAsAFileHasAllOfItsTracks() {
        val german = Wishes(sound = listOf("de"), words = Words.In(listOf("de")))
        val p = film("/x/film.mkv", Form.FILE, german)
        play(p)
        val s = runs(p)
        assertEquals(12.0, s.until, 0.3)
        assertEquals("deu", s.sound.lang)
        assertEquals(listOf(Track.Kind.SUBTITLES to "eng", Track.Kind.SUBTITLE_PICTURES to "deu"), s.tracks.filter { it.kind == Track.Kind.SUBTITLES || it.kind == Track.Kind.SUBTITLE_PICTURES }.map { it.kind to it.lang })
        until("the subtitle that is a picture is drawn") { player.frame.drawn == 1 }
        look("pictures-mkv")
        main { player.choose(Track.Kind.SUBTITLES, now.tracks.first { it.kind == Track.Kind.SUBTITLES }.id) }
        until("words instead") { player.frame.saying.any { w -> w.startsWith("Line") } }
        main { player.wish(Wishes(sound = listOf("en"))) }
        until("the other language, and no words") { it.sound.lang == "eng" && it.phase == Phase.PLAYING && player.frame.saying.isEmpty() }
    }

    /** Somebody gets subtitles for a film while it plays, moves them, and takes them away again: the film goes on through all of it, with the decoder it has. */
    @Test
    fun wordsBesideThePictureComeAndGoAndItNeverNotices() {
        var shift = 0
        fun vtt(name: String) = "WEBVTT\n\n" + (0 until 12).joinToString("") { "00:00:${"%02d".format(it)}.${"%03d".format(shift)} --> 00:00:${"%02d".format(it)}.${"%03d".format(shift + 900)}\n$name $it\n\n" }
        reels.instead = { path -> if (path.endsWith(".vtt")) MockResponse(body = vtt(path.substringAfterLast('/').removeSuffix(".vtt"))) else null }
        val p = film("/film/a.m3u8", wishes = Wishes(words = Words.In(listOf("en"))))
        play(p)
        runs(p)
        val starts = player.state.value.picture.starts
        fun lay(vararg b: Beside) = main { player.lay(b.toList()) }
        val states = said {
            val first = Beside(reels.url("/words/first.vtt"), "en", "First", id = "1")
            lay(first)
            until("their language, and nobody had to choose it") { s -> s.tracks.any { it.beside && it.chosen } && player.frame.saying.any { "first" in it } }
            val at = player.state.value.at
            assertTrue("${player.frame.saying} at $at", player.frame.saying.single().substringAfter(' ').toInt() in (at - 1).toInt()..at.toInt())
            lay(first, Beside(reels.url("/words/second.vtt"), "de", "Second", id = "2"))
            until("two of them") { s -> s.tracks.count { it.beside } == 2 }
            main { player.choose(Track.Kind.SUBTITLES, player.state.value.tracks.first { it.name == "Second" }.id) }
            until("the other one") { player.frame.saying.any { "second" in it } }
            main { player.settings = player.settings.copy(wordsOffsetMs = 1000) }
            until("a second later") { s -> player.frame.saying.singleOrNull()?.substringAfter(' ')?.toInt()?.let { it <= s.at - 0.9 } == true }
            main { player.settings = player.settings.copy(wordsOffsetMs = 0) }
            lay(first)
            until("taken away, and what is left goes by their language again") { s -> s.tracks.count { it.beside } == 1 && player.frame.saying.any { "first" in it } }
            main { player.choose(Track.Kind.SUBTITLES, null) }
            until("off") { player.frame.saying.isEmpty() }
        }
        assertTrue("it played all the time: ${states.map { it.phase }.distinct()}", states.all { it.phase == Phase.PLAYING })
        assertEquals(starts, player.state.value.picture.starts)
    }

    /** Subtitles that do not come are no reason for a film to stop. */
    @Test
    fun wordsThatDoNotComeStopNothing() {
        reels.instead = { path -> if (path.endsWith(".vtt")) MockResponse(code = 404) else null }
        val p = film("/film/a.m3u8", wishes = Wishes(words = Words.In(listOf("en")))).copy(beside = listOf(Beside(reels.url("/words/gone.vtt"), "en", id = "1")))
        play(p)
        runs(p)
        val s = until("it says that they did not come") { s -> s.tracks.any { it.beside && !it.playable } }
        assertEquals(Phase.PLAYING, s.phase)
    }

    @Test
    fun aBroadcastersSubtitlesAreDrawn() {
        val p = film("/x/film.ts", Form.FILE, Wishes(words = Words.In(listOf("de"))))
        play(p)
        val s = until("it is drawn") { it.phase == Phase.PLAYING && player.frame.drawn == 1 }
        assertEquals("dvb", s.tracks.single { it.chosen && it.kind == Track.Kind.SUBTITLE_PICTURES }.codec)
        look("pictures-dvb")
    }

    /** MPEG layer 2: a box without a decoder shows the picture and says that there is a sound it cannot give. */
    @Test
    fun aSoundNobodyHereCanUnpackIsSaid() {
        val p = film("/x/film.mp2.ts", Form.FILE)
        play(p)
        val s = until("the picture runs") { it.phase == Phase.PLAYING && it.picture.shown > 5 }
        assertEquals("mp2", s.tracks.single { it.kind == Track.Kind.SOUND }.codec)
        assertEquals("mp2" !in Abilities.of(stage).unpacks, s.sound.unheard)
    }

    /**
     * Two visits to a channel an hour apart, in one list. As the list grows the old one leaves it, and updates name only the end of it. The library
     * dates its whole list by the first date it reads, so it would wait for a picture an hour ahead.
     */
    @Test
    fun aBreakInTheReelDoesNotStopTheChannel() {
        val then = 1_767_290_400.0
        val began = SystemClock.elapsedRealtime()
        reels.list = { _, msn ->
            // Six old pieces (6 to 11), and of the new ones as many as have been on air: three and one more every second.
            val have = { 14 + (SystemClock.elapsedRealtime() - began) / 1000 }
            while (msn > have()) SystemClock.sleep(50)
            val last = maxOf(have(), msn)
            val head = "${Reels.HEAD}#EXT-X-SERVER-CONTROL:CAN-BLOCK-RELOAD=YES,CAN-SKIP-UNTIL=12.0\n"
            if (msn < 0) {
                Reels.stretch(6, 6, then, head = "$head#EXT-X-START:TIME-OFFSET=-2.99,PRECISE=YES\n#EXT-X-MEDIA-SEQUENCE:6\n") +
                    Reels.stretch(12, (last - 11).toInt(), then + 3600, head = "#EXT-X-DISCONTINUITY\n")
            } else {
                // The old pieces have left.
                Reels.stretch(12, (last - 11).toInt(), then + 3600, head = "$head#EXT-X-MEDIA-SEQUENCE:12\n")
            }
        }
        val p = channel("/c/index.m3u8")
        play(p)
        val first = runs(p)
        assertEquals(PlaceUnit.UNIX, first.unit)
        assertEquals("where the new visit begins", then + 3600, first.at, 2.0)
        val later = until("it goes on for ten seconds") { it.phase == Phase.PLAYING && it.at > first.at + 10 }
        assertTrue("${later.ahead} s ahead, and not the hour between", later.ahead < 60)
        assertEquals("the window begins after the break now", then + 3600, later.from, 0.1)
    }

    @Test
    fun aMomentIsWhereItWasOnAir() {
        val then = 1_767_290_400.0
        reels.list = { _, _ -> Reels.stretch(24, 12, then) + Reels.stretch(36, 12, then + 3600, head = "#EXT-X-DISCONTINUITY\n") }
        val p = channel("/c/index.m3u8", Start.Moment(then + 3604.5))
        play(p)
        val s = runs(p)
        assertEquals(then + 3604.5, s.at, 1.0)
        assertEquals("the first request is for the right piece", "/c/40.ts", reels.asked.first { it.endsWith(".ts") })
        main { assertTrue(player.seek(then + 3)) }
        until("it is before the break") { it.phase == Phase.PLAYING && it.at in then + 2.9..then + 7 }
        main {
            assertFalse("not here: the server has to be asked", player.seek(then - 60))
            assertFalse("between two visits", player.seek(then + 1800))
            assertFalse(player.seek(then + 9999))
        }
    }

    @Test
    fun theOldPictureRunsUntilTheNewOneIsThere() {
        play(film("/a/index.m3u8"))
        val a = until("the first plays") { it.phase == Phase.PLAYING && it.picture.shown > 10 }
        reels.instead = { path -> if (path == "/b/index.m3u8") { SystemClock.sleep(2000); null } else null }
        val b = film("/b/index.m3u8").copy(live = true)
        play(b)
        assertTrue(now.old)
        val eye = android.os.Handler(android.os.HandlerThread("eye").apply { start() }.looper)
        var looks = 0
        while (now.phase == Phase.OPENING) {
            val light = brightness(eye) ?: continue
            assertTrue("black between two channels, ${now.times}", light > 60)
            looks++
            SystemClock.sleep(30)
        }
        val s = runs(b)
        assertTrue("$looks looks", looks > 10)
        assertTrue(s.times.picture >= 2000)
        assertEquals("the same decoder went on", a.picture.starts, s.picture.starts)
        assertEquals("the first piece came from memory", 1, reels.asked.count { it == "/b/0.ts" })
    }

    /** The server ends the old session for the new one, and what the player says about it can arrive when the new one is on already. */
    @Test
    fun theEndOfTheOldOneIsNotTheEndOfTheNew() {
        reels.instead = { if (it == "/a/3.ts") MockResponse(code = 410) else null }
        play(film("/a/index.m3u8"))
        until("the first plays") { it.phase == Phase.PLAYING && it.at > 0.5 }
        val b = film("/b/index.m3u8")
        main {
            SystemClock.sleep(6000) // the old one fails in the meantime, and this thread cannot hear of it
            player.play(b)
        }
        assertNull(runs(b).trouble)
    }

    private fun brightness(on: android.os.Handler): Int? {
        val view = player.frame.surface
        val small = android.graphics.Bitmap.createBitmap(32, 18, android.graphics.Bitmap.Config.ARGB_8888)
        val done = java.util.concurrent.CompletableFuture<Int>()
        android.view.PixelCopy.request(view, small, { done.complete(it) }, on)
        if (done.get(2, TimeUnit.SECONDS) != android.view.PixelCopy.SUCCESS) return null
        return (0 until 32 * 18).maxOf { small.getPixel(it % 32, it / 32) shr 8 and 255 }
    }

    @Test
    fun aSmallPictureRunsBesideTheMainOne() {
        val p = film("/a/index.m3u8")
        play(p)
        runs(p)
        lateinit var small: TvPlayer
        main {
            small = TvPlayer(stage, pane = true)
            stage.addContentView(small.frame, android.widget.FrameLayout.LayoutParams(480, 270))
            small.play(film("/b/index.m3u8"))
        }
        val end = SystemClock.elapsedRealtime() + 20_000
        while (small.state.value.picture.shown < 10 && SystemClock.elapsedRealtime() < end) SystemClock.sleep(50)
        val s = small.state.value
        assertTrue("$s", s.phase == Phase.PLAYING && s.picture.shown >= 10)
        assertTrue("it is silent", s.tracks.none { it.kind == Track.Kind.SOUND && it.chosen })
        assertTrue("and the main one is not stopped by it: $now", now.wanted && now.tracks.any { it.kind == Track.Kind.SOUND && it.chosen })
        main { small.close() }
    }

    @Test
    fun aFirstPictureCanWaitAndTheLastOneStay() {
        val p = film("/a/index.m3u8")
        main { player.play(p, run = false) }
        until("its first picture is there and it waits") { it.phase == Phase.PAUSED && it.times.picture >= 0 && it.at < 0.5 }
        main { player.resume() }
        runs(p)
        main { player.stop(keepPicture = true) }
        assertEquals(Phase.IDLE, now.phase)
        SystemClock.sleep(500)
        assertEquals(android.view.View.GONE, player.frame.getChildAt(1).visibility)
    }

    @Test
    fun aSessionThatIsOverIsReported() {
        reels.instead = { MockResponse(code = 410, body = "ended") }
        play(channel("/c/index.m3u8"))
        val s = until("it says so") { it.phase == Phase.FAILED }
        assertEquals(Trouble.Kind.OVER, s.trouble?.kind)
        assertEquals("nobody opened it again", 0, s.repairs)
    }

    @Test
    fun aPieceThatIsGoneIsReported() {
        reels.instead = { if (it == "/a/3.ts") MockResponse(code = 404) else null }
        play(film("/a/index.m3u8"))
        assertEquals(Trouble.Kind.PIECE_GONE, until("it says so") { it.phase == Phase.FAILED }.trouble?.kind)
    }

    @Test
    fun notYetIsWaitedFor() {
        var left = 6
        reels.instead = { if (it == "/a/2.ts" && left-- > 0) MockResponse(code = 503) else null }
        play(film("/a/index.m3u8"))
        assertEquals(Trouble.Kind.NOT_READY, until("what it waits for is said") { it.trouble != null }.trouble?.kind)
        until("it goes on") { it.phase == Phase.PLAYING && it.at > 3 && it.trouble == null }
    }

    @Test
    fun soundIsShiftedAndMixedWhileItPlays() {
        val p = film("/a/index.m3u8")
        play(p)
        runs(p)
        main { player.settings = Settings(soundOffsetMs = 300, gainDb = 6f, sound = SoundOut.STEREO, wordsOffsetMs = -500) }
        val from = now.at
        val s = until("it goes on") { it.phase == Phase.PLAYING && it.at > from + 3 }
        assertNull(s.trouble)
        assertEquals("aac", s.sound.codec)
        main { player.speed(1.5f) }
        until("faster") { it.speed == 1.5f && it.phase == Phase.PLAYING }
    }

    @Test
    fun aCureTakesANewDecoderAndKeepsThePlace() {
        val p = film("/a/index.m3u8")
        play(p)
        val was = until("it plays") { it.phase == Phase.PLAYING && it.at > 3 }
        main { player.settings = Settings(softwareFirst = true) } // the same way a picture that froze is cured
        val s = until("it plays again") { it.phase == Phase.PLAYING && it.picture.starts > was.picture.starts }
        assertEquals(was.at, s.at, 2.0)
        assertEquals(p.tag, s.tag)
    }

    /** The receiver drops out for a moment, and somebody goes on hearing German and reading English. */
    @Test
    fun aCureKeepsWhatWasPickedByHand() {
        play(film("/x/film.mkv", Form.FILE))
        until("it plays") { it.phase == Phase.PLAYING && it.tracks.size == 5 }
        main {
            player.choose(Track.Kind.SOUND, now.tracks.first { it.kind == Track.Kind.SOUND && it.lang == "deu" }.id)
            player.choose(Track.Kind.SUBTITLES, now.tracks.first { it.kind == Track.Kind.SUBTITLES }.id)
            player.speed(1.25f)
        }
        val picked = listOf(Track.Kind.SOUND to "deu", Track.Kind.SUBTITLES to "eng")
        val was = until("both are on") { chosen(it) == picked && it.speed == 1.25f && it.phase == Phase.PLAYING && it.at > 1 }
        main { player.choose(Track.Kind.SOUND, "from a list that is no longer true") }
        cure()
        val s = until("it plays again") { it.phase == Phase.PLAYING && it.picture.starts > was.picture.starts && it.tracks.isNotEmpty() }
        assertEquals(picked, chosen(s))
        assertEquals(1.25f, s.speed)

        main { player.choose(Track.Kind.SUBTITLES, null) }
        until("no words") { chosen(it) == picked.take(1) }
        cure()
        val off = until("it plays once more") { it.phase == Phase.PLAYING && it.picture.starts > s.picture.starts && it.tracks.isNotEmpty() }
        assertEquals("what was turned off stays off", picked.take(1), chosen(off))
        // The next thing begins as it is meant to, and so does a cure that comes while it is being opened.
        reels.instead = { path -> if (path == "/b/index.m3u8") { SystemClock.sleep(1500); null } else null }
        val b = film("/b/index.m3u8").copy(live = true)
        play(b)
        cure()
        assertEquals(1f, runs(b).speed)
    }

    /** What is told while it helps itself is told on to the server, and -1 is taken for the beginning there. */
    @Test
    fun aCureNeverForgetsThePlace() {
        play(film("/a/index.m3u8"))
        val was = until("it plays, and both kinds of captions have spoken") { it.phase == Phase.PLAYING && it.at > 3 && it.tracks.none { t -> t.silent } }
        val during = said {
            cure()
            cure() // and again before the first one has come to anything
            until("it plays again") { it.phase == Phase.PLAYING && it.picture.starts > was.picture.starts }
        }
        assertTrue("it was opened again", during.any { it.phase == Phase.OPENING })
        for (s in during) assertTrue("was at ${was.at}, says ${s.at} while ${s.phase}", s.at in was.at - 0.5..was.at + 3)
        assertTrue("the tracks are still there to choose from", during.all { it.tracks.isNotEmpty() })
        assertTrue("and what is known of the captions stays, or they would be looked for anew", during.none { it.tracks.any { t -> t.silent } })
    }

    @Test
    fun aCureOfAChannelKeepsTheMoment() {
        val then = 1_767_290_400.0
        reels.list = { _, _ -> Reels.stretch(24, 24, then) }
        val p = channel("/c/index.m3u8", Start.Moment(then + 4))
        play(p)
        val was = until("it plays") { it.phase == Phase.PLAYING && it.at > then + 6 }
        val during = said {
            cure()
            until("it plays again") { it.phase == Phase.PLAYING && it.picture.starts > was.picture.starts }
        }
        assertTrue("it was opened again", during.any { it.phase == Phase.OPENING })
        for (s in during) assertTrue("was at ${was.at}, says ${s.at} ${s.unit} while ${s.phase}", s.unit == PlaceUnit.UNIX && s.at in was.at - 0.5..was.at + 3)
        reels.instead = { MockResponse(code = 410, body = "ended") }
        cure()
        val end = until("the server has ended it") { it.phase == Phase.FAILED }
        assertTrue("where to go on is known all the same: ${end.at} ${end.unit}", end.unit == PlaceUnit.UNIX && end.at >= was.at)
        reels.instead = { null }
        play(p.copy(start = Start.Moment(then + 10)))
        assertTrue("the same thing asked for anew is somewhere else: ${now.at}", now.at < 0)
        assertEquals(then + 10, runs(p).at, 1.5)
    }

    private val audio get() = stage.getSystemService(AudioManager::class.java)

    /** As the box passes on a key that no app has taken, and as a voice does it. */
    private fun press(key: Int) {
        audio.dispatchMediaKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN, key))
        audio.dispatchMediaKeyEvent(KeyEvent(KeyEvent.ACTION_UP, key))
    }

    private fun askedFor(vararg what: String) = try {
        until("the owner hears ${what.toList()}", 5) { stage.asked == what.toList() }
    } catch (e: AssertionError) {
        throw AssertionError("the owner heard ${stage.asked}", e)
    }

    @Test
    fun aPressFromOutsideIsTheOwnersToDo() {
        val p = film("/a/index.m3u8")
        play(p)
        until("it plays") { it.phase == Phase.PLAYING && it.at > 1 }
        stage.obeys = false
        press(KeyEvent.KEYCODE_MEDIA_PAUSE)
        askedFor("pause")
        assertTrue("nothing was done behind the owner's back", now.wanted && now.phase == Phase.PLAYING)
        stage.obeys = true
        press(KeyEvent.KEYCODE_MEDIA_PAUSE)
        askedFor("pause", "pause")
        until("it stands") { it.phase == Phase.PAUSED && !it.wanted }
        press(KeyEvent.KEYCODE_MEDIA_PLAY)
        askedFor("pause", "pause", "play")
        val on = until("it goes on") { it.phase == Phase.PLAYING }
        stage.asked.clear()
        press(KeyEvent.KEYCODE_MEDIA_REWIND)
        until("a jump back, too", 5) { stage.asked.size == 1 }
        assertEquals("seek ${(on.at - 5).coerceAtLeast(0.0).toLong()}".length, stage.asked.single().length)
        press(KeyEvent.KEYCODE_MEDIA_FAST_FORWARD)
        until("and one ahead, no further than there is something", 5) { stage.asked.last() == "seek 12" }
        press(KeyEvent.KEYCODE_MEDIA_NEXT)
        until("and what is next", 5) { stage.asked.last() == "next" }
    }

    @Test
    fun aPlayerWithoutAnOwnerDoesItItself() {
        main {
            player.close()
            stage.player = TvPlayer(stage)
            stage.setContentView(player.frame)
        }
        val p = film("/a/index.m3u8")
        play(p)
        runs(p)
        press(KeyEvent.KEYCODE_MEDIA_PAUSE)
        until("it stands", 5) { it.phase == Phase.PAUSED && !it.wanted }
        press(KeyEvent.KEYCODE_MEDIA_PLAY)
        val on = until("it goes on", 5) { it.phase == Phase.PLAYING }
        press(KeyEvent.KEYCODE_MEDIA_FAST_FORWARD)
        until("and jumps to its end", 5) { it.at > on.at + 5 }
    }

    /** A place from outside is one in the player's list, and the owner of a channel counts in moments. */
    @Test
    fun aJumpInAChannelIsAskedForByItsMoment() {
        val then = 1_767_290_400.0
        reels.list = { _, _ -> Reels.stretch(24, 24, then) }
        play(channel("/c/index.m3u8", Start.Moment(then + 9)))
        until("it plays") { it.phase == Phase.PLAYING }
        press(KeyEvent.KEYCODE_MEDIA_REWIND)
        until("it is asked for", 5) { stage.asked.isNotEmpty() }
        assertEquals(then + 4, stage.asked.single().removePrefix("seek ").toDouble(), 2.0)
    }

    @Test
    fun whenAnotherAppTakesTheSoundTheOwnerHearsOfIt() {
        fun other(how: Int) = AudioFocusRequest.Builder(how).setOnAudioFocusChangeListener { }.build()
        val p = film("/a/index.m3u8")
        play(p)
        until("it plays") { it.phase == Phase.PLAYING && it.at > 1 }
        // For a moment, as when a voice asks something back: it goes on by itself, and nobody has to do anything.
        val voice = other(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT)
        audio.requestAudioFocus(voice)
        until("it stands, and is said to", 5) { it.phase == Phase.PAUSED && it.wanted }
        audio.abandonAudioFocusRequest(voice)
        until("it goes on", 5) { it.phase == Phase.PLAYING }
        assertEquals(emptyList<String>(), stage.asked)
        val music = other(AudioManager.AUDIOFOCUS_GAIN)
        audio.requestAudioFocus(music)
        askedFor("pause")
        assertTrue(now.phase == Phase.PAUSED && !now.wanted)
        audio.abandonAudioFocusRequest(music)
        main { player.resume() }
        until("one press is enough", 5) { it.phase == Phase.PLAYING }
    }

    /** The mode that is asked for does not exist, as an emulator has only one: what counts is what the window asks for. */
    private val asksFor get() = stage.window.attributes.preferredDisplayModeId

    @Test
    fun aChannelAfterAFilmGetsTheBoxsOwnRateBack() {
        stage.chooser = ModeChooser { now, _, want -> now.copy(id = 99, hz = want.rate.toFloat()) }
        main { player.settings = Settings(matching = Matching(films = true, liveAfterMs = 5000, settleMs = 0)) }
        val a = film("/a/index.m3u8").copy(facts = Facts(fps = 23.976))
        play(a)
        runs(a)
        assertEquals("the film has its rate", 99, asksFor)
        val c = channel("/c/index.m3u8").copy(facts = Facts(fps = 59.94))
        play(c)
        runs(c)
        assertEquals("a quick look does not turn the screen dark", 99, asksFor)
        until("then the box has its own rate again", 12) { asksFor == 0 && it.phase == Phase.PLAYING }
    }

    @Test
    fun aFilmThatIsNotToBeFollowedGetsTheBoxsOwnRateBack() {
        stage.chooser = ModeChooser { now, _, want -> now.copy(id = 99, hz = want.rate.toFloat()) }
        main { player.settings = Settings(matching = Matching(films = true, settleMs = 0)) }
        val a = film("/a/index.m3u8").copy(facts = Facts(fps = 23.976))
        play(a)
        runs(a)
        assertEquals(99, asksFor)
        main { player.settings = Settings(matching = Matching(live = true, settleMs = 0)) }
        until("other settings count for what is on") { asksFor == 0 && it.phase == Phase.PLAYING }
        main { player.settings = Settings(matching = Matching(films = true, settleMs = 0)) }
        until("and back", 10) { asksFor == 99 && it.phase == Phase.PLAYING }
        // Nothing here suits the next film, and the rate of the last one suits it least of all.
        stage.chooser = ModeChooser { _, _, _ -> null }
        val b = film("/b/index.m3u8").copy(facts = Facts(fps = 47.0))
        play(b)
        runs(b)
        assertEquals(0, asksFor)
    }

    /**
     * When the compositor put things on the screen, by the clock of [System.nanoTime]: what each was due for, and when it was seen. First those of the
     * picture, then those of the window, which is drawn anew only when the frame is.
     */
    private fun shown(): Pair<List<Pair<Long, Long>>, List<Pair<Long, Long>>> {
        val script = java.io.File(stage.externalMediaDirs.first().apply { mkdirs() }, "shown.sh")
        val window = "${runner.context.packageName}/${Stage::class.java.name}#0"
        script.writeText("dumpsys SurfaceFlinger --latency \"SurfaceView - $window\"\necho ,\ndumpsys SurfaceFlinger --latency $window\n")
        val said = android.os.ParcelFileDescriptor.AutoCloseInputStream(runner.uiAutomation.executeShellCommand("sh $script")).use { it.readBytes().toString(Charsets.UTF_8) }
        val all = said.split(",").map { part ->
            part.lines().map { l -> l.trim().split(Regex("\\s+")).mapNotNull { it.toLongOrNull() } }.filter { it.size == 3 && it[1] in 1 until Long.MAX_VALUE }.map { it[0] to it[1] }
        }
        return all[0] to all[1]
    }

    /** A frame that follows its picture is at least one refresh late, every time, and the picture is squeezed until then. */
    @Test
    fun aPictureOfAnotherShapeComesTogetherWithItsFrame() {
        val apart = ArrayList<Long>()
        for (i in 0..8) {
            val p = (if (i % 2 == 0) film("/a/index.m3u8") else film("/x/film.narrow.ts", Form.FILE)).copy(tag = "$i")
            val pressed = SystemClock.elapsedRealtime()
            main { player.play(p, pressed) }
            val s = until("$i plays") { it.tag == p.tag && it.phase == Phase.PLAYING && it.picture.shown > 5 }
            val ratio = if (i % 2 == 0) 16f / 9 else 4f / 3
            assertEquals(ratio, s.picture.ratio, 0.01f)
            assertEquals(ratio, player.frame.surface.let { it.width.toFloat() / it.height }, 0.01f)
            val letGo = (pressed + s.times.picture - 2) * 1_000_000 + System.nanoTime() - SystemClock.elapsedRealtimeNanos()
            val (pictures, windows) = shown()
            org.junit.Assume.assumeTrue("this box does not say when something was seen", pictures.isNotEmpty() && windows.isNotEmpty())
            val first = pictures.first { it.second >= letGo }.second // it was due before it had to wait
            if (i > 0) apart += windows.map { (it.second - first) / 1_000_000 }.minByOrNull { kotlin.math.abs(it) }!!
        }
        assertTrue("milliseconds from the picture to its frame: $apart", apart.count { it in -8..8 } >= 3)
    }

    @Test
    fun aPictureWaitsForItsFrameNoLongerThanItMust() {
        play(film("/a/index.m3u8"))
        until("it plays") { it.phase == Phase.PLAYING }
        main { player.stop(keepPicture = true) }
        fun ms(what: () -> Unit) = System.nanoTime().let { what(); (System.nanoTime() - it) / 1e6 }
        val wide = Proportions(1920, 1080)
        val narrow = Proportions(720, 576, 16f / 15)
        val due = System.nanoTime() + 60_000_000
        player.frame.await(narrow, due)
        assertTrue("the ones before it are still to be seen", due - System.nanoTime() <= 25_000_000)
        main { }
        assertEquals(4f / 3, player.frame.surface.let { it.width.toFloat() / it.height }, 0.01f)
        // Now with a main thread that has something else to do.
        val begun = CountDownLatch(1)
        val busy = CountDownLatch(1)
        android.os.Handler(android.os.Looper.getMainLooper()).post { begun.countDown(); busy.await(5, TimeUnit.SECONDS) }
        assertTrue(begun.await(5, TimeUnit.SECONDS))
        val same = ms { player.frame.await(Proportions(768, 576), System.nanoTime()) }
        val other = ms { player.frame.await(wide, System.nanoTime()) }
        busy.countDown()
        assertTrue("the same shape waits for nobody: $same", same < 50)
        assertTrue("and nothing waits for long: $other", other in 90.0..400.0)
        until("the frame follows all the same") { player.frame.surface.let { it.width * 9 / 16 == it.height } }
    }

    @Test
    fun itLetsGoWhenNobodySeesIt() {
        val p = film("/a/index.m3u8")
        play(p)
        val was = until("it plays") { it.phase == Phase.PLAYING && it.at > 1 }
        main { stage.moveTaskToBack(true) }
        val gone = until("it is let go") { it.phase == Phase.IDLE }
        assertTrue("the place is known", gone.at >= was.at)
        runner.targetContext.startActivity(Intent(runner.targetContext, Stage::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        until("it is back") { stage.hasWindowFocus() }
        play(p.copy(start = Start.Second(5.0)))
        assertTrue(runs(p).at >= 5)
    }

    @Test
    fun itGoesOnInACornerOfTheScreen() {
        org.junit.Assume.assumeTrue("this box has no picture in picture", player.canCorner)
        val p = film("/a/index.m3u8")
        play(p)
        runs(p)
        main { assertTrue(player.corner()) }
        until("it is in the corner and plays") { stage.isInPictureInPictureMode && it.phase == Phase.PLAYING }
        val from = now.picture.shown
        look("corner")
        until("new pictures come") { it.phase == Phase.PLAYING && it.picture.shown > from + 5 }
        // Somebody closes the corner: the task goes away behind the home screen.
        main { stage.moveTaskToBack(true) }
        until("then it is let go", 10) { it.phase == Phase.IDLE }
    }

    @Test
    fun sixChannelsBecomeTwoOnlyWhenAsked() {
        val knobs = Knobs()
        val six = AudioProcessor.AudioFormat(48000, 6, C.ENCODING_PCM_16BIT)
        val stereo = Stereo(knobs)
        stereo.configure(six)
        stereo.flush(AudioProcessor.StreamMetadata.DEFAULT)
        assertFalse("nothing to do", stereo.isActive)
        knobs.out = SoundOut.STEREO
        assertEquals(2, stereo.configure(six).channelCount)
        stereo.flush(AudioProcessor.StreamMetadata.DEFAULT)
        assertTrue(stereo.isActive)
        val one = ByteBuffer.allocateDirect(12).order(ByteOrder.nativeOrder())
        shortArrayOf(1000, 0, 1000, 9000, 0, 1000).forEach { one.putShort(it) }
        one.flip()
        stereo.queueInput(one)
        val out = stereo.output
        assertEquals("front and voices", 1120.0, out.short.toDouble(), 2.0)
        assertEquals("voices and behind", 840.0, out.short.toDouble(), 2.0)
        assertNotNull(Abilities.of(stage))
    }
}
