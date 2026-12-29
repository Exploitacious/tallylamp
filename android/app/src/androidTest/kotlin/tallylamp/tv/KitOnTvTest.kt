package tallylamp.tv

import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.core.settings.Theme
import tallylamp.core.tune.Tuning
import tallylamp.core.wire.Card
import tallylamp.tv.gallery.GalleryActivity
import tallylamp.tv.gallery.galleryPages
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.PinPad
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.Shape
import tallylamp.tv.kit.SheetHost
import tallylamp.tv.kit.Sheets
import tallylamp.tv.kit.Shelf
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.TuningCard
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.WithLook

/** What every page relies on, with the keys of a remote: focus is always somewhere, comes back to where it was, and a hold is not a press. */
class KitOnTvTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val runner = InstrumentationRegistry.getInstrumentation()
    private val window = runner.startActivitySync(Intent(runner.targetContext, GalleryActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)) as GalleryActivity

    @After
    fun close() = Hands.onMain { window.finish() }

    private fun show(content: @Composable () -> Unit) = Hands.onMain { window.setContent { WithLook(Settings()) { content() } } }
    private fun focused(name: String) = Hands.focusOn(name)
    private fun press(vararg codes: Int) = Hands.press(*codes)

    private fun cards(vararg names: String) = names.map { Card("c:$it", "channel", it) }

    /** What the server says while a channel is on its way stands whole on the card, also the longest of it (internal/play/words.go) with large words. */
    @Test
    fun theTuningCardSaysItsLineWhole() {
        val say = "Your server has only just started, so this may take longer"
        Hands.onMain { window.setContent { WithLook(Settings().with(All.Look.text, Size.LARGE)) { TuningCard("Harbor News", Tuning("opening", say), { 0L }, sub = "Evening Watch") } } }
        Hands.sees(say)
        Thread.sleep(500)
        Hands.shot("kit-tuning-card")
        assertEquals("no words are cut", emptySet<String>(), Hands.cut)
    }

    /** A name beside what is chosen breaks between its words: where its longest word does not fit there, the value goes under the name. */
    @Test
    fun aNameBesideItsValueIsNotBrokenInsideAWord() {
        Hands.onMain { window.setContent { WithLook(Settings().with(All.Look.text, Size.LARGE)) { Box(Modifier.width(220.dp)) { ListRow("Subscription expires", {}, end = "Mar 28, 2027") } } } }
        Hands.sees("Mar 28, 2027")
        Thread.sleep(500)
        Hands.shot("kit-long-word-beside-a-value")
        assertEquals("no word is broken", emptySet<String>(), Hands.broken)
    }

    @Test
    fun theGalleryInBothThemes() {
        for ((theme, pages) in listOf(Theme.EVENING to galleryPages.indices, Theme.BLACK to listOf(0, 1, 2, 5))) {
            for (page in pages) {
                Hands.onMain {
                    window.settings = Settings().with(All.Look.theme, theme)
                    window.page = page
                }
                if (page != 7) Hands.focusOn(BEGINS[page]) // the tuning card has nothing to press
                Thread.sleep(if (page == 7) 2500 else 700) // what is drawn step by step is there
                Hands.shot("kit-${theme.id}-%02d-${galleryPages[page].lowercase().replace(' ', '-')}".format(page))
            }
        }
    }

    @Test
    fun aRowRemembersWhereSomebodyWas() {
        show {
            FocusArea(Modifier.fillMaxSize()) {
                Column {
                    Shelf("one", "One", cards("A", "B", "C", "D"), {}, shape = Shape.CHANNEL, begins = true)
                    Shelf("two", "Two", cards("E", "F", "G"), {}, shape = Shape.CHANNEL)
                }
            }
        }
        focused("A")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        focused("C")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)
        focused("C")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        focused("D")
    }

    @Test
    fun aPageThatIsOpenedAgainIsAsItWasLeft() {
        var page by mutableStateOf("list")
        val many = cards(*Array(40) { "Channel $it" })
        show {
            val kept = rememberSaveableStateHolder()
            kept.SaveableStateProvider(page) {
                FocusArea(Modifier.fillMaxSize()) {
                    if (page == "list") Shelf("many", "Many", many, { page = it.title }, shape = Shape.CHANNEL, begins = true) else Button("Play $page", {}, Modifier.focusName("play", begins = true))
                }
            }
        }
        focused("Channel 0")
        repeat(17) { press(KEYCODE_DPAD_RIGHT) }
        focused("Channel 17")
        press(KEYCODE_DPAD_CENTER)
        focused("Play Channel 17")
        Hands.onMain { page = "list" }
        focused("Channel 17")
    }

    @Test
    fun whenWhatHasFocusGoesAwayTheNearestTakesIt() {
        var all by mutableStateOf(cards("A", "B", "C", "D"))
        show { FocusArea(Modifier.fillMaxSize()) { Shelf("one", "One", all, {}, shape = Shape.CHANNEL, begins = true) } }
        focused("A")
        press(KEYCODE_DPAD_RIGHT)
        focused("B")
        Hands.onMain { all = all.filter { it.title != "B" } }
        focused("C")
        press(KEYCODE_DPAD_RIGHT)
        Hands.onMain { all = all.filter { it.title != "D" } }
        focused("C")
    }

    @Test
    fun aHeldKeyOpensTheMenuAndDoesNotPressWhatIsInIt() {
        val sheets = Sheets()
        val done = mutableListOf<String>()
        show {
            FocusArea(Modifier.fillMaxSize(), active = !sheets.any) {
                Shelf("one", "One", cards("A", "B"), { done += "press ${it.title}" }, shape = Shape.CHANNEL, begins = true, onHold = { card ->
                    done += "hold ${card.title}"
                    sheets.show("menu") { SideSheet(card.title) { ListRow("Record", { done += "record" }, Modifier.focusName("record", begins = true)); ListRow("Start over", {}, Modifier.focusName("over")) } }
                })
            }
            SheetHost(sheets)
            BackHandler(sheets.any) { sheets.close() }
        }
        focused("A")
        press(KEYCODE_DPAD_RIGHT)
        focused("B")
        Hands.hold(KEYCODE_DPAD_CENTER, ms = 430) // the rest of a longer one is the app's to swallow (KeyDesk), which this window does not have
        focused("Record")
        press(KEYCODE_DPAD_LEFT, KEYCODE_DPAD_UP)
        focused("Record") // focus stays in what lies on top
        press(KEYCODE_DPAD_DOWN)
        focused("Start over")
        press(KEYCODE_BACK)
        focused("B")
        assertTrue("$done", "hold B" in done && "press B" !in done)
    }

    @Test
    fun theFirstAnswerHasFocusAndAPressTakesIt() {
        var said = ""
        show { FocusArea(Modifier.fillMaxSize(), closed = true) { QuestionSheet("Mila is watching", answers = listOf(Answer("Watch along", "with her") { said = "along" }, Answer("Switch", "Stops the kitchen") { said = "switch" }, Answer("Not now") {})) } }
        focused("Watch along")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        assertEquals("switch", said)
    }

    @Test
    fun theNextQuestionHasFocusTooAlthoughTheLastOneHadIt() {
        var more by mutableStateOf(false)
        show {
            FocusArea(Modifier.fillMaxSize(), active = false) { Button("Under it", {}, Modifier.focusName("under", begins = true)) }
            FocusArea(Modifier.fillMaxSize(), closed = true) {
                if (!more) QuestionSheet("Two", answers = listOf(Answer("Update") { more = true }, Answer("Later") {}))
                else QuestionSheet("Three", answers = listOf(Answer("Open that list") {}, Answer("I did") {}, Answer("Later") {}))
            }
        }
        focused("Update")
        press(KEYCODE_DPAD_CENTER)
        focused("Open that list")
        press(KEYCODE_DPAD_DOWN)
        focused("I did")
    }

    @Test
    fun aPinIsTypedWithArrowsAndWithDigits() {
        val pins = mutableListOf<String>()
        show { FocusArea(Modifier.fillMaxSize()) { Box { PinPad("PIN of Sam", { pins += it }) } } }
        focused("1")
        press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER) // 1 2 5
        press(android.view.KeyEvent.KEYCODE_7) // a remote with digits
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT)
        focused("Done")
        press(KEYCODE_DPAD_CENTER)
        assertEquals(listOf("1257"), pins)
    }

    private companion object {
        /** What has focus as each page of the gallery opens. */
        val BEGINS = listOf("Type and color", "Resume", "Harbor News", "TV", "Record", "Watch along", "1", "", "Guide", "Something else")
    }
}
