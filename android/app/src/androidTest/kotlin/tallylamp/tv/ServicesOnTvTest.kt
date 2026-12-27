package tallylamp.tv

import tallylamp.tv.services.CONNECT_TRAKT
import tallylamp.tv.services.DOWNLOAD_MISSING
import tallylamp.tv.services.OS_NEEDS_KEY
import tallylamp.tv.services.REMOVE_OS
import tallylamp.tv.services.SHARE_PLAYBACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.Group
import tallylamp.core.wire.SubtitleServiceEdit

/** Settings, House: the subscription, Trakt and OpenSubtitles, against the stand-ins of cmd/fakepanel; and About with its licenses. Run it with -x 9: then the subscription ends in nine days. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class ServicesOnTvTest {
    private val h = HouseHands.it
    private val tv get() = h.tv

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begin() {
        h.begin()
        Hands.onMain { tv.sheets.clear(); h.hub.tuner.stop(); tv.only(Page.Home) }
        Thread.sleep(400)
    }

    private fun open(group: Group) {
        Hands.onMain { tv.open(Page.Settings(group.name)) }
        Hands.sees("Settings")
        Thread.sleep(700)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Thread.sleep(500)
    }

    /** What only a grown-up on a phone does: a change of the house with nothing in the app for it. */
    private fun raw(method: String, path: String, json: String) {
        val at = h.phone.address
        val origin = "${at.scheme}://${at.host}:${at.port}"
        val r = Request.Builder().url(at.resolve(path)!!).header("Origin", origin).method(method, json.toRequestBody("application/json".toMediaType())).build()
        h.phone.http.newCall(r).execute().use { check(it.isSuccessful) { "$method $path: ${it.code} ${it.body.string()}" } }
    }

    @Test
    fun a_theSubscriptionAndTheServices() {
        open(Group.HOUSE)
        Hands.sees("Subscription expires")
        Hands.sees("In 9 days")
        h.goTo("Subscription expires")
        h.shot("s01-the-subscription")
        h.goTo("Connections 2")
        h.shot("s02-connections")

        h.goTo("Trakt")
        Hands.sees("Not set up")
        h.ok()
        Hands.sees("Trakt isn't set up yet")
        h.shot("s03-no-trakt-yet")
        h.ok()
        raw("PUT", "/api/services/trakt", """{"clientId":"stand-in-app"}""")
        Hands.sees("Not connected")
        h.ok()
        Hands.focusOn(CONNECT_TRAKT)
        h.shot("s04-connect")
        h.ok()
        Hands.sees("Enter this code at")
        h.shot("s05-the-code")
        val code = checkNotNull(Hands.find(Regex("CODE\\d+"))) { Hands.words }
        OkHttpClient().newCall(Request.Builder().url(h.phone.address.newBuilder().port(h.phone.address.port + 1).build().resolve("/_fake/trakt/_approve?code=$code")!!).build()).execute().use { assertTrue(it.isSuccessful) }
        Hands.sees("Connected as stand-in-viewer")
        h.goTo(SHARE_PLAYBACK)
        val was = (runBlocking { h.phone.trakt() } as Good).value.playing
        h.ok()
        Hands.eventually("kept for the person") { (runBlocking { h.phone.trakt() } as Good).value.playing != was }
        h.shot("s06-connected")
        h.goTo("Sync now")
        h.ok()
        Hands.sees("Syncing with Trakt")
        h.goTo("Disconnect")
        h.ok()
        Hands.focusOn("Cancel")
        h.shot("s07-disconnect")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.eventually("disconnected") { !(runBlocking { h.phone.trakt() } as Good).value.connected }
        Hands.sees("Uses a code on your phone")
        h.back()

        h.goTo("OpenSubtitles")
        runBlocking { h.phone.saveSubtitleService(SubtitleServiceEdit(key = "stand-in-key", username = "stand-in-user", password = "stand-in-password")) }
        h.ok()
        Hands.sees("Signed in as stand-in-user")
        Hands.focusOn(DOWNLOAD_MISSING)
        h.ok()
        Hands.eventually("it looks by itself") { (runBlocking { h.phone.services() } as Good).value.subtitles.auto }
        h.shot("s08-opensubtitles")
        h.goTo(REMOVE_OS)
        h.ok()
        Hands.focusOn("Cancel")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.eventually("the key is gone") { !(runBlocking { h.phone.services() } as Good).value.subtitles.hasKey }
        Hands.sees(OS_NEEDS_KEY)
        h.back()
        h.shot("s09-as-before")
    }

    @Test
    fun b_licensesInFull() {
        open(Group.ABOUT)
        h.goTo("Licenses")
        h.shot("s10-about")
        h.ok()
        Hands.focusOn("Tallylamp MIT License")
        h.shot("s11-licenses")
        h.goTo("Archivo, the typeface")
        h.ok()
        Hands.sees("SIL OPEN FONT LICENSE")
        h.shot("s12-one-in-full")
        repeat(12) { Hands.press(KEYCODE_DPAD_DOWN) }
        Hands.sees("OTHER DEALINGS IN THE FONT SOFTWARE")
        h.back()
        h.goTo("Third-party notices")
        h.ok()
        Hands.sees("Server third-party notices")
        val at = System.currentTimeMillis()
        Hands.hold(KEYCODE_DPAD_DOWN, ms = 3000)
        h.shot("s13-the-house")
        assertTrue("it keeps up with a held key", System.currentTimeMillis() - at < 9000)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Third-party notices")
    }

    /** Out of the house and in again, with a code that somebody approves on a phone. */
    @Test
    fun c_signsOutAndIsLetInAgain() {
        open(Group.THIS_TV)
        h.goTo(tallylamp.tv.settings.SIGN_OUT_TV)
        h.ok()
        Hands.focusOn("Cancel")
        h.shot("s14-sign-out")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.sees("Pair this TV", 40_000)
        h.shot("s15-out")
        val code = checkNotNull(Hands.find(Regex("\\b[A-Z0-9]{3} [A-Z0-9]{3}\\b"))) { "no code in ${Hands.words}" }
        assertTrue(runBlocking { h.phone.approve(code.replace(" ", "")) } is Good)
        Hands.sees("Who's watching?")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("in again") { h.hub.boot.value?.profile != null && !tv.pages.top.gate }
        assertTrue("and it stays in", tv.files.signedIn)
    }
}
