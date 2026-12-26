package tallylamp.core.guide

/** What is on the glass, as far as the guide is concerned: a channel, and from when on when it is a program from the past (0: as it comes in). */
data class OnGlass(val channel: String, val start: Long = 0)

/** What OK comes to on a cell of the guide. */
enum class Ok {
    /** Its channel is watched. */
    WATCH,

    /** It is on already: the picture becomes full. */
    FULL,

    /** It is over and can still be played, from its start. */
    REPLAY,

    /** It is still to come: what to do about it is asked. */
    COMING,

    /** It is over and nobody has it: there is only something to read. */
    ABOUT,
    NOTHING,
}

/** [kept]: the house says that it can be played although the channel keeps nothing, because it is still on the reel. */
fun okOn(cell: Cell, channel: ChannelRow?, now: Long, on: OnGlass?, kept: Boolean = false): Ok = when {
    channel == null -> Ok.NOTHING
    now >= cell.start && now < cell.stop -> if (on?.channel == channel.key && on.start == 0L) Ok.FULL else Ok.WATCH
    cell.kind != CellKind.PROGRAM -> Ok.NOTHING
    cell.start > now -> Ok.COMING
    on?.channel == channel.key && on.start == cell.start -> Ok.FULL
    kept || channel.catchupDays > 0 && cell.stop > now - channel.catchupDays * DAY -> Ok.REPLAY
    else -> Ok.ABOUT
}

/** Where Left leads in the guide. */
enum class Leftward {
    EARLIER,

    /** From now, or from as far back as it goes, it leads out of the grid. */
    GROUPS,
}

/** [past]: somebody wants Left to go back from now where a channel keeps its programs, and not to the groups at once. */
fun leftOf(onNow: Boolean, channel: ChannelRow?, past: Boolean): Leftward =
    if (onNow && !(past && channel != null && channel.catchupDays > 0)) Leftward.GROUPS else Leftward.EARLIER
