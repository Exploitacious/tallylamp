package tallylamp.player

import android.graphics.Color
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.ForegroundColorSpan
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.text.Cue
import androidx.media3.common.util.Consumer
import androidx.media3.common.util.ParsableByteArray
import androidx.media3.common.util.UnstableApi
import androidx.media3.extractor.ExtractorOutput
import androidx.media3.extractor.TrackOutput
import androidx.media3.extractor.text.CuesWithTiming
import androidx.media3.extractor.text.SubtitleParser
import androidx.media3.extractor.ts.DefaultTsPayloadReaderFactory
import androidx.media3.extractor.ts.ElementaryStreamReader
import androidx.media3.extractor.ts.PesReader
import androidx.media3.extractor.ts.TsPayloadReader

/**
 * Subtitles that come as pages of teletext, which the library does not read: European channels have them beside the picture, often more than one language of them. The table of the channel names
 * the pages, each is a track of its own, and what stands on it is handed on as words with the time of the packet it came in.
 */
internal data class TextPage(val number: Int, val lang: String, val hearing: Boolean) {
    companion object {
        /** What the descriptors of a stream say of it. The first page and the program guides are nothing to read along. */
        fun of(descriptors: ByteArray?): List<TextPage> = buildList {
            val d = descriptors ?: return@buildList
            var at = 0
            while (at + 2 <= d.size && at + 2 + d.u(at + 1) <= d.size) {
                val end = at + 2 + d.u(at + 1)
                if (d.u(at) == 0x56 || d.u(at) == 0x46) for (i in at + 2..end - 5 step 5) {
                    val kind = d.u(i + 3) shr 3
                    if (kind != 2 && kind != 5) continue
                    val book = (d.u(i + 3) and 7).let { if (it == 0) 8 else it }
                    add(TextPage(100 * book + 10 * (d.u(i + 4) shr 4) + (d.u(i + 4) and 15), String(d, i, 3, Charsets.ISO_8859_1).lowercase(), kind == 5))
                }
                at = end
            }
        }
    }
}

private fun ByteArray.u(i: Int) = this[i].toInt() and 0xFF

/** One page as it is written, row by row. Without Android, so that it can be tried without a player. */
internal class Written(page: Int) {
    private val magazine = page / 100 % 8
    private val number = page / 10 % 10 * 16 + page % 10

    /** Words in one color. */
    data class Run(val words: String, val color: Int)
    data class Line(val row: Int, val runs: List<Run>) {
        val words get() = runs.joinToString("") { it.words }
    }

    private val rows = arrayOfNulls<ByteArray>(24)
    private var open = false
    private var country = 0

    /** What stands on it now, from top to bottom. */
    val lines: List<Line> get() = rows.indices.mapNotNull { r -> rows[r]?.let { read(it) }?.takeIf { it.isNotEmpty() }?.let { Line(r, it) } }

    /** A packet: two bytes that say which row of which magazine it is, and forty more. */
    fun take(p: ByteArray, at: Int = 0) {
        val a = four(p.u(at))
        val b = four(p.u(at + 1))
        if (a < 0 || b < 0 || a and 7 != magazine) return
        val row = (a shr 3) or (b shl 1)
        if (row == 0) {
            val units = four(p.u(at + 2))
            val tens = four(p.u(at + 3))
            open = units >= 0 && tens >= 0 && tens * 16 + units == number // another one of the same magazine begins: this one is whole
            if (!open) return
            if (four(p.u(at + 5)).coerceAtLeast(0) and 8 != 0) rows.fill(null)
            country = four(p.u(at + 9)).coerceAtLeast(0) shr 1
        } else if (open && row < rows.size) rows[row] = p.copyOfRange(at + 2, at + 42)
        // ponytail: rows 26 and up hold accents for letters that a country's own seven rows have none for. Without them the plain letter stands there.
    }

