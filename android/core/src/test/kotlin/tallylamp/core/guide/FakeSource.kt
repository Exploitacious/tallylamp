package tallylamp.core.guide

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred

/**
 * A guide of invented channels, made up on demand. Channel n has programs of 30, 60, 90 or 120 minutes,
 * every third one three days of archive, and every fiftieth no listings at all.
 */
class FakeSource(var total: Int) : GuideSource {
    val asked = mutableListOf<PageRequest>()
    val cancelled = mutableListOf<PageRequest>()
    var version = 1L

    /** How far the whole guide reaches, as the server says it; 0 when it does not. */
    var first = 0L
    var last = 0L

    /** While set, answers wait for it. */
    var gate: CompletableDeferred<Unit>? = null
    var failure: Exception? = null

    /** Which channel stands in a place of the list. */
    var channelAt: (Int) -> Int = { it }
    var title: (Int, Long) -> String = { n, start -> "c$n at $start" }

    override suspend fun page(request: PageRequest): GuidePage {
        asked += request
        try {
            gate?.await()
        } catch (e: CancellationException) {
            cancelled += request
            throw e
        }
        failure?.let {
            // An Error, so that it gets past the store's handling: without a rest this would go round for ever.
            if (asked.size > 200) throw AssertionError("asked again and again without resting")
            throw it
        }
        val offset = minOf(request.offset, total)
        val places = offset until minOf(offset + request.limit, total)
        return GuidePage(
            offset = offset,
            total = total,
            channels = places.map { channelRow(channelAt(it)) },
            rows = places.map { listings(channelAt(it), request.from, request.to) },
            version = version,
            first = first,
            last = last,
        )
    }

    fun channelRow(n: Int) = ChannelRow("c:$n", "Channel $n", number = n + 1, catchupDays = if (n % 3 == 0) 3 else 0)

    private fun listings(n: Int, from: Long, to: Long): List<Program> {
        if (n % 50 == 7) return emptyList()
        val length = (1 + n % 4) * HALF_HOUR
        val out = ArrayList<Program>()
        var start = from.floorDiv(length) * length
        while (start < to) {
            out.add(Program(start, start + length, title(n, start)))
            start += length
        }
        return out
    }
}
