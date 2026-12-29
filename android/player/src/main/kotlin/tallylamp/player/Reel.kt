package tallylamp.player

import java.time.OffsetDateTime
import java.time.format.DateTimeParseException

/** One playlist as text: the pieces with their moments, without the ones a delta update leaves out. */
internal class Listing(val pieces: List<Piece>, val first: Long, val skipped: Int, val startsAt: Double?, val ended: Boolean, val target: Double) {
    data class Piece(val name: String, val seconds: Double, val map: String?, val moment: Double?)

    /** The piece that holds the place a player begins at, by the same rule the player library has. */
    fun opening(): Piece? {
        val total = pieces.sumOf { it.seconds }
        val at = startsAt ?: return if (ended) pieces.firstOrNull() else pieces.getOrNull((pieces.size - 3).coerceAtLeast(0))
        val from = if (at < 0) (total + at).coerceAtLeast(0.0) else at.coerceAtMost(total)
        var sum = 0.0
        for (p in pieces) {
            sum += p.seconds
            if (from < sum) return p
        }
        return pieces.lastOrNull()
    }

    /** The same as the player will have it. */
    fun window(reel: Reel): Window {
        var sum = 0.0
        val starts = DoubleArray(pieces.size) { i -> sum.also { sum += pieces[i].seconds } }
        return Window(first + skipped, starts, sum, reel)
    }

    companion object {
        fun isMain(text: String) = text.contains("#EXT-X-STREAM-INF")

        fun read(text: String): Listing {
            val pieces = ArrayList<Piece>()
            var first = 0L
            var skipped = 0
            var start: Double? = null
            var ended = false
            var target = 0.0
            var moment: Double? = null
            var seconds = 0.0
            var map: String? = null
            for (line in text.lineSequence()) {
                when {
                    line.startsWith("#EXTINF:") -> seconds = line.substring(8).substringBefore(',').toDoubleOrNull() ?: 0.0
                    line.startsWith("#EXT-X-PROGRAM-DATE-TIME:") -> moment = unix(line.substring(25))
                    line.startsWith("#EXT-X-DISCONTINUITY") && !line.startsWith("#EXT-X-DISCONTINUITY-") -> moment = null
                    line.startsWith("#EXT-X-MAP:") -> map = attribute(line, "URI")?.trim('"')
                    line.startsWith("#EXT-X-MEDIA-SEQUENCE:") -> first = line.substring(22).trim().toLongOrNull() ?: 0
                    line.startsWith("#EXT-X-SKIP:") -> skipped = attribute(line, "SKIPPED-SEGMENTS")?.toIntOrNull() ?: 0
                    line.startsWith("#EXT-X-START:") -> start = attribute(line, "TIME-OFFSET")?.toDoubleOrNull()
                    line.startsWith("#EXT-X-TARGETDURATION:") -> target = line.substring(22).trim().toDoubleOrNull() ?: 0.0
                    line.startsWith("#EXT-X-ENDLIST") -> ended = true
                    line.isNotBlank() && !line.startsWith("#") -> {
                        pieces += Piece(line.trim(), seconds, map, moment)
                        moment = moment?.plus(seconds)
                        seconds = 0.0
                    }
                }
            }
            return Listing(pieces, first, skipped, start, ended, target)
        }

        /** Where a player shall begin is said in the playlist, so that its first request is for the right piece. */
        fun beginAt(text: String, seconds: Double): String {
            val tag = "#EXT-X-START:TIME-OFFSET=${"%.3f".format(java.util.Locale.ROOT, seconds)},PRECISE=YES"
            val lines = text.lines().filterNot { it.startsWith("#EXT-X-START:") }
            return (lines.take(1) + tag + lines.drop(1)).joinToString("\n")
        }

        /**
         * The library puts its whole list at the date of the first piece it reads. A piece it has loaded already moves in time when that date is
         * from the other side of a break: when an old stretch leaves the window, and with every delta update after one. It then
         * waits for ever for a picture hours ahead. Without dates it counts by the numbers of the pieces, which is right; the dates are kept in [Reel].
         */
        fun withoutMoments(text: String): String =
            text.lineSequence().filterNot { it.startsWith("#EXT-X-PROGRAM-DATE-TIME:") }.joinToString("\n")

        private fun unix(s: String): Double? = try {
            OffsetDateTime.parse(s.trim()).toInstant().toEpochMilli() / 1000.0
        } catch (_: DateTimeParseException) {
            null // a playlist of somebody else's: it plays, and its places are counted in seconds
        }

        private fun attribute(line: String, name: String): String? {
            var rest = line.substringAfter(':')
            while (rest.isNotEmpty()) {
                val key = rest.substringBefore('=')
                rest = rest.substringAfter('=', "")
                val quoted = rest.startsWith("\"")
                val end = if (quoted) rest.indexOf('"', 1) + 1 else rest.indexOf(',').let { if (it < 0) rest.length else it }
                if (quoted && end == 0) return null
                val value = rest.substring(0, end)
                if (key.trim() == name) return value
                rest = rest.substring(end).removePrefix(",")
            }
            return null
        }
    }
}

/**
 * Which moment each piece of a channel shows. The reel can hold stretches of separate visits with hours
 * between them, and the player library only keeps the date of the first piece; a delta update repeats
 * the dates of the last ones only. So they are kept here, by the number of the piece, which never changes.
 */
internal class Reel {
    private val moments = HashMap<Long, Double>()

    @Synchronized
    fun take(l: Listing) {
        l.pieces.forEachIndexed { i, p -> p.moment?.let { moments[l.first + l.skipped + i] = it } }
        // What has left the window is not asked for again. A look now and then is enough.
        if (moments.size > 2 * (l.pieces.size + l.skipped) + 64) moments.keys.removeAll { it < l.first }
    }

    @Synchronized
    fun moment(piece: Long): Double? = moments[piece]

}

/** The window of pieces the player has at this moment. Places in it are seconds from its beginning. */
internal class Window(private val first: Long, private val starts: DoubleArray, private val end: Double, private val reel: Reel) {
    val length get() = end

    /** The moment that is shown at a place, or null when this is no channel. */
    fun moment(place: Double): Double? {
        if (starts.isEmpty()) return null
        val i = floor(place)
        return reel.moment(first + i)?.plus(place - starts[i])
    }

    /**
     * The place that shows a moment. Two stretches can overlap by a few seconds, as a provider sends some that has been; the
     * later one counts. What is not here, before the first, after the last or between two stretches, is null; with [nearest] it is
     * where the next stretch begins, or the end.
     */
    fun place(moment: Double, nearest: Boolean = false): Double? {
        for (i in starts.indices.reversed()) {
            val from = reel.moment(first + i) ?: continue
            if (from > moment) continue
            val length = (starts.getOrNull(i + 1) ?: end) - starts[i]
            if (moment - from <= length + SLACK) return starts[i] + minOf(moment - from, length)
            return if (nearest) starts[i] + length else null
        }
        return if (reel.moment(first) == null || !nearest && reel.moment(first)!! - moment > SLACK) null else 0.0
    }

    /** How long the newest piece is. */
    val last: Double get() = if (starts.isEmpty()) 0.0 else end - starts.last()

    private companion object {
        /** Nobody notices, and clocks are not better than that. */
        const val SLACK = 1.0
    }

    private fun floor(place: Double): Int {
        val i = starts.binarySearch(place)
        return (if (i >= 0) i else -i - 2).coerceIn(0, starts.lastIndex)
    }
}
