package tallylamp.tv.play

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Card
import tallylamp.core.wire.Prefs
import tallylamp.core.wire.Quality
import tallylamp.core.wire.Session
import tallylamp.core.wire.Track
import tallylamp.core.wire.TracksChoice
import tallylamp.player.Abilities
import tallylamp.player.ModeChooser.Wanted
import tallylamp.player.Range
import tallylamp.player.ScreenMode
import tallylamp.player.Shape
import tallylamp.player.SoundOut
import tallylamp.player.Words

class ChoosingTest {
    private val none = Settings()
    private val prefs = Prefs(
        theme = "auto", density = "auto", languages = listOf("en", "de"), follow = "read", subtitles = "auto", subtitlesWhen = "foreign", picture = "best", sound = "surround",
        subtitleSize = 125, subtitleBack = "none", autoNext = true, skipBack = 10, skipAhead = 30, resumeLive = true, spoilers = false, clock24 = false, stillHours = 4,
    )
    private fun track(id: Int, lang: String, role: String = "", main: Boolean = false) = Track(id = id, kind = "audio", codec = "ac3", lang = lang, role = role, default = main)
    private fun session(kind: String = "channel", mode: String = "hls", choice: TracksChoice? = null) =
        Session(id = "s", key = "c:a", kind = kind, mode = mode, url = "/m/x/index.m3u8", card = Card("c:a", kind, "A"), start = 0.0, quality = Quality(measured = true), path = "as is", choice = choice)

    // ---- the sound of a channel ----

    private val three = listOf(track(257, "eng", main = true), track(258, "spa"), track(259, "fra"), track(260, "eng", role = "described"))

    @Test
    fun `a channel is heard in its main sound unless that is none of theirs`() {
        assertNull(soundOf(three, "", listOf("en"), described = false))
        assertEquals(259, soundOf(three, "", listOf("nl", "fr"), described = false)?.id)
        assertNull("nobody here speaks any of it", soundOf(three, "", listOf("nl"), described = false))
        assertEquals("picked the last time", 258, soundOf(three, "es", listOf("en"), described = false)?.id)
        assertEquals(260, soundOf(three, "", listOf("en"), described = true)?.id)
        assertNull("what is not said is left alone", soundOf(listOf(track(1, "", main = true), track(2, "spa")), "", listOf("es"), described = false))
        val odd = listOf(track(1, "spa", main = true), track(2, "eng", role = "described"), track(3, "eng"), track(4, "eng", role = "commentary"))
        assertEquals("the plain one of a language, wherever it stands", 3, soundOf(odd, "", listOf("en"), described = false)?.id)
        assertNull(soundOf(emptyList(), "es", listOf("es"), described = false))
    }

    @Test
    fun `which sound it is stands in the address, for channels only`() {
        assertEquals("/m/x/index.m3u8?sound=258", withSound("/m/x/index.m3u8", 258))
        assertEquals("the main one, whichever that is", "/m/x/index.m3u8?sound=1", withSound("/m/x/index.m3u8", null))
        assertEquals("/m/x/index.m3u8?a=b&sound=1", withSound("/m/x/index.m3u8?a=b", null))
        for (kind in listOf("channel", "event", "catchup", "recording")) assertTrue(kind, streams(session(kind)))
        assertFalse(streams(session("film")))
        assertFalse(streams(session("film", mode = "file")))
    }

    // ---- wishes ----

    @Test
    fun `words come by the person's rule, and by what they picked for this show`() {
        val auto = wishesOf(session(), none, prefs)
        assertEquals(listOf("en", "de"), auto.sound)
        assertEquals("only when what is spoken is none of theirs", Words.In(listOf("en"), foreign = true, knows = listOf("en", "de")), auto.words)
        assertEquals(Words.Off, wishesOf(session(), none, prefs.copy(subtitles = "off")).words)
        assertEquals(Words.In(listOf("fr"), foreign = false, knows = listOf("en", "de")), wishesOf(session(), none, prefs.copy(subtitles = "fr", subtitlesWhen = "always")).words)
        val picked = wishesOf(session(choice = TracksChoice(audio = "ja", text = "en")), none, prefs)
        assertEquals(listOf("ja", "en", "de"), picked.sound)
        assertEquals("always, as they asked for them", Words.In(listOf("en")), picked.words)
        val captions = none.with(All.Picture.captions, true)
        assertTrue(wishesOf(session(), captions, prefs).captions)
        assertFalse("turned off for this channel", wishesOf(session(choice = TracksChoice(text = "off")), captions, prefs).captions)
    }

