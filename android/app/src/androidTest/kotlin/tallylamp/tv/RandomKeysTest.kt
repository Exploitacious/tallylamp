package tallylamp.tv

import android.os.SystemClock
import android.util.Log
import android.view.KeyEvent
import android.view.KeyEvent.*
import androidx.test.platform.app.InstrumentationRegistry
import kotlin.random.Random
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.Group

/**
 * A child with the remote, for as long as one likes: any key at any moment, on whatever page that leads to. The app must not end, not stand still, and always have something in focus.
 * app/evening.sh -m 30 -S 7 tallylamp.tv.RandomKeysTest presses the same keys as the last time with that seed. The log has the tag Keys: when the app ends, its last lines are how.
 */
class RandomKeysTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val tv = Evening.tv
    private val given = InstrumentationRegistry.getArguments()
    private val minutes = given.getString("minutes")?.toIntOrNull() ?: 3
    private val seed = given.getString("seed")?.toIntOrNull() ?: (System.currentTimeMillis() % 100_000).toInt()

    private val often = listOf(
        KEYCODE_DPAD_DOWN to 24, KEYCODE_DPAD_UP to 13, KEYCODE_DPAD_RIGHT to 19, KEYCODE_DPAD_LEFT to 12, KEYCODE_DPAD_CENTER to 19, KEYCODE_BACK to 8,
        KEYCODE_MEDIA_PLAY_PAUSE to 1, KEYCODE_MEDIA_FAST_FORWARD to 1, KEYCODE_MEDIA_REWIND to 1, KEYCODE_MEDIA_NEXT to 1, KEYCODE_MEDIA_PREVIOUS to 1, KEYCODE_MEDIA_STOP to 1, KEYCODE_MEDIA_RECORD to 1,
        KEYCODE_CHANNEL_UP to 1, KEYCODE_CHANNEL_DOWN to 1, KEYCODE_GUIDE to 1, KEYCODE_INFO to 1, KEYCODE_MENU to 2, KEYCODE_CAPTIONS to 1, KEYCODE_LAST_CHANNEL to 1, KEYCODE_BOOKMARK to 1,
        KEYCODE_1 to 1, KEYCODE_2 to 1, KEYCODE_0 to 1,
    )
    private val bag = often.flatMap { (k, n) -> List(n) { k } }
    private val held = listOf(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_CENTER, KEYCODE_DPAD_CENTER, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_RIGHT, KEYCODE_BACK)

    /** They take the keys by themselves, and what they draw says nothing about focus. */
    private val drawn = setOf(Page.Watching, Page.Guide)

    private fun name(k: Int) = KeyEvent.keyCodeToString(k).removePrefix("KEYCODE_").removePrefix("DPAD_").removePrefix("MEDIA_")
    private fun page() = Hands.onMain { tv.pages.top }
    private val busy get() = SystemClock.elapsedRealtime().let { at -> Hands.onMain { }; SystemClock.elapsedRealtime() - at }

    /** Where there is a ring to see, it is somewhere. A page that has just come may need a moment for it. */
    private fun lost(): Boolean {
        val end = SystemClock.elapsedRealtime() + 3000
        while (SystemClock.elapsedRealtime() < end) {
            if (!Hands.onMain { tv.isShown } || page() in drawn && Hands.onMain { !tv.sheets.any } || Hands.anything) return false
            SystemClock.sleep(150)
        }
        return true
    }

    @Test
    fun anyKeyAtAnyMoment() {
        Log.i(TAG, "seed $seed, $minutes minutes")
        Evening.begins()
        val random = Random(seed)
        val titles = listOf("films", "shows").flatMap { kind -> runBlocking { (Evening.phone.browse(kind, mapOf("sort" to "rating")) as Good).value.cards }.map { it.key } }
        val title = { Page.Title(titles.random(random)) }
        val pages = listOf<() -> Page>(
            title, title, title, { Page.Home }, { Page.Movies }, { Page.Shows }, { Page.Events }, { Page.Wall("films") }, { Page.Wall("shows") }, { Page.MyList }, { Page.History() }, { Page.Recordings },
            { Page.Settings() }, { Page.Settings(Group.entries.random(random).name) }, { Page.Search(listOf("har", "news", "19", "zzqx").random(random)) },
        )
        val until = SystemClock.elapsedRealtime() + minutes * 60_000L
        val troubles = ArrayList<String>()
        val lately = ArrayDeque<String>()
        var n = 0
        var slow = 0L
        while (SystemClock.elapsedRealtime() < until && troubles.size < 12) {
            if (n % 35 == 34) { // left alone, the keys end up in the guide and at the picture again and again
                val to = pages.random(random)()
                Log.i(TAG, "opens ${to.id}")
                lately += "opens ${to.id}"
                Hands.onMain { tv.open(to) }
                SystemClock.sleep(900)
            }
            val hold = random.nextInt(100) < 5
            val k = if (hold) held.random(random) else bag.random(random)
            val at = page()
            val line = "${++n} ${at.id} ${name(k)}${if (hold) " held" else ""}"
            Log.i(TAG, line)
            lately += line
            if (lately.size > 14) lately.removeFirst()
            try {
                if (hold) Hands.hold(k, 500L + random.nextInt(900)) else Hands.press(k)
            } catch (e: SecurityException) {
                Log.i(TAG, "a question of the box, or another app: Back")
                Hands.shell("input keyevent $KEYCODE_BACK")
                SystemClock.sleep(700)
            }
            if (random.nextInt(6) == 0) SystemClock.sleep(random.nextLong(900))
            val stood = busy
            slow = maxOf(slow, stood)
            if (stood > 1500) troubles += "stood still for $stood ms after $lately".also { Log.w(TAG, it) }
            if (!Hands.onMain { tv.isShown } || Hands.onMain { tv.hub.value?.boot?.value?.profile == null }) {
                Log.i(TAG, "away or at the door, and back")
                Hands.shell("input keyevent $KEYCODE_HOME")
                Evening.begins()
            } else if (n % 5 == 0 && lost()) {
                troubles += "nothing has focus on ${page().id} after $lately".also { Log.w(TAG, it) }
                Hands.shot("keys-$seed-$n")
                Hands.onMain { tv.open(Page.Search()) }
                SystemClock.sleep(500)
            }
        }
        Log.i(TAG, "$n keys with seed $seed, the longest wait $slow ms, ${troubles.size} troubles")
        assertTrue("$n keys with seed $seed:\n" + troubles.joinToString("\n"), troubles.isEmpty())
    }

    private companion object {
        const val TAG = "Keys"
    }
}
