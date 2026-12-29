package tallylamp.core.keys

/** One press that a preset gives another meaning than it has now. */
data class KeyChange(val place: Place, val key: Key, val press: Press, val was: Action?, val becomes: Action?)

/** All keys at once, for somebody who does not want to go through the table one by one. */
enum class KeyPreset(val id: String, val label: String, val about: String, /** What is said once it holds. */ val done: String, private val gives: List<Gives> = emptyList()) {
    OURS("ours", "Default buttons", "The remote buttons as Tallylamp sets them up.", "The remote buttons are back to default."),

    /** For a thumb that has held a remote with TiviMate for years. Only what differs from ours stands here. */
    TIVIMATE(
        "tivimate", "Buttons as in TiviMate", "For anyone used to the TiviMate remote layout.", "The remote buttons now work as in TiviMate.",
        listOf(
            Gives(Place.WATCHING, Key.UP, Press.HOLD, Action.HISTORY),
            Gives(Place.WATCHING, Key.DOWN, Press.HOLD, Action.SEARCH),
            Gives(Place.WATCHING, Key.PAGE_UP, Press.SHORT, Action.LOOK_UP),
            Gives(Place.WATCHING, Key.PAGE_DOWN, Press.SHORT, Action.LOOK_DOWN),
            Gives(Place.WATCHING, Key.MENU, Press.HOLD, Action.GUIDE_OVER),
            Gives(Place.WATCHING, Key.BACK, Press.HOLD, Action.STOP),
            Gives(Place.GUIDE, Key.PLAY_PAUSE, Press.SHORT, Action.DETAILS),
            Gives(Place.GUIDE, Key.PLAY_PAUSE, Press.HOLD, Action.ELSEWHERE),
            Gives(Place.GUIDE, Key.STOP, Press.SHORT, Action.FAVORITE),
            Gives(Place.GUIDE, Key.MENU, Press.HOLD, Action.SEARCH),
            Gives(Place.GUIDE, Key.GUIDE, Press.SHORT, Action.GROUPS_OVER),
            Gives(Place.GUIDE, Key.BACKSPACE, Press.SHORT, Action.RETURN),
        ),
    ),
    ;

    private class Gives(val place: Place, val key: Key, val press: Press, val action: Action?)

    val keys: KeyMap by lazy { gives.fold(KeyMap.DEFAULT) { map, g -> map.trying(g.place, g.key, g.press, g.action) } }

    /** What is different after it, in the order of the places and of the remote: also what somebody has given to keys by hand, because all of it goes. */
    fun changes(from: KeyMap): List<KeyChange> = Place.entries.flatMap { place ->
        (keys.keys(place) + from.keys(place)).distinct().flatMap { key ->
            Press.entries.mapNotNull { press ->
                KeyChange(place, key, press, from.action(place, key, press), keys.action(place, key, press)).takeIf { it.was != it.becomes }
            }
        }
    }

    /**
     * Up or Down has a second meaning when it is held, and had none before. Then a short press has to wait until the finger is gone, and a held one does not run through the channels any more: whoever changes to that is told so first.
     */
    fun makesArrowsWait(from: KeyMap): Boolean = ARROWS.any { from.action(Place.WATCHING, it, Press.HOLD) == null && keys.action(Place.WATCHING, it, Press.HOLD) != null }

    companion object {
        private val ARROWS = listOf(Key.UP, Key.DOWN)

        /** The one that holds now; null when somebody has changed keys by hand. */
        fun of(map: KeyMap): KeyPreset? = entries.firstOrNull { it.keys == map }
    }
}
