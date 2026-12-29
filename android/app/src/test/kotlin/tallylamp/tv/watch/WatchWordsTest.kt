package tallylamp.tv.watch

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.tune.Place
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.Quality
import tallylamp.core.wire.Session
import tallylamp.core.wire.Target
import tallylamp.player.PlayerState
import tallylamp.player.Track
import tallylamp.tv.play.quieter

/** What the sheets over the picture say, and what is sent to another screen. */
class WatchWordsTest {
    private fun track(id: String, kind: Track.Kind = Track.Kind.SUBTITLES, lang: String = "", chosen: Boolean = false, forced: Boolean = false, described: Boolean = false, name: String = "") =
        Track(id, kind, lang, name, chosen = chosen, forced = forced, described = described)

    @Test
    fun `every track of words has a name of its own`() {
        val all = listOf(track("1", lang = "eng", described = true), track("2", lang = "fr", forced = true), track("3"), track("4", Track.Kind.CAPTIONS), track("5", name = "Signs"))
        assertEquals(listOf("English, for the hard of hearing", "French, foreign parts only", "Subtitles 3", "Captions 4", "Signs"), all.mapIndexed { i, t -> wordsName(t, i + 1) })
    }

    @Test
    fun `the button says how things stand`() {
        assertEquals("Off", subtitlesNow(PlayerState(tracks = listOf(track("1", lang = "en"), track("s", Track.Kind.SOUND, chosen = true)))))
        assertEquals("English", subtitlesNow(PlayerState(tracks = listOf(track("1", lang = "en", chosen = true)))))
        assertEquals(listOf("Normal", "1.5x", "2x", "0.75x"), listOf(1f, 1.5f, 2f, 0.75f).map(::speedOf))
    }

    private fun on(key: String, place: Place, target: Target = Target(key)) = TunerState(
        card = Card(key, "channel", "Lumen"), target = target, place = place, session = Session("i", key, "channel", "hls", "", Card(key, "channel", "Lumen"), 0.0, quality = Quality(measured = false), path = ""),
    )

    @Test
    fun `another screen goes on where this one is`() {
        val live = LiveInfo(windowStart = 1000, edge = 5000)
        assertEquals("a channel at now is just that channel", Target("c:lumen"), targetOf(on("c:lumen", Place(at = 4994.0, live = live, edge = 5000.0, atEdge = true))))
        assertEquals("behind now it is that moment", Target("c:lumen", start = 4000), targetOf(on("c:lumen", Place(at = 4000.4, live = live, edge = 5000.0))))
        assertEquals("a film at its second", Target("m:a", at = 81.5), targetOf(on("m:a", Place(at = 81.5, duration = 900.0))))
        assertNull(targetOf(TunerState()))
    }

    @Test
    fun `the sound goes down evenly and all the way`() {
        val steps = (10 downTo 0).map { quieter(it / 10f) }
        assertEquals(0f, steps.first())
        assertEquals("never up again", steps.sortedDescending(), steps)
        assertTrue("${steps.last()}", steps.last() <= -40f)
        assertEquals("half of it is heard as half", -10f, quieter(0.5f), 0.2f)
    }

    @Test
    fun `removing a channel is spoken of only where the row has one`() {
        assertEquals("Up for the timeline, Down for more. Long press OK to remove a channel.", recentsHint(channels = true))
        assertEquals("Up for the timeline, Down for more.", recentsHint(channels = false))
        assertEquals("a child with every button left out has nothing below", "Up for the timeline.", recentsHint(channels = false, more = false))
    }

}
