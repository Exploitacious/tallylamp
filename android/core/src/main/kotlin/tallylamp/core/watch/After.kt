package tallylamp.core.watch

import tallylamp.core.tune.Phase
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card

/** What comes after what is on, and how it is offered. */
sealed interface After {
    /** Nothing yet. */
    data object Nothing : After

    /** A small card in the credits. [counts]: it goes on by itself after a moment. [note] says what is missing between the two. */
    data class Offer(val next: Card, val counts: Boolean, val note: String) : After

    /** It is over. [next] is offered first when there is one. */
    data class Over(val next: Card?, val counts: Boolean, val note: String) : After

    /** A program from the past is over: on with the one that followed, and after the last one with what is on now. Nobody is asked, because a channel does not ask either. */
    data class RollsOn(val next: Card?) : After
}

/** [byItself]: the person wants the next episode without a press. [refused]: the key of what somebody has closed the card for; it is offered again at the end, and does not count there. */
fun afterOf(s: TunerState, byItself: Boolean, refused: String? = null): After {
    val on = s.session ?: return After.Nothing
    val over = s.phase == Phase.ENDED
    if (s.place.live != null) return if (over && s.place.live.ends > 0) After.RollsOn(on.next) else After.Nothing
    val counts = byItself && on.nextNote.isEmpty() && refused != on.key
    if (over) return After.Over(on.next, counts && on.next != null, on.nextNote)
    val next = on.next ?: return After.Nothing
    val moves = s.phase == Phase.PLAYING || s.phase == Phase.PAUSED || s.phase == Phase.WAITING
    if (!moves || refused == on.key || on.credits <= 0 || s.place.at < on.credits) return After.Nothing
    return After.Offer(next, counts, on.nextNote)
}

/** Seconds after which the next one begins by itself. */
const val COUNTS = 12
