package tallylamp.core.guide

import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.wire.FlagLive
import tallylamp.core.wire.FlagNew

class GuideWordsTest {
    private val twelve = GuideWords(ZoneId.of("UTC"), h24 = false)
    private val whole = GuideWords(ZoneId.of("UTC"), h24 = true)
    private val now = at("20:10")

    @Test
    fun `times as the web app writes them`() {
        assertEquals("12:05 AM", twelve.time(at("00:05")))
        assertEquals("12:00 PM", twelve.time(at("12:00")))
        assertEquals("8:00 to 9:30 PM", twelve.range(at("20:00"), at("21:30")))
        assertEquals("11:30 AM to 1:00 PM", twelve.range(at("11:30"), at("13:00")))
        assertEquals("20:00 to 21:30", whole.range(at("20:00"), at("21:30")))
        assertEquals("08:05", whole.time(at("08:05")))
    }

    @Test
    fun `days in words`() {
        assertEquals("Sat Dec 26", twelve.date(now))
        for ((t, day) in listOf("23:59" to "Today", "1 00:00" to "Tomorrow", "-1 12:00" to "Yesterday", "3 09:00" to "Tuesday", "7 09:00" to "Sat Jan 2", "-2 09:00" to "Thu Dec 24")) assertEquals(day, twelve.day(at(t), now))
        assertEquals("Tomorrow, 8:00 to 9:00 PM", twelve.whenOf(at("1 20:00"), at("1 21:00"), now))
        assertEquals("8:00 to 9:00 PM", twelve.whenOf(at("20:00"), at("21:00"), now))
    }

    @Test
    fun `how long there still is`() {
        assertEquals("50 min left", GuideWords.left(at("20:00"), at("21:00"), now))
        assertEquals("in 1 h 20 min", GuideWords.left(at("21:30"), at("22:00"), now))
        assertEquals("over", "", GuideWords.left(at("18:00"), at("19:00"), now))
        assertEquals("New, S4 E66, The boat", GuideWords.facts(Program(0, 1, "x", "The boat", "S4 E66", flags = FlagNew)))
        assertEquals("Live", GuideWords.flag(FlagNew or FlagLive))
    }
}
