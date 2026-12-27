package tallylamp.core.tune

import kotlinx.coroutines.Job
import tallylamp.core.wire.Card
import tallylamp.core.wire.FilmStatus
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.Session
import tallylamp.core.wire.Target

/** Something to be played. */
internal data class Want(
    val target: Target,
    val card: Card?,
    val by: By = By.PICK,
    val choice: String = "",
    val conflict: String = "",
    /** Nobody pressed anything: the screen goes on by itself (PlayRequest.again). */
    val again: Boolean = false,
    /** Somebody did press for it, and the house was not to be reached: asked for once more. */
    val retried: Boolean = false,
    /** Nobody is in front of it either: a line that somebody has stays theirs. */
    val quietly: Boolean = false,
    /** It is what is on already, opened anew at its place. Nobody has asked for anything else. */
    val renews: Boolean = false,
    /** A channel that runs on without us: when the moment they were at is gone, it is at now. */
    val runsOn: Boolean = false,
    /** What it comes back from. That stays as it was written down until there is a picture. */
    val from: Left? = null,
    /** It shows its first picture and waits. */
    val paused: Boolean = false,
    /** What somebody did about it before it was there. */
    val did: Did? = null,
    /** When somebody last did something about its place on this screen, by [TuneClock.now]: a press is that itself. Null: see [from], or nobody knows. */
    val acted: Long? = null,
    val say: String = "",
    /** Nothing of it is written down, here or in the house (PlayRequest.private). */
    val private: Boolean = false,
    val since: Long,
) {
    /** The same once more, by itself. */
    fun again(quietly: Boolean, now: Long) = copy(choice = "", conflict = "", again = true, retried = retried || !again, quietly = quietly, since = now)
}

/** Asked for, and the server has not answered. */
internal class Opening(var want: Want, var tuning: Tuning, val last: Ledger.Told? = null, /** Another moment of what is on. */ val trip: Boolean = false) {
    var job: Job? = null
}

/** What the server has given us, and the player has. */
internal class On(var media: Long, var session: Session, var want: Want, clock: TuneClock, var tuning: Tuning?) {
    val ledger = Ledger(clock)
    val key = session.key.ifEmpty { want.target.key }
    val card = session.card.known()
    var live: LiveInfo? = session.live
    var edgeSince = clock.now // when live.edge was true
    var grew = clock.now // when the house last had something new of it
    var dry = false // and since then it has said that there was nothing
    var film: FilmStatus? = null
    val growing get() = live.let { it != null && it.ends == 0L }

    /** What somebody watches privately leaves nothing on this box either. It stays so when they turn that off meanwhile. */
    var private = session.private || want.private

    /** It comes out of the provider's archive, although the program is still on. The newest picture is not in it, however far it has come in. */
    val archive get() = growing && live!!.now > 0

    /** When somebody last did something about this place here. */
    var acted: Long? = want.acted
    var seen = PlayerPlace(at = goal(session))
    var paused = want.paused

    /** Something took the sound, and nobody meant it to stand. */
    var byItself = false
    var starving: Long? = null
    var finished = false

    /** The server has ended it, so there is nothing to tell it and nothing to replace. */
    var over = false

    /** That was somebody's doing: it does not come back by itself. */
    var stopped = false

    /** When something else was asked for that came to nothing. The line may have moved for that, so this may end any moment. */
    var shaken: Long? = null
    var aim: Double? = null // where they are going, until the player is there
    var held = false // the picture waits for that place to come in
    var trip = false // that place is not in the list, and the server is about to be asked for it

    /** Where they wanted to go back to, when nobody has that moment: the reel begins later, and the archive is not that far yet. */
    var wish: Double? = null

    /** The archive has run out under them, and it went on to now, or tried to. */
    var ranOut = false

    /** The player gave up while something else was on its way: remembered for when that comes to nothing. */
    var broken: Broken? = null
    var steady = 0 // seconds for which it has played without a break
    var beating: Job? = null
    var beatAgain = false

    /** What the house has not heard, in case the box goes out now. */
    var unheard: Unheard? = null

    /** Nobody has gone back or paused since it began at the newest picture: how far that is behind the edge is measured. */
    var following = live != null && !archive && session.start <= NEAR
    var lag = LAG
    val pictured get() = tuning == null
    val moves get() = pictured && !paused && !held && !finished && starving == null && !over

    companion object {
        /** Seconds behind the edge at which a session begins live. */
        const val NEAR = 20.0
        private const val LAG = 6.0

        /** Where it begins, in the server's time. */
        fun goal(s: Session): Double = s.live?.let { it.edge - s.start } ?: s.start
    }
}

/**
 * What comes after a stretch of the past, opened a little before that one is over, beside it (PlayRequest.beside): then nobody waits at the border. [session] is there once the house has answered; [no]: it said no,
 * and is asked in the ordinary way when the time has come.
 */
internal class Ahead(val of: On, val want: Want) {
    var job: Job? = null
    var session: Session? = null
    var no = false
    var beats = 0
    var leaving: Job? = null
}

/** What is on, taken out of one picture of the screen to go on in another ([Tuner.lifts], [Tuner.puts]). */
class Lifted internal constructor(internal val on: On) {
    val card: Card get() = on.card
    val session: Session get() = on.session
    val paused: Boolean get() = on.paused
}

/** Nobody answers. [answered]: they do again, and the rest is an ordinary tune. */
internal class Lost(val since: Long, var want: Want, val job: Job, var answered: Boolean = false)

/**
 * It does not play, and what the screen says about it. [resume] is what OK goes on with, [back] what comes back with the app: nothing after
 * somebody stopped it.
 */
internal class Failure(val trouble: Trouble, val resume: Want?, val back: Left?) {
    fun armed(option: String) = Failure(trouble.copy(armed = option), resume, back)
}
