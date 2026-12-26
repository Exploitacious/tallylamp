package tallylamp.player

import android.content.Context
import android.os.Handler
import android.os.Looper
import androidx.annotation.OptIn
import androidx.media3.common.Format
import androidx.media3.common.MimeTypes
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.audio.ChannelMixingAudioProcessor
import androidx.media3.common.audio.ChannelMixingMatrix
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ForwardingRenderer
import androidx.media3.exoplayer.Renderer
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.audio.DefaultAudioSink
import androidx.media3.exoplayer.audio.ForwardingAudioSink
import androidx.media3.exoplayer.mediacodec.MediaCodecSelector
import androidx.media3.exoplayer.text.TextOutput
import java.nio.ByteBuffer
import kotlin.math.pow

/** What can be turned while something plays. Written on the main thread, read on the player's. */
internal class Knobs {
    @Volatile var out = SoundOut.PASS
    @Volatile var speed = 1f
    @Volatile var soundOffsetUs = 0L
    @Volatile var wordsOffsetUs = 0L
    @Volatile var gain = 1f
    @Volatile var softwareFirst = false

    /** Sound that is handed on as it came plays at its own pace. */
    val passes get() = out == SoundOut.PASS && speed == 1f

    fun gainDb(db: Float) {
        gain = 10f.pow(db.coerceIn(-30f, 12f) / 20f)
    }
}

/** The library's renderers with our own way out for sound, words that can be shifted, and a say in which decoder comes first. */
@OptIn(UnstableApi::class)
internal class Renderers(context: Context, private val knobs: Knobs) : DefaultRenderersFactory(context) {
    init {
        // A chip that refuses to start is followed by the next decoder on the list by itself.
        setEnableDecoderFallback(true)
        setMediaCodecSelector { mime, secure, tunneling ->
            val all = MediaCodecSelector.DEFAULT.getDecoderInfos(mime, secure, tunneling)
            if (knobs.softwareFirst) all.sortedBy { if (it.softwareOnly) 0 else 1 } else all
        }
    }

    override fun buildAudioSink(context: Context, enableFloatOutput: Boolean, enableAudioOutputPlaybackParams: Boolean): AudioSink =
        Way(
            DefaultAudioSink.Builder(context)
                .setAudioProcessors(arrayOf(Stereo(knobs), Loudness(knobs)))
                .build(),
            knobs,
        )

    override fun buildTextRenderers(
        context: Context, output: TextOutput, outputLooper: Looper, extensionRendererMode: Int, out: ArrayList<Renderer>,
    ) {
        val made = ArrayList<Renderer>()
        super.buildTextRenderers(context, output, outputLooper, extensionRendererMode, made)
        made.mapTo(out) { Shifted(it, knobs) }
    }

    private class Shifted(under: Renderer, private val knobs: Knobs) : ForwardingRenderer(under) {
        override fun render(positionUs: Long, elapsedRealtimeUs: Long) = super.render(positionUs - knobs.wordsOffsetUs, elapsedRealtimeUs)
    }
}

/**
 * The way out for sound. It says no to passing on what may not be passed on, whatever the receiver takes, so
 * that a decoder is used; and it shifts sound against the picture. The picture follows the clock of the sound,
 * so a sound that is said to belong 200 ms later is heard 200 ms later. That needs no change to the
 * sound itself and works for Dolby on its way to a receiver.
 */
@OptIn(UnstableApi::class)
internal class Way(under: AudioSink, private val knobs: Knobs) : ForwardingAudioSink(under) {
    private var offsetUs = knobs.soundOffsetUs

    override fun supportsFormat(format: Format): Boolean = getFormatSupport(format) != AudioSink.SINK_FORMAT_UNSUPPORTED

    override fun getFormatSupport(format: Format): Int =
        if (format.sampleMimeType != MimeTypes.AUDIO_RAW && !knobs.passes) AudioSink.SINK_FORMAT_UNSUPPORTED else super.getFormatSupport(format)

