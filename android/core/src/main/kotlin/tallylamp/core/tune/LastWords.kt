package tallylamp.core.tune

import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.Beat

/**
 * The last words about films, for as long as nobody has heard them. A film plays on for minutes from the box's memory when the house is
 * away, somebody pauses it and goes, and then the house would know nothing of all that. So the last word of every film is written down before it
 * is said, survives a crash and a night without power, and is said again until the house has answered. Whether it still counts by then is for the
 * house to decide (lateBeat in internal/play/place.go): somebody may have watched on elsewhere.
 *
 * They belong to one person. Said while somebody else is in front of the screen, they would move that one's places.
 */
internal class LastWords(
    private val scope: CoroutineScope,
    private val house: TuneHouse,
    private val clock: TuneClock,
    private val time: HouseTime,
    unheard: List<Unheard>,
    /** The house has said what time it is. */
    private val told: (Long) -> Unit,
    /** Writes them down: called with every change. */
    private val keep: () -> Unit,
) {
    /** [at] and [acted] by [TuneClock.now]; [at] is null while it is only known by a date of the house, and not what time it is there now. */
    private class Word(val session: String, val beat: Beat, val at: Long?, val acted: Long?, val written: Unheard)

    private var words = unheard.map { resolved(it) }
    private val one = Mutex() // at a time, and in the order in which they were said
    private var insisting: Job? = null

    val all: List<Unheard> get() = words.map { it.written }

    /** Nobody is to say anything now: it is not clear who is in front of the screen. */
    var silent = false

    /** A word about a title takes the place of an older one, which it goes on from. [acted]: when somebody last did something about it. */
    fun add(session: String, beat: Beat, acted: Long?) {
        words = (words.filter { it.beat.key != beat.key } + Word(session, beat, clock.now, acted, write(session, beat, acted))).takeLast(MOST)
        keep()
    }

    /** As it is written down, said just now. */
    fun write(session: String, beat: Beat, acted: Long?) = Unheard(session, beat, time.date(clock.now), acted?.let(time::date))

    /** The house has said what time it is: all dates can be put right. */
    fun date() {
        if (words.isEmpty()) return
        words = words.map { w ->
            if (w.at == null) resolved(w.written)
            else Word(w.session, w.beat, w.at, w.acted, w.written.copy(at = time.date(w.at), acted = w.acted?.let(time::date)))
        }
        keep()
    }

    private fun resolved(u: Unheard): Word {
        if (u.at.house && !time.sure) return Word(u.session, u.beat, at = null, acted = null, u)
        val acted = u.acted?.let(time::then)
        // An act that nobody can date must not count for more than one that somebody can.
        return Word(u.session, if (acted != null) u.beat else u.beat.copy(act = ""), time.then(u.at) ?: clock.now, acted, u)
    }

    /** What the house could not take in about this title. */
    fun about(key: String): Beat? = words.lastOrNull { it.beat.key == key }?.beat

    /**
     * Says what is unheard, about one title (with a show, all its episodes: which one is next depends on them) or about all of them. Null
     * when that worked, otherwise why the house could not be asked anything. A house that answers and has trouble of its own is no reason to wait.
     */
    suspend fun tell(title: String? = null): Failed? {
        fun due() = words.filter { title == null || show(it.beat.key) == show(title) }
        return if (due().isEmpty()) null else one.withLock { say(::due) } // whoever wants a channel does not wait for words about films
    }

    private suspend fun say(due: () -> List<Word>): Failed? {
        if (due().any { it.at == null } && !silent) sure()?.let { return it }
        for (word in due()) {
            if (silent) return null
            val said = word.at ?: continue
            val beat = word.beat.copy(late = ago(clock.now - said), ago = word.acted?.let { ago(clock.now - it) } ?: 0.0)
            val answer = house.end(word.session, beat) // which also gives back the line, if that session still has it
            if (answer.heard) {
                words = words.filter { it.session != word.session || it.beat !== word.beat }
                keep()
            } else if (answer !is Failed.Refused || answer.status != INTERNAL) {
                return answer as Failed
            }
        }
        return null
    }

    /** Asks what time it is by the house, when nobody has said so yet. Why not, when that came to nothing. */
    suspend fun sure(): Failed? {
        if (time.sure) return null
        return when (val now = house.now()) {
            is Good -> null.also { told(now.value) }
            is Failed -> now
        }
    }

    /** Says them all now, and again in a while when nobody listens, whether the app is on the screen or not. */
    fun insist() {
        insisting?.cancel()
        if (words.isEmpty()) return
        insisting = scope.launch {
            var wait = FIRST
            repeat(TIMES) {
                tell()
                if (words.isEmpty()) return@launch
                delay(wait)
                wait = minOf(wait * 2, LAST)
            }
        }
    }

    fun stop() {
        silent = true
        insisting?.cancel()
    }

    private companion object {
        const val MOST = 8
        val FIRST = 5.seconds
        val LAST = 60.seconds
        const val TIMES = 12
        const val INTERNAL = 500

        fun show(key: String) = key.substringBefore('/')
    }
}

/**
 * The house itself has said something to it, if only no. Who stands in front of a house that is away, a house that is just starting, and
 * one that no longer knows this screen have taken nothing in.
 */
internal val Answer<*>.heard: Boolean
    get() = when (this) {
        is Good -> true
        is Failed.Refused -> status < 500 && !signedOut
        is Failed -> false
    }
