package tallylamp.player

import androidx.annotation.OptIn
import androidx.media3.common.StreamKey
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.source.MediaPeriod
import androidx.media3.exoplayer.source.MediaSource
import androidx.media3.exoplayer.source.WrappingMediaSource
import androidx.media3.exoplayer.trackselection.ExoTrackSelection
import androidx.media3.exoplayer.upstream.Allocator

/**
 * What has just been played stays in memory for a while, so that ten seconds back are there at once and nobody is asked for them. How long is [Buffering.keepsUs]'s to say, and that moves with what
 * is on: half a minute of an ordinary channel is 30 MB, and of a large film more than this box gives an app. The library can keep only so many seconds, whatever they weigh, so what it says to
 * throw away passes through here.
 */
@OptIn(UnstableApi::class)
internal class Played(under: MediaSource, private val rule: Buffering) : WrappingMediaSource(under) {
    override fun createPeriod(id: MediaSource.MediaPeriodId, allocator: Allocator, startPositionUs: Long): MediaPeriod = Keeps(super.createPeriod(id, allocator, startPositionUs), rule)
    override fun releasePeriod(mediaPeriod: MediaPeriod) = super.releasePeriod((mediaPeriod as Keeps).under)

    /** [by] leaves out what the library has a default for, so those are handed on by hand. */
    private class Keeps(val under: MediaPeriod, private val rule: Buffering) : MediaPeriod by under {
        /** Up to here it has been thrown away. */
        private var gone = Long.MIN_VALUE

        override fun prepare(callback: MediaPeriod.Callback, positionUs: Long) = under.prepare(object : MediaPeriod.Callback {
            override fun onPrepared(mediaPeriod: MediaPeriod) = callback.onPrepared(this@Keeps)
            override fun onContinueLoadingRequested(source: MediaPeriod) = callback.onContinueLoadingRequested(this@Keeps)
        }, positionUs)

        override fun discardBuffer(positionUs: Long, toKeyframe: Boolean) {
            if (gone == Long.MIN_VALUE) gone = positionUs
            val to = positionUs - rule.keepsUs((positionUs - gone).coerceAtLeast(0))
            if (to <= gone) return
            gone = to
            under.discardBuffer(to, true) // from a whole picture on, or there is nothing to begin with
        }

        override fun seekToUs(positionUs: Long): Long = under.seekToUs(positionUs).also { if (it < gone || it > gone + LONGEST_US) gone = it }

        override fun getStreamKeys(trackSelections: List<ExoTrackSelection>): List<StreamKey> = under.getStreamKeys(trackSelections)
        override fun setUsesStreamPrerollFlags() = under.setUsesStreamPrerollFlags()
        override fun setEndPositionUs(endPositionUs: Long): Long = under.setEndPositionUs(endPositionUs)
    }

    private companion object {
        const val LONGEST_US = 40_000_000L
    }
}