    private fun read(row: ByteArray): List<Run> {
        val runs = ArrayList<Run>()
        val now = StringBuilder()
        var color = 7
        val boxes = row.any { it.toInt() and 0x7F == 0x0B }
        var shows = !boxes
        var graphics = false
        fun ends() {
            if (now.isNotEmpty()) runs += Run(now.toString(), color)
            now.clear()
        }
        for (b in row) {
            // A letter with an even number of ones has been damaged on the way.
            val c = if (Integer.bitCount(b.toInt() and 0xFF) % 2 == 1) b.toInt() and 0x7F else 0x20
            when {
                c < 8 -> {
                    ends()
                    color = c
                    graphics = false
                }
                c == 0x0A -> shows = !boxes
                c == 0x0B -> shows = true
                c in 0x10..0x17 -> graphics = true
            }
            // A sign that changes something takes the room of a letter.
            if (shows) now.append(if (c < 0x20 || graphics) ' ' else letter(c))
        }
        ends()
        return trimmed(runs)
    }

    private fun trimmed(runs: List<Run>): List<Run> {
        val from = runs.indexOfFirst { it.words.isNotBlank() }
        if (from < 0) return emptyList()
        val to = runs.indexOfLast { it.words.isNotBlank() }
        return (from..to).map { i -> runs[i].run { copy(words = words.let { if (i == from) it.trimStart() else it }.let { if (i == to) it.trimEnd() else it }) } }
    }

    private fun letter(c: Int): Char {
        val i = PLACES.indexOf(c.toChar())
        return if (i < 0) if (c == 0x7F) '\u25A0' else c.toChar() else LETTERS[country.coerceIn(0, LETTERS.lastIndex)][i]
    }

    companion object {
        /** The places in which every country has letters of its own, and those by the number that the head of a page has for them. */
        private const val PLACES = "#$@[\\]^_`{|}~"
        private val LETTERS = listOf(
            "£$@←½→↑#—¼‖¾÷", // English
            "éïàëêùî#èâôûç", // French
            "#¤ÉÄÖÅÜ_éäöåü", // Swedish, Finnish, Hungarian
            "#ůčťžýířéáěúš", // Czech, Slovak
            "#$§ÄÖÜ^_°äöüß", // German
            "ç$¡áéíóú¿üñèà", // Portuguese, Spanish
            "£\$é°ç→↑#ùàòèì", // Italian
        )

        private val FOUR = IntArray(256) { -1 }.also { all ->
            for ((n, code) in intArrayOf(0x15, 0x02, 0x49, 0x5E, 0x64, 0x73, 0x38, 0x2F, 0xD0, 0xC7, 0x8C, 0x9B, 0xA1, 0xB6, 0xFD, 0xEA).withIndex()) {
                all[code] = n
                for (bit in 0..7) all[code xor (1 shl bit)] = n // one that is wrong is put right
            }
        }

        /** Four bits out of eight, or -1 when more than one of them is wrong. */
        fun four(b: Int): Int = FOUR[b and 0xFF]
    }
}

/** Takes the pages out of a stream of teletext, each into a track of its own. */
@OptIn(UnstableApi::class)
internal class TeletextReader(private val pages: List<TextPage>) : ElementaryStreamReader {
    private var outs = emptyList<TrackOutput>()
    private var timeUs = C.TIME_UNSET
    private var size = 0

    override fun createTracks(output: ExtractorOutput, ids: TsPayloadReader.TrackIdGenerator) {
        outs = pages.map { p ->
            ids.generateNewId()
            output.track(ids.trackId, C.TRACK_TYPE_TEXT).also {
                it.format(
                    Format.Builder().setId(ids.formatId).setContainerMimeType("video/mp2t").setSampleMimeType(TELETEXT).setLanguage(p.lang.ifBlank { null })
                        .setInitializationData(listOf(byteArrayOf((p.number shr 8).toByte(), p.number.toByte())))
                        .setRoleFlags(if (p.hearing) C.ROLE_FLAG_DESCRIBES_MUSIC_AND_SOUND else 0).build(),
                )
            }
        }
    }

    // One that does not say when it is due belongs behind the one before it.
    override fun packetStarted(pesTimeUs: Long, flags: Int) {
        if (pesTimeUs != C.TIME_UNSET) timeUs = pesTimeUs
        size = 0
    }

    override fun consume(data: ParsableByteArray) {
        val from = data.position
        val n = data.bytesLeft()
        for (o in outs) {
            data.position = from
            o.sampleData(data, n)
        }
        size += n
    }

    override fun packetFinished() {
        if (size > 0 && timeUs != C.TIME_UNSET) for (o in outs) o.sampleMetadata(timeUs, C.BUFFER_FLAG_KEY_FRAME, size, 0, null)
        size = 0
    }

