package tallylamp.core.display

import kotlin.math.abs

/** A mode the screen offers, as Android tells it: [id] is what a window asks for. */
data class DisplayMode(val id: Int, val width: Int, val height: Int, val refresh: Float)

/** What the player knows of the video. [fps] is 0 when it does not say. */
data class VideoFormat(val width: Int, val height: Int, val fps: Float, val interlaced: Boolean = false)

private val STANDARD = floatArrayOf(24000f / 1001, 24f, 25f, 30000f / 1001, 30f, 50f, 60000f / 1001, 60f)

/** How far a player's reading of a rate may be off a standard one. */
private const val NEAR = 0.01f

/** Closer than this two rates are one. 59.94 and 60, or 23.976 and 24, are a tenth of a percent apart. */
private const val SAME = 0.0004f

private fun same(a: Float, b: Float) = abs(a - b) <= b * SAME

/**
 * The rate the screen should run for this video, in its standard form; 0 when nobody knows. Interlaced
 * video that reports frames (25, 29.97) is shown as fields: 50, 59.94.
 */
fun rateOf(video: VideoFormat): Float {
    var fps = video.fps
    if (fps <= 0f || fps.isNaN()) return 0f
    if (video.interlaced && fps <= 30.5f) fps *= 2
    val near = STANDARD.minBy { abs(it - fps) }
    return if (abs(near - fps) <= near * NEAR) near else fps
}

/** A screen at [refresh] shows [rate] evenly: the same rate, or each picture twice. */
fun fits(refresh: Float, rate: Float): Boolean = same(refresh, rate) || same(refresh, rate * 2)

/**
 * The mode for a video: [current] when it already fits or nothing fits better.
 *
 * The size stays [home]'s unless [resolution] asks for the video's own: then it is the smallest size that
 * holds the video and has the rate. 25, 29.97 and 30 go to their double where the screen has it, which
 * keeps the menus smooth; film rates go to themselves first.
 */
fun modeFor(
    modes: List<DisplayMode>,
    current: DisplayMode,
    home: DisplayMode,
    video: VideoFormat,
    resolution: Boolean,
): DisplayMode {
    val rate = rateOf(video)
    if (rate == 0f) return current
    val rates = if (rate > 24.5f && rate < 30.5f) floatArrayOf(rate * 2, rate) else floatArrayOf(rate, rate * 2)
    for ((width, height) in sizes(modes, home, video, resolution)) {
        if (current.width == width && current.height == height && fits(current.refresh, rate)) return current
        for (wanted in rates) {
            val mode = modes.firstOrNull { it.width == width && it.height == height && same(it.refresh, wanted) }
            if (mode != null) return mode
        }
    }
    return current
}

/** The sizes to look in, the best first; home's size is always the last resort. */
private fun sizes(modes: List<DisplayMode>, home: DisplayMode, video: VideoFormat, resolution: Boolean): List<Pair<Int, Int>> {
    val own = home.width to home.height
    if (!resolution || video.width <= 0 || video.height <= 0) return listOf(own)
    val all = modes.map { it.width to it.height }.distinct().sortedBy { it.first.toLong() * it.second }
    val holding = all.filter { it.first >= video.width && it.second >= video.height }
    return (holding.ifEmpty { listOfNotNull(all.lastOrNull()) } + own).distinct()
}
