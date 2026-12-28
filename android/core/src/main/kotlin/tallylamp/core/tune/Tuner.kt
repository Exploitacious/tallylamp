package tallylamp.core.tune

import kotlin.math.abs
import kotlin.math.floor
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import tallylamp.core.locks.shut
import tallylamp.core.wire.LockOpen
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Beat
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Caps
import tallylamp.core.wire.Card
import tallylamp.core.wire.Command
import tallylamp.core.wire.Conflict
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.SeekRequest
import tallylamp.core.wire.Session
import tallylamp.core.wire.Stage
import tallylamp.core.wire.Stopped
import tallylamp.core.wire.Target
import tallylamp.core.wire.TracksChoice

/**
 * What plays on this screen, from a press on the remote to the last word to the server. It knows no Android and draws nothing:
 * keys come in as calls, [player] shows the picture, and what a screen has to draw comes out as one [state].
 *
 * It lives on one thread. [scope] has to run there, and every call has to come from there: in the app the main thread, so a press
 * is in [state] before the call returns. Nothing here waits for the network while a key is being handled.
 *
 * One session per screen is the server's rule: something new is asked for with `replace` and the last beat of what is on, which
 * plays on until the new one is sure (web/src/lib/player/player.svelte.ts does the same).
 *
 * What it is at is in a [Seat]. Parts with a life of their own are beside it: [Telling] (beats and the last word), [LastWords] (what nobody
 * has heard yet), [Been] (channels to go back to), [Numbers] and [Prompts].
 */
