package tallylamp.tv

import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import android.util.Base64
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.watch.languageOf
import tallylamp.core.wire.Card
import tallylamp.core.wire.SubtitleServiceEdit
import tallylamp.core.wire.SubtitleUpload
import tallylamp.core.wire.Target
import tallylamp.player.Track

/**
 * Words over the picture: captions, subtitles as pictures and teletext of a channel, as cmd/fakepanel sends them, and what somebody gets for a film from a phone or the internet. What stands on the
 * screen is read where it is drawn, and the clock in the picture says whether it fits.
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class WordsOnTvTest {
    private val tv = Evening.tv
    private val said get() = tv.player.glass!!.frame.saying.joinToString(" ")

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() {
        Evening.begins()
        Evening.phoneStops()
    }

    private fun <T> phone(ask: suspend () -> Answer<T>): T = runBlocking { when (val a = ask()) { is Good -> a.value; is Failed -> error("${a.code}: ${a.say}") } }
    private fun channel(name: String): Card = phone { Evening.phone.search(name) }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && name in it.title.uppercase() } }
    private fun walkTo(what: String, code: Int = KEYCODE_DPAD_DOWN) {
        repeat(40) { if (what in Hands.focused) return else Hands.press(code) }
        throw AssertionError("no way to \"$what\", only to \"${Hands.focused}\"")
    }

    /** Held OK for the buttons, and the one for subtitles. */
    private fun opens() {
        Evening.alone()
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Subtitles")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Subtitle appearance")
    }

    /** The line of the moment, out of those that cmd/fakepanel has in a language (media.SaidAt), ends with the time that the picture shows. */
    private val clock = Regex("(\\d\\d):(\\d\\d):(\\d\\d)")
    private fun standsNow(what: String, words: String) {
        Hands.until("$what: \"$words\"", 30_000) { words in said }
        // The hour is that of the provider's town, and the box may stand in another one.
        val at = clock.find(said)!!.groupValues.drop(2).map { it.toInt() }.let { (m, s) -> m * 60 + s }
        val shown = Hands.onMain { tv.player.state.value.at } % 3600
        // Our own reel is dated by when it came in, which is some seconds after the picture was made; what counts is that both belong to the same few seconds.
        assertTrue("$at stands at ${shown.toInt()}", kotlin.math.abs(shown - at).let { minOf(it, 3600 - it) } < 20)
    }

    @Test
    fun a_captionsOfAChannel() {
        val c = channel("BEACON ONE")
        Evening.watch(c)
        Evening.alone()
        opens()
        Hands.until("both kinds have spoken") { tallylamp.tv.watch.wordsOf(tv.player.state.value).run { size >= 2 && none { it.silent } } }
        Hands.shot("w01-captions-there-are")
        Hands.focusOn("Off")
        walkTo("English")
        Hands.press(KEYCODE_DPAD_CENTER)
        standsNow("captions", "It is ")
        Hands.shot("w02-captions")
        walkTo("Spanish")
        Hands.press(KEYCODE_DPAD_CENTER)
        standsNow("captions in the other language", "Son las ")
        walkTo("Subtitle size")
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Evening.shut()
        Evening.alone()
        Hands.until("a line stands") { "Son las " in said }
        Hands.shot("w03-larger-captions")
        Hands.onMain { Evening.hub.prefer { it.copy(subtitleSize = 100) } }

        // Whoever wants them always has them on the next channel too, where no table says that there are any and the picture is woven of fields.
        opens()
        walkTo("Off", KEYCODE_DPAD_UP)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("off") { said.isEmpty() }
        walkTo(tallylamp.core.settings.All.Picture.captions.label)
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.shut()
        assertEquals("a word about this channel holds for it", "", said)
        Evening.watch(channel("LANTERN SQUARE"))
        standsNow("captions nobody has named, in 1080i", "It is ")
        Evening.alone()
        Hands.shot("w04-captions-in-1080i")
    }

    @Test
    fun b_picturesAndTeletext() {
        Evening.watch(channel("NORTH PIER"))
        Evening.alone()
        opens()
        Hands.until("subtitles as pictures, and two pages of teletext") { tallylamp.tv.watch.wordsOf(tv.player.state.value).run { count { it.codec == "teletext" } == 2 && any { it.kind == Track.Kind.SUBTITLE_PICTURES } } }
        Hands.shot("w05-pictures-and-teletext-there-are")
        val words = tallylamp.tv.watch.wordsOf(tv.player.state.value)
        fun choose(t: Track) {
            Hands.walk(KEYCODE_DPAD_UP, "Off") // from there on, and not further: a long sheet goes round
            repeat(words.indexOf(t) + 1) { Hands.press(KEYCODE_DPAD_DOWN) }
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.until("it is chosen") { tv.player.state.value.tracks.first { it.id == t.id }.chosen }
        }
        choose(words.first { it.codec == "teletext" && languageOf(it.lang) == "German" })
        standsNow("page 150", "Es ist ")
        Hands.shot("w06-teletext")
        choose(words.first { it.codec == "teletext" && languageOf(it.lang) == "English" })
        standsNow("page 888", "It is ")
        choose(words.first { it.kind == Track.Kind.SUBTITLE_PICTURES })
        Hands.until("no words any more, a picture of them is drawn") { said.isEmpty() }
        Evening.shut()
        Evening.alone()
        Thread.sleep(4500)
        Hands.shot("w07-pictures")
        assertEquals(Phase.PLAYING, Evening.state.phase)
    }

    private fun film(): Card = phone { Evening.phone.browse("films", mapOf("sort" to "title")) }.cards.first { "4K" !in it.badges }

    @Test
    fun c_subtitlesFromTheInternetAndFromAPhone() {
        val film = film()
        phone { Evening.phone.subtitles(film.key) }.items.forEach { phone { Evening.phone.removeSubtitles(it.id) } }
        Hands.onMain { tv.watch(Target(film.key, at = 0.0)) }
        Evening.plays("a film", film.key)
        Evening.alone()
        opens()
        walkTo("Search online")
        Hands.sees("OpenSubtitles is not set up yet")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("OpenSubtitles needs an API key")
        Hands.shot("w08-no-key-yet")
        Hands.press(KEYCODE_DPAD_CENTER)
        phone { Evening.phone.saveSubtitleService(SubtitleServiceEdit(key = "stand-in-key", username = "stand-in-user", password = "stand-in-password")) }
        Evening.shut()

        opens()
        Hands.onMain { Evening.hub.did("title:${film.key}") } // the house has a service now, which the app hears of the next time a film begins
        Hands.until("it can search") { tv.words.kept?.find == true }
        walkTo("Search online")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("downloads left today")
        Hands.focusOn("Stand In 1080p WEB")
        Hands.shot("w09-found")
        val starts = tv.player.state.value.picture.starts
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("on, with one press") { "A line from the stand-in." in said || "And the rest of it." in said }
        assertTrue("the check on its line says it, and no sentence", "subtitles are on" !in Hands.words)
        assertEquals("and the film did not notice", starts, tv.player.state.value.picture.starts)
        assertEquals(Phase.PLAYING, Evening.state.phase)
        Hands.shot("w10-got-it")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.until("another one, when the first is not right") { "[door creaks]" in said || "[rain]" in said }
        walkTo("Language", KEYCODE_DPAD_UP)
        Hands.press(KEYCODE_DPAD_CENTER)
        walkTo("German")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Stand In German")
        Hands.press(KEYCODE_BACK)
        Hands.sees("From a file")
        Hands.shot("w11-the-list-with-them")

        walkTo("From a file")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("?subtitles=1")
        Hands.shot("w12-from-a-phone")
        val srt = (0 until 20).joinToString("") { "${it + 1}\n00:00:${"%02d".format(it * 3)},000 --> 00:00:${"%02d".format(it * 3 + 2)},900\nZeile vom Telefon $it\n\n" }
        phone { Evening.phone.addSubtitles(film.key, SubtitleUpload("Der Film.de.srt", "", Base64.encodeToString(srt.toByteArray(), Base64.NO_WRAP))) }
        Hands.until("what the phone sent is on, without a key") { "Zeile vom Telefon" in said || tv.player.state.value.at > 58 }
        Hands.until("and the code is gone") { "Send a file from a phone" !in Hands.words }
        Hands.focusOn("From a file")
        Hands.shot("w13-sent-from-the-phone")

        // Moved by a second: the film shows them at another time.
        walkTo("Subtitle delay")
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Hands.until("kept for this film") { tv.settings.now[All.Picture.wordsDelay, film.key] == 1000 }
        Hands.shot("w14-a-second-later")

        val one = tv.words.kept!!.items.first { it.name == "Der Film.de" || it.lang == "de" }
        walkTo("Der Film", KEYCODE_DPAD_UP)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Remove")
        Hands.shot("w15-one-of-ours")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("it leaves the film at once") { one.id in tv.words.gone }
        Hands.focusOn("Removed. Press OK to undo.") // without a picture of it: there are six seconds, and a busy machine needs some of them to draw
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("back again") { one.id !in tv.words.gone && tv.player.state.value.tracks.any { it.id == "beside:house/${one.id}" } }
        Thread.sleep(6500)
        assertTrue("and it stays", phone { Evening.phone.subtitles(film.key) }.items.any { it.id == one.id })
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Remove")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("nothing stands") { "Zeile" !in said }
        Hands.shot("w16-removed")
        Hands.eventually("really gone after a while", 15_000) { phone { Evening.phone.subtitles(film.key) }.items.none { it.id == one.id } }
        assertTrue("the ring is on something: ${Hands.focused}", Hands.focused.isNotBlank())
        assertEquals(Phase.PLAYING, Evening.state.phase)
        Evening.shut()
    }

    /** Where the box has an app that chooses files it is asked. That app is in front meanwhile, and the film is there again at its place after it, with the words on. */
    @Test
    fun d_aFileOnTheBox() {
        val film = film()
        phone { Evening.phone.subtitles(film.key) }.items.forEach { phone { Evening.phone.removeSubtitles(it.id) } }
        Hands.onMain { tv.watch(Target(film.key, at = 0.0)) }
        Evening.plays("a film", film.key)
        Hands.until("some of it") { Evening.state.place.at > 6 }
        opens()
        walkTo("From a file")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("On this TV")
        Hands.shot("w17-on-this-box")
        val at = Evening.state.place.at
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.until("the film is back, and its words are on", 60_000) { "A line from the box" in said }
        assertEquals(film.key, Evening.state.session?.key)
        assertTrue("${Evening.state.place.at} after $at", Evening.state.place.at >= at - 3)
        Hands.shot("w18-from-the-box")
        assertEquals("The Film.en", phone { Evening.phone.subtitles(film.key) }.items.single().name)
        phone { Evening.phone.subtitles(film.key) }.items.forEach { phone { Evening.phone.removeSubtitles(it.id) } }
    }
}
