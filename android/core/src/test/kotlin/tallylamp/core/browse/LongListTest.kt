package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

/** 117,000 titles on a box with little memory. */
class LongListTest {
    private val all = 117_000
    private val list = LongList<Int, String>(size = 60, most = 8)
    private fun answer(page: Int, total: Int = all) = Good(Triple(total, (page * 60 until minOf(total, page * 60 + 60)).toList(), "head".takeIf { page == 0 }))

    /** Looks somewhere, and everything that is asked for comes. */
    private fun look(first: Int, last: Int = first + 17) {
        for (p in list.sees(first, last)) if (list.asks(p)) list.came(p, answer(p))
    }

    @Test
    fun theFirstQuestionIsTheFirstPageAlone() {
        assertEquals(listOf(0), list.sees(0, 0))
        assertTrue(list.asks(0))
        assertTrue("asked once", !list.asks(0))
        list.came(0, answer(0))
        assertEquals(all, list.total)
        assertEquals("head", list.head)
        assertEquals("the next one before it is needed", listOf(1), list.sees(0, 17))
    }

    @Test
    fun howeverFarSomebodyGoesItHoldsAFewHundred() {
        look(0)
        for (at in 0 until all step 700) {
            look(at)
            assertEquals("what is in sight is here", at, list[at])
            assertTrue("${list.held} cards held", list.held <= 8 * 60)
        }
        look(all - 10, all - 1)
        assertEquals(all - 1, list[all - 1])
        assertNull("the beginning is forgotten", list[0])
    }

    @Test
    fun theSideTheyAreGoingToComesFirst() {
        look(0)
        assertEquals(listOf(10, 11, 9), list.sees(600, 617))
        look(600)
        assertEquals("up again", listOf(8, 7), list.sees(490, 507).filter { it < 10 })
    }

    @Test
    fun whatWasPassedOnTheWayIsNotWaitedFor() {
        look(0)
        list.sees(600, 617).forEach { list.asks(it) }
        list.sees(60_000, 60_017)
        assertTrue(!list.wants(10))
        list.drops(10)
        assertTrue("and can be asked for again", 10 in list.sees(600, 617))
    }

    @Test
    fun whenTheListsAreNewWhatIsShownStaysUntilTheNewIsHere() {
        look(0)
        list.sees(0, 17)
        list.stale()
        assertEquals(5, list[5])
        assertTrue("both are asked for again", list.sees(0, 17).containsAll(listOf(0, 1)))
        list.asks(0)
        list.came(0, answer(0, total = 90))
        assertEquals(90, list.total)
        assertTrue("page 1 is of the old list", 1 in list.sees(0, 17))
    }

    @Test
    fun aFailureIsSaidAndWhatIsThereStays() {
        look(0)
        list.asks(3)
        list.came(3, Failed.Unreachable("unreachable", "Nobody answers"))
        assertEquals("Nobody answers", list.no?.say)
        assertEquals(5, list[5])
        look(180)
        assertNull("the next answer ends it", list.no)
    }

    @Test
    fun aMarkIsMadeInPlace() {
        look(0)
        list.replace { if (it == 5) -5 else it }
        assertEquals(-5, list[5])
    }
}
