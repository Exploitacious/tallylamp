package tallylamp.core.display

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

private const val F23 = 23.976025f
private const val F24 = 24.000002f
private const val F25 = 25f
private const val F29 = 29.97003f
private const val F30 = 30.000002f
private const val F50 = 50f
private const val F59 = 59.94006f
private const val F60 = 60.000004f

/** The modes the house's Shield offers on its television. */
object Shield {
    private val rates = listOf(F23, F24, F25, F29, F30, F50, F59, F60)
    val modes: List<DisplayMode> = buildList {
        fun add(width: Int, height: Int, rates: List<Float>) = rates.forEach { add(DisplayMode(size + 1, width, height, it)) }
        add(3840, 2160, rates)
        add(1920, 1080, rates + 120.00001f)
        add(1280, 720, listOf(F50, F59, F60))
        add(720, 480, listOf(F60))
    }

    fun mode(height: Int, refresh: Float) = modes.first { it.height == height && it.refresh == refresh }
}

private fun hd(fps: Float, interlaced: Boolean = false) = VideoFormat(1920, 1080, fps, interlaced)

class ModesTest {
    private val home = Shield.mode(2160, F59)

    @Test
    fun `the rate a video is shown at`() {
        data class Case(val video: VideoFormat, val rate: Float)
        listOf(
            Case(hd(23.976f), 24000f / 1001),
            Case(hd(23.98f), 24000f / 1001),
            Case(hd(24f), 24f),
            Case(hd(25f), 25f),
            Case(hd(29.97f), 30000f / 1001),
            Case(hd(30f), 30f),
            Case(hd(50f), 50f),
            Case(hd(59.94f), 60000f / 1001),
            Case(hd(60f), 60f),
            Case(hd(25f, interlaced = true), 50f),
            Case(hd(29.97f, interlaced = true), 60000f / 1001),
            Case(hd(50f, interlaced = true), 50f), // already fields
            Case(hd(0f), 0f),
            Case(hd(-1f), 0f),
            Case(hd(Float.NaN), 0f),
            Case(hd(15f), 15f),
        ).forEach { assertEquals("${it.video}", it.rate, rateOf(it.video), 0.0001f) }
    }

    @Test
    fun `the mode for a video, the size staying`() {
        data class Case(val video: VideoFormat, val from: Float, val to: Float)
        listOf(
            Case(hd(23.976f), F59, F23),
            Case(hd(24f), F59, F24),
            Case(hd(25f), F59, F50),
            Case(hd(25f, interlaced = true), F59, F50),
            Case(hd(50f), F59, F50),
            Case(hd(29.97f), F50, F59),
            Case(hd(29.97f, interlaced = true), F50, F59),
            Case(hd(59.94f), F50, F59),
            Case(hd(30f), F50, F60),
            Case(hd(60f), F50, F60),
            // Inside one family nothing moves.
            Case(hd(29.97f), F59, F59),
            Case(hd(59.94f), F59, F59),
            Case(hd(29.97f), F29, F29),
            Case(hd(25f), F50, F50),
            Case(hd(25f), F25, F25),
            Case(hd(30f), F60, F60),
            Case(hd(23.976f), F23, F23),
            // Half the rate is not the rate.
            Case(hd(50f), F25, F50),
            Case(hd(59.94f), F29, F59),
            // A tenth of a percent apart is another family.
            Case(hd(60f), F59, F60),
            Case(hd(59.94f), F60, F59),
            Case(hd(24f), F23, F24),
            // Nothing is known, or the screen has nothing for it.
            Case(hd(0f), F59, F59),
            Case(hd(15f), F59, F30),
            Case(hd(48f), F59, F59),
        ).forEach {
            val from = Shield.mode(2160, it.from)
            val got = modeFor(Shield.modes, from, from, it.video, resolution = false)
            assertEquals("${it.video} from ${it.from}", Shield.mode(2160, it.to), got)
        }
    }

    @Test
    fun `the size follows the video only when asked`() {
        data class Case(val video: VideoFormat, val height: Int, val refresh: Float)
        listOf(
            Case(VideoFormat(1920, 1080, 25f), 1080, F50),
            Case(VideoFormat(3840, 2160, 23.976f), 2160, F23),
            Case(VideoFormat(1440, 1080, 29.97f, interlaced = true), 1080, F59),
            Case(VideoFormat(1280, 720, 50f), 720, F50),
            // 720p has no film rates: the next size up does.
            Case(VideoFormat(1280, 720, 23.976f), 1080, F23),
            Case(VideoFormat(720, 480, 60f), 480, F60),
            Case(VideoFormat(720, 480, 29.97f), 720, F59),
            Case(VideoFormat(720, 576, 25f), 720, F50),
            // Larger than the screen: its largest.
            Case(VideoFormat(7680, 4320, 50f), 2160, F50),
            // The size is not known: it stays.
            Case(VideoFormat(0, 0, 50f), 2160, F50),
        ).forEach {
            val got = modeFor(Shield.modes, home, home, it.video, resolution = true)
            assertEquals("${it.video}", Shield.mode(it.height, it.refresh), got)
        }
        assertEquals(Shield.mode(2160, F50), modeFor(Shield.modes, home, home, VideoFormat(1280, 720, 50f), resolution = false))
    }

    @Test
    fun `a screen without the rate is left alone`() {
        val only60 = listOf(DisplayMode(1, 1920, 1080, F60))
        assertEquals(only60[0], modeFor(only60, only60[0], only60[0], hd(50f), resolution = false))
        assertEquals(only60[0], modeFor(only60, only60[0], only60[0], hd(23.976f), resolution = true))
    }

    // ---- when ----

