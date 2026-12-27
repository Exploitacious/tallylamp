package tallylamp.core.settings

// What there is to choose from, for the settings in [All]. The ids are written down and stay.

enum class Opens(override val id: String, override val label: String) : Named {
    LAST("last", "The last channel"),
    CHANNEL("channel", "One channel, always"),
    GUIDE("guide", "The guide"),
    HOME("home", "Home"),
    AS_LEFT("as-left", "As it was left"),
}

enum class PictureShape(override val id: String, override val label: String) : Named {
    FIT("fit", "Whole picture"),
    FILL("fill", "Fill the screen, cut the edges"),
    ZOOM("zoom", "A little larger"),
    STRETCH("stretch", "Stretched"),
    ONE_TO_ONE("dots", "Dot for dot"),
}

enum class BetweenChannels(override val id: String, override val label: String) : Named {
    PLAY_ON("play-on", "The last channel plays on"),
    HOLD("hold", "Its last picture stands"),
    BLACK("black", "Black"),
}

enum class SoundWay(override val id: String, override val label: String) : Named {
    PASS("as-it-is", "As it comes, to the receiver"),
    UNPACK("unpacked", "Unpacked by this box"),
    STEREO("stereo", "Two channels"),
}

enum class HouseQuality(override val id: String, override val label: String) : Named {
    ORIGINAL("original", "As it comes"),
    AUTO("auto", "What the house thinks best"),
    HD("720", "720p, for a slow network"),
    SD("480", "480p"),
}

enum class Memory(override val id: String, override val label: String) : Named {
    SMALL("small", "Small, for a box with little memory"),
    NORMAL("normal", "Normal"),
    LARGE("large", "Large, for a network that stutters"),
}

enum class Elsewhere(override val id: String, override val label: String) : Named {
    NEVER("never", "Never"),
    TITLES("titles", "For movies and shows"),
    ALWAYS("always", "For everything"),
}

/** Which of several pictures is heard. */
enum class SoundGoes(override val id: String, override val label: String) : Named {
    WITH_RING("ring", "From the one that has the ring"),
    STAYS("stays", "From the one it was given to"),
}

enum class FirstOk(override val id: String, override val label: String) : Named {
    WINDOW("window", "Plays it in the small picture, again for the full screen"),
    FULL("full", "Goes to the full screen"),
}

enum class FromNow(override val id: String, override val label: String) : Named {
    GROUPS("groups", "Opens the groups"),
    PAST("past", "Goes back where the past can be played"),
}

enum class Order(override val id: String, override val label: String) : Named {
    NUMBER("number", "As the house lists them"),
    NAME("name", "By name"),
    NUMBERS("numbers", "By number"),
    PROVIDER("provider", "As the provider lists them"),
    ADDED("added", "Newest first"),
    WATCHED("watched", "Most watched first"),
    HAND("hand", "By hand"),
}

/** The order of the groups themselves, where nobody has moved them by hand. */
enum class GroupsBy(override val id: String, override val label: String) : Named {
    OURS("ours", "Kinds and countries first"),
    PROVIDER("provider", "The provider's groups first"),
    NAME("name", "By name"),
}

enum class When(override val id: String, override val label: String) : Named {
    ALWAYS("always", "Always"),
    CHANGE("change", "On a channel change"),
    NEVER("never", "Never"),
}

enum class BannerLook(override val id: String, override val label: String) : Named {
    OPEN("open", "Across the picture"),
    CARD("card", "On a card"),
}

enum class Edge(override val id: String, override val label: String) : Named { BOTTOM("bottom", "At the bottom"), TOP("top", "At the top") }

enum class Corner(override val id: String, override val label: String) : Named {
    TOP_LEFT("top-left", "Top left"),
    TOP("top", "Top"),
    TOP_RIGHT("top-right", "Top right"),
    BOTTOM_LEFT("bottom-left", "Bottom left"),
    BOTTOM("bottom", "Bottom"),
    BOTTOM_RIGHT("bottom-right", "Bottom right"),
}

enum class Size(override val id: String, override val label: String) : Named { SMALL("small", "Small"), NORMAL("normal", "Normal"), LARGE("large", "Large") }

enum class SeeThrough(override val id: String, override val label: String) : Named {
    NONE("none", "Not at all"),
    LITTLE("little", "A little"),
    HALF("half", "Half"),
    MOST("most", "Mostly"),
}

enum class ListForm(override val id: String, override val label: String) : Named { OVER("over", "Over the picture"), BESIDE("beside", "Beside a smaller picture") }

enum class Then(override val id: String, override val label: String) : Named { NOTHING("nothing", "It goes away"), SWITCH("switch", "The channel changes") }

enum class RecordingOrder(override val id: String, override val label: String) : Named { DATE("date", "Newest first"), NAME("name", "By name"), SIZE("size", "Largest first") }

enum class Theme(override val id: String, override val label: String) : Named {
    EVENING("evening", "Evening"),
    BLACK("black", "Black"),
}

/** The glass everything stands on. The hue only: how light it is belongs to the theme, so that words stay readable on all of them. */
enum class Glass(override val id: String, override val label: String) : Named {
    TUBE("tube", "Tube"),
    NIGHT("night", "Night blue"),
    PLUM("plum", "Plum"),
    WOOD("wood", "Wood"),
    STONE("stone", "Stone"),
}

/** The ring around what has focus, and the button that matters most. The colors that say what kind of program it is stay as they are. */
enum class Accent(override val id: String, override val label: String) : Named {
    LIGHT("light", "Light"),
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

/** The round buttons over the picture, in the order they have out of the box (Settings, Banner and lists). */
enum class MenuButton(override val id: String, override val label: String) : Named {
    SEARCH("search", "Search"),
    CHANNELS("channels", "Channels"),
    FAVORITE("favorite", "Favorite"),
    RECORD("record", "Record"),
    SUBTITLES("subtitles", "Subtitles"),
    SOUND("sound", "Sound"),
    PICTURE("picture", "Picture"),
    VERSIONS("versions", "Other versions"),
    SLEEP("sleep", "Sleep timer"),
    MULTIVIEW("multiview", "Several pictures"),
    CORNER("corner", "Corner picture"),
    OVER_APPS("over-apps", "Keep it over other apps"),
    ELSEWHERE("elsewhere", "Play in another app"),
    PRIVATE("private", "Watch privately"),
    SCREENS("screens", "Screens"),
    FACTS("facts", "Facts"),
    RECORDINGS("recordings", "Recordings"),
    MOVIES("movies", "Movies"),
    SHOWS("shows", "Shows"),
    SETTINGS("settings", "Settings"),
    LEAVE("leave", "Leave the app"),
}
