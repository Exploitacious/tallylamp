package tallylamp.tv.launcher

import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.util.Log
import java.io.File
import java.io.FileNotFoundException
import java.io.IOException
import java.security.SecureRandom
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import okhttp3.OkHttpClient
import okhttp3.Request
import tallylamp.core.house.HouseClient
import tallylamp.core.launcher.Face
import tallylamp.core.launcher.Made
import tallylamp.core.launcher.Names
import tallylamp.core.launcher.Tile
import tallylamp.tv.box.TAG

private val dice = SecureRandom()

/** Sixteen bytes that nobody can guess. */
internal fun random() = ByteArray(16).also(dice::nextBytes)

/** The pictures of the tiles, which are files of ours under names that mean nothing. */
internal class Pictures(private val app: Context) {
    private val dir = TilePictures.dir(app)

    /** Drawn, and perhaps in no launcher yet. */
    private val new = HashSet<String>()

    /**
     * Draws what is new among [tiles], and keeps what is as it was. Of a house that has gone in the middle of it the pictures that did not come are drawn without, and tried again the next time. It
     * stops when nobody has a use for them any more ([wanted]).
     */
    suspend fun make(tiles: List<Tile>, had: Map<String, Made>, house: HouseClient, wanted: () -> Boolean): Map<String, Made> {
        val http = house.http.newBuilder().callTimeout(15, TimeUnit.SECONDS).build()
        val easel by lazy { Easel(app) }
        return buildMap {
            for (t in tiles) {
                currentCoroutineContext().ensureActive()
                if (!wanted()) return emptyMap()
                val old = had[t.key]?.takeIf { it.face == t.face && it.style == Easel.STYLE && File(dir, it.name).length() > 0 }
                val it = if (old?.whole == true) old else {
                    val art = Art(house, http)
                    val drawn = easel.draw(t.face, art::get)
                    if (old != null && !art.whole) old else keep(drawn)?.let { Made(it, t.face, art.whole, Easel.STYLE) }
                }
                if (it != null) put(t.key, it)
            }
        }
    }

    /** Its name, or null when the disk is full: a tile without a picture has its name under it all the same. */
    private fun keep(it: Bitmap): String? = try {
        dir.mkdirs()
        Names.picture(random()).also(new::add).also { name -> File(dir, name).outputStream().use { out -> it.compress(Bitmap.CompressFormat.JPEG, 94, out) } }
    } catch (e: IOException) {
        Log.w(TAG, "launcher: a picture is not kept", e)
        null
    }

    /** Whatever is not among [names] is needed by nobody any more. */
    fun only(names: Set<String>) = gone(dir.listFiles().orEmpty().filter { it.name !in names })

    /** The making is over. What was drawn for it and is not among [names] has come to nothing: somebody has gone in the middle of it. */
    fun settles(names: Set<String>) {
        gone(new.filter { it !in names }.map { File(dir, it) }.filter { it.exists() })
        new.clear()
    }

    private fun gone(files: List<File>) {
        for (f in files) if (!f.delete()) Log.w(TAG, "launcher: a picture is not deleted")
    }

    /** The house's pictures for one tile. */
    private class Art(private val house: HouseClient, private val http: OkHttpClient) {
        /** Every one that was asked for came, or the house has said that it has none. */
        var whole = true
            private set

        fun get(id: String, pixels: Int): Bitmap? = try {
            http.newCall(Request.Builder().url(house.image(id, pixels)).build()).execute().use { r ->
                if (r.code == 200) r.body.byteStream().use(BitmapFactory::decodeStream) else null.also { if (r.code >= 400) whole = false }
            }
        } catch (e: IOException) {
            whole = false
            Log.i(TAG, "launcher: a picture did not come: ${e.javaClass.simpleName}")
            null
        }
    }
}

/**
 * Hands the pictures to the launcher, which is another app. It gives out exactly the names that were told to the box, to be read and nothing else. It lists nothing, and a name with a way in it is
 * none. It may be the first thing of this app that runs, so it touches nothing but the one directory.
 */
class TilePictures : ContentProvider() {
    override fun onCreate() = true

    private fun file(uri: Uri): File? = Names.of(uri.encodedPath)?.let { File(dir(context!!), it) }?.takeIf { it.isFile }

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        if (mode != "r") throw FileNotFoundException("only to be read")
        return ParcelFileDescriptor.open(file(uri) ?: throw FileNotFoundException("no such picture"), ParcelFileDescriptor.MODE_READ_ONLY)
    }

    override fun getType(uri: Uri): String? = if (file(uri) != null) "image/jpeg" else null
    override fun query(uri: Uri, projection: Array<String>?, selection: String?, args: Array<String>?, order: String?): Cursor? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun update(uri: Uri, values: ContentValues?, selection: String?, args: Array<String>?) = 0
    override fun delete(uri: Uri, selection: String?, args: Array<String>?) = 0

    companion object {
        internal fun dir(app: Context) = File(app.noBackupFilesDir, "tiles")
        internal fun uri(app: Context, name: String): Uri = Uri.Builder().scheme("content").authority("${app.packageName}.tiles").appendPath(name).build()
    }
}