    private fun switcher(matching: Matching, only50And60: Boolean = false) =
        ModeSwitcher(Shield.modes, home, MatchSettings(matching, only50And60 = only50And60, settleMillis = 1_500))

    @Test
    fun `a film is matched at once and left again when it stops`() {
        val switcher = switcher(Matching.FILMS)
        switcher.tuned("film", Content.FILM, 0)
        assertNull("not read yet", switcher.due(0))
        switcher.format(hd(23.976f), 300)
        assertEquals(300L, switcher.deadline())
        assertEquals(Shield.mode(2160, F23), switcher.due(300))
        assertNull("said once", switcher.due(400))
        switcher.stopped(10_000)
        assertEquals(home, switcher.due(10_000))
    }

    @Test
    fun `a channel is matched after it has been on a while`() {
        val switcher = switcher(Matching.ALWAYS)
        switcher.tuned("c:1", Content.CHANNEL, 0)
        switcher.format(hd(25f), 400)
        assertNull(switcher.due(1_499))
        assertEquals(1_500L, switcher.deadline())
        assertEquals(Shield.mode(2160, F50), switcher.due(1_500))
        // A format read late, after the wait, is followed at once.
        switcher.tuned("c:2", Content.CHANNEL, 10_000)
        assertNull("nothing read yet: stays", switcher.due(11_500))
        switcher.format(hd(59.94f), 13_000)
        assertEquals(Shield.mode(2160, F59), switcher.due(13_000))
    }

    @Test
    fun `surfing switches nothing`() {
        val switcher = switcher(Matching.ALWAYS)
        listOf(hd(25f), hd(59.94f), hd(25f), hd(23.976f)).forEachIndexed { i, video ->
            val at = i * 1_000L
            switcher.tuned("c:$i", Content.CHANNEL, at)
            switcher.format(video, at + 300)
            assertNull("zap $i", switcher.due(at + 999))
        }
        assertEquals(Shield.mode(2160, F23), switcher.due(4_500))
    }

    @Test
    fun `the same channel told again does not wait again`() {
        val switcher = switcher(Matching.ALWAYS)
        switcher.tuned("c:1", Content.CHANNEL, 0)
        switcher.format(hd(25f), 100)
        switcher.tuned("c:1", Content.CHANNEL, 1_400)
        switcher.format(hd(25f), 1_450)
        assertEquals(Shield.mode(2160, F50), switcher.due(1_500))
    }

    @Test
    fun `off, films only and always`() {
        data class Case(val matching: Matching, val content: Content, val switches: Boolean)
        listOf(
            Case(Matching.OFF, Content.FILM, false),
            Case(Matching.OFF, Content.CHANNEL, false),
            Case(Matching.FILMS, Content.FILM, true),
            Case(Matching.FILMS, Content.CHANNEL, false),
            Case(Matching.ALWAYS, Content.FILM, true),
            Case(Matching.ALWAYS, Content.CHANNEL, true),
        ).forEach {
            val switcher = switcher(it.matching)
            switcher.tuned("x", it.content, 0)
            switcher.format(hd(25f), 0)
            assertEquals("$it", if (it.switches) Shield.mode(2160, F50) else null, switcher.due(2_000))
        }
    }

    @Test
    fun `with films only, a channel after a film gets the home mode back`() {
        val switcher = switcher(Matching.FILMS)
        switcher.tuned("film", Content.FILM, 0)
        switcher.format(hd(23.976f), 0)
        switcher.due(0)
        switcher.tuned("c:1", Content.CHANNEL, 5_000)
        assertNull(switcher.due(5_100))
        assertEquals(home, switcher.due(6_500))
    }

    @Test
    fun `film rates can be left to the screen`() {
        val switcher = switcher(Matching.ALWAYS, only50And60 = true)
        switcher.tuned("film", Content.FILM, 0)
        switcher.format(hd(23.976f), 0)
        assertNull(switcher.due(0))
        switcher.tuned("c:1", Content.CHANNEL, 1_000)
        switcher.format(hd(25f), 1_000)
        assertEquals(Shield.mode(2160, F50), switcher.due(2_500))
        switcher.tuned("film 2", Content.FILM, 5_000)
        switcher.format(hd(24f), 5_000)
        assertEquals("back to home for it", home, switcher.due(5_000))
    }

    @Test
    fun `a changed setting takes effect on what plays`() {
        val switcher = switcher(Matching.FILMS)
        switcher.tuned("film", Content.FILM, 0)
        switcher.format(hd(25f), 0)
        switcher.due(0)
        switcher.change(MatchSettings(Matching.OFF), 5_000)
        assertEquals(home, switcher.due(5_000))
        switcher.change(MatchSettings(Matching.ALWAYS), 6_000)
        assertEquals(Shield.mode(2160, F50), switcher.due(6_000))
    }

    @Test
    fun `a late report of an earlier switch does not become home`() {
        val switcher = switcher(Matching.FILMS)
        switcher.tuned("film", Content.FILM, 0)
        switcher.format(hd(23.976f), 0)
        val matched = switcher.due(0)!!
        switcher.stopped(100)
        assertEquals(home, switcher.due(100))
        switcher.shown(matched)
        assertEquals(home, switcher.home)
        // And what the screen says it runs is what the next decision starts from: home is asked for again.
        switcher.stopped(200)
        assertEquals(home, switcher.due(200))
    }

    @Test
    fun `home follows the system settings`() {
        val switcher = switcher(Matching.ALWAYS)
        val other = Shield.mode(1080, F60)
        switcher.homeIs(other)
        switcher.shown(other)
        switcher.tuned("film", Content.FILM, 0)
        switcher.format(hd(25f), 0)
        assertEquals(Shield.mode(1080, F50), switcher.due(0))
        switcher.stopped(100)
        assertEquals(other, switcher.due(100))
    }
}
