package tallylamp.core.tune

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
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Target
import tallylamp.core.wire.TracksChoice

/** What the server hears. Whose place counts depends on it (ARCHITECTURE.md, "Whose place it is"; Beat in internal/api/types.go). */
class BeatTest {
    private fun Evening.beats() = house.beats.map { it.second }

    @Test
    fun `every five seconds, numbered, with what was watched since the last one`() = evening {
        watching(1)
        pass(20.seconds)
        assertEquals(listOf(1, 2, 3, 4), beats().map { it.seq })
        assertEquals(20.0, beats().sumOf { it.played }, 0.15)
        val b = beats().last()
        assertEquals("playing", b.state)
        assertEquals("c:us:1", b.key)
        assertEquals("a channel counts in unix time", EVENING - 12 + 20.0, b.pos, 1.0)
        assertEquals(11.0, b.ahead, 0.0)
        assertEquals("", b.act)
        // The next session begins anew, and what is told last about this one is numbered with it.
        watching(2)
        assertEquals(5, house.last.request.last!!.seq)
        pass(5.seconds)
        assertEquals(1, beats().last().seq)
    }

    @Test
    fun `an act is told until it was heard, with how long ago it was`() = evening {
        watchingFilm(start = 100.0)
        house.beating = { _, _ -> nobody }
        pass(3.seconds)
        tuner.pause()
        settle()
        assertEquals(listOf("pause", "paused"), beats().last().let { listOf(it.act, it.state) })
        assertEquals(0.0, beats().last().ago, 0.01)
        pass(10.seconds)
        assertEquals("pause", beats().last().act)
        assertTrue(beats().last().ago in 6.9..10.0)
        house.beating = { _, _ -> Good(BeatReply(ok = true)) }
        pass(5.seconds)
        assertEquals("pause", beats().last().act)
        pass(5.seconds)
        assertEquals("heard, and not said again", "", beats().last().act)
        assertEquals("nothing was watched meanwhile", 0.0, beats().last().played, 0.0)
        assertEquals("what the lost beats carried is not lost", 3.0, beats().filter { it.played > 0 }.maxOf { it.played }, 0.1)
    }

    @Test
    fun `an act that came while a beat was on its way is told with the next one`() = evening {
        watchingFilm(start = 100.0)
        val slow = CompletableDeferred<Unit>()
        house.beating = { _, _ -> slow.await(); Good(BeatReply(ok = true)) }
        pass(5.seconds) // on its way, without an act
        tuner.pause()
        pass(1.seconds)
        assertEquals("one at a time, so that none is overtaken", 1, beats().size)
        house.beating = { _, _ -> Good(BeatReply(ok = true)) }
        slow.complete(Unit)
        settle()
        assertEquals("pause", beats().last().act)
        assertEquals(1.0, beats().last().ago, 0.05)
    }

    @Test
    fun `what the player does by itself is no act`() = evening {
        watchingFilm(start = 100.0)
        player.starve()
        pass(5.seconds)
        assertEquals(listOf("", "buffering"), beats().last().let { listOf(it.act, it.state) })
    }

    @Test
    fun `a key says that somebody is there, once`() = evening {
        watching(1)
        pass(5.seconds)
        house.beats.clear()
        pass(5.seconds)
        assertFalse(beats().last().touch)
        tuner.touch()
        pass(5.seconds)
        assertTrue(beats().last().touch)
        pass(5.seconds)
        assertFalse(beats().last().touch)
    }

    @Test
    fun `a chosen track is told once, and again when nobody heard it`() = evening {
        watchingFilm()
        house.beating = { _, _ -> nobody }
        tuner.chose(audio = "de")
        pass(5.seconds)
        tuner.chose(text = "off")
        house.beating = { _, _ -> Good(BeatReply(ok = true)) }
        pass(5.seconds)
        assertEquals(TracksChoice("de", "off"), beats().last().chose)
        pass(5.seconds)
        assertNull(beats().last().chose)
    }

    @Test
    fun `pictures that were left out count since the last beat`() = evening {
        watching(1)
        player.dropped = 7
        pass(5.seconds)
        player.dropped = 9
        pass(5.seconds)
        assertEquals(listOf(7, 2), beats().map { it.drops })
    }

