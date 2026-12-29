package tallylamp.player

import android.net.Uri
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.DataReader
import androidx.media3.common.Format
import androidx.media3.common.MimeTypes
import androidx.media3.common.util.ParsableByteArray
import androidx.media3.common.util.TimestampAdjuster
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.analytics.PlayerId
import androidx.media3.exoplayer.hls.BundledHlsMediaChunkExtractor
import androidx.media3.exoplayer.hls.DefaultHlsExtractorFactory
import androidx.media3.exoplayer.hls.HlsExtractorFactory
import androidx.media3.exoplayer.hls.HlsMediaChunkExtractor
import androidx.media3.extractor.ExtractorInput
import androidx.media3.extractor.ExtractorOutput
import androidx.media3.extractor.SeekMap
import androidx.media3.extractor.TrackOutput
import androidx.media3.extractor.text.DefaultSubtitleParserFactory
import androidx.media3.extractor.text.SubtitleParser
import androidx.media3.extractor.ts.DefaultTsPayloadReaderFactory
import androidx.media3.extractor.ts.TsExtractor
import java.util.concurrent.ConcurrentHashMap

/**
 * How the pieces of a playlist are opened. Three things the library does not do by itself:
 *
 * A picture without IDR frames is allowed to begin at an I frame. The server marks where to begin with a
 * packet that has no payload, which the library skips, so without this such a channel would never start.
 *
 * Captions (CEA-608 and 708) lie inside the picture, and somebody has to say that they may be there. A
 * transport stream can say so itself; when it does not, and always in fragments, both kinds are announced
 * here. [heard] then tells which of them have ever said something, so that nobody is offered an empty one.
 *
 * Subtitles that are pages of teletext are read ([TeletextReader]).
 */
@OptIn(UnstableApi::class)
internal class PieceReaders(private val heard: Heard) : HlsExtractorFactory {
    private var parsers: SubtitleParser.Factory = DefaultSubtitleParserFactory()
    private var parsing = true
    private val usual = DefaultHlsExtractorFactory(FLAGS, true)

    override fun createExtractor(
        uri: Uri, format: Format, muxedCaptionFormats: List<Format>?, timestampAdjuster: TimestampAdjuster,
        responseHeaders: Map<String, List<String>>, sniffingExtractorInput: ExtractorInput, playerId: PlayerId,
    ): HlsMediaChunkExtractor {
        val made = if (muxedCaptionFormats == null && isTransportStream(sniffingExtractorInput)) {
            // Handing the list over the usual way would make the library ignore what the stream says itself.
            BundledHlsMediaChunkExtractor(
                TsExtractor(
                    TsExtractor.MODE_HLS,
                    if (parsing) 0 else TsExtractor.FLAG_EMIT_RAW_SUBTITLE_DATA,
                    if (parsing) TeletextReader.Parsers(parsers) else SubtitleParser.Factory.UNSUPPORTED,
                    timestampAdjuster,
                    TeletextReader.Factory(DefaultTsPayloadReaderFactory(FLAGS or DefaultTsPayloadReaderFactory.FLAG_IGNORE_SPLICE_INFO_STREAM, CAPTIONS)),
                    TsExtractor.DEFAULT_TIMESTAMP_SEARCH_BYTES,
                ),
                format, timestampAdjuster,
            )
        } else {
            usual.createExtractor(uri, format, muxedCaptionFormats ?: CAPTIONS, timestampAdjuster, responseHeaders, sniffingExtractorInput, playerId)
        }
        return Listening(made, heard)
    }

    private fun isTransportStream(input: ExtractorInput): Boolean {
        input.resetPeekPosition()
        val head = ByteArray(1)
        val got = input.peekFully(head, 0, 1, true)
        input.resetPeekPosition()
        return got && head[0] == TsExtractor.TS_SYNC_BYTE.toByte()
    }

