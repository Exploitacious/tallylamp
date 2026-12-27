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
            Space(marginX = (960 * s[All.ThisTv.sides] / 100f).dp, marginY = (540 * s[All.ThisTv.ends] / 100f).dp, grow = maxOf(1f, Type.scale(s[All.Look.text]))),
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
class Space(marginX: Dp = 0.dp, marginY: Dp = 0.dp, /** How much higher a line of words is than at the normal size: what holds words grows with it. */ grow: Float = 1f) {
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

    /** What a row or a list that scrolls keeps free around what can have the ring: it lies outside of its thing, and a list cuts what reaches over its ends. */
    val ringRoom = 5.dp

    val controlHeight = 36.dp * grow

    /** One line of a menu or a list, at the least. */
    val menuRow = 40.dp * grow

    /** One line of the settings, at the least. */
    val row = 48.dp * grow
    val sheetWidth = 320.dp
    val rail = 56.dp
    val railWide = 200.dp

    /** The small picture in the corner of a page. */
    val pictureWidth = 312.dp
    val pictureHeight = 176.dp
}

/**
 * The roles of type, and there are no others (docs/DESIGN.md, "Type"): every text takes one of them as it is, and no page gives one another size, width or weight (TypeRolesTest holds that).
 * Whatever is read has Archivo's normal width; names of pages are wide, headings a little, and what stands in a table is a little narrow. Nothing is smaller than [SMALLEST].
 */
@Immutable
class Type(
    /** The lead title, "Who's watching?", a code to read across the room in words. */
    val display: TextStyle,
    /** The name of a page, and of a dialog. */
    val title: TextStyle,
    /** A section, a shelf, a sheet. */
    val head: TextStyle,
    /** What a setting, an entry of a menu, a tile is called, and the menu at the side. */
    val label: TextStyle,
    /** What is chosen, beside its name. */
    val value: TextStyle,
    /** Sentences: what a setting does, what happened. */
    val body: TextStyle,
    /** A second line under a name. */
    val small: TextStyle,
    /** The cells of the guide, facts in a table, numbers of channels. */
    val cell: TextStyle,
    /** Digits of a channel's number, a PIN and a code, to read across the room. */
    val digits: TextStyle,
    /** Digits that are turned one by one, such as a time. */
    val digitsSmall: TextStyle,
    /** What stands on a button: [label], a little heavier. */
    val button: TextStyle,
) {
    companion object {
        /** No text is smaller, also with small words chosen. Only letters drawn inside a logo or an avatar are. */
        const val SMALLEST = 13.5f

        /** By what "Text size" makes every role larger or smaller. */
        fun scale(size: Size): Float = when (size) {
            Size.SMALL -> 0.94f
            Size.NORMAL -> 1f
            Size.LARGE -> 1.12f
        }

        fun of(size: Size): Type {
            val by = scale(size)
            fun style(sp: Float, line: Float, width: Float, weight: Int, tight: Boolean = false) = TextStyle(
                fontFamily = archivo(width, weight),
                fontWeight = FontWeight(weight),
                fontSize = maxOf(SMALLEST, sp * by).sp,
                lineHeight = maxOf(17f, line * by).sp,
                letterSpacing = if (tight) (-0.015).em else 0.em,
                fontFeatureSettings = "tnum", // a clock that ticks does not move what stands beside it
                lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
            )
            return Type(
                display = style(32f, 37f, 112f, 640, tight = true),
                title = style(25f, 30f, 108f, 620, tight = true),
                head = style(18f, 23f, 103f, 620),
                label = style(16f, 21f, 100f, 560),
                value = style(15f, 20f, 100f, 500),
                body = style(15f, 21f, 100f, 440),
                small = style(14f, 19f, 100f, 470),
                cell = style(14.5f, 18f, 90f, 520),
                digits = style(42f, 46f, 112f, 640),
                digitsSmall = style(32f, 36f, 110f, 620),
                button = style(16f, 21f, 100f, 590),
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
