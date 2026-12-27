package tallylamp.core.settings

/**
 * Settings that stand in [All] and that nothing reads yet. A page does not show them: a switch that does nothing is worse than none. SettingsInUseTest of the app looks through its sources and
 * fails when this list is not true any more, and says what to take out.
 */
val IDLE: Set<String> = setOf(
    "channel.favorites-first", "channel.favorites-only", "channel.held", "lock.things", // wait for the server (feat/channel-edits)
)

val Setting<*>.isIdle: Boolean get() = id in IDLE

/** What the app keeps for itself in the same place, for this screen: it is chosen by using it, and no page lists it. */
val OWN: Set<String> = setOf("play.elsewhere-app", "beside.last")