    override fun setSubtitleParserFactory(factory: SubtitleParser.Factory): HlsExtractorFactory {
        parsers = factory
        usual.setSubtitleParserFactory(factory)
        return this
    }

    @Deprecated("the library's own name for it")
    override fun experimentalParseSubtitlesDuringExtraction(during: Boolean): HlsExtractorFactory {
        parsing = during
        @Suppress("DEPRECATION")
        usual.experimentalParseSubtitlesDuringExtraction(during)
        return this
    }

    override fun getOutputTextFormat(sourceFormat: Format): Format = usual.getOutputTextFormat(sourceFormat)

    companion object {
        const val FLAGS = DefaultTsPayloadReaderFactory.FLAG_ALLOW_NON_IDR_KEYFRAMES

        val CAPTIONS: List<Format> = listOf(
            Format.Builder().setId("cc1").setSampleMimeType(MimeTypes.APPLICATION_CEA608).setAccessibilityChannel(1).build(),
            Format.Builder().setId("s1").setSampleMimeType(MimeTypes.APPLICATION_CEA708).setAccessibilityChannel(1).build(),
        )
    }
}

/** Which kinds of captions have carried anything. Written while loading, read by whoever draws a list. */
internal class Heard {
    private val seen = ConcurrentHashMap.newKeySet<String>()
    val all: Set<String> get() = seen.toSet()

    /** [cc] is triplets: a byte that says whose the other two are, and those. */
    fun listen(mime: String, cc: ByteArray, from: Int, length: Int) {
        if (mime !in seen && says(mime == MimeTypes.APPLICATION_CEA708, cc, from, length)) seen += mime
    }

    fun forget() = seen.clear()

    companion object {
        /** Whether there is more in it than filling. 608 pads with zeros under a parity bit, 708 with packets that are not valid. */
        fun says(newer: Boolean, cc: ByteArray, from: Int, length: Int): Boolean {
            var i = from
            while (i + 2 < from + length) {
                val valid = cc[i].toInt() and 4 != 0
                val type = cc[i].toInt() and 3
                if (valid && newer == (type >= 2) && ((cc[i + 1].toInt() or cc[i + 2].toInt()) and 0x7F) != 0) return true
                i += 3
            }
            return false
        }
    }
}

@OptIn(UnstableApi::class)
private class Listening(private val under: HlsMediaChunkExtractor, private val heard: Heard) : HlsMediaChunkExtractor by under {
    override fun init(extractorOutput: ExtractorOutput) = under.init(object : ExtractorOutput {
        override fun track(id: Int, type: Int): TrackOutput =
            extractorOutput.track(id, type).let { if (type == C.TRACK_TYPE_TEXT) Ear(it) else it }

        override fun endTracks() = extractorOutput.endTracks()
        override fun seekMap(seekMap: SeekMap) = extractorOutput.seekMap(seekMap)
    })

    override fun recreate(): HlsMediaChunkExtractor = Listening(under.recreate(), heard)

    private inner class Ear(private val out: TrackOutput) : TrackOutput {
        private var mime: String? = null

        override fun format(format: Format) {
            mime = format.sampleMimeType?.takeIf { it == MimeTypes.APPLICATION_CEA608 || it == MimeTypes.APPLICATION_CEA708 }
            out.format(format)
        }

        override fun durationUs(durationUs: Long) = out.durationUs(durationUs)

        override fun sampleData(data: ParsableByteArray, length: Int, sampleDataPart: Int) {
            mime?.let { heard.listen(it, data.data, data.position, length) }
            out.sampleData(data, length, sampleDataPart)
        }

        override fun sampleData(input: DataReader, length: Int, allowEndOfInput: Boolean, sampleDataPart: Int): Int =
            out.sampleData(input, length, allowEndOfInput, sampleDataPart)

        override fun sampleMetadata(timeUs: Long, flags: Int, size: Int, offset: Int, cryptoData: TrackOutput.CryptoData?) =
            out.sampleMetadata(timeUs, flags, size, offset, cryptoData)
    }
}
