package tallylamp.core.settings

import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.wire.ScreenConfig
import tallylamp.core.wire.ScreenConfigWrite

@OptIn(ExperimentalCoroutinesApi::class)
class KeeperTest {
    /** The rules of docs/API.md, "A screen's own settings". */
    private class House : SettingsHouse {
        val kept = HashMap<String, ScreenConfig>()
        val log = mutableListOf<String>()
        var away = false
        private var revs = 1000L

        /** Just before a write arrives. */
        var before: () -> Unit = {}
        fun has(screen: String, s: Settings) = ScreenConfig(++revs, s.toJson()).also { kept[screen] = it }
        operator fun get(screen: String) = Settings.read(at(screen).config)
        private fun at(screen: String) = kept[screen] ?: ScreenConfig(0, Settings().toJson())

        override suspend fun config(screen: String): Answer<ScreenConfig> {
            if (away) return Failed.Unreachable(Failed.GONE, "Can't reach Tallylamp.")
            log += "read $screen"
            return Good(at(screen))
        }

        override suspend fun saveConfig(screen: String, write: ScreenConfigWrite): Answer<ScreenConfig> {
            if (away) return Failed.Unreachable(Failed.GONE, "Can't reach Tallylamp.")
            before().also { before = {} }
            log += "write $screen"
            if (write.rev != at(screen).rev) return Failed.Refused(409, HouseClient.CHANGED, "Somebody else changed them.")
            return Good(has(screen, if (write.from.isNotEmpty()) this[write.from] else Settings.read(checkNotNull(write.config))))
        }
    }

    private class Disk(var it: Kept? = null) : SettingsFile {
        override fun read() = it
        override fun write(it: Kept) {
            this.it = it
        }
    }

    private val house = House()
    private val disk = Disk()
    private fun TestScope.box(on: Disk = disk) = SettingsKeeper(backgroundScope, on).also { runCurrent() }
    private fun TestScope.later() {
        advanceTimeBy(5.seconds)
        runCurrent()
    }

    @Test
    fun `a choice holds at once, outlives the app, and is in the house a moment later`() = runTest {
        val box = box()
        box.meets(house, "tv")
        later()
        assertEquals("nobody chose anything, so there is nothing to write", listOf("read tv"), house.log)
        box.choose(All.Banner.seconds, 8)
        assertEquals(8, box.now[All.Banner.seconds])
        assertEquals("also when the power goes now", 8, SettingsKeeper(backgroundScope, disk).now[All.Banner.seconds])
        box.choose(All.Banner.seconds, 10)
        box.choose(All.Banner.seconds, 15)
        later()
        assertEquals("the ones that were only tried are not told", listOf("read tv", "write tv"), house.log)
        assertEquals(15, house["tv"][All.Banner.seconds])
        box.choose(All.Banner.seconds, 15)
        later()
        assertEquals("the same again is nothing", 2, house.log.size)
    }

    @Test
    fun `chosen while the house is away, it goes there when that is back`() = runTest {
        val box = box()
        box.choose(All.Banner.seconds, 8) // before this screen was let in
        house.away = true
        box.meets(house, "tv")
        later()
        assertEquals(8, box.now[All.Banner.seconds])
        assertNull("that is no trouble of the settings", box.trouble.value)
        house.away = false
        box.again()
        later()
        assertEquals(8, house["tv"][All.Banner.seconds])
    }

    @Test
    fun `a phone that writes at the same moment loses nothing, and neither does this screen`() = runTest {
        house.has("tv", Settings().with(All.Guide.hours, 4))
        val box = box()
        box.meets(house, "tv")
        later()
        assertEquals("what is there comes here", 4, box.now[All.Guide.hours])
        house.before = { house.has("tv", house["tv"].with(All.Look.theme, Theme.BLACK).with(All.Guide.hours, 6)) }
        box.choose(All.Banner.seconds, 8)
        later()
        val both = Settings().with(All.Guide.hours, 6).with(All.Look.theme, Theme.BLACK).with(All.Banner.seconds, 8)
        assertEquals(both, box.now)
        assertEquals(both, house["tv"])
        // And what they take back there is taken back here.
        house.has("tv", house["tv"].without(All.Look.theme))
        box.again()
        later()
        assertEquals(Theme.EVENING, box.now[All.Look.theme])
        assertEquals(8, box.now[All.Banner.seconds])
    }

    @Test
    fun `chosen while the last choice is on its way`() = runTest {
        val box = box()
        box.meets(house, "tv")
        later()
        house.before = { box.choose(All.Guide.hours, 6) }
        box.choose(All.Banner.seconds, 8)
        later()
        assertEquals(Settings().with(All.Banner.seconds, 8).with(All.Guide.hours, 6), house["tv"])
        assertEquals(house["tv"], box.now)
    }

    @Test
    fun `a box that is paired anew brings its settings along, and a new one takes over another's`() = runTest {
        val box = box()
        box.meets(house, "tv")
        box.choose(All.Banner.seconds, 8)
        later()
        box.leaves()
        house.kept.clear() // another house, or the same after somebody removed the screen
        box.meets(house, "tv2")
        later()
        assertEquals(8, house["tv2"][All.Banner.seconds])

        val bedroom = box(Disk())
        bedroom.meets(house, "bedroom")
        bedroom.choose(All.Guide.hours, 6)
        later()
        assertTrue(bedroom.copyFrom("tv2") is Good)
        assertEquals("like the other one, and nothing of its own", Settings().with(All.Banner.seconds, 8), bedroom.now)
        later()
        assertEquals(bedroom.now, house["bedroom"])
    }

    @Test
    fun `a house that does not take them is not asked for ever`() = runTest {
        val no = object : SettingsHouse {
            var writes = 0
            override suspend fun config(screen: String) = Good(ScreenConfig(0, Settings().toJson()))
            override suspend fun saveConfig(screen: String, write: ScreenConfigWrite): Answer<ScreenConfig> {
                writes++
                return Failed.Refused(413, "too_big", "Those are more settings than fit.")
            }
        }
        val box = box()
        box.meets(no, "tv")
        later()
        box.choose(All.Banner.seconds, 8)
        later()
        later()
        assertEquals(1, no.writes)
        assertEquals("too_big", box.trouble.value?.code)
        assertEquals("here they hold", 8, box.now[All.Banner.seconds])
    }
}
