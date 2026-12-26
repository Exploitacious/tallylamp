package tallylamp.core.settings

/**
 * Settings that stand in [All] and that nothing reads yet. A page does not show them: a switch that does nothing is worse than none. SettingsInUseTest of the app looks through its sources and
 * fails when this list is not true any more, and says what to take out.
 */
val IDLE: Set<String> = setOf(
    "play.elsewhere",
    "seek.bar-back", "seek.bar-ahead",
    "guide.ok", "guide.back-to-now", "guide.idle", "guide.hours", "guide.rows", "guide.window", "guide.numbers", "guide.logos", "guide.names", "guide.two-line-names", "guide.two-line-titles",
    "guide.stars", "guide.archive", "guide.now-line", "guide.passed-only", "guide.dim-past", "guide.wrap", "guide.stay-over",
    "banner.on-change", "banner.on-program", "banner.look", "banner.edge", "banner.plot", "banner.group", "banner.clock", "banner.facts", "banner.size", "banner.rate",
    "panel.seconds", "recent.names", "bar.guide", "bar.history", "history.days",
    "list.form", "list.stays", "list.programs", "list.plot", "clock.show", "clock.at", "clock.size", "clock.see-through", "clock.date",
    "channel.order", "channel.favorites-first", "channel.favorites-only", "group.counts", "group.prefixes", "channel.held",
    "title.rows", "title.ratings", "title.marks", "title.stills", "search.voice", "search.history", "search.stays",
    "menu.order", "menu.off", "group.order", "group.off", "lock.things", "history.private",
)

val Setting<*>.isIdle: Boolean get() = id in IDLE
