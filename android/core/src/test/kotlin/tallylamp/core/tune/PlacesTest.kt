package tallylamp.core.tune

import kotlin.math.abs
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Beat
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Card
import tallylamp.core.wire.Hello
import tallylamp.core.wire.Line
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Program
import tallylamp.core.wire.Quality
import tallylamp.core.wire.SeekRequest
import tallylamp.core.wire.Session
import tallylamp.core.wire.Stopped
import tallylamp.core.wire.Target

/**
 * T2 as a whole: random evenings on one TV with two people, in which the house goes away and comes back, the server is started again, the box
 * crashes, loses its power and wakes up with a wrong clock, somebody watches on in another room, and answers get lost on the way. Wherever a
 * film or a program from the past comes on again it has to be where they were, and in the end the house has to know every place.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class PlacesTest {
    /** The places of the house, by the rules of internal/play/place.go and store.SaveProgress. */
    private class PlacesHouse(private val scope: TestScope, private val random: Random) : TuneHouse {
        class Place(val pos: Double, val updated: Long, val acted: Long, val screen: String)
        private class Open(val id: String, val who: String, val key: String, var pos: Double, var acted: Long, val live: Boolean, var had: Boolean) {
            var seq = 0
            var watched = 0.0
            var acts = 0
            var beaten = false
            var later = false
            var at = 0L
            var seen = 0L
        }

        val places = HashMap<Pair<String, String>, Place>()
        private val sessions = LinkedHashMap<String, Open>()
        private var count = 0
        var who = "sam"
        var there = true

        var note: (String) -> Unit = {}

        /** Says that a session was ended by somebody. */
        var tells: (Stopped) -> Unit = {}
        val now get() = EVENING * 1000 + scope.currentTime

        private fun save(o: Open, at: Long) {
            if (o.live || !o.beaten || o.later || o.acts == 0 && o.watched < 5 || !o.had && !started(o.pos, o.watched)) return
            if (store(o.who, o.key, Place(o.pos, at, o.acted, "tv"))) o.had = true else o.later = (places[o.who to o.key]?.acted ?: 0) > o.acted
        }

        private fun started(pos: Double, watched: Double) = watched >= 30 || pos >= 30 && watched >= 5

        fun store(who: String, key: String, p: Place): Boolean {
            val was = places[who to key]
            if (was != null && (p.updated < was.updated || p.acted < was.acted)) return false
            places[who to key] = p
            return true
        }

        /** Whoever was not heard for half a minute is out, and the place is from when they were. */
        private fun idle() = sessions.values.filter { now - it.seen >= 30_000 }.forEach(::finish)
        private fun finish(o: Open) {
            sessions.remove(o.id)
            save(o, o.at)
        }

        fun crash() = sessions.clear()

        fun chosen(id: String) {
            sessions.values.toList().forEach(::finish)
            who = id
        }

        fun stopAll() = sessions.values.toList().forEach {
            finish(it)
            tells(Stopped(session = it.id, title = "Mila turned it off", saved = true))
        }

        private fun taken(id: String, b: Beat): Boolean {
            note("  heard of $who: $id ${b.key} ${b.state} ${b.act} at ${b.pos}, ${b.ago} and ${b.late} ago, ${b.played} played")
            idle()
            val s = sessions[id]?.takeIf { it.who == who }
            if (s == null) {
                late(b)
                return false
            }
            s.seen = now
            if (b.seq <= s.seq) return true
            s.seq = b.seq
            s.pos = b.pos
            s.watched += b.played
            s.beaten = true
            if (b.act.isNotEmpty()) {
                s.acts++
                val at = now - (b.ago * 1000).toLong()
                if (at - s.acted > 500) {
                    s.acted = at
                    s.later = false
                }
            }
            s.at = now
            save(s, now)
            return true
        }

        private fun late(b: Beat) {
            if (b.act.isEmpty() && b.late <= 0 || !b.key.startsWith("m:")) return
            val was = places[who to b.key]
            var acted = if (b.act.isNotEmpty() || b.ago > 0) now - (b.ago * 1000).toLong() else 0
            var at = now - (b.late * 1000).toLong()
            if (was != null) {
                val apart = acted - was.acted
                val mine = was.screen == "tv"
                if (mine && abs(apart) < 10_000 && (apart > 0 || b.late > 0) || mine && apart < 0 && b.act.isEmpty()) acted = was.acted
                else if (apart > 0 && b.act.isNotEmpty() && was.updated > at) at = was.updated
            }
            if (was == null && (b.late <= 0 || !started(b.pos, b.played) && (b.act.isEmpty() || b.pos < 30))) return
            store(who, b.key, Place(b.pos, at, acted, "tv"))
        }

        /** The way there and back. Either may fail, and nobody can tell which it was. */
        private suspend fun <T> way(lost: T, does: () -> T): T {
            delay(random.nextLong(5, 200))
            if (!there) {
                delay(if (random.nextBoolean()) 300 else 8000)
                return lost
            }
            val answer = does()
            delay(random.nextLong(5, 200))
            if (there && random.nextInt(60) > 0) return answer
            delay(3000)
            return lost
        }

        override suspend fun beat(session: String, beat: Beat): Answer<BeatReply> = way(nobody) { Good(BeatReply(ok = taken(session, beat))) }
        override suspend fun end(session: String, last: Beat?): Answer<Unit> = way(nobody) {
            last?.let { taken(session, it) }
            sessions[session]?.let(::finish)
            Good(Unit)
        }

        override suspend fun play(request: PlayRequest, deadline: Duration): PlayAnswer = way(PlayAnswer.Not(nobody)) {
            request.last?.let { taken(request.replace, it) }
            val t = request.target
            val was = places[who to t.key]
            var acted = now
            if (request.again) {
                acted = if (request.ago > 0) now - (request.ago * 1000).toLong() else 0
                if (was?.screen == "tv") acted = maxOf(acted, was.acted)
            }
            idle()
            sessions.values.toList().forEach(::finish)
            val live = t.key.startsWith("c:")
            val at = t.at ?: was?.pos ?: 0.0
            val s = Open("s${++count}", who, t.key, at, acted, live, had = was != null)
            s.seen = now
            s.at = now
            sessions[s.id] = s
            val unix = now / 1000
            PlayAnswer.Playing(
                Session(
                    id = s.id, key = t.key, kind = if (live) "channel" else "film", mode = "hls", url = "/m/token/index.m3u8",
                    card = Card(key = t.key, kind = if (live) "channel" else "film", title = t.key), start = if (!live) at else if (t.start > 0) (unix - t.start).toDouble() else 0.0,
                    duration = if (live) 0.0 else 90_000.0, quality = Quality(measured = true), path = "as is", line = "1080p",
                    live = if (live) LiveInfo(windowStart = if (t.start > 0) t.start else unix - 600, edge = unix, ends = t.stop, catchup = 3, programs = listOf(Program(unix - 1800, unix + 1800, "Evening Watch"))) else null,
                ),
            )
        }

        override suspend fun seek(session: String, request: SeekRequest, deadline: Duration) = PlayAnswer.Not(nobody)
        override suspend fun line(): Answer<Line> = way(nobody) { Good(Line(state = "free", say = "Free")) }
        override suspend fun now(): Answer<Long> = way(nobody) { Good(now / 1000) }
        override suspend fun numbers(digits: String): Answer<List<Card>> = Good(emptyList())
        override suspend fun reply(prompt: String, option: String): Answer<Unit> = Good(Unit)
    }

    /** One TV, and what really happened on it. */
    private inner class Life(private val scope: TestScope, seed: Int) {
        private val random = Random(seed)
        private val house = PlacesHouse(scope, random)
        private val memory = MemoryOfNothing()
        private val said = ArrayDeque<String>()
        private var booted = 0L
        private var skew = 0L // how far the clock on the wall is from the time

        private val clock = object : TuneClock {
            override val now get() = scope.currentTime - booted
            override val wall get() = EVENING * 1000 + scope.currentTime + skew
        }
        private lateinit var player: FakePlayer
        private lateinit var events: MutableSharedFlow<HouseEvent>
        private lateinit var life: CoroutineScope
        private lateinit var tuner: Tuner
        private var picture: Job? = null
        private var shown = true

        /** Where each of them is in each film, by what they saw: [Truth.tv] says whether they did the last thing about it here. */
        private inner class Truth(var pos: Double, var tv: Boolean, var hair: Double = 2.0) {
            /** Enough was seen of it for the house to keep a place: until then it was a look. */
            var worth = !tv

            /** They only just began to do something about it here, while it was somewhere else for the house: that counts after a few seconds. */
            var unclear = false
        }
        private val truth = HashMap<Pair<String, String>, Truth>()
        private val films = listOf("m:one", "m:two")
        private val past = Target("c:us:1", start = EVENING - 86_400, stop = EVENING - 3_600)

        init {
            house.note = ::note
            house.tells = { life.launch { events.emit(HouseEvent.Ended(it)) } }
            boot()
        }

        private fun note(what: String) {
            said += "${scope.currentTime / 1000.0} $what"
            if (said.size > (System.getenv("LINES")?.toInt() ?: 40)) said.removeFirst()
        }

        /** What is on, by the player: a film or the program from last night. */
        private val card get() = player.opened.lastOrNull()?.takeIf { player.closed == null }?.session?.takeIf { it.key in films || (it.live?.ends ?: 0) > 0 }

        /** They have seen what has played up to now. */
        private fun look() {
            val s = card ?: return
            val t = truth[house.who to s.key] ?: return
            if (!t.tv || !seen) return
            if (going?.let { abs(player.place()!!.at - it) < 2 } == true) going = null // it is there
            val at = going ?: player.place()!!.at
            if (at > t.pos && at - t.pos < 1) watched += at - t.pos
            t.pos = at
            if (watched > 6) t.hair = 2.0
            if (watched > 10 && at > 40) t.worth = true
            if (watched > 10 && at > 60 && here) t.unclear = false
        }

        private var here = false // somebody did something about what is on since it was opened
        private var watched = 0.0 // since it was opened
        private var going: Double? = null // where they sent a picture that cannot go there before it is opened anew

        private var seen = false // the player has shown a picture of what it has now

        private fun boot() {
            booted = scope.currentTime
            life = CoroutineScope(scope.backgroundScope.coroutineContext + Job(scope.backgroundScope.coroutineContext[Job]))
            events = MutableSharedFlow(extraBufferCapacity = 64)
            seen = false
            going = null
            player = object : FakePlayer(clock) {
                override fun open(media: Media) {
                    look() // before the last one is gone
                    listed = 0.0..Double.MAX_VALUE
                    super.open(media)
                    opens(media)
                }
            }
            tuner = Tuner(life, house, player, events, memory, clock, Random(random.nextInt()), house.who) { caps }
            greet(again = false)
        }

        private fun greet(again: Boolean) = life.launch {
            delay(random.nextLong(100, 3000))
            if (house.there) events.emit(HouseEvent.Greeting(Hello("test", house.now / 1000), again))
        }

        /** T2: it comes on where they were. */
        private fun opens(media: Media) {
            seen = false
            here = pressed == media.session.key
            watched = 0.0
            going = null
            val s = media.session
            note("opens ${s.key} at ${media.start}")
            val t = truth[house.who to s.key]
            val start = media.start
            if (t != null && t.tv && !t.unclear && start != null && (s.live == null || s.live.ends > 0)) {
                val nothing = s.live == null && start == 0.0 && !t.worth
                if (!nothing && abs(start - t.pos) > t.hair) wrong("${s.key} opens at $start, and they were at ${t.pos}")
            }
            // The house has it. When somebody pressed for that, it is theirs here from now on.
            val now = truth.getOrPut(house.who to s.key) { Truth(player.place()!!.at, tv = true) }
            if (pressed == s.key) now.tv = true
            pressed = null
            picture?.cancel()
            picture = life.launch {
                delay(random.nextLong(50, 1500))
                player.show(media.id)
                seen = true
                if (!now.tv) return@launch
                now.pos = player.place()!!.at
                now.hair = 6.0 // the first five seconds of a session that nobody touched are a look, for the house
            }
        }

        private var pressed: String? = null

        /** What they pressed never got an answer. When that was, only a clock knows that may be wrong by the time it matters. */
        private fun unanswered() {
            pressed?.let { truth[house.who to it]?.unclear = true }
            pressed = null
        }

        private var wrong: String? = null

        private fun wrong(what: String) {
            if (wrong == null) wrong = "$what\n" + said.joinToString("\n")
        }

        private fun pass(time: Duration) {
            var left = time
            while (left.isPositive()) { // in small steps, so that what they saw is known when it ends
                val step = minOf(left, 500.milliseconds)
                scope.advanceTimeBy(step)
                scope.runCurrent()
                look()
                left -= step
                wrong?.let(::fail)
                assertTrue("something broke", life.isActive)
            }
        }

        private fun ends(hair: Double) {
            look()
            card?.let { truth[house.who to it.key]?.hair = hair }
            life.cancel()
            scope.runCurrent()
        }

        private val running get() = tuner.state.value.phase.let { it == Phase.PLAYING || it == Phase.PAUSED || it == Phase.WAITING }

        /** They do something about a place. It is theirs from now on, wherever they were with it before. */
        private fun acts(does: () -> Unit) {
            val s = card
            look()
            does()
            if (s != null) truth[house.who to s.key]?.let {
                if (!it.tv) it.pos = player.place()!!.at
                if (!it.tv) {
                    it.unclear = true
                    watched = 0.0
                }
                it.tv = true
                here = true
            }
            look()
        }

        private fun step() {
            val on = card
            when (random.nextInt(27)) {
                0, 1, 2 -> if (shown) {
                    val film = films.random(random)
                    note("plays $film")
                    val press = { tuner.play(Target(film), Card(key = film, kind = "film", title = film)) }
                    if (on?.key == film) {
                        // On, but further on elsewhere: which of the two that means is up to whether the house still has the session.
                        if (truth[house.who to film]?.tv == true || !seen) acts(press)
                    } else {
                        look()
                        pressed = film
                        press()
                    }
                }
                3 -> if (shown) {
                    note("plays last night's program")
                    look()
                    truth.remove(house.who to past.key)
                    pressed = past.key
                    tuner.play(past, channel(1))
                }
                4 -> if (shown) {
                    note("plays a channel")
                    look()
                    truth.remove(house.who to past.key)
                    pressed = null
                    tuner.play(channel(2))
                }
                5, 6, 7 -> if (on != null && seen && (running || tuner.state.value.let { it.phase == Phase.LOST && it.card?.key == on.key })) acts {
                    val to = if (on.live == null) random.nextDouble(100.0, 20_000.0) else past.start + random.nextDouble(100.0, 20_000.0)
                    note("goes to $to")
                    tuner.seek(to)
                    going = to.takeIf { abs(player.place()!!.at - it) > 1 }
                }
                8, 9, 10 -> if (on != null && seen && (running || tuner.state.value.let { it.phase == Phase.LOST && it.card?.key == on.key })) acts {
                    note("pause or play")
                    tuner.toggle()
                }
                11 -> {
                    note("the house goes away")
                    house.there = false
                }
                12, 13, 14 -> if (!house.there) {
                    note("the house is back")
                    house.there = true
                    greet(again = true)
                }
                15 -> {
                    note("the server is started again")
                    house.crash()
                    greet(again = true)
                }
                16 -> {
                    note("the app crashes")
                    ends(hair = 15.0)
                    boot()
                    tuner.openLast()
                    shown = true
                }
                17 -> {
                    note("the power goes")
                    ends(hair = 15.0)
                    unanswered()
                    scope.advanceTimeBy(random.nextInt(1, 200).minutes)
                    skew = -random.nextLong(0, 40) * 3_600_000
                    boot()
                    if (random.nextBoolean()) pass(5.seconds)
                    if (random.nextBoolean()) skew = 0
                    tuner.openLast(attended = random.nextBoolean())
                    shown = true
                }
                18, 19 -> if (shown) {
                    note("sleeps")
                    look()
                    tuner.screenAsleep()
                    shown = false
                } else {
                    note("wakes")
                    tuner.appShown(attended = random.nextInt(4) > 0)
                    greet(again = true)
                    shown = true
                }
                20 -> {
                    val to = if (house.who == "sam") "mila" else "sam"
                    note("$to is chosen")
                    look()
                    val was = house.who
                    unanswered()
                    var done = false
                    life.launch {
                        tuner.change { if (house.there) to.also(house::chosen) else null }
                        done = true
                        if (house.who != was) tuner.openLast()
                    }
                    while (!done) pass(500.milliseconds)
                }
                21 -> {
                    val film = films.random(random)
                    val at = random.nextDouble(100.0, 20_000.0)
                    pass(1.seconds) // two things in the same tenth of a second have no order that anybody could tell
                    note("${house.who} goes on with $film in the kitchen, up to $at")
                    look()
                    house.store(house.who, film, PlacesHouse.Place(at, house.now, house.now, "sofa"))
                    truth[house.who to film] = Truth(at, tv = false)
                    if (pressed == film) pressed = null // and it is later than that press
                    pass(1.seconds)
                }
                22 -> if (house.there) {
                    note("somebody stops it")
                    look()
                    house.stopAll()
                }
                23 -> if (on != null && seen && running) {
                    val why = listOf(Broken.NETWORK, Broken.GONE, Broken.NOT_READY).random(random)
                    note("the player gives up: $why")
                    look()
                    player.breaks(why)
                }
                24, 25 -> if (on != null && seen && running) {
                    val person = random.nextBoolean()
                    note(if (person) "a media key" else "another app and the sound")
                    val press = {
                        if (tuner.state.value.paused) {
                            player.play()
                            player.reports.tryEmit(PlayerReport.WentOn(player.media, person))
                        } else {
                            player.pause()
                            player.reports.tryEmit(PlayerReport.Stood(player.media, person))
                        }
                        scope.runCurrent()
                    }
                    if (person) acts(press) else press()
                }
                26 -> if (on != null && on.live == null && seen && running) {
                    note("the rest of the film is still being written")
                    look()
                    player.listed = 0.0..player.place()!!.at + 20
                    val media = player.media
                    life.launch {
                        delay(random.nextLong(1000, 60_000))
                        player.listed = 0.0..Double.MAX_VALUE
                        player.reports.emit(PlayerReport.Grew(media))
                    }
                }
            }
            scope.runCurrent()
            pass(if (random.nextInt(3) == 0) random.nextInt(1, 2000).milliseconds else random.nextInt(2, 90).seconds)
        }

        fun lives() {
            tuner.openLast()
            repeat(40) { step() }
            note("in the end")
            house.there = true
            greet(again = true)
            pass(1.minutes)
            look()
            tuner.appHidden()
            for (person in listOf("sam", "mila", "sam")) {
                life.launch { tuner.change { person.also(house::chosen) } }
                greet(again = true)
                pass(2.minutes)
            }
            for ((of, t) in truth) {
                val (person, film) = of
                if (film !in films || t.unclear) continue
                val place = house.places[of]
                if (place == null && !t.worth) continue
                if (place == null || abs(place.pos - t.pos) > t.hair) wrong("$person was at ${t.pos} of $film (here: ${t.tv}), and the house has ${place?.pos}")
            }
            wrong?.let(::fail)
            for ((person, film) in house.places.keys) assertTrue("$person never saw $film", truth.containsKey(person to film))
        }
    }

    @Test
    fun `no place is lost in a hundred evenings`() {
        // EVENING=31 repeats one of them, EVENINGS=5000 looks further. LINES says how much of it is told when it goes wrong.
        val one = System.getenv("EVENING")?.toInt()
        val many = System.getenv("EVENINGS")?.toInt() ?: 100
        for (seed in if (one != null) one..one else 1..many) runTest(timeout = 60.seconds) {
            try {
                Life(this, seed).lives()
            } catch (e: Throwable) {
                throw AssertionError("evening $seed: ${e.message}", e)
            }
        }
    }
}