    @Test
    fun `one channel has a shape of its own, and the episodes of a show share theirs`() {
        val s = none.with(All.Picture.shape, PictureShape.ZOOM, "s:harbor-lights").with(All.Picture.soundDelay, -100, "c:a").with(All.Picture.wordsDelay, 500, "s:harbor-lights/1/2")
        assertEquals(Shape.ZOOM, playerSettings(s, prefs, "s:harbor-lights/1/2").shape)
        assertEquals(500, playerSettings(s, prefs, "s:harbor-lights/1/2").wordsOffsetMs)
        assertEquals("the words of the next one are in another file", 0, playerSettings(s, prefs, "s:harbor-lights/1/3").wordsOffsetMs)
        assertEquals(Shape.FIT to -100, playerSettings(s, prefs, "c:a").let { it.shape to it.soundOffsetMs })
        assertEquals("how words look goes with the person", 125, playerSettings(s, prefs, "").look.percent)
    }

    // ---- the television ----

    private val uhd = listOf(ScreenMode(1, 3840, 2160, 59.94006f), ScreenMode(2, 3840, 2160, 23.976025f), ScreenMode(3, 3840, 2160, 50f), ScreenMode(4, 1920, 1080, 59.94006f), ScreenMode(5, 1920, 1080, 23.976025f))

    @Test
    fun `core decides which mode the television should be in`() {
        fun to(rate: Double, live: Boolean, s: Settings = none, now: ScreenMode = uhd[0]) = Modes({ s }, { uhd[0] }).choose(now, uhd, Wanted(rate, live, 1920, 1080))
        assertEquals(uhd[1], to(23.976, live = false))
        assertNull("it shows every picture for the same time already", to(59.94, live = false))
        assertEquals(uhd[2], to(25.0, live = false))
        assertEquals("the size too, when somebody wants the television to do that", uhd[4], to(23.976, live = false, none.with(All.Picture.matchSize, true)))
        assertNull("only what is fast", to(23.976, live = false, none.with(All.Picture.matchOnly, true)))
        assertEquals("and back from where a film had it", uhd[0], to(23.976, live = false, none.with(All.Picture.matchOnly, true), now = uhd[2]))
        assertEquals(uhd[2], to(50.0, live = true, none.with(All.Picture.matchLive, true)))
        assertNull("nobody knows the rate", to(0.0, live = false))
    }

    // ---- what the box can do ----

    private val shield = Abilities(
        pictures = setOf("h264", "hevc", "hevc10", "mpeg2", "vc1", "vp9", "mpeg4"), unpacks = setOf("aac", "mp2"), passes = setOf("ac3", "eac3", "dts", "truehd"), channels = 8,
        ranges = setOf(Range.SDR, Range.HDR10), tallest = 2160, lines = 2160, corner = true, weaves = true,
    )

    @Test
    fun `what is asked for is what is heard here`() {
        val c = capsOf(shield, SoundOut.PASS)
        assertTrue(c.ts && c.mkv && c.interlaced && c.pictures && c.ac3 && c.eac3 && c.dts && c.truehd && c.mp2 && c.hdr && c.hevc10)
        assertFalse(c.av1 || c.dv || c.avc10 || c.nativeHls || c.mse)
        assertEquals(listOf("mpeg2", "vc1", "vp9", "mpeg4"), c.codecs)
        assertEquals(listOf(8, 2160, 2160), listOf(c.channels, c.maxHeight, c.tallest))
        val stereo = capsOf(shield, SoundOut.STEREO)
        assertFalse("the receiver is not given it, and this box cannot unpack it", stereo.ac3 || stereo.dts || stereo.truehd)
        assertEquals(2, stereo.channels)
        assertFalse("a decoder that is a program shows combs", capsOf(shield.copy(weaves = false), SoundOut.PASS).interlaced)
    }
}
