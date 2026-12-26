package tallylamp.tv.play

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.tune.Broken
import tallylamp.core.tune.PlayerReport
import tallylamp.core.tune.PlayerReport.*
import tallylamp.player.Phase
import tallylamp.player.PlayerState
import tallylamp.player.Times
import tallylamp.player.Trouble

/** What the tuner is told of the player's states. */
class ReadingTest {
    private val told = mutableListOf<PlayerReport>()
    private val reading = Reading(told::add)
    private val opening = PlayerState(tag = "7", phase = Phase.OPENING, wanted = true)
    private val playing = PlayerState(tag = "7", phase = Phase.PLAYING, wanted = true, times = Times(picture = 900), at = 100.0, until = 110.0)

    private fun after(vararg states: PlayerState): List<PlayerReport> {
        told.clear()
        states.forEach(reading::sees)
        return told.toList()
    }

    @Test
    fun `from the press to the end`() {
        reading.begins(7)
        assertEquals("nothing is there yet", emptyList<PlayerReport>(), after(opening, opening.copy(ahead = 0.3)))
        assertEquals(listOf(Shown(7), Grew(7), Moves(7)), after(playing))
        assertEquals("the same again is nothing new", emptyList<PlayerReport>(), after(playing.copy(at = 101.0), playing.copy(at = 102.0)))
        assertEquals("the list became longer", listOf(Grew(7)), after(playing.copy(until = 114.0)))
        assertEquals("it ran dry, told once", listOf(Starves(7)), after(playing.copy(phase = Phase.WAITING, until = 114.0), playing.copy(phase = Phase.WAITING, until = 114.0, ahead = 0.2)))
        assertEquals(listOf(Moves(7)), after(playing.copy(until = 114.0)))
        assertEquals(listOf(Finished(7)), after(playing.copy(phase = Phase.ENDED, until = 114.0)))
    }

    @Test
    fun `what is said of the one before counts for nothing`() {
        reading.begins(7)
        after(playing)
        reading.begins(8)
        assertEquals(emptyList<PlayerReport>(), after(playing.copy(phase = Phase.FAILED, trouble = Trouble(Trouble.Kind.OVER, 410))))
        assertEquals(listOf(Shown(8), Grew(8), Moves(8)), after(playing.copy(tag = "8")))
    }

    @Test
    fun `it arrives where it was sent, and not before`() {
        reading.begins(7)
        after(playing)
        reading.goes()
        assertEquals(listOf(Starves(7)), after(playing.copy(phase = Phase.WAITING, seeking = true)))
        assertEquals(listOf(Arrived(7), Moves(7)), after(playing.copy(at = 40.0)))
        assertEquals("nobody sent it", emptyList<PlayerReport>(), after(playing.copy(at = 41.0)))
        reading.goes()
        assertEquals("so fast that nobody saw it go", listOf(Arrived(7)), after(playing.copy(at = 60.0)))
    }

    @Test
    fun `a pause is no hunger, and neither is a television that changes its rate`() {
        reading.begins(7)
        after(playing)
        assertEquals(emptyList<PlayerReport>(), after(playing.copy(phase = Phase.PAUSED, wanted = false)))
        assertEquals("on it goes", listOf(Moves(7)), after(playing))
        assertEquals("dark for two seconds, and nothing is wrong", emptyList<PlayerReport>(), after(playing.copy(phase = Phase.WAITING, switching = true)))
        assertEquals("it is light again and there is nothing to show", listOf(Starves(7)), after(playing.copy(phase = Phase.WAITING)))
        assertEquals(listOf(Moves(7)), after(playing))
        assertEquals("another app has the sound for a moment", emptyList<PlayerReport>(), after(playing.copy(phase = Phase.PAUSED)))
        assertEquals("a cure is a wait", listOf(Starves(7)), after(playing.copy(phase = Phase.OPENING, repairs = 1)))
        assertEquals("and the picture was there already", listOf(Moves(7)), after(playing))
        assertEquals("the activity is gone", emptyList<PlayerReport>(), after(playing.copy(phase = Phase.IDLE)))
    }

    @Test
    fun `it gave up, and why decides what is done about it`() {
        val does = mapOf(
            Trouble.Kind.OVER to Broken.GONE, Trouble.Kind.NOT_THERE to Broken.GONE, Trouble.Kind.PIECE_GONE to Broken.LEFT_BEHIND, Trouble.Kind.NO_ANSWER to Broken.NETWORK,
            Trouble.Kind.NOT_READY to Broken.NOT_READY, Trouble.Kind.CANT_SHOW to Broken.PICTURE, Trouble.Kind.BAD_MEDIA to Broken.PICTURE, Trouble.Kind.SOUND_OUT to Broken.NOT_READY,
        )
        for ((kind, why) in does) {
            reading.begins(7)
            after(playing)
            val failed = playing.copy(phase = Phase.FAILED, trouble = Trouble(kind, 410, "detail"))
            assertEquals("$kind", listOf(why), after(failed, failed).map { (it as Broke).why })
        }
    }
}
