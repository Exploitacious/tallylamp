package tallylamp.core.keep

import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.HouseholdPad
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Series
import tallylamp.core.wire.SeriesRule
import tallylamp.core.words.Say

/** What the forms of a recording and of a rule send, field by field: what was changed is there after opening them again, and what was not is not written. */
class FormsTest {
    private val ny = ZoneId.of("America/New_York")
    private val says = Say(zone = ny)
    private val now = t("2026-03-02T12:00")
    private fun t(text: String) = ZonedDateTime.parse("${text}-05:00[America/New_York]").toEpochSecond()

    private val saved = Recording(
        7, Card("recording:7", "recording", "Quiz"), channel = "c:a", channelName = "Lumen", start = t("2026-03-04T18:00"), stop = t("2026-03-04T19:00"), state = "scheduled", padStart = 2, padStop = 5,
    )

    /** As the house takes a change (internal/keep, Update): an hour of 0 and minutes that are left out stay, and whether it must be had is "no" when it is left out. */
    private fun Recording.takes(w: RecordWrite) = copy(
        start = if (w.start > 0) w.start else start, stop = if (w.stop > 0) w.stop else stop, padStart = w.padStart ?: padStart, padStop = w.padStop ?: padStop, must = w.must == true,
    )

    private val changes = listOf<Pair<String, (OwnTime) -> OwnTime>>(
        "the day" to { it.copy(day = it.day.plusDays(1)) },
        "the start" to { it.copy(from = 20 * 60 + 15) },
        "the duration" to { it.copy(minutes = 90) },
        "starting early" to { it.copy(before = 0) },
        "ending late" to { it.copy(after = 30) },
        "had whoever watches" to { it.copy(must = true) },
    )

    /** Each by itself, each with the next, and all of them. */
    private val mixes = changes.map { listOf(it) } + changes.indices.map { listOf(changes[it], changes[(it + 1) % changes.size]) } + listOf(changes)

    @Test
    fun `what is changed of a recording is there when its form opens again, and nothing else is written`() {
        val first = OwnTime.of(saved, says)
        for (mix in mixes) {
            val what = mix.joinToString(" and ") { it.first }
            val form = mix.fold(first) { f, c -> c.second(f) }
            val write = form.write(says, first, saved)
            assertEquals(what, form, OwnTime.of(saved.takes(write), says))
            assertEquals("$what: the start", mix.any { it.first == "the day" || it.first == "the start" }, write.start > 0)
            assertEquals("$what: the end", mix.any { it.first in listOf("the day", "the start", "the duration") }, write.stop > 0)
            assertEquals("$what: minutes early", mix.any { it.first == "starting early" }, write.padStart != null)
            assertEquals("$what: minutes late", mix.any { it.first == "ending late" }, write.padStop != null)
            // Somebody else has changed it all meanwhile: what was not changed here stays theirs.
            val theirs = saved.copy(start = saved.start + 600, stop = saved.stop + 1200, padStart = 10, padStop = 15, must = true)
            val after = theirs.takes(form.write(says, first, theirs))
            if (mix.none { it.first in listOf("the day", "the start") }) assertEquals("$what: their start", theirs.start, after.start)
            if (mix.none { it.first in listOf("the day", "the start", "the duration") }) assertEquals("$what: their end", theirs.stop, after.stop)
            // The duration that was chosen holds from whenever it begins by now; one that was left alone stays theirs when it is moved here.
            val lasts = if (mix.any { it.first == "the duration" }) form.minutes * 60L else theirs.stop - theirs.start
            assertEquals("$what: how long it is", lasts, after.stop - after.start)
            if (mix.none { it.first == "starting early" }) assertEquals("$what: their minutes early", 10, after.padStart)
            if (mix.none { it.first == "ending late" }) assertEquals("$what: their minutes late", 15, after.padStop)
            assertEquals("$what: whether it must be had", true, after.must)
        }
    }

    private val rule = SeriesRule("c:a", "Porch Light", nights = listOf(3), at = "18:00", minutes = 30, padStart = 2, padStop = 5, keep = "last", keepN = 3)
    private fun series(r: SeriesRule) = Series(4, r.title, channel = r.channel, channelName = "Lumen", card = Card(r.channel, "channel", "Lumen"), rule = r, must = r.must, kept = 0, say = "")

    private val ruled = listOf<Pair<String, (OwnTime) -> OwnTime>>(
        "the channel" to { it.copy(channel = Card("c:b", "channel", "Lumen")) },
        "the name" to { it.copy(name = "Evening quiz") },
        "the start" to { it.copy(from = 20 * 60) },
        "the duration" to { it.copy(minutes = 60) },
        "the days" to { it.copy(nights = setOf(3, 5)) },
        "starting early" to { it.copy(before = null) },
        "ending late" to { it.copy(after = 15) },
        "had whoever watches" to { it.copy(must = true) },
    )

