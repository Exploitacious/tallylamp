package tallylamp.core.keys

/**
 * A key of a remote, by our own name: what saved changes are written with, so the names never change.
 * A key nobody has named here keeps Android's number ("code:123"), so that it can still be given an action.
 */
data class Key(val id: String) {
    /** 0 to 9 for a number key, else -1. */
    val digit: Int get() = if (id.length == 1 && id[0] in '0'..'9') id[0] - '0' else -1

    val label: String get() = LABELS[this] ?: if (digit >= 0) id else "Button ${id.removePrefix("code:")}"

    companion object {
        val OK = Key("ok")
        val BACK = Key("back")
        val UP = Key("up")
        val DOWN = Key("down")
        val LEFT = Key("left")
        val RIGHT = Key("right")
        val MENU = Key("menu")
        val PLAY_PAUSE = Key("play")
        val REWIND = Key("rewind")
        val FORWARD = Key("forward")
        val STOP = Key("stop")
        val RECORD = Key("record")
        val NEXT = Key("next")
        val PREVIOUS = Key("previous")
        val PAGE_UP = Key("page-up")
        val PAGE_DOWN = Key("page-down")
        val LAST = Key("last-channel")
        val INFO = Key("info")
        val GUIDE = Key("guide")
        val AUDIO = Key("audio")
        val SUBTITLES = Key("subtitles")
        val BOOKMARK = Key("bookmark")
        val BACKSPACE = Key("backspace")
        val SEARCH = Key("search")
        val RED = Key("red")
        val GREEN = Key("green")
        val YELLOW = Key("yellow")
        val BLUE = Key("blue")
        val MUTE = Key("mute")
        val VOLUME_UP = Key("volume-up")
        val VOLUME_DOWN = Key("volume-down")
        val DIGITS: List<Key> = (0..9).map { Key(it.toString()) }

        /** What the Shield's own remote can send to an app. Nothing may need a key that is not one of these. */
        val SHIELD: List<Key> = listOf(OK, BACK, UP, DOWN, LEFT, RIGHT, PLAY_PAUSE, REWIND, FORWARD)

        private val LABELS = mapOf(
            OK to "OK", BACK to "Back", UP to "Up", DOWN to "Down", LEFT to "Left", RIGHT to "Right",
            MENU to "Menu", PLAY_PAUSE to "Play/pause", REWIND to "Rewind", FORWARD to "Fast forward",
            STOP to "Stop", RECORD to "Record", NEXT to "Next", PREVIOUS to "Previous",
            PAGE_UP to "Channel up", PAGE_DOWN to "Channel down", LAST to "Last channel", INFO to "Info",
            GUIDE to "Guide", AUDIO to "Audio", SUBTITLES to "Subtitles", BOOKMARK to "Bookmark",
            BACKSPACE to "Delete", SEARCH to "Search", RED to "Red", GREEN to "Green", YELLOW to "Yellow",
            BLUE to "Blue", MUTE to "Mute", VOLUME_UP to "Volume up", VOLUME_DOWN to "Volume down",
        )

        /** Android's KeyEvent.KEYCODE_* numbers. Core has no Android to take them from. */
        private val ANDROID: Map<Int, Key> = buildMap {
            fun put(key: Key, vararg codes: Int) = codes.forEach { this[it] = key }
            put(OK, 23, 66, 160, 96) // center, enter, keypad enter, a game pad's A
            put(BACK, 4, 111, 97) // back, escape, a game pad's B
            put(UP, 19)
            put(DOWN, 20)
            put(LEFT, 21)
            put(RIGHT, 22)
            put(MENU, 82)
            put(PLAY_PAUSE, 85, 126, 127)
            put(STOP, 86)
            put(NEXT, 87)
            put(PREVIOUS, 88)
            put(REWIND, 89, 273)
            put(FORWARD, 90, 272)
            put(RECORD, 130)
            put(PAGE_UP, 92, 166)
            put(PAGE_DOWN, 93, 167)
            put(LAST, 229)
            put(INFO, 165)
            put(GUIDE, 172)
            put(AUDIO, 222)
            put(SUBTITLES, 175)
            put(BOOKMARK, 174)
            put(BACKSPACE, 67)
            put(SEARCH, 84)
            put(RED, 183)
            put(GREEN, 184)
            put(YELLOW, 185)
            put(BLUE, 186)
            put(MUTE, 164)
            put(VOLUME_UP, 24)
            put(VOLUME_DOWN, 25)
            for (n in 0..9) put(DIGITS[n], 7 + n, 144 + n)
        }

        fun ofAndroid(code: Int): Key = ANDROID[code] ?: Key("code:$code")
    }
}
