package tallylamp.core.house

import java.io.File
import java.io.IOException
import java.security.MessageDigest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.runInterruptible
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import tallylamp.core.wire.AppOffer
import tallylamp.core.wire.Boot

/** What the house says about the app that asks. */
sealed interface AppNews {
    data object Current : AppNews

    /** There is a newer one. [must]: this one is too old for the house, and goes on only after the update. */
    data class Newer(val app: AppOffer, val must: Boolean) : AppNews

    /** This one is too old, and the house has no newer one to give. */
    data object TooOld : AppNews

    companion object {
        /** [mine] is the version code of this app. */
        fun of(boot: Boot, mine: Long): AppNews {
            val must = mine < boot.oldestApp
            val app = boot.app
            return when {
                app != null && app.versionCode > mine -> Newer(app, must)
                must -> TooOld
                else -> Current
            }
        }
    }
}

/** What came is not what the house had promised: broken off, or something else. */
class NotThatApp(why: String) : IOException(why)

/**
 * Fetches the app the house offers to [to]. The file is there only when all of it is and its hash is the one that was promised, so nobody installs half of it. [far] says how
 * much there is, from 0 to 1.
 */
suspend fun fetchApp(http: OkHttpClient, at: HttpUrl, app: AppOffer, to: File, far: (Float) -> Unit): File = withContext(Dispatchers.IO) {
    if (to.exists() && to.length() == app.size && hashOf(to) == app.sha256.lowercase()) return@withContext to // from the last time
    val part = File(to.path + ".part")
    try {
        val call = http.newCall(Request.Builder().url(at).build())
        val hash = MessageDigest.getInstance("SHA-256")
        runInterruptible { call.execute() }.use { answer ->
            if (!answer.isSuccessful) throw IOException("the server answers ${answer.code}")
            val from = answer.body.byteStream()
            part.outputStream().use { out ->
                val some = ByteArray(64 * 1024)
                var had = 0L
                while (true) {
                    ensureActive()
                    val n = from.read(some)
                    if (n < 0) break
                    had += n
                    if (had > app.size) throw NotThatApp("more than ${app.size} bytes came")
                    out.write(some, 0, n)
                    hash.update(some, 0, n)
                    far(had.toFloat() / app.size)
                }
                if (had != app.size) throw NotThatApp("$had of ${app.size} bytes came")
            }
        }
        if (hex(hash.digest()) != app.sha256.lowercase()) throw NotThatApp("its hash is another one")
        if (!part.renameTo(to)) throw IOException("the file cannot be renamed")
        to
    } finally {
        part.delete()
    }
}

private fun hashOf(file: File): String {
    val hash = MessageDigest.getInstance("SHA-256")
    file.inputStream().use { from ->
        val some = ByteArray(64 * 1024)
        while (true) {
            val n = from.read(some)
            if (n < 0) break
            hash.update(some, 0, n)
        }
    }
    return hex(hash.digest())
}

private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }
