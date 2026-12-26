package tallylamp.player

import android.net.Uri
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.exoplayer.hls.HlsMediaSource
import androidx.media3.exoplayer.hls.playlist.DefaultHlsPlaylistParserFactory
import androidx.media3.exoplayer.hls.playlist.DefaultHlsPlaylistTracker
import androidx.media3.exoplayer.hls.playlist.HlsMediaPlaylist
import androidx.media3.exoplayer.hls.playlist.HlsMultivariantPlaylist
import androidx.media3.exoplayer.hls.playlist.HlsPlaylist
import androidx.media3.exoplayer.hls.playlist.HlsPlaylistParserFactory
import androidx.media3.exoplayer.hls.playlist.HlsPlaylistTracker
import androidx.media3.exoplayer.source.MediaSource
import androidx.media3.exoplayer.source.MergingMediaSource
import androidx.media3.exoplayer.source.ProgressiveMediaSource
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy
import androidx.media3.exoplayer.upstream.ParsingLoadable
import androidx.media3.extractor.DefaultExtractorsFactory
import androidx.media3.extractor.Extractor
import androidx.media3.extractor.ExtractorsFactory
import androidx.media3.extractor.text.DefaultSubtitleParserFactory
import androidx.media3.extractor.text.SubtitleExtractor
import java.io.InputStream

/** Turns a [Play] into what the library opens. */
@OptIn(UnstableApi::class)
internal class Sources(private val data: DataSource.Factory, private val asking: LoadErrorHandlingPolicy, private val heard: Heard) {

    fun of(p: Play, reel: Reel, begin: (String) -> String): MediaSource {
        val item = MediaItem.Builder().setUri(p.url).setMediaId(p.tag).setMediaMetadata(
            MediaMetadata.Builder().setTitle(p.title).setArtist(p.under).setArtworkUri(p.art?.let(Uri::parse)).build(),
        ).build()
        val main = when (p.form) {
            Form.HLS -> HlsMediaSource.Factory(data)
                .setExtractorFactory(PieceReaders(heard))
                .setPlaylistParserFactory(Lists(reel, begin))
                .setPlaylistTrackerFactory(Patient)
                .setLoadErrorHandlingPolicy(asking)
                // The playlists of films do not say everything their pieces hold, so the pieces are asked.
                .setAllowChunklessPreparation(false)
                .createMediaSource(item)
            Form.FILE -> ProgressiveMediaSource.Factory(
                data,
                DefaultExtractorsFactory().setTsExtractorFlags(PieceReaders.FLAGS).setTsSubtitleFormats(PieceReaders.CAPTIONS),
            ).setLoadErrorHandlingPolicy(asking).createMediaSource(item)
        }
        if (p.beside.isEmpty()) return main
        return MergingMediaSource(true, true, main, *p.beside.mapIndexed(::beside).toTypedArray())
    }

    private fun beside(index: Int, b: Beside): MediaSource {
        val format = Format.Builder().setId("beside$index").setSampleMimeType(b.mime).setLanguage(b.lang.ifEmpty { null })
            .setLabel(b.name.ifEmpty { null }).setSelectionFlags(if (b.forced) C.SELECTION_FLAG_FORCED else 0).build()
        val parsers = DefaultSubtitleParserFactory()
        return ProgressiveMediaSource.Factory(data, ExtractorsFactory { arrayOf<Extractor>(SubtitleExtractor(parsers.create(format), format)) })
            .setLoadErrorHandlingPolicy(asking)
            .createMediaSource(MediaItem.fromUri(b.url))
    }

    /**
     * A playlist that brings nothing new is given up after 3.5 times its target duration, which here would be 21 s. The server tries a
     * lost source for 45 s, and a film may wait minutes for the line. It says itself when it is over.
     */
    private object Patient : HlsPlaylistTracker.Factory {
        override fun createTracker(
            data: androidx.media3.exoplayer.hls.HlsDataSourceFactory, policy: LoadErrorHandlingPolicy, parsers: HlsPlaylistParserFactory,
            cmcd: androidx.media3.exoplayer.upstream.CmcdConfiguration?,
            executor: com.google.common.base.Supplier<androidx.media3.exoplayer.util.ReleasableExecutor>?,
        ): HlsPlaylistTracker = DefaultHlsPlaylistTracker(data, policy, parsers, cmcd, STUCK_AFTER, executor)
    }

    /** Reads along what every playlist says about its pieces, and tells the first one where to begin. */
    private class Lists(private val reel: Reel, private val begin: (String) -> String) : HlsPlaylistParserFactory {
        private val usual = DefaultHlsPlaylistParserFactory()

        @Volatile private var begun = false

        override fun createPlaylistParser() = reading(usual.createPlaylistParser())
        override fun createPlaylistParser(main: HlsMultivariantPlaylist, before: HlsMediaPlaylist?) = reading(usual.createPlaylistParser(main, before))

        private fun reading(under: ParsingLoadable.Parser<HlsPlaylist>) = ParsingLoadable.Parser { uri: Uri, stream: InputStream ->
            var text = stream.readBytes().toString(Charsets.UTF_8)
            if (!Listing.isMain(text)) {
                reel.take(Listing.read(text))
                if (!begun) text = begin(text)
                begun = true
                text = Listing.withoutMoments(text)
            }
            under.parse(uri, text.byteInputStream())
        }
    }

    private companion object {
        const val STUCK_AFTER = 20.0
    }
}
