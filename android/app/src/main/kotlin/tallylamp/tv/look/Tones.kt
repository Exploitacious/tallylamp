package tallylamp.tv.look

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import tallylamp.core.settings.Accent
import tallylamp.core.settings.Glass
import tallylamp.core.settings.SeeThrough
import tallylamp.core.settings.Theme

/** The three of one bar: [mark] for icons and small blocks, [wash] for cells and tiles without a picture, [lit] for the same a little brighter. */
@Immutable
class Bar(val mark: Color, val wash: Color, val lit: Color)

/** Every color the app is drawn with, by what it is for (docs/DESIGN.md, "Color"; web/src/styles/tokens.css has the same). Pages use these and nothing else. */
@Immutable
class Tones(
    /** The glass, from the page up to what is pressed. */
    val glass0: Color,
    val glass1: Color,
    val glass2: Color,
    val glass3: Color,
    val glass4: Color,
    val line: Color,
    val lineStrong: Color,
    val ink1: Color,
    val ink2: Color,
    val ink3: Color,
    /** The button that matters most, the ring around what has focus, and the words on such a button. */
    val focus: Color,
    val onFocus: Color,
    /** On the air, recording, the line of now. Nothing else is red. */
    val lamp: Color,
    val onLamp: Color,
    val warn: Color,
    private val bars: Map<String, Bar>,
    val plateLight: Color,
    val plateDark: Color,
    val plateLightInk: Color,
    val plateDarkInk: Color,
    /** Over the picture: always dark, whatever the theme. How much of the picture shows through is a person's choice, and under words there is more of it ([under]). */
    val over: Color,
    val overSoft: Color,
    val overInk: Color,
    val overInk2: Color,
    val track: Color,
    val trackHere: Color,
    val veil: Color,
    val cardField: Color,
    val cardDisc: Color,
    val cardWire: Color,
) {
    /** What kind of program it is, by the name the server gives it (model.Hue). One it has learned since is neutral. */
    fun bar(hue: String): Bar = bars[hue] ?: bars.getValue("general")

    /** In the order of a test card. */
    val allBars: List<Bar> get() = ORDER.map(::bar)

    /** What is added under words that lie on [glass] over the picture, so that they are read on a white one; clear where the glass is dark enough by itself. */
    fun under(glass: Color = over): Color = glass.copy(alpha = if (glass.alpha < READS) 1 - (1 - READS) / (1 - glass.alpha) else 0f)

    companion object {
        /** How much of the dark it takes under the quietest words, and under the ring in the palest color, for both to be seen on white. */
        private const val READS = 0.8f

        private val ORDER = listOf("general", "kids", "docs", "sport", "film", "news", "music")
        private val HUES = mapOf("kids" to 95.0, "docs" to 205.0, "sport" to 150.0, "film" to 335.0, "news" to 255.0, "music" to 295.0)

        fun of(theme: Theme = Theme.EVENING, glass: Glass = Glass.TUBE, accent: Accent = Accent.LIGHT, over: SeeThrough = SeeThrough.LITTLE): Tones {
            val hue = when (glass) {
                Glass.TUBE -> 195.0
                Glass.NIGHT -> 255.0
                Glass.PLUM -> 325.0
                Glass.WOOD -> 65.0
                Glass.STONE -> 195.0
            }
            val tint = when (glass) {
                Glass.STONE -> 0.0
                Glass.TUBE -> 1.0
                else -> 1.3 // the eye takes the tube's own color for gray sooner than the others
            }
            fun g(light: Double, chroma: Double, alpha: Double = 1.0) = oklch(light, chroma * tint, hue, alpha)
            val black = theme == Theme.BLACK
            val g2 = if (black) g(0.245, 0.015) else g(0.305, 0.016)
            val g3 = if (black) g(0.3, 0.016) else g(0.36, 0.017)
            val ink = g(0.965, 0.008)
            val focus = when (accent) {
                Accent.LIGHT -> ink
                Accent.PINK -> oklch(0.82, 0.12, 355.0)
                Accent.PURPLE -> oklch(0.8, 0.12, 310.0)
                Accent.INDIGO -> oklch(0.78, 0.11, 280.0)
                Accent.BLUE -> oklch(0.8, 0.11, 250.0)
                Accent.CYAN -> oklch(0.84, 0.11, 215.0)
                Accent.TEAL -> oklch(0.83, 0.11, 185.0)
                Accent.GREEN -> oklch(0.83, 0.14, 150.0)
                Accent.LIME -> oklch(0.87, 0.16, 125.0)
                Accent.YELLOW -> oklch(0.89, 0.14, 100.0)
                Accent.AMBER -> oklch(0.85, 0.13, 78.0)
            }
            val solid = when (over) {
                SeeThrough.NONE -> 1.0
                SeeThrough.LITTLE -> 0.88
                SeeThrough.HALF -> 0.72
                SeeThrough.MOST -> 0.55
            }
            return Tones(
                glass0 = if (black) Color.Black else g(0.225, 0.014),
                glass1 = if (black) g(0.2, 0.013) else g(0.262, 0.015),
                glass2 = g2,
                glass3 = g3,
                glass4 = if (black) g(0.36, 0.017) else g(0.42, 0.018),
                line = g(0.96, 0.01, 0.1),
                lineStrong = g(0.96, 0.01, 0.22),
                ink1 = ink,
                ink2 = g(0.8, 0.012),
                ink3 = g(0.68, 0.012),
                focus = focus,
                onFocus = g(0.2, 0.014),
                lamp = oklch(0.66, 0.21, 27.0),
                onLamp = g(0.16, 0.012),
                warn = oklch(0.8, 0.13, 75.0),
                bars = mapOf("general" to Bar(g(0.8, 0.012), g2, g3)) + HUES.mapValues { (_, h) -> Bar(oklch(0.8, 0.12, h), oklch(0.335, 0.045, h), oklch(0.39, 0.052, h)) },
                plateLight = oklch(0.93, 0.008, 195.0),
                plateDark = oklch(0.265, 0.015, 195.0),
                plateLightInk = oklch(0.23, 0.02, 195.0),
                plateDarkInk = oklch(0.965, 0.008, 195.0),
                over = g(0.2, 0.013, solid),
                overSoft = g(0.16, 0.012, 0.5),
                overInk = ink,
                overInk2 = g(0.84, 0.01),
                track = g(0.96, 0.01, 0.24),
                trackHere = g(0.96, 0.01, 0.42),
                veil = g(0.12, 0.01, 0.6),
                cardField = g(0.262, 0.015),
                cardDisc = g(0.19, 0.013),
                cardWire = g(0.96, 0.01, 0.2),
            )
        }
    }
}
