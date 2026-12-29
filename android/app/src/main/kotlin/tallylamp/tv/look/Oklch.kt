package tallylamp.tv.look

import androidx.compose.ui.graphics.Color
import kotlin.math.cos
import kotlin.math.pow
import kotlin.math.sin

/**
 * A color as docs/DESIGN.md names it: how light it is (0 to 1), how much color it has, and which (degrees). Two of the same lightness look equally light, whatever their
 * hue, so a room of another color keeps every contrast it was designed with.
 */
internal fun oklch(light: Double, chroma: Double, hue: Double, alpha: Double = 1.0): Color {
    // What a screen cannot show has a little less color, and stays as light as it was.
    var c = chroma
    while (true) {
        val rgb = linear(light, c, hue)
        if (c <= 0.0 || rgb.all { it > -0.0005 && it < 1.0005 }) return Color(gamma(rgb[0]), gamma(rgb[1]), gamma(rgb[2]), alpha.toFloat())
        c = maxOf(0.0, c - 0.004)
    }
}

private fun linear(light: Double, chroma: Double, hue: Double): DoubleArray {
    val h = Math.toRadians(hue)
    val a = chroma * cos(h)
    val b = chroma * sin(h)
    val l = (light + 0.3963377774 * a + 0.2158037573 * b).pow(3)
    val m = (light - 0.1055613458 * a - 0.0638541728 * b).pow(3)
    val s = (light - 0.0894841775 * a - 1.2914855480 * b).pow(3)
    return doubleArrayOf(
        4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
        -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
        -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s,
    )
}

private fun gamma(v: Double): Float = v.coerceIn(0.0, 1.0).let { if (it <= 0.0031308) 12.92 * it else 1.055 * it.pow(1 / 2.4) - 0.055 }.toFloat()
