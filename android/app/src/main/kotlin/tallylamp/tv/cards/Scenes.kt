package tallylamp.tv.cards

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import coil3.size.Precision
import tallylamp.core.browse.Board
import tallylamp.core.browse.Say
import tallylamp.core.wire.Card
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.LocalGallery
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Poster
import tallylamp.tv.look.look

/** Solid glass under the words, clear where the picture is. */
@Composable
internal fun BoxScope.WideArt(c: Card) {
    val glass = look.tones.glass1
    Box(
        Modifier.align(Alignment.CenterEnd).fillMaxHeight().width(560.dp).drawWithContent {
            drawContent()
            drawRect(Brush.horizontalGradient(0f to glass, 0.12f to glass.copy(alpha = 0.92f), 0.62f to Color.Transparent))
        },
    ) { Art(c.wide, 560.dp, Modifier.fillMaxSize()) }
}

/** The lead without wide art: one large ring on the wash of its bar, and in it what the thing has: the channel's plate, the poster, or the two sides of a game. */
@Composable
internal fun BoxScope.Scene(c: Card) {
    val lit = look.tones.bar(c.hue).lit
    Canvas(Modifier.fillMaxSize()) { drawCircle(lit, 232.dp.toPx(), Offset(size.width * 0.76f, size.height / 2), style = Stroke(60.dp.toPx())) }
    Box(Modifier.align(Alignment.CenterEnd).fillMaxHeight().width(420.dp), Alignment.Center) {
        val sides = if (c.kind == "event") Board.sides(c.title) else null
        when {
            sides != null -> Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
                for (s in listOf(sides.first, sides.second)) Plate(Say.team(s), "", "", "general", 128.dp)
            }
            c.poster.isNotEmpty() -> Poster(c.copy(progress = null), 158.dp)
            c.kind == "channel" || c.kind == "event" || c.kind == "program" -> Plate(if (c.kind == "program") c.sub.ifEmpty { c.title } else c.title, c.logo, c.plate, c.hue, 200.dp)
            else -> Poster(c.copy(progress = null), 158.dp)
        }
    }
}

/**
 * Only the colors of a picture, for one that would give something away: twelve dots across, and the screen makes them soft. (A blur is something only newer Androids than the Shield's can draw.)
 */
@Composable
fun SoftArt(id: String, modifier: Modifier = Modifier) {
    val from = LocalGallery.current ?: return
    val context = LocalContext.current
    val request = remember(id, from) { ImageRequest.Builder(context).data(from.at(id, 96)).size(12, 7).precision(Precision.EXACT).memoryCacheKey("soft/$id").build() }
    AsyncImage(request, null, from.loader, modifier, contentScale = ContentScale.Crop, filterQuality = FilterQuality.High)
}
