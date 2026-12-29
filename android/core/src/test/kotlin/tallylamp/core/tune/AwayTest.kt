package tallylamp.core.tune

import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Command
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Hello
import tallylamp.core.wire.Line
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.Target

/** The app is left and comes back, the box sleeps and wakes: the line goes back at once, and nobody is robbed by an empty room. */
class AwayTest {
    private val busy = Line(state = "busy", say = "Kitchen: Otter Lane", card = channel(5), use = "live")

    @Test
    fun `leaving gives the line back with the last word, and coming back brings the channel back`() = evening {
        watching(1, long = 7.seconds)
        tuner.appHidden()
        settle()
        val (id, last) = house.ended.single()
        assertEquals("s1", id)
        assertEquals("c:us:1", last!!.key)
        assertEquals(2, last.seq)
        assertEquals("no picture behind another app", false, player.closed)
        assertEquals(Phase.IDLE, state.phase)
        pass(5.minutes)
        assertEquals("nothing is told while nobody looks", 1, house.beats.size)
        tuner.appShown()
        settle()
        val r = house.last.request
        assertEquals(Target("c:us:1"), r.target)
        assertTrue(r.again)
        assertEquals("nothing to replace", "", r.replace)
        assertEquals("somebody opened the app, so there is no need to ask first", 0, house.lines)
        gives(live(channel(1)))
        assertEquals(Phase.PLAYING, state.phase)
    }

    /** At Home nothing comes back by itself, and what is put on there is given back all the same. */
    @Test
    fun `an app that comes up at Home gives the line back too`() = evening {
        watching(1, long = 7.seconds)
        tuner.appHidden()
        settle()
        tuner.inFront(true)
        settle()
        assertEquals("nothing comes on by itself", 1, house.ended.size)
        assertEquals(Phase.IDLE, state.phase)
        tuner.play(channel(2))
        settle()
        gives(live(channel(2)))
        assertEquals(Phase.PLAYING, state.phase)
        tuner.appHidden()
        settle()
        assertEquals("and it ends with the app", 2, house.ended.size)
    }

    @Test
    fun `leaving while a channel is on its way takes it back, and it is the one that comes`() = evening {
        watching(1)
        tuner.zap(1)
        settle()
        tuner.appHidden()
        settle()
        assertTrue(house.last.takenBack)
        assertEquals("s1", house.ended.single().first)
        tuner.appShown()
        settle()
        assertEquals("c:us:2", asked.last())
    }

    @Test
    fun `leaving in a run of presses forgets the run`() = evening {
        watching(1)
        tuner.zap(1, repeat = true)
        tuner.appHidden()
        pass(5.seconds)
        assertEquals(1, house.calls.size)
    }

    @Test
    fun `what somebody stopped does not come back with the app`() = evening {
        watching(1)
        stops("s1")
        tuner.appHidden()
        settle()
        tuner.appShown()
        pass(60.seconds)
        assertEquals(1, house.calls.size)
    }

    @Test
    fun `nor when it was stopped in the middle of a run of presses`() = evening {
        watching(1)
        tuner.zap(1, repeat = true)
        stops("s1")
        tuner.appHidden()
        settle()
        assertNull(memory.now!!.left)
        tuner.appShown()
        pass(60.seconds)
        assertEquals(1, house.calls.size)
    }

    @Test
    fun `hidden, nothing is tried again`() = evening {
        house.plays = { PlayAnswer.Not(nobody) }
        tuner.play(channel(1))
        settle()
        tuner.appHidden()
        val before = house.calls.size
        pass(10.minutes)
        assertEquals(before, house.calls.size)
        tuner.networkBack()
        settle()
        assertEquals(before, house.calls.size)
        house.plays = { null }
        tuner.appShown()
        settle()
        assertEquals("c:us:1", asked.last())
    }

