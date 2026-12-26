package tallylamp.tv.guide

import android.view.Choreographer
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.drawscope.ContentDrawScope
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.node.DrawModifierNode
import androidx.compose.ui.node.ModifierNodeElement
import androidx.compose.ui.node.SemanticsModifierNode
import androidx.compose.ui.node.invalidateDraw
import androidx.compose.ui.node.invalidateSemantics
import androidx.compose.ui.semantics.SemanticsPropertyReceiver
import androidx.compose.ui.semantics.contentDescription

/**
 * The handle of something that is drawn by hand: a key moves a cursor and says [again], and the next frame is drawn. Nothing is composed or measured by it, so what a key costs is one drawing. While
 * something is on its way the drawing asks for the frames after it by itself, and when it rests there are none.
 */
class Drawn {
    internal var node: DrawnNode? = null

    /** How often it was drawn, for the tests that count what a key costs. */
    internal var times = 0L

    fun again() {
        node?.redraw()
    }
}

/**
 * Draws with [paint], which is told how many milliseconds have passed since the last frame of a movement and returns true while there is more to come. [says] is what somebody hears who cannot see it.
 */
fun Modifier.drawn(by: Drawn, says: () -> String = { "" }, paint: DrawScope.(millis: Long) -> Boolean): Modifier = this then DrawnElement(by, says, paint)

private data class DrawnElement(val by: Drawn, val says: () -> String, val paint: DrawScope.(Long) -> Boolean) : ModifierNodeElement<DrawnNode>() {
    override fun create() = DrawnNode(by, says, paint)
    override fun update(node: DrawnNode) = node.become(by, says, paint)
}

internal class DrawnNode(private var by: Drawn, private var says: () -> String, private var paint: DrawScope.(Long) -> Boolean) : Modifier.Node(), DrawModifierNode, SemanticsModifierNode {
    private var posted = false
    private var last = 0L

    /** Made once: a frame asks for no memory. */
    private val next = Choreographer.FrameCallback {
        posted = false
        if (isAttached) invalidateDraw()
    }

    override fun onAttach() {
        by.node = this
    }

    override fun onDetach() {
        if (by.node === this) by.node = null
        Choreographer.getInstance().removeFrameCallback(next)
        posted = false
    }

    fun become(by: Drawn, says: () -> String, paint: DrawScope.(Long) -> Boolean) {
        if (this.by !== by && this.by.node === this) this.by.node = null
        this.by = by
        this.says = says
        this.paint = paint
        by.node = this
        redraw()
    }

    fun redraw() {
        if (!isAttached) return
        invalidateDraw()
        invalidateSemantics()
    }

    override fun ContentDrawScope.draw() {
        by.times++
        val at = System.nanoTime()
        // The first frame of a movement is one frame long, whenever the last one was.
        val millis = if (last == 0L) 16 else ((at - last) / 1_000_000).coerceIn(1, 64)
        val more = paint(millis)
        last = if (more) at else 0
        if (more && !posted) {
            posted = true
            Choreographer.getInstance().postFrameCallback(next)
        }
        drawContent()
    }

    override fun SemanticsPropertyReceiver.applySemantics() {
        val it = says()
        if (it.isNotEmpty()) contentDescription = it
    }
}