    @Test
    fun `the next episode says whether somebody took it`() = evening {
        val next = film("s:harbor-lights-2020/1/2").copy(kind = "episode")
        watchingFilm(next = next)
        pass(7.seconds)
        tuner.next(taken = true)
        settle()
        assertEquals("next", house.last.request.last!!.act)
        assertFalse(house.last.request.again)
        gives(movie(next, next = film("s:harbor-lights-2020/1/3")))
        pass(9.seconds)
        tuner.touch() // somebody is there, and does nothing about the place
        tuner.next(taken = false)
        settle()
        val r = house.last.request
        assertEquals("s:harbor-lights-2020/1/3", r.target.key)
        assertEquals("", r.last!!.act)
        assertTrue("it began by itself", r.again)
        assertEquals("since somebody took the one before", 9.0, r.ago, 0.1)
    }

    @Test
    fun `the end is told at once`() = evening {
        watchingFilm(start = 6890.0)
        player.reports.tryEmit(PlayerReport.Finished(player.media))
        settle()
        assertEquals("ended", beats().last().state)
        assertEquals(Phase.ENDED, state.phase)
        tuner.resume()
        settle()
        assertEquals("from the beginning", 0.0, player.seeks.last(), 0.0)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `beats bring how far a channel reaches, and what it sends`() = evening {
        val s = watching(1)
        val changed = checkNotNull(s.live).copy(edge = now() + 5, windowStart = now() - 300, comes = tallylamp.core.wire.Comes(quality = s.quality, path = "sound converted", line = "720p50, 5.1", here = "Stereo, made from 5.1"))
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = changed)) }
        pass(5.seconds)
        assertEquals("720p50, 5.1", state.session!!.line)
        assertEquals("Stereo, made from 5.1", state.session!!.here)
        assertEquals(changed.windowStart, state.place.live!!.windowStart)
        pass(3.seconds)
        assertEquals("the edge goes on between beats", EVENING + 8.0, state.place.edge, 0.1)
        assertTrue(state.place.atEdge)
    }

    @Test
    fun `the sound tracks of a channel and its rate are those of the last beat`() = evening {
        val s = watching(1)
        fun track(id: Int, lang: String) = tallylamp.core.wire.Track(id = id, kind = "audio", codec = "ac3", lang = lang)
        val comes = tallylamp.core.wire.Comes(quality = s.quality, rate = 59.94, path = "as is", line = "1080i", audio = listOf(track(257, "eng"), track(258, "spa")))
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = checkNotNull(s.live).copy(comes = comes))) }
        pass(5.seconds)
        assertEquals(listOf(257, 258), state.session!!.audio.map { it.id })
        assertEquals(59.94, state.session!!.rate, 0.0)
        // A program in one language after it.
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = checkNotNull(s.live).copy(comes = comes.copy(audio = listOf(track(257, "eng")))))) }
        pass(5.seconds)
        assertEquals(listOf(257), state.session!!.audio.map { it.id })
    }

    @Test
    fun `a screen may have its own time after which it is asked whether anybody still watches`() = evening {
        tuner.play(channel(1))
        settle()
        assertNull("as the person has it", house.last.request.still)
        tuner.settings = TuneSettings(still = 0)
        tuner.play(channel(2))
        settle()
        assertEquals("never", 0, house.last.request.still)
    }

    @Test
    fun `a channel that was opened before anybody knew what comes in is asked about at once`() = evening {
        tuner.play(channel(1))
        settle()
        gives(live(channel(1), line = ""))
        assertEquals(1, house.beats.size)
    }

    @Test
    fun `starting a film from the start is not the same as resuming it`() = evening {
        tuner.play(Target("m:the-lantern-1978", at = 0.0), film())
        settle()
        assertEquals(0.0, house.last.request.target.at!!, 0.0)
        assertEquals("original", house.last.request.quality)
        assertEquals(caps, house.last.request.caps)
    }


    @Test
    fun `the last word of a request that was taken back is said again with the next one`() = evening {
        watching(1, long = 5.seconds)
        pass(3.seconds)
        tuner.chose(audio = "de")
        tuner.zap(1)
        settle()
        pass(400)
        tuner.zap(1)
        settle()
        val last = house.last.request.last!!
        assertEquals(TracksChoice("de"), last.chose)
        assertTrue(last.touch)
        assertEquals(3.4, last.played, 0.11)
    }

    // ---- heard or not ----

    @Test
    fun `only the house itself can have heard it`() {
        for ((who, answer) in mapOf(
            "a house that is starting" to Failed.Refused(503, "restarting", "Tallylamp is restarting."),
            "a proxy in front of a house that is away" to Failed.Garbled(502, "not_json", "Something between here and Tallylamp answered instead of it."),
            "a house that has trouble of its own" to Failed.Refused(500, "internal", "Something went wrong here."),
            "a house that does not know this screen" to Failed.Refused(401, "signed_out", "Sign in."),
        )) evening {
            watchingFilm(start = 100.0)
            house.beating = { _, _ -> answer }
            tuner.pause()
            settle()
            house.beating = { _, _ -> Good(BeatReply(ok = true)) }
            pass(5.seconds)
            assertEquals(who, "pause", beats().last().act)
        }
    }

    @Test
    fun `the last word counts also when the session is long over`() = evening {
        watchingFilm(start = 100.0)
        house.beating = { _, _ -> CompletableDeferred<Nothing>().await() }
        pass(33.seconds) // the beat after 5 s has no answer yet
        tuner.appHidden()
        settle()
        val last = house.ended.single().second!!
        assertEquals("with what the one before it carried", 33.0, last.played, 0.2)
        assertEquals("nothing was done that is not known", "", last.act)
        assertEquals("but when they last did something is said", 33.0, last.ago, 0.1)
        assertTrue(last.late > 0)
        tuner.play(film())
        settle()
        assertEquals("an ordinary request has none", null, house.last.request.last)
    }

    @Test
    fun `a session that is over took nothing in`() = evening {
        watchingFilm(start = 100.0)
        house.beating = { _, _ -> nobody }
        pass(3.minutes)
        house.beating = { _, _ -> Good(BeatReply(ok = false)) }
        pass(5.seconds)
        val last = house.last.request.last!!
        assertEquals("the house had let go of it while it was away", "s1", house.last.request.replace)
        assertEquals(185.0, last.played, 0.3)
        assertTrue(last.late > 0)
    }

    @Test
    fun `what somebody did elsewhere is not about this film`() = evening {
        watchingFilm(start = 100.0)
        pass(60.seconds)
        house.plays = { PlayAnswer.Not(nobody) }
        tuner.play(channel(2))
        pass(30.seconds)
        house.beating = { _, _ -> nobody }
        tuner.appHidden()
        settle()
        assertEquals("they pressed play on it when it began", 90.0, house.ended.single().second!!.ago, 0.5)
    }

    // ---- a player that is told by others, or knows nothing ----

    @Test
    fun `a place before the beginning is none`() = evening {
        watchingFilm(start = 100.0)
        pass(10.seconds)
        player.lost = true
        pass(10.seconds)
        assertEquals(110.0, state.place.at, 0.1)
        assertTrue("${beats().map { it.pos }}", beats().all { it.pos in 100.0..111.0 })
        tuner.appHidden()
        settle()
        assertEquals(110.0, house.ended.single().second!!.pos, 0.1)
    }

    @Test
    fun `a media key that went through the system is what somebody did`() = evening {
        watchingFilm(start = 100.0)
        pass(7.seconds)
        player.pause()
        player.reports.tryEmit(PlayerReport.Stood(player.media, person = true))
        settle()
        assertEquals(Phase.PAUSED, state.phase)
        assertEquals(listOf("pause", "paused", true), beats().last().let { listOf(it.act, it.state, it.touch) })
        pass(60.seconds)
        assertEquals(107.0, state.place.at, 0.1)
        player.play()
        player.reports.tryEmit(PlayerReport.WentOn(player.media, person = true))
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals("play", beats().last().act)
    }

    @Test
    fun `another app that takes the sound is nobody`() = evening {
        watchingFilm(start = 100.0)
        pass(7.seconds)
        player.pause()
        player.reports.tryEmit(PlayerReport.Stood(player.media, person = false))
        settle()
        assertEquals(Phase.PAUSED, state.phase)
        assertEquals(listOf("", "paused", false), beats().last().let { listOf(it.act, it.state, it.touch) })
        player.play()
        player.reports.tryEmit(PlayerReport.WentOn(player.media, person = false))
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        // Somebody pauses it. Then the sound comes back to it, and it stays as they left it.
        player.pause()
        player.reports.tryEmit(PlayerReport.Stood(player.media, person = false))
        settle()
        tuner.pause()
        player.play()
        player.reports.tryEmit(PlayerReport.WentOn(player.media, person = false))
        settle()
        assertEquals(Phase.PAUSED, state.phase)
        assertFalse(player.playing)
    }

    @Test
    fun `the sound comes back after so long that the house has let go of the film`() = evening {
        watchingFilm(start = 100.0)
        player.pause()
        player.reports.tryEmit(PlayerReport.Stood(player.media, person = false))
        settle()
        house.beating = { _, _ -> Good(BeatReply(ok = false)) }
        pass(60.seconds)
        assertEquals(1, house.calls.size)
        player.play()
        player.reports.tryEmit(PlayerReport.WentOn(player.media, person = false))
        settle()
        assertEquals("nobody would hear where it is", 2, house.calls.size)
        assertFalse("so it stands until then", player.playing)
        assertTrue(house.last.request.again)
    }
}
