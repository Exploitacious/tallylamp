package tallylamp.core.keys

import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings

/**
 * What a key does over the full picture, where that depends on what plays: in a film, a recording or a program from the past the arrows skip, because there is no next channel to go to. The
 * key table says what a key does on a channel; these are the few switches beside it (Settings, Remote). [past]: something that is over is played, with an end.
 */
fun bent(action: Action, key: Key, press: Press, on: Running, past: Boolean, s: Settings): Action {
    if (press != Press.SHORT || on == Running.NOTHING) return action
    val skips = on == Running.TITLE || past
    return when (key) {
        Key.LEFT -> if (if (skips) s[All.Remote.sides] else s[All.Remote.liveLeft]) Action.SEEK_BACK else action
        Key.RIGHT -> if (skips && s[All.Remote.sides]) Action.SEEK_AHEAD else action
        Key.DOWN -> if (if (skips) s[All.Remote.upDown] else s[All.Remote.liveDown]) Action.SEEK_BACK else action
        Key.UP -> if (skips && s[All.Remote.upDown]) Action.SEEK_AHEAD else action
        Key.REWIND, Key.FORWARD -> if (!skips && !s[All.Remote.liveKeys] && action in setOf(Action.SEEK_BACK, Action.SEEK_AHEAD)) Action.BANNER else action
        else -> action
    }.let {
        // Nobody zaps out of a film by a key that means a channel; the banner says what is on.
        if (on == Running.TITLE && it in setOf(Action.CHANNEL_UP, Action.CHANNEL_DOWN)) Action.CONTROLS else it
    }
}
