package tallylamp.tv.kit

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.ImageLoader
import coil3.compose.AsyncImage
import coil3.toBitmap
import tallylamp.core.guide.Glass
import tallylamp.core.wire.Card
import tallylamp.tv.look.look

/** Where pictures come from: the house, with the sign-in of this screen. Null in the gallery and in tests, where every picture is a missing one. */
class Gallery(val loader: ImageLoader, val at: (id: String, pixels: Int) -> String)

val LocalGallery = staticCompositionLocalOf<Gallery?> { null }

/** A picture of the house by its id, at the size it is shown at. [instead] stands there when there is none, or while it is not here yet. */
@Composable
fun Art(id: String, width: Dp, modifier: Modifier = Modifier, scale: ContentScale = ContentScale.Crop, /** There is none behind this id, or nobody can read it. */ onNone: () -> Unit = {}, /** The picture itself, for whoever goes by what is on it. */ onCame: ((android.graphics.Bitmap) -> Unit)? = null, instead: @Composable () -> Unit = {}) {
    val from = LocalGallery.current
    var here by remember(id) { mutableStateOf(false) }
    Box(modifier) {
        if (!here) instead()
        if (id.isNotEmpty() && from != null) {
            val pixels = with(LocalDensity.current) { width.roundToPx() }
            AsyncImage(
                remember(id, pixels, from) { from.at(id, pixels) }, null, from.loader, Modifier.fillMaxSize(),
                onSuccess = { here = true; onCame?.invoke(it.result.image.toBitmap()) }, onError = { here = false; onNone() }, contentScale = scale,
            )
        }
    }
}

/** What is known here of logos the house has not looked at ([Glass]). Worked out once for each, from a picture that is on the screen anyway. */
internal object LogoGlass {
    private val known = android.util.LruCache<String, String>(1000)
    fun known(id: String): String = known.get(id).orEmpty()
    fun of(id: String, picture: android.graphics.Bitmap): String = known.get(id) ?: run {
        val soft = if (picture.config == android.graphics.Bitmap.Config.HARDWARE) picture.copy(android.graphics.Bitmap.Config.ARGB_8888, false) else picture
        val small = android.graphics.Bitmap.createScaledBitmap(soft, WIDE, HIGH, true)
        val all = IntArray(WIDE * HIGH).also { small.getPixels(it, 0, WIDE, 0, 0, WIDE, HIGH) }
        Glass.of(all).also { known.put(id, it) }
    }

    private const val WIDE = 32
    private const val HIGH = 20
}

/** The plate behind a channel's logo, light glass for a dark one. Without a logo the name stands there, wide on the wash of its bar. */
@Composable
fun Plate(name: String, logo: String, plate: String, hue: String, width: Dp, modifier: Modifier = Modifier) {
    val tones = look.tones
    var seen by remember(logo) { mutableStateOf(LogoGlass.known(logo)) }
    val plate = plate.ifEmpty { seen }
    val shape = RoundedCornerShape(if (width < 80.dp) 4.dp else look.space.tubeSmall)
    val back = if (logo.isEmpty()) tones.bar(hue).lit else if (plate == "light") tones.plateLight else tones.plateDark
    Box(modifier.size(width, width * 10 / 16).clip(shape).background(back).border(0.5.dp, tones.line, shape), Alignment.Center) {
        Art(logo, width, Modifier.fillMaxSize().padding(if (logo.isEmpty()) width * 0.05f else width * 0.12f), ContentScale.Fit, onCame = { if (plate.isEmpty()) seen = LogoGlass.of(logo, it) }) {
            val short = remember(name) { shortName(name) }
            Box(Modifier.fillMaxSize(), Alignment.Center) {
                // Drawn like a logo and sized to its plate, not to be read like text.
                // A name that stands in for a picture that has not come has the narrower room of that picture.
                val room = width * if (logo.isEmpty()) 0.9f else 0.76f
                val letters = with(LocalDensity.current) { minOf(width * 0.29f, room * 1.5f / maxOf(3, short.length)).toSp() }
                Words(short, style = look.type.head.copy(fontSize = letters, lineHeight = letters), color = if (logo.isEmpty()) tones.ink1 else if (plate == "light") tones.plateLightInk else tones.plateDarkInk)
            }
        }
    }
}

