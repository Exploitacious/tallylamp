package tallylamp.core.tune

import kotlin.time.Duration.Companion.milliseconds
import tallylamp.core.wire.Prompt
import tallylamp.core.words.Say

/** Standing still for less than this is not worth a word. */
internal val A_BREATH = 700.milliseconds

/** Seconds that the place and the edge may be apart only because one of them was looked at a moment later. */
private const val NEWEST = 3.0

private const val LOST_WORDS = "Can't reach the house. Trying again."

/** All that a screen draws, from what this one is at. [unheard]: beats in a row that nobody answered. */
internal fun Seat.shown(now: Long, unheard: Int, typed: Typed?, prompt: Prompt?, said: Said?, been: Been): TunerState {
    val o = on
    val next = opening
    val q = question
    // Whoever goes on to other channels has seen it.
    val trouble = failure?.trouble?.takeIf { passing == null }
    val starving = o?.starving?.let { now - it >= A_BREATH.inWholeMilliseconds } == true
    val gone = lost?.takeUnless { it.answered }
    val phase = when {
        q != null -> Phase.ASKED
        trouble != null -> Phase.FAILED
        gone != null -> Phase.LOST
        next != null -> Phase.TUNING
        o == null -> if (passing != null) Phase.TUNING else Phase.IDLE
        !o.pictured -> Phase.TUNING
        o.finished -> Phase.ENDED
        o.paused -> Phase.PAUSED
        o.held || starving -> Phase.WAITING
        else -> Phase.PLAYING
    }
    // A question lies over what is on. Everything else that is on its way takes its place.
    val coming = if (q == null) next?.want ?: gone?.want?.takeIf { o == null || it.target.key != o.want.target.key } else null
    val mine = o.takeIf { coming == null || coming.target.key == o?.want?.target?.key }
    return TunerState(
        phase = phase,
        card = coming?.card ?: mine?.card ?: trouble?.resume ?: passing,
        target = coming?.target ?: mine?.want?.target,
        session = mine?.session,
        passing = passing,
        typed = typed,
        tuning = if (phase == Phase.TUNING || phase == Phase.LOST) (next?.tuning ?: o?.tuning)?.takeUnless { it.quiet } else null,
        paused = (coming() ?: gone?.want)?.paused ?: o?.paused ?: false,
        place = mine?.let { place(it) } ?: Place(),
        film = mine?.film,
        waiting = when {
            phase == Phase.LOST -> LOST_WORDS
            phase != Phase.WAITING -> null
            unheard > 1 -> LOST_WORDS
            o?.film?.waiting == "line" -> "The rest of it is waiting for the line."
            o?.film?.waiting == "provider" -> "The provider isn't sending the rest of it yet."
            o?.film?.waiting == "disk" -> "There is no room on the disk for the rest of it."
            o?.held == true -> "Going there as soon as it is here"
            o?.aim != null && o.live == null -> "Going to ${Say.place(o.aim!!)}"
            o != null && silent(o) -> "${o.card.title} has stopped sending. Trying again."
            o?.archive == true -> "The archive is still sending this part."
            else -> "Catching up"
        },
        question = q,
        shut = shut?.first,
        prompt = prompt,
        trouble = trouble,
        said = said,
        previous = back(),
        last = near ?: been.last,
        recents = been.recents,
        left = left?.takeIf { phase == Phase.IDLE }?.let { it.card.at(it.target) },
        away = gone != null || unheard > 1,
        private = coming?.private ?: mine?.private ?: false,
    )
}

private fun Seat.place(o: On) = Place(
    at = o.aim ?: o.seen.at,
    duration = o.session.duration,
    live = o.live,
    edge = edge(o),
    atEdge = atEdge(o),
    newest = o.growing && (o.following && !o.paused || edge(o) - (o.aim ?: o.seen.at) < o.lag + NEWEST),
    ahead = o.seen.ahead,
    going = o.aim?.takeIf { o.held || o.trip },
    short = o.wish != null,
)
