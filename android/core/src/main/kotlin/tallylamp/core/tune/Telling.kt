package tallylamp.core.tune

import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply

/**
 * What the server is told about what is on: a beat every 5 s and with everything somebody does, and the last word when it ends. What it does not
 * hear is told again, and is written down in case the box goes out before that.
 */
internal class Telling(
    private val desk: Desk,
    private val house: TuneHouse,
    private val seat: Seat,
    private val words: () -> LastWords,
    /** Writes down what the box remembers, [On.unheard] with it. */
    private val remember: () -> Unit,
    /** Others stand beside this one, and it is the one the screen is on (Beat.front). */
    private val leads: () -> Boolean,
    /** What the house said to a beat about what is still on. The last thing says that it did not answer before, and does again. */
    private val answered: (On, Answer<BeatReply>, Boolean) -> Unit,
) {
    private val clock = desk.clock
    private var ticked = clock.now

    /** Beats in a row that nobody answered. */
    var unheard = 0

    /** From here on it is watched. */
    fun begins() {
        ticked = clock.now
    }

    /** Counts what has been watched up to now. Time in which this did not run, such as a night, is not time watched. */
    fun watched(o: On) {
        val now = clock.now
        if (o.moves) o.ledger.watch(minOf(1.5, (now - ticked) / 1000.0))
        ticked = now
    }

    fun tell(o: On, last: Boolean = false): Ledger.Told {
        watched(o)
        val state = when {
            !o.pictured || o.starving != null || o.held -> "buffering"
            o.finished -> "ended"
            o.paused -> "paused"
            else -> "playing"
        }
        return o.ledger.tell(o.key, state, o.seen.copy(at = seat.placeOf(o)), o.acted, last, leads())
    }

    /** One at a time, or a later one could overtake what an earlier one carried. Returns the one that is on its way. */
    fun beat(): Job? {
        val o = seat.on ?: return null
        if (seat.muted || o.over || !o.pictured) return null
        // While something else is on its way, its request has said the last word. A question can take its time.
        val waits = seat.opening != null && seat.question?.askingUntil == null
        if (waits || o.beating != null) {
            o.beatAgain = !waits
            val told = tell(o, last = true)
            told.lost() // it is not sent: this is what would be left to say if the box went out before the other one is answered
            note(o, told)
            return o.beating
        }
        val told = tell(o)
        ahead(o, told)
        val job = desk.scope.launch {
            val answer = house.beat(o.session.id, told.beat)
            desk.act {
                o.beating = null
                val taken = (answer as? Good)?.value?.ok == true // for a session that is over it hears an act, and nothing else
                if (taken) told.heard() else told.lost()
                if (seat.on !== o || o.over) return@act
                val back = answer.heard && unheard > 0
                unheard = if (answer.heard) 0 else unheard + 1
                if (taken) {
                    o.unheard = null
                    remember()
                } else {
                    note(o, told)
                }
                answered(o, answer, back)
                if (o.beatAgain) {
                    o.beatAgain = false
                    beat()
                }
            }
        }
        o.beating = job
        return job
    }

    /** What came of the last word that went with a request. */
    fun heardOrNot(o: On, last: Ledger.Told, answer: PlayAnswer) {
        val why = (answer as? PlayAnswer.Not)?.why
        if (why == null || why.heard) {
            last.heard()
            o.unheard = null
        } else {
            last.lost()
            note(o, last)
        }
    }

    /**
     * Written down before it is said: what they did, and whatever is told to a house that did not hear the last one. It takes seconds to
     * find out that nobody hears this one either.
     */
    fun ahead(o: On, told: Ledger.Told) {
        if (unheard > 0 || told.beat.act.isNotEmpty()) note(o, told)
    }

    /** Nobody heard this beat, or it is not known yet. If the box goes out now, it is what there is to be told. */
    private fun note(o: On, told: Ledger.Told) {
        if (o.live != null || !o.pictured || o.private) return // a channel is on at now, and the place in a program from the past is ours to remember
        o.unheard = words().write(o.session.id, told.beat, told.acted)
        remember()
    }

    /** Writes down the last word about a film, to be said by [LastWords]. */
    fun keepWord(o: On) {
        if (o.live != null || !o.pictured || o.private) return
        val told = tell(o, last = true)
        o.unheard = null
        words().add(o.session.id, told.beat, told.acted)
    }

    /** Ends it at the server, with the last word about where they were. */
    fun end(o: On) {
        if (o.live == null && o.pictured && !o.private) {
            keepWord(o)
            words().insist()
        } else {
            val last = tell(o, last = true)
            desk.scope.launch { house.end(o.session.id, last.beat) } // if nobody hears it, the server ends it by itself after 30 s
        }
        o.over = true
    }

    /** Nothing about it that is still on its way may arrive from now on. What it carried is written down, to be told later. */
    fun hush(o: On) {
        o.beating?.cancel()
        o.beating = null
        val told = tell(o, last = true)
        told.lost()
        if (!o.over) note(o, told)
    }
}
