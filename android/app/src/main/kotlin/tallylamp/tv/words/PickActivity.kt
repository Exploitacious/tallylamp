package tallylamp.tv.words

import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.provider.OpenableColumns
import android.util.Log
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import tallylamp.tv.MainActivity
import tallylamp.tv.box.TAG
import tallylamp.tv.box.tv
import tallylamp.tv.kit.Notices

/**
 * Asks whatever app of the box chooses files for one, and hands it to [WordsDesk]. It has nothing to see of its own, and is gone when there is an answer. Meanwhile the picture waits, as it does under
 * every other app, and is there again at its place after that.
 */
class PickActivity : ComponentActivity() {
    private val picks = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { it.data?.data?.takeIf { _ -> it.resultCode == RESULT_OK }?.let(::take) ?: over() }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState != null) return // it was made anew under the other app, whose answer still comes
        try {
            val all = who(this)
            val stubs = all.filter { it.packageName in STUBS }.toTypedArray()
            val real = all.filter { it.packageName !in STUBS }
            // The box would offer the one that is none beside the others.
            picks.launch(if (real.size == 1) ask().setComponent(real[0]) else Intent.createChooser(ask(), "Choose the subtitles with").putExtra(Intent.EXTRA_EXCLUDE_COMPONENTS, stubs))
        } catch (_: ActivityNotFoundException) {
            tv.notices.say("There is no app on this TV that chooses files. Send it from a phone.", Notices.Kind.WARN)
            over()
        } catch (e: SecurityException) {
            Log.i(TAG, "the app that chooses files does not open for this one", e)
            tv.notices.say("The app that chooses files did not open. Send it from a phone.", Notices.Kind.WARN)
            over()
        }
    }

    private fun take(from: Uri) {
        val box = tv
        box.scope.launch {
            val name = nameOf(from)
            val data = withContext(Dispatchers.IO) {
                try {
                    contentResolver.openInputStream(from)?.use { file ->
                        // No more than that of whatever somebody has pressed: a film would not fit into the memory of the box.
                        val out = java.io.ByteArrayOutputStream()
                        val piece = ByteArray(64 shl 10)
                        while (out.size() <= MOST) out.write(piece, 0, file.read(piece).also { if (it < 0) return@use out.toByteArray() })
                        out.toByteArray()
                    }
                } catch (e: IOException) {
                    null.also { Log.i(TAG, "a file that was chosen cannot be read", e) }
                } catch (e: RuntimeException) { // it may not be read, or the app it is in has failed over the question and hands that on to whoever asked
                    null.also { Log.i(TAG, "a file that was chosen may not be read", e) }
                }
            }
            over()
            val no = when {
                data == null -> "That file can't be read."
                data.size > MOST -> "That file is too large for subtitles. 5 MB is the most."
                else -> box.words.file(name, data)?.say
            }
            if (no != null) box.notices.say(no, Notices.Kind.WARN) else box.sheets.close(WordsDesk.FROM_FILE)
        }
    }

    private suspend fun nameOf(from: Uri): String = withContext(Dispatchers.IO) {
        val said = try {
            contentResolver.query(from, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { if (it.moveToFirst()) it.getString(0) else null }
        } catch (e: RuntimeException) { // what another app fails at comes out here, as whatever it was
            null.also { Log.i(TAG, "a file that was chosen does not say its name", e) }
        }
        said ?: from.lastPathSegment.orEmpty().substringAfterLast('/')
    }

    /** Back to the picture. */
    private fun over() {
        startActivity(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        finish()
    }

    companion object {
        /** As large as a file of subtitles may be for the house. */
        private const val MOST = 5 shl 20

        /** Hardly any app knows what kind of file an .srt is, so it is asked for any. */
        private fun ask() = Intent(Intent.ACTION_GET_CONTENT).setType("*/*").addCategory(Intent.CATEGORY_OPENABLE)

        /** What Android TV has in that place only says that there is nothing. */
        private val STUBS = setOf("com.google.android.tv.frameworkpackagestubs", "com.android.tv.frameworkpackagestubs")

        private fun who(context: Context) = context.packageManager.queryIntentActivities(ask(), 0).map { ComponentName(it.activityInfo.packageName, it.activityInfo.name) }

        /** Whether anything here chooses files. */
        fun can(context: Context): Boolean = who(context).any { it.packageName !in STUBS }
    }
}