    @Test
    fun `what is changed of a rule by the clock is there when its form opens again, the duration among it`() {
        val had = series(rule)
        val first = OwnTime.of(had, now, says, ny)
        for (mix in ruled.map { listOf(it) } + ruled.indices.map { listOf(ruled[it], ruled[(it + 1) % ruled.size]) } + listOf(ruled)) {
            val what = mix.joinToString(" and ") { it.first }
            val form = mix.fold(first) { f, c -> c.second(f) }
            val sent = had.rule.taking(first.rule(says, ny, now), form.rule(says, ny, now))
            val again = OwnTime.of(series(sent), now, says, ny)
            assertEquals(what, form.copy(channel = again.channel), again)
            assertEquals("$what: the channel", form.channel!!.key, sent.channel)
            // The form has no line for how long episodes stay: they stay as they were.
            assertEquals("$what: how long episodes stay", "last" to 3, sent.keep to sent.keepN)
        }
    }

    @Test
    fun `a rule is changed in what was changed here, and keeps what was set elsewhere meanwhile`() {
        val theirs = rule.copy(at = "21:00", nights = listOf(1), minutes = 45, padStart = 10, keep = "", keepN = 0, every = true, names = listOf("Ada"), must = true)
        assertEquals("nothing changed, nothing of theirs goes back", theirs, theirs.taking(rule, rule))
        assertEquals(theirs.copy(minutes = 90), theirs.taking(rule, rule.copy(minutes = 90)))
        assertEquals(theirs.copy(padStop = 30), theirs.taking(rule, rule.copy(padStop = 30)))
        assertEquals("the hour and the days are one choice", theirs.copy(at = "18:00", nights = listOf(3, 5)), theirs.taking(rule, rule.copy(nights = listOf(3, 5))))
        assertEquals("so is how long episodes stay", theirs.copy(keep = "watched", keepN = 3), theirs.taking(rule, rule.copy(keep = "watched")))
        assertEquals("minutes go back to the shared setting", theirs.copy(padStart = null), theirs.taking(rule, rule.copy(padStart = null)))
    }

    private val sheet = listOf<Pair<String, (SeriesRule) -> SeriesRule>>(
        "the days" to { it.copy(nights = listOf(2, 4)) },
        "the start" to { it.copy(at = "19:30") },
        "reruns" to { it.copy(every = true) },
        "how long episodes stay" to { it.copy(keep = "watched", keepN = 14) },
        "starting early" to { it.copy(padStart = 10) },
        "ending late" to { it.copy(padStop = null) },
        "had whoever watches" to { it.copy(must = true) },
    )

    @Test
    fun `each line of a series rule is sent as it was chosen, alone and with others`() {
        for (mix in sheet.map { listOf(it) } + sheet.indices.map { listOf(sheet[it], sheet[(it + 1) % sheet.size]) } + listOf(sheet)) {
            val what = mix.joinToString(" and ") { it.first }
            val chosen = mix.fold(rule) { r, c -> c.second(r) }
            assertEquals("$what, with nobody else's change", chosen, rule.taking(rule, chosen))
        }
    }

    @Test
    fun `a new recording, a new rule and a reminder say every line of their form`() {
        val form = OwnTime(Card("c:a", "channel", "Lumen"), "Porch", says.date(now).plusDays(2), 20 * 60 + 15, 45, before = 0, after = 30, must = true)
        val w = form.write(says)
        // By this machine's clock that evening is past, so what is still on the reel is asked for with it.
        assertEquals(RecordWrite("c:a", t("2026-03-04T20:15"), t("2026-03-04T21:00"), "Porch", 0, 30, true, true), w)
        val r = form.copy(nights = setOf(1, 5)).rule(says, ny, now)
        assertEquals(SeriesRule("c:a", "Porch", nights = listOf(1, 5), at = "20:15", minutes = 45, padStart = 0, padStop = 30, must = true), r)
        // A reminder is its channel, its moment and its name.
        assertEquals(t("2026-03-04T20:15") to "Porch", form.start(ny) to form.title())
    }

    @Test
    fun `Default is offered everywhere and said, and no extra minutes go out as 0`() {
        assertEquals(listOf<Int?>(null, 0, 2, 5), paddingChoices(listOf(0, 5), 2))
        val form = OwnTime(Card("c:a", "channel", "Lumen"), day = says.date(now).plusDays(2), from = 20 * 60, minutes = 45)
        // Making: what nobody chose is the household's, and says so.
        assertEquals(HouseholdPad to HouseholdPad, form.write(says).let { it.padStart to it.padStop })
        val rule = form.copy(nights = emptySet()).rule(says, ny, now).sent()
        assertEquals(HouseholdPad to HouseholdPad, rule.padStart to rule.padStop)
        assertEquals(0 to 0, SeriesRule("c:a", "Quiz", padStart = 0, padStop = 0).sent().let { it.padStart to it.padStop })
        // Changing: "Default" over the minutes it had is said, not left out, which would keep them; what was left alone stays out.
        val had = form.copy(recording = 7, before = 30, after = 0)
        assertEquals(HouseholdPad to null, had.copy(before = null).write(says, had, null).let { it.padStart to it.padStop })
        assertEquals(null to HouseholdPad, had.copy(after = null).write(says, had, null).let { it.padStart to it.padStop })
        assertEquals(0 to null, had.copy(before = 0).write(says, had, null).let { it.padStart to it.padStop })
    }
}
