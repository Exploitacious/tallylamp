package tallylamp.core.watch

import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.wire.Subtitle
import tallylamp.core.wire.SubtitleOffer
import tallylamp.core.wire.SubtitleOffers
import tallylamp.core.words.Say

class SubtitlesTest {
    private val say = Say(h24 = false, zone = ZoneId.of("UTC"))

    @Test
    fun `what helps to choose stands first`() {
        val o = SubtitleOffer("7", "en", "The.Harbor.1080p.WEB", 12034, hearing = true, match = true, fps = 23.976)
        assertEquals("English, made for this very file, for the hard of hearing, for 23.98 pictures a second, 12,034 downloads", SubtitleWords.of(o))
        assertEquals("German, translated by a machine, 1 download", SubtitleWords.of(SubtitleOffer("8", "de", "x", 1, machine = true, ai = true)))
        assertEquals("The Harbor 1080p WEB", SubtitleWords.named(o.release))
        assertEquals("a name with spaces is left alone", "Der Film.de", SubtitleWords.named("Der Film.de"))
    }

    @Test
    fun `one that is here`() {
        assertEquals("Der Film.de, from a file", SubtitleWords.of(Subtitle(1, "de", "Der Film.de", 800)))
        assertEquals("From OpenSubtitles, 1.5 s later", SubtitleWords.of(Subtitle(1, "", "Der Film.de", 800, shift = 1500, online = true)))
        assertEquals("X, translated by a machine, from a file, 0.5 s sooner", SubtitleWords.of(Subtitle(1, "fr", "X", 800, shift = -500, machine = true)))
    }

    @Test
    fun `what is left of the day`() {
        val now = 1_798_000_000L // December 23, 2026, 1:46 AM
        assertEquals("", SubtitleWords.left(SubtitleOffers(), say, now))
        assertEquals("18 of 20 downloads left today", SubtitleWords.left(SubtitleOffers(left = 18, allowed = 20), say, now))
        assertEquals("1 download left today", SubtitleWords.left(SubtitleOffers(left = 1), say, now))
        assertEquals("No downloads left today. New ones ${Say.midway(say.time(now + 7200, now))}", SubtitleWords.left(SubtitleOffers(left = 0, allowed = 20, reset = now + 7200), say, now))
    }
}
