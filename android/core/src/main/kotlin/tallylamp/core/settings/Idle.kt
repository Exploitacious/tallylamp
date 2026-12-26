package tallylamp.core.settings

/**
 * Settings that stand in [All] and that nothing reads yet. A page does not show them: a switch that does nothing is worse than none. SettingsInUseTest of the app looks through its sources and
 * fails when this list is not true any more, and says what to take out.
 */
val IDLE: Set<String> = setOf(
    "play.elsewhere", // the session ends when this app is left, so another player would lose its address
    "channel.favorites-first", "channel.favorites-only", "channel.held", "lock.things", // wait for the server (feat/channel-edits)
    "history.private", // the house has no way to leave a session out of the history yet
)

val Setting<*>.isIdle: Boolean get() = id in IDLE
