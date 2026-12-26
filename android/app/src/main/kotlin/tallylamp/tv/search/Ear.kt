package tallylamp.tv.search

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext

/** Whatever turns speech into words. The box has one or none; a test has its own. */
interface Ear {
    /** [words] come while somebody speaks and once more, with last, when they are done; [no] says why there are none. */
    fun listen(ready: () -> Unit, level: (Float) -> Unit, words: (String, last: Boolean) -> Unit, no: (String) -> Unit)
    fun stop()
}

/** How this app gets one: null where the box has no speech service. */
internal var earOf: (Context) -> Ear? = { c -> if (SpeechRecognizer.isRecognitionAvailable(c)) BoxEar(c) else null }

/** The box's own speech service, which on an Android TV box is Google's. It hears through whatever microphone the box has, and that is the one in the remote. */
private class BoxEar(private val context: Context) : Ear {
    private var on: SpeechRecognizer? = null

    override fun listen(ready: () -> Unit, level: (Float) -> Unit, words: (String, last: Boolean) -> Unit, no: (String) -> Unit) {
        stop()
        val it = SpeechRecognizer.createSpeechRecognizer(context)
        on = it
        it.setRecognitionListener(object : RecognitionListener {
            override fun onReadyForSpeech(params: Bundle?) = ready()
            override fun onRmsChanged(rmsdB: Float) = level(((rmsdB + 2) / 12).coerceIn(0f, 1f))
            override fun onPartialResults(some: Bundle?) = said(some).let { w -> if (w.isNotEmpty()) words(w, false) }
            override fun onResults(all: Bundle?) = said(all).let { w -> if (w.isNotEmpty()) words(w, true) else no(NOTHING) }
            override fun onError(error: Int) = no(
                when (error) {
                    SpeechRecognizer.ERROR_NO_MATCH, SpeechRecognizer.ERROR_SPEECH_TIMEOUT -> NOTHING
                    SpeechRecognizer.ERROR_NETWORK, SpeechRecognizer.ERROR_NETWORK_TIMEOUT, SpeechRecognizer.ERROR_SERVER -> "The speech service of this box can't be reached. The letters work."
                    SpeechRecognizer.ERROR_AUDIO -> "This box gives no sound from a microphone. The letters work."
                    SpeechRecognizer.ERROR_INSUFFICIENT_PERMISSIONS -> MAY_NOT
                    SpeechRecognizer.ERROR_RECOGNIZER_BUSY -> "The microphone is busy. Try again in a moment."
                    else -> "The speech service of this box didn't work. The letters do."
                },
            )
            override fun onBeginningOfSpeech() = Unit
            override fun onEndOfSpeech() = Unit
            override fun onBufferReceived(buffer: ByteArray?) = Unit
            override fun onEvent(eventType: Int, params: Bundle?) = Unit
        })
        it.startListening(
            Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_WEB_SEARCH)
                .putExtra(RecognizerIntent.EXTRA_PARTIAL_RESULTS, true).putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 1).putExtra(RecognizerIntent.EXTRA_CALLING_PACKAGE, context.packageName),
        )
    }

    private fun said(b: Bundle?) = b?.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)?.firstOrNull().orEmpty()

    override fun stop() {
        on?.cancel()
        on?.destroy()
        on = null
    }
}

private const val NOTHING = "Nothing was heard. Press the microphone and speak."
private const val MAY_NOT = "Tallylamp may not use the microphone. The TV's settings, under Apps, allow it."

/** Listening as the page draws it. */
@Stable
class Listening internal constructor(private val ear: Ear?, private val may: () -> Boolean, private val ask: () -> Unit, private val onWords: (String, Boolean) -> Unit) {
    /** The box has something to listen with. */
    val can get() = ear != null
    var on by mutableStateOf(false)
        private set
    var ready by mutableStateOf(false)
        private set
    var level by mutableFloatStateOf(0f)
        private set
    var no by mutableStateOf("")
        private set

    fun toggle() = if (on) stop() else start()

    fun start() {
        if (ear == null || on) return
        no = ""
        if (!may()) return ask()
        on = true
        ready = false
        ear.listen({ ready = true }, { level = it }, { w, last ->
            onWords(w, last)
            if (last) stop()
        }) {
            stop()
            no = it
        }
    }

    internal fun answered(yes: Boolean) = if (yes) start() else no = MAY_NOT

    fun stop() {
        if (!on) return
        on = false
        level = 0f
        ear?.stop()
    }
}

/** [onWords]: what was heard so far, and whether that is all of it. The first time the system asks whether this app may listen. */
@Composable
fun rememberListening(onWords: (String, Boolean) -> Unit): Listening {
    val context = LocalContext.current
    val say by rememberUpdatedState(onWords)
    val held = remember { arrayOfNulls<Listening>(1) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { held[0]?.answered(it) }
    val it = remember {
        Listening(earOf(context), { context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED }, { ask.launch(Manifest.permission.RECORD_AUDIO) }) { w, last -> say(w, last) }.also { held[0] = it }
    }
    DisposableEffect(it) { onDispose { it.stop() } }
    return it
}