/** The shortest form of a channel's name that still says which one, as the web app makes it (web/src/lib/format/words.ts). */
fun shortName(name: String): String {
    val words = name.replace(Regex("""^the\s+|\b(?:channel|network|television|tv)\b""", RegexOption.IGNORE_CASE), "").trim().split(Regex("""\s+""")).filter { it.isNotEmpty() }
    if (words.isEmpty()) return name.take(6)
    val first = words.joinToString(" ")
    if (first.length <= 9) return first
    if (words.size == 1) return first.take(9)
    val head = words[0]
    if (Regex("""[A-Z][A-Z0-9+]{1,5}|Fox""").matches(head)) return if (Regex("""\d{1,3}""").matches(words[1])) "$head ${words[1]}" else head
    return if (head.length in 4..9) head else words.joinToString("") { w -> if (w.all { it.isDigit() }) w else w[0].uppercase() }
}

/** Two by three, with the corners of a tube. A missing one is drawn: the title on the wash of its kind, like a paper sleeve. */
@Composable
fun Poster(card: Card, width: Dp, modifier: Modifier = Modifier) = Still(card, card.poster, width, width * 3 / 2, modifier)

/** Sixteen by nine: a still, a backdrop, a game. */
@Composable
fun Wide(card: Card, width: Dp, modifier: Modifier = Modifier) = Still(card, card.wide.ifEmpty { card.poster }, width, width * 9 / 16, modifier)

@Composable
private fun Still(card: Card, picture: String, width: Dp, height: Dp, modifier: Modifier) {
    val tones = look.tones
    val shape = RoundedCornerShape(look.space.tube)
    Box(modifier.size(width, height).clip(shape).background(toneOf(card.tone) ?: tones.bar(card.hue).wash).border(0.5.dp, tones.line, shape)) {
        var none by remember(picture) { mutableStateOf(picture.isEmpty()) }
        Art(picture, width, Modifier.fillMaxSize(), onNone = { none = true }) {
            if (none) Box(Modifier.fillMaxSize().padding(look.space.s12), Alignment.BottomStart) {
                Words(card.title, style = if (width < 116.dp) look.type.cell else look.type.head, lines = if (height > width) 5 else 3)
            }
        }
        val p = card.progress
        if (p != null && p.dur > 0) Passed((p.pos / p.dur).toFloat(), tones.ink1, Modifier.align(Alignment.BottomStart).fillMaxWidth().padding(look.space.s8))
    }
}

/** "#33413d", as the server measured it. */
internal fun toneOf(hex: String): Color? = hex.takeIf { it.length == 7 && it[0] == '#' }?.drop(1)?.toLongOrNull(16)?.let { Color(0xFF000000 or it) }

/** How much of something is over: a thin bar. */
@Composable
fun Passed(part: Float, color: Color, modifier: Modifier = Modifier, thick: Dp = 3.dp, /** What is still to come; on a row with focus it has to be seen on light. */ track: Color = look.tones.track) {
    Canvas(modifier.height(thick)) {
        val r = CornerRadius(size.height / 2)
        drawRoundRect(track, cornerRadius = r)
        if (part > 0) drawRoundRect(color, size = Size(maxOf(size.height, size.width * part.coerceAtMost(1f)), size.height), cornerRadius = r)
    }
}

enum class LampState { FREE, ON, ASKING, UNKNOWN }

/** The lamp is never color alone: free is a ring, on is a disc, asking is half of one. The words stand beside it. */
@Composable
fun Lamp(state: LampState, modifier: Modifier = Modifier, size: Dp = 12.dp, ink: Color = look.tones.ink2) {
    val red = look.tones.lamp
    Canvas(modifier.size(size)) {
        val r = this.size.width / 2
        val pen = r * 0.32f
        when (state) {
            LampState.FREE -> drawCircle(ink, r - pen, style = Stroke(pen))
            LampState.UNKNOWN -> drawCircle(ink, r - pen, style = Stroke(pen, pathEffect = androidx.compose.ui.graphics.PathEffect.dashPathEffect(floatArrayOf(r * 0.55f, r * 0.55f))))
            LampState.ON -> drawCircle(red, r * 0.88f)
            LampState.ASKING -> {
                drawCircle(red, r - pen, style = Stroke(pen))
                drawArc(red, -90f, 180f, true, Offset(r * 0.18f, r * 0.18f), Size(r * 1.64f, r * 1.64f))
            }
        }
    }
}
