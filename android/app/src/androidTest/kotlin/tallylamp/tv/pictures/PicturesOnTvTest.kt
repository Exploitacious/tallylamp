package tallylamp.tv.pictures

import android.view.KeyEvent.*
import androidx.compose.runtime.snapshotFlow
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Press
import tallylamp.core.pages.Page
import tallylamp.core.pictures.LastSet
import tallylamp.core.settings.All
import tallylamp.core.settings.Corner
import tallylamp.core.settings.Size
import tallylamp.core.settings.SoundGoes
import tallylamp.core.tune.Phase
import tallylamp.core.watch.BarRow
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Target
import tallylamp.tv.Evening
import tallylamp.tv.Hands

/** A second picture with the remote: small in a corner, changed with the large one, and up to four beside each other (app/evening.sh tallylamp.tv.pictures.PicturesOnTvTest). */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class PicturesOnTvTest {
    private val tv = Evening.tv
    private val desk get() = tv.pictures
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }
    private val b by lazy { Evening.channels[1] }

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() {
        Evening.begins()
        Hands.onMain {
            desk.strict = false // no emulator has a chip for this
            desk.closes()
            desk.sets.clear() // what an earlier test had side by side is not what this one is about
        }
        films // before anything has the line
    }

    private fun line(): String? = (runBlocking { Evening.phone.line() } as Good).value.card?.key

    private fun plays(p: Picture) = p.state.phase == Phase.PLAYING && p.player.state.value.picture.shown > 5

    /** What the ring is around says so first, and more after it. */
    private fun ringOn(what: String) = Hands.eventually("the ring on $what, and not on \"${Hands.focused}\"", 5000) { Hands.focused.startsWith(what) }

    private fun button(id: String) {
        if (Hands.onMain { desk.entered }) Hands.press(KEYCODE_BACK)
        Evening.button(id)
    }

    /** The movies of the demo are three minutes long, and on a busy machine one may be over by now. */
    private fun stands(p: Picture) = p.state.paused || p.state.phase == Phase.ENDED

    private fun small(film: Card = films[0]) {
        Evening.watch(a)
        Hands.until("the house has said what can stand beside") { desk.can(film) != null }
        Hands.onMain { desk.add(film) }
        Hands.until("the small one plays") { desk.small?.let(::plays) == true }
    }

    @Test
    fun a_aSmallPictureFromTheButtons() {
        Evening.watch(a)
        button("corner")
        Hands.sees("Movies and episodes")
        Hands.sees(films[0].title)
        Hands.shot("p01-what-can-stand-beside")
        Hands.walk(KEYCODE_DPAD_DOWN, films[0].title)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the small one plays, and the large one goes on") { desk.small?.let(::plays) == true && state.phase == Phase.PLAYING && state.card?.key == a.key }
        Hands.shot("p02-small-picture")
        assertEquals("the line is the channel's", a.key, line())
        assertTrue("the large one is heard", tv.player.glass!!.loud && !desk.small!!.glass.loud)
        Thread.sleep(4500)
        Hands.shot("p03-small-picture-alone")

        // The arrows are the large one's: none of them gets into it by accident.
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.shot("p04-under-the-bar")
        Hands.press(KEYCODE_DPAD_DOWN)
        assertEquals(BarRow.BUTTONS, tv.watch.over.row)
        assertFalse(desk.entered)
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.until("Down once more") { desk.entered }
        Hands.focusOn("Small picture:")
        Hands.shot("p05-the-ring-is-on-it")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.until("an arrow moves it") { tv.settings.now[All.Picture.besideAt] == Corner.BOTTOM_RIGHT }
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("and another") { tv.settings.now[All.Picture.besideAt] == Corner.BOTTOM_LEFT }
        Hands.shot("p06-another-corner")
        Hands.press(KEYCODE_BACK)
        Hands.until("Back lets go of it") { !desk.entered }
        assertEquals("and of nothing else", Page.Watching, tv.pages.top)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.shot("p07-above-the-bar")
        Evening.alone()
        Hands.press(KEYCODE_INFO)
        Hands.shot("p08-above-the-banner")
        Evening.alone()
    }

    @Test
    fun b_theyChangePlaces() {
        small()
        val large = state.session!!.id
        val film = desk.small!!.state.session!!.id
        val at = Hands.onMain { desk.small!!.state.place.at }
        val since = android.os.SystemClock.elapsedRealtime()
        button("corner")
        Hands.until("the button leads to the one that is there") { desk.entered }
        val calls = Hands.onMain { desk.seconds.size }
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the movie is large") { state.session?.id == film && state.phase == Phase.PLAYING }
        Hands.until("and the channel small, live as it was") { desk.small?.let { it.state.session?.id == large && plays(it) } == true }
        Hands.shot("p10-changed-places")
        assertEquals(calls, Hands.onMain { desk.seconds.size })
        assertTrue("where it was: ${state.place.at}, and it was at $at", state.place.at in at - 2..at + 3 + (android.os.SystemClock.elapsedRealtime() - since) / 1000)
        assertEquals("the channel still comes in", a.key, line())
        assertTrue("the large one is heard", tv.player.glass!!.loud && !desk.small!!.glass.loud)
        // The house knows which one the screen is on.
        Hands.eventually("others read what is large") { (runBlocking { Evening.phone.screens() } as Good).value.any { it.playing?.key == films[0].key } }

        button("corner")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Swap with the main picture")
        Hands.shot("p11-its-menu")
        Hands.walk(KEYCODE_DPAD_DOWN, "Audio from this one")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the small one is heard, and only that") { desk.small!!.glass.loud && !tv.player.glass!!.loud }
        Hands.shot("p12-the-small-one-is-heard")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("its menu") { tv.sheets.any }
        Hands.walk(KEYCODE_DPAD_DOWN, "Larger")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("larger") { tv.settings.now[All.Picture.besideLarge] }
        Hands.shot("p13-larger")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("its menu") { tv.sheets.any }
        Hands.walk(KEYCODE_DPAD_DOWN, "Watch only this one")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the channel alone, full") { !desk.several && state.session?.id == large && state.phase == Phase.PLAYING }
        assertTrue("and it is heard", tv.player.glass!!.loud)
        Hands.eventually("the movie is over in the house") { (runBlocking { Evening.phone.screens() } as Good).value.any { it.playing?.key == a.key } }
        Hands.shot("p14-only-this-one")
    }

    @Test
    fun c_severalBesideEachOther() {
        Evening.watch(a)
        button("multiview")
        Hands.sees("Add a picture")
        Hands.shot("p20-one-and-a-place")
        Hands.sees(films[0].title)
        Hands.walk(KEYCODE_DPAD_DOWN, films[0].title)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("two") { desk.all.size == 2 && desk.all.all(::plays) }
        Hands.shot("p21-two")
        ringOn(films[0].title)
        Hands.until("the sound is where the ring is") { desk.seconds[0].glass.loud && !tv.player.glass!!.loud }
        Hands.press(KEYCODE_DPAD_LEFT)
        ringOn(a.title)
        Hands.until("and goes along with it") { !desk.seconds[0].glass.loud && tv.player.glass!!.loud }
        Hands.press(KEYCODE_DPAD_DOWN)
        ringOn("Add a picture")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees(films[1].title)
        Hands.until("what is on already is not offered") { desk.offers!!.rows.first { it.id == "films" }.cards.map { it.key }.let { films[0].key !in it && films[1].key in it } }
        Hands.walk(KEYCODE_DPAD_DOWN, films[1].title)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("three") { desk.all.size == 3 && desk.all.all(::plays) }
        Hands.shot("p22-three")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Full screen")
        Hands.shot("p23-menu-of-one")
        Hands.walk(KEYCODE_DPAD_DOWN, "Larger")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("one large, the others beside it") { desk.large === desk.all[2] }
        Hands.shot("p24-one-large")

        // One of them full, in the frame of the press, and back to all of them.
        val third = desk.all[2].state.session!!.id
        Hands.press(KEYCODE_DPAD_CENTER)
        assertEquals(Page.Watching, tv.pages.top)
        Hands.shot("p25-full-at-once")
        Hands.until("it is what the app is about now") { state.session?.id == third && state.phase == Phase.PLAYING && desk.covers == null }
        Hands.until("what nobody sees stands still") { desk.seconds.size == 2 && desk.seconds.all(::stands) }
        Hands.shot("p26-full")
        Evening.alone()
        Hands.press(KEYCODE_BACK)
        Hands.until("Back leads to the others") { tv.pages.top == Page.Pictures }
        Hands.until("and they go on, each where it stood") { desk.all.all { it.state.phase in setOf(Phase.PLAYING, Phase.ENDED) } && desk.all[2].state.session?.id == third && desk.all[2].main }
        Hands.shot("p27-back-to-all")

        Hands.press(KEYCODE_BACK)
        Hands.until("Back again: that one alone") { tv.pages.top == Page.Watching && !desk.several && state.session?.id == third }
        Hands.sees("Closed the other pictures")
        Hands.shot("p28-one-again")
        Hands.eventually("the house has let them go, and the line with them") { line() == null }
    }

    @Test
    fun d_asLastTime() {
        small()
        Hands.onMain { desk.add(films[1]) }
        Hands.until("a third one opens the page of all") { tv.pages.top == Page.Pictures && desk.all.size == 3 && desk.all.all(::plays) }
        Hands.until("the last set is known") { kept().size == 3 }
        Hands.onMain { desk.closes() }
        Evening.watch(b)
        button("multiview")
        Hands.sees("Same as last time")
        Hands.shot("p30-as-last-time")
        Hands.press(KEYCODE_DPAD_DOWN)
        ringOn("Same as last time")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("all of them", 90_000) { desk.all.size == 3 && desk.all.all(::plays) }
        assertEquals(a.key, state.session?.key)
        Hands.until("the ring and the sound are where they were, on the third") { desk.ring == Ringed.On(2) && desk.seconds[1].glass.loud && !tv.player.glass!!.loud && !desk.seconds[0].glass.loud }
        Hands.shot("p31-they-are-back")
        // Somebody leaves the app: nothing goes on without them, and the line is free.
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        assertEquals(1, desk.all.size)
        Hands.eventually("the line is free") { line() == null }
    }

    @Test
    fun e_fromAMenuAndWhatWouldBeRefused() {
        Evening.watch(a)
        Hands.until("the house has said what can stand beside") { desk.can(films[0]) != null }
        assertNull("another channel needs the line, which this one has", Hands.onMain { desk.can(b) })
        Hands.onMain { tv.open(Page.Title(films[0].key)) }
        Hands.sees(films[0].title)
        Hands.onMain { tallylamp.tv.cards.Acts(tv, Evening.hub).menu(films[0]) }
        Hands.sees("Add to multiview")
        Hands.shot("p40-in-the-menu")
        Hands.walk(KEYCODE_DPAD_DOWN, "Add to multiview")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("small, over what is on") { tv.pages.top == Page.Watching && desk.small?.let(::plays) == true }
        // The other way round: a movie is on, nobody has the line, and a channel can come in beside it.
        Hands.onMain { desk.closes() }
        Hands.onMain { tv.watch(films[0]) }
        Evening.plays("the movie", films[0].key)
        Hands.eventually("nobody has the line") { line() == null }
        Hands.until("a channel may come in") { desk.offers?.free == true && desk.can(b) != null }
        button("corner")
        Hands.sees("Channels")
        Hands.sees("You can add one more live channel.")
        Hands.shot("p41-a-channel-may-come-in")
        Hands.onMain {
            tv.sheets.clear()
            desk.add(b)
        }
        Hands.until("live in the corner of a movie") { desk.small?.let(::plays) == true && state.card?.key == films[0].key }
        Hands.shot("p42-live-in-the-corner")
        assertEquals(b.key, line())
        // Then the large one wants a channel of its own, and the house has one line.
        Hands.onMain { tv.watch(a) }
        Evening.plays("the large one gets it", a.key)
        Thread.sleep(6000)
        Hands.shot("p43-the-small-one-plays-what-is-here")
        assertEquals(a.key, line())
    }

    @Test
    fun f_whatThisBoxCannotKeepUpWithGoes() {
        small()
        val p = desk.small!!
        Hands.onMain { desk.close(p, "This box can't play both without stuttering, so the second picture is gone.") }
        Hands.sees("so the second picture is gone")
        Hands.shot("p50-it-says-so-and-goes")
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(desk.small)
        // On another page nobody sees it: it stands still there, and goes on when somebody is back.
        small()
        Hands.press(KEYCODE_BACK)
        Hands.until("the guide") { tv.pages.top == Page.Guide }
        Hands.until("it stands") { desk.seconds[0].state.paused }
        Hands.shot("p51-the-guide-has-one-picture")
        Hands.press(KEYCODE_BACK)
        Hands.until("it goes on") { tv.pages.top == Page.Watching && desk.small?.state?.phase == Phase.PLAYING }
        Hands.press(KEYCODE_MEDIA_STOP)
        Hands.until("Stop is for the screen") { !desk.several && state.phase == Phase.IDLE }
        Hands.eventually("and gives the line back") { line() == null }
    }

    @Test
    fun g_somethingElseInItsPlaceAndPause() {
        small()
        val large = state.session!!.id
        button("corner")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("its menu") { tv.sheets.any }
        Hands.walk(KEYCODE_DPAD_DOWN, "Show something else")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Replace this picture")
        Hands.sees(films[1].title)
        assertFalse("nothing of the small picture is read through the sheet: ${Hands.words}", "Arrows move it" in Hands.words)
        Hands.shot("p60-something-else")
        Hands.walk(KEYCODE_DPAD_DOWN, films[1].title)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the other movie, in the same place") { desk.all.size == 2 && desk.small?.let { plays(it) && it.state.session?.key == films[1].key } == true }
        assertEquals("the large one has not noticed", large, state.session?.id)
        Hands.onMain { desk.beside() }
        Hands.until("both beside each other") { tv.pages.top == Page.Pictures && desk.all.all(::plays) }
        ringOn(films[1].title)
        Hands.until("and the sound is where the ring is") { desk.seconds[0].glass.loud && !tv.player.glass!!.loud }
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("the one with the ring stands, and the other goes on") { desk.seconds[0].state.paused && !state.paused }
        Hands.shot("p61-one-is-paused")
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("and on") { !desk.seconds[0].state.paused }
    }

    private val names get() = listOf(a.title) + three.map { it.title }
    private val keys get() = listOf(a.key) + three.map { it.key }

    /** What is written down for whoever is here, by its keys. */
    private fun kept() = LastSet.read(desk.sets[tv.known.person].orEmpty()).map { it.target.key }

    /** A channel and movies beside each other, all of them playing, with the channel first. */
    private fun together(with: List<Card> = three) {
        Evening.watch(a)
        Hands.until("the house has said what can stand beside") { desk.can(with[0]) != null }
        Hands.onMain { with.forEach { desk.add(it) } }
        Hands.until("all of them", 120_000) { tv.pages.top == Page.Pictures && desk.all.size == with.size + 1 && desk.all.all { it.state.phase in setOf(Phase.PLAYING, Phase.ENDED) } }
    }

    /** Back with the ring on that one: it alone stays, and all of them are still the last set. */
    private fun leavesWith(at: Int) {
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_LEFT)
        if (at == 1) Hands.press(KEYCODE_DPAD_RIGHT)
        ringOn(names[at])
        val whole = Hands.onMain { desk.all.map { it.state.session!!.key } }
        Hands.press(KEYCODE_BACK)
        // Asked of the app at once: on a busy machine the sentence is gone again before the screen has been read.
        val said = Hands.onMain { tv.notices.now?.say.orEmpty() }
        assertTrue(said, "Choose Multiview to bring them back" in said)
        Hands.until("that one alone", 60_000) { !desk.several && tv.pages.top == Page.Watching && state.session?.key == keys[at] && state.phase in setOf(Phase.PLAYING, Phase.ENDED) }
        assertEquals("all of them are kept", whole, Hands.onMain { kept() })
    }

    /** The button on the page has every name in sight, and pressed it brings all back, each where it stood. */
    private fun bringsBack(shot: String) {
        button("multiview")
        Hands.sees("Same as last time")
        Hands.press(KEYCODE_DPAD_DOWN)
        ringOn("Same as last time")
        val seen = Hands.picture(shot)
        for (n in names) assertTrue("$n is named: ${Hands.focused}", n in Hands.focused)
        assertTrue("and none is cut short: ${Hands.cut}", Hands.cut.none { it in names })
        val last = checkNotNull(Hands.stands(names.last())) { "no line for ${names.last()}" }
        assertTrue("the last one is on the screen: $last", last.height() > 0 && last.bottom < seen.height)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("all four, each where it stood", 120_000) { desk.all.map { it.state.session?.key } == keys && desk.all.all { it.state.phase in setOf(Phase.PLAYING, Phase.ENDED) } }
    }

    @Test
    fun h_backKeepsAllOfThemWhicheverStays() {
        together()
        Hands.until("written down") { kept() == keys }
        leavesWith(0)
        bringsBack("p70-four-names")
        leavesWith(1)
        // The sheet names them all too, with a movie in front.
        button("corner")
        Hands.sees("Same as last time")
        for (n in names) Hands.sees(n)
        Hands.picture("p71-four-names-in-the-sheet")
        assertTrue("none is cut short: ${Hands.cut}", Hands.cut.none { c -> names.any { it in c } })
        Hands.press(KEYCODE_BACK)
        bringsBack("p72-four-names-again")

        // One that somebody closes is not brought back any more.
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT)
        ringOn(names[1])
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("its menu") { tv.sheets.any }
        Hands.walk(KEYCODE_DPAD_DOWN, "Close this one")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("three, and three are kept") { desk.all.size == 3 && kept() == keys - keys[1] }
    }

    @Test
    fun i_allNamesAtLargeText() {
        Hands.onMain { tv.settings.choose(All.Look.text, Size.LARGE) }
        together()
        leavesWith(0)
        button("corner")
        Hands.sees("Same as last time")
        for (n in names) Hands.sees(n)
        Hands.picture("p73-large-four-names-in-the-sheet")
        assertTrue("none is cut short: ${Hands.cut}", Hands.cut.none { c -> names.any { it in c } })
        Hands.press(KEYCODE_BACK)
        bringsBack("p74-large-four-names")
    }

    @Test
    fun j_theSetIsTheirsAndLookedAtBeforeItIsNamed() {
        val two = three.take(2)
        together(two)
        Hands.until("written down") { kept().size == 3 }
        leavesWith(0)
        val people = (runBlocking { Evening.phone.boot() } as Good).value.profiles
        val sam = people.first { it.name == "Sam" }
        try {
            // Somebody else sits down: none of it is theirs.
            Evening.becomes(people.first { it.name == "Ada" }.id, "1357")
            Evening.watch(b)
            button("multiview")
            Hands.until("there is something to choose from") { desk.lastTime.isNotEmpty() || tv.sheets.any && desk.offers != null }
            Hands.sees(two[0].title)
            assertFalse("what somebody else had side by side: ${Hands.words}", "Same as last time" in Hands.words)
            assertEquals(emptyList<String>(), Hands.onMain { kept() })
            Hands.picture("p80-nothing-of-somebody-else")
            Evening.shut()

            // Theirs again, and by now one of the channels is locked.
            Evening.becomes(sam.id)
            Evening.watch(b)
            runBlocking { assertTrue(Evening.phone.changeChannel(a.key, ChannelChange(locked = true)) is Good) }
            Hands.until("this TV knows of the lock") { Evening.hub.lineup.value?.get(a.key)?.lock == LockShut }
            button("multiview")
            Hands.sees("Same as last time")
            Hands.picture("p81-without-the-locked-one")
            assertFalse("a locked one is not named: ${Hands.words}", a.title in Hands.words)
            assertEquals(two.map { it.key }, Hands.onMain { desk.lastTime.map { it.target.key } })
        } finally {
            // Taking a lock off asks for a PIN, and what is left locked here would stop the tests that come after.
            runBlocking {
                Evening.phone.unlock("1357", "settings")
                assertTrue(Evening.phone.changeChannel(a.key, ChannelChange(locked = false)) is Good)
                Evening.phone.lockAgain()
            }
            Evening.becomes(sam.id)
            Hands.until("this TV knows it is open again") { Evening.hub.lineup.value?.get(a.key)?.lock.orEmpty().isEmpty() }
        }
    }

    @Test
    fun k_ofWhatIsWatchedPrivatelyNothingIsKeptOrPromised() {
        Hands.onMain { Evening.hub.tuner.stop() } // what comes on from here on is private
        assertTrue(runBlocking(Dispatchers.Main) { Evening.hub.privately(true, quietly = true) })
        try {
            together(three.take(2))
            Hands.press(KEYCODE_BACK)
            val said = Hands.onMain { tv.notices.now?.say.orEmpty() }
            assertTrue(said, "Closed the other pictures" in said && "bring them back" !in said)
            assertEquals(emptyList<String>(), Hands.onMain { kept() })
        } finally {
            Hands.onMain { Evening.hub.tuner.stop() }
            runBlocking(Dispatchers.Main) { Evening.hub.privately(false, quietly = true) }
        }
    }

    @Test
    fun l_nothingThatIsSaidLiesOnTheNames() {
        together()
        Hands.until("written down") { kept() == keys }
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_LEFT)
        ringOn(names[0])
        // Back, and at once Multiview again, as a quick thumb does: what sends somebody there has nothing left to say.
        val still = Hands.onMain {
            desk.takes(KeyOutcome.Run(Action.BACK, Key.BACK, Press.SHORT))
            desk.beside()
            tv.notices.now?.say.orEmpty()
        }
        assertFalse(still, "bring them back" in still)
        Hands.sees("Same as last time")
        for ((size, big) in listOf(Size.NORMAL to "", Size.LARGE to "-large")) {
            Hands.onMain { tv.settings.choose(All.Look.text, size) }
            val said = "That picture is still loading"
            Hands.onMain { tv.notices.say(said) }
            Hands.sees(said)
            Hands.picture("p75-a-sentence-on-the-page$big")
            val at = checkNotNull(Hands.stands(said))
            val button = checkNotNull(Hands.heard("Same as last time"))
            assertTrue("the sentence at $at stands above the buttons, this one at $button", at.bottom < button.top)
        }
    }

    @Test
    fun m_theOneThatWasHeardAndTheLargeOneComeBackSo() {
        Hands.onMain { tv.settings.choose(All.Picture.besideSound, SoundGoes.STAYS) }
        together()
        Hands.until("written down") { kept() == keys }
        ringOn(names[3])
        Hands.press(KEYCODE_DPAD_LEFT)
        ringOn(names[2])
        chooses("Audio from this one")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT)
        ringOn(names[1])
        chooses("Larger")
        Hands.until("the second is large") { desk.large === desk.all[1] }
        Hands.press(KEYCODE_BACK)
        Hands.until("that one alone", 60_000) { !desk.several && tv.pages.top == Page.Watching && state.session?.key == keys[1] }
        bringsBack("p76-as-they-were")
        Hands.until("the third is heard, and only that") { !tv.player.glass!!.loud && desk.seconds.map { it.glass.loud } == listOf(false, true, false) }
        assertEquals("the ring begins on it", Ringed.On(2), Hands.onMain { desk.ring })
        assertTrue("and the second is large again", Hands.onMain { desk.large === desk.all[1] })
        Hands.picture("p77-the-third-heard-the-second-large")
    }

    /** Takes that line of the menu of the one with the ring. */
    private fun chooses(line: String) {
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("its menu") { tv.sheets.any }
        Hands.walk(KEYCODE_DPAD_DOWN, line)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the menu is closed") { !tv.sheets.any }
    }

    @Test
    fun n_whenTheSetIsWithdrawnTheRingIsNotLeftOnNothing() {
        small()
        Hands.until("written down") { kept().size == 2 }
        Hands.onMain { desk.closes() }
        Evening.watch(b)
        button("multiview")
        Hands.sees("Same as last time")
        Hands.press(KEYCODE_DPAD_DOWN)
        ringOn("Same as last time")
        // Another screen changes a name: the house is asked anew, and the button stays where it is meanwhile.
        val offered = ArrayList<Boolean>()
        val watches = Hands.onMain { tv.scope.launch { snapshotFlow { desk.offersLast }.collect { offered += it } } }
        try {
            runBlocking { assertTrue(Evening.phone.changeChannel(a.key, ChannelChange(name = "Harbor at Night")) is Good) }
            Hands.until("it is named anew") { desk.lastTime.firstOrNull()?.title == "Harbor at Night" }
            assertEquals("the button did not go and come", listOf(true), Hands.onMain { offered.toList() })
            // Then it is locked there, and with one picture left there is no set.
            runBlocking { assertTrue(Evening.phone.changeChannel(a.key, ChannelChange(locked = true)) is Good) }
            Hands.until("the button has gone") { !desk.offersLast }
            ringOn("Add a picture")
            Hands.picture("p82-the-ring-after-the-button-went")
        } finally {
            Hands.onMain { watches.cancel() }
            runBlocking {
                Evening.phone.unlock("1357", "settings")
                assertTrue(Evening.phone.changeChannel(a.key, ChannelChange(locked = false)) is Good)
                Evening.phone.restoreChannel(a.key)
                Evening.phone.lockAgain()
            }
            Hands.until("this TV knows it is as it was") { Evening.hub.lineup.value?.get(a.key)?.let { it.lock.isEmpty() && it.title == a.title } == true }
        }
    }

    @Test
    fun o_lookingAlongDropsNothingFromTheSet() {
        together()
        Hands.until("written down") { kept() == keys }
        // The app closes one by itself, and then somebody looks along the others: the sound goes with the ring, and the set is what it was.
        Hands.onMain { desk.close(desk.all[3], "This device can't play a second picture like this one.") }
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_LEFT)
        ringOn(names[0])
        Hands.until("the sound is there") { tv.player.glass!!.loud }
        Thread.sleep(500)
        assertEquals("the one that the app closed is still in it", keys, Hands.onMain { kept() })
    }

    companion object {
        /** Two movies that are all here. The provider's are small, and come in within seconds. */
        val films: List<Card> by lazy { here(2) }

        /** And one more, for four pictures. */
        val three: List<Card> by lazy { here(3) }

        private fun here(many: Int): List<Card> =
            runBlocking {
                val all = (Evening.phone.browse("films", mapOf("sort" to "title")) as Good).value.cards.filter { "4K" !in it.badges }.take(8)
                val here = ArrayList<Card>()
                for (f in all) {
                    for (i in 0 until 150) {
                        val s = (Evening.phone.bringIn(f.key) as? Good)?.value ?: break
                        if (s.complete) {
                            here += f.copy(play = Target(f.key))
                            break
                        }
                        delay(400)
                    }
                    if (here.size == many) break
                }
                check(here.size == many) { "$many movies in the house, and there are ${here.map { it.title }}" }
                here
            }
    }
}
