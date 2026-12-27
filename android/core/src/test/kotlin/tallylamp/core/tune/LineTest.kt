package tallylamp.core.tune

import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.time.Duration.Companion.minutes
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Card
import tallylamp.core.wire.Command
import tallylamp.core.wire.Conflict
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Hello
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.PromptOption
import tallylamp.core.wire.Stage
import tallylamp.core.wire.Stopped
import tallylamp.core.wire.Target

/** Several people and one line: questions, answers, and being stopped (docs/LINE.md). */
class LineTest {
    private val join = ConflictOption("join", "Watch it too", target = Target("c:us:9"))
    private val ask = ConflictOption("ask", "Ask to switch")
    private val switch = ConflictOption("switch", "Switch now", stops = true)

    private fun Evening.answers(c: Conflict) {
        house.last.answer.complete(PlayAnswer.Asked(c))
        settle()
    }

    /** One is on, and another person has what two needs. */
    private fun Evening.askedAbout(vararg options: ConflictOption) {
        watching(1, long = 5.seconds)
        tuner.play(channel(2))
        settle()
        answers(sheet(*options))
    }

    // ---- the sheet ----

    @Test
    fun `a question lies over what was on, which goes on and is told about`() = evening {
        askedAbout(join, ask, switch)
        assertEquals(Phase.ASKED, state.phase)
        assertEquals(channel(2), state.question!!.card)
        assertEquals("under it", channel(1), state.card)
        assertTrue(player.playing)
        val before = house.beats.size
        pass(10.seconds)
        assertEquals(before + 2, house.beats.size)
        assertTrue("numbers go on after the last word that was taken back", house.beats.last().second.seq > house.last.request.last!!.seq)
        tuner.dismiss()
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(channel(1), state.card)
        pass(60.seconds)
        assertEquals("nothing else is asked for", 2, house.calls.size)
    }

