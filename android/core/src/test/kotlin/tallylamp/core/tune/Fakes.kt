package tallylamp.core.tune

import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.junit.Assert.assertEquals
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Beat
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Caps
import tallylamp.core.wire.Card
import tallylamp.core.wire.Conflict
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Line
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Program
import tallylamp.core.wire.Quality
import tallylamp.core.wire.SeekRequest
import tallylamp.core.wire.Session
import tallylamp.core.wire.Stopped

/** The evening begins here, unix seconds. */
const val EVENING = 1_931_124_600L

val nobody = Failed.Unreachable(Failed.GONE, "Can't reach Tallylamp.")
val caps = Caps(nativeHls = false, mse = false, hevc = true, hevc10 = true, av1 = false, ac3 = true, eac3 = true, hdr = true, maxHeight = 2160)

fun channel(n: Int) = Card(key = "c:us:$n", kind = "channel", title = "Channel $n", number = n)
fun film(key: String = "m:the-lantern-1978") = Card(key = key, kind = "film", title = "The Lantern")
fun sheet(vararg options: ConflictOption, title: String = "Mila is watching Otter Lane") =
    Conflict(id = "q1", title = title, body = "", holder = Line(state = "busy", say = "Kitchen: Otter Lane"), options = options.toList())

/** What the box remembers for the one person of most tests. */
val MemoryOfNothing.now get() = people[""]

/** A server that answers when a test says so, or as [plays] says. */
@OptIn(ExperimentalCoroutinesApi::class)
class FakeHouse(private val scope: TestScope) : TuneHouse {
    class Call(val request: PlayRequest, val seek: SeekRequest? = null, val session: String = "") {
        val answer = CompletableDeferred<PlayAnswer>()
        var takenBack = false
    }

    val calls = mutableListOf<Call>()

    /** Null: the test answers by hand. */
    var plays: ((PlayRequest) -> PlayAnswer?) = { null }
    var seeks: ((SeekRequest) -> PlayAnswer?) = { null }

    /** An answer comes although the question was taken back: it had crossed with that on the way. */
    var deaf = false
    val beats = mutableListOf<Pair<String, Beat>>()
    var beating: suspend (String, Beat) -> Answer<BeatReply> = { _, _ -> Good(BeatReply(ok = true)) }
    val ended = mutableListOf<Pair<String, Beat?>>()
    var ending: suspend (String, Beat?) -> Answer<Unit> = { _, _ -> Good(Unit) }

    /** What was asked and told, in the order in which it was heard: "play c:us:1", "beat s1", "end s1". */
    val log = mutableListOf<String>()
    var line: Answer<Line> = Good(Line(state = "free", say = "Free"))
    var lines = 0
    var numbers: suspend (String) -> Answer<List<Card>> = { Good(emptyList()) }
    val replies = mutableListOf<Pair<String, String>>()

    override suspend fun play(request: PlayRequest, deadline: Duration) = ask(Call(request), deadline, plays(request))
    override suspend fun seek(session: String, request: SeekRequest, deadline: Duration) =
        ask(Call(PlayRequest(target = tallylamp.core.wire.Target(""), caps = caps, quality = ""), request, session), deadline, seeks(request))

    private suspend fun ask(call: Call, deadline: Duration, now: PlayAnswer?): PlayAnswer {
        calls += call
        log += if (call.seek == null) "play ${call.request.target.key}" else "seek ${call.session}"
        now?.let { call.answer.complete(it) }
        return try {
            if (deaf) withContext(NonCancellable) { call.answer.await() }
            else withTimeoutOrNull(deadline) { call.answer.await() } ?: PlayAnswer.Not(Failed.Unreachable(Failed.LATE, "Too late."))
        } catch (e: CancellationException) {
            call.takenBack = true
            throw e
        }
    }

    override suspend fun beat(session: String, beat: Beat): Answer<BeatReply> {
        beats += session to beat
        log += "beat $session"
        return beating(session, beat)
    }

    override suspend fun end(session: String, last: Beat?): Answer<Unit> {
        ended += session to last
        log += "end $session"
        return ending(session, last)
    }

    override suspend fun line(): Answer<Line> {
        lines++
        return line
    }

    override suspend fun now(): Answer<Long> {
        log += "now"
        return if (there) Good(EVENING + scope.currentTime / 1000) else nobody
    }

    /** Whether it says what time it is. */
    var there = true
    override suspend fun numbers(digits: String) = numbers.invoke(digits)
    override suspend fun reply(prompt: String, option: String): Answer<Unit> {
        replies += prompt to option
        return Good(Unit)
    }

    val last get() = calls.last()
}

/** A player whose picture comes when a test says so, and that plays along with the clock. */
open class FakePlayer(private val clock: TuneClock) : TunePlayer {
    override val reports = MutableSharedFlow<PlayerReport>(extraBufferCapacity = 64)
    val opened = mutableListOf<Media>()
    var closed: Boolean? = null // with the picture kept or not
    var playing = false
    var stuck = false
    val seeks = mutableListOf<Double>()

    /** What can be reached without the server. */
    var listed: ClosedFloatingPointRange<Double> = 0.0..Double.MAX_VALUE
    var dropped = 0
    private var at = 0.0
    private var since = 0L
    val media get() = opened.last().id

    override fun open(media: Media) {
        opened += media
        closed = null
        stuck = false
        playing = media.play
        val live = media.session.live
        go(media.start ?: live?.let { it.edge - 12.0 } ?: 0.0)
        since = Long.MAX_VALUE // nothing moves before the first picture
    }

