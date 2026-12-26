package tallylamp.tv.look

import androidx.compose.animation.core.AnimationSpec
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.tween
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.text.ExperimentalTextApi
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.tv.R

/**
 * What a page is drawn with: colors, type, sizes and movement, as this screen's settings have them. A page takes everything from [look] and writes no color and no size of a letter
 * of its own; distances are the steps of [Space].
 */
@Immutable
class Look(val tones: Tones, val type: Type, val space: Space, val move: Move) {
    companion object {
        fun of(s: Settings) = Look(
            Tones.of(s[All.Look.theme], s[All.Look.glass], s[All.Look.accent], s[All.Look.over]),
            Type.of(s[All.Look.text]),
            // A share of 960 by 540, which is what a TV app has whatever the television shows.
            Space(marginX = (960 * s[All.ThisTv.sides] / 100f).dp, marginY = (540 * s[All.ThisTv.ends] / 100f).dp),
            Move(still = s[All.Look.still]),
        )
    }
}

private val LocalLook = staticCompositionLocalOf { Look.of(Settings()) }

val look: Look
    @Composable @ReadOnlyComposable
    get() = LocalLook.current

@Composable
fun WithLook(settings: Settings, content: @Composable () -> Unit) {
    // Only what it is made of makes it anew: a new shape of the picture must not draw every page again.
    val parts = (All.Look.all + All.ThisTv.sides + All.ThisTv.ends).map { settings[it] }
    CompositionLocalProvider(LocalLook provides remember(parts) { Look.of(settings) }, content = content)
}

/** Distances, corners and the usual widths, in dp on 960 by 540: what is read from three meters away. */
@Immutable
class Space(marginX: Dp = 0.dp, marginY: Dp = 0.dp) {
    val s2 = 2.dp
    val s4 = 4.dp
    val s8 = 8.dp
    val s12 = 12.dp
    val s16 = 16.dp
    val s24 = 24.dp
    val s32 = 32.dp
    val s48 = 48.dp

    /** What a page keeps free at its sides and ends, with the margin somebody set for a television that cuts off its edges. */
    val gutterX = 32.dp + marginX
    val gutterY = 22.dp + marginY

    /** If it plays, it has the corners of a picture tube. */
    val tube = 9.dp
    val tubeSmall = 6.dp
    val tubeLarge = 14.dp

    /** Data has nearly square ones. */
    val cell = 2.dp
    val control = 7.dp
    val sheet = 14.dp

    val ring = 2.5.dp
    val ringGap = 2.dp

    val controlHeight = 36.dp
    val row = 48.dp
    val sheetWidth = 320.dp
    val rail = 56.dp
    val railWide = 200.dp

    /** The small picture in the corner of a page. */
    val pictureWidth = 312.dp
    val pictureHeight = 176.dp
}

/** Archivo in its widths: wide for names, narrow where space is tight. No text is smaller than 12 sp. */
@Immutable
class Type(
    val display: TextStyle,
    val title: TextStyle,
    val head: TextStyle,
    val body: TextStyle,
    val label: TextStyle,
    val cell: TextStyle,
    val small: TextStyle,
    /** Digits of a channel's number and of a PIN, a code to read across the room. */
    val digits: TextStyle,
) {
    companion object {
        fun of(size: Size): Type {
            val by = when (size) {
                Size.SMALL -> 0.92f
                Size.NORMAL -> 1f
                Size.LARGE -> 1.14f
            }
            fun style(sp: Float, line: Float, width: Float, weight: Int, tight: Boolean = false) = TextStyle(
                fontFamily = archivo(width, weight),
                fontWeight = FontWeight(weight),
                fontSize = maxOf(12f, sp * by).sp,
                lineHeight = maxOf(15f, line * by).sp,
                letterSpacing = if (tight) (-0.015).em else 0.em,
                fontFeatureSettings = "tnum", // a clock that ticks does not move what stands beside it
                lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
            )
            return Type(
                display = style(30f, 34f, 116f, 640, tight = true),
                title = style(26f, 30f, 112f, 620, tight = true),
                head = style(18f, 23f, 106f, 600),
                body = style(15f, 21f, 100f, 420),
                label = style(15f, 19f, 100f, 560),
                cell = style(13.5f, 17f, 84f, 520),
                small = style(12.5f, 16f, 92f, 460),
                digits = style(40f, 44f, 112f, 620),
            )
        }

        private val made = HashMap<Pair<Float, Int>, FontFamily>()

        @OptIn(ExperimentalTextApi::class)
        internal fun archivo(width: Float, weight: Int): FontFamily = made.getOrPut(width to weight) {
            FontFamily(Font(R.font.archivo, FontWeight(weight), variationSettings = FontVariation.Settings(FontVariation.weight(weight), FontVariation.width(width))))
        }
    }
}

/** Only places and transparency move. With "Less movement" nothing changes its place, and what fades does it at once. */
@Immutable
class Move(val still: Boolean = false) {
    fun <T> quick(): AnimationSpec<T> = if (still) snap() else tween(120, easing = EASE)
    fun <T> calm(): AnimationSpec<T> = if (still) snap() else tween(200, easing = EASE)

    /** How much larger a tile with focus is. */
    val lift = if (still) 1f else 1.04f

    private companion object {
        val EASE = CubicBezierEasing(0.2f, 0.8f, 0.2f, 1f)
    }
}
