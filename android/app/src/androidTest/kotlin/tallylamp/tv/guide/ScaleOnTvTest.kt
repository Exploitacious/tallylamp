package tallylamp.tv.guide

import android.graphics.Bitmap
import android.graphics.Paint
import android.graphics.RectF
import android.os.Debug
import android.os.SystemClock
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import androidx.compose.runtime.Recomposer
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Canvas
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.CanvasDrawScope
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.createFontFamilyResolver
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import androidx.test.platform.app.InstrumentationRegistry
import java.util.TimeZone
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Clock
import tallylamp.core.guide.DAY
import tallylamp.core.guide.GuideGrid
import tallylamp.core.guide.GuidePage
import tallylamp.core.guide.GuideSource
import tallylamp.core.guide.GuideStore
import tallylamp.core.guide.HALF_HOUR
import tallylamp.core.guide.Marks
import tallylamp.core.guide.OnGlass
import tallylamp.core.guide.PageRequest
import tallylamp.core.guide.Program
import tallylamp.core.guide.WallClock
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.words.Say
import tallylamp.tv.Hands
import tallylamp.tv.look.Look

private const val CHANNELS = 9_000

/** Nine thousand channels nobody has, with programs of half an hour to two hours. */
private class Invented : GuideSource {
    private val hues = listOf("news", "sport", "film", "kids", "docs", "music", "general")
    private val words = listOf("Harbor", "Lantern", "Meadow", "Postcard", "Orchard", "Signal", "Winter", "Compass", "Ferry", "Notebook", "Atlas", "Quarry")
    override suspend fun page(request: PageRequest): GuidePage {
        val rows = request.offset until minOf(request.offset + request.limit, CHANNELS)
        return GuidePage(
            request.offset, CHANNELS, rows.map { ChannelRow("c:x:$it", "${words[it % 12]} ${words[it / 12 % 12]} $it", it + 1, hue = hues[it % 7], catchupDays = if (it % 4 == 0) 3 else 0, favorite = it % 9 == 0) },
            rows.map { n ->
                val long = (1 + n % 4) * HALF_HOUR
                generateSequence(request.from.floorDiv(long) * long) { it + long }.takeWhile { it < request.to }.map { Program(it, it + long, "${words[(it / long % 12).toInt()]} ${words[n % 12]}", hue = hues[(it / long % 7).toInt()]) }.toList()
            },
            version = 1,
        )
    }
}

/** What a canvas was asked to do. */
private class Counting(b: Bitmap) : android.graphics.Canvas(b) {
    var shapes = 0
    var texts = 0
    var clips = 0
    val all get() = shapes + texts
    fun begin() {
        shapes = 0
        texts = 0
        clips = 0
    }

    override fun drawRoundRect(l: Float, t: Float, r: Float, b: Float, rx: Float, ry: Float, p: Paint) = super.drawRoundRect(l, t, r, b, rx, ry, p).also { shapes++ }
    override fun drawRoundRect(rect: RectF, rx: Float, ry: Float, p: Paint) = super.drawRoundRect(rect, rx, ry, p).also { shapes++ }
    override fun drawRect(l: Float, t: Float, r: Float, b: Float, p: Paint) = super.drawRect(l, t, r, b, p).also { shapes++ }
    override fun drawCircle(x: Float, y: Float, r: Float, p: Paint) = super.drawCircle(x, y, r, p).also { shapes++ }
    override fun drawPath(path: android.graphics.Path, p: Paint) = super.drawPath(path, p).also { shapes++ }
    override fun drawText(text: String, x: Float, y: Float, p: Paint) = super.drawText(text, x, y, p).also { texts++ }
    override fun drawText(text: CharSequence, start: Int, end: Int, x: Float, y: Float, p: Paint) = super.drawText(text, start, end, x, y, p).also { texts++ }
    override fun drawText(text: CharArray, index: Int, count: Int, x: Float, y: Float, p: Paint) = super.drawText(text, index, count, x, y, p).also { texts++ }
    override fun drawText(text: String, start: Int, end: Int, x: Float, y: Float, p: Paint) = super.drawText(text, start, end, x, y, p).also { texts++ }
    override fun drawTextRun(text: CharArray, i: Int, n: Int, c: Int, cn: Int, x: Float, y: Float, rtl: Boolean, p: Paint) = super.drawTextRun(text, i, n, c, cn, x, y, rtl, p).also { texts++ }
    override fun drawTextRun(text: CharSequence, s: Int, e: Int, c: Int, ce: Int, x: Float, y: Float, rtl: Boolean, p: Paint) = super.drawTextRun(text, s, e, c, ce, x, y, rtl, p).also { texts++ }
    override fun clipRect(l: Float, t: Float, r: Float, b: Float): Boolean = super.clipRect(l, t, r, b).also { clips++ }
}

