package tallylamp.core.words

import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.guide.Program
import tallylamp.core.guide.facts
import tallylamp.core.wire.FlagLive
import tallylamp.core.wire.FlagNew

internal val ROOM: ZoneId = ZoneId.of("America/New_York")

/** Saturday, December 26 2026, in the living room. */
internal fun at(hour: Int, minute: Int = 0, day: Int = 26): Long = ZonedDateTime.of(2026, 12, day, hour, minute, 0, 0, ROOM).toEpochSecond()

class SayTest {
    private val say = Say(zone = ROOM)
    private val now = at(19, 0)

    @Test
    fun timesAreSaidTheWayPeopleSayThem() {
        assertEquals("8:30 PM", say.clock(at(20, 30)))
        assertEquals("20:30", Say(h24 = true, zone = ROOM).clock(at(20, 30)))
        assertEquals("12:05 AM", say.clock(at(0, 5)))
        assertEquals("12:00 PM", say.clock(at(12)))
        assertEquals("8 PM", say.hour(at(20)))
        assertEquals("8:00 to 9:30 PM", say.range(at(20), at(21, 30)))
        assertEquals("11:00 AM to 1:00 PM", say.range(at(11), at(13)))
        assertEquals("20:00 to 21:30", Say(h24 = true, zone = ROOM).range(at(20), at(21, 30)))
        // Something that was over within its minute has one time, and not the same one twice.
        assertEquals("4:18 AM", say.range(at(4, 18), at(4, 18) + 40))
        assertEquals("4:18 to 4:19 AM", say.range(at(4, 18) + 40, at(4, 19) + 5))
        assertEquals("8:00:07 PM", say.exact(at(20) + 7))
        assertEquals("20:00:07", Say(h24 = true, zone = ROOM).exact(at(20) + 7))
        assertEquals("7:30 AM", say.ofDay(7 * 60 + 30))
    }

    @Test
    fun aDayIsOneOnTheWallAndNotTwentyFourHours() {
        assertEquals("Tomorrow", say.day(at(0, 30, day = 27), at(23, 50)))
        assertEquals("Yesterday 11:00 PM", say.time(at(23, 0, day = 25), at(0, 10)))
        assertEquals("Wednesday", say.day(at(9, 0, day = 30), now))
        assertEquals("Mon Dec 7", say.day(at(9, 0, day = 7), now))
        assertEquals("Sat Dec 26", say.shortDate(now))
        assertEquals("Tomorrow, 8:00 to 9:00 PM", say.whenOf(at(20, 0, day = 27), at(21, 0, day = 27), now))
        assertEquals("8:00 to 9:00 PM", say.whenOf(at(20), at(21), now))
        assertEquals("tomorrow at 7:00 AM", say.at(at(7, 0, day = 27), now))
        assertEquals("Dec 27, 2026", say.full(at(7, 0, day = 27)))
        assertEquals("2 hours ago", say.ago(now - 7200, now))
    }

    @Test
    fun aroundNowItIsMinutesAndLaterATime() {
        assertEquals("In 42 minutes", say.around(at(19, 42), now))
        assertEquals("Starting now", say.around(now + 20, now))
        assertEquals("Started 25 minutes ago", say.around(at(18, 35), now))
        assertEquals("9:00 PM", say.around(at(21), now))
        assertEquals("50 minutes left", Say.left(at(18, 30), at(19, 50), now))
        assertEquals("in 1 hour 20 minutes", Say.left(at(20, 20), at(21), now))
        assertEquals("over", "", Say.left(at(17), at(18), now))
    }

    @Test
    fun lengthsPlacesAndNumbers() {
        assertEquals("42 minutes left", Say.left(42 * 60))
        assertEquals("1 hour 5 minutes", Say.span(65 * 60))
        assertEquals(listOf("1 minute left", "24 minutes left", "2 hours left", "1 hour 10 minutes left"), listOf(20.0, 1440.0, 7200.0, 4200.0).map { Say.left(it) })
        assertEquals("1:14:22", Say.place(4462.0))
        assertEquals("0:09", Say.place(9.0))
        assertEquals("4:18", Say.place(258.9))
        assertEquals("117,023 movies", Say.many(117_023, "movie"))
        assertEquals("Dec 4, 2019", Say.date("2019-12-04"))
        assertEquals("S2 E4", Say.episode("s:x/2/4"))
        assertEquals("MU", Say.team("Marlow United"))
        assertEquals("LUM", Say.team("Lumberjacks"))
        assertEquals("4.2 GB" to "412 GB", Say.size(4_200_000_000) to Say.size(412_000_000_000))
        assertEquals("1 episode", Say.many(1, "episode"))
    }

    @Test
    fun aGameBelongsToItsHour() {
        assertEquals(at(19), say.slot(at(19, 10)))
        assertEquals("two minutes before eight is eight", at(20), say.slot(at(19, 58)))
    }

    @Test
    fun whatIsKnownOfAnEpisodeAndTheNightsOfAShow() {
        assertEquals("New, S4 E66, The boat", Program(0, 1, "x", "The boat", "S4 E66", flags = FlagNew).facts)
        assertEquals("Live", Say.flag(FlagNew or FlagLive))
        assertEquals("Weekdays", Say.nights(listOf(5, 1, 2, 3, 4)))
        assertEquals("Mon, Wed, Sun", Say.nights(listOf(0, 3, 1)))
        assertEquals("Fridays", Say.nights(listOf(5)))
        assertEquals("Every day", Say.nights(emptyList()))
    }

    /** Seen on a real TV: "Saving to server, 0 %, 2026-12-26T23:14:37-05:00". */
    @Test
    fun aMovieOnItsWaySaysHowLongAndNotAMomentInComputerWords() {
        assertEquals("Saving to server, 25%, about 1 hour 57 minutes left", Say.coming(1, 4, "2026-12-26T23:14:37-05:00", at(21, 18)))
        assertEquals("Saving to server, 25%, about 1 hour 57 minutes left", Say.coming(1, 4, "2026-12-27T04:14:37Z", at(21, 18)))
        for (eta in listOf("", "0001-01-01T00:00:00Z", "2026-12-26T21:17:00-05:00", "soon")) assertEquals("Saving to server, 0%", Say.coming(0, 9, eta, at(21, 18)))
    }

    @Test
    fun `a recording that goes by its channel is told by its day and hour wherever it is named`() {
        val says = Say(zone = java.time.ZoneId.of("GMT"))
        val now = java.time.Instant.parse("2026-12-26T12:00:00Z").epochSecond
        val own = tallylamp.core.wire.Card("r:1", "recording", "Lumen", sub = "Lumen", starts = now + 6 * 3600)
        assertEquals("6:00 PM", says.under(own, now))
        assertEquals("Tomorrow 6:00 PM", says.under(own.copy(starts = own.starts + 86400), now))
        assertEquals("Lumen at 6:00 PM", says.called(own))
        assertEquals("Lumen, tomorrow 6:00 PM", says.beside(own.copy(starts = own.starts + 86400), now))
        // A name somebody typed, also an old one with an hour, stays; so does everything that is no recording.
        for (other in listOf(own.copy(title = "Lumen 6:00 PM"), own.copy(title = "Porch Light"), own.copy(kind = "channel"), own.copy(starts = 0))) {
            assertEquals(other.title, says.called(other))
            assertEquals(other.sub, says.under(other, now))
        }
        assertEquals("S1 E2  Keys", says.beside(tallylamp.core.wire.Card("s:x/1/2", "episode", "Show", sub = "Keys"), now))
    }
}
