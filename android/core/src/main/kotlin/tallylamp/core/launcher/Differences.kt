package tallylamp.core.launcher

/** A line of ours in the box's list of programs, as it stands there. [shown] is false when somebody has taken it off in the launcher. */
data class Line(val row: Long, val key: String, val shown: Boolean, val says: Map<String, String?>)

/** What has to be written so that a list says what it should. */
data class Changes(val gone: List<Long>, val changed: Map<Long, Map<String, String?>>, val new: List<Map<String, String?>>) {
    val none get() = gone.isEmpty() && changed.isEmpty() && new.isEmpty()

    /** Only what is taken away. */
    val less get() = Changes(gone, emptyMap(), emptyList())
}

/**
 * Only what is different is written: a launcher looks again at every line that is touched, and one that was written anew as it was would blink on the television. What the box really has is read each
 * time, so that whatever happened to it meanwhile is put right.
 *
 * [want]: by [Tile.key] and in their order, what each line should say, column by column.
 */
fun changes(there: List<Line>, want: Map<String, Map<String, String?>>): Changes {
    val first = LinkedHashMap<String, Line>()
    val gone = ArrayList<Long>()
    // What was taken off cannot be put on again by whoever wrote it: when it is to be there once more, it is a new line.
    for (l in there) if (l.key in want && l.shown && l.key !in first) first[l.key] = l else gone += l.row
    val changed = LinkedHashMap<Long, Map<String, String?>>()
    val new = ArrayList<Map<String, String?>>()
    for ((key, says) in want) {
        val l = first[key]
        if (l == null) new += says else says.filter { (column, it) -> l.says[column] != it }.let { if (it.isNotEmpty()) changed[l.row] = it }
    }
    return Changes(gone, changed, new)
}

/**
 * The weights by which a launcher orders a row, the heaviest first. Whatever still stands in the right order keeps the one it has ([had], null for what is new), so one tile more at the front is one
 * line written and not twenty.
 */
fun weights(had: List<Int?>): List<Int> {
    // The longest part of them that is in order already.
    val n = had.size
    val best = IntArray(n)
    val from = IntArray(n) { -1 }
    for (i in 0 until n) {
        val mine = had[i] ?: continue
        best[i] = 1
        for (j in 0 until i) if (best[j] > 0 && had[j]!! > mine && best[j] + 1 > best[i]) {
            best[i] = best[j] + 1
            from[i] = j
        }
    }
    val stays = HashSet<Int>()
    var at = best.indices.maxByOrNull { best[it] }?.takeIf { best[it] > 0 } ?: -1
    while (at >= 0) {
        stays += at
        at = from[at]
    }
    val out = arrayOfNulls<Int>(n)
    var i = 0
    while (i < n) {
        if (i in stays) {
            out[i] = had[i]
            i++
            continue
        }
        var end = i
        while (end < n && end !in stays) end++
        val above = if (i == 0) (if (end < n) had[end]!! + STEP * (end - i + 1) else STEP * (n + 1)) else out[i - 1]!!
        val below = if (end < n) had[end]!! else above - STEP * (end - i + 1)
        val room = (above - below) / (end - i + 1)
        if (room < 1 || below < -LARGE || above > LARGE) return List(n) { STEP * (n - it) } // no room between two of them: all anew, once in a very long while
        for (k in i until end) out[k] = above - room * (k - i + 1)
        i = end
    }
    return out.map { it!! }
}

private const val STEP = 1000
private const val LARGE = 1_000_000_000

/**
 * When somebody last watched each of these, for the launcher, which puts the entries of all apps in one row by it. The house has them newest first, and says when for whatever has a place. A next
 * episode has none: then it is [seen], the last time anybody watched that show, or what was said here before ([had]). Whatever it is, the order stays that of the house, and nothing is in the future.
 */
fun timed(tiles: List<Tile>, now: Long, had: Map<String, Tile> = emptyMap(), seen: Map<String, Long> = emptyMap()): List<Tile> {
    var before = now + 1
    return tiles.mapIndexed { i, t ->
        // Everything after it was watched earlier, and needs a second of its own.
        val after = tiles.withIndex().drop(i + 1).filter { it.value.updated > 0 }.maxOfOrNull { (j, it) -> it.updated + j - i } ?: 0
        val said = t.updated.takeIf { it > 0 } ?: seen[t.id] ?: had[t.key]?.takeIf { it.card.key == t.card.key }?.watched ?: if (after > 0) after + 60 else now - 24 * 3600
        val at = minOf(maxOf(said, after), before - 1)
        before = at
        if (at == t.watched) t else t.copy(watched = at)
    }
}

/** A next episode nobody has said a time for yet: then it is worth asking what was watched when. */
fun untimed(tiles: List<Tile>, had: Map<String, Tile>): Boolean = tiles.any { t -> t.updated == 0L && had[t.key]?.card?.key != t.card.key }