    override fun handleBuffer(buffer: ByteBuffer, presentationTimeUs: Long, encodedAccessUnitCount: Int): Boolean {
        val now = knobs.soundOffsetUs
        if (now != offsetUs) {
            offsetUs = now
            // Small jumps would be taken for a sloppy sender and ignored.
            super.handleDiscontinuity()
        }
        return super.handleBuffer(buffer, presentationTimeUs + offsetUs, encodedAccessUnitCount)
    }
}

/** 5.1 and the like to two channels, by the same shares the server uses (internal/media/ff): voices as loud as the sides, no deep effects. */
@OptIn(UnstableApi::class)
internal class Stereo(private val knobs: Knobs, private val mixer: ChannelMixingAudioProcessor = ChannelMixingAudioProcessor()) : AudioProcessor by mixer {
    init {
        for (n in 1..8) mixer.putChannelMixingMatrix(asItIs(n))
    }

    // It is asked anew whenever a sound begins, and only then can the number of channels change.
    override fun configure(format: AudioProcessor.AudioFormat): AudioProcessor.AudioFormat {
        val two = knobs.out == SoundOut.STEREO
        for (n in 3..8) mixer.putChannelMixingMatrix(if (two) ChannelMixingMatrix(n, 2, shares(n)) else asItIs(n))
        return mixer.configure(format)
    }

    // "by" leaves out what a Java interface has a body for, and that body only throws.
    override fun flush(streamMetadata: AudioProcessor.StreamMetadata) = mixer.flush(streamMetadata)

    private fun asItIs(n: Int) = ChannelMixingMatrix(n, n, FloatArray(n * n) { if (it % (n + 1) == 0) 1f else 0f })
}

/** Left and right share of every channel, in Android's order: front left, front right, center, deep, back left, back right, side left, side right. */
internal fun shares(channels: Int): FloatArray {
    val left = floatArrayOf(.56f, 0f, .56f, 0f, .28f, 0f, .28f, 0f)
    val right = floatArrayOf(0f, .56f, .56f, 0f, 0f, .28f, 0f, .28f)
    if (channels == 5) { // without the deep one the backs move up
        return floatArrayOf(.56f, 0f, 0f, .56f, .56f, .56f, .28f, 0f, 0f, .28f)
    }
    if (channels == 4) return floatArrayOf(.7f, 0f, 0f, .7f, .35f, 0f, 0f, .35f)
    return FloatArray(channels * 2) { if (it % 2 == 0) left[it / 2] else right[it / 2] }
}

/** Louder or quieter. It stays in the way at all times, so that turning it takes effect at once, and copies when there is nothing to do. */
@OptIn(UnstableApi::class)
internal class Loudness(private val knobs: Knobs) : BaseAudioProcessor() {
    override fun onConfigure(format: AudioProcessor.AudioFormat): AudioProcessor.AudioFormat {
        if (format.encoding != C.ENCODING_PCM_16BIT) throw AudioProcessor.UnhandledAudioFormatException(format)
        return format
    }

    override fun queueInput(input: ByteBuffer) {
        if (!input.hasRemaining()) return // the library passes one and the same empty buffer round
        val out = replaceOutputBuffer(input.remaining())
        val gain = knobs.gain
        if (gain == 1f) out.put(input) else while (input.hasRemaining()) out.putShort(louder(input.short, gain))
        out.flip()
    }
}

/** What would be cut off is bent instead: loud places get dense, not harsh. */
internal fun louder(sample: Short, gain: Float): Short {
    val x = sample * gain
    val knee = 26000f
    val top = 32767f
    val size = kotlin.math.abs(x)
    if (size <= knee) return x.toInt().toShort()
    val over = (size - knee) / (top - knee)
    val bent = knee + (top - knee) * (over / (1 + over))
    return (if (x < 0) -bent else bent).toInt().toShort()
}
