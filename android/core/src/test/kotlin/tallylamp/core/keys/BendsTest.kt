package tallylamp.core.keys

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.keys.Action.*
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings

class BendsTest {
    private fun does(key: Key, on: Running, past: Boolean = false, s: Settings = Settings(), press: Press = Press.SHORT) =
        bent(KeyMap.DEFAULT.action(Place.WATCHING, key, press)!!, key, press, on, past, s)

    @Test
    fun `on a channel the arrows are those of the key table`() {
        val live = Running.CHANNEL
        assertEquals(listOf(CHANNEL_UP, CHANNEL_DOWN, CHANNELS_OVER, CHANNEL_LAST), listOf(Key.UP, Key.DOWN, Key.LEFT, Key.RIGHT).map { does(it, live) })
        assertEquals("the house has the past of it", SEEK_BACK, does(Key.REWIND, live))
        assertEquals(BANNER, does(Key.REWIND, live, s = Settings().with(All.Remote.liveKeys, false)))
        assertEquals(SEEK_BACK, does(Key.LEFT, live, s = Settings().with(All.Remote.liveLeft, true)))
        assertEquals(SEEK_BACK, does(Key.DOWN, live, s = Settings().with(All.Remote.liveDown, true)))
    }

    @Test
    fun `in a film and in the past they skip`() {
        for ((on, past) in listOf(Running.TITLE to false, Running.CHANNEL to true)) {
            assertEquals(listOf(SEEK_BACK, SEEK_AHEAD), listOf(Key.LEFT, Key.RIGHT).map { does(it, on, past) })
            val off = Settings().with(All.Remote.sides, false).with(All.Remote.upDown, true)
            assertEquals(listOf(CHANNELS_OVER, CHANNEL_LAST, SEEK_BACK, SEEK_AHEAD), listOf(Key.LEFT, Key.RIGHT, Key.DOWN, Key.UP).map { does(it, on, past, off) })
            assertEquals("a hold is what it always is", CHANNELS_BESIDE, does(Key.LEFT, on, past, press = Press.HOLD))
        }
        assertEquals("nobody zaps out of a film", listOf(CONTROLS, CONTROLS, CONTROLS), listOf(Key.UP, Key.DOWN, Key.PAGE_UP).map { does(it, Running.TITLE) })
        assertEquals("with nothing on a key is what the table says", CHANNEL_UP, does(Key.UP, Running.NOTHING))
    }

    @Test
    fun `a button given something on full screen does it in a film too`() {
        fun with(place: Place, key: Key, action: Action?, map: KeyMap = KeyMap.DEFAULT) = map.with(place, key, Press.SHORT, action)!!
        assertEquals("as it comes, a film keeps its keys", null, fullScreenOwn(KeyMap.DEFAULT, Key.REWIND, Press.SHORT))
        val given = with(Place.WATCHING, Key.REWIND, Action.AUDIO_DELAY)
        assertEquals(Action.AUDIO_DELAY, fullScreenOwn(given, Key.REWIND, Press.SHORT))
        assertEquals("what was given under the player controls goes first", null, fullScreenOwn(with(Place.PANEL, Key.REWIND, Action.STOP, given), Key.REWIND, Press.SHORT))
        assertEquals("nobody zaps out of a film", null, fullScreenOwn(with(Place.WATCHING, Key.REWIND, Action.CHANNEL_UP), Key.REWIND, Press.SHORT))
        assertEquals("doing nothing on a channel does not stop a film rewinding", null, fullScreenOwn(with(Place.WATCHING, Key.REWIND, Action.NOTHING), Key.REWIND, Press.SHORT))
        assertEquals("the arrows skip in a film", null, fullScreenOwn(with(Place.WATCHING, Key.LEFT, Action.AUDIO), Key.LEFT, Press.SHORT))
    }
}
