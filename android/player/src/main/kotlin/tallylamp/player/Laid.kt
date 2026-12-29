package tallylamp.player

import androidx.annotation.MainThread
import androidx.annotation.OptIn
import androidx.media3.common.Format
import androidx.media3.common.text.Cue
import androidx.media3.common.util.UnstableApi
import androidx.media3.extractor.text.DefaultSubtitleParserFactory
import androidx.media3.extractor.text.SubtitleParser
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request

/** Something that stands from one moment to another, in microseconds. */
internal data class Stands<T>(val from: Long, val to: Long, val what: T)

/** What stands at a moment. [all] in the order in which it begins; the library has cut what overlaps into pieces that do not. */
internal fun <T> List<Stands<T>>.at(us: Long): T? {
    val i = binarySearchBy(us) { it.from }.let { if (it >= 0) it else -it - 2 }
    return getOrNull(i)?.takeIf { us < it.to }?.what
}

/**
 * Words that lie beside the picture, each in a file of its own ([Beside]). The library would have to open the film anew for every one that is added, taken away or moved; here they are read by
 * themselves and drawn by the place the film is at, so the picture never notices, and one that does not come stops nothing.
 */
@OptIn(UnstableApi::class)
@MainThread
internal class Laid(private val http: OkHttpClient, private val scope: CoroutineScope, /** Which there are has changed, or what is known of one of them. */ private val changed: () -> Unit) {
    private class One(val of: Beside) {
        var lines: List<Stands<List<Cue>>>? = null
        var lost = false
        var job: Job? = null
    }

    private var all = emptyList<One>()

    /** The one that is read along, by the id of its track. */
    var on: String? = null
        private set
    private var said: List<Cue>? = null

    val tracks: List<Track> get() = all.map { trackOf(it.of).copy(chosen = idOf(it.of) == on, playable = !it.lost) }

    /** These are there from now on. What was read of the ones that stay is kept, and one that was changed says what it said before until the new one is here. */
    fun lay(list: List<Beside>) {
        if (list == all.map { it.of }) return
        val had = all
        all = list.map { b -> had.firstOrNull { it.of == b } ?: One(b).also { new -> new.lines = had.firstOrNull { it.of.id == b.id }?.lines } }
        had.filter { it !in all }.forEach { it.job?.cancel() }
        if (all.none { idOf(it.of) == on }) on = null
        reads()
        changed()
    }

    fun choose(id: String?) {
        if (id == on) return
        on = id
        said = null
        reads()
        changed()
    }

    /** One that did not come is asked for again when somebody wants it once more. */
    fun again(id: String) {
        val it = all.firstOrNull { idOf(it.of) == id && it.lost } ?: return
        it.lost = false
        changed()
    }

    private fun reads() {
        val it = all.firstOrNull { idOf(it.of) == on } ?: return
        if (it.job?.isActive == true || it.lost || it.job != null && it.lines != null) return
        it.job = scope.launch {
            for (wait in WAITS) {
                delay(wait)
                it.lines = read(it.of) ?: continue
                said = null
                return@launch
            }
            it.lost = true
            changed()
        }
    }

    private suspend fun read(b: Beside): List<Stands<List<Cue>>>? = withContext(Dispatchers.IO) {
        try {
            http.newCall(Request.Builder().url(b.url).build()).execute().use { r ->
                if (!r.isSuccessful) return@use null
                val text = r.body.bytes()
                val out = ArrayList<Stands<List<Cue>>>()
                DefaultSubtitleParserFactory().create(Format.Builder().setSampleMimeType(b.mime).build()).parse(text, SubtitleParser.OutputOptions.allCues()) {
                    out += Stands(it.startTimeUs, it.endTimeUs, it.cues)
                }
                out.sortBy { it.from }
                out
            }
        } catch (_: IOException) {
            null // the network: it is asked again
        } catch (e: RuntimeException) {
            android.util.Log.w("TallylampPlayer", "subtitles that are none", e) // the library's parsers throw what they like
            emptyList()
        }
    }

    /** What to draw at a place, or null when that is what is drawn already. */
    fun look(us: Long): List<Cue>? {
        val it = all.firstOrNull { idOf(it.of) == on } ?: return null
        val now = it.lines.orEmpty().at(us).orEmpty()
        if (now === said || now.isEmpty() && said?.isEmpty() == true) return null
        said = now
        return now
    }

    companion object {
        private val WAITS = longArrayOf(0, 1000, 3000)
        fun idOf(b: Beside) = "beside:${b.id.ifEmpty { b.url }}"
        fun trackOf(b: Beside) = Track(idOf(b), Track.Kind.SUBTITLES, Tongues.key(b.lang), b.name, word(b.mime), forced = b.forced, described = b.hearing, beside = true)
    }
}
