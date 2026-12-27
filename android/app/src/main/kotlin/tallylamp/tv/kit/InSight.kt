package tallylamp.tv.kit

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.withFrameNanos

/**
 * The list has changed while somebody stood on a row of it. What came in above that row pushes it down, and out of the page when it is more than a screenful: then the ring is nowhere to be seen, and the next OK is for something nobody
 * has read. This brings the row back, which is the one whose key ends with [name]. It does nothing for one that is in sight, or in the list no more.
 */
suspend fun LazyListState.keepsInSight(name: String) {
    withFrameNanos { }
    fun here() = layoutInfo.visibleItemsInfo.firstOrNull { "${it.key}".endsWith(name) }?.takeIf { it.offset >= 0 && it.offset + it.size <= layoutInfo.viewportEndOffset }
    if (here() != null) return
    var at = firstVisibleItemIndex
    val from = at
    while (at < layoutInfo.totalItemsCount) {
        scrollToItem(at)
        withFrameNanos { }
        here()?.let { return scrollToItem((it.index - 2).coerceAtLeast(0)) } // with what stands above it
        at += (layoutInfo.visibleItemsInfo.size - 1).coerceAtLeast(1)
    }
    scrollToItem(from)
}
