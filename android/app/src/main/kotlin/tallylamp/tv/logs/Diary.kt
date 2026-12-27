package tallylamp.tv.logs

import android.util.Log
import java.io.File
import java.io.IOException
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.util.concurrent.Executors
import tallylamp.tv.box.TAG

/**
 * What the app writes down about itself, on the box: a line for whatever may one day explain why something did not work. It keeps the last of them and forgets the rest. Nobody is named in it, and
 * nothing that was watched ([tallylamp.core.logs.Told]).
 */
class Diary(private val dir: File) {
    private val pen = Executors.newSingleThreadExecutor { Thread(it, "diary").apply { isDaemon = true } }
    private val now = File(dir, "log.txt")
    private val before = File(dir, "log.old.txt")

    /** Written by one thread, one after the other: whoever has something to say does not wait for the disk. */
    fun note(words: String) {
        val line = "${LocalDateTime.now().format(TIME)}  $words\n"
        pen.execute {
            try {
                dir.mkdirs()
                if (now.length() > MOST) now.renameTo(before)
                now.appendText(line)
            } catch (e: IOException) {
                Log.w(TAG, "the log is not written", e) // a full disk is no reason for anything else to stop
            }
        }
    }

    /** All there is, the oldest first. Not on the main thread. */
    fun read(): String = try {
        pen.submit {}.get() // what was said a moment ago is on its way to the disk
        listOf(before, now).filter { it.exists() }.joinToString("") { it.readText() }
    } catch (e: IOException) {
        Log.w(TAG, "the log cannot be read", e)
        ""
    }

    companion object {
        private const val MOST = 96L shl 10
        val TIME: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss.SSS")
    }
}
