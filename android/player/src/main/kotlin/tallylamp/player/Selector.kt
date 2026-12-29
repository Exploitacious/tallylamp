package tallylamp.player

import android.content.Context
import android.media.MediaFormat
import android.util.Pair
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.MimeTypes
import androidx.media3.common.TrackGroup
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.RendererCapabilities
import androidx.media3.exoplayer.trackselection.DefaultTrackSelector
import androidx.media3.exoplayer.trackselection.ExoTrackSelection

/** The library asks which tracks to play, on its own thread and before it fetches anything; [Choice] answers. */
@OptIn(UnstableApi::class)
internal class Selector(context: Context) : DefaultTrackSelector(context) {
    @Volatile var wishes = Wishes()
    @Volatile var sound: Pick? = null
    @Volatile var words: Pick? = null
    @Volatile var wordsOff = false
    @Volatile var picture: Pick? = null

    /** Kinds of captions that are known to speak. It is told by [Turn] and not the moment one is heard. */
    @Volatile var spoke: Set<String> = emptySet()

    /** What lies beside the picture is chosen with the rest, and the library knows nothing of it: [onBeside] is told which it is, on the player's own thread. */
    @Volatile var beside: List<Track> = emptyList()
    var onBeside: (String?) -> Unit = {}

    /** The sound is let go of for a moment, so that it begins anew with another way out. */
    @Volatile var mute = false

    init {
        // After a switch of the screen's rate the receiver says anew what it takes. Without this the sound stays what it was while
        // the receiver was away: plain channels, until the next channel (androidx/media issue 2258).
        parameters = buildUponParameters()
            .setAllowInvalidateSelectionsOnRendererCapabilitiesChange(true)
            .setExceedRendererCapabilitiesIfNecessary(true)
            .setTunnelingEnabled(false)
            .build()
    }

    fun again() = invalidate(null)

    override fun selectAudioTrack(
        mapped: MappedTrackInfo, support: Array<Array<IntArray>>, mixed: IntArray, params: Parameters,
    ): Pair<ExoTrackSelection.Definition, Int>? {
        if (mute) return null
        val all = tracks(mapped, support, C.TRACK_TYPE_AUDIO)
        return all.definition(Choice.sound(all.map { it.track }, wishes, sound))
    }

    override fun selectTextTrack(
        mapped: MappedTrackInfo, support: Array<Array<IntArray>>, params: Parameters, selectedAudioLanguage: String?,
    ): Pair<ExoTrackSelection.Definition, Int>? {
        val all = tracks(mapped, support, C.TRACK_TYPE_TEXT)
        val it = Choice.words(all.map { it.track } + beside, wishes, selectedAudioLanguage.orEmpty(), words, wordsOff)
        onBeside(it?.takeIf { t -> t.beside }?.id)
        return all.definition(it)
    }

    override fun selectVideoTrack(
        mapped: MappedTrackInfo, support: Array<Array<IntArray>>, mixed: IntArray, params: Parameters, selectedAudioLanguage: String?,
    ): Pair<ExoTrackSelection.Definition, Int>? {
        val wanted = picture ?: return super.selectVideoTrack(mapped, support, mixed, params, selectedAudioLanguage)
        val all = tracks(mapped, support, C.TRACK_TYPE_VIDEO)
        return all.definition(all.map { it.track }.firstOrNull { it.id == wanted.id && it.playable })
            ?: super.selectVideoTrack(mapped, support, mixed, params, selectedAudioLanguage)
    }

    private class Found(val renderer: Int, val group: TrackGroup, val index: Int, val track: Track)

    private fun tracks(mapped: MappedTrackInfo, support: Array<Array<IntArray>>, type: Int): List<Found> = buildList {
        for (r in 0 until mapped.rendererCount) if (mapped.getRendererType(r) == type) {
            val groups = mapped.getTrackGroups(r)
            for (g in 0 until groups.length) for (t in 0 until groups[g].length) {
                val can = RendererCapabilities.getFormatSupport(support[r][g][t])
                add(Found(r, groups[g], t, trackOf(groups[g], t, can == C.FORMAT_HANDLED, false, spoke)))
            }
        }
    }

    private fun List<Found>.definition(t: Track?): Pair<ExoTrackSelection.Definition, Int>? =
        firstOrNull { it.track === t }?.let { Pair(ExoTrackSelection.Definition(it.group, it.index), it.renderer) }
}

