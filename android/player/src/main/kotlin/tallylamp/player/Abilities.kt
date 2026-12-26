package tallylamp.player

import android.content.Context
import android.content.pm.PackageManager
import android.hardware.display.DisplayManager
import android.media.MediaCodecInfo
import android.media.MediaCodecInfo.CodecProfileLevel
import android.media.MediaCodecList
import android.os.Build
import android.view.Display
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MimeTypes
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.audio.AudioCapabilities

/** What this box, its screen and its receiver can do, asked at this moment. The receiver's part changes when it is switched on. */
data class Abilities(
    /** Words for what can be seen: "h264", "avc10", "hevc", "hevc10", "av1", "vp9", "mpeg2", "vc1", "mpeg4", "dv". */
    val pictures: Set<String>,
    /** Sound that can be unpacked here: "aac", "mp2", "ac3"... */
    val unpacks: Set<String>,
    /** Sound the receiver takes as it comes: "ac3", "eac3", "atmos", "dts", "dtshd", "truehd". */
    val passes: Set<String>,
    /** Channels of plain sound that go out. */
    val channels: Int,
    val ranges: Set<Range>,
    /** The most lines a decoder keeps up with, and the most the screen has. */
    val tallest: Int,
    val lines: Int,
    val corner: Boolean,
    /**
     * It makes a smooth picture of interlaced video. Nothing in Android says so: the video chips of TV boxes do, and a decoder that is a program hands both
     * fields on in one picture, which shows as combs in everything that moves.
     */
    val weaves: Boolean,
) {
    /** Sound of this kind is heard, one way or the other. Taken with [SoundOut.PASS]; the other two leave [passes] out. */
    fun hears(codec: String, out: SoundOut = SoundOut.PASS) = codec in unpacks || out == SoundOut.PASS && codec in passes

    companion object {
        @Suppress("DEPRECATION") // what replaced both is for newer systems than the boxes we play on
        @OptIn(UnstableApi::class)
        fun of(context: Context): Abilities {
            val decoders = Decoder.all()
            val screen = checkNotNull(context.getSystemService(DisplayManager::class.java).getDisplay(Display.DEFAULT_DISPLAY)) { "a television without a screen" }
            val out = AudioCapabilities.getCapabilities(context, AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MOVIE).build(), null)
            val hdr = screen.hdrCapabilities?.supportedHdrTypes?.toSet().orEmpty()
            return Abilities(
                pictures = decoders.filter { it.mime.startsWith("video/") }.flatMapTo(sortedSetOf()) {
                    listOfNotNull(word(it.mime), "hevc10".takeIf { _ -> it.mime == MimeTypes.VIDEO_H265 && it.tenBit }, "avc10".takeIf { _ -> it.mime == MimeTypes.VIDEO_H264 && it.tenBit })
                },
                unpacks = decoders.filter { it.mime.startsWith("audio/") }.mapTo(sortedSetOf()) { word(it.mime) },
                passes = passed.filterValues { out.supportsEncoding(it) }.keys.toSortedSet(),
                channels = out.maxChannelCount,
                ranges = buildSet {
                    add(Range.SDR)
                    if (Display.HdrCapabilities.HDR_TYPE_HDR10 in hdr || Build.VERSION.SDK_INT >= 29 && Display.HdrCapabilities.HDR_TYPE_HDR10_PLUS in hdr) add(Range.HDR10)
                    if (Display.HdrCapabilities.HDR_TYPE_HLG in hdr) add(Range.HLG)
                    if (Display.HdrCapabilities.HDR_TYPE_DOLBY_VISION in hdr) add(Range.DOLBY_VISION)
                },
                tallest = if (decoders.any { it.hardware && it.mime == MimeTypes.VIDEO_H265 && (it.fpsAt2160 ?: 0) >= 50 }) 2160 else 1080,
                lines = screen.supportedModes.maxOf { it.physicalHeight },
                corner = context.packageManager.hasSystemFeature(PackageManager.FEATURE_PICTURE_IN_PICTURE),
                weaves = decoders.any { it.hardware && it.mime == MimeTypes.VIDEO_H264 },
            )
        }

        @get:OptIn(UnstableApi::class)
        val passed: Map<String, Int> = linkedMapOf(
            "ac3" to C.ENCODING_AC3, "eac3" to C.ENCODING_E_AC3, "atmos" to C.ENCODING_E_AC3_JOC, "ac4" to C.ENCODING_AC4,
            "dts" to C.ENCODING_DTS, "dtshd" to C.ENCODING_DTS_HD, "truehd" to C.ENCODING_DOLBY_TRUEHD,
        )
    }
}

/** One decoder of the box, for one kind of media. */
data class Decoder(
    val name: String,
    val mime: String,
    val hardware: Boolean,
    val width: Int?,
    val height: Int?,
    /** Pictures a second it promises at 1920x1080 and 3840x2160; null when it does not take that size. */
    val fpsAt1080: Int?,
    val fpsAt2160: Int?,
    val tenBit: Boolean,
    val most: Int,
    val tunneled: Boolean,
    val channels: Int?,
) {
    companion object {
        fun all(): List<Decoder> = MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.filter { !it.isEncoder }.flatMap { info ->
            info.supportedTypes.map { mime ->
                val c = info.getCapabilitiesForType(mime)
                val v = c.videoCapabilities
                Decoder(
                    name = info.name,
                    mime = mime.lowercase().let { if (it == "audio/mpeg-l2") "audio/mpeg-L2" else it },
                    hardware = hardware(info),
                    width = v?.supportedWidths?.upper,
                    height = v?.supportedHeights?.upper,
                    fpsAt1080 = v?.fps(1920, 1080),
                    fpsAt2160 = v?.fps(3840, 2160),
                    tenBit = c.profileLevels.any { mime.equals("video/hevc", true) && it.profile in tenBits || mime.equals("video/avc", true) && it.profile == CodecProfileLevel.AVCProfileHigh10 },
                    most = c.maxSupportedInstances,
                    tunneled = v != null && c.isFeatureSupported(MediaCodecInfo.CodecCapabilities.FEATURE_TunneledPlayback),
                    channels = c.audioCapabilities?.maxInputChannelCount,
                )
            }
        }

        private val tenBits = setOf(CodecProfileLevel.HEVCProfileMain10, CodecProfileLevel.HEVCProfileMain10HDR10, CodecProfileLevel.HEVCProfileMain10HDR10Plus)

        private fun hardware(info: MediaCodecInfo) =
            if (Build.VERSION.SDK_INT >= 29) info.isHardwareAccelerated
            else !info.name.startsWith("OMX.google.", true) && !info.name.startsWith("c2.android.", true)

        private fun MediaCodecInfo.VideoCapabilities.fps(w: Int, h: Int): Int? =
            if (isSizeSupported(w, h)) getSupportedFrameRatesFor(w, h).upper.toInt() else null
    }
}
