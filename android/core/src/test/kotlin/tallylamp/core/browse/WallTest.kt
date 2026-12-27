package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Browse
import tallylamp.core.wire.Facet
import tallylamp.core.wire.Jump

class WallTest {
    private val genres = listOf(Facet("sci-fi", "Sci-Fi", 40), Facet("crime", "Crime", 9))

    @Test
    fun theHeadingIsOneHonestSentence() {
        fun says(total: Int?, f: Filters, mine: List<String> = emptyList()) = WallWords.heading(Kind.FILMS, total, f, genres, mine)
        assertEquals("117,023 movies", says(117_023, Filters()))
        assertEquals("42 crime movies from the 1970s in English, rated 8 and up", says(42, Filters(mapOf("genre" to "crime", "decade" to "1970", "lang" to "en", "rating" to "8"))))
        assertEquals("1 movie, in 4K HDR, not watched yet", says(1, Filters(mapOf("uhd" to "1", "hdr" to "1", "unseen" to "1"))))
        assertEquals("No movies in any language", says(0, Filters(mapOf("lang" to "any"))))
        assertEquals("before the answer it promises nothing", "Movies in English or Spanish", says(null, Filters(), listOf("en", "es")))
    }

    @Test
    fun theDoorBehindAShelfLeadsToItsWall() {
        assertEquals(Kind.FILMS to Filters(mapOf("genre" to "sci-fi")), Filters.path("/movies/all?genre=sci-fi"))
        assertEquals("new is what holds anyway", Kind.SHOWS to Filters(), Filters.path("/shows/all?sort=new"))
        assertEquals("what it does not know is no filter", Kind.FILMS to Filters(mapOf("collection" to "Rainy days")), Filters.path("/movies/all?collection=Rainy+days&x=1"))
        assertNull(Filters.path("/guide/fav"))
    }

    @Test
    fun aFilterTurnsOnAndOffAndTheSortStays() {
        val f = Filters().with(Sort.TITLE).turned(Narrow.UHD).with(Narrow.GENRE, "crime")
        assertEquals(listOf(Narrow.GENRE, Narrow.UHD), f.active)
        assertEquals(mapOf("sort" to "title"), f.cleared.on)
        assertEquals("back to nothing is the same wall as before", Filters(), f.cleared.with(Sort.NEW))
        assertTrue(!f.turned(Narrow.UHD).has(Narrow.UHD))
    }

    @Test
    fun whatIsKnownOfTheFilesIsSaidAsLongAsItIsNotAll() {
        val page = Browse(10, 0, of = 5000, known = 1200)
        assertEquals("", WallWords.known(Kind.FILMS, page, Filters()))
        assertEquals("Video and audio are checked for 1,200 of 5,000 movies so far. There may be more among the others.", WallWords.known(Kind.FILMS, page, Filters(mapOf("hdr" to "1"))))
        assertEquals("", WallWords.known(Kind.FILMS, page.copy(known = 5000), Filters(mapOf("hdr" to "1"))))
        assertEquals("214 left out: no English audio or subtitles", WallWords.held(214, "read", listOf("en")))
    }

    @Test
    fun everyOrderHasADialWhoseLastMarkIsNearTheEnd() {
        val letters = Browse(900, 0, jumps = listOf(Jump("#", 0), Jump("A", 12), Jump("B", 200)))
        assertEquals(listOf("#", "A", "B"), Dial.marks(letters, 900).map { it.name })
        assertEquals(1, Dial.of(Dial.marks(letters, 900), 199))

        val years = Browse(9000, 0, jumps = (0 until 90).map { Jump("${2026 - it}", it * 100) })
        val some = Dial.marks(years, 9000)
        assertTrue("as many as can be read below each other: ${some.size}", some.size <= 24)
        assertEquals("the first and the last stay", listOf("2026", "1937"), listOf(some.first().name, some.last().name))

        val steps = Dial.marks(Browse(117_000, 0), 117_000)
        assertEquals(12, steps.size)
        assertEquals("Top", steps.first().name)
        assertTrue("${steps.last()}", steps.last().at > 100_000)
        assertEquals("a wall that fits on two screens needs none", emptyList<Mark>(), Dial.marks(Browse(40, 0), 40))
    }
}
