package tallylamp.core.keys

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class KeyEngineTest {
    /** One event: when, what, and what must come of it. */
    private class Step(val at: Long, val event: String, val outcome: String)

    private fun Long.step(event: String, outcome: String) = Step(this, event, outcome)

    private fun KeyOutcome?.text(): String = when (this) {
        null -> ""
        KeyOutcome.Pass -> "pass"
        KeyOutcome.Swallow -> "-"
        is KeyOutcome.Digit -> "digit $digit"
        is KeyOutcome.Run -> action.id + (if (press == Press.HOLD) " held" else "") + (if (repeat > 0) " x$repeat" else "")
    }

    /** Shows what is typed, as the tuning machine does, and remembers what it was told. */
    private class Pad : NumberPad {
        var typed = ""
        val told = mutableListOf<String>()
        override val shown get() = typed.isNotEmpty()
        override fun take() = end("take $typed")
        override fun drop() = end("drop $typed")
        override fun erase() {
            told += "erase $typed"
            typed = typed.dropLast(1)
        }

        private fun end(what: String) {
            told += what
            typed = ""
        }
    }

    /** A key down and up again, as the app passes it on: a digit goes to the pad. */
    private fun KeyEngine.press(key: Key, at: Long, place: Place = Place.WATCHING): String {
        val down = down(key, place, at)
        if (down is KeyOutcome.Digit) (pad as Pad).typed += down.digit
        val up = up(key, at + 50)
        return "${down.text()} ${up.text()}"
    }

    /** "down ok", "repeat ok 3", "up ok", "cancel ok", "tick"; a place name moves there. */
    private fun play(vararg steps: Step, engine: KeyEngine = KeyEngine()) {
        var place = Place.WATCHING
        steps.forEachIndexed { i, step ->
            val words = step.event.split(" ")
            val key = words.getOrNull(1)?.let { Key(it) }
            val outcome = when (words[0]) {
                "down" -> engine.down(key!!, place, step.at)
                "repeat" -> engine.down(key!!, place, step.at, words[2].toInt())
                "up" -> engine.up(key!!, step.at)
                "cancel" -> engine.up(key!!, step.at, canceled = true)
                "tick" -> engine.tick(step.at)
                else -> {
                    place = Place.entries.first { it.id == words[0] }
                    null
                }
            }
            assertEquals("step $i at ${step.at}: ${step.event}", step.outcome, outcome.text())
        }
    }

    @Test
    fun `a key without a hold acts as it goes down`() = play(
        0L.step("down up", "channel.up"),
        80L.step("up up", "-"),
    )

    @Test
    fun `a short press of a key with a hold acts when it is let go`() = play(
        0L.step("down ok", "-"),
        499L.step("tick", ""),
        499L.step("up ok", "show.recent"),
    )

    @Test
    fun `a hold fires once at half a second and its release does nothing`() = play(
        0L.step("down ok", "-"),
        450L.step("repeat ok 1", "-"),
        500L.step("tick", "show.menu held"),
        500L.step("tick", ""),
        550L.step("repeat ok 2", "-"),
        900L.step("up ok", "-"),
    )

    @Test
    fun `a hold whose timer is late fires from a repeat or from the release, once`() {
        play(
            0L.step("down ok", "-"),
            520L.step("repeat ok 1", "show.menu held"),
            570L.step("repeat ok 2", "-"),
            600L.step("up ok", "-"),
        )
        play(0L.step("down ok", "-"), 700L.step("up ok", "show.menu held"), 701L.step("tick", ""))
    }

    @Test
    fun `movement and zapping repeat, other keys do not`() = play(
        0L.step("down up", "channel.up"),
        500L.step("repeat up 1", "channel.up x1"),
        550L.step("repeat up 2", "channel.up x2"),
        600L.step("up up", "-"),
        1_000L.step("down info", "show.banner"),
        1_500L.step("repeat info 1", "-"),
        1_600L.step("up info", "-"),
    )

    @Test
    fun `a key that is held does not repeat into another place`() = play(
        0L.step("guide", ""),
        0L.step("down up", "move.up"),
        500L.step("repeat up 1", "move.up x1"),
        600L.step("channels", ""),
        600L.step("repeat up 2", "-"),
    )

    @Test
    fun `a key that is held goes on where it does the same`() = play(
        0L.step("down rewind", "play.back"),
        10L.step("panel", ""), // the time bar has come up
        500L.step("repeat rewind 1", "play.back x1"),
        550L.step("guide", ""), // where it turns pages
        550L.step("repeat rewind 2", "-"),
    )

    @Test
    fun `an event told twice is heard once`() = play(
        0L.step("down up", "channel.up"),
        5L.step("down up", "-"),
        100L.step("up up", "-"),
        101L.step("up up", "-"),
        // Bounced: down and up again a few milliseconds after the release.
        120L.step("down up", "-"),
        125L.step("up up", "-"),
        // A real second press.
        400L.step("down up", "channel.up"),
        450L.step("up up", "-"),
    )

    @Test
    fun `the rest of a press that opened a screen does nothing there`() = play(
        0L.step("down up", "channel.up"),
        10L.step("guide", ""),
        // A release the engine never saw go down, and its repeats.
        50L.step("up back", "-"),
        60L.step("repeat ok 4", "-"),
        70L.step("repeat volume-up 4", "pass"),
    )

    @Test
    fun `a release that got lost does not keep the key deaf`() = play(
        0L.step("down ok", "-"),
        2_000L.step("down ok", "-"),
        2_100L.step("up ok", "show.recent"),
    )

    @Test
    fun `a canceled release does nothing`() = play(
        0L.step("down ok", "-"),
        100L.step("cancel ok", "-"),
        200L.step("tick", ""),
    )

    @Test
    fun `keys that are not ours are left to the system, down, repeat and up`() = play(
        0L.step("down volume-up", "pass"),
        500L.step("repeat volume-up 1", "pass"),
        600L.step("up volume-up", "pass"),
    )

    @Test
    fun `nothing is an action that eats the key`() {
        val map = KeyMap.DEFAULT.with(Place.WATCHING, Key.UP, Press.SHORT, Action.NOTHING)!!
        play(0L.step("down up", "nothing"), 50L.step("up up", "-"), engine = KeyEngine(map))
    }

    @Test
    fun `a digit is reported and the engine collects no number of its own`() {
        val pad = Pad()
        val engine = KeyEngine(pad = pad)
        assertEquals("digit 7 -", engine.press(Key.DIGITS[7], 0))
        assertEquals("digit 0 -", engine.press(Key.DIGITS[0], 200))
        assertNull("nothing of its own waits", engine.deadline())
        assertNull(engine.tick(5_000))
        assertEquals(emptyList<String>(), pad.told)
    }

    @Test
    fun `while digits are shown OK, Back and Delete are theirs`() {
        data class Case(val key: Key, val told: String)
        listOf(Case(Key.OK, "take 4"), Case(Key.BACK, "drop 4"), Case(Key.BACKSPACE, "erase 4")).forEach { case ->
            val pad = Pad()
            val engine = KeyEngine(pad = pad)
            engine.press(Key.DIGITS[4], 0)
            // Ours, down and up: neither the system nor the action of the key gets it.
            assertEquals(case.key.id, "- -", engine.press(case.key, 200))
            assertEquals(listOf(case.told), pad.told)
            assertNull("no hold of it waits", engine.deadline())
        }
    }

    @Test
    fun `once no digits are shown, OK and Back are keys again`() {
        val pad = Pad()
        val engine = KeyEngine(pad = pad)
        engine.press(Key.DIGITS[4], 0)
        engine.press(Key.OK, 200)
        assertEquals("- show.recent", engine.press(Key.OK, 400))
        assertEquals("- guide.beside", engine.press(Key.BACK, 600))
    }

    @Test
    fun `going on to something else drops the number, also by a hold`() {
        val pad = Pad()
        val engine = KeyEngine(pad = pad)
        engine.press(Key.DIGITS[4], 0)
        assertEquals("channel.up -", engine.press(Key.UP, 100))
        engine.press(Key.DIGITS[2], 1_000)
        engine.down(Key.LEFT, Place.WATCHING, 1_100)
        assertEquals("nothing is decided yet", listOf("drop 4"), pad.told)
        assertEquals("channels.beside held", engine.tick(1_600).text())
        assertEquals(listOf("drop 4", "drop 2"), pad.told)
    }

    @Test
    fun `losing the keys drops the number`() {
        val pad = Pad()
        val engine = KeyEngine(pad = pad)
        engine.press(Key.DIGITS[4], 0)
        engine.drop()
        assertEquals(listOf("drop 4"), pad.told)
    }

    @Test
    fun `a number action on a key without a digit types nothing`() {
        val map = KeyMap.DEFAULT.with(Place.WATCHING, Key.UP, Press.SHORT, Action.NUMBER)!!
        assertEquals("- -", KeyEngine(map, Pad()).press(Key.UP, 0))
    }

    @Test
    fun `the engine says when it next wants the time`() {
        val engine = KeyEngine()
        assertNull(engine.deadline())
        engine.down(Key.OK, Place.WATCHING, 1_000)
        assertEquals(1_500L, engine.deadline())
        engine.tick(1_500)
        assertNull("fired", engine.deadline())
        engine.up(Key.OK, 1_550)
        engine.down(Key.BACK, Place.WATCHING, 1_600)
        engine.down(Key.LEFT, Place.WATCHING, 1_700)
        assertEquals("the nearer of the two", 2_100L, engine.deadline())
        engine.drop()
        assertNull(engine.deadline())
        assertEquals(KeyOutcome.Swallow, engine.up(Key.LEFT, 1_800))
    }

    @Test
    fun `play answers as it goes down, and held it goes to live`() = play(
        0L.step("down play", "play.toggle"),
        120L.step("up play", "-"),
        // Held: it has paused, and half a second later it is live. The release does nothing more.
        1000L.step("down play", "play.toggle"),
        1400L.step("repeat play 1", "-"),
        1500L.step("tick", "play.live held"),
        1550L.step("repeat play 2", "-"),
        1900L.step("up play", "-"),
        // The clock was late, and it was held all the same.
        3000L.step("down play", "play.toggle"),
        3700L.step("up play", "play.live held"),
    )

    @Test
    fun `with anything else on its hold play waits as every key does`() = play(
        0L.step("down play", "-"),
        120L.step("up play", "play.toggle"),
        1000L.step("down play", "-"),
        1500L.step("tick", "show.menu held"),
        1600L.step("up play", "-"),
        engine = KeyEngine(KeyMap.DEFAULT.with(Place.WATCHING, Key.PLAY_PAUSE, Press.HOLD, Action.MENU)!!),
    )
}
