package tallylamp.core.guide

/**
 * Which glass a logo stands on. The house says it of every logo it has looked at, and it looks at one when a screen has asked for its picture: so in a group nobody has opened before nobody knows it yet, and a dark logo on dark glass is an
 * empty plate. Until the house says it, this goes by the picture itself and by the same rule (internal/browse, plate).
 */
object Glass {
    const val LIGHT = "light"
    const val DARK = "dark"

    /** [pixels] of the picture, made small, as 0xAARRGGBB. What is seen through counts for nothing; a bright logo with its name in black letters is read by the letters. */
    fun of(pixels: IntArray): String {
        var n = 0
        var sum = 0.0
        var dark = 0
        var pale = 0
        for (p in pixels) {
            if (p ushr 24 < 128) continue
            val light = (0.299 * (p shr 16 and 255) + 0.587 * (p shr 8 and 255) + 0.114 * (p and 255)) / 255
            n++
            sum += light
            if (light < 0.2) dark++ else if (light > 0.8) pale++
        }
        return if (n > 0 && (sum / n < 0.42 || dark > n * 0.12 && dark > pale)) LIGHT else DARK
    }
}
