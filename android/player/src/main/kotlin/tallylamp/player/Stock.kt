package tallylamp.player

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.LoadControl
import androidx.media3.exoplayer.analytics.PlayerId
import androidx.media3.exoplayer.source.TrackGroupArray
import androidx.media3.exoplayer.trackselection.ExoTrackSelection
import androidx.media3.exoplayer.upstream.Allocator
import androidx.media3.exoplayer.upstream.DefaultAllocator

/** The library's questions about memory, answered by [Buffering]. */
@OptIn(UnstableApi::class)
internal class Stock(private val rule: Buffering, private val beginning: Beginning) : LoadControl {
    private val memory = DefaultAllocator(true, C.DEFAULT_BUFFER_SEGMENT_SIZE)
    val bytes get() = memory.totalBytesAllocated

    override fun onPrepared(playerId: PlayerId) = Unit
    override fun onTracksSelected(p: LoadControl.Parameters, groups: TrackGroupArray, selections: Array<ExoTrackSelection?>) = fits()

    /** What is freed goes back to the app beyond this. It is less from the moment on in which another picture stands beside this one. */
    private var target = 0
    private fun fits() {
        val now = rule.most
        if (now == target) return
        target = now
        memory.setTargetBufferSize(now)
    }

    override fun onStopped(playerId: PlayerId) = empties()
    override fun onReleased(playerId: PlayerId) = empties()
    private fun empties() {
        memory.reset() // which sets it to nothing, so it has to be said again for what comes next
        target = 0
    }
    override fun getAllocator(playerId: PlayerId): Allocator = memory
    override fun getBackBufferDurationUs(playerId: PlayerId) = 0L
    override fun retainBackBufferFromKeyframe(playerId: PlayerId) = false
    override fun shouldContinueLoading(p: LoadControl.Parameters): Boolean {
        fits()
        return rule.more(memory.totalBytesAllocated, p.bufferedDurationUs)
    }
    override fun shouldStartPlayback(p: LoadControl.Parameters) =
        rule.enough(p.bufferedDurationUs, p.rebuffering, p.playbackSpeed) && (p.rebuffering || beginning.enough(p.bufferedDurationUs))
}
