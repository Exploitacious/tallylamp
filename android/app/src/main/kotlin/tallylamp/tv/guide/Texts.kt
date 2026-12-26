package tallylamp.tv.guide

import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import java.util.IdentityHashMap

/**
 * Words that were laid out once are drawn again as they are, for as long as they are in sight. Laying out is the one thing in the grid that costs time, so it is counted, and a frame can be allowed only
 * so many ([allow]): what is left over is drawn a frame later, which nobody sees while a list runs past.
 */
class Texts(private val measurer: TextMeasurer, private val most: Int = 600) {
    /** One kind of words: how they are set, and in how many lines. */
    class Kind(val style: TextStyle, val lines: Int = 1) {
        // Two of them, and the older one is let go of when the newer one is full: what is in sight moves over by being drawn, and nothing has to be sorted.
        internal var young = IdentityHashMap<Any, Entry>()
        internal var old = IdentityHashMap<Any, Entry>()
    }

    internal class Entry(val text: String, val width: Int, val laid: TextLayoutResult)

    private var left = Int.MAX_VALUE

    /** Some words had to wait for the next frame. */
    var owes = false
        private set

    /** How many were laid out so far, for the tests. */
    var made = 0L
        private set

    fun allow(n: Int) {
        left = n
        owes = false
    }

    /** [of]: whose words they are, the very object, such as a program of the guide. Null when they are not there yet. */
    fun get(of: Any, kind: Kind, text: String, width: Int): TextLayoutResult? {
        if (text.isEmpty() || width <= 0) return null
        val had = kind.young[of] ?: kind.old[of]?.also { keep(kind, of, it) }
        if (had != null && had.width == width && had.text == text) return had.laid
        if (left <= 0) {
            owes = true
            return had?.laid
        }
        left--
        made++
        val laid = measurer.measure(AnnotatedString(text), kind.style, TextOverflow.Ellipsis, softWrap = kind.lines > 1, maxLines = kind.lines, constraints = Constraints(maxWidth = width), skipCache = true)
        keep(kind, of, Entry(text, width, laid))
        return laid
    }

    /** What was laid out of it before, however wide. */
    fun had(of: Any, kind: Kind): TextLayoutResult? = (kind.young[of] ?: kind.old[of])?.laid

    private fun keep(kind: Kind, of: Any, it: Entry) {
        if (kind.young.size >= most) {
            kind.old = kind.young
            kind.young = IdentityHashMap()
        }
        kind.young[of] = it
    }
}
