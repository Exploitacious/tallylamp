package tallylamp.core.keys

/** Where the person is; each place has its own keys. */
enum class Place(val id: String, val label: String) {
    /** Full screen. Everything else leads back here. */
    WATCHING("watching", "Watching"),

    /** The recent channels and the time bar over the picture. */
    PANEL("panel", "Control bar"),
    GUIDE("guide", "Guide"),
    CHANNELS("channels", "Channel list"),
    GROUPS("groups", "Group list"),
    MULTIVIEW("multiview", "Several pictures"),
}

/**
 * What a key can do. The ids are what saved changes are written with: they stay, also when the words
 * or the Kotlin names change.
 */
enum class Action(
    val id: String,
    val label: String,
    /** Holding the key does it again and again: moving, and going through channels. */
    val repeats: Boolean = false,
    /** It leads back towards watching. */
    val back: Boolean = false,
    /** The settings can be reached from what it opens. */
    val settings: Boolean = false,
    /** The place it leads to. */
    val opens: Place? = null,
) {
    MOVE_UP("move.up", "Up", repeats = true),
    MOVE_DOWN("move.down", "Down", repeats = true),
    MOVE_LEFT("move.left", "Left", repeats = true),
    MOVE_RIGHT("move.right", "Right", repeats = true),
    FIRST("move.first", "To the first one"),
    SELECT("select", "Choose"),
    OPTIONS("options", "Options for what is chosen"),
    BACK("back", "Go back", back = true),

    CHANNEL_UP("channel.up", "Next channel", repeats = true),
    CHANNEL_DOWN("channel.down", "Channel before in the list", repeats = true),
    CHANNEL_LAST("channel.last", "Last watched channel"),
    LOOK_UP("channel.look-up", "Look at the next channel without switching", repeats = true),
    LOOK_DOWN("channel.look-down", "Look at the one before without switching", repeats = true),
    TUNE("channel.tune", "Watch the channel shown"),
    FAVORITE("channel.favorite", "Add to or remove from favorites"),
    NUMBER("channel.number", "Type a channel number"),
    VERSIONS("channel.versions", "Other versions of this channel"),

    BANNER("show.banner", "What is on"),
    CONTROLS("show.controls", "Time bar"),
    BANNER_CONTROLS("show.banner-controls", "What is on, with the time bar"),
    DETAILS("show.details", "About this program"),
    MENU("show.menu", "Menu", settings = true),
    RECENT("show.recent", "Recent channels", opens = Place.PANEL),
    HISTORY("show.history", "History"),

    CHANNELS_OVER("channels.over", "Channel list over the picture", opens = Place.CHANNELS),
    CHANNELS_BESIDE("channels.beside", "Channel list beside the picture", opens = Place.CHANNELS),
    GROUPS_OVER("groups.over", "Groups over the picture", opens = Place.GROUPS),
    GROUPS_BESIDE("groups.beside", "Groups beside the picture", opens = Place.GROUPS),
    SCHEDULE_OVER("schedule.over", "A channel's programs over the picture", opens = Place.CHANNELS),
    SCHEDULE_BESIDE("schedule.beside", "A channel's programs beside the picture", opens = Place.CHANNELS),
    GUIDE_OVER("guide.over", "Guide over the picture", opens = Place.GUIDE),
    GUIDE_BESIDE("guide.beside", "Guide", opens = Place.GUIDE),
    GUIDE_GROUPS_OVER("guide-groups.over", "Guide groups over the picture", opens = Place.GROUPS),
    GUIDE_GROUPS_BESIDE("guide-groups.beside", "Guide groups beside the picture", opens = Place.GROUPS),

    EARLIER("time.earlier", "Earlier", repeats = true),
    LATER("time.later", "Later", repeats = true),
    DAY_BACK("time.day-back", "A day earlier"),
    DAY_AHEAD("time.day-ahead", "A day later"),
    NOW("time.now", "Back to now"),
    PAGE_UP("page.up", "A page up", repeats = true),
    PAGE_DOWN("page.down", "A page down", repeats = true),
    GROUP_NEXT("group.next", "Next group"),
    GROUP_BEFORE("group.before", "Group before"),
    RETURN("player.return", "Back to full screen", back = true),

    PLAY_PAUSE("play.toggle", "Play or pause"),
    STOP("play.stop", "Stop"),
    RESTART("play.restart", "Start this program over"),
    LIVE("play.live", "Go to live"),
    SEEK_BACK("play.back", "Skip back", repeats = true),
    SEEK_AHEAD("play.ahead", "Skip ahead", repeats = true),
    SPEED("play.speed", "Playback speed"),
    ELSEWHERE("play.elsewhere", "Open in another app"),
    CAPTIONS("captions.toggle", "Subtitles on or off"),
    AUDIO("audio.tracks", "Sound track"),
    AUDIO_DELAY("audio.delay", "Sound timing"),
    PICTURE("picture.shape", "Picture shape"),
    CORNER("picture.corner", "Small picture in a corner"),
    OVER_APPS("picture.over-apps", "Keep the picture over other apps"),
    PRIVATE("play.private", "Watch privately"),
    STATS("stats.toggle", "Playback facts"),
    SLEEP("sleep.timer", "Sleep timer"),
    MULTIVIEW("multiview.open", "Several pictures", opens = Place.MULTIVIEW),
    RECORD("record.toggle", "Record or stop recording"),
    REMIND("remind.toggle", "Remind me"),

    VOLUME_UP("volume.up", "Volume up"),
    VOLUME_DOWN("volume.down", "Volume down"),
    MUTE("volume.mute", "Mute"),

    SEARCH("open.search", "Search"),
    HOME("open.home", "Home", settings = true),
    SECTIONS("open.sections", "Main menu", settings = true),
    SETTINGS("open.settings", "Settings", settings = true),
    RECORDINGS("open.recordings", "Recordings"),
    MOVIES("open.movies", "Movies"),
    SHOWS("open.shows", "Shows"),
    EXIT("app.exit", "Leave the app"),
    NOTHING("nothing", "Do nothing"),
    ;

    companion object {
        private val BY_ID = entries.associateBy { it.id }
        fun byId(id: String): Action? = BY_ID[id]
    }
}

/** A short press and a hold are two bindings of one key. */
enum class Press(val id: String) { SHORT("press"), HOLD("hold") }