    @Test
    fun `hidden, a phone does not turn it on`() = evening {
        tuner.appHidden()
        tell(HouseEvent.Told(Command("play", target = Target("c:us:1"))))
        assertEquals(0, house.calls.size)
    }

    /** The app was left once, and opens with Home: nothing comes on by itself. Then somebody picks a channel there. */
    private fun opensWithHome(what: suspend Evening.() -> Unit) = evening {
        tuner.appHidden()
        settle()
        tuner.inFront()
        settle()
        assertEquals("nothing comes on by that", 0, house.calls.size)
        watching(1, long = 7.seconds)
        what()
    }

    @Test
    fun `an app that opens with Home gives the line back like any other`() = opensWithHome {
        tuner.appHidden()
        pass(1.minutes)
        assertEquals(listOf("s1"), house.ended.map { it.first })
        assertEquals(Phase.IDLE, state.phase)
        val told = house.beats.size
        pass(1.minutes)
        assertEquals("and no word of it goes on", told, house.beats.size)
    }

    @Test
    fun `an app that opens with Home hears a phone, and somebody who wants the line`() = opensWithHome {
        tell(HouseEvent.Told(Command(`do` = "play", target = Target("c:us:3"))))
        assertEquals("c:us:3", asked.last())
        tell(HouseEvent.Asks(Prompt(id = "p1", title = "Ada wants to watch", deadline = now() + 20, default = "keep")))
        assertEquals("p1", state.prompt?.id)
    }

    @Test
    fun `a film comes back where the server has the place by then`() = evening {
        watchingFilm(start = 1200.0)
        tuner.pause()
        settle()
        tuner.appHidden()
        settle()
        assertEquals("paused", house.ended.single().second!!.state)
        pass(30.minutes)
        tuner.appShown()
        settle()
        assertEquals("somebody may have watched on elsewhere", Target("m:the-lantern-1978"), house.last.request.target)
        assertTrue(house.last.request.ago in 1799.0..1801.0)
        gives(movie(start = 1200.0))
        assertEquals("as it was left", Phase.PAUSED, state.phase)
        assertFalse(player.playing)
    }

    @Test
    fun `after a night a film waits for a word`() = evening {
        watchingFilm(start = 1200.0)
        tuner.appHidden()
        pass(9.hours)
        tuner.appShown()
        settle()
        assertEquals(1, house.calls.size)
        assertEquals(film(), state.left)
        tuner.resume()
        settle()
        assertEquals(2, house.calls.size)
        assertFalse(house.last.request.again)
    }

    // ---- nobody pressed a key ----

    @Test
    fun `a box that wakes by itself leaves a busy line alone`() = evening {
        watching(1)
        tuner.screenAsleep()
        settle()
        assertEquals("s1", house.ended.single().first)
        pass(8.hours)
        house.line = Good(busy)
        tuner.appShown()
        pass(60.seconds)
        assertEquals("nothing was asked for but who has it", listOf(1, 1), listOf(house.calls.size, house.lines))
        assertEquals("busy", state.trouble!!.code)
        assertEquals("Kitchen: Otter Lane", state.trouble!!.say)
        // Somebody comes in and presses OK.
        tuner.resume()
        settle()
        assertEquals("c:us:1", house.last.request.target.key)
        assertFalse(house.last.request.again)
    }

