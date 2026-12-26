package tallylamp.core.keys

/** The parts of the list somebody chooses from when they give a key something to do. */
enum class Offer(val label: String) {
    CHANNELS("Channels"),
    PLAYBACK("Playback"),
    OVER("Over the picture"),
    LISTS("Lists and the guide"),
    TIME("Moving in the guide"),
    PAGES("Pages"),
    GENERAL("General"),
}

val Action.offer: Offer
    get() = when (this) {
        Action.CHANNEL_UP, Action.CHANNEL_DOWN, Action.CHANNEL_LAST, Action.LOOK_UP, Action.LOOK_DOWN, Action.TUNE, Action.FAVORITE, Action.NUMBER, Action.VERSIONS -> Offer.CHANNELS
        Action.PLAY_PAUSE, Action.STOP, Action.RESTART, Action.LIVE, Action.SEEK_BACK, Action.SEEK_AHEAD, Action.SPEED, Action.ELSEWHERE, Action.CAPTIONS, Action.AUDIO, Action.AUDIO_DELAY,
        Action.PICTURE, Action.CORNER, Action.STATS, Action.SLEEP, Action.MULTIVIEW, Action.RECORD, Action.REMIND,
        -> Offer.PLAYBACK
        Action.BANNER, Action.CONTROLS, Action.BANNER_CONTROLS, Action.DETAILS, Action.MENU, Action.RECENT, Action.HISTORY -> Offer.OVER
        Action.CHANNELS_OVER, Action.CHANNELS_BESIDE, Action.GROUPS_OVER, Action.GROUPS_BESIDE, Action.SCHEDULE_OVER, Action.SCHEDULE_BESIDE, Action.GUIDE_OVER, Action.GUIDE_BESIDE,
        Action.GUIDE_GROUPS_OVER, Action.GUIDE_GROUPS_BESIDE,
        -> Offer.LISTS
        Action.EARLIER, Action.LATER, Action.DAY_BACK, Action.DAY_AHEAD, Action.NOW, Action.PAGE_UP, Action.PAGE_DOWN, Action.GROUP_NEXT, Action.GROUP_BEFORE, Action.RETURN -> Offer.TIME
        Action.SEARCH, Action.HOME, Action.SECTIONS, Action.SETTINGS, Action.RECORDINGS, Action.MOVIES, Action.SHOWS -> Offer.PAGES
        Action.MOVE_UP, Action.MOVE_DOWN, Action.MOVE_LEFT, Action.MOVE_RIGHT, Action.FIRST, Action.SELECT, Action.OPTIONS, Action.BACK, Action.VOLUME_UP, Action.VOLUME_DOWN, Action.MUTE, Action.EXIT, Action.NOTHING,
        -> Offer.GENERAL
    }

/**
 * Actions that no page does anything about yet. They are not offered: a key that does nothing is worse than one that cannot be chosen. SettingsInUseTest of the app looks through its sources
 * and says when this is not true any more.
 */
val IDLE_ACTIONS: Set<Action> = setOf(
    Action.LOOK_UP, Action.LOOK_DOWN, Action.TUNE, Action.VERSIONS, Action.SPEED, Action.ELSEWHERE, Action.CAPTIONS, Action.AUDIO, Action.AUDIO_DELAY, Action.PICTURE, Action.SLEEP, Action.MULTIVIEW,
    Action.BANNER, Action.CONTROLS, Action.REMIND, Action.BANNER_CONTROLS, Action.DETAILS, Action.MENU, Action.RECENT, Action.CHANNELS_OVER, Action.CHANNELS_BESIDE, Action.GROUPS_OVER, Action.GROUPS_BESIDE, Action.SCHEDULE_OVER,
    Action.SCHEDULE_BESIDE, Action.GUIDE_GROUPS_OVER, Action.GUIDE_GROUPS_BESIDE, Action.EARLIER, Action.LATER, Action.DAY_BACK, Action.DAY_AHEAD, Action.NOW, Action.PAGE_UP, Action.PAGE_DOWN,
    Action.GROUP_NEXT, Action.GROUP_BEFORE, Action.SECTIONS, Action.MOVE_UP, Action.MOVE_DOWN, Action.MOVE_LEFT, Action.MOVE_RIGHT, Action.OPTIONS,
)

/** Places where a cursor is moved by actions, so that a key can be given moving and choosing there. Over the picture there is none. */
private val MOVED = setOf(Action.MOVE_UP, Action.MOVE_DOWN, Action.MOVE_LEFT, Action.MOVE_RIGHT, Action.SELECT, Action.OPTIONS)
private val IN_THE_GUIDE = setOf(Action.EARLIER, Action.LATER, Action.DAY_BACK, Action.DAY_AHEAD, Action.NOW)

/** What a key can be given in a place, part by part. [now]: what it has, which is among them whatever it is. A digit types numbers, and nothing else does. */
fun offers(place: Place, key: Key, now: Action?): Map<Offer, List<Action>> = Action.entries.filter { a ->
    a == now || a !in IDLE_ACTIONS && when (a) {
        in MOVED -> place != Place.WATCHING
        in IN_THE_GUIDE -> place == Place.GUIDE
        Action.RETURN -> place != Place.WATCHING
        Action.NUMBER -> key.digit >= 0
        else -> true
    }
}.groupBy { it.offer }.toSortedMap()
