package tallylamp.core.keys

/** Where the person is; each place has its own keys. */
enum class Place(val id: String, val label: String) {
    /** Full screen. Everything else leads back here. */
    WATCHING("watching", "Full screen"),

    /** The recent channels and the time bar over the picture. */
    PANEL("panel", "Player controls"),
    GUIDE("guide", "Guide"),
    CHANNELS("channels", "Channel list"),
    GROUPS("groups", "Group list"),
    MULTIVIEW("multiview", "Multiview"),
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
    FIRST("move.first", "Go to first item"),
    SELECT("select", "Choose"),
    OPTIONS("options", "Open item menu"),
    BACK("back", "Go back", back = true),

    CHANNEL_UP("channel.up", "Next channel", repeats = true),
    CHANNEL_DOWN("channel.down", "Previous channel", repeats = true),
    CHANNEL_LAST("channel.last", "Last channel watched"),
    LOOK_UP("channel.look-up", "Preview next channel", repeats = true),
    LOOK_DOWN("channel.look-down", "Preview previous channel", repeats = true),
    TUNE("channel.tune", "Watch previewed channel"),
    FAVORITE("channel.favorite", "Add or remove favorite"),
    NUMBER("channel.number", "Enter channel number"),
    VERSIONS("channel.versions", "Channel feeds"),

    BANNER("show.banner", "Program info"),
    CONTROLS("show.controls", "Timeline"),
    BANNER_CONTROLS("show.banner-controls", "Program info and timeline"),
    DETAILS("show.details", "Program details"),
    MENU("show.menu", "Menu", settings = true),
    RECENT("show.recent", "Recent channels", opens = Place.PANEL),
    HISTORY("show.history", "History"),

    CHANNELS_OVER("channels.over", "Channels over video", opens = Place.CHANNELS),
    CHANNELS_BESIDE("channels.beside", "Channels beside video", opens = Place.CHANNELS),
    GROUPS_OVER("groups.over", "Groups over video", opens = Place.GROUPS),
    GROUPS_BESIDE("groups.beside", "Groups beside video", opens = Place.GROUPS),
    SCHEDULE_OVER("schedule.over", "Schedule over video", opens = Place.CHANNELS),
    SCHEDULE_BESIDE("schedule.beside", "Schedule beside video", opens = Place.CHANNELS),
    GUIDE_OVER("guide.over", "Guide over video", opens = Place.GUIDE),
    GUIDE_BESIDE("guide.beside", "Guide", opens = Place.GUIDE),
    GUIDE_GROUPS_OVER("guide-groups.over", "Guide groups over video", opens = Place.GROUPS),
    GUIDE_GROUPS_BESIDE("guide-groups.beside", "Guide groups beside video", opens = Place.GROUPS),

    EARLIER("time.earlier", "Earlier", repeats = true),
    LATER("time.later", "Later", repeats = true),
    DAY_BACK("time.day-back", "Previous day"),
    DAY_AHEAD("time.day-ahead", "Next day"),
    NOW("time.now", "Back to now"),
    PAGE_UP("page.up", "Page up", repeats = true),
    PAGE_DOWN("page.down", "Page down", repeats = true),
    GROUP_NEXT("group.next", "Next group"),
    GROUP_BEFORE("group.before", "Previous group"),
    RETURN("player.return", "Back to full screen", back = true),

    PLAY_PAUSE("play.toggle", "Play or pause"),
    STOP("play.stop", "Stop"),
    RESTART("play.restart", "Start over"),
    LIVE("play.live", "Go live"),
    SEEK_BACK("play.back", "Skip back", repeats = true),
    SEEK_AHEAD("play.ahead", "Skip forward", repeats = true),
    SPEED("play.speed", "Playback speed"),
    ELSEWHERE("play.elsewhere", "Play in another app"),
    CAPTIONS("captions.toggle", "Subtitles on or off"),
    AUDIO("audio.tracks", "Audio track"),
    AUDIO_DELAY("audio.delay", "Audio delay"),
    PICTURE("picture.shape", "Picture shape"),
    CORNER("picture.corner", "Picture in picture"),
    OVER_APPS("picture.over-apps", "Show over other apps"),
    PRIVATE("play.private", "Watch privately"),
    STATS("stats.toggle", "Playback statistics"),
    SLEEP("sleep.timer", "Sleep timer"),
    MULTIVIEW("multiview.open", "Multiview", opens = Place.MULTIVIEW),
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
    EXIT("app.exit", "Exit Tallylamp"),
    NOTHING("nothing", "Do nothing"),
    ;

    companion object {
        private val BY_ID = entries.associateBy { it.id }
        fun byId(id: String): Action? = BY_ID[id]
    }
}

/** A short press and a hold are two bindings of one key. */
enum class Press(val id: String) { SHORT("press"), HOLD("hold") }
