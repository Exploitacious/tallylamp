package tallylamp.tv.kit

import android.graphics.BlurMaskFilter
import android.graphics.Paint
import android.graphics.PorterDuff
import android.graphics.PorterDuffXfermode
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.unit.dp
import tallylamp.tv.look.look

/** The dark that goes under words on see-through glass over the picture ([tallylamp.tv.look.Tones.under]). Null where they lie on something solid, and where nothing has to be added. */
val LocalUnder = staticCompositionLocalOf<Color?> { null }

/** [content] lies on [glass] over the picture: its words, its lit row and its ring get the dark they need to be seen on a white one. */
@Composable
fun SeeThroughGlass(glass: Color = look.tones.over, content: @Composable () -> Unit) =
    CompositionLocalProvider(LocalUnder provides look.tones.under(glass).takeIf { it.alpha > 0f }, content = content)

/**
 * Puts [color] under words from [left] to [right] and [top] to [bottom], soft at its edges so that it is no box that looks chosen. It goes under what is drawn there: a button or a lit row with a fill of its own
 * covers it, and only glass that lets the picture through grows darker. [side]: how far it reaches beyond them to the left and the right.
 */
internal fun DrawScope.under(color: Color, left: Float, top: Float, right: Float, bottom: Float, side: Float = 9.dp.toPx()) {
    if (color.alpha <= 0f || right <= left) return
    val blur = 7.dp.toPx()
    if (soft != blur) {
        soft = blur
        shade.maskFilter = BlurMaskFilter(blur, BlurMaskFilter.Blur.NORMAL)
    }
    shade.color = color.toArgb()
    val more = 2.dp.toPx() // half as dark at its edge: lines below each other join without a band between them
    drawIntoCanvas { it.nativeCanvas.drawRoundRect(left - side, top - more, right + side, bottom + more, blur, blur, shade) }
}

/** Made once, and used by what draws, which is one thread: a frame of a list that runs past asks for nothing. */
private val shade by lazy { Paint(Paint.ANTI_ALIAS_FLAG).apply { xfermode = PorterDuffXfermode(PorterDuff.Mode.DST_OVER) } }
private var soft = 0f
