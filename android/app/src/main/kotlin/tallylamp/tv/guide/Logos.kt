package tallylamp.tv.guide

import android.content.Context
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import coil3.request.ImageRequest
import coil3.request.allowHardware
import coil3.toBitmap
import tallylamp.tv.kit.Gallery

/** The logos of channels for what is drawn by hand. A row that has none yet is drawn with its name, and again when the logo is here. */
class Logos(private val app: Context, private val from: Gallery?, private val pixels: Int, private val arrived: () -> Unit) {
    private val here = object : LinkedHashMap<String, ImageBitmap>(64, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, ImageBitmap>) = size > MOST
    }
    private val asked = HashSet<String>()

    /** [ask]: false while a list runs past, for what nobody will have seen by the time it comes. */
    fun get(id: String, ask: Boolean): ImageBitmap? {
        if (id.isEmpty()) return null
        here[id]?.let { return it }
        if (ask && from != null && asked.add(id)) from.loader.enqueue(
            ImageRequest.Builder(app).data(from.at(id, pixels)).allowHardware(true).target(
                onSuccess = {
                    asked -= id
                    here[id] = it.toBitmap().asImageBitmap()
                    arrived()
                },
                // It stays asked: a logo the house does not have is not asked for with every frame.
            ).build(),
        )
        return null
    }

    private companion object {
        const val MOST = 400
    }
}
