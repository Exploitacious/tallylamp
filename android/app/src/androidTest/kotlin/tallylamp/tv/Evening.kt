package tallylamp.tv

import tallylamp.core.pages.Page
import android.content.Context
import android.content.Intent
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import okhttp3.Cookie
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.settings.All
import tallylamp.core.settings.Setting
import tallylamp.core.tune.Phase
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

/** An evening that has begun: the app is let into the house of app/evening.sh, Sam is watching, and a phone is in the house too. For tests of single pages, which need no beginning of their own. */
object Evening {
    private val runner = InstrumentationRegistry.getInstrumentation()
    val app: Context = runner.targetContext
    private val address = checkNotNull(InstrumentationRegistry.getArguments().getString("house")) { "run it with app/evening.sh" }.toHttpUrl()
    val tv: Tv by lazy { Hands.onMain { app.tv } } // not as this object is made: the main thread would wait for that, and this for the main thread
    val hub get() = tv.hub.value!!
    val state: TunerState get() = hub.tuner.state.value
    private val kept = CookiesInMemory()
    val phone = HouseClient(address, kept)
    private var signedIn = false

    /** The app is in front, somebody is chosen, and there is a list for the arrows. Settings are as they are out of the box. */
    fun begins() {
        if (!signedIn) runBlocking {
            val boot = (phone.signIn("evening-lamp", "Mila's phone", "phone") as Good).value
            assertTrue(phone.choose(boot.profiles.first { it.name == "Sam" }.id) is Good)
            signedIn = true
        }
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
        Hands.onMain { if (tv.hub.value?.address != address) tv.belongsTo(address) } // the app knows the usual port, and several evenings can go on at once
        if (Hands.onMain { tv.hub.value?.boot?.value?.profile } == null) {
            // A test that failed here has left the TV let in with nobody on it, and the next one goes on from there.
            if (!Hands.onMain { tv.pages.top == Page.People }) {
                Hands.sees("Pair this TV")
                val code = checkNotNull(Hands.find(Regex("\\b[A-Z0-9]{3} [A-Z0-9]{3}\\b"))) { "no code in ${Hands.words}" }
                runBlocking { phone.approve(code.replace(" ", "")).let { assertTrue("$code: $it, on ${Hands.words}", it is Good) } }
            }
            Hands.sees("Who's watching?")
            Hands.focusOn("Sam")
            Hands.press(KEYCODE_DPAD_CENTER)
        }
        Hands.until("somebody is here, and the list the arrows go through") { hub.boot.value?.profile != null && hub.lineup.value != null }
        Hands.onMain {
            tv.sheets.clear()
            // What an earlier test has chosen is not what this one is about.
            for (id in tv.settings.now.entries.keys.toList()) All.byId(id.substringBefore('@'))?.let { forget(it, id.substringAfter('@', "")) }
        }
        panel("config?firstByteMs=50")
    }

    private fun <T : Any> forget(s: Setting<T>, of: String) = tv.settings.choose(s, s.default, of)

    /** Channels that simply play, in the order of the arrows, each the next of the one before. */
    val channels: List<Card> by lazy {
        val list = hub.lineup.value!!
        val plain = generateSequence(list.first()) { list.beside(it.key, 1) }.take(list.size).filter { c -> listOf("orbit", "silverline", "racing", "square", "copper").none { it in c.key } }.toList()
        val at = plain.indices.first { i -> (0 until 3).all { n -> plain.getOrNull(i + n + 1)?.key == list.beside(plain[i + n].key, 1)!!.key } }
        plain.drop(at)
    }

    fun plays(what: String, key: String? = null, ms: Long = 60_000) = Hands.until(what, ms) {
        state.phase == Phase.PLAYING && (key == null || state.session?.key == key) && tv.player.state.value.let { !it.old && it.picture.shown > 5 }
    }

    fun watch(card: Card) {
        Hands.onMain { tv.watch(card) }
        plays(card.title, card.key)
    }

    /** As if nothing had been on: at now, and not where an earlier test has left it. */
    fun begin(card: Card) {
        Hands.onMain { hub.tuner.stop() }
        watch(card)
    }

    /** Back, and the sheet is gone. */
    fun shut() {
        Hands.press(android.view.KeyEvent.KEYCODE_BACK)
        Hands.until("the sheet is closed") { !tv.sheets.any }
        android.os.SystemClock.sleep(200) // the keys are the picture's again with the next frame, which on a busy machine is a while
    }

    /** Presses a round button over the picture, as somebody does who looks where the ring is after each press: on a busy machine a press takes a while. */
    fun button(id: String) {
        alone()
        Hands.hold(android.view.KeyEvent.KEYCODE_DPAD_CENTER)
        Hands.until("the buttons") { tv.watch.over.row == tallylamp.core.watch.BarRow.BUTTONS && tv.watch.over.shows == tallylamp.core.watch.Shows.BAR }
        val at = Hands.onMain { tv.watch.buttons(state).indexOfFirst { it.id == id } }
        assertTrue("$id is there", at >= 0)
        for (n in 0..at) {
            val here = Hands.onMain { tv.watch.over.at() }
            if (here == at) break
            Hands.press(android.view.KeyEvent.KEYCODE_DPAD_RIGHT)
            Hands.until("the next button") { tv.watch.over.at() != here }
        }
        Hands.press(KEYCODE_DPAD_CENTER)
    }

    /** The picture alone, without waiting for the banner to leave. */
    fun alone() = Hands.onMain { tv.watch.gone() }

    /** Somebody else says who they are on the TV. */
    fun becomes(id: String, pin: String = "") {
        assertNull(runBlocking(Dispatchers.Main) { hub.choose(id, pin) })
        Hands.until("a list for the arrows") { hub.lineup.value != null }
    }

    /** Who holds the phone. */
    fun phoneIs(name: String, pin: String = "") = runBlocking {
        val boot = (phone.boot() as Good).value
        assertTrue("$name on the phone", phone.choose(boot.profiles.first { it.name == name }.id, pin) is Good)
    }

    /** Nothing that an earlier test has left on the phone holds the line. */
    fun phoneStops() = runBlocking {
        (phone.line() as? Good)?.value?.let { if (it.state == "busy") phone.stopLine(it.holder) }
    }

    /** Signs every other device out, as somebody does in Devices and sign-in, the phone last: the TV is the only one there is. The next [begins] lets the phone in anew. */
    fun onlyTheTv() {
        val own = Hands.onMain { hub.boot.value!!.screen!!.id }
        val others = runBlocking { (phone.screens() as Good).value }.filter { it.id != own }.sortedBy { it.`this` }
        val cookies = kept.text.lines().drop(1).mapNotNull { Cookie.parse(address, it) }.joinToString("; ") { "${it.name}=${it.value}" }
        for (s in others) {
            val delete = Request.Builder().url(address.newBuilder().addPathSegments("api/screens").addPathSegment(s.id).build()).delete().header("Cookie", cookies).header("Origin", address.toString().removeSuffix("/")).build()
            OkHttpClient().newCall(delete).execute().use { check(it.isSuccessful) { "the house said ${it.code} to signing ${s.name} out: ${it.body.string()}" } }
        }
        signedIn = false
    }

    /** Makes the provider of this evening slow, or fail (cmd/fakepanel). */
    fun panel(what: String) {
        val url = address.newBuilder().port(address.port + 1).build().resolve("/_panel/$what")!!
        OkHttpClient().newCall(Request.Builder().url(url).post(ByteArray(0).toRequestBody()).build()).execute().use { check(it.isSuccessful) { "the panel said ${it.code} to $what: ${it.body.string()}" } }
    }
}