@OptIn(UnstableApi::class)
internal fun trackOf(group: TrackGroup, index: Int, playable: Boolean, chosen: Boolean, heard: Set<String>): Track {
    val f = group.getFormat(index)
    // Subtitles that were unpacked while loading say in "codecs" what they were.
    val mime = if (f.sampleMimeType == MimeTypes.APPLICATION_MEDIA3_CUES) f.codecs?.substringBefore(' ') else f.sampleMimeType
    return Track(
        id = "${group.type}:${group.id}:$index",
        kind = when {
            group.type == C.TRACK_TYPE_VIDEO -> Track.Kind.PICTURE
            group.type == C.TRACK_TYPE_AUDIO -> Track.Kind.SOUND
            mime == MimeTypes.APPLICATION_CEA608 || mime == MimeTypes.APPLICATION_CEA708 || mime == MimeTypes.APPLICATION_MP4CEA608 -> Track.Kind.CAPTIONS
            mime == MimeTypes.APPLICATION_PGS || mime == MimeTypes.APPLICATION_DVBSUBS || mime == MimeTypes.APPLICATION_VOBSUB -> Track.Kind.SUBTITLE_PICTURES
            else -> Track.Kind.SUBTITLES
        },
        lang = Tongues.key(f.language),
        name = f.label.orEmpty(),
        codec = word(mime),
        channels = f.channelCount.coerceAtLeast(0),
        height = f.height.coerceAtLeast(0),
        forced = f.selectionFlags and C.SELECTION_FLAG_FORCED != 0,
        described = f.roleFlags and (C.ROLE_FLAG_DESCRIBES_VIDEO or C.ROLE_FLAG_DESCRIBES_MUSIC_AND_SOUND) != 0,
        first = f.selectionFlags and C.SELECTION_FLAG_DEFAULT != 0,
        chosen = chosen,
        playable = playable,
        silent = (mime == MimeTypes.APPLICATION_CEA608 || mime == MimeTypes.APPLICATION_CEA708) && mime !in heard,
    )
}

/** "ac3" for audio/ac3: the words the server uses where it has one (model.Track.Codec). */
@OptIn(UnstableApi::class)
internal fun word(mime: String?): String = when (mime) {
    null -> ""
    MimeTypes.VIDEO_H264 -> "h264"
    MimeTypes.VIDEO_H265 -> "hevc"
    MimeTypes.VIDEO_AV1 -> "av1"
    MimeTypes.VIDEO_VP9 -> "vp9"
    MimeTypes.VIDEO_MP4V -> "mpeg4"
    MimeTypes.VIDEO_VC1 -> "vc1"
    MimeTypes.VIDEO_DOLBY_VISION -> "dv"
    MimeTypes.AUDIO_AAC -> "aac"
    MimeTypes.AUDIO_AC3 -> "ac3"
    MimeTypes.AUDIO_E_AC3, MimeTypes.AUDIO_E_AC3_JOC -> "eac3"
    MimeTypes.AUDIO_DTS -> "dts"
    MimeTypes.AUDIO_DTS_HD, MimeTypes.AUDIO_DTS_EXPRESS -> "dtshd"
    MimeTypes.AUDIO_TRUEHD -> "truehd"
    MimeTypes.AUDIO_MPEG -> "mp3"
    MimeTypes.AUDIO_MPEG_L2 -> "mp2"
    MimeTypes.APPLICATION_SUBRIP -> "srt"
    MimeTypes.TEXT_VTT -> "vtt"
    MimeTypes.TEXT_SSA -> "ass"
    MimeTypes.APPLICATION_PGS -> "pgs"
    MimeTypes.APPLICATION_DVBSUBS -> "dvb"
    MimeTypes.APPLICATION_VOBSUB -> "vobsub"
    MimeTypes.APPLICATION_CEA608, MimeTypes.APPLICATION_MP4CEA608 -> "cea608"
    MimeTypes.APPLICATION_CEA708 -> "cea708"
    else -> mime.substringAfter('/').removePrefix("x-")
}

/** The picture as it comes out of the decoder, which is what the library will call its size: without its edges, and turned. */
@OptIn(UnstableApi::class)
internal fun proportionsOf(f: Format, out: MediaFormat?): Proportions {
    fun edge(name: String) = out?.takeIf { it.containsKey(name) }?.getInteger(name)
    val left = edge("crop-left")
    val right = edge("crop-right")
    val top = edge("crop-top")
    val bottom = edge("crop-bottom")
    val cut = left != null && right != null && top != null && bottom != null
    val w = if (cut) right!! - left!! + 1 else edge(MediaFormat.KEY_WIDTH) ?: f.width
    val h = if (cut) bottom!! - top!! + 1 else edge(MediaFormat.KEY_HEIGHT) ?: f.height
    return if (f.rotationDegrees == 90 || f.rotationDegrees == 270) Proportions(h, w, 1 / f.pixelWidthHeightRatio) else Proportions(w, h, f.pixelWidthHeightRatio)
}

@OptIn(UnstableApi::class)
internal fun rangeOf(f: Format): Range = when {
    f.sampleMimeType == MimeTypes.VIDEO_DOLBY_VISION -> Range.DOLBY_VISION
    f.colorInfo?.colorTransfer == C.COLOR_TRANSFER_ST2084 -> Range.HDR10
    f.colorInfo?.colorTransfer == C.COLOR_TRANSFER_HLG -> Range.HLG
    else -> Range.SDR
}
