package tallylamp.tv.probe

import android.content.Context
import android.util.Log
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/** Everything that was measured: one JSON file, the same in the log, and a few lines for the screen. */
class Report(private val context: Context) {
    val json = JSONObject()
    val file: File = File(context.getExternalFilesDir(null) ?: context.filesDir, "probe.json")

    /** The same where adb may read it: since Android 11 the folder above is closed to it on some boxes. */
    @Suppress("DEPRECATION")
    val open: File? = context.externalMediaDirs.firstOrNull()?.also { it.mkdirs() }

    data class Row(val name: String, val state: State, val text: String)
    enum class State { RUNS, DONE, SKIPPED, FAILED }

    val rows = mutableStateListOf<Row>()
    val now = mutableStateOf("")

    /** For whoever looks at the screen, or at the log. */
    fun say(what: String) {
        now.value = what
        Log.i(TAG, what)
    }

    fun begin(name: String) {
        rows += Row(name, State.RUNS, "")
    }

    fun end(name: String, state: State, text: String, data: JSONObject) {
        data.put("state", state.name.lowercase())
        if (state != State.DONE) data.put("reason", text)
        json.put(name, data)
        val i = rows.indexOfLast { it.name == name }
        if (i >= 0) rows[i] = Row(name, state, text) else rows += Row(name, state, text)
        save()
        // The log takes 4,000 characters a line.
        data.toString().chunked(3500).forEachIndexed { n, part -> Log.i(TAG, "$name ${n + 1}: $part") }
    }

    fun save() {
        val part = File(file.path + ".part")
        part.writeText(json.toString(2))
        if (!part.renameTo(file)) Log.e(TAG, "could not write ${file.path}")
        open?.let { file.copyTo(File(it, file.name), overwrite = true) }
    }

    companion object {
        const val TAG = "TallylampProbe"
    }
}

/** The numbers people argue about: the middle, the one in twenty, and the worst. */
fun List<Long>.spread(): JSONObject {
    val s = sorted()
    if (s.isEmpty()) return JSONObject().put("n", 0)
    fun at(share: Double) = s[((s.size - 1) * share).toInt()]
    return JSONObject().put("n", s.size).put("p50", at(.5)).put("p95", at(.95)).put("p99", at(.99)).put("max", s.last())
}

fun List<Any?>.json() = JSONArray().also { a -> forEach { a.put(it) } }

/** Says why a measurement makes no sense here. It is not an error. */
class Skip(why: String) : Exception(why)
