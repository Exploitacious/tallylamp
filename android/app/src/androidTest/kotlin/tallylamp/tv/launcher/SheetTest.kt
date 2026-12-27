package tallylamp.tv.launcher

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.launcher.Face

/** Every kind of tile there is, on one sheet to look at, with pictures that are hard on words: bright ones, narrow ones and none. It needs no house. */
class SheetTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val app = InstrumentationRegistry.getInstrumentation().targetContext
    @Suppress("DEPRECATION") private val shots = File(app.externalMediaDirs.first(), "shots").apply { mkdirs() }

    /** A place out of doors: a sky, hills and a sun, in the colors that are asked for. */
    private fun view(w: Int, h: Int, sky: Int, low: Int, hills: Int): Bitmap = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888).also { b ->
        val c = Canvas(b)
        val p = Paint(Paint.ANTI_ALIAS_FLAG)
        p.shader = LinearGradient(0f, 0f, 0f, h * 0.7f, sky, low, Shader.TileMode.CLAMP)
        c.drawRect(0f, 0f, w.toFloat(), h.toFloat(), p)
        p.shader = RadialGradient(w * 0.66f, h * 0.36f, h * 0.3f, Color.WHITE, low, Shader.TileMode.CLAMP)
        c.drawCircle(w * 0.66f, h * 0.36f, h * 0.11f, p)
        p.shader = null
        for (i in 0..3) {
            p.color = Color.rgb(Color.red(hills) * (4 - i) / 5, Color.green(hills) * (4 - i) / 5, Color.blue(hills) * (4 - i) / 5)
            c.drawPath(Path().apply {
                moveTo(0f, h.toFloat())
                for (x in 0..20) lineTo(w * x / 20f, h * (0.52f + 0.13f * i) + h * 0.06f * kotlin.math.sin(x * (0.5 + i * 0.27) + i).toFloat())
                lineTo(w.toFloat(), h.toFloat())
            }, p)
        }
    }

    private fun logo(ink: Int, words: String, wide: Boolean): Bitmap = Bitmap.createBitmap(if (wide) 360 else 200, if (wide) 120 else 200, Bitmap.Config.ARGB_8888).also { b ->
        val p = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = ink; textSize = if (wide) 92f else 84f; isFakeBoldText = true; textAlign = Paint.Align.CENTER }
        val c = Canvas(b)
        if (!wide) c.drawCircle(100f, 100f, 98f, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = ink; style = Paint.Style.STROKE; strokeWidth = 12f })
        c.drawText(words, b.width / 2f, b.height / 2f + 32f, p)
    }

    private val art = mapOf(
        "dusk" to view(780, 439, 0xFF1F3B57.toInt(), 0xFFE69A5B.toInt(), 0xFF2F3E46.toInt()), "snow" to view(780, 439, 0xFFDDEBF5.toInt(), 0xFFFFFFFF.toInt(), 0xFFE8EEF2.toInt()),
        "poster" to view(360, 540, 0xFF5B1F3B.toInt(), 0xFFE6B25B.toInt(), 0xFF46302F.toInt()), "white-poster" to view(360, 540, 0xFFF4F0E8.toInt(), 0xFFFFFFFF.toInt(), 0xFFDAD2C4.toInt()),
        "dark-logo" to logo(0xFF14213D.toInt(), "HNN", wide = true), "light-logo" to logo(Color.WHITE, "24", wide = false),
    )
    private val easel = Easel(app)
    private fun draw(f: Face) = easel.draw(f) { id, _ -> art[id] }.copy(Bitmap.Config.ARGB_8888, false)

    private val faces = listOf(
        Face("The Lantern", "1978", wide = "dusk"),
        Face("Harbor Lights", "S2 E5, The Long Night", wide = "snow"),
        Face("The Unlikely Return of the Lighthouse Keeper's Second Daughter", "S12 E104, A name that goes on for much longer than there is room", wide = "dusk"),
        Face("Donaudampfschifffahrtsgesellschaft", "2029", wide = "snow"),
        Face("Otters", "Like Harbor Lights", wide = "snow"),
        Face("The Glass Harbor", "On your watchlist", poster = "poster", tone = "#5b3340"),
        Face("The Unlikely Return of the Lighthouse Keeper's Second Daughter", "New movie, 2031", poster = "white-poster", tone = "#e8e0d0"),
        Face("Internationalization", "Like The Unlikely Return of the Keeper", poster = "poster", hue = "docs"),
        Face("Evening Watch", "Harbor News", "until 9:30 PM", logo = "dark-logo", channel = "Harbor News", plate = "light", hue = "news", on = true),
        Face("The Late, Late and Even Later Show With Somebody Whose Name Is Long", "Channel Twenty Four of the Northern Coast", "until 12:30 AM", logo = "light-logo", channel = "Channel 24", plate = "dark", hue = "music", on = true),
        Face("Otter Lane", "Otter Kids", "until 21:30", channel = "Otter Kids", hue = "kids", on = true),
        Face("Lantern Movies", "", "", channel = "Lantern Movies", hue = "film", on = true),
        Face("Gulls at Otters", "Hockey", "until 11:00 PM", sides = listOf("Gulls", "Otters"), hue = "sport", on = true),
        Face("x", "College football", "until 11:00 PM", sides = listOf("Northern Harbor Lumberjacks", "University of the Lower Marlow"), hue = "sport", on = true),
        Face("The Lantern", "Lantern Movies", "until 11:15 PM", poster = "poster", tone = "#33413d", hue = "film", on = true),
        Face("The Lantern", "Lantern Movies", "until 11:15 PM", wide = "snow", hue = "film", on = true),
        Face("The Evening Report", "Lumen, Tue Dec 23", logo = "dark-logo", channel = "Lumen", plate = "light", hue = "general"),
        Face("Jeopardy of the Sea", "Lumen, S4 E66", channel = "Lumen", hue = "general"),
        Face("A Film Without Anything", "2031", hue = "film"),
        Face("Silo", "New show, 2030", hue = "docs", tone = "#7fb0c0"),
    )

    @Test
    fun aSheetOfAllKinds() {
        for ((name, across, part) in listOf(Triple("s-1-sheet", 3, 1.0f), Triple("s-2-from-three-meters", 5, 0.5f))) {
            val w = (Easel.WIDE * part).toInt()
            val h = (Easel.HIGH * part).toInt()
            val gap = 28
            val rows = (faces.size + across - 1) / across
            val sheet = Bitmap.createBitmap(across * (w + gap) + gap, rows * (h + gap) + gap, Bitmap.Config.ARGB_8888)
            val c = Canvas(sheet)
            c.drawColor(0xFF20242C.toInt())
            for ((i, f) in faces.withIndex()) {
                val at = RectF(0f, 0f, w.toFloat(), h.toFloat()).apply { offset(gap + (i % across) * (w + gap).toFloat(), gap + (i / across) * (h + gap).toFloat()) }
                c.save()
                c.clipPath(Path().apply { addRoundRect(at, 34 * part, 34 * part, Path.Direction.CW) }) // as launchers cut them
                c.drawBitmap(draw(f), null, at, Paint(Paint.FILTER_BITMAP_FLAG))
                c.restore()
                if (f.wide.isNotEmpty() && !f.on) { // and the bar they draw over them
                    val bar = RectF(at.left + 24 * part, at.bottom - 34 * part, at.right - 24 * part, at.bottom - 24 * part)
                    c.drawRoundRect(bar, 9f, 9f, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = 0x66FFFFFF })
                    c.drawRoundRect(RectF(bar).apply { right = left + width() * 0.4f }, 9f, 9f, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = 0xFFFFFFFF.toInt() })
                }
            }
            File(shots, "$name.png").outputStream().use { sheet.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
    }

    /** Bright pixels in a part of the picture: letters are, and what they stand on is not. */
    private fun light(b: Bitmap, x: IntRange, y: IntRange) = y.sumOf { row -> x.count { Color.luminance(b.getPixel(it, row)) > 0.6f } }

    @Test
    fun theWordsAreClearOfTheBarAndTheCornersAndCanBeRead() {
        for (f in faces) {
            val b = draw(f)
            assertEquals("${b.width} by ${b.height}", 640 to 360, b.width to b.height)
            assertTrue("$f has words", light(b, 36..400, 60..310) > 400)
            assertEquals("$f: nothing is written where a launcher draws how far they are", 0, light(b, 0..380, 316..359))
            assertEquals("$f: nor at the edge", 0, light(b, 0..30, 200..359))
            // What the words stand on is dark, also where the picture is snow.
            val under = (200..306 step 3).flatMap { y -> (38..380 step 3).map { x -> Color.luminance(b.getPixel(x, y)) } }.sorted()
            if (f.wide.isNotEmpty() || f.poster.isNotEmpty() || f.logo.isEmpty()) assertTrue("$f stands on ${under[under.size / 4]}", under[under.size / 4] < 0.12f)
        }
    }

    /** One sheet and one set of pens is used for all of them, twenty in a row. */
    @Test
    fun noTileHasAnythingOfTheOneBeforeIt() {
        val alone = faces.map { f -> Easel(app).draw(f) { id, _ -> art[id] }.copy(Bitmap.Config.ARGB_8888, false) }
        for ((i, f) in faces.withIndex()) for (before in faces) {
            draw(before)
            assertTrue("$f after $before", alone[i].sameAs(draw(f)))
        }
    }

    @Test
    fun aPictureThatIsNotThereIsNoHole() {
        val whole = draw(Face("The Glass Harbor", "2030", wide = "gone", poster = "poster"))
        assertTrue("the poster stands in", whole.sameAs(draw(Face("The Glass Harbor", "2030", poster = "poster"))))
        assertTrue("then the name alone", draw(Face("The Glass Harbor", "2030", wide = "gone", poster = "gone")).sameAs(draw(Face("The Glass Harbor", "2030"))))
        assertNotEquals("a poster that is called wide is shown whole", draw(Face("A", wide = "dusk")).getPixel(320, 40), draw(Face("A", wide = "poster")).getPixel(320, 40))
    }
}
