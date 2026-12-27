package tallylamp.core.keys

import tallylamp.core.keys.Action.*

/** A key's two actions; null is a press that is not ours and goes to the system. */
internal data class Bound(val short: Action?, val hold: Action?) {
    fun of(press: Press) = if (press == Press.SHORT) short else hold
}

private fun MutableMap<Key, Bound>.on(key: Key, short: Action, hold: Action? = null) {
    this[key] = Bound(short, hold)
}

private fun MutableMap<Key, Bound>.numbers() = Key.DIGITS.forEach { on(it, NUMBER) }

private fun MutableMap<Key, Bound>.pages() {
    on(Key.REWIND, PAGE_UP)
    on(Key.FORWARD, PAGE_DOWN)
    on(Key.PAGE_UP, PAGE_UP)
    on(Key.PAGE_DOWN, PAGE_DOWN)
}

private fun MutableMap<Key, Bound>.playing() {
    on(Key.PLAY_PAUSE, PLAY_PAUSE, LIVE) // it does not wait for the finger all the same: see KeyEngine
    on(Key.REWIND, SEEK_BACK)
    on(Key.FORWARD, SEEK_AHEAD)
    on(Key.STOP, STOP)
    on(Key.RECORD, RECORD)
    on(Key.RED, RECORD)
    on(Key.AUDIO, AUDIO)
    on(Key.SUBTITLES, CAPTIONS)
    on(Key.BOOKMARK, FAVORITE)
    on(Key.YELLOW, FAVORITE)
    on(Key.LAST, CHANNEL_LAST)
    on(Key.BACKSPACE, CHANNEL_LAST)
    on(Key.PAGE_UP, CHANNEL_UP)
    on(Key.PAGE_DOWN, CHANNEL_DOWN)
    on(Key.NEXT, CHANNEL_UP)
    on(Key.PREVIOUS, CHANNEL_DOWN)
    on(Key.SEARCH, SEARCH)
}

/**
 * Keys out of the box: what the house is used to from the app it watches with now. Volume and mute are
 * left to the system everywhere, so that the receiver keeps answering them.
 */
internal val DEFAULTS: Map<Place, Map<Key, Bound>> = mapOf(
    Place.WATCHING to buildMap {
        on(Key.OK, RECENT, MENU)
        on(Key.BACK, GUIDE_BESIDE, HOME)
        // Neither has a second meaning when it is held: then the first one would have to wait for the finger, and a held key could not run through the channels.
        on(Key.UP, CHANNEL_UP)
        on(Key.DOWN, CHANNEL_DOWN)
        on(Key.LEFT, CHANNELS_OVER, CHANNELS_BESIDE)
        on(Key.RIGHT, CHANNEL_LAST, DETAILS)
        on(Key.MENU, MENU, SETTINGS)
        on(Key.INFO, BANNER)
        on(Key.GUIDE, GUIDE_BESIDE)
        on(Key.GREEN, GUIDE_BESIDE)
        on(Key.BLUE, GROUPS_OVER)
        playing()
        numbers()
    },
    Place.PANEL to buildMap {
        on(Key.OK, SELECT, OPTIONS)
        on(Key.BACK, BACK)
        on(Key.UP, MOVE_UP)
        on(Key.DOWN, MOVE_DOWN)
        on(Key.LEFT, MOVE_LEFT)
        on(Key.RIGHT, MOVE_RIGHT)
        on(Key.MENU, MENU)
        on(Key.INFO, DETAILS)
        on(Key.GUIDE, GUIDE_BESIDE)
        playing()
        numbers()
    },
    Place.GUIDE to buildMap {
        on(Key.OK, SELECT, OPTIONS)
        on(Key.BACK, BACK, RETURN)
        on(Key.UP, MOVE_UP)
        on(Key.DOWN, MOVE_DOWN)
        on(Key.LEFT, EARLIER, DAY_BACK)
        on(Key.RIGHT, LATER, DAY_AHEAD)
        on(Key.MENU, OPTIONS)
        on(Key.INFO, DETAILS)
        on(Key.GUIDE, RETURN)
        on(Key.GREEN, NOW)
        on(Key.BLUE, GROUPS_OVER)
        playing()
        pages()
        on(Key.NEXT, DAY_AHEAD)
        on(Key.PREVIOUS, DAY_BACK)
        numbers()
    },
    Place.CHANNELS to buildMap {
        on(Key.OK, SELECT, OPTIONS)
        on(Key.BACK, BACK)
        on(Key.UP, MOVE_UP)
        on(Key.DOWN, MOVE_DOWN)
        on(Key.LEFT, GROUPS_OVER)
        on(Key.RIGHT, SCHEDULE_OVER)
        on(Key.MENU, OPTIONS)
        on(Key.INFO, DETAILS)
        on(Key.GUIDE, GUIDE_BESIDE)
        on(Key.PLAY_PAUSE, PLAY_PAUSE)
        on(Key.BOOKMARK, FAVORITE)
        on(Key.YELLOW, FAVORITE)
        on(Key.BLUE, GROUPS_OVER)
        on(Key.SEARCH, SEARCH)
        pages()
        numbers()
    },
    Place.GROUPS to buildMap {
        on(Key.OK, SELECT, OPTIONS)
        on(Key.BACK, BACK)
        on(Key.UP, MOVE_UP)
        on(Key.DOWN, MOVE_DOWN)
        on(Key.LEFT, SECTIONS, FIRST)
        on(Key.RIGHT, MOVE_RIGHT)
        on(Key.MENU, OPTIONS)
        on(Key.GUIDE, GUIDE_BESIDE)
        on(Key.PLAY_PAUSE, PLAY_PAUSE)
        on(Key.SEARCH, SEARCH)
        pages()
        numbers()
    },
    Place.MULTIVIEW to buildMap {
        on(Key.OK, SELECT, OPTIONS)
        on(Key.BACK, BACK)
        on(Key.UP, MOVE_UP)
        on(Key.DOWN, MOVE_DOWN)
        on(Key.LEFT, MOVE_LEFT)
        on(Key.RIGHT, MOVE_RIGHT)
        on(Key.MENU, OPTIONS)
        on(Key.PLAY_PAUSE, PLAY_PAUSE)
        on(Key.REWIND, SEEK_BACK)
        on(Key.FORWARD, SEEK_AHEAD)
    },
)