/** What the guide costs with nine thousand channels. An emulator's frame times say little about a box, so the work is counted: words laid out, things drawn, objects made, and what is composed. */
class ScaleOnTvTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    @Test
    fun aFrameDrawsLittleAndMakesNothing() {
        val app = InstrumentationRegistry.getInstrumentation().targetContext
        Hands.onMain {
            val clock = Clock { System.currentTimeMillis() / 1000 }
            val wall = WallClock(TimeZone.getDefault())
            val density = Density(2f)
            val texts = Texts(TextMeasurer(createFontFamilyResolver(app), density, LayoutDirection.Ltr, 0))
            val look = Look.of(Settings())
            val painter = GridPainter(look, Settings().with(All.Guide.numbers, true), density, Say(false), texts, Logos(app, null, 96) {})
            val facts = object : GridFacts {
                override val marks = Marks.NONE
                override val glass = OnGlass("c:x:3")
                override val ticks: Ticks? = null
                override val carried = -1
                override val rested = 0L
                override val away = false
                override fun now() = clock.now()
            }
            val store = GuideStore("all", Invented(), CoroutineScope(Dispatchers.Unconfined), clock, wall).apply { around = true }
            val grid = GuideGrid(wall, clock)
            val size = Size(1792f, 630f)
            painter.size(grid, size, 7)
            grid.show(store)
            store.onChange = grid::arrived
            val canvas = Counting(Bitmap.createBitmap(1920, 1080, Bitmap.Config.ARGB_8888))
            val on = Canvas(canvas)
            val scope = CanvasDrawScope()

            /** One frame, and what it came to: words laid out, things drawn, objects made. */
            fun frame(allow: Int = Int.MAX_VALUE, fast: Boolean = false): Triple<Long, Int, Int> {
                canvas.begin()
                texts.allow(allow)
                val made = texts.made
                val more = grid.step(16) // here pages are invented, which is the network's work and not a frame's
                val before = Debug.getThreadAllocCount()
                scope.draw(density, LayoutDirection.Ltr, on, size) { with(painter) { paint(grid, facts, fast, more) } }
                return Triple(texts.made - made, canvas.all, Debug.getThreadAllocCount() - before)
            }

            val word = texts.get(app, Texts.Kind(look.type.cell), "Harbor Lantern", 400)!!

            /**
             * What Android itself makes for every line of words it draws: mostly nothing. It keeps the empty lists it hands out in a few places, by a number that each process deals anew
             * (ArrayUtils.emptyArray), and where two kinds are dealt the same place both are made again for every line: two objects a line, a hundred a frame, in one process and not in the next,
             * whatever the painter does. So it is measured on the spot, with words alone.
             */
            fun androids(): Int {
                canvas.begin()
                val before = Debug.getThreadAllocCount()
                scope.draw(density, LayoutDirection.Ltr, on, size) { repeat(100) { drawText(word, Color.White) } }
                return Math.round((Debug.getThreadAllocCount() - before) / canvas.texts.toFloat())
            }

            /** A frame, and of its objects those that are the painter's. */
            fun own(each: Int) = frame().third - each * canvas.texts

            Debug.startAllocCounting()
            // Until the box has compiled what it draws with, which on a busy machine takes longer than a few frames: before that every place and size is an object, and that is not what is counted here.
            val patience = android.os.SystemClock.uptimeMillis() + 20_000
            do repeat(50) { frame() } while (own(androids()) > 40 && android.os.SystemClock.uptimeMillis() < patience)
            val each = androids()
            val still = (0 until 200).map { frame() }
            val rest = still.drop(100)
            val atTop = (0 until 100).map { own(each) }.average()
            println("SCALE at rest: ${rest.maxOf { it.first }} words laid out, ${rest.maxOf { it.second }} things drawn (${canvas.shapes} shapes, ${canvas.texts} texts, ${canvas.clips} clips), at most ${rest.maxOf { it.third }} objects a frame, ${rest.map { it.third }.average()} on average, $atTop of them the painter's where Android makes $each a line")
            assertEquals("words that are there are not laid out again", 0L, rest.maxOf { it.first })
            assertTrue("${rest.maxOf { it.second }} things drawn", rest.maxOf { it.second } < 220)

            // Down is held for ten seconds: 20 presses a second, 60 frames.
            val held = ArrayList<Triple<Long, Int, Int>>()
            var repeat = 0
            for (n in 0 until 600) {
                if (n % 3 == 0) {
                    grid.cursor.down(repeat++, around = true)
                    grid.moved(sideways = false, dy = 1)
                }
                held += frame(FEW, fast = true)
            }
            println("SCALE Down held for 600 frames, to row ${grid.cursor.channel}: at most ${held.maxOf { it.first }} words laid out a frame and ${held.map { it.first }.average()} on average, ${held.maxOf { it.second }} things drawn, ${held.map { it.third }.average()} objects a frame, ${store.pageCount} pages kept")
            assertTrue("a frame lays out no more than it may", held.maxOf { it.first } <= FEW)
            assertTrue("a long way down", grid.cursor.channel > 1000)
            assertTrue("${store.pageCount} pages", store.pageCount <= 120)
            assertTrue("${held.maxOf { it.second }} things drawn", held.maxOf { it.second } < 260)

            // A day further, and until it has come to rest.
            grid.cursor.days(1)
            grid.moved(sideways = true, dx = 1)
            var frames = 0
            var laid = 0L
            while (frames < 100) {
                frames++
                laid += frame().first
                if (!grid.step(16)) break
            }
            println("SCALE a day ahead: $frames frames, $laid words laid out")
            assertTrue("$frames frames", frames < 60)
            val after = (0 until 50).map { frame() }.drop(10)
            assertEquals(0L, after.maxOf { it.first })
            // Far down a list the numbers have four digits, and they are not written anew with every frame either.
            val far = (0 until 40).map { own(each) }.average()
            assertTrue("$far objects a frame far down, $atTop at the top", far < atTop + 12)

            val scrolls = held.filter { it.first == 0L }
            println("SCALE of these ${scrolls.size} frames brought no new words into sight: ${scrolls.map { it.third }.average()} objects a frame")

            // Objects: what Compose itself needs to draw a text or a shape is not ours to save, but it must not grow with what is known.
            assertTrue("$atTop objects a frame", atTop < 40)
            Debug.stopAllocCounting()
        }
    }

    @Test
    fun aHeldKeyComposesNothing() {
        val e = Evening()
        e.begin()
        Hands.onMain {
            e.room.from = { Invented() }
            e.room.forget()
        }
        try {
            Hands.onMain { e.tv.open(tallylamp.core.pages.Page.Guide) }
            e.until("nine thousand channels") { e.desk?.grid?.listings?.total == CHANNELS && e.desk?.grid?.channel != null }
            Thread.sleep(5000) // whatever was said and shown in passing has gone
            fun composed() = Hands.onMain { Recomposer.runningRecomposers.value.sumOf { it.changeCount } }
            // The clock of the shell moves every ten seconds and composes the page: that is once in the time a key is held here, whatever the key does.
            val desk = e.desk!!
            val at = SystemClock.elapsedRealtime()
            val before = composed()
            val drawn = desk.cells.times
            val row = desk.grid.cursor.channel
            Hands.hold(KEYCODE_DPAD_DOWN, 10_000)
            val took = SystemClock.elapsedRealtime() - at
            val times = composed() - before
            println("SCALE on the page: Down held for $took ms, from row $row to ${desk.grid.cursor.channel}, ${desk.cells.times - drawn} drawings, $times compositions")
            Hands.picture("scale-1-far-down")
            assertTrue("it went a long way", desk.grid.cursor.channel - row > 60) // an emulator that is short of time gets fewer repeats of the key
            assertTrue("$times compositions: only the clock's", times <= took / 10_000 + 1)

            // A day ahead: the grid is drawn, and nothing is composed.
            val hour = Hands.onMain { desk.grid.cursor.moment }
            val next = composed()
            e.hold(KEYCODE_DPAD_RIGHT)
            e.until("the next day") { desk.grid.cursor.moment - hour in DAY - 60..DAY + 60 }
            val by = composed() - next
            println("SCALE a day ahead on the page: $by compositions")
            assertTrue("$by compositions", by <= 1)
            Hands.picture("scale-2-a-day-ahead")
        } finally {
            Hands.onMain {
                e.room.from = { null }
                e.room.forget()
                e.room.was = null
            }
        }
    }
}
