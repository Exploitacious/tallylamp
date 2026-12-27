package tallylamp.core.guide

/** A list nobody has told anything of yet. */
private object NoList : Listings {
    override val total = 0
    override val extent = Extent(0, 0)
    override fun channel(index: Int): ChannelRow? = null
    override fun cellAt(index: Int, t: Long, out: Cell) = out.set(t, t + 1, CellKind.LOADING)
    override fun indexOfKey(key: String, near: Int) = -1
    override fun indexOfNumber(number: Int) = -1
}

/**
 * The grid without its drawing: a list, where somebody is in it, what is in sight, and the frame that is to be drawn. A key moves [cursor] and says so with [moved]; every frame calls [step] and draws
 * [frame] while that says that there is more to come. Used from one thread.
 */
class GuideGrid(private val wall: WallClock, private val clock: Clock) {
    var listings: Listings = NoList
        private set
    var cursor = GuideCursor(listings, wall, clock)
        private set
    val viewport = GuideViewport(wall)
    val frame = GuideFrame()

    /** The cell somebody is on, as [step] last found it. */
    val here = Cell()

    private var hours = 3
    private var dx = 0
    private var dy = 0

    /** Which channel somebody wants to be on, as soon as its row is here. A key pressed meanwhile takes that back: nothing jumps under a thumb. */
    private var wanted: String? = null
    private var wantedAt = -1

    /** Where in time they were, for a list that has no row yet. */
    private var later: Long? = null

    /** It has just opened, and nobody has pressed a key: the row somebody is on stands in the middle, also when only the first drawing knows how many rows there are. */
    private var fresh = false

    /** Nobody has pressed anything since it opened on a channel that is not here yet. */
    val waits: Boolean get() = wanted != null

    val channel: ChannelRow? get() = listings.channel(cursor.channel)

    /** Another list, or the first one: at the row [at], or at the channel [key] when it is among what is here or comes. The time stays what it is. */
    fun show(list: Listings, at: Int = 0, key: String? = null) {
        val moment = cursor.moment
        val onNow = cursor.onNow || listings === NoList
        listings = list
        cursor = GuideCursor(list, wall, clock)
        wanted = key
        wantedAt = -1
        fresh = true
        place(if (key == null) at else list.indexOfKey(key, at).let { if (it >= 0) it.also { wanted = null } else at })
        later = moment.takeIf { !onNow && list.total == 0 }
        if (!onNow && list.total > 0) cursor.jump(moment)
        viewport.zoom(hours, cursor)
        viewport.follow(cursor, list, sideways = true)
        viewport.center(cursor, list)
    }

    private fun place(at: Int) = cursor.open(at)

    /** It is known by now on which row that channel is. */
    fun found(key: String, at: Int) {
        if (wanted != key) return
        wantedAt = at
        if (listings.total <= at) return // the list itself is still to come
        wanted = null
        cursor.toChannel(at)
        viewport.follow(cursor, listings, sideways = false)
        viewport.center(cursor, listings)
    }

    fun size(width: Float, height: Float, rowHeight: Float, minCell: Float) {
        val rows = viewport.fullRows
        viewport.size(width, height, rowHeight, minCell)
        if (fresh && viewport.fullRows != rows) viewport.center(cursor, listings)
    }

    fun hours(n: Int) {
        if (n == hours) return
        hours = n
        viewport.zoom(n, cursor)
    }

    /** The cursor went somewhere. [sideways]: through time. [pressed]: by a key; otherwise it opens there, and still stands in the middle. */
    fun moved(sideways: Boolean, dx: Int = 0, dy: Int = 0, pressed: Boolean = true) {
        wanted = null
        later = null
        if (pressed) fresh = false
        this.dx = dx
        this.dy = dy
        viewport.follow(cursor, listings, sideways)
    }

    /** Pages have come, or the list has changed. */
    fun arrived() {
        later?.takeIf { listings.total > 0 }?.let {
            later = null
            cursor.jump(it)
            viewport.follow(cursor, listings, sideways = true)
        }
        val key = wanted
        if (key != null) {
            val at = listings.indexOfKey(key, cursor.channel).let { if (it >= 0) it else wantedAt }
            if (at in 0 until listings.total) return found(key, at)
        }
        val by = cursor.settle()
        if (by != 0) viewport.shift(by)
        viewport.follow(cursor, listings, sideways = false)
    }

    /** One frame: true while something is still on its way. [still]: it goes there at once. */
    fun step(millis: Long, still: Boolean = false): Boolean {
        val more = viewport.advance(if (still) 100_000 else millis)
        (listings as? GuideStore)?.look(viewport.targetTop, viewport.targetTop + viewport.fullRows, viewport.targetLeft, viewport.targetLeft + viewport.span, dx, dy)
        viewport.layout(listings, cursor, clock.now(), frame)
        cursor.focus(here)
        return more
    }
}
