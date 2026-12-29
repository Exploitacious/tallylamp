package tallylamp.tv.watch

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.tune.Place
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.Quality
import tallylamp.core.wire.Session
import tallylamp.player.PlayerState
import tallylamp.player.ScreenMode
import tallylamp.player.Times

/** The playback statistics, as somebody reads them out to whoever helps. */
class StatisticsTest {
    private val channel = Card("c:a", "channel", "A")
    private val live = LiveInfo(windowStart = 0, edge = 100)
    private val on = Session("1", channel.key, "channel", "hls", "", channel, 0.0, live = live, quality = Quality(measured = true, width = 1920, height = 1080, kbps = 8200), path = "")

    private fun lines(behind: Int, p: PlayerState) = factLines(TunerState(card = channel, session = on, place = Place(at = 100.0 - behind, edge = 100.0, live = live)), p, 0).toMap()

    @Test
    fun `one second behind is one second`() {
        assertEquals("3.6\u00a0seconds, 1\u00a0second behind live", lines(1, PlayerState(ahead = 3.6))["Buffered"])
        assertEquals("2.5\u00a0seconds, 4\u00a0seconds behind live", lines(4, PlayerState(ahead = 2.5))["Buffered"])
    }

    /** With large words a line ends anywhere there is a space. */
    @Test
    fun `no number is parted from its unit`() {
        val l = lines(1, PlayerState(times = Times(picture = 3227, sound = 39020), screen = ScreenMode(1, 1920, 1080, 60f)))
        assertEquals("video 3227\u00a0ms, audio 39020\u00a0ms", l["Startup times"])
        assertEquals("1920 x 1080, 60\u00a0Hz", l["Display"])
        assertEquals("1920 x 1080, 8.2\u00a0Mbps", l["Source video"])
        assertEquals("0 of 0, 0 in the last 10\u00a0seconds", l["Dropped frames"])
    }
}
