package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import tallylamp.core.words.ROOM
import tallylamp.core.words.Say
import tallylamp.core.words.at
import tallylamp.core.wire.Card
import tallylamp.core.wire.EpisodeLine
import tallylamp.core.wire.Progress
import tallylamp.core.wire.Season
import tallylamp.core.wire.Target
import tallylamp.core.wire.Title
import tallylamp.core.wire.TitlePage

class EpisodesTest {
    private fun episode(s: Int, n: Int, seen: Boolean = false) = EpisodeLine("s:x/$s/$n", s, n, added = "", seen = seen)
    private fun season(s: Int, count: Int, seen: Int = 0) = Season(s, name = "", episodes = (1..count).map { episode(s, it, it <= seen) })
    private fun page(vararg seasons: Season, resume: Card? = null) =
        TitlePage(Card("s:x", "show", "Harbor Lights"), Title("s:x", "show", "Harbor Lights", added = ""), seasons = seasons.toList(), resume = resume)
    private val asIs = { _: String, was: Boolean -> was }

    @Test
    fun theBigButtonSaysWhatWillHappen() {
        fun film(progress: Progress? = null, seen: Boolean = false) = TitlePage(Card("m:a", "film", "A", progress = progress, seen = seen), Title("m:a", "film", "A", added = ""))
        assertEquals("Play", Episodes.primary(film(), asIs)?.label)
        assertEquals("Resume, 1:14:22", Episodes.primary(film(Progress(4462.0, 7000.0, 0)), asIs)?.label)
        assertEquals("Watch again", Episodes.primary(film(seen = true), asIs)?.label)

        assertNull("its episodes are not here yet", Episodes.primary(page(), asIs))
        assertEquals("the specials are no beginning", "Play S1 E1", Episodes.primary(page(season(0, 2), season(1, 3)), asIs)?.label)
        val next = Card("s:x/1/2", "episode", "Harbor Lights", progress = Progress(640.0, 2700.0, 0))
        val resume = Episodes.primary(page(season(1, 3, seen = 1), resume = next), asIs)!!
        assertEquals("Resume S1 E2, 34 minutes left", resume.label)
        assertEquals("s:x/1/2", resume.episode)
        val over = Episodes.primary(page(season(1, 2, seen = 2), season(0, 1)), asIs)!!
        assertEquals("Watch again from S1 E1", over.label)
        assertEquals("from its start", Target("s:x/1/1", at = 0.0), over.target)
    }

    @Test
    fun aPageOpensAtTheSeasonOfTheNextEpisode() {
        val all = listOf(season(0, 1), season(2, 3), season(1, 3))
        assertEquals("specials last", listOf(1, 2, 0), Episodes.inOrder(all).map { it.number })
        assertEquals(1, Episodes.opensAt(all, "s:x/2/1"))
        assertEquals(0, Episodes.opensAt(all, null))
        assertEquals("Specials", Episodes.name(all[0]))
    }

    @Test
    fun everythingUpToHereGoesThroughTheSeasonsAndLeavesTheSpecials() {
        val all = listOf(season(0, 2), season(1, 3, seen = 1), season(2, 3))
        assertEquals(listOf("s:x/1/2", "s:x/1/3", "s:x/2/1"), Episodes.upTo(all, "s:x/2/1") { it.seen })
        assertEquals("a special stands alone", listOf("s:x/0/1", "s:x/0/2"), Episodes.upTo(all, "s:x/0/2") { it.seen })
    }

    @Test
    fun theOneBeforeAndTheOneAfter() {
        val all = listOf(season(1, 2), season(2, 2), season(0, 1))
        assertEquals("s:x/2/1", Episodes.beside(all, "s:x/1/2", 1)?.key)
        assertEquals("s:x/1/2", Episodes.beside(all, "s:x/2/1", -1)?.key)
        assertNull(Episodes.beside(all, "s:x/1/1", -1))
        assertNull("no special follows the story", Episodes.beside(all, "s:x/2/2", 1))
    }

    @Test
    fun onlyAnAddressIsATrailer() {
        assertEquals("https://www.youtube.com/watch?v=abcDEF12345", Episodes.trailer("abcDEF12345"))
        assertEquals("https://www.youtube.com/watch?v=x", Episodes.trailer("https://www.youtube.com/watch?v=x"))
        assertNull(Episodes.trailer(""))
        assertNull(Episodes.trailer("javascript:alert(1)"))
    }

    @Test
    fun theWayBackSaysWhoWasThereAndWhen() {
        val say = Say(zone = ROOM)
        val p = Progress(4864.0, 7000.0, at(21, 40), "Kitchen")
        assertEquals("Back to 1:21:04" to "where Kitchen was at 9:40 PM", Episodes.before(p, "Living room", at(22), say))
        assertEquals("where you were yesterday 9:40 PM", Episodes.before(p, "Kitchen", at(9, 0, day = 27), say).second)
    }
}
