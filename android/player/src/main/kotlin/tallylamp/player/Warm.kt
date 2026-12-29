package tallylamp.player

import android.net.Uri
import android.os.SystemClock
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.TransferListener
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import java.io.ByteArrayInputStream
import java.io.IOException
import java.util.concurrent.ConcurrentHashMap
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * The first playlist of a channel and its first piece, fetched while the last channel still plays. The
 * server holds that playlist until there is a picture, which takes seconds, and one player can only have one
 * thing open; so the waiting is done here and the player is given the new channel when it can show it.
 *
 * What was fetched is handed over once, from memory. When anything goes wrong nothing is handed over: the player asks
 * for itself then, and its patience and its errors are the ones that count.
 */
internal class Warm(private val client: OkHttpClient) {
    private val shelf = ConcurrentHashMap<String, ByteArray>()

    class Marks(val playlistAt: Long, val pieceAt: Long)

    /** [begin] can change where the playlist says to begin, as the player's own reading of it will. */
    suspend fun fetch(url: String, begin: (String) -> String): Marks? {
        shelf.clear()
        val base = url.toHttpUrlOrNull() ?: return null
        try {
            val list = get(url)
            val text = list.toString(Charsets.UTF_8)
            val listAt = SystemClock.elapsedRealtime()
            shelf[url] = list
            if (Listing.isMain(text)) return Marks(listAt, -1)
            val piece = withContext(Dispatchers.Default) { Listing.read(begin(text)).opening() } ?: return Marks(listAt, -1)
            for (name in listOfNotNull(piece.map, piece.name)) {
                val at = base.resolve(name)?.toString() ?: return Marks(listAt, -1)
                shelf[at] = get(at)
            }
            return Marks(listAt, SystemClock.elapsedRealtime())
        } catch (e: CancellationException) {
            shelf.clear()
            throw e
        } catch (_: IOException) {
            shelf.clear() // not swallowed: the player asks for the same thing next and reports what it gets
            return null
        }
    }

    fun over(under: DataSource.Factory) = DataSource.Factory { Source(under.createDataSource()) }

    private suspend fun get(url: String): ByteArray = suspendCancellableCoroutine { go ->
        val call = client.newCall(Request.Builder().url(url).build())
        go.invokeOnCancellation { call.cancel() }
        call.enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) = go.resumeWithException(e)
            override fun onResponse(call: Call, response: Response) {
                try {
                    response.use {
                        if (!it.isSuccessful) throw IOException("answer ${it.code}")
                        go.resume(it.body.bytes())
                    }
                } catch (e: IOException) {
                    go.resumeWithException(e)
                }
            }
        })
    }

    /** Reads from the shelf what lies there, and everything else from where it always comes from. */
    @OptIn(UnstableApi::class)
    private inner class Source(private val under: DataSource) : DataSource {
        private var here: ByteArrayInputStream? = null
        private var uri: Uri? = null

        override fun open(spec: DataSpec): Long {
            val have = if (spec.httpMethod == DataSpec.HTTP_METHOD_GET) shelf.remove(spec.uri.toString()) else null
            if (have == null || spec.position > have.size) return under.open(spec)
            val from = spec.position.toInt()
            val length = if (spec.length == C.LENGTH_UNSET.toLong()) have.size - from else minOf(spec.length, (have.size - from).toLong()).toInt()
            uri = spec.uri
            here = ByteArrayInputStream(have, from, length)
            return length.toLong()
        }

        override fun read(buffer: ByteArray, offset: Int, length: Int): Int {
            val bytes = here ?: return under.read(buffer, offset, length)
            return if (length == 0) 0 else bytes.read(buffer, offset, length)
        }

        override fun getUri(): Uri? = uri ?: under.uri
        override fun getResponseHeaders(): Map<String, List<String>> = if (here != null) emptyMap() else under.responseHeaders
        override fun addTransferListener(listener: TransferListener) = under.addTransferListener(listener)

        override fun close() {
            if (here == null) return under.close()
            here = null
            uri = null
        }
    }
}
