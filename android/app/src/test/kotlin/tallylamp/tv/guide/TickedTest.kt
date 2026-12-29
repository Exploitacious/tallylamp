package tallylamp.tv.guide

import org.junit.Assert.assertEquals
import org.junit.Test

/** What the head of the guide says under its title while channels are ticked. */
class TickedTest {
    @Test
    fun `channels chosen for something to be done with them are said to be selected`() {
        assertEquals("No channels selected", ticked(0, chosen = true))
        assertEquals("1 channel selected", ticked(1, chosen = true))
        assertEquals("2 channels selected", ticked(2, chosen = true))
        assertEquals("1,204 channels selected", ticked(1204, chosen = true))
    }

    @Test
    fun `where the tick is the thing itself, such as what is shown, they are only counted`() {
        assertEquals("1 channel", ticked(1, chosen = false))
        assertEquals("77 channels", ticked(77, chosen = false))
    }
}
