package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.words.ROOM
import tallylamp.core.words.at
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Side
import tallylamp.core.words.Say

class BoardTest {
    private val say = Say(zone = ROOM)
    private val now = at(19, 10)
    private fun game(title: String, league: String, from: Long, hours: Int = 3, note: String = "", sided: Boolean = true) = EventCard(
        "e:$title$from$note", title, home = Side("$title home", "t:$title").takeIf { sided }, away = Side("$title away").takeIf { sided }, league = league, sport = "hockey", note = note,
        start = "", stop = "", hue = "sport", state = "", begins = from, ends = from + hours * 3600,
    )
    private fun board(on: Board.When, vararg e: EventCard, follows: String = "") = Board.columns(e.toList(), on, now, say, { it }, { follows.isNotEmpty() && it.title == follows })

    @Test
    fun anEveningIsReadFromLeftToRight() {
        val all = board(
            Board.When.TODAY, game("Late", "NHL", at(22)), game("Eight", "College hockey", at(20)), game("Eight too", "NHL", at(20, 5)), game("On", "NHL", at(18)), game("Soon", "NHL", at(19, 30)),
        )
        assertEquals(listOf("On now", "Soon", "8 PM", "10 PM"), all.map { it.title })
        assertEquals("the big league first", listOf("NHL", "College hockey"), all[2].bunches.map { it.label })
        assertEquals("In 50 minutes", all[2].note)
        assertTrue(all[0].live)
    }

    @Test
    fun theirTeamsStandInFront() {
        val all = board(Board.When.TODAY, game("On", "NHL", at(18)), game("Mine", "Junior", at(20)), game("Other", "NHL", at(20)), follows = "Mine")
        assertEquals("Your teams", all[0].title)
        assertEquals(listOf("Mine"), all[0].bunches.flatMap { it.games }.map { it.e.title })
        assertEquals("and their league is first in its hour", "Junior", all[2].bunches[0].label)
    }

    @Test
    fun aTournamentIsOneTileHoweverManyMatsItHas() {
        val mats = (1..12).map { game("Open", "Wrestling", at(18), note = "Mat $it", sided = false) }.shuffled(java.util.Random(4)).toTypedArray()
        val all = board(Board.When.NOW, *mats)
        assertEquals(1, all.single().bunches.single().games.size)
        assertEquals("in the order of a hall", (1..12).map { "Mat $it" }, all.single().bunches.single().games.single().parts.map { it.note })
        assertEquals(12, all.single().count)
    }

    @Test
    fun aSportIsNotSaidTwice() {
        val free = game("Free", "", at(18))
        assertEquals("Hockey over Hockey says nothing", listOf(""), board(Board.When.NOW, free).single().bunches.map { it.label })
        assertEquals(listOf("NHL", "Other"), board(Board.When.NOW, free, game("On", "NHL", at(18))).single().bunches.map { it.label })
        assertEquals("under a time it says which sport it is", listOf("Hockey"), board(Board.When.TODAY, free).single().bunches.map { it.label })
    }

    @Test
    fun aWeekIsReadByDay() {
        val all = board(Board.When.WEEK, game("A", "NHL", at(21)), game("B", "NHL", at(20, day = 27)), game("C", "NHL", at(20, day = 28)), game("D", "NBA", at(13, day = 27)))
        assertEquals(listOf("Later today", "Tomorrow", "Monday"), all.map { it.title })
        assertEquals("by the clock inside", listOf("1 PM", "8 PM"), all[1].bunches.map { it.label })
    }

    @Test
    fun twoSidesOutOfATitle() {
        assertEquals("Gulls" to "Otters", Board.sides("Gulls at Otters"))
        assertEquals(null, Board.sides("Harbor Marathon"))
    }
}
