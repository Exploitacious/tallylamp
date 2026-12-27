package tallylamp.core.tune

import kotlin.math.round
import tallylamp.core.wire.Beat
import tallylamp.core.wire.TracksChoice

/** What somebody can do about a place on purpose, as Beat.act names it. What the screen does by itself is none of these. */
enum class Act(val word: String) { PLAY("play"), PAUSE("pause"), SEEK("seek"), NEXT("next") }

/** That somebody did it, and when by [TuneClock.now]. */
internal class Did(val act: Act, val at: Long)

/**
 * What the server has not heard yet about one session. Places depend on it (ARCHITECTURE.md, "Whose place it is"): beats are
 * numbered, an act is told again until a beat with it was answered, and what a lost beat carried goes into the next one.
 */
internal class Ledger(private val clock: TuneClock) {
    /** A beat, and what it answers for. [acted]: when somebody last did something about this place, heard or not. */
    inner class Told internal constructor(val beat: Beat, val acted: Long?, private val did: Did?, private val dropped: Int) {
        private var counted = false

        /** The server answered. An act that came after it was sent is still to be told. */
        fun heard() {
            counted = true
            if (this@Ledger.did === did) this@Ledger.did = null
        }

        /** Nobody answered: it counts again. */
        fun lost() {
            if (counted) return
            counted = true
            watched += beat.played
            touched = touched || beat.touch
            droppedBefore = minOf(droppedBefore, dropped - beat.drops)
            beat.chose?.let { chose = it.over(chose) }
        }
    }

    private var seq = 0
    private var watched = 0.0
    private var touched = false
    private var did: Did? = null
    private var chose: TracksChoice? = null
    private var droppedBefore = 0
    private var sent: Told? = null

    fun watch(seconds: Double) {
        watched += seconds
    }

    fun touch() {
        touched = true
    }

    fun act(did: Did) {
        this.did = did
    }

    fun choose(choice: TracksChoice) {
        chose = (chose ?: TracksChoice()).over(choice)
    }

    /**
     * [last]: the last word about this session, which has to count also when the server has long let go of it (Beat.late). It says then
     * when somebody last did something here, [acted], although that was heard. And it carries what the beat before it did, when that has no
     * answer yet: there is nobody who could say it again. [front]: of several pictures of the screen it is the large one.
     */
    fun tell(key: String, state: String, place: PlayerPlace, acted: Long?, last: Boolean = false, front: Boolean = false): Told {
        if (last) sent?.lost()
        val since = did?.at ?: acted
        val beat = Beat(
            seq = ++seq,
            pos = place.at,
            state = state,
            played = round(watched * 10) / 10,
            ahead = round(place.ahead * 10) / 10,
            drops = maxOf(0, place.dropped - droppedBefore),
            touch = touched,
            act = did?.act?.word.orEmpty(),
            ago = if (since != null && (did != null || last)) ago(clock.now - since) else 0.0,
            late = if (last) ago(0) else 0.0,
            key = key,
            chose = chose,
            front = front,
        )
        watched = 0.0
        touched = false
        chose = null
        droppedBefore = place.dropped
        return Told(beat, since, did, place.dropped).also { sent = it }
    }

    /** This choice with what a [later] one says over it. */
    private fun TracksChoice.over(later: TracksChoice?) =
        if (later == null) this else TracksChoice(audio = later.audio.ifEmpty { audio }, text = later.text.ifEmpty { text })
}

/** Milliseconds as Beat.ago and Beat.late have them: never 0, which would say that nothing is known. */
internal fun ago(ms: Long): Double = maxOf(0.01, round(ms / 10.0) / 100)
