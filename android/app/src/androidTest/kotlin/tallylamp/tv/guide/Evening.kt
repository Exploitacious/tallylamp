package tallylamp.tv.guide

import android.content.Context
import android.content.Intent
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertTrue
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.tv.Hands
import tallylamp.tv.MainActivity
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

/** The house of app/evening.sh with this TV in it and somebody on it, without the way there: that is EveningTest's. */
class Evening {
    private val runner = InstrumentationRegistry.getInstrumentation()
    private val app: Context = runner.targetContext
    private val house = checkNotNull(InstrumentationRegistry.getArguments().getString("house")) { "run it with app/evening.sh" }.toHttpUrl()
    val tv: Tv = Hands.onMain { app.tv }
    val phone = HouseClient(house, CookiesInMemory())
    val hub get() = tv.hub.value!!
    val state get() = hub.tuner.state.value
    val room get() = GuideRoom.of(tv, hub)

    /** Sam is on the TV, with an evening of his own: nothing kept from the last test. */
    fun begin(settings: Settings = Settings()) {
        runBlocking {
            val boot = ok(phone.signIn("evening-lamp", "Phone", "phone"))
            ok(phone.choose(boot.profiles.first { it.name == "Sam" }.id))
        }
        Hands.shell("input keyevent ${android.view.KeyEvent.KEYCODE_WAKEUP}")
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
        if (Hands.onMain { tv.hub.value?.boot?.value?.profile == null }) runBlocking {
            withContext(Dispatchers.Main) {
                val hub = tv.belongsTo(house)
                // The pairing page is up meanwhile and asks for a code of its own, which can take the place of the sign-in just made: so both are made again.
                var no: Any? = "not asked"
                for (n in 0 until 10) {
                    val boot = ok(hub.client.signIn("evening-lamp", "Living room TV", "tv"))
                    hub.came(boot)
                    no = hub.choose(boot.profiles.first { it.name == "Sam" }.id) ?: break
                    kotlinx.coroutines.delay(500)
                }
                check(hub.boot.value?.profile != null) { "Sam is not let in: $no" }
            }
        }
        Hands.until("somebody is on it") { tv.hub.value?.boot?.value?.profile != null }
        Hands.onMain {
            tv.sheets.clear()
            tv.notices.say("Another evening") // and nothing of the last one is offered back
            tv.settings.change { settings }
            hub.tuner.stop()
            tv.knows(tv.known.copy(lists = emptyMap()))
            tv.open(Page.Home)
        }
        frames(3)
        Hands.onMain { room.was = null } // whoever was in the guide a moment ago is somebody else
        Hands.until("the groups") { room.groups.isNotEmpty() }
    }

    fun <T> ok(it: tallylamp.core.house.Answer<T>): T = when (it) {
        is Good -> it.value
        else -> throw AssertionError("the house said $it")
    }

    fun plays(what: String, key: String? = null) = try {
        Hands.until(what, 60_000) { state.phase == Phase.PLAYING && (key == null || state.session?.key == key) && tv.player.state.value.let { !it.old && it.picture.shown > 5 } }
    } catch (it: AssertionError) {
        throw AssertionError("${it.message}\n   with ${how()}", it)
    }

    /** Everything a test that waited in vain wants to know. */
    fun how() = "${tv.pages.all.map { it.id }}, sheets ${tv.sheets.all.map { it.id }}, notice ${tv.notices.now?.say}, " +
        "${desk?.run { "$form $on, group ${group.id} of ${groups.size}, row ${grid.cursor.channel} of ${grid.listings.total}: ${grid.channel?.key}, ${grid.here.kind} ${grid.here.program?.title}, editing $editing, carries $carries" }}, " +
        "${state.phase} ${state.card?.key} ${state.trouble?.say} ${state.question?.conflict?.title}, link ${hub.link.link.value}, keys ${tv.keys.heard.map { "${it.key.id}:${it.became}" }}"

    fun until(what: String, ms: Long = 20_000, ok: () -> Boolean) = try {
        Hands.until(what, ms, ok)
    } catch (it: AssertionError) {
        throw AssertionError("${it.message}\n   with ${how()}", it)
    }

    /** Presses, and waits until what they changed is drawn: a key that comes while a page or a sheet is only on its way belongs to what was there before it. */
    fun press(vararg codes: Int) = codes.forEach {
        Hands.press(it)
        frames(3)
    }

    /** A number as somebody types it, one digit right after the other: the app takes what is typed soon after the last digit, so there is no wait for the screen between them. */
    fun types(number: String) = number.forEach {
        runner.sendKeyDownUpSync(android.view.KeyEvent.KEYCODE_0 + (it - '0'))
        android.os.SystemClock.sleep(60) // what comes sooner after a release is taken for a bouncing switch
    }

    fun hold(code: Int, ms: Long = 800) {
        Hands.hold(code, ms)
        frames(3)
    }

    private fun frames(n: Int) {
        val done = java.util.concurrent.CountDownLatch(n)
        val each = object : android.view.Choreographer.FrameCallback {
            override fun doFrame(at: Long) {
                done.countDown()
                if (done.count > 0) android.view.Choreographer.getInstance().postFrameCallback(this)
            }
        }
        Hands.onMain { android.view.Choreographer.getInstance().postFrameCallback(each) }
        done.await(10, java.util.concurrent.TimeUnit.SECONDS)
    }

    fun watch(card: Card) {
        Hands.onMain { tv.watch(card) }
        plays("${card.title}", card.key)
    }

    fun at(page: Page) = try {
        Hands.until("$page") { tv.pages.top == page }
        Thread.sleep(400) // a page is there a moment before it has the keys, which on a slow emulator is a while
    } catch (it: AssertionError) {
        throw AssertionError("${it.message}\n   with ${how()}", it)
    }

    /** The guide, on its first row. */
    fun guide() {
        Hands.onMain { tv.open(Page.Guide) }
        at(Page.Guide)
        Hands.until("rows of the guide") { desk?.grid?.channel != null }
        Hands.onMain { desk!!.goToRow(0) }
        Hands.until("the first row") { desk!!.grid.run { cursor.channel == 0 && channel != null } }
    }

    /** What the page in front works with. */
    val desk: GuideDesk? get() = GuideDesk.now
    fun rest() = Thread.sleep(500)
    fun assertPages(vararg p: Page) = assertTrue("${tv.pages}", tv.pages == Pages(p.toList()))
}