class Tuner(
    private val scope: CoroutineScope,
    private val house: TuneHouse,
    private val player: TunePlayer,
    events: Flow<HouseEvent>,
    private val memory: TuneMemory = MemoryOfNothing(),
    private val clock: TuneClock = TuneClock.System,
    private val random: Random = Random.Default,
    /** The profile that is on this screen (Boot.profile). When that changes: [change] and [person]. */
    private var who: String = "",
    /** It is a picture beside the one the screen is on: it takes the line from nobody, and what this box cannot decode is not converted for it (docs/LINE.md, "A second picture"). */
    private val second: Boolean = false,
    private val caps: suspend () -> Caps,
) {
    private val shown = MutableStateFlow(TunerState())
    val state: StateFlow<TunerState> = shown.asStateFlow()

    /** The list the arrows go through. The guide sets it to the group a channel was picked from. */
    var ring: Ring = NOWHERE
    var settings = TuneSettings()
        set(new) {
            val was = field
            field = new
            if (new.private != was.private) act(person = false) {
                if (new.private) on?.private = true // the house says the same of what plays when the switch is turned on. Turned off, that stays as it is
                remember()
            }
        }

    /** The session of another picture of this screen, when there is one: empty when this one is alone. */
    var beside: () -> String = { "" }

    /** After a program from the past it goes on by itself ([onward]). Not when somebody wants to sleep at its end. */
    var goesOn = true

    /** Somebody is asked who they are. Until they have said it, nobody else puts something on here: it would play behind the question, for whoever answers it. */
    var asks = false

    /** Where a typed number leads. Null: that channel is tuned to. The guide goes to its row instead, for as long as it has the keys. */
    var toNumber: ((Card) -> Unit)? = null

    private val desk = Desk(scope, clock, ::publish)
    private val time = HouseTime(clock)
    private val been = Been(desk, { settings }, ::remember)
    private val numbers = Numbers(desk, house, tune = { card -> toNumber?.invoke(card) ?: tuneTo(card, By.PICK) }, say = { say(it, "warn") })
    private val prompts = Prompts(desk, time) { open(Want(it, null, again = true, acted = on?.acted, private = settings.private, since = clock.now)) }
    private lateinit var words: LastWords

    private val seat = Seat(clock, time, player, been)
    private var on by seat::on
    private var opening by seat::opening
    private var question by seat::question
    private var asked by seat::asked
    private var failure by seat::failure
    private var lost by seat::lost
    private var shut by seat::shut
    private var passing by seat::passing
    private var left by seat::left
    private var muted by seat::muted
    private val telling = Telling(desk, house, seat, { words }, ::remember, ::leads, ::replied)
    private var said: Said? = null
    private var written: Remembered? = null

    /** What stands on the box while somebody watches privately: how things were before. Null while nobody does. */
    private var before: Remembered? = null
    private var ahead: Ahead? = null
    private var hidden = false
    private var slept = false
    private var tries = 0 // to get something back, since it last played for a while

    private var medias = 0L
    private var saids = 0L
    private var lastZap = NEVER
    private var lastSkip = NEVER
    private var zapTimer: Job? = null
    private var farTimer: Job? = null
    private var watch: Job? = null
    private var hungry: Job? = null
    private var retry: Job? = null
    private var quiet = QUIET
    private var touched = clock.now
    private var safe: String? = null // what this screen could not decode as it is
    private val revived = HashMap<Broken, Long>()

    /** What came about a session before the server's answer that names it: the two travel on different connections. */
    private val early = object : LinkedHashMap<String, HouseEvent>() {
        override fun removeEldestEntry(eldest: Map.Entry<String, HouseEvent>) = size > 8
    }

    init {
        settleIn()
        publish()
        scope.launch(start = CoroutineStart.UNDISPATCHED) { player.reports.collect { report(it) } }
        scope.launch(start = CoroutineStart.UNDISPATCHED) { events.collect { heard(it) } }
        scope.launch {
            while (true) {
                delay(TICK)
                tick()
            }
        }
        scope.launch {
            while (true) {
                delay(BEAT)
                telling.beat()
                waitsBeside()
                remember()
            }
        }
    }

    // ================ what somebody does ================

    /** Any key at all: somebody is there. The other calls say it themselves. */
    fun touch() {
        touched = clock.now
        slept = false
        on?.ledger?.touch()
    }

    /**
     * Plays something: a channel, a program from the past ([Target.start] and stop), a film from where they were or, with
     * [Target.at], from there. Pressed again while it is on, it only goes on.
     */
    fun play(target: Target, card: Card? = null) = act {
        val o = on
        val plain = target.at == null && target.start == 0L && target.source.isEmpty()
        when {
            plain && opening?.want?.let { it.target == target && !it.again } == true -> Unit // the same press twice
            plain && opening == null && question == null && lost == null && o != null && o.want.target.key == target.key && !o.over && o.shaken == null && (o.growing || o.live == null) -> goOn(Act.PLAY)
            else -> open(want(target, card))
        }
    }

    fun play(card: Card) = play(card.play ?: Target(card.key), card)

    /**
     * To the next channel of the [ring], or the one before. The first press tunes at once. The ones that follow closely, and
     * those of a key that is held down ([repeat]), only name the channel, and it is asked for when they stop.
     */
    fun zap(by: Int, repeat: Boolean = false) = act {
        val from = passing ?: opening?.want?.card ?: question?.card ?: lost?.want?.card ?: on?.card ?: failure?.trouble?.resume ?: seat.near ?: been.last ?: return@act
        // Without a list to go through the server names the neighbours. Those of an episode are episodes, and not for the arrows.
        val beside = on?.session?.takeIf { passing == null && isChannel(from) && it.card.key == from.key }
        // From a game, or a channel of another group, it goes on where they last were in this one.
        val to = ring.beside(from.key, by) ?: (if (by > 0) beside?.next else beside?.prev) ?: been.all.firstNotNullOfOrNull { ring.beside(it.key, by) } ?: return@act
        val now = clock.now
        val runs = repeat || now - lastZap < RUN.inWholeMilliseconds
        lastZap = now
        numbers.clear()
        zapTimer?.cancel()
        if (!runs) {
            tuneTo(to, By.PASSING)
            return@act
        }
        takeBack()
        endTrip()
        passing = to
        zapTimer = desk.later(RUN) {
            passing = null
            tuneTo(to, By.PASSING)
        }
    }

    /** Back to the channel before this one. Pressed while another one is on its way, to the one that is still on. */
    fun previousChannel() = act {
        seat.back()?.let { tuneTo(it, By.PREVIOUS) }
    }

    /**
     * A digit of a channel's number. Number entry is all here and in [TunerState.typed], which shows what the digits can become: whoever
     * reads the keys only says which digit it was. The first match is taken after a moment, or with [take].
     */
    fun digit(d: Int) = act { numbers.digit(d) }

    fun eraseDigit() = act { numbers.erase() }

    /** OK while digits are shown. */
    fun take() = act { numbers.take() }

    /** They went on to something else, or thought better of it. */
    fun dropDigits() = act { numbers.clear() }

    fun pause() = act { stand() }

    fun resume() = act { goOn(Act.PLAY) }

    fun toggle() = act { turn() }

    private fun turn() {
        val moves = seat.coming()?.paused?.not() ?: on?.let { !it.paused && !it.finished && !it.over } ?: false
        if (moves) stand() else goOn(Act.PLAY)
    }

    /** To a second of a film, or a moment of a channel in unix time. Asked again before it is there, the last one counts. */
    fun seek(to: Double) = act { go(to) }

    /** From where they are, or from where they are going when they press faster than the picture follows. */
    fun skip(by: Double) = act {
        val o = on ?: return@act
        // Presses that ran into the beginning of the reel still count, so that enough of them lead into the archive.
        val from = o.wish?.takeIf { by < 0 && clock.now - lastSkip < TAPS.inWholeMilliseconds } ?: o.aim ?: o.seen.at
        lastSkip = clock.now
        go(from + by)
    }

    /** From the start: of the film, or of the program that is on. */
    fun startOver() = act {
        val o = on ?: return@act
        val live = o.live
        if (live == null) {
            go(0.0)
            return@act
        }
        val at = o.aim ?: o.seen.at
        val program = live.programs.firstOrNull { it.s <= at && at < it.e } ?: return@act
        // Here already: a short way. Otherwise the server finds it, on the reel of an earlier visit or in the archive.
        if (program.s >= live.windowStart && o.pictured && opening == null && lost == null && !o.over && player.seek(program.s.toDouble())) went(o, program.s.toDouble())
        else open(want(Target(seat.channelOf(o), start = program.s, stop = program.e), o.card))
    }

    /** To the newest picture of the channel. */
    fun toLive() = act { on?.let(::live) }

    private fun live(o: On) {
        if (!o.growing || o.archive || o.over || seat.coming() != null) {
            if (o.live != null) open(want(Target(seat.channelOf(o)), o.card))
            return
        }
        farTimer?.cancel()
        player.toEdge()
        o.aim = null
        o.held = false
        o.trip = false
        o.following = true
        o.seen = o.seen.copy(at = seat.edge(o) - o.lag)
        did(o, Act.SEEK)
        goOn(null)
    }

    /** On with what comes after this. [taken]: somebody took the offer. Otherwise it began by itself, after a countdown. */
    fun next(taken: Boolean) = act {
        val o = on ?: return@act
        val to = o.session.next ?: return@act
        if (taken) did(o, Act.NEXT)
        open(Want(to.play ?: Target(to.key), to, again = !taken, acted = o.acted, private = settings.private || !taken && o.private, since = clock.now))
    }

    fun before() = act { on?.session?.prev?.let { open(want(it.play ?: Target(it.key), it)) } }

    /**
     * On with what follows a stretch of the past, across programs and up to live. It was opened beside this one a little before its end, where the house could do that, and otherwise is asked for now.
     */
    fun onward() = act(person = false) { on?.let(::rollsOn) }

    /**
     * Another app of this box plays it from here on. What is on ends with its last word, and the address in the answer is good only while that app fetches from it (docs/API.md, "Another app plays it"): no beat is
     * sent for it, and nothing ends it but the next play. What was on waits here, a movie standing still: how far they came over there nobody can say.
     */
    suspend fun handOut(target: Target, card: Card?): PlayAnswer {
        val o = on?.takeUnless { it.over }
        var last: Ledger.Told? = null
        act {
            takeBack()
            last = o?.let { telling.tell(it, last = true) }
        }
        val answer = house.play(
            PlayRequest(target, caps(), "original", replace = o?.session?.id.orEmpty(), last = last?.beat, private = settings.private, external = true, still = settings.still, stillMinutes = settings.stillMinutes),
            ANSWERS,
        )
        act(person = false) {
            if (o != null && last != null) telling.heardOrNot(o, last!!, answer)
            if (answer !is PlayAnswer.Playing || on !== o) return@act
            val was = o?.let(seat::leftOf) ?: left
            o?.over = true // over there already
            clear()
            left = was?.copy(paused = was.paused || !was.live)
            remember()
        }
        return answer
    }

    // ================ from one picture of the screen to another ================

    /** Whether [lifts] would find something: a picture is there, and nothing else is on its way. */
    val canLift: Boolean get() = on.let { it != null && !it.over && it.pictured } && !seat.busy() && lost == null

    /**
     * What is on, taken out as it stands to go on in another picture of this screen ([puts] of its tuner). The session is the same, so nobody is told that anything has ended. This one has nothing then; its player runs
     * on with the old picture until something else is put there, or it is stopped.
     */
    fun lifts(): Lifted? {
        val o = on?.takeIf { canLift } ?: return null
        act(person = false) {
            seat.placeOf(o)
            telling.watched(o)
            dropAhead()
            settle()
            been.stopCounting()
            on = null
        }
        return Lifted(o)
    }

    /** What was taken out goes on nowhere after all: the screen was left before another picture had it. It ends where it was, and the line is given back. */
    fun drops(it: Lifted) = act(person = false) {
        it.on.aim = seat.placeOf(it.on, player = false) // this player shows something else by now, and is not to be asked
        telling.end(it.on)
    }

    /** Nobody sees it for now, such as one of several while another has the whole screen: it stands still, and that is nobody's doing. */
    fun rests() = act(person = false) {
        val o = on?.takeIf { it.pictured && !it.paused && !it.over && !it.finished } ?: return@act
        stands(o)
        o.byItself = true
        player.pause()
        telling.beat()
    }

    /** It is seen again and goes on where it stood; a channel that was live is live. Not when somebody has paused it. */
    fun wakesUp() = act(person = false) {
        val o = on?.takeIf { it.paused && it.byItself } ?: return@act
        val live = o.growing && !o.archive
        if (o.over || live) {
            o.byItself = false
            o.paused = false
            if (o.over) seat.here()?.let { open(renewal(o, if (live) Target(seat.channelOf(o), source = it.source) else it)) } else live(o)
        } else wentOn(o, person = false).also { player.play() }
    }

    /** Goes on here with what another picture had. [instead]: what was here until now, as far as going back to a channel is concerned. */
    fun puts(it: Lifted, instead: Lifted? = null) = act(person = false) {
        val o = it.on
        takeBack()
        endLoss()
        question = null
        asked = null
        failure = null
        left = null
        val at = seat.placeOf(o, player = false)
        o.media = ++medias
        o.want = o.want.copy(target = if (o.live == null) o.want.target.copy(key = o.key, at = at) else o.want.target, since = clock.now, choice = "", conflict = "")
        o.tuning = Tuning(stage = "picture", since = clock.now, again = true, quiet = true)
        o.trip = false
        o.held = false
        o.aim = null
        o.starving = null
        o.broken = null
        if (instead != null && instead.card.key != o.card.key) been.leaves(instead.card, stood = true, By.PICK)
        been.on(o.card)
        on = o
        player.open(Media(o.media, o.session, at, play = !o.paused, stocked = true))
        remember()
        guard(o)
    }

    /** Another copy of the film, or another feed of the channel, at the same place. */
    fun useSource(source: String) = act {
        safe = null
        seat.here()?.let { open(want(it.copy(source = source), on?.card)) }
    }

    /** Somebody picked a sound or subtitles: languages, and "off" for no subtitles. It is remembered for the show. */
    fun chose(audio: String = "", text: String = "") = act { on?.ledger?.choose(TracksChoice(audio, text)) }

    /** Stops, keeps the place and gives the line back. */
    fun stop() = act { putDown() }

    /**
     * Takes one of the options of a question or of a trouble. One that would end the picture of somebody who cannot be asked only
     * says so the first time.
     */
    fun choose(option: String) = act {
        val q = question
        val f = failure
        val of = q?.conflict?.options ?: f?.trouble?.options ?: return@act
        val o = of.firstOrNull { it.id == option } ?: return@act
        val armed = if (q != null) q.armed else f?.trouble?.armed
        if (o.confirm.isNotEmpty() && armed != o.id) {
            if (q != null) question = q.copy(armed = o.id) else failure = f?.armed(o.id)
            return@act
        }
        if (q != null) {
            if (q.askingUntil != null) return@act
            val target = o.target ?: q.target
            val card = if (target.key == q.target.key) q.card else (q.conflict.holder.card ?: q.conflict.free.firstOrNull { it.key == target.key })
            open(Want(target, card, choice = o.id, conflict = q.conflict.id, private = settings.private || asked?.private == true, since = clock.now), asking = q.takeIf { o.id == ASK })
        } else {
            val target = o.target ?: f?.resume?.target ?: return@act
            open(Want(target, f?.resume?.card?.takeIf { it.key == target.key }, choice = o.id, private = settings.private || f?.resume?.private == true, since = clock.now))
        }
    }

    /**
     * What a PIN had opened here has shut again: the screen went on from the one channel it was for, or its time is over. Nothing that is remembered says what was on it from here on. What still plays goes
     * on, and is still named.
     */
    fun shuts() = act(person = false) {
        val plays = on?.takeUnless { it.over }?.card?.key
        fun gone(c: Card) = if (c.key == plays) c else c.shut()
        fun gone(w: Want) = w.copy(card = w.card?.let(::gone))
        fun gone(l: Left) = l.copy(card = gone(l.card))
        been.veil(::gone)
        passing = passing?.let(::gone)
        seat.near = seat.near?.let(::gone)
        left = left?.let(::gone)
        question = question?.let { it.copy(card = it.card?.let(::gone)) }
        asked = asked?.let(::gone)
        shut = shut?.let { (s, w) -> s.copy(card = s.card?.let(::gone)) to gone(w) }
        lost?.let { it.want = gone(it.want) }
        failure = failure?.let { f ->
            val trouble = f.trouble.copy(resume = f.trouble.resume?.let(::gone), free = f.trouble.free.map(::gone))
            Failure(trouble, f.resume?.let(::gone), f.back?.let(::gone))
        }
        remember()
    }

    /** Somebody gave the PIN for what was locked: the same is asked for once more, whether they had pressed for it or stood before it in passing. */
    fun unlocked() = act {
        val want = shut?.second ?: failure?.takeIf { it.trouble.code == Failed.LOCKED }?.resume ?: return@act
        open(want.copy(again = false, quietly = false, since = clock.now))
    }

    /** Closes a question or a trouble, or leaves the PIN be. What was on goes on; after a trouble nothing is. */
    fun dismiss() = act {
        if (shut != null) {
            shut = null
            if (on != null) mend()
        } else if (question != null) {
            if (question?.askingUntil != null) takeBack()
            question = null
            asked = null
            if (on == null || on?.over == true) clear() else mend()
        } else if (failure != null) {
            clear()
        }
    }

    fun answer(prompt: String, option: String) = act {
        val p = prompts[prompt] ?: return@act
        prompts.withdraw(prompt)
        val o = p.options.firstOrNull { it.id == option } ?: return@act
        scope.launch {
            // Somebody else may have answered first, or the time was up: then the house has gone on without this.
            val no = house.reply(prompt, option) as? Failed ?: return@launch
            act(person = false) { if (no is Failed.Unreachable) say(no.say, "warn") }
        }
        o.play?.let { open(want(it, null)) }
    }

    fun forgetRecent(key: String) = act { been.forget(key) }

    // ================ the app comes and goes ================

    /** Another app is in front, and no small picture stays. The line is given back at once; what was on is remembered. */
    fun appHidden() = act(person = false) {
        if (hidden) return@act
        hidden = true
        prompts.clear()
        putDown(seat.goesOn() ?: left) // a film may be waiting for a word since yesterday
    }

    /** The screen goes dark, or the box to sleep. Until somebody presses a key it counts as nobody being there. */
    fun screenAsleep() {
        appHidden()
        slept = true
    }

    /**
     * The app is in front, whatever comes on in it or not. From here on what plays is given back when it is left, a phone is listened to, and somebody who wants the line is heard. [appShown] says that too.
     */
    fun inFront(attended: Boolean = !slept) = act(person = false) { front(attended) }

    private fun front(attended: Boolean) {
        hidden = false
        if (attended) {
            slept = false
            touched = clock.now
        }
        words.insist()
    }

    /**
     * The app is in front again and what was on comes back. [attended]: somebody did that. A box that woke by itself, or that an HDMI
     * port woke, never takes a line that somebody has. A film stands still then, at their place, and none runs for an empty room.
     */
    fun appShown(attended: Boolean = !slept) = act(person = false) {
        front(attended)
        if (on == null && opening == null && lost == null && failure == null) left?.let { comeBack(it, attended) }
    }

    /** At the start of the app: what a crash or an update interrupted a moment ago, otherwise the last channel. Without [titles] it is the channel, whatever was on after it. */
    fun openLast(attended: Boolean = true, titles: Boolean = true) {
        if (left?.let { it.live || titles && lately(it) } != true) seat.lastChannel()?.let { left = it }
        appShown(attended)
    }

    /** The same with one channel that somebody chose for every start. It is no press either: a busy line stays whose it is. */
    fun openOn(channel: Card, attended: Boolean = true) {
        if (on == null && opening == null) left = Left(channel.play ?: Target(channel.key), channel, live = true, at = time.date(clock.now))
        appShown(attended)
    }

    /** What the app would come up with: something that was on, or a channel from before. */
    val hasLast: Boolean get() = left != null || seat.lastChannel() != null

    /** The recent channels as anybody may know them, the last first: what is watched privately is in none of them. */
    val openRecents: List<Card> get() = before?.recents ?: if (secret) written?.recents.orEmpty() else been.recents

    /** The house has not heard yet where somebody stopped in a movie or a recording. */
    val owes: Boolean get() = words.all.isNotEmpty()

    /** The box is on a network again: whatever waits for the next try stops waiting. */
    fun networkBack() = act(person = false) {
        atOnce()
        words.insist()
    }

    private fun atOnce() {
        val l = lost ?: return
        if (l.answered || opening != null) return
        l.job.cancel()
        tryAgain(l)
    }

    // ================ who is there ================

    /**
     * Somebody else is chosen for this screen. [choose] asks the house for it (HouseClient.choose) and returns who is there now, or null when
     * it came to nothing, after a wrong PIN for one: then all goes on as it was.
     *
     * The house takes a word about a place for the word of whoever is on the screen when it comes. So what this person has seen and done is
     * told before that, nothing is told while it is not sure whose it would be, and what was not heard waits until they are back. When [choose]
     * gets no answer it has to find out (HouseClient.boot) before it returns: the house may have done it all the same.
     */
    suspend fun change(choose: suspend () -> String?) {
        withTimeoutOrNull(A_WORD) {
            on?.beating?.join()
            telling.beat()?.join()
            words.tell()
        }
        muted = true
        words.silent = true
        act(person = false) { hush() }
        withContext(NonCancellable) { // whoever leaves the picker now may have been taken for the other one already
            try {
                choose()?.let {
                    muted = false
                    person(it)
                }
            } finally {
                muted = false
                words.silent = false
                act(person = false) { // it may have needed something meanwhile
                    mend()
                    atOnce()
                }
            }
        }
    }

    /** Nothing that is still on its way may arrive after somebody else was chosen. What it carried is told later. */
    private fun hush() {
        opening?.let {
            val want = it.want
            takeBack()
            if (question == null) lose(want)
        }
        on?.let(telling::hush)
    }

    /**
     * This person is on the screen now, as the house has it: after [change], and when it says so by itself (a profile was taken away). What the box
     * remembers is theirs alone: the last channel, the one before, recent ones, and what was on. Nothing comes on by this call; [openLast] does that.
     */
    fun person(id: String) = act(person = false) {
        if (id == who) return@act
        val was = seat.goesOn() ?: left
        // The house has ended it, because it was the other one's. What it has not heard of it is not to be said now.
        words.stop()
        hush()
        on?.let { if (!it.over) telling.keepWord(it) }
        prompts.clear()
        zapTimer?.cancel()
        passing = null
        numbers.clear()
        clear()
        left = was
        remember()

        before = null
        who = id
        ring = NOWHERE // it may lead to what is not for them
        said = null
        safe = null
        telling.unheard = 0
        tries = 0
        lastZap = NEVER
        revived.clear()
        early.clear()
        settleIn()
        words.insist()
    }

    private fun settleIn() {
        val had = memory.read(who)
        written = had
        left = had?.left
        been.read(had)
        seat.near = null
        lateinit var mine: LastWords
        mine = LastWords(scope, house, clock, time, had?.unheard.orEmpty(), ::itIs) { if (words === mine) remember() }
        words = mine
    }

    // ================ opening ================

    private fun want(target: Target, card: Card?, by: By = By.PICK) = Want(target, card?.known(), by, private = settings.private, since = clock.now)

    private fun tuneTo(card: Card, by: By) {
        val o = on
        // All the way round, or back before anything had come of it.
        if (o != null && o.card.key == card.key && !o.over && o.shaken == null && o.broken == null && opening == null && question == null && lost == null && o.growing) {
            passing = null
            return
        }
        open(want(card.play ?: Target(card.key), card, by))
    }

    /** Takes back what was asked for and has not been answered. */
    private fun takeBack() {
        val o = opening ?: return
        o.job?.cancel()
        o.last?.lost() // it may never have arrived, and the server counts no more time than has passed
        opening = null
        on?.shaken = clock.now
        if (question?.askingUntil != null) question = question?.copy(askingUntil = null)
    }

    /** They wanted to go to a moment that only the server could have taken them to, and now they want something else. */
    private fun endTrip() {
        farTimer?.cancel()
        val o = on ?: return
        if (!o.trip) return
        o.trip = false
        o.aim = null
        seat.where()?.let { o.seen = it }
    }

    /** [under]: nobody pressed for it, and the words about what did not come stay on the screen until it has a picture. */
    private fun open(want: Want, asking: Question? = null, under: Failure? = null) {
        if (muted) return
        retry?.cancel()
        if (under == null) quiet = QUIET
        want.card?.let { if (it.kind == "channel") seat.near = it }
        zapTimer?.cancel()
        passing = null
        numbers.clear()
        takeBack()
        dropAhead()
        val o = on?.takeUnless { it.over }
        val last = o?.let { telling.tell(it, last = true) } // where they were going counts
        endTrip()
        if (!want.again) endLoss()
        question = asking?.copy(askingUntil = clock.now + ASK_TIME.inWholeMilliseconds, armed = null)
        failure = under
        left = null
        shut = null
        val next = Opening(if (want.again) want else want.copy(acted = clock.now), Tuning(say = want.say, since = want.since, again = want.again), last)
        opening = next
        if (o != null && last != null) telling.ahead(o, last)
        next.job = scope.launch {
            if (want.quietly && !mayTake(next)) return@launch
            val answer = ask(next, o, asking != null)
            act(person = false) {
                if (opening !== next) return@act
                if (o != null && last != null) telling.heardOrNot(o, last, answer)
                opening = null
                answered(next, answer)
                cameTo(next)
            }
        }
    }

    private suspend fun ask(next: Opening, replaces: On?, asks: Boolean): PlayAnswer {
        // What nobody has heard about this title comes first, or it would begin where the house last knew of.
        words.tell(next.want.target.key)?.let { return PlayAnswer.Not(it) }
        // By what the house dated, nobody can say how long ago it was before it is known what time it is there.
        if (next.want.acted == null && next.want.from?.acted?.house == true) words.sure()?.let { return PlayAnswer.Not(it) }
        val want = next.want
        // The house could not take it in: then the place travels with what is asked for.
        val untold = words.about(want.target.key)?.takeIf { want.target.at == null }
        val takes = if (next.last != null) replaces?.session?.id.orEmpty() else ""
        val other = beside()
        return house.play(
            PlayRequest(
                target = if (untold != null) want.target.copy(at = untold.pos) else want.target,
                caps = caps(),
                quality = settings.quality,
                choice = want.choice,
                conflict = want.conflict,
                replace = takes,
                // Whoever takes the place of the large picture is the large one, with all that belongs to it. Only when there is none to take the place of, the others have to be named, or they would end.
                beside = if (second || takes.isEmpty()) other else "",
                front = !second && other.isNotEmpty(),
                last = next.last?.beat,
                again = want.again,
                ago = if (want.again) acted(want)?.let { ago(clock.now - it) } ?: 0.0 else 0.0,
                safe = safe != null && safe == want.target.key,
                still = settings.still,
                stillMinutes = settings.stillMinutes,
                private = want.private,
            ),
            deadline = if (asks) ANSWERS + ASK_TIME else ANSWERS,
        )
    }

    private fun acted(want: Want): Long? = want.acted ?: want.from?.acted?.let(time::then)

    private fun answered(o: Opening, answer: PlayAnswer) {
        when (answer) {
            is PlayAnswer.Playing -> took(o, answer.session)
            is PlayAnswer.Asked -> refused(o.want, answer.conflict)
            is PlayAnswer.Not -> failed(o.want, answer.why)
        }
    }

    /** What becomes of what is still on, when nothing came of the other. */
    private fun cameTo(next: Opening) {
        val o = on ?: return
        if (o.over || o.want === next.want || opening != null || lost != null) return
        if (next.want.did?.act == Act.PAUSE && !o.paused) stand() // they paused, and may have left the room
        mend()
    }

    /** What the player gave up on while something else was on its way. No picture stands there without a word. */
    private fun mend() {
        val o = on ?: return
        if (seat.busy() || lost != null || o.over) return
        val why = o.broken
        if (why != null) broke(o, why) else if (o.starving != null) starve(o)
    }

    /** The server has it. What was on before is over there now. */
    private fun took(o: Opening, session: Session) {
        dropAhead()
        var old = on
        val card = session.card.known()
        question = null
        asked = null
        if (!o.want.quietly) failure = null
        if (inTheOpen(o.want, session)) old = null
        if (old != null && old.card.key != card.key) been.leaves(old.card, old.pictured && old.want.by != By.PASSING, o.want.by)
        been.on(card)
        val stood = old?.takeIf { o.want.renews && it.pictured }?.let(seat::placeOf)
        val next = On(++medias, session, o.want, clock, o.tuning)
        next.acted = acted(o.want)
        o.want.did?.let(next.ledger::act)
        on = next
        telling.unheard = 0
        lost?.answered = true
        if (!time.sure) scope.launch { words.sure() } // from now on there are places to be dated
        val live = session.live
        // A channel begins where its list says. A moment of the past has to be said: the list may hold hours before it.
        val asked = if (live == null) o.want.from?.pos?.takeIf { it > 0 && session.start == 0.0 } ?: session.start else On.goal(session).takeIf { session.start > On.NEAR || live.ends > 0 || next.archive }
        // While the same was opened anew the picture went on. It goes on from there, and not from where it was when that was asked for.
        val start = if (asked != null && stood != null && (live == null || stood >= live.windowStart && stood <= maxOf(live.edge, live.ends).toDouble())) stood else asked
        if (start != null) next.seen = next.seen.copy(at = start)
        player.open(Media(next.media, session, start, play = !next.paused))
        remember()
        when (val e = early.remove(session.id)) {
            is HouseEvent.Ended -> stopped(next, e.stopped)
            is HouseEvent.Staged -> staged(e.stage)
            else -> guard(next)
        }
    }

    /** No wait without an end. Whose doing it is, is asked and not guessed: the house knows how far it has come. */
    private fun guard(o: On) {
        watch?.cancel()
        watch = scope.launch {
            delay(o.want.since + NO_BYTES.inWholeMilliseconds - clock.now)
            while (true) {
                val tuning = o.tuning
                if (on !== o || tuning == null) return@launch
                if (muted) {
                    delay(TICK)
                    continue
                }
                val told = telling.tell(o)
                val answer = house.beat(o.session.id, told.beat)
                var wait = Duration.ZERO
                act(person = false) {
                    if (on !== o || o.tuning == null) return@act
                    if (answer !is Good) {
                        told.lost()
                        if (opening == null) lose(o.want)
                        return@act
                    }
                    told.heard()
                    val r = answer.value
                    val stopped = r.stopped
                    if (stopped != null) return@act stopped(o, stopped)
                    if (r.live != null || r.fetch != null) o.tuning = o.tuning?.copy(stage = "picture")
                    val stage = o.tuning?.stage
                    val until = when (stage) {
                        "picture" -> 80.seconds
                        "bytes" -> 45.seconds
                        else -> Duration.ZERO
                    }
                    wait = (o.want.since + until.inWholeMilliseconds - clock.now).milliseconds
                    if (wait.isPositive() || opening != null) return@act
                    fail(
                        when (stage) {
                            "picture" -> Trouble("no_picture", "The video didn't reach this device in time.", resume = o.card)
                            "bytes" -> Trouble("no_picture", "The stream arrived, but it had no video.", resume = o.card)
                            else -> Trouble("provider", "The provider isn't answering.", resume = o.card)
                        },
                        o.want,
                    )
                }
                if (!wait.isPositive()) return@launch
                delay(wait)
            }
        }
    }

    /** What stood in the way, in the server's words. */
    private fun refused(want: Want, c: Conflict) {
        val choices = c.options.filter { it.id != AGAIN }
        when {
            // Somebody has it, and it was only a look.
            choices.isNotEmpty() && failure != null && want.quietly -> triesAgain(failure!!)
            choices.isNotEmpty() && want.quietly -> hold(want, sentence(c.title, c.body))
            // The provider, not a person: one sentence, and one button to try again.
            choices.isEmpty() && c.options.isNotEmpty() -> fail(Trouble("provider", sentence(c.title, c.body), resume = want.card, free = c.free), want)
            want.quietly -> hold(want, sentence(c.title, c.body))
            // A promise ("We'll tell you when it's free") and no question.
            choices.isEmpty() -> {
                question = null
                asked = null
                say(sentence(c.title, c.body), "good")
                if (on == null || on?.over == true) clear()
            }
            else -> {
                question = Question(c, want.card, want.target)
                asked = want
            }
        }
    }

    private fun failed(want: Want, why: Failed) {
        question = null
        asked = null
        failure?.let { if (passes(why)) return triesAgain(it) } // it was a look, and nobody was there to answer
        if (why is Failed.Refused && why.code == Failed.LOCKED) return locked(want, why)
        val o = on
        if (passes(why)) revived.clear() // that was no try
        when {
            // It runs by itself, from memory or again, and then there is nothing to be got back yet.
            passes(why) && want.renews && o?.moves == true && o.broken == null -> endLoss()
            passes(why) -> lose(want, (why as? Failed.Refused)?.retryAfter)
            // Nobody has that moment any more. The channel runs on, so this is what is left of it.
            want.runsOn && want.target.start > 0 && why.code == PART_GONE -> {
                say(why.say, "warn")
                open(want.copy(target = want.target.copy(start = 0, stop = 0), from = null, paused = false, say = "", since = clock.now))
            }
            // It was refused before anything was touched: what is on stays on.
            o != null && o.pictured && !o.over && (!want.again || want.retried) -> {
                endLoss()
                o.shaken = clock.now
                say(why.say, "warn")
            }
            else -> fail(Trouble(why.code, why.say, resume = want.card), want, never = why is Failed.Refused && why.status in 400..499)
        }
    }

    /**
     * The house has locked it. Whoever pressed for it is asked for a PIN, and has lost nothing when they leave that be: what was on goes on under it. In passing it is a stop like any other, and there the
     * last channel does not play on behind a closed lock. What comes back by itself only says that it is locked.
     */
    private fun locked(asked: Want, why: Failed.Refused) {
        // Whatever this TV was told of it while it was open is not said over the pad. A channel's card that says nothing of what is on has nothing to lose.
        val want = asked.copy(card = asked.card?.let { if (it.kind == "channel" && it.on == null) it else it.copy(lock = LockOpen).shut() })
        val o = on
        val pressed = want.by != By.PASSING && (!want.again || want.renews && !want.quietly)
        if (!pressed || o == null || o.over || want.renews) fail(Trouble(Failed.LOCKED, why.say, resume = want.card, key = why.key), want, never = true) else endLoss()
        if (pressed) shut = Shut(why.key, why.say, want.card, want.target) to want
    }

    /**
     * Says so, and lets go of the line: a screen that does not play should not hold it. The last picture stays under the words. It is
     * tried again when the app comes back, unless it can [never] be.
     */
    private fun fail(trouble: Trouble, want: Want, never: Boolean = false) {
        // A provider that has nothing now may have it in a minute, and then it comes on without a press. A film waits for one.
        val t = trouble.copy(again = !never && trouble.code in COMES_AGAIN && want.card?.let(::isChannel) == true)
        val o = on
        val back = if (want.renews && o != null) seat.leftOf(o) else seat.leftOf(want)
        if (o != null) {
            if (!o.over) telling.end(o)
            if (isChannel(o.card) && o.pictured && t.resume != null && t.resume.key != o.card.key) been.previous = o.card // it never got to a picture: one press leads back
        }
        val resume = t.resume?.at(back.target)
        standsUnder(Failure(t.copy(resume = resume), Want(back.target, resume, runsOn = back.live, private = want.private || settings.private, since = 0), if (never) seat.lastChannel() else back))
    }

    private fun standsUnder(f: Failure?) {
        dropAhead()
        settle()
        endLoss()
        been.stopCounting()
        on = null
        player.close(keepPicture = true)
        if (f == null) return
        question = null
        asked = null
        failure = f
        triesAgain(f)
    }

    /**
     * Looks by itself whether what did not come is there by now. The words stay as they are meanwhile, and so does what has the focus. A line that somebody has is not taken for it, and an
     * empty room is not waited in for ever.
     */
    private fun triesAgain(f: Failure) {
        retry?.cancel()
        if (!f.trouble.again) return
        retry = desk.later(quiet) {
            quiet = minOf(quiet * 3 / 2, QUIET_MOST)
            if (failure !== f || on != null || seat.busy() || clock.now - touched > ALONE.inWholeMilliseconds) return@later
            f.resume?.let { open(it.copy(again = true, quietly = true, since = clock.now), under = f) }
        }
    }

    // ================ nobody there ================

    /** A line that somebody has stays theirs. False when it does, or when nobody could say. */
    private suspend fun mayTake(next: Opening): Boolean {
        val answer = house.line()
        var may = false
        act(person = false) {
            if (opening !== next) return@act
            when (answer) {
                is Failed -> {
                    opening = null
                    lose(next.want)
                }
                is Good -> {
                    val line = answer.value
                    // Watching along takes nothing from anybody, and what comes in for later gives way by itself.
                    may = line.state != "busy" || line.mine || line.use == "fetch" || line.card?.key == next.want.target.key
                    if (!may) {
                        opening = null
                        failure?.let(::triesAgain) ?: hold(next.want, line.say)
                    }
                }
            }
        }
        return may
    }

    private fun hold(want: Want, say: String) {
        val film = want.from?.takeIf { want.quietly && !it.live } ?: return fail(Trouble("busy", say, resume = want.card), want)
        // Nobody has asked for it yet, so nobody has to read who has the line: it waits, as after a night.
        clear()
        left = film
        remember()
    }

    private fun lately(was: Left) = clock.now - (time.then(was.at) ?: clock.now) <= COMES_BACK.inWholeMilliseconds

    private fun comeBack(was: Left, attended: Boolean) {
        // Where there is a place, it waits for somebody, and after hours for a word from them: TunerState.left. A channel does not wait
        // that long. Then it is on at now.
        val fresh = lately(was)
        val place = !was.live || was.target.start > 0 && fresh
        if (place && (!fresh || !attended && was.live)) return
        val want = Want(was.target, was.card, again = true, quietly = !attended, runsOn = was.live, private = settings.private, since = clock.now)
        // For an empty room a film stands where they were: whoever comes sees their picture, and one press goes on.
        open(if (place) want.copy(from = was, paused = was.paused || !attended) else want.copy(target = was.target.copy(start = 0, stop = 0), acted = was.acted?.let(time::then)))
    }

    /** Written with everything that changes it, so that a crash or a cut of the power loses nothing. */
    private fun remember() {
        val unheard = words.all + listOfNotNull(on?.takeUnless { it.over }?.unheard)
        if (secret) {
            if (before == null) before = written ?: Remembered()
        } else if (before != null) {
            before?.let(been::read) // what was on meanwhile is in no row of this box, and neither is it what the app comes up on
            if (left != null) left = before?.left
            before = null
        }
        // Of what is watched privately nothing is written, and what was there before it stays there.
        val now = before?.copy(unheard = unheard) ?: Remembered(seat.goesOn() ?: left, been.last, been.previous, been.recents, unheard)
        if (written?.let { it.says(now) } == true) return
        written = now
        memory.write(who, now.plain())
    }

    /**
     * Something is watched privately, or about to be, or stands on the screen in the words for why it does not come. It is what somebody left as much as if it played, and none of that is written down when they
     * turn the switch off under it.
     */
    private val secret: Boolean
        get() = settings.private || on?.private == true || opening?.want?.private == true || lost?.want?.private == true || asked?.private == true || failure?.resume?.private == true || shut?.second?.private == true

    /** What is on, or stands here in words, is nobody's business: whoever writes down where somebody is on this box leaves that out as well. */
    val hides: Boolean get() = secret

    /** The first thing that anybody may know of after something private: from here on it is as it was before that. */
    private fun inTheOpen(next: Want, session: Session): Boolean {
        val was = before?.takeIf { !settings.private && !next.private && !session.private } ?: return false
        been.stopCounting()
        been.read(was)
        // The last channel before all that is the one before this.
        was.last?.takeIf { it.key != session.card.key }?.let { been.leaves(it, stood = true, By.PICK) }
        before = null
        return true
    }

    /** The same but for its times, which move with every look. Now and then they are worth a write too: by them it is decided what comes back. */
    private fun Remembered.says(now: Remembered): Boolean {
        val a = left
        val b = now.left
        if (a == null || b == null) return this == now
        fun near(x: Dated?, y: Dated?, by: Duration) = x == y || x != null && y != null && x.house == y.house && abs(x.unix - y.unix) < by.inWholeMilliseconds
        return this == now.copy(left = b.copy(at = a.at, acted = a.acted, pos = a.pos)) && abs(a.pos - b.pos) < A_PLACE && near(a.at, b.at, STALE) && near(a.acted, b.acted, TICK)
    }

    // ================ a house that cannot be reached ================

    /** A house that is away or just starting, or what stands in front of it and says so. */
    private fun passes(why: Failed) = when (why) {
        is Failed.Unreachable -> true
        is Failed.Refused -> why.status in PASSING_TROUBLE
        is Failed.Garbled -> why.status in PASSING_TROUBLE
    }

    /** Tries again by itself, sooner first and then every 15 s, for as long as the app is on the screen. */
    private fun lose(want: Want, after: Duration? = null) {
        val had = lost
        had?.job?.cancel()
        settle()
        // The first time it may only have been a hiccup: that is over in a moment.
        val wait = after ?: minOf(FIRST_TRY * (1 shl minOf(tries, 6)), LAST_TRY) * (0.8 + random.nextDouble() * 0.4)
        tries++
        lost = Lost(had?.since ?: clock.now, want, desk.later(wait) { lost?.let { tryAgain(it) } })
    }

    private fun tryAgain(l: Lost) {
        if (passing != null) return // the finger is on its way to something else, which is asked for in a moment
        // After a long time away nobody can say who is still in front of it, or who has the line by now.
        val alone = l.want.quietly || clock.now - maxOf(l.since, touched) > ALONE.inWholeMilliseconds
        open(l.want.again(quietly = alone, now = clock.now))
    }

    private fun endLoss() {
        lost?.job?.cancel()
        lost = null
    }

    /** The player gave up, or the server has forgotten the session: a fresh one at the same place, with the last picture still there. */
    private fun revive(o: On, why: Broken) {
        if (seat.busy() || seat.coming()?.renews == false) { // which includes something else that waits for the house
            o.broken = why
            return
        }
        val target = seat.here() ?: return
        if (o.paused && why == Broken.GONE) {
            telling.keepWord(o)
            words.insist()
            o.over = true // the server let it go while nobody was watching. It is asked for again when somebody is
            return
        }
        val lately = revived[why]?.let { clock.now - it < LATELY.inWholeMilliseconds } == true
        revived[why] = clock.now
        val again = renewal(o, target)
        when (why) {
            Broken.NETWORK -> {
                o.broken = why
                lose(again)
            }
            Broken.PICTURE ->
                // The house has better things to do than to convert a second picture, and could make the first one stutter with it.
                if (safe != target.key && !second) {
                    safe = target.key
                    open(again)
                } else {
                    fail(Trouble("broken", "This doesn't play on this device. Another version may.", resume = o.card), again)
                }
            else -> if (lately) fail(Trouble("gone", "This isn't available right now.", resume = o.card), again) else open(again)
        }
    }

    private fun renewal(o: On, target: Target) =
        Want(target, o.card, o.want.by, again = true, renews = true, runsOn = o.growing, paused = o.paused, acted = o.acted, say = "Reconnecting", private = o.private, since = clock.now)

    // ================ moving around in it ================

    /**
     * Pause and play while the picture is on its way, for the first time or again: it comes as they left it, and what they did counts from
     * now. False when nothing is.
     */
    private fun onTheWay(paused: Boolean, act: Act): Boolean {
        val want = seat.coming() ?: return false
        if (want.paused == paused) return true
        val did = Did(act, clock.now)
        opening?.let { it.want = it.want.copy(paused = paused, did = did, acted = did.at) }
        lost?.let { it.want = it.want.copy(paused = paused, did = did, acted = did.at) }
        val o = on
        if (o == null || o.over || !seat.same(want, o)) return true
        telling.watched(o)
        o.paused = paused
        o.byItself = false
        o.acted = did.at
        o.ledger.act(did)
        if (paused) player.pause() else if (o.broken == null && !o.held) player.play()
        telling.beat()
        return true
    }

    private fun stand() {
        if (onTheWay(paused = true, Act.PAUSE)) return
        val o = on ?: return
        stands(o)
        o.byItself = false
        did(o, Act.PAUSE)
        player.pause()
        telling.beat()
    }

    private fun stands(o: On) {
        telling.watched(o)
        o.paused = true
        o.following = false
        o.starving = null // a picture that stands on purpose wants for nothing
        hungry?.cancel()
    }

    private fun goOn(why: Act?) {
        if (onTheWay(paused = false, Act.PLAY)) return atOnce()
        val o = on
        val f = failure
        when {
            f != null -> f.resume?.let { open(it.copy(since = clock.now)) }
            (o == null || o.over) && question != null -> Unit
            o == null -> left?.let { open(want(it.target, it.card).copy(runsOn = it.live)) }
            o.over -> seat.here()?.let { open(want(it, o.card)) } // it was let go while nobody watched
            else -> {
                if (why != null) did(o, why)
                telling.watched(o)
                o.paused = false
                o.byItself = false
                val live = o.live
                if (o.finished) {
                    go(live?.windowStart?.toDouble() ?: 0.0)
                } else if (live != null && o.aim == null && o.seen.at < live.windowStart) {
                    go(live.windowStart + 2.0) // paused for so long that this part has left the reel
                }
                o.finished = false
                if (!o.held) player.play()
                telling.beat()
            }
        }
    }

    private fun go(to: Double) {
        val o = on ?: return
        val want = seat.coming()
        if (!o.pictured || o.stopped || o.over && question != null || want != null && !seat.same(want, o) && opening?.trip != true) return
        val live = o.live
        val from = if (live == null) 0.0 else if (live.catchup > 0) Double.NEGATIVE_INFINITY else live.windowStart + 1.0 // without an archive the reel is all there is
        val until = when {
            live == null -> if (o.session.duration > 0) o.session.duration - 0.5 else Double.POSITIVE_INFINITY
            o.archive -> seat.edge(o)
            o.growing -> seat.edge(o) - o.lag
            else -> live.ends - 1.0
        }
        // The archive gets a moment only a while after it was on air. What is between that and the reel nobody has, so it goes to where the reel begins.
        val young = live != null && o.growing && live.catchup > 0 && seat.edge(o) - to < YOUNG
        o.wish = to.takeIf { young && !o.archive && live != null && to < live.windowStart }
        val aim = if (o.wish != null) live!!.windowStart + 1.0 else to.coerceIn(from, maxOf(from, until))
        if (o.archive && young && to > live!!.edge - A_LITTLE) return live(o) // the next there is after what is here
        farTimer?.cancel()
        if (o.over) { // the server let it go while it was paused, so there is nothing here to move around in
            did(o, Act.SEEK)
            o.aim = aim
            telling.keepWord(o) // no beat can say it any more, and they may never see a picture from there
            seat.here()?.let { open(want(it, o.card).copy(renews = true, runsOn = o.growing, paused = o.paused)) }
            return
        }
        if (want != null && seat.same(want, o)) return comesThere(o, aim, want)
        takeBack() // another moment that the server is still looking for
        if (player.seek(aim)) went(o, aim) else {
            did(o, Act.SEEK)
            o.aim = aim
            o.following = false
            o.finished = false
            if (live == null) {
                // The list is still being written: the picture holds, and goes there as soon as it can. That they want to is told now.
                holds(o)
                telling.beat()
            } else {
                // Not on this reel. That is a trip for the server, so it waits until the pressing stops; and what is still coming in
                // is given a moment to get there by itself.
                o.trip = true
                val soon = (!o.growing || o.archive) && aim > live.edge && aim - live.edge < SOON_HERE
                farTimer = desk.later(if (soon) COMING else FAR) { far(o, aim) }
            }
        }
    }

    /** It is being opened anew, or waits for that: at this place, then. */
    private fun comesThere(o: On, aim: Double, want: Want) {
        did(o, Act.SEEK)
        o.aim = aim
        o.following = false
        o.finished = false
        holds(o)
        val there = want.copy(target = seat.here() ?: return, acted = o.acted, since = clock.now)
        lost?.want = there
        if (opening != null) open(there) else telling.beat()
    }

    private fun holds(o: On) {
        telling.watched(o)
        o.held = true
        player.pause()
    }

    private fun went(o: On, to: Double) {
        did(o, Act.SEEK)
        o.aim = to
        o.following = false
        o.trip = false
        if (o.finished || o.held) {
            o.finished = false
            o.held = false
            if (!o.paused) player.play()
        }
    }

    /** The place they wanted to go to may have come in. */
    private fun reach(o: On) {
        val aim = o.aim ?: return
        if (!o.held && !o.trip || opening != null || !player.seek(aim)) return
        farTimer?.cancel()
        o.held = false
        o.trip = false
        if (!o.paused) player.play()
    }

    private fun far(o: On, wish: Double) {
        if (on !== o || opening != null || o.over || muted) return
        // The house gives what it has when only some seconds of it are missing at the beginning. Asked for a moment just before this stretch it would give this very stretch again, and nobody would ever get back over the border.
        val border = o.live?.takeIf { it.before != null }?.windowStart?.toDouble()
        val to = if (border != null && wish < border && border - wish < OVER_THE_BORDER) border - OVER_THE_BORDER else wish
        val told = telling.tell(o, last = true)
        val say = if (to < o.seen.at) "Going back" else "Going there"
        val want = Want(o.want.target.copy(key = seat.channelOf(o), start = floor(to).toLong()), o.card, o.want.by, runsOn = o.growing, paused = o.paused, acted = o.acted, say = say, private = o.private, since = clock.now)
        val next = Opening(want, Tuning(stage = "opening", say = want.say, since = want.since), told, trip = true)
        opening = next
        next.job = scope.launch {
            val answer = house.seek(o.session.id, SeekRequest(floor(to).toLong(), told.beat), ANSWERS)
            act(person = false) {
                if (opening !== next) return@act
                telling.heardOrNot(o, told, answer)
                opening = null
                endTrip()
                val no = (answer as? PlayAnswer.Not)?.why
                if (no is Failed.Refused && !passes(no) && no.code != Failed.LOCKED && !o.over) say(no.say, "warn") // it is not there; what was on still is
                else if (no is Failed.Refused && no.code == Failed.LOCKED && !o.over) locked(want.copy(by = By.PICK), no)
                else answered(next, answer)
                cameTo(next)
            }
        }
    }

    private fun did(o: On, act: Act) {
        val did = Did(act, clock.now)
        o.ledger.act(did)
        o.acted = did.at
    }

    // ================ what the player says ================

    private fun report(r: PlayerReport) = act(person = false) {
        val o = on ?: return@act
        if (r.media != o.media) return@act
        telling.watched(o)
        when (r) {
            is PlayerReport.Shown -> if (o.tuning != null) pictured(o)
            is PlayerReport.Moves -> moves(o)
            is PlayerReport.Starves -> if (o.pictured && !o.paused && !o.held && o.starving == null) {
                o.starving = clock.now
                starve(o)
                if (o.archive) telling.beat() // whether more of it is on its way, only the house knows
            }
            is PlayerReport.Arrived -> {
                if (o.held || o.trip) return@act
                o.aim = null
                o.starving = null
                seat.where()?.let { o.seen = it }
                telling.beat()
            }
            is PlayerReport.Grew -> reach(o)
            is PlayerReport.Stood -> if (!o.paused) { // else it is what we told it to do
                if (r.person) {
                    touch()
                    stand()
                } else {
                    stands(o)
                    o.byItself = true
                    comesAs(o, paused = true)
                    telling.beat()
                }
            }
            is PlayerReport.WentOn -> wentOn(o, r.person)
            is PlayerReport.Finished ->
                if (o.growing) { // the reel stopped here. The server says why, or the next beat does
                    o.starving = o.starving ?: clock.now
                    if (!ranOut(o, all = true)) starve(o)
                    telling.beat()
                } else {
                    o.finished = true
                    telling.beat()
                }
            is PlayerReport.Broke -> broke(o, r.why)
        }
    }

    private fun wentOn(o: On, person: Boolean) {
        if (o.over) player.pause() // the server let it go, so it has to be opened anew first: nobody could be told where it is
        when {
            person -> {
                touch()
                if (o.paused || o.finished) goOn(Act.PLAY)
            }
            !o.paused -> Unit
            o.byItself -> {
                o.paused = false
                o.byItself = false
                comesAs(o, paused = false)
                if (o.over) seat.here()?.let { open(renewal(o, it)) } else telling.beat()
            }
            else -> player.pause() // somebody paused it since
        }
    }

    /** When it is just being opened anew, it comes back the way it stands here. */
    private fun comesAs(o: On, paused: Boolean) {
        opening?.let { if (seat.same(it.want, o)) it.want = it.want.copy(paused = paused) }
        lost?.let { if (seat.same(it.want, o)) it.want = it.want.copy(paused = paused) }
    }

    private fun moves(o: On) {
        o.starving = null
        hungry?.cancel()
        if (o.broken == Broken.NETWORK) o.broken = null
        if (opening == null && lost?.let { !it.answered && it.want.renews } == true) endLoss() // it helped itself
    }

    private fun pictured(o: On) {
        o.tuning = null
        failure = null
        quiet = QUIET
        telling.begins()
        watch?.cancel()
        endLoss()
        revived.keys.retainAll { clock.now - revived.getValue(it) < LATELY.inWholeMilliseconds }
        seat.where()?.let { o.seen = it }
        been.count(o.card)
        if (o.live != null && o.session.line.isEmpty()) telling.beat() // it was opened before anybody knew what comes in
    }

    private fun broke(o: On, why: Broken) {
        if (o.over) return
        o.broken = why
        if (seat.busy()) return // what comes next is on its way
        when (why) {
            // Over: somebody may have stopped it on purpose, and then it stays stopped. The house knows.
            Broken.GONE -> if (o.pictured) {
                o.starving = o.starving ?: clock.now
                starve(o)
                telling.beat()
            } else {
                revive(o, why)
            }
            Broken.LEFT_BEHIND -> {
                val first = o.live?.windowStart
                if (first == null || !player.seek(first + 2.0)) revive(o, Broken.GONE) else {
                    o.broken = null
                    o.seen = o.seen.copy(at = first + 2.0)
                }
            }
            else -> revive(o, why)
        }
    }

    /** It stands still. After a while that is not a short breath any more. */
    private fun starve(o: On) {
        hungry?.cancel()
        hungry = scope.launch {
            delay(A_BREATH)
            publish() // now it is worth a word
            delay(STARVED - A_BREATH)
            act(person = false) {
                if (on !== o || o.starving == null || o.over || lost?.want?.renews == true) return@act
                // A film that waits for the line says so, and waits. A channel that has stopped sending goes on where it stands: opened anew, it would play once more what they have seen.
                if (o.film?.waiting.isNullOrEmpty() && !(seat.silent(o) && o.broken == null)) revive(o, o.broken ?: Broken.NETWORK) else starve(o)
            }
        }
    }

    private fun tick() = act(person = false) {
        val o = on ?: return@act
        if (!o.pictured) return@act
        nears(o)
        o.steady = if (o.moves && lost == null) o.steady + 1 else 0
        if (o.steady >= SETTLED) tries = 0 // what was wrong before is over
        seat.where()?.let { o.seen = it.copy(at = o.aim ?: it.at) }
        telling.watched(o)
        if (o.following && o.moves && o.aim == null) {
            val behind = seat.edge(o) - o.seen.at
            if (behind < FOLLOWS) o.lag = maxOf(0.0, behind) else o.following = false // it stalled so often that this is not live any more
        }
        ends(o)
    }

    /** The archive has given what it has, and little of that is left to play. While it still comes in, as in its first seconds, being near its end says nothing. */
    private fun ends(o: On) {
        val given = o.archive && o.dry && clock.now - o.grew > GIVEN.inWholeMilliseconds
        if (given && !o.paused && !o.held && !o.finished && o.aim == null && seat.toPlay(o) < NEARLY_OUT) ranOut(o)
    }

    /**
     * What the archive has of this program is played, and what comes after it was on air so short a while ago that the archive gets it in a minute or two. Nobody looks at one frame for that long:
     * it goes on with the channel itself, while the rest of what is here still plays. What lies between the two cannot be had, and that is said. [all]: the archive has ended for good, however
     * long ago that was on air. False: this is no such end, and somebody has to wait.
     */
    private fun ranOut(o: On, all: Boolean = false): Boolean {
        if (!o.archive || o.ranOut || seat.busy() || lost != null || o.over || !all && seat.edge(o) - o.seen.at > NOT_YET) return false
        o.ranOut = true
        say("That's all catch-up has so far. Continuing with live TV.", "info")
        open(Want(Target(seat.channelOf(o), source = o.want.target.source), o.card, o.want.by, again = true, retried = true, acted = o.acted, private = o.private, since = clock.now))
        return true
    }

    // ================ on through the archive ================

    /** Other pictures stand beside this one, and it is what the screen is on. */
    private fun leads() = !second && beside().isNotEmpty()

    /** The end of a stretch of the past comes near: what follows it is opened beside it, so that nobody waits at the border. */
    private fun nears(o: On) {
        val live = o.live ?: return
        val after = live.after ?: return
        val left = live.ends - o.seen.at
        val had = ahead?.takeIf { it.of === o }
        // Whoever stands still, or has gone back, may be a long time there, and what was opened would come in meanwhile, for hours.
        if (live.ends == 0L || !goesOn || o.paused || left > LONG_BEFORE) return dropAhead()
        if (o.finished || o.aim != null || o.held || o.over || seat.busy() || lost != null) return
        if (had == null) {
            if (left > SOON) return
            val want = Want(after.target, o.card, o.want.by, again = true, acted = o.acted, private = o.private, since = clock.now)
            val next = Ahead(o, want)
            ahead = next
            next.job = scope.launch {
                val answer = house.play(
                    PlayRequest(
                        want.target, caps(), settings.quality, beside = o.session.id, again = true, ago = o.acted?.let { ago(clock.now - it) } ?: 0.0, safe = safe != null && safe == want.target.key,
                        still = settings.still, stillMinutes = settings.stillMinutes, private = o.private,
                    ),
                    ANSWERS,
                )
                act(person = false) {
                    val session = (answer as? PlayAnswer.Playing)?.session
                    if (ahead !== next) session?.let { ends(it) } else if (session == null) next.no = true else next.session = session
                }
            }
        } else if (had.session != null && left < JUST_BEFORE && had.leaving == null) {
            // The player fetches the first piece while the last seconds of this one still run.
            had.leaving = desk.later((left - LEAD).coerceAtLeast(0.0).let { (it * 1000).toLong().milliseconds }) {
                had.leaving = null
                if (ahead === had && on === o && o.moves && o.aim == null && !seat.busy() && lost == null) rollsOn(o)
            }
        }
    }

    private fun rollsOn(o: On) {
        val ready = ahead?.takeIf { it.of === o && it.session != null }
        val after = o.live?.after
        when {
            ready != null -> {
                ahead = null
                ready.leaving?.cancel()
                val last = telling.tell(o, last = true)
                val gone = o.session.id
                scope.launch { house.end(gone, last.beat) } // it was opened beside this one, and not in its place
                o.over = true
                took(Opening(ready.want.copy(since = clock.now), Tuning(stage = "picture", since = clock.now, again = true, quiet = true)), ready.session!!)
            }
            after != null -> open(Want(after.target, o.card, o.want.by, again = true, acted = o.acted, private = o.private, since = clock.now))
            o.session.next != null -> o.session.next!!.let { open(Want(it.play ?: Target(it.key), it, again = true, acted = o.acted, private = o.private, since = clock.now)) }
            else -> live(o)
        }
    }

    /** Somebody went elsewhere, or back: what was opened for the end of this is not wanted. */
    private fun dropAhead() {
        val a = ahead ?: return
        ahead = null
        a.leaving?.cancel()
        a.session?.let { ends(it) } // when its answer is still to come, that ends it
    }

    private fun ends(s: Session) {
        scope.launch { house.end(s.id, null) }
    }

    /** Nobody sees it yet, and it is held for the end of what is on: it says so, or it would be let go of while somebody has paused there. */
    private fun waitsBeside() {
        val a = ahead ?: return
        val s = a.session ?: return
        scope.launch {
            val answer = house.beat(s.id, Beat(++a.beats, a.of.live?.ends?.toDouble() ?: 0.0, "buffering", 0.0, 0.0, 0, key = s.key))
            if ((answer as? Good)?.value?.ok != false) return@launch
            a.session = null // it is over there, and is asked for in the ordinary way when the time has come
            a.no = true
        }
    }

    // ================ what the house says ================

    private fun heard(e: HouseEvent) = act(person = false) {
        when (e) {
            is HouseEvent.Greeting -> {
                itIs(e.hello.now)
                words.insist()
                if (e.again) { // the house may have started anew and forgotten everything
                    atOnce()
                    telling.beat()
                }
            }
            is HouseEvent.Staged -> staged(e.stage)
            is HouseEvent.Ended -> {
                val o = on
                if (o != null && o.session.id == e.stopped.session) stopped(o, e.stopped) else early[e.stopped.session] = e
            }
            is HouseEvent.Asks -> if (!hidden) prompts.asks(e.prompt)
            is HouseEvent.Unasks -> prompts.withdraw(e.prompt)
            is HouseEvent.Told -> commanded(e.command)
            else -> Unit // for other parts of the app
        }
    }

    /** What time it is by the house. So now it is known how long ago things were that it had dated. */
    private fun itIs(now: Long) {
        time.told(now)
        words.date()
    }

    private fun staged(stage: Stage) {
        val o = on
        val next = opening
        if (o != null && stage.session == o.session.id) {
            val tuning = o.tuning ?: return
            if (stage.stage == FAILED) {
                o.over = true // over there already
                watch?.cancel()
                val c = stage.trouble
                if (next == null) {
                    if (c == null) fail(Trouble("provider", stage.say.ifEmpty { "The provider isn't answering." }, resume = o.card), o.want)
                    else {
                        standsUnder(null)
                        refused(o.want, c)
                    }
                }
            } else {
                o.tuning = tuning.at(stage)
            }
        } else if (stage.stage == FAILED) {
            early[stage.session] = HouseEvent.Staged(stage)
        } else if (next != null) {
            next.tuning = next.tuning.at(stage) // the first ones come before the answer that names the session
        }
    }

    /** One step on. Going back happens too: another feed is being tried. */
    private fun Tuning.at(s: Stage): Tuning {
        val to = STAGES.indexOf(s.stage)
        return if (to < 0 || to < STAGES.indexOf(stage) && s.stage != "opening") this else copy(stage = s.stage, say = s.say, usual = s.usual, at = s.at)
    }

    /** Somebody or something ended it. It stays ended until somebody asks for it: that is the whole point of having stopped it. */
    private fun stopped(o: On, s: Stopped) {
        if (o.over) return
        telling.keepWord(o) // seconds that it does not know of, or minutes when it was away
        words.insist()
        val was = seat.leftOf(o)
        o.over = true
        o.stopped = true
        if (opening?.want?.renews == true) { // it was coming back by itself, and is not to any more
            opening?.job?.cancel()
            opening = null
        }
        if (opening != null || passing != null) { // they are on their way to something else, and the line moved for that
            if (o.live == null) player.pause() // what is seen of a film from here on, nobody could be told
            return
        }
        if (question == null && o.shaken?.let { clock.now - it < AFTERSHOCK.inWholeMilliseconds } == true) { // it moved for something they thought better of
            seat.here()?.let { open(renewal(o, it)) }
            return
        }
        val title = if (s.title.endsWith(".")) s.title else s.title + "."
        if (s.lost && question == null && o.growing) return fail(Trouble("provider", title, o.card), Want(was.target, o.card, runsOn = true, private = o.private, since = 0))
        val card = s.resume ?: o.card.at(was.target)
        // The server leaves that sentence off the title and sends `saved` instead: the words of a title can be a show's or a person's.
        val t = Trouble("stopped", if (s.saved) "$title Your place is saved." else title, card, s.options)
        // Under a question it stays open: the answer decides what comes on.
        standsUnder(if (question != null) null else Failure(t, Want(card.play ?: was.target, card, private = o.private, since = 0), back = null))
        left = null
        remember()
    }

    /** From a phone. Somebody did that on purpose, and not in front of this screen. */
    private fun commanded(c: Command) {
        val target = c.target
        val value = c.value
        if (hidden || asks && c.`do` !in QUIETS) return
        when (c.`do`) {
            "play" -> if (target != null) open(want(target, null)) else goOn(Act.PLAY)
            "pause" -> stand()
            "toggle" -> turn()
            "stop" -> putDown()
            "seek" -> if (value != null) go(value)
        }
    }

    // ================ telling the server ================

    /** What the house said to a beat. [back]: it had not answered for a while, and there it is again. */
    private fun replied(o: On, answer: Answer<BeatReply>, back: Boolean) {
        if (back) {
            atOnce()
            words.insist()
        }
        when (answer) {
            is Good -> replied(o, answer.value)
            is Failed.Refused -> if (answer.status == 404 || answer.status == 410) revive(o, Broken.GONE)
            is Failed -> if (o.broken == Broken.GONE) revive(o, Broken.NETWORK)
        }
    }

    private fun replied(o: On, r: BeatReply) {
        val stopped = r.stopped
        if (stopped != null) return stopped(o, stopped)
        if (!r.ok) return revive(o, Broken.GONE)
        val live = r.live
        if (live != null) {
            o.dry = live.edge <= (o.live?.edge ?: 0)
            if (!o.dry) o.grew = clock.now
            o.live = live
            o.edgeSince = clock.now
            if (o.pictured) ends(o)
            live.comes?.let { c -> o.session = o.session.copy(quality = c.quality, rate = c.rate, path = c.path, line = c.line, here = c.here, audio = c.audio, text = c.text) }
        }
        if (r.fetch != null) o.film = r.fetch
        if (o.broken == Broken.GONE) revive(o, Broken.GONE) // the session is alive after all, and this player has lost it
    }

    // ================ putting it down ================

    private fun putDown(was: Left? = null) {
        zapTimer?.cancel()
        passing = null
        numbers.clear()
        takeBack()
        on?.let { if (!it.over) telling.end(it) }
        clear()
        left = was
        remember()
    }

    private fun clear() {
        dropAhead()
        settle()
        endLoss()
        been.stopCounting()
        on = null
        question = null
        asked = null
        failure = null
        shut = null
        left = null
        player.close(keepPicture = false)
    }

    private fun settle() {
        farTimer?.cancel()
        watch?.cancel()
        hungry?.cancel()
        retry?.cancel()
    }

    // ================ the one state ================

    private fun say(words: String, kind: String) {
        said = Said(++saids, words, kind)
    }

    /** Everything that changes something goes through here, so that the state is never old. What somebody did is written down at once. */
    private inline fun act(person: Boolean = true, what: () -> Unit) {
        if (person) touch()
        desk.act(what)
        if (person) remember()
    }

    private fun publish() {
        shown.value = seat.shown(clock.now, telling.unheard, numbers.typed, prompts.soonest, said, been)
    }

    private companion object {
        val NOWHERE = Ring { _, _ -> null }

        /** Presses that follow each other this closely are a run through the channels. */
        val RUN = 350.milliseconds
        val BEAT = 5.seconds
        val TICK = 1.seconds

        /** "ask" is held open by the server for this long. */
        val ASK_TIME = 20.seconds

        /** The server gives up first and says why, after 25 s, or 43 when something has begun to come in. */
        val ANSWERS = 45.seconds
        val NO_BYTES = 34.seconds

        /** Somebody else wants the screen: a house that does not hear the last word by then hears it another time. */
        val A_WORD = 3.seconds

        val FIRST_TRY = 1.seconds
        val LAST_TRY = 15.seconds

        /** Longer than this without a key and without the house: nobody may be there any more. */
        val ALONE = 10.minutes
        val LATELY = 60.seconds
        val AFTERSHOCK = 10.seconds

        val STARVED = 30.seconds

        /** Seconds of playing after which what was wrong before is over. */
        const val SETTLED = 30
        val FAR = 450.milliseconds
        val COMING = 8.seconds
        const val SOON_HERE = 60.0

        /** So long after the app was left, a film goes on by itself when somebody comes back. */
        val COMES_BACK = 3.hours

        /** So many seconds may the place of a film that is written down be from where they are. */
        const val A_PLACE = 10.0

        /** So old may the date of what is written down be, while nothing else in it changes. */
        val STALE = 5.minutes

        /** Seconds behind the edge up to which a channel still counts as live. */
        const val FOLLOWS = 40.0

        /** Seconds after which the archive is sure to have a moment and to go on from there without a break: the server waits 45, and then for a minute more to be worth a trip. */
        const val YOUNG = 135.0

        /** Seconds behind now from which on what is missing in the archive is only late, and worth waiting for. */
        const val NOT_YET = 180.0

        /** So few seconds before the end of what is here, the channel is asked for: about as long as that takes. */
        const val NEARLY_OUT = 6.0
        const val A_LITTLE = 2.0

        /** An archive that has sent nothing for so long has sent all it has for now: it comes in many times faster than it plays. */
        val GIVEN = 3.seconds

        /** Seconds before the end of a stretch of the past at which what follows it is asked for: longer than an archive takes to begin. */
        const val SOON = 20.0
        const val LONG_BEFORE = 60.0

        /** Seconds before the beginning of a stretch, from which on the house looks for what was before it (docs/API.md: more than 10 s). */
        const val OVER_THE_BORDER = 12.0

        /** Seconds before it, from which on the moment is waited for in which the player is given the next one, and how much earlier that is than the end: about as long as it takes to fetch its first piece. */
        const val JUST_BEFORE = 1.6
        const val LEAD = 0.3

        /** Presses this close to each other belong together. */
        val TAPS = 2.seconds

        /** So long after nothing came of a channel it is looked for again, and then half as long again each time. */
        val QUIET = 6.seconds
        val QUIET_MOST = 30.seconds

        /** What may be over in a minute: [Trouble.code]. */
        val COMES_AGAIN = setOf("provider", "no_picture", "gone")

        const val ASK = "ask"
        const val AGAIN = "again"
        const val FAILED = "failed"
        const val PART_GONE = "part_gone"
        val STAGES = listOf("line", "opening", "bytes", "picture")

        /** What a phone may say at any time: these start nothing. */
        val QUIETS = setOf("pause", "stop")

        /** The server is starting, or behind something that is. */
        val PASSING_TROUBLE = setOf(410, 502, 503, 504)
        const val NEVER = Long.MIN_VALUE / 2

        fun sentence(title: String, body: String) = if (body.isEmpty()) title else (if (title.endsWith(".")) title else "$title.") + " " + body
    }
}