    override fun seek() {
        timeUs = C.TIME_UNSET
        size = 0
    }

    /** What is in a transport stream, with teletext where the table of a stream names pages of it. */
    class Factory(private val under: DefaultTsPayloadReaderFactory) : TsPayloadReader.Factory by under {
        override fun createPayloadReader(streamType: Int, es: TsPayloadReader.EsInfo): TsPayloadReader? {
            under.createPayloadReader(streamType, es)?.let { return it }
            val pages = TextPage.of(es.descriptorBytes)
            return if (pages.isEmpty()) null else PesReader(TeletextReader(pages))
        }
    }

    /** The library's parsers, and one for teletext. */
    class Parsers(private val under: SubtitleParser.Factory) : SubtitleParser.Factory {
        override fun supportsFormat(format: Format) = format.sampleMimeType == TELETEXT || under.supportsFormat(format)
        override fun getCueReplacementBehavior(format: Format) = if (format.sampleMimeType == TELETEXT) Format.CUE_REPLACEMENT_BEHAVIOR_REPLACE else under.getCueReplacementBehavior(format)
        override fun create(format: Format): SubtitleParser =
            if (format.sampleMimeType == TELETEXT) Parser(format.initializationData[0].let { it.u(0) * 256 + it.u(1) }) else under.create(format)
    }

    private class Parser(private val page: Int) : SubtitleParser {
        private var written = Written(page)
        private var said: List<Written.Line>? = null

        override fun reset() {
            written = Written(page)
            said = null
        }

        override fun getCueReplacementBehavior() = Format.CUE_REPLACEMENT_BEHAVIOR_REPLACE

        override fun parse(data: ByteArray, offset: Int, length: Int, options: SubtitleParser.OutputOptions, output: Consumer<CuesWithTiming>) {
            eachPacket(data, offset, length) { written.take(it) }
            val now = written.lines
            if (now == said) return // a page is sent again and again, for whoever has just come
            said = now
            output.accept(CuesWithTiming(cuesOf(now), C.TIME_UNSET, C.TIME_UNSET))
        }
    }

    companion object {
        /** The library lets only what it takes for words into a track of words. */
        const val TELETEXT = "text/x-teletext"
        private const val LINE = 44

        /** The packets inside what a stream sends at once. They travel with their bits the other way round. */
        fun eachPacket(data: ByteArray, offset: Int, length: Int, take: (ByteArray) -> Unit) {
            var at = offset + 1 // what kind of data it is
            while (at + 2 <= offset + length) {
                val kind = data.u(at)
                val size = data.u(at + 1)
                if (at + 2 + size > offset + length) return
                if ((kind == 2 || kind == 3) && size == LINE) take(ByteArray(42) { i -> (Integer.reverse(data.u(at + 4 + i)) ushr 24).toByte() })
                at += 2 + size
            }
        }

        private val COLORS = intArrayOf(Color.BLACK, 0xFFFF6B5E.toInt(), 0xFF7DE07D.toInt(), 0xFFFFE066.toInt(), 0xFF7FA8FF.toInt(), 0xFFFF8CF0.toInt(), 0xFF7FE9F0.toInt(), Color.WHITE)

        /** All of it is one piece at the usual place, unless it is written into the upper half, where it keeps out of the way of something below. */
        private fun cuesOf(lines: List<Written.Line>): List<Cue> {
            if (lines.isEmpty()) return emptyList()
            val text = SpannableStringBuilder()
            for ((i, l) in lines.withIndex()) {
                if (i > 0) text.append('\n')
                for (r in l.runs) {
                    val from = text.length
                    text.append(r.words)
                    // Every speaker has a color. White is what it is anyway, and black letters stand on a color that is not drawn here.
                    if (r.color in 1..6) text.setSpan(ForegroundColorSpan(COLORS[r.color]), from, text.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
                }
            }
            val cue = Cue.Builder().setText(text)
            if (lines.last().row < 12) cue.setLine(lines.first().row / 25f, Cue.LINE_TYPE_FRACTION).setLineAnchor(Cue.ANCHOR_TYPE_START)
            return listOf(cue.build())
        }
    }
}
