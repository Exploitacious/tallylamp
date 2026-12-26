package tallylamp.player

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.ParserException
import androidx.media3.common.PlaybackException
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.HttpDataSource
import androidx.media3.exoplayer.ExoPlaybackException
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.hls.playlist.HlsPlaylistTracker
import androidx.media3.exoplayer.source.BehindLiveWindowException
import androidx.media3.exoplayer.upstream.Loader
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy
import java.util.concurrent.ConcurrentHashMap

/** The library's question "what now?" after a failed request, answered by [Patience]. */
@OptIn(UnstableApi::class)
internal class Asking(
    private val clock: () -> Long,
    /** A failure it will try to get past, or null when the thing that failed has come after all. From any thread. */
    private val onTrying: (Trouble?) -> Unit,
) : LoadErrorHandlingPolicy {
    @Volatile
    var live = true
    private val since = ConcurrentHashMap<Long, Long>()

    /** There is one address for everything, so there is nothing to fall back to. */
    override fun getFallbackSelectionFor(
        options: LoadErrorHandlingPolicy.FallbackOptions, info: LoadErrorHandlingPolicy.LoadErrorInfo,
    ): LoadErrorHandlingPolicy.FallbackSelection? = null

    override fun getRetryDelayMsFor(info: LoadErrorHandlingPolicy.LoadErrorInfo): Long {
        val first = since.getOrPut(info.loadEventInfo.loadTaskId) { clock() }
        val miss = missOf(info.exception, info.mediaLoadData.dataType == C.DATA_TYPE_MEDIA, info.errorCount, clock() - first)
        val patience = Patience(live)
        val wait = patience.next(miss) ?: return C.TIME_UNSET
        onTrying(patience.trouble(miss, info.exception.toString()))
        return wait
    }

    /** What is still being tried is never reported as an error: giving up is [getRetryDelayMsFor]'s to say. */
    override fun getMinimumLoadableRetryCount(dataType: Int): Int = Int.MAX_VALUE

    override fun onLoadTaskConcluded(loadTaskId: Long) {
        if (since.remove(loadTaskId) != null) onTrying(null)
    }
}

@OptIn(UnstableApi::class)
internal fun missOf(e: Throwable, piece: Boolean, tries: Int = 1, forMs: Long = 0): Miss {
    val http = causes(e).filterIsInstance<HttpDataSource.InvalidResponseCodeException>().firstOrNull()
    val after = http?.headerFields?.entries?.firstOrNull { it.key.equals("Retry-After", true) }?.value?.firstOrNull()?.trim()?.toLongOrNull()
    return Miss(
        status = http?.responseCode ?: 0,
        piece = piece,
        garbled = http == null && causes(e).any { it is ParserException || it is Loader.UnexpectedLoaderException },
        againMs = after?.times(1000) ?: -1,
        tries = tries,
        forMs = forMs,
    )
}

/** What a player that stopped died of. */
@OptIn(UnstableApi::class)
internal fun troubleOf(e: PlaybackException, piece: Boolean): Trouble {
    val detail = "${e.errorCodeName}: ${causes(e).last()}"
    val all = causes(e).toList()
    val kind = when {
        all.any { it is HlsPlaylistTracker.PlaylistStuckException } -> Trouble.Kind.STUCK
        // The numbers of the pieces began anew: the server was started again and the session is another's.
        all.any { it is HlsPlaylistTracker.PlaylistResetException } -> Trouble.Kind.STUCK
        all.any { it is AudioSink.InitializationException || it is AudioSink.WriteException } -> Trouble.Kind.SOUND_OUT
        e is ExoPlaybackException && e.type == ExoPlaybackException.TYPE_RENDERER ->
            if (e.rendererFormat?.sampleMimeType?.startsWith("audio") == true) Trouble.Kind.CANT_HEAR else Trouble.Kind.CANT_SHOW
        e is ExoPlaybackException && e.type == ExoPlaybackException.TYPE_SOURCE -> return Patience(true).trouble(missOf(e, piece), detail)
        e.errorCode == PlaybackException.ERROR_CODE_TIMEOUT -> Trouble.Kind.FROZEN
        else -> Trouble.Kind.OTHER
    }
    return Trouble(kind, detail = detail)
}

@OptIn(UnstableApi::class)
internal fun leftWindow(e: PlaybackException) = causes(e).any { it is BehindLiveWindowException }

private fun causes(e: Throwable) = generateSequence(e) { it.cause }.take(12)
