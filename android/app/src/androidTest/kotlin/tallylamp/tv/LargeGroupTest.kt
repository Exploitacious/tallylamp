package tallylamp.tv

import android.view.KeyEvent.KEYCODE_DPAD_UP
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Card
import tallylamp.core.wire.GuideChannel

/**
 * The arrows in a group of thousands, which the house does not give as a whole. Needs a provider with such a list: app/evening.sh -c full tallylamp.tv.LargeGroupTest.
 */
class LargeGroupTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val h = HouseHands.it
    private val tv get() = h.tv
    private fun card(c: GuideChannel) = Card(c.key, "channel", c.name, number = c.number)
    private fun rows(offset: Int): List<GuideChannel> = (runBlocking { h.phone.guide("all", offset, 100) } as Good).value.channels

    private fun begin() {
        h.begin()
        Hands.onMain {
            tv.settings.change { Settings() }
            tv.only(Page.Watching)
        }
        val all = (runBlocking { h.phone.scopes() } as Good).value.first { it.id == "all" }
        assertTrue("a list the house gives as a whole says nothing here: ${all.count}", all.count > 1000)
    }

    @Test fun theArrowsGoThroughTheGroupThatWasPicked() {
        begin()
        val rows = rows(400)
        // As the guide does when a channel is picked in a group (GuideDeeds.watch).
        Hands.onMain { h.hub.zapThrough("all"); tv.watch(card(rows[10])) }
        Hands.until("the part of it around that channel is here") { h.hub.lineup.value.let { it?.scope == "all" && rows[10].key in it } }
        for (n in 1..5) Hands.press(KEYCODE_DPAD_UP) // faster than any channel comes
        Hands.until("five further, to ${rows[15].key}") { h.state.passing == null && h.state.card?.key == rows[15].key }
        // A key that is held runs out of what is here, and more comes under it.
        Hands.hold(KEYCODE_DPAD_UP, 12_000)
        Thread.sleep(1500)
        val at = Hands.onMain { h.state.card!!.key }
        val far = (400 until 1200 step 100).flatMap { rows(it) }.indexOfFirst { it.key == at }
        assertTrue("$far further by a held key", far > 160)
        assertEquals("all", h.hub.lineup.value?.scope)
    }

    /** From the first channel down is the last one. */
    @Test fun itGoesRound() {
        begin()
        val first = rows(0).first()
        val total = (runBlocking { h.phone.guide("all", 0, 1) } as Good).value.total
        Hands.onMain { h.hub.zapThrough("all"); tv.watch(card(first)) }
        Hands.until("here") { h.hub.lineup.value.let { it?.scope == "all" && first.key in it } }
        assertEquals(rows(total - 1).last().key, Hands.onMain { h.hub.lineup.value!!.beside(first.key, -1)!!.key })
    }
}
