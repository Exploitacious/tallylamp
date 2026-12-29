package tallylamp.core.house

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NewsTest {
    @Test
    fun `news speaks of the thing it names, of what is in it and what it is in, and of nothing else`() {
        assertTrue(speaksOf("favorites/c:1", "favorites", "c:1"))
        assertFalse(speaksOf("favorites/c:1", "favorites", "c:12"))
        assertFalse(speaksOf("favorites/c:1", "watchlist", "c:1"))
        assertTrue("news without a key speaks of all of its kind", speaksOf("reminders/c:1@900", "reminders"))
        assertTrue("a show speaks of its episodes", speaksOf("seen/s:a/1/2", "seen", "s:a"))
        assertTrue("and an episode of its show", speaksOf("seen/s:a", "seen", "s:a/1/2"))
        assertTrue("where somebody is in it is part of what they watched", speaksOf("seen/m:x", "progress", "m:x"))
        assertTrue("after a break nobody can say", speaksOf("hidden/c:1", "all"))
    }
}
