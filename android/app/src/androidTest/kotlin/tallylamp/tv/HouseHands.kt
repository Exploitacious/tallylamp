package tallylamp.tv

import android.content.Context
import android.content.Intent
import android.view.KeyEvent.*
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertTrue
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

/** A TV that is let in and a phone beside it, for the tests of recordings, settings and the life of the app. How a TV is let in by hand is EveningTest's. */
class HouseHands private constructor() {
    val runner = InstrumentationRegistry.getInstrumentation()
    val app: Context = runner.targetContext
    private val house = checkNotNull(InstrumentationRegistry.getArguments().getString("house")) { "run it with app/evening.sh" }
    val tv: Tv = Hands.onMain { app.tv }
    val phone = HouseClient(house.toHttpUrl(), CookiesInMemory())
    val hub get() = tv.hub.value!!
    val state get() = hub.tuner.state.value

    init {
        runBlocking {
            val boot = (phone.signIn("evening-lamp", "Sam's phone", "phone") as Good).value
            assertTrue(phone.choose(boot.profiles.first { it.name == "Sam" }.id) is Good)
        }
    }

    /** As [who], in front, and with the list the arrows go through. */
    fun begin(who: String = "Sam", pin: String = "") {
        val known = Hands.onMain { tv.hub.value?.boot?.value?.profile?.name == who }
        if (!known) runBlocking(kotlinx.coroutines.Dispatchers.Main) {
            val hub = tv.belongsTo(house.toHttpUrl())
            if (!tv.files.signedIn) hub.came((hub.client.signIn("evening-lamp", "Living room TV", "tv") as Good).value) else hub.came((hub.client.boot() as Good).value)
            val no = hub.choose(hub.boot.value!!.profiles.first { it.name == who }.id, pin)
            assertTrue("$no", no == null)
        }
        open()
        Hands.until("the list the arrows go through") { hub.lineup.value != null }
    }

    fun open() {
        Hands.shell("input keyevent $KEYCODE_WAKEUP")
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
    }

    fun home() = Hands.shell("input keyevent $KEYCODE_HOME").also { Hands.until("the app is hidden") { !tv.isShown } }

    /** Channels that behave, in the order of the list. */
    val channels: List<Card> by lazy {
        val l = hub.lineup.value!!
        generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).filter { c -> listOf("orbit", "silverline", "racing", "square", "copper").none { it in c.key } }.toList()
    }

    fun plays(what: String, key: String? = null) = Hands.until(what, 60_000) {
        state.phase == Phase.PLAYING && (key == null || state.session?.key == key) && tv.player.state.value.let { !it.old && it.picture.shown > 5 }
    }

    /** Presses an arrow until something has focus: a person looks, and does not count. */
    fun goTo(what: String, code: Int = KEYCODE_DPAD_DOWN, most: Int = 60) {
        repeat(most) {
            if (what in Hands.focused) return
            Hands.press(code)
        }
        throw AssertionError("no way to \"$what\", only to \"${Hands.focused}\"")
    }

    fun ok() = Hands.press(KEYCODE_DPAD_CENTER)
    fun back() = Hands.press(KEYCODE_BACK)

    /** The picture of a page, taken once it has come to rest. */
    fun shot(name: String) = Thread.sleep(350).let { Hands.shot(name) }

    companion object {
        /** One for the process: every sign-in of the phone is one more screen in the house. */
        val it by lazy { HouseHands() }
    }
}