    @Test
    fun `an answer goes back with the name of the sheet`() = evening {
        askedAbout(join, switch)
        tuner.choose("switch")
        settle()
        val r = house.last.request
        assertEquals(listOf("switch", "q1", "c:us:2", "s1"), listOf(r.choice, r.conflict, r.target.key, r.replace))
        gives(live(channel(2)))
        assertNull(state.question)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `joining plays what the option names`() = evening {
        askedAbout(join, switch)
        tuner.choose("join")
        settle()
        assertEquals("c:us:9", house.last.request.target.key)
    }

    @Test
    fun `ending the picture of somebody who cannot be asked takes two presses`() = evening {
        askedAbout(join, switch.copy(confirm = "Stop the living room TV now"))
        tuner.choose("switch")
        settle()
        assertEquals("switch", state.question!!.armed)
        assertEquals(2, house.calls.size)
        tuner.choose("switch")
        settle()
        assertEquals("switch", house.last.request.choice)
    }

    @Test
    fun `while somebody is being asked the sheet stays, and so does what is on`() = evening {
        askedAbout(join, ask, switch)
        tuner.choose("ask")
        settle()
        assertEquals("ask", house.last.request.choice)
        assertEquals(clock.now + 20_000, state.question!!.askingUntil)
        assertEquals(Phase.ASKED, state.phase)
        tuner.choose("switch")
        settle()
        assertEquals("one answer at a time", 3, house.calls.size)
        pass(18.seconds)
        assertTrue(player.playing)
        assertTrue("the session under it stays alive", house.beats.last().second.seq > house.last.request.last!!.seq)
        answers(sheet(join, switch, title = "Mila is still watching."))
        assertEquals("Mila is still watching.", state.question!!.conflict.title)
        assertNull(state.question!!.askingUntil)
        tuner.dismiss()
        assertEquals(channel(1), state.card)
    }

    @Test
    fun `closing the sheet while somebody is asked takes the question back`() = evening {
        askedAbout(ask)
        tuner.choose("ask")
        settle()
        tuner.dismiss()
        settle()
        assertTrue(house.last.takenBack)
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(channel(1), state.card)
    }

    @Test
    fun `a promise is said and closes the question`() = evening {
        askedAbout(ConflictOption("notify", "Tell me when it's free"))
        tuner.choose("notify")
        settle()
        answers(Conflict(id = "q2", title = "We'll tell you when it's free", body = "", holder = sheet().holder))
        assertEquals("We'll tell you when it's free", state.said!!.say)
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(channel(1), state.card)
    }

    @Test
    fun `when only trying again is left it is the provider, and one press leads back`() = evening {
        askedAbout(ConflictOption("again", "Try again"))
        assertEquals(Phase.FAILED, state.phase)
        assertEquals("provider", state.trouble!!.code)
        assertEquals("what did not come", channel(2), state.card)
        assertEquals("the line is let go", "s1", house.ended.single().first)
        assertEquals("the last picture stays under the words", true, player.closed)
        assertEquals(channel(1), state.previous)
        tuner.resume()
        settle()
        assertEquals("c:us:2", asked.last())
    }

    @Test
    fun `arrows go on from the channel that did not come`() = evening {
        askedAbout(ConflictOption("again", "Try again"))
        tuner.zap(1)
        settle()
        assertEquals("c:us:3", asked.last())
    }

    @Test
    fun `what is refused outright leaves the picture alone`() = evening {
        watching(1)
        tuner.play(channel(2))
        settle()
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(403, "not_allowed", "That program is for grown-ups.")))
        settle()
        assertEquals("That program is for grown-ups.", state.said!!.say)
        assertEquals(channel(1), state.card)
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(emptyList<Any>(), house.ended)
    }

    // ---- a tune that fails later ----

    @Test
    fun `steps are shown as the house tells them, also before it has answered`() = evening {
        tuner.play(channel(1))
        settle()
        tell(HouseEvent.Staged(Stage("s1", "opening", 200, "Waiting for the provider", usual = 2300)))
        assertEquals(listOf("opening", "Waiting for the provider", 2300L), state.tuning!!.let { listOf(it.stage, it.say, it.usual) })
        gives(live(channel(1)), picture = false)
        tell(HouseEvent.Staged(Stage("s1", "bytes", 900, "First bytes")))
        tell(HouseEvent.Staged(Stage("another", "picture", 900, "Picture")))
        assertEquals("bytes", state.tuning!!.stage)
        tell(HouseEvent.Staged(Stage("s1", "opening", 1900, "Trying the backup feed")))
        assertEquals("Trying the backup feed", state.tuning!!.say)
        player.show()
        settle()
        assertNull(state.tuning)
    }

    @Test
    fun `a tune that fails after it was granted shows the sheet that comes with it`() = evening {
        tuner.play(channel(1))
        settle()
        gives(live(channel(1), id = "one"), picture = false)
        tell(HouseEvent.Staged(Stage("one", "failed", 3000, "Mila is watching", trouble = sheet(join, switch))))
        assertEquals(Phase.ASKED, state.phase)
        assertEquals(channel(1), state.question!!.card)
        tuner.dismiss()
        assertEquals(Phase.IDLE, state.phase)
    }

    @Test
    fun `a failure that overtakes the answer is not forgotten`() = evening {
        tuner.play(channel(1))
        settle()
        tell(HouseEvent.Staged(Stage("one", "failed", 3000, "The provider isn't answering.", trouble = sheet(ConflictOption("again", "Try again"), title = "The provider isn't answering."))))
        assertEquals("the answer has not come yet", Phase.TUNING, state.phase)
        gives(live(channel(1), id = "one"), picture = false)
        assertEquals("provider", state.trouble!!.code)
    }

    // ---- being stopped ----

    @Test
    fun `what somebody stopped stays stopped until somebody asks for it`() = evening {
        val back = ConflictOption("switch", "Take it back", confirm = "Stop the living room TV now", target = Target("c:us:1"))
        watching(1, long = 60.seconds)
        stops("s1", "Living room TV switched to Tumble", listOf(join, back))
        assertEquals(Phase.FAILED, state.phase)
        assertEquals("Living room TV switched to Tumble. Your place is saved.", state.trouble!!.say)
        assertEquals(channel(1), state.trouble!!.resume)
        assertEquals("the picture stands under the words", true, player.closed)
        assertEquals("it is over there already", emptyList<Any>(), house.ended)
        pass(600.seconds)
        assertEquals(1, house.calls.size)
        assertEquals("nothing is told about it any more", 60 / 5, house.beats.size)
        tuner.choose("switch")
        assertEquals("switch", state.trouble!!.armed)
        tuner.choose("switch")
        settle()
        assertEquals(listOf("switch", "c:us:1", ""), house.last.request.let { listOf(it.choice, it.target.key, it.replace) })
        assertFalse(house.last.request.again)
    }

    @Test
    fun `whether the place is saved is said by the field, whatever words the title has`() = evening {
        watching(1)
        house.beating = { id, _ -> Good(BeatReply(ok = false, stopped = Stopped(id, "Theo switched to a show about money saved", saved = true))) }
        pass(5.seconds)
        assertEquals("Theo switched to a show about money saved. Your place is saved.", state.trouble!!.say)
    }

    @Test
    fun `a screen that did not hear of it is told with the next beat`() = evening {
        watching(1)
        house.beating = { id, _ -> Good(BeatReply(ok = false, stopped = Stopped(id, "Sam turned it off", saved = true))) }
        pass(5.seconds)
        assertEquals("Sam turned it off. Your place is saved.", state.trouble!!.say)
        pass(60.seconds)
        assertEquals(1, house.calls.size)
    }

    @Test
    fun `stopped before the answer that names the session has come`() = evening {
        tuner.play(channel(1))
        settle()
        stops("one")
        assertEquals(Phase.TUNING, state.phase)
        gives(live(channel(1), id = "one"), picture = false)
        assertEquals("stopped", state.trouble!!.code)
    }

    @Test
    fun `stopped while they are on the way to another channel is no news`() = evening {
        watching(1, long = 60.seconds)
        tuner.zap(1)
        settle()
        stops("s1")
        assertEquals(Phase.TUNING, state.phase)
        gives(live(channel(2)))
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.trouble)
        assertEquals(channel(1), state.previous)
    }

    @Test
    fun `a film that is stopped on the way does not play on unseen by the house`() = evening {
        watchingFilm(start = 100.0)
        tuner.play(channel(2))
        settle()
        stops("s1")
        val at = house.ended.single().second!!.pos
        pass(20.seconds)
        assertEquals(at, player.place()!!.at, 0.1)
    }

    @Test
    fun `stopped while they are on the way, and the other one is refused`() = evening {
        watching(1)
        tuner.zap(1)
        settle()
        stops("s1")
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(403, "not_allowed", "That program is for grown-ups.")))
        settle()
        assertEquals("there is nothing to go back to", "That program is for grown-ups.", state.trouble!!.say)
        assertEquals(true, player.closed)
    }

    @Test
    fun `stopped while it was coming back by itself, it stays stopped`() = evening {
        watching(1, long = 60.seconds)
        player.breaks(Broken.NOT_READY)
        settle()
        assertEquals(2, house.calls.size)
        stops("s1")
        assertEquals("stopped", state.trouble!!.code)
        assertTrue(house.last.takenBack)
        pass(60.seconds)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a film that is stopped tells where it was, which the house last heard seconds ago`() = evening {
        watchingFilm(start = 100.0)
        pass(9.seconds)
        stops("s1")
        assertEquals(109.0, house.ended.single().second!!.pos, 0.1)
        assertEquals("stopped", state.trouble!!.code)
        tuner.resume()
        settle()
        assertEquals("the house knows the place", Target("m:the-lantern-1978"), house.last.request.target)
    }

    @Test
    fun `stopped under a question leaves the question`() = evening {
        askedAbout(join, switch)
        stops("s1")
        assertEquals(Phase.ASKED, state.phase)
        tuner.dismiss()
        assertEquals(Phase.IDLE, state.phase)
    }

    @Test
    fun `stopped because the line had moved for something that came to nothing, it comes back`() = evening {
        fun nothingComesOf(n: Int) {
            tuner.play(channel(n))
            settle()
            house.last.answer.complete(PlayAnswer.Not(Failed.Refused(500, "internal", "Something went wrong here. Try again.")))
            settle()
        }
        watching(1)
        nothingComesOf(2)
        pass(3.seconds)
        stops("s1", "The provider stopped sending Channel 1")
        assertNull(state.trouble)
        assertEquals("c:us:1", asked.last())
        assertTrue(house.last.request.again)
        // Later it is somebody's doing again.
        gives(live(channel(1), id = "new"))
        nothingComesOf(2)
        pass(11.seconds)
        stops("new")
        assertEquals("stopped", state.trouble!!.code)
    }

    // ---- a provider that has nothing ----

    private fun Evening.nothingComes(say: String = "The provider isn't sending this channel.") {
        house.last.answer.complete(PlayAnswer.Asked(sheet(ConflictOption("again", "Try again"), title = say)))
        settle()
    }

    @Test
    fun `the arrows go on from a channel that does not come`() = evening {
        watching(1, long = 60.seconds)
        tuner.zap(1)
        settle()
        nothingComes()
        assertEquals("c:us:2", state.trouble!!.resume!!.key)
        assertEquals("a list opens where they are, and not where they were", channel(2), state.last)
        pass(1.seconds)
        assertEquals(channel(1), state.previous)
        tuner.zap(1)
        assertNull(state.trouble)
        assertEquals(channel(3), state.card)
        settle()
        assertEquals("c:us:3", asked.last())
        nothingComes()
        tuner.zap(1, repeat = true)
        assertEquals("a key that is held names them over the last picture", listOf(null, channel(4), channel(4), Phase.TUNING), state.let { listOf(it.trouble, it.passing, it.card, it.phase) })
        tuner.zap(1, repeat = true)
        pass(400)
        assertEquals("c:us:5", asked.last())
    }

    @Test
    fun `it is looked for again without a press, and the words stay meanwhile`() = evening {
        watching(1, long = 60.seconds)
        tuner.zap(1)
        settle()
        nothingComes()
        val before = state.trouble!!
        assertTrue(before.again)
        val n = house.calls.size
        pass(6.seconds)
        assertEquals("asked once more", n + 1, house.calls.size)
        assertEquals("c:us:2", asked.last())
        assertTrue("nobody pressed for it", house.last.request.again)
        assertEquals("nothing on the screen has changed", before to Phase.FAILED, state.trouble to state.phase)
        nothingComes()
        assertEquals(before, state.trouble)
        pass(8.seconds)
        assertEquals("a little later each time", n + 1, house.calls.size)
        pass(2.seconds)
        assertEquals(n + 2, house.calls.size)
        gives(live(channel(2)), picture = false)
        assertEquals("until there is a picture", Phase.FAILED, state.phase)
        player.show()
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.trouble)
    }

    @Test
    fun `looking for it again takes a line from nobody, and ends with the evening`() = evening {
        tuner.play(channel(2))
        settle()
        nothingComes()
        house.line = Good(tallylamp.core.wire.Line(state = "busy", say = "Kitchen: Otter Lane", card = channel(5), use = "live"))
        pass(5.minutes)
        assertEquals("not asked for while somebody has it", 1, house.calls.size)
        assertEquals("provider", state.trouble!!.code)
        house.line = Good(tallylamp.core.wire.Line(state = "free", say = "Free"))
        pass(31.seconds)
        assertEquals(2, house.calls.size)
        nothingComes()
        pass(10.minutes)
        val asked = house.calls.size
        while (house.last.answer.complete(PlayAnswer.Not(Failed.Refused(502, "provider", "No.")))) settle()
        pass(20.minutes)
        assertTrue("nobody is there any more", house.calls.size <= asked + 1)
    }

    @Test
    fun `what somebody else stopped, and what is not in the list any more, is not looked for`() = evening {
        watching(1)
        stops("s1")
        assertFalse(state.trouble!!.again)
        pass(2.minutes)
        assertEquals(1, house.calls.size)
        tuner.play(channel(2))
        settle()
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(404, "gone", "That isn't in the list any more.")))
        settle()
        pass(2.minutes)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a channel that the provider dropped comes back by itself`() = evening {
        watching(1, long = 60.seconds)
        tell(HouseEvent.Ended(Stopped(session = "s1", title = "The provider stopped sending Channel 1", saved = true, resume = channel(1), lost = true)))
        assertEquals("The provider stopped sending Channel 1.", state.trouble!!.say)
        pass(6.seconds)
        assertEquals("c:us:1", asked.last())
        gives(live(channel(1)))
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `a channel that has stopped sending says so and plays nothing twice`() = evening {
        val s = watching(1, long = 20.seconds)
        val stood = now()
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = s.live!!.copy(edge = stood))) }
        pass(16.seconds)
        assertEquals("what is here plays", Phase.PLAYING, state.phase)
        player.starve()
        pass(1.seconds)
        assertEquals("Channel 1 stopped sending. Trying again.", state.waiting)
        pass(40.seconds)
        assertEquals("it is not opened anew: that would play the last seconds once more", 1, house.calls.size)
        assertEquals("and that is said all the time", "Channel 1 stopped sending. Trying again.", state.waiting)
    }

    @Test
    fun `a word about another session is not for this one`() = evening {
        watching(1)
        stops("s0")
        assertEquals(Phase.PLAYING, state.phase)
    }

    // ---- what the house asks ----

    private fun prompt(deadline: Long, default: String = "stop", play: Target? = null) = Prompt(
        id = "p1", title = "Still there?", options = listOf(PromptOption("keep", "Keep it"), PromptOption("switch", "Switch to Tumble", play = play)), deadline = deadline, default = default,
    )

    @Test
    fun `a question of the house goes when it is answered, and what the answer plays is played`() = evening {
        watching(1)
        tell(HouseEvent.Asks(prompt(now() + 60, play = Target("c:us:4"))))
        assertEquals("p1", state.prompt!!.id)
        tuner.answer("p1", "switch")
        settle()
        assertNull(state.prompt)
        assertEquals(listOf("p1" to "switch"), house.replies)
        assertEquals("c:us:4", asked.last())
    }

    @Test
    fun `at the deadline, by the server's clock, the default happens`() = evening {
        watching(1)
        // This box is 100 s behind the house.
        tell(HouseEvent.Greeting(Hello("test", now() + 100), again = false))
        tell(HouseEvent.Asks(prompt(now() + 100 + 30, default = "switch", play = Target("c:us:4"))))
        pass(29.seconds)
        assertEquals("p1", state.prompt!!.id)
        pass(1.seconds)
        assertNull(state.prompt)
        assertEquals("c:us:4", asked.last())
        assertTrue("nobody pressed that", house.last.request.again)
        assertEquals("the server knows by itself", emptyList<Any>(), house.replies)
    }

    @Test
    fun `answered elsewhere it is withdrawn`() = evening {
        tell(HouseEvent.Asks(prompt(now() + 60, default = "switch", play = Target("c:us:4"))))
        tell(HouseEvent.Unasks("p1"))
        assertNull(state.prompt)
        pass(100.seconds)
        assertEquals(0, house.calls.size)
    }

    // ---- a phone as the remote ----

    @Test
    fun `a phone drives this screen`() = evening {
        watching(1, long = 5.seconds)
        tell(HouseEvent.Told(Command("pause")))
        assertEquals(Phase.PAUSED, state.phase)
        assertEquals("pause", house.beats.last().second.act)
        tell(HouseEvent.Told(Command("toggle")))
        assertEquals(Phase.PLAYING, state.phase)
        tell(HouseEvent.Told(Command("play", target = Target("c:us:3"))))
        assertEquals("c:us:3", asked.last())
        gives(live(Card(key = "c:us:3", kind = "channel", title = "Channel 3")))
        tell(HouseEvent.Told(Command("dance"))) // from a newer house
        tell(HouseEvent.Told(Command("stop")))
        assertEquals(Phase.IDLE, state.phase)
        assertEquals("s2", house.ended.single().first)
    }

    // ---- what becomes of the picture under a question ----

    @Test
    fun `a film that broke while something else was asked for comes back when the sheet is closed`() = evening {
        watchingFilm(start = 100.0)
        tuner.play(channel(2))
        settle()
        player.breaks(Broken.NETWORK)
        settle()
        answers(sheet(join, switch))
        assertEquals(Phase.ASKED, state.phase)
        pass(5.seconds)
        assertEquals("the question waits for its answer", Phase.ASKED, state.phase)
        tuner.dismiss()
        assertEquals("no picture stands there without a word", Phase.LOST, state.phase)
        pass(2.seconds)
        assertEquals("m:the-lantern-1978", asked.last())
    }

    @Test
    fun `a question stays open whatever becomes of the picture under it`() {
        for ((what, happens) in mapOf<String, Evening.() -> Unit>(
            "it cannot be decoded" to { player.breaks(Broken.PICTURE) },
            "it stands still" to { player.starve(); pass(40.seconds) },
            "the house has forgotten it" to { house.beating = { _, _ -> Good(BeatReply(ok = false)) }; pass(10.seconds) },
            "its media are gone" to { player.breaks(Broken.NOT_READY) },
        )) evening {
            watchingFilm(start = 100.0)
            tuner.play(channel(2))
            settle()
            answers(sheet(join, switch))
            happens()
            settle()
            assertEquals(what, Phase.ASKED, state.phase)
            assertEquals(what, channel(2), state.question!!.card)
            assertEquals(what, 2, house.calls.size)
            tuner.dismiss()
            pass(2.seconds)
            assertEquals("$what: it goes on with it", "m:the-lantern-1978", asked.last())
        }
    }

    @Test
    fun `a picture that stood still under a question and runs again is left alone`() = evening {
        askedAbout(join, switch)
        player.starve()
        pass(40.seconds)
        player.stuck = false
        player.play()
        player.reports.tryEmit(PlayerReport.Moves(player.media))
        settle()
        tuner.dismiss()
        pass(5.seconds)
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a question whose time was up long ago starts nothing`() = evening {
        watching(1)
        tell(HouseEvent.Asks(prompt(now() - 7200, default = "switch", play = Target("m:old"))))
        pass(5.seconds)
        assertNull(state.prompt)
        assertEquals(listOf("c:us:1"), asked)
    }
}
