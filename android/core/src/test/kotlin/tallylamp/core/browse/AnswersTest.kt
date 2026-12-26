package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.ResultGroup
import tallylamp.core.wire.Results

class AnswersTest {
    private fun channel(name: String, number: Int = 0) = Card("c:$name", "channel", name, number = number)
    private fun film(name: String) = Card("m:$name", "film", name)
    private fun program(name: String, from: Long) = Card("c:one", "program", name, starts = from)
    private fun group(id: String, total: Int, vararg cards: Card) = ResultGroup(id, id, cards.toList(), total)

    @Test
    fun theKindsStandInTheSameOrderWhateverCameFirst() {
        val a = Answers.of(Results("x", film("A"), listOf(group("films", 40, film("A"), film("B")), group("channels", 1, channel("C")), group("on-now", 1, program("P", 5))), 0))
        assertEquals("A", a.top?.title)
        assertEquals(listOf("on-now", "channels", "films"), a.rows.map { it.id })
        assertEquals("the best answer is not said twice, and the number counts what stands here", listOf("B") to 39, a.rows[2].cards.map { it.title } to a.rows[2].total)
    }

    @Test
    fun digitsAreAChannelFirst() {
        val found = Results("19", film("1917"), listOf(group("films", 1, film("1917"))), 0)
        val a = Answers.of(found, listOf(channel("Nineteen", 19), channel("Many", 190)), "19")
        assertEquals("Nineteen", a.top?.title)
        assertEquals(listOf("numbers", "films"), a.rows.map { it.id })
        assertEquals("nobody has 91", "1917", Answers.of(found, emptyList(), "91").top?.title)
    }

    @Test
    fun fromMoviesTheTitlesComeFirst() {
        val found = Results("x", channel("C"), listOf(group("channels", 1, channel("C")), group("films", 1, film("A"))), 0)
        val a = Answers.of(found, titlesFirst = true)
        assertEquals("A", a.top?.title)
        assertEquals("channels", a.rows.last().id)
    }

    @Test
    fun aGameThatRepeatsAllNightDoesNotHideTheOthers() {
        val a = Answers.of(Results("x", null, listOf(group("upcoming", 4, program("Quiz", 1), program("Quiz", 2), program("Quiz", 3), program("Row", 4))), 0))
        assertEquals(listOf("Quiz", "Row", "Quiz", "Quiz"), a.rows[0].cards.map { it.title })
    }

    @Test
    fun oneKindOfItAlone() {
        val a = Answers.of(Results("x", null, listOf(group("films", 40, film("A")), group("on-now", 2, program("P", 5))), 0))
        assertEquals(listOf(Answers.Only.ALL to 42, Answers.Only.TV to 2, Answers.Only.MOVIES to 40), a.kinds(Answers.Only.ALL))
        assertEquals("what was chosen stays, also when the next letter leaves none", 0, a.kinds(Answers.Only.PEOPLE).last().second)
        assertEquals(listOf("films"), a.of(Answers.Only.MOVIES).map { it.id })
    }

    @Test
    fun wordsOnTheWayToLongerOnesAreOneSearch() {
        val a = Looked().with("har").with("harbor ").with("lantern").with("Harbor  lights")
        assertEquals(listOf("Harbor lights", "lantern"), a.words)
        assertEquals(listOf("lantern"), a.without("Harbor lights").words)
        assertEquals(10, (1..30).fold(Looked()) { l, n -> l.with("search $n x") }.words.size)
        assertEquals(36, Letters.KEYS.toSet().size)
    }
}
