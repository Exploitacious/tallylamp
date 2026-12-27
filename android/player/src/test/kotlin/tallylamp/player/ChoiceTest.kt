package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import tallylamp.player.Track.Kind.CAPTIONS
import tallylamp.player.Track.Kind.PICTURE
import tallylamp.player.Track.Kind.SOUND
import tallylamp.player.Track.Kind.SUBTITLES
import tallylamp.player.Track.Kind.SUBTITLE_PICTURES

class ChoiceTest {
    private val film = listOf(
        Track("v", PICTURE),
        Track("en51", SOUND, "eng", codec = "ac3", channels = 6, first = true),
        Track("en2", SOUND, "eng", codec = "aac", channels = 2),
        Track("enad", SOUND, "eng", codec = "aac", channels = 2, described = true),
        Track("de51", SOUND, "deu", codec = "dts", channels = 6, playable = false),
        Track("de2", SOUND, "deu", codec = "ac3", channels = 2),
        Track("sen", SUBTITLES, "eng", codec = "srt"),
        Track("senf", SUBTITLES, "eng", codec = "srt", forced = true),
        Track("sdep", SUBTITLE_PICTURES, "deu", codec = "pgs"),
        Track("sde", SUBTITLES, "deu", codec = "srt", described = true),
    )

    private fun sound(w: Wishes, pick: Pick? = null) = Choice.sound(film, w, pick)?.id
    private fun words(w: Words, spoken: String = "eng", all: List<Track> = film, captions: Boolean = false, off: Boolean = false, pick: Pick? = null) =
        Choice.words(all, Wishes(words = w, captions = captions), spoken, pick, off)?.id

    @Test
    fun `sound goes by language, then by what the file begins with`() {
        assertEquals("en51", sound(Wishes()))
        assertEquals("en51", sound(Wishes(sound = listOf("en"))))
        assertEquals("what cannot be heard here is passed over", "de2", sound(Wishes(sound = listOf("ger", "en"))))
        assertEquals("nothing in Polish", "en51", sound(Wishes(sound = listOf("pl"))))
        assertEquals("en2", sound(Wishes(stereo = true)))
        assertEquals("enad", sound(Wishes(sound = listOf("en"), described = true)))
        assertNull(Choice.sound(film.filter { it.kind != SOUND }, Wishes()))
    }

    @Test
    fun `what was picked by hand stays through a new list`() {
        val pick = Pick("de2", film.first { it.id == "de2" })
        assertEquals("de2", sound(Wishes(), pick))
        val next = listOf(Track("a", SOUND, "en", first = true), Track("b", SOUND, "de"))
        assertEquals("b", Choice.sound(next, Wishes(), pick)?.id)
        assertEquals("a", Choice.sound(next.take(1), Wishes(), pick)?.id)
    }

    @Test
    fun `subtitles in a language, or only when nobody follows the sound`() {
        assertEquals("text before pictures", "sde", words(Words.In(listOf("de"))))
        assertEquals("sen", words(Words.In(listOf("fr", "en"))))
        assertNull(words(Words.In(listOf("en"), foreign = true), spoken = "eng").takeIf { it != "senf" })
        assertEquals("sen", words(Words.In(listOf("en"), foreign = true), spoken = "kor"))
        assertNull("nobody knows what is spoken", words(Words.In(listOf("en"), foreign = true), spoken = ""))
    }

    @Test
    fun `what somebody got for the film goes before what it came with`() {
        val got = Track("beside:7", SUBTITLES, "en", codec = "vtt", beside = true)
        assertEquals("beside:7", words(Words.In(listOf("en")), all = film + got))
        assertEquals("a language of theirs before one that is not", "sde", words(Words.In(listOf("de", "en")), all = film + got))
        assertEquals("by hand it is what they say", "sen", words(Words.In(listOf("en")), all = film + got, pick = Pick("sen", film.first { it.id == "sen" })))
        assertNull(words(Words.In(listOf("en")), all = film + got, off = true))
    }

    @Test
    fun `without subtitles the lines meant for everybody still show`() {
        assertEquals("senf", words(Words.Off, spoken = "en"))
        assertNull(words(Words.Off, spoken = "de"))
        assertNull("off by hand is off", words(Words.Off, spoken = "en", off = true))
        assertNull(words(Words.In(listOf("en")), off = true))
    }

    @Test
    fun `captions of a channel`() {
        val channel = listOf(
            Track("608", CAPTIONS, codec = "cea608", silent = true),
            Track("708", CAPTIONS, codec = "cea708", silent = true),
        )
        assertNull(words(Words.Off, spoken = "", all = channel))
        assertEquals("608", words(Words.Off, spoken = "", all = channel, captions = true))
        assertEquals("they seldom say their language", "608", words(Words.In(listOf("en")), spoken = "", all = channel))
        assertEquals("the one that speaks", "708", words(Words.Off, spoken = "", all = listOf(channel[0], channel[1].copy(silent = false)), captions = true))
        val two = listOf(Track("1", CAPTIONS, "eng", codec = "cea708"), Track("2", CAPTIONS, "spa", codec = "cea708"))
        assertEquals("2", words(Words.In(listOf("es")), all = two))
    }

    @Test
    fun `captions change over once, when the chosen kind says nothing`() {
        val old = Track("608", CAPTIONS, codec = "cea608", chosen = true, silent = true)
        val new = Track("708", CAPTIONS, codec = "cea708", silent = true)
        val turn = Turn()
        assertEquals(false, turn.look(0, listOf(old, new)))
        assertEquals("the other one is only first", false, turn.look(1000, listOf(old, new.copy(silent = false))))
        assertEquals(false, turn.look(2000, listOf(old.copy(silent = false), new.copy(silent = false))))
        assertEquals("the count begins anew", false, turn.look(5100, listOf(old, new.copy(silent = false))))
        assertEquals(true, turn.look(9100, listOf(old, new.copy(silent = false))))
        assertEquals("nobody wants captions", false, turn.look(20_000, listOf(old.copy(chosen = false), new.copy(silent = false))))
    }

    @Test
    fun `a language is one however it is written`() {
        for ((a, b) in listOf("en" to "eng", "de" to "ger", "deu" to "ger", "fre" to "fr", "pt-BR" to "por", "ZH" to "chi", "cs" to "cze")) assertEquals("$a $b", Tongues.key(a), Tongues.key(b))
        for (none in listOf("", "und", "zxx", null, "x")) assertEquals("", Tongues.key(none))
        assertEquals(false, Tongues.same("und", "und"))
    }
}
