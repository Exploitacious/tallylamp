package tallylamp.core.keys

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PresetsTest {
    private fun KeyChange.say() = "${place.id} ${key.id} ${press.id}: ${was?.id ?: "-"} to ${becomes?.id ?: "-"}"

    @Test
    fun `what changes is said press by press before anything does`() = assertEquals(
        listOf(
            "watching back hold: open.home to play.stop",
            "watching up hold: - to show.history",
            "watching down hold: - to open.search",
            "watching menu hold: open.settings to guide.over",
            "watching page-up press: channel.up to channel.look-up",
            "watching page-down press: channel.down to channel.look-down",
            "guide menu hold: - to open.search",
            "guide guide press: player.return to groups.over",
            "guide play press: play.toggle to show.details",
            "guide play hold: play.live to play.elsewhere",
            "guide stop press: play.stop to channel.favorite",
            "guide backspace press: channel.last to player.return",
        ),
        KeyPreset.TIVIMATE.changes(KeyMap.DEFAULT).map { it.say() },
    )

    @Test
    fun `what was done is said in a sentence, not by the name of a button`() = assertTrue(KeyPreset.entries.all { it.done != "${it.label}." && it.done.startsWith("The remote buttons ") })

    @Test
    fun `there and back again nothing is left of it, nor of what was given by hand`() {
        val own = KeyMap.DEFAULT.with(Place.CHANNELS, Key.INFO, Press.SHORT, Action.SEARCH)!!
        assertNull(KeyPreset.of(own))
        assertEquals(KeyPreset.OURS, KeyPreset.of(KeyMap.DEFAULT))
        assertEquals(KeyPreset.TIVIMATE, KeyPreset.of(KeyMap.read(KeyPreset.TIVIMATE.keys.toJson()).map))
        assertTrue("what somebody gave by hand goes, and is in the list", KeyPreset.OURS.changes(own).single().say() == "channels info press: open.search to show.details")
        assertEquals(12, KeyPreset.OURS.changes(KeyPreset.TIVIMATE.keys).size)
        for (p in KeyPreset.entries) {
            assertEquals(emptyList<KeyChange>(), p.changes(p.keys))
            assertEquals(p.label, emptyList<Place>(), p.keys.stranded())
        }
    }

    @Test
    fun `whoever has arrows that answer at once is told when they will not any more`() {
        assertTrue(KeyPreset.TIVIMATE.makesArrowsWait(KeyMap.DEFAULT))
        assertFalse(KeyPreset.TIVIMATE.makesArrowsWait(KeyPreset.TIVIMATE.keys))
        assertFalse(KeyPreset.OURS.makesArrowsWait(KeyPreset.TIVIMATE.keys))
    }
}
