package tallylamp.tv.play

import android.content.Context
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import tallylamp.core.wire.Caps
import tallylamp.player.Abilities
import tallylamp.player.Range
import tallylamp.player.SoundOut

/**
 * What this box says it can do, for every request to play (docs/API.md, "A player that opens files"). It takes films as the files they are and channels as they came; what it says no to here
 * the server converts, and the rest stays as it is.
 */
fun capsOf(a: Abilities, out: SoundOut): Caps = Caps(
    nativeHls = false,
    mse = false,
    hevc = "hevc" in a.pictures,
    hevc10 = "hevc10" in a.pictures,
    av1 = "av1" in a.pictures,
    ac3 = a.hears("ac3", out),
    eac3 = a.hears("eac3", out),
    hdr = Range.HDR10 in a.ranges,
    maxHeight = a.lines,
    dv = Range.DOLBY_VISION in a.ranges && "dv" in a.pictures,
    channels = if (out == SoundOut.STEREO) 2 else a.channels,
    tallest = a.tallest,
    mkv = true,
    dts = a.hears("dts", out),
    truehd = a.hears("truehd", out),
    pictures = true, // the player draws them itself
    codecs = listOf("mpeg2", "vc1", "vp9", "mpeg4").filter { it in a.pictures },
    ts = true,
    interlaced = a.weaves,
    avc10 = "avc10" in a.pictures,
    mp2 = "mp2" in a.unpacks,
)

/**
 * The same, asked of the box when it is needed and kept: going through its decoders takes a tenth of a second, which is a lot between a press and a picture. It is asked anew when
 * a receiver is switched on or goes away, because half of the answer is the receiver's.
 */
class Probe(private val context: Context) {
    @Volatile
    private var known: Abilities? = null

    init {
        context.getSystemService(AudioManager::class.java).registerAudioDeviceCallback(object : AudioDeviceCallback() {
            override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>?) = forget()
            override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>?) = forget()
        }, null)
    }

    /** Also after the television has changed: another one shows other things. */
    fun forget() {
        known = null
    }

    suspend fun abilities(): Abilities = known ?: withContext(Dispatchers.Default) { Abilities.of(context) }.also { known = it }

    suspend fun caps(out: SoundOut): Caps = capsOf(abilities(), out)
}
