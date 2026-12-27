package tallylamp.core.keys

/** What the app is to do with a key event. */
sealed interface KeyOutcome {
    /** [repeat] counts up while a key is held on a movement or a channel change. */
    data class Run(val action: Action, val key: Key, val press: Press, val repeat: Int = 0) : KeyOutcome

    /** A digit of a channel's number, for whoever shows the number; see [NumberPad]. */
    data class Digit(val digit: Int) : KeyOutcome

    /** Ours, and there is nothing to do: tell the system it is handled. */
    data object Swallow : KeyOutcome

    /** Not ours: leave it to the system. */
    data object Pass : KeyOutcome
}

/**
 * Turns key events into actions.
 *
 * A key without a hold acts as it goes down. A key with one waits: released early it is a short press, and
 * held for [holdMillis] the hold fires once and its release does nothing. Play with Live on its hold does not wait: it
 * plays or pauses as it goes down, and going to live makes good for that. Only movement and channel changes
 * repeat. An event told twice is heard once, and the release of a key that was not seen going down does
 * nothing, so that a screen opened by a press is not acted on by the rest of that press.
 *
 * Numbers are typed into [pad], not here.
 *
 * Times are milliseconds of one steady clock (Android's event time). The app calls [tick] when [deadline]
 * has come; the engine keeps no timer. One thread.
 */
class KeyEngine(
    var keymap: KeyMap = KeyMap.DEFAULT,
    var pad: NumberPad = NumberPad.None,
    private val holdMillis: Long = 500,
    private val bounceMillis: Long = 40,
) {
    private class Held(val place: Place, val at: Long, val short: Action?, val hold: Action?) {
        var fired = false

        /** The short one is done already, as the key went down. */
        val ahead get() = !eaten && short == Action.PLAY_PAUSE && hold == Action.LIVE

        /** Its events are eaten: a bounce, or a key the number pad took. */
        var eaten = false
        val ours get() = eaten || short != null || hold != null
    }

    private val held = HashMap<Key, Held>()
    private val released = HashMap<Key, Long>()

    fun down(key: Key, place: Place, at: Long, repeat: Int = 0): KeyOutcome {
        if (repeat > 0) return repeated(key, place, at, repeat)
        val before = held[key]
        // Down twice with no time between is one press told twice; later it is a release that got lost.
        if (before != null && at - before.at < bounceMillis) return if (before.ours) KeyOutcome.Swallow else KeyOutcome.Pass
        val up = released[key]
        if (up != null && at - up < bounceMillis) return eat(key, place, at)
        if (pad.shown) {
            when (key) {
                Key.OK -> {
                    pad.take()
                    return eat(key, place, at)
                }
                Key.BACK -> {
                    pad.drop()
                    return eat(key, place, at)
                }
                Key.BACKSPACE -> {
                    pad.erase()
                    return eat(key, place, at)
                }
            }
        }
        val now = Held(place, at, keymap.action(place, key, Press.SHORT), keymap.action(place, key, Press.HOLD))
        held[key] = now
        return when {
            now.ahead -> run(Action.PLAY_PAUSE, key, Press.SHORT)
            now.hold != null -> KeyOutcome.Swallow // short or held is not known yet
            now.short != null -> run(now.short, key, Press.SHORT)
            else -> KeyOutcome.Pass
        }
    }

    private fun eat(key: Key, place: Place, at: Long): KeyOutcome {
        held[key] = Held(place, at, null, null).also { it.eaten = true }
        return KeyOutcome.Swallow
    }

    private fun repeated(key: Key, place: Place, at: Long, repeat: Int): KeyOutcome {
        val press = held[key]
            ?: return if (Press.entries.any { keymap.action(place, key, it) != null }) KeyOutcome.Swallow else KeyOutcome.Pass
        if (press.eaten) return KeyOutcome.Swallow
        if (press.hold != null) {
            return if (!press.fired && at - press.at >= holdMillis) fireHold(press, key) else KeyOutcome.Swallow
        }
        val action = press.short ?: return KeyOutcome.Pass
        // Rewind brings up the time bar and goes on in it: what is done to the picture is the same wherever it is done. An arrow that opened a list does not run through it.
        val goesOn = place == press.place || action in ON_THE_PICTURE && keymap.action(place, key, Press.SHORT) == action
        return if (action.repeats && goesOn) run(action, key, Press.SHORT, repeat) else KeyOutcome.Swallow
    }

    fun up(key: Key, at: Long, canceled: Boolean = false): KeyOutcome {
        val press = held.remove(key) ?: return KeyOutcome.Swallow
        released[key] = at
        if (!press.ours) return KeyOutcome.Pass
        if (press.eaten || press.hold == null || press.fired || canceled) return KeyOutcome.Swallow
        // The timer was late: it was held all the same.
        if (at - press.at >= holdMillis) return fireHold(press, key)
        if (press.ahead) return KeyOutcome.Swallow
        return press.short?.let { run(it, key, Press.SHORT) } ?: KeyOutcome.Swallow
    }

    /** The hold that has come due by [at]. Call again until null. */
    fun tick(at: Long): KeyOutcome? {
        for ((key, press) in held) {
            if (press.hold != null && !press.fired && at - press.at >= holdMillis) return fireHold(press, key)
        }
        return null
    }

    /** When [tick] next has something to do; null when nothing is waiting. */
    fun deadline(): Long? {
        var next: Long? = null
        for (press in held.values) {
            if (press.hold == null || press.fired) continue
            val due = press.at + holdMillis
            next = next?.let { minOf(it, due) } ?: due
        }
        return next
    }

    /** The app lost the keys (another window came up): whatever was held or typed is forgotten. */
    fun drop() {
        held.clear()
        released.clear()
        if (pad.shown) pad.drop()
    }

    private fun fireHold(press: Held, key: Key): KeyOutcome {
        press.fired = true
        return run(press.hold!!, key, Press.HOLD)
    }

    private fun run(action: Action, key: Key, press: Press, repeat: Int = 0): KeyOutcome {
        // A key that was given this action and has no digit types nothing.
        if (action == Action.NUMBER) return if (key.digit >= 0) KeyOutcome.Digit(key.digit) else KeyOutcome.Swallow
        if (pad.shown) pad.drop() // they went on to something else
        return KeyOutcome.Run(action, key, press, repeat)
    }

    private companion object {
        val ON_THE_PICTURE = setOf(Action.SEEK_BACK, Action.SEEK_AHEAD, Action.CHANNEL_UP, Action.CHANNEL_DOWN)
    }
}
