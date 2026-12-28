package tallylamp.core.settings

// What there is to choose from, for the settings in [All]. The ids are written down and stay.

enum class Opens(override val id: String, override val label: String) : Named {
    LAST("last", "Last channel"),
    CHANNEL("channel", "Specific channel"),
    GUIDE("guide", "Guide"),
    HOME("home", "Home"),
    AS_LEFT("as-left", "Last screen"),
}

enum class PictureShape(override val id: String, override val label: String) : Named {
    FIT("fit", "Fit to screen"),
    FILL("fill", "Fill and crop"),
    ZOOM("zoom", "Zoom"),
    STRETCH("stretch", "Stretch"),
    ONE_TO_ONE("dots", "Actual size"),
}

enum class BetweenChannels(override val id: String, override val label: String) : Named {
    PLAY_ON("play-on", "Keep playing the previous channel"),
    HOLD("hold", "Freeze the last frame"),
    BLACK("black", "Show a black screen"),
}

enum class SoundWay(override val id: String, override val label: String) : Named {
    PASS("as-it-is", "Passthrough"),
    UNPACK("unpacked", "Decode on this device"),
    STEREO("stereo", "Stereo"),
}

enum class HouseQuality(override val id: String, override val label: String) : Named {
    ORIGINAL("original", "Original"),
    AUTO("auto", "Automatic"),
    HD("720", "720p"),
    SD("480", "480p"),
}

enum class Memory(override val id: String, override val label: String) : Named {
    SMALL("small", "Small"),
    NORMAL("normal", "Normal"),
    LARGE("large", "Large"),
}

enum class Elsewhere(override val id: String, override val label: String) : Named {
    NEVER("never", "Tallylamp"),
    TITLES("titles", "Another app for movies and shows"),
    ALWAYS("always", "Another app"),
}

/** Which of several pictures is heard. */
enum class SoundGoes(override val id: String, override val label: String) : Named {
    WITH_RING("ring", "The highlighted video"),
    STAYS("stays", "The video you chose"),
}

enum class FirstOk(override val id: String, override val label: String) : Named {
    WINDOW("window", "Preview first, then full screen"),
    FULL("full", "Open full screen"),
}

enum class FromNow(override val id: String, override val label: String) : Named {
    GROUPS("groups", "Open channel groups"),
    PAST("past", "Go to earlier programs"),
}

enum class Order(override val id: String, override val label: String) : Named {
    NUMBER("number", "Server order"),
    NAME("name", "By name"),
    NUMBERS("numbers", "By number"),
    PROVIDER("provider", "Provider order"),
    ADDED("added", "Newest first"),
    WATCHED("watched", "Most watched first"),
    HAND("hand", "Custom order"),
}

/** The order of the groups themselves, where nobody has moved them by hand. */
enum class GroupsBy(override val id: String, override val label: String) : Named {
    OURS("ours", "Categories and countries first"),
    PROVIDER("provider", "Provider groups first"),
    NAME("name", "By name"),
}

enum class When(override val id: String, override val label: String) : Named {
    ALWAYS("always", "Always"),
    CHANGE("change", "When changing channels"),
    NEVER("never", "Never"),
}

enum class BannerLook(override val id: String, override val label: String) : Named {
    OPEN("open", "Full width"),
    CARD("card", "Compact card"),
}

enum class Edge(override val id: String, override val label: String) : Named { BOTTOM("bottom", "Bottom"), TOP("top", "Top") }

enum class Corner(override val id: String, override val label: String) : Named {
    TOP_LEFT("top-left", "Top left"),
    TOP("top", "Top center"),
    TOP_RIGHT("top-right", "Top right"),
    BOTTOM_LEFT("bottom-left", "Bottom left"),
    BOTTOM("bottom", "Bottom center"),
    BOTTOM_RIGHT("bottom-right", "Bottom right"),
}

enum class Size(override val id: String, override val label: String) : Named { SMALL("small", "Small"), NORMAL("normal", "Medium"), LARGE("large", "Large") }

enum class SeeThrough(override val id: String, override val label: String) : Named {
    NONE("none", "Opaque"),
    LITTLE("little", "Slightly transparent"),
    HALF("half", "Half transparent"),
    MOST("most", "Mostly transparent"),
}

enum class ListForm(override val id: String, override val label: String) : Named { OVER("over", "Over video"), BESIDE("beside", "Beside video") }

enum class Then(override val id: String, override val label: String) : Named { NOTHING("nothing", "Dismiss the reminder"), SWITCH("switch", "Switch to the channel") }

enum class RecordingOrder(override val id: String, override val label: String) : Named { DATE("date", "Newest first"), NAME("name", "By name"), SIZE("size", "Largest first") }

enum class Theme(override val id: String, override val label: String) : Named {
    EVENING("evening", "Dark"),
    BLACK("black", "Black"),
}

/** The glass everything stands on. The hue only: how light it is belongs to the theme, so that words stay readable on all of them. */
enum class Glass(override val id: String, override val label: String) : Named {
    TUBE("tube", "Slate"),
    NIGHT("night", "Midnight"),
    PLUM("plum", "Plum"),
    WOOD("wood", "Warm wood"),
    STONE("stone", "Stone"),
}

/** The ring around what has focus, and the button that matters most. The colors that say what kind of program it is stay as they are. */
enum class Accent(override val id: String, override val label: String) : Named {
    LIGHT("light", "White"),
    PINK("pink", "Pink"),
    PURPLE("purple", "Purple"),
    INDIGO("indigo", "Indigo"),
    BLUE("blue", "Blue"),
    CYAN("cyan", "Cyan"),
    TEAL("teal", "Teal"),
    GREEN("green", "Green"),
    LIME("lime", "Lime"),
    YELLOW("yellow", "Yellow"),
    AMBER("amber", "Amber"),
}

/** The round buttons over the picture, in the order they have by default (Settings, Channel info and lists). */
enum class MenuButton(override val id: String, override val label: String) : Named {
    SEARCH("search", "Search"),
    CHANNELS("channels", "Channels"),
    FAVORITE("favorite", "Favorite"),
    RECORD("record", "Record"),
    SUBTITLES("subtitles", "Subtitles"),
    SOUND("sound", "Audio"),
    PICTURE("picture", "Picture"),
    VERSIONS("versions", "Other versions"),
    SLEEP("sleep", "Sleep timer"),
    MULTIVIEW("multiview", "Multiview"),
    CORNER("corner", "Picture in picture"),
    OVER_APPS("over-apps", "Keep over other apps"),
    ELSEWHERE("elsewhere", "Play in another app"),
    PRIVATE("private", "Watch privately"),
    SCREENS("screens", "Devices"),
    FACTS("facts", "Playback statistics"),
    RECORDINGS("recordings", "Recordings"),
    MOVIES("movies", "Movies"),
    SHOWS("shows", "Shows"),
    SETTINGS("settings", "Settings"),
    LEAVE("leave", "Exit Tallylamp"),
}
