package tallylamp.tv.logs

import android.app.ActivityManager
import android.app.Application
import android.app.ApplicationExitInfo
import android.content.Context
import android.os.Build
import android.util.Log
import androidx.annotation.RequiresApi
import java.io.File
import java.io.IOException
import java.time.LocalDateTime
import tallylamp.core.logs.Told
import tallylamp.tv.BuildConfig
import tallylamp.tv.box.TAG

/**
 * How the app ended the last time, when it was not somebody who ended it. A failure of its own is written down as it happens, and then Android ends the app as it would have done anyway. What
 * killed it from outside (too little memory, a picture that hung, a crash in the box's own code) Android remembers from version 11 on.
 */
class Ends(private val app: Application, private val dir: File) {
    private val left = File(dir, "ended.txt")
    private val looked = File(dir, "ended.seen")

    /** From the first moment on, and before anything else can fail. */
    fun watch() {
        val usual = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { t, e ->
            try {
                dir.mkdirs()
                left.writeText("A failure in ${Told.thread(t.name)} at ${LocalDateTime.now().format(Diary.TIME)}\nversion ${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})\n${Told.trace(e)}")
            } catch (no: Throwable) {
                Log.w(TAG, "how it ended is not written", no) // whatever comes of this, the app ends as it would have
            }
            usual?.uncaughtException(t, e)
        }
    }

    /** What nobody has been told yet, or null when it ended as it should. Not on the main thread. */
    fun last(): String? {
        val own = try {
            left.takeIf { it.exists() }?.readText()
        } catch (e: IOException) {
            null.also { Log.w(TAG, "how it ended cannot be read", e) }
        }
        val system = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) killed(own != null) else null
        return listOfNotNull(own, system).joinToString("\n").ifEmpty { null }
    }

    /** It was told, and is not told again. */
    fun told() {
        left.delete()
        try {
            looked.writeText("${System.currentTimeMillis()}")
        } catch (e: IOException) {
            Log.w(TAG, "what was told is not remembered", e)
        }
    }

    @RequiresApi(Build.VERSION_CODES.R)
    private fun killed(known: Boolean): String? {
        val since = try {
            looked.takeIf { it.exists() }?.readText()?.trim()?.toLongOrNull() ?: 0
        } catch (_: IOException) {
            0L
        }
        return app.getSystemService(ActivityManager::class.java).getHistoricalProcessExitReasons(null, 0, 8)
            // The one whose trace is here already is not said a second time.
            .filter { it.timestamp > since && it.processName == app.packageName && !(known && it.reason == ApplicationExitInfo.REASON_CRASH) }
            .mapNotNull { i -> why(i)?.let { "$it: importance ${i.importance}, ${i.rss / 1024} MB in memory, ${(System.currentTimeMillis() - i.timestamp) / 60_000} minutes ago\n${traceOf(i)}" } }.joinToString("\n").ifEmpty { null }
    }

    /** Only what somebody has not done by hand: Home, a swipe, an update and a box that is switched off are no news. */
    @RequiresApi(Build.VERSION_CODES.R)
    private fun why(i: ApplicationExitInfo): String? = when (i.reason) {
        ApplicationExitInfo.REASON_CRASH -> "The app crashed"
        ApplicationExitInfo.REASON_CRASH_NATIVE -> "The app crashed in system code"
        ApplicationExitInfo.REASON_ANR -> "The app stopped responding"
        ApplicationExitInfo.REASON_INITIALIZATION_FAILURE -> "The app didn't start"
        ApplicationExitInfo.REASON_EXCESSIVE_RESOURCE_USAGE -> "Android closed the app for using too much"
        // A television takes the memory of what nobody sees, and that is as it should be.
        ApplicationExitInfo.REASON_LOW_MEMORY -> if (i.importance <= ActivityManager.RunningAppProcessInfo.IMPORTANCE_VISIBLE) "The TV ran out of memory during playback" else null
        else -> null
    }

    /** Where the main thread stood, of one that did not answer. The rest of what the box wrote is nobody's business. */
    @RequiresApi(Build.VERSION_CODES.R)
    private fun traceOf(i: ApplicationExitInfo): String = if (i.reason != ApplicationExitInfo.REASON_ANR) "" else try {
        i.traceInputStream?.bufferedReader()?.useLines { all -> all.dropWhile { !it.startsWith("\"main\"") }.takeWhile { it.isNotBlank() }.map { it.trim() }.filter { it.startsWith("at ") || it.startsWith("native:") }.take(60).joinToString("\n") }.orEmpty()
    } catch (e: IOException) {
        "".also { Log.w(TAG, "the trace of the box cannot be read", e) }
    }

    companion object {
        fun dir(of: Context) = File(of.noBackupFilesDir, "tallylamp")
    }
}