    fun show(id: Long = media) {
        since = clock.now
        reports.tryEmit(PlayerReport.Shown(id))
    }

    private fun go(to: Double) {
        at = to
        since = clock.now
    }

    private fun now() = if (playing && !stuck && since <= clock.now) at + (clock.now - since) / 1000.0 else at

    override fun play() {
        if (!playing) go(at)
        playing = true
        reports.tryEmit(PlayerReport.Moves(media))
    }

    override fun pause() {
        go(now())
        playing = false
    }

    /** False: what is there has to be fetched first, and that takes a while. */
    var arrives = true

    override fun seek(to: Double): Boolean {
        if (to !in listed) return false
        seeks += to
        go(to)
        if (arrives) reports.tryEmit(PlayerReport.Arrived(media))
        return true
    }

    override fun toEdge() = opened.last().session.live!!.let { go(it.edge + (clock.now - 0) / 1000.0 - 12.0) }

    override fun close(keepPicture: Boolean) {
        closed = keepPicture
        playing = false
    }

    /** It helps itself to a new decoder and cannot say where it is. */
    var lost = false
    var ahead = 11.04
    override fun place() = if (opened.isEmpty()) null else PlayerPlace(if (lost) -1.0 else now(), ahead = ahead, dropped = dropped)

    fun starve() {
        go(now())
        stuck = true
        reports.tryEmit(PlayerReport.Starves(media))
    }

    fun breaks(why: Broken) {
        go(now())
        stuck = true
        reports.tryEmit(PlayerReport.Broke(media, why))
    }
}

/** A tuner with a house and a player, in time that a test moves by hand. */
@OptIn(ExperimentalCoroutinesApi::class)
class Evening(val scope: TestScope, val memory: MemoryOfNothing = MemoryOfNothing(), who: String = "") {
    /** How far the clock on the box is from the time. */
    var wrong: Duration = Duration.ZERO
    val clock = object : TuneClock {
        override val now get() = scope.currentTime
        override val wall get() = EVENING * 1000 + scope.currentTime + wrong.inWholeMilliseconds
    }
    val house = FakeHouse(scope)
    val player = FakePlayer(clock)
    val events = MutableSharedFlow<HouseEvent>(extraBufferCapacity = 64)
    val tuner = Tuner(scope.backgroundScope, house, player, events, memory, clock, Random(1), who) { caps }
    val state get() = tuner.state.value
    private var sessions = 0

    init {
        tuner.ring = RingOf((1..5).map(::channel))
        settle()
    }

    /** Everything that is due now. */
    fun settle() = scope.runCurrent()

    /** Up to and with that moment. */
    fun pass(time: Duration) {
        scope.advanceTimeBy(time)
        scope.runCurrent()
    }

    fun pass(ms: Int) = pass(ms.milliseconds)

    fun live(card: Card, id: String = "s${++sessions}", start: Double = 0.0, windowStart: Long = now() - 600, catchup: Int = 0, ends: Long = 0, line: String = "720p50, stereo", /** Of the archive: how far that has come in. */ here: Long = 0) = Session(
        id = id, key = card.key, kind = "channel", mode = "hls", url = "/m/token/index.m3u8", card = card, start = start,
        live = LiveInfo(
            windowStart = windowStart, edge = if (here > 0) here else now(), ends = ends, now = if (here > 0) now() else 0, catchup = catchup,
            programs = listOf(Program(now() - 5400, now() - 1800, "Early"), Program(now() - 1800, now() + 1800, "Evening Watch"), Program(now() + 1800, now() + 5400, "Late")),
        ),
        quality = Quality(measured = true), path = "as is", line = line,
    )

    fun movie(card: Card = film(), id: String = "s${++sessions}", start: Double = 0.0, next: Card? = null) = Session(
        id = id, key = card.key, kind = "film", mode = "hls", url = "/m/token/index.m3u8", card = card, start = start, duration = 6900.0,
        quality = Quality(measured = true), path = "repackaged", next = next, line = "1080p",
    )

    /** Unix seconds. */
    fun now() = EVENING + scope.currentTime / 1000

    /** The server gives what was asked for last, and the picture comes. */
    fun gives(session: Session, picture: Boolean = true): Session {
        house.last.answer.complete(PlayAnswer.Playing(session))
        settle()
        if (picture) {
            player.show()
            settle()
        }
        return session
    }

    /** A channel is on. */
    fun watching(n: Int = 1, long: Duration = Duration.ZERO, catchup: Int = 0): Session {
        tuner.play(channel(n))
        settle()
        val s = gives(live(channel(n), catchup = catchup))
        assertEquals(Phase.PLAYING, state.phase)
        pass(long)
        return s
    }

    fun watchingFilm(start: Double = 0.0, next: Card? = null): Session {
        tuner.play(film())
        settle()
        return gives(movie(start = start, next = next))
    }

    fun tell(event: HouseEvent) {
        events.tryEmit(event)
        settle()
    }

    /** Somebody ends the session that is on. */
    fun stops(session: String, title: String = "Sam switched to Harbor News", options: List<ConflictOption> = emptyList()) =
        tell(HouseEvent.Ended(Stopped(session = session, title = title, saved = true, resume = state.card, options = options)))

    val asked get() = house.calls.map { it.request.target.key }
}

fun evening(memory: MemoryOfNothing = MemoryOfNothing(), who: String = "", test: suspend Evening.() -> Unit) = runTest(timeout = 20.seconds) { Evening(this, memory, who).test() }