    @Test
    fun `a free line is taken, by itself and not as a press`() = evening {
        watching(1)
        tuner.screenAsleep()
        pass(8.hours)
        tuner.appShown()
        settle()
        assertEquals(1, house.lines)
        assertTrue(house.last.request.again)
        assertTrue(house.last.request.ago >= 8 * 3600)
        gives(live(channel(1)))
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `watching along takes nothing from anybody, and what comes in for later gives way`() = evening {
        for (line in listOf(busy.copy(card = channel(1)), busy.copy(use = "fetch"), busy.copy(mine = true))) {
            watching(1)
            tuner.screenAsleep()
            house.line = Good(line)
            val before = house.calls.size
            tuner.appShown()
            settle()
            assertEquals(before + 1, house.calls.size)
            gives(live(channel(1)))
        }
    }

    @Test
    fun `when the line was taken a moment ago there is no sheet for an empty room`() = evening {
        watching(1)
        tuner.screenAsleep()
        tuner.appShown()
        settle()
        house.last.answer.complete(PlayAnswer.Asked(sheet(ConflictOption("switch", "Switch now"))))
        settle()
        assertNull(state.question)
        assertEquals("busy", state.trouble!!.code)
    }

    @Test
    fun `a box that wakes before its network keeps asking, and still takes nothing`() = evening {
        watching(1)
        tuner.screenAsleep()
        house.line = nobody
        tuner.appShown()
        settle()
        assertEquals(Phase.LOST, state.phase)
        assertEquals(1, house.calls.size)
        house.line = Good(busy)
        pass(2.seconds)
        assertEquals(1, house.calls.size)
        assertEquals("busy", state.trouble!!.code)
    }

    @Test
    fun `a key that is pressed on the way makes it somebody's`() = evening {
        watching(1)
        tuner.screenAsleep()
        tuner.touch()
        tuner.appShown()
        settle()
        assertEquals(0, house.lines)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a box that wakes shows the picture of the film where it was left, and runs none for an empty room`() = evening {
        watchingFilm()
        pass(20.seconds)
        tuner.screenAsleep()
        settle()
        pass(60.minutes) // what was opened then is long over
        tuner.appShown()
        settle()
        assertEquals("only when the line is free", 1, house.lines)
        assertEquals(2, house.calls.size)
        assertTrue("nobody has pressed for it", house.last.request.again)
        assertEquals("a session of its own, and nothing of the old one", "", house.last.request.replace)
        gives(movie(start = 20.0))
        assertFalse("it stands", player.opened.last().play)
        assertEquals(Phase.PAUSED, state.phase)
        assertEquals(20.0, state.place.at, 0.5)
        tuner.resume()
        settle()
        assertEquals("one press goes on, and asks for nothing", 2, house.calls.size)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `a place that the house did not keep is still this box's to know`() = evening {
        watchingFilm()
        tuner.seek(1800.0)
        pass(3.seconds)
        tuner.pause()
        tuner.screenAsleep()
        settle()
        tuner.appShown()
        settle()
        gives(movie(start = 0.0)) // they went there and stopped at once, which the house takes for a look
        assertEquals(1800.0, player.opened.last().start!!, 5.0)
        assertEquals(1800.0, state.place.at, 5.0)
        // Where it does have a place, that counts: somebody may have watched on in another room.
        tuner.screenAsleep()
        settle()
        tuner.appShown()
        settle()
        gives(movie(start = 2400.0))
        assertEquals(2400.0, state.place.at, 5.0)
    }

    @Test
    fun `while somebody has the line a film that was left waits for a word, and the next look finds it`() = evening {
        watchingFilm()
        pass(20.seconds)
        tuner.screenAsleep()
        settle()
        house.line = Good(busy)
        tuner.appShown()
        settle()
        assertEquals(1, house.calls.size)
        assertNull("no trouble is read out to an empty room", state.trouble)
        assertEquals(film(), state.left)
        // The box sleeps and wakes again, and by then it is free.
        tuner.screenAsleep()
        house.line = Good(Line(state = "free", say = "Free"))
        tuner.appShown()
        settle()
        assertEquals(2, house.calls.size)
        // Somebody who presses Play is asked nothing else.
        gives(movie(start = 20.0))
        assertEquals(film(), state.card)
    }

    @Test
    fun `a film that was left last night waits for a word`() = evening {
        watchingFilm()
        tuner.screenAsleep()
        pass(9.hours)
        tuner.appShown()
        settle()
        assertEquals(1, house.calls.size)
        assertEquals(film(), state.left)
    }

    // ---- the next start of the app ----

    @Test
    fun `the app comes up on the last channel, also when that was stopped`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            watching(3, long = 40.seconds)
            val game = channel(3).copy(key = "e:20310312:gulls-otters", kind = "event")
            tuner.play(game)
            settle()
            gives(live(game))
            tuner.stop()
            settle()
        }
        assertNull("it was stopped", memory.now!!.left)
        evening(memory) {
            assertEquals(listOf(channel(3)), state.recents)
            assertEquals(0, house.calls.size)
            tuner.openLast()
            settle()
            assertEquals("c:us:3", asked.last())
        }
    }

    @Test
    fun `a film that a crash interrupted goes on, and one from last week does not`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            watching(3)
            tuner.play(film())
            settle()
            gives(movie(start = 700.0)) // and the process is gone
        }
        evening(memory) {
            pass(60.seconds)
            tuner.openLast()
            settle()
            assertEquals("m:the-lantern-1978", asked.last())
            assertTrue(house.last.request.again)
            assertEquals(60.0, house.last.request.ago, 1.0)
        }
        evening(memory) {
            pass(100.hours)
            tuner.openLast()
            settle()
            assertEquals("c:us:3", asked.last())
        }
    }

    // ---- nothing is lost that nobody heard ----

    private val lastNight = Target("c:us:1", start = EVENING - 86_400, stop = EVENING - 82_800)

    private fun Evening.watchingLastNight() {
        tuner.play(lastNight, channel(1))
        settle()
        gives(live(channel(1), start = 86_400.0, windowStart = EVENING - 86_400, ends = EVENING - 82_800))
    }

    @Test
    fun `a program from the past that a crash interrupted goes on where it was`() {
        for (away in listOf(false, true)) {
            val memory = MemoryOfNothing()
            evening(memory) {
                watchingLastNight()
                if (away) house.beating = { _, _ -> nobody }
                pass(40.minutes) // and the process is gone
                assertEquals(EVENING - 86_400 + 2400.0, state.place.at, 1.0)
            }
            evening(memory) {
                tuner.openLast()
                settle()
                val t = house.last.request.target
                assertEquals("the program, and its end", lastNight, t.copy(start = lastNight.start))
                assertEquals("the house was away: $away", EVENING - 86_400 + 2400.0, t.start.toDouble(), 6.0)
            }
        }
    }

    @Test
    fun `where they went in it is written down at once`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            watchingLastNight()
            pass(7.seconds)
            tuner.skip(900.0)
        }
        assertEquals(EVENING - 86_400 + 907.0, memory.now!!.left!!.target.start.toDouble(), 1.0)
    }

    @Test
    fun `the last word of a film that nobody heard is told before the film is asked for again`() = evening {
        watchingFilm(start = 1200.0)
        house.beating = { _, _ -> nobody }
        house.ending = { _, _ -> nobody }
        pass(200.seconds)
        tuner.pause()
        settle()
        tuner.appHidden()
        settle()
        val (id, last) = house.ended.first()
        assertEquals(1400.0, last!!.pos, 0.5)
        pass(10.minutes)
        house.ended.clear()
        house.log.clear()
        house.ending = { _, _ -> Good(Unit) }
        tuner.appShown()
        settle()
        assertEquals(listOf("end $id", "play m:the-lantern-1978"), house.log)
        val told = house.ended.single().second!!
        assertEquals(listOf("pause", "paused"), listOf(told.act, told.state))
        assertEquals(1400.0, told.pos, 0.5)
        assertEquals("when that was", 600.0, told.ago, 1.0)
        pass(60.seconds)
        assertEquals("told once", 1, house.ended.size)
    }

    @Test
    fun `what was watched while the house was away is told although nobody did anything`() = evening {
        watchingFilm(start = 1200.0)
        pass(20.seconds)
        house.plays = { PlayAnswer.Not(nobody) }
        house.beating = { _, _ -> nobody }
        house.ending = { _, _ -> nobody }
        pass(240.seconds)
        player.breaks(Broken.NETWORK)
        settle()
        assertEquals(Phase.LOST, state.phase)
        tuner.screenAsleep()
        pass(20.minutes)
        house.log.clear()
        house.ending = { _, _ -> Good(Unit) }
        house.plays = { null }
        tuner.appShown(attended = true)
        settle()
        assertEquals("end s1", house.log.first())
        assertEquals(1460.0, house.ended.last().second!!.pos, 0.5)
        assertEquals("the place is the house's again", Target("m:the-lantern-1978"), house.last.request.target)
    }

    // ---- what did not play ----

    @Test
    fun `a busy line at night does not make the box forget its channel`() = evening {
        watching(1)
        tuner.screenAsleep()
        settle()
        pass(3.hours)
        house.line = Good(busy)
        tuner.appShown()
        settle()
        assertEquals("busy", state.trouble!!.code)
        tuner.screenAsleep()
        settle()
        assertEquals("c:us:1", memory.now!!.left!!.target.key)
        pass(8.hours)
        tuner.appShown(attended = true)
        settle()
        assertEquals("c:us:1", asked.last())
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a provider that did not answer yesterday is asked again today`() = evening {
        tuner.play(channel(1))
        settle()
        gives(live(channel(1)), picture = false)
        pass(34.seconds)
        assertEquals("provider", state.trouble!!.code)
        tuner.screenAsleep()
        pass(20.hours)
        tuner.appShown(attended = true)
        settle()
        assertEquals(listOf("c:us:1", "c:us:1"), asked)
    }

    @Test
    fun `a film that played on without the house is told of at the next start, although the box crashed`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            watchingFilm(start = 1200.0)
            house.beating = { _, _ -> nobody }
            pass(200.seconds) // and the power is gone
        }
        evening(memory) {
            tuner.openLast()
            settle()
            assertEquals(listOf("now", "end s1", "play m:the-lantern-1978"), house.log)
            assertEquals(1400.0, house.ended.single().second!!.pos, 6.0)
        }
    }

    @Test
    fun `a house that has forgotten the film has not heard where it is`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            watchingFilm(start = 1200.0)
            house.plays = { PlayAnswer.Not(nobody) }
            tuner.play(channel(2)) // which waits for the house, and the film plays on
            house.beating = { _, _ -> nobody }
            pass(200.seconds)
            house.beating = { _, _ -> Good(BeatReply(ok = false)) } // it is there again, and the session is not
            house.plays = { null }
            val before = house.beats.size
            while (house.beats.size == before) pass(100) // and the power is gone
        }
        assertEquals(1400.0, memory.now!!.unheard.single().beat.pos, 6.0)
    }

    @Test
    fun `what somebody did is written down before the house has heard it`() {
        MemoryOfNothing().let { memory ->
            evening(memory) {
                watchingFilm(start = 1200.0)
                house.beating = { _, _ -> CompletableDeferred<Nothing>().await() }
                tuner.pause()
                settle() // and the power is gone
            }
            assertEquals("pause", memory.now!!.unheard.single().beat.act)
        }
        val memory = MemoryOfNothing()
        evening(memory) {
            watchingFilm(start = 1200.0)
            house.beating = { _, _ -> CompletableDeferred<Nothing>().await() }
            tuner.seek(3000.0)
            settle()
            tuner.seek(4000.0) // the first one is still on its way
            settle() // and the power is gone
        }
        evening(memory) {
            tuner.openLast()
            settle()
            assertEquals(listOf(4000.0, "seek"), house.ended.single().second!!.let { listOf(it.pos, it.act) })
        }
    }

    @Test
    fun `by the house's clock and not by that of a box that had no power`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            pass(10.hours)
            tell(HouseEvent.Greeting(Hello("test", now()), again = false))
            watchingFilm(start = 1200.0)
            house.beating = { _, _ -> nobody }
            tuner.pause()
            settle()
        }
        evening(memory) {
            pass(13.hours)
            wrong = -(20.hours) // before that pause
            tuner.openLast()
            settle()
            assertEquals("it asks what time it is before it says how long ago that was", listOf("now", "end s1"), house.log.take(2))
            assertEquals(3 * 3600.0, house.ended.single().second!!.ago, 2.0)
        }
    }

    @Test
    fun `a film that was just left waits for its last word`() = evening {
        watchingFilm(start = 1200.0)
        val slow = CompletableDeferred<Unit>()
        house.ending = { _, _ -> slow.await(); Good(Unit) }
        pass(3.seconds)
        tuner.appHidden()
        settle()
        tuner.appShown()
        pass(1.seconds)
        assertEquals("or it would begin where the house was told last", 1, house.calls.size)
        slow.complete(Unit)
        settle()
        assertEquals(2, house.calls.size)
        assertEquals("a channel does not wait for that", "c:us:1", run {
            house.ending = { _, _ -> CompletableDeferred<Nothing>().await() }
            gives(movie(start = 1203.0))
            tuner.appHidden()
            tuner.play(channel(1))
            settle()
            asked.last()
        })
    }

    @Test
    fun `a house that cannot take the word in gets the place with the request`() = evening {
        watchingFilm(start = 1200.0)
        house.ending = { _, _ -> Failed.Refused(500, "internal", "Something went wrong here. Try again.") }
        pass(33.seconds)
        tuner.appHidden()
        pass(1.minutes)
        tuner.appShown()
        settle()
        assertEquals(1233.0, house.last.request.target.at!!, 0.5)
        assertEquals("and it stays written down", 1, memory.now!!.unheard.size)
    }

    @Test
    fun `a word that nobody hears is said again by itself, also while the app is hidden`() = evening {
        watchingFilm(start = 1200.0)
        house.ending = { _, _ -> nobody }
        tuner.appHidden()
        pass(20.seconds)
        house.ending = { _, _ -> Good(Unit) }
        pass(60.seconds)
        val said = house.ended.size
        assertEquals(emptyList<Any>(), memory.now!!.unheard)
        pass(10.minutes)
        assertEquals("and then no more", said, house.ended.size)
    }

    // ---- behind live ----

    /** Twenty minutes back in what is coming in. */
    private fun Evening.watchingFromBefore() {
        watching(1, long = 5.seconds)
        tuner.seek(now() - 1200.0)
        settle()
        pass(60.seconds)
        assertEquals(1, house.calls.size)
        assertEquals(1200.0, state.place.behind, 12.0)
    }

    @Test
    fun `one channel can be the one it always comes up on`() {
        val box = MemoryOfNothing()
        evening(box) {
            assertEquals("a new box has nothing", false, tuner.hasLast)
            watching(1)
            tuner.appHidden()
        }
        evening(box) {
            assertEquals(true, tuner.hasLast)
            tuner.openOn(channel(4))
            settle()
            assertEquals(listOf("c:us:4"), asked)
            assertTrue("nobody pressed for it", house.last.request.again)
        }
        evening(box) {
            house.line = Good(Line(state = "busy", say = "Kitchen: Otter Lane", card = channel(3)))
            tuner.openOn(channel(4), attended = false)
            settle()
            assertEquals("a line that somebody has stays theirs", 0, house.calls.size)
            assertEquals("busy", state.trouble?.code)
        }
    }

    @Test
    fun `who was watching from before comes back to where they were, and next morning to now`() {
        for (crash in listOf(false, true)) {
            val memory = MemoryOfNothing()
            var at = 0L
            evening(memory) {
                player.listed = 0.0..Double.MAX_VALUE
                tuner.play(channel(1))
                settle()
                gives(live(channel(1), windowStart = now() - 5400))
                tuner.seek(now() - 1200.0)
                pass(60.seconds)
                at = state.place.at.toLong()
                assertTrue("that is far back: ${state.place.behind}", state.place.behind > 1100)
                if (!crash) {
                    tuner.appHidden()
                    settle()
                }
            }
            evening(memory) {
                pass(5.minutes)
                tuner.openLast()
                settle()
                assertEquals("crash $crash", at.toDouble(), house.last.request.target.start.toDouble(), 6.0)
                house.last.answer.complete(PlayAnswer.Not(Failed.Refused(404, "part_gone", "That part isn't here any more.")))
                settle()
                assertEquals("the channel runs on", Target("c:us:1"), house.last.request.target)
                assertEquals("That part isn't here any more.", state.said!!.say)
            }
            evening(memory) {
                memory.now!!.let { memory.people[""] = it.copy(left = it.left!!.copy(target = Target("c:us:1", start = at), live = true, at = Dated(EVENING * 1000))) }
            }
            evening(memory) {
                pass(9.hours)
                tuner.openLast()
                settle()
                assertEquals(Target("c:us:1"), house.last.request.target)
            }
        }
    }

    // ---- what comes back, and what does not ----

    @Test
    fun `a film that waits for a word waits another night`() = evening {
        watchingFilm(start = 1200.0)
        tuner.appHidden()
        repeat(2) {
            pass(12.hours)
            tuner.appShown()
            settle()
            assertEquals(film(), state.left)
            tuner.appHidden()
            settle()
        }
        assertEquals("m:the-lantern-1978", memory.now!!.left!!.target.key)
    }

    @Test
    fun `a film that was over does not begin again`() = evening {
        watchingFilm(start = 6890.0)
        player.reports.tryEmit(PlayerReport.Finished(player.media))
        settle()
        tuner.appHidden()
        settle()
        tuner.appShown()
        settle()
        assertEquals(1, house.calls.size)
        assertNull(state.left)
    }

    @Test
    fun `a crash in the fourth hour is not taken for one from yesterday`() {
        val memory = MemoryOfNothing()
        evening(memory) {
            watchingFilm()
            pass(4.hours)
        }
        evening(memory) {
            pass(4.hours + 1.minutes)
            tuner.openLast()
            settle()
            assertEquals("m:the-lantern-1978", asked.last())
        }
    }

    @Test
    fun `last night's program of the channel that is on comes back, although its answer never came`() = evening {
        watching(1)
        tuner.play(lastNight, channel(1))
        settle()
        tuner.pause()
        tuner.appHidden()
        settle()
        tuner.appShown()
        settle()
        assertEquals(lastNight, house.last.request.target)
        gives(live(channel(1), start = 86_400.0, windowStart = EVENING - 86_400, ends = EVENING - 82_800))
        assertEquals("and paused, as they left it", Phase.PAUSED, state.phase)
    }

    @Test
    fun `OK after a trouble goes on with the program from the past, and not with the channel`() = evening {
        tuner.play(lastNight, channel(1))
        settle()
        gives(live(channel(1), start = 86_400.0, windowStart = EVENING - 86_400, ends = EVENING - 82_800), picture = false)
        pass(34.seconds)
        assertEquals("provider", state.trouble!!.code)
        assertEquals("also for a screen that plays the card", lastNight, state.trouble!!.resume!!.play)
        tuner.resume()
        settle()
        assertEquals(lastNight, house.last.request.target)
        gives(live(channel(1), start = 86_434.0, windowStart = EVENING - 86_400, ends = EVENING - 82_800))
        pass(5.seconds)
        tuner.screenAsleep()
        settle()
        tuner.appShown() // nobody is there, so it stands
        settle()
        assertEquals(lastNight.copy(start = lastNight.start + 5), house.last.request.target)
        assertTrue(state.paused)
    }
}
