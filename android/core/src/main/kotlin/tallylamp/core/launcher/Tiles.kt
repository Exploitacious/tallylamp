package tallylamp.core.launcher

import kotlinx.serialization.Serializable
import tallylamp.core.wire.Card

/** The two places on the box's home screen in which this app has something. */
@Serializable
enum class Place {
    /** "Watch Next": the box's own row, with the entries of every app. */
    NEXT,

    /** The row that is ours alone. */
    ROW,
}

@Serializable
enum class Kind { FILM, SHOW, EPISODE, RECORDING, CHANNEL, PROGRAM, GAME }

/**
 * What a tile's picture is made of. A launcher shows pictures alone, so what a tile is has to be in it. Two that are equal are one picture, and nothing is drawn again. Nothing here changes by
 * the minute: how much is left would be wrong before anybody looks.
 */
@Serializable
data class Face(
    val title: String,
    /** The quiet line under it. */
    val line: String = "",
    /** The end of that line, which is never cut off: "until 9:00 PM". */
    val until: String = "",
    /** Pictures of the house by their ids. The first of them that there is makes the tile: wide, else poster, else logo. */
    val wide: String = "",
    val poster: String = "",
    val logo: String = "",
    /** The channel behind a logo, or whose short name stands on the plate when it has none. */
    val channel: String = "",
    val plate: String = "",
    val tone: String = "",
    val hue: String = "",
    /** It is on the air. */
    val on: Boolean = false,
    /** The two sides of a game, the visitors first. */
    val sides: List<String> = emptyList(),
)

/** One tile, with everything that is told to the launcher about it. All times are unix seconds of the house. */
@Serializable
data class Tile(
    val place: Place,
    /** Names the thing for as long as it is one: a show keeps its tile from episode to episode, and a channel from program to program. */
    val id: String,
    val kind: Kind,
    val title: String,
    /** What is worth knowing first, and then what it is about. */
    val about: String,
    val face: Face,
    /** What OK does: it plays this, or opens its page. */
    val card: Card,
    val page: Boolean = false,
    val season: Int = 0,
    val number: Int = 0,
    /** Of an episode. */
    val name: String = "",
    val year: Int = 0,
    /** How long it is, and how far they are in it. */
    val secs: Long = 0,
    val at: Long = 0,
    /** The next episode of a show, which nobody has begun. */
    val next: Boolean = false,
    /** Where it stands in Watch Next: when they last watched. */
    val watched: Long = 0,
    /** The same as the house says it, 0 when it does not. */
    val updated: Long = 0,
    /** Of what is on now: from when, and until when the tile is true. */
    val from: Long = 0,
    val until: Long = 0,
) {
    /** One name among all tiles of both places. */
    val key: String get() = "${place.name.lowercase()}/$id"
}

/** What stands in both places, in its order. */
@Serializable
data class Tiles(val next: List<Tile> = emptyList(), val row: List<Tile> = emptyList()) {
    val all: List<Tile> get() = next + row

    /** Without what is over: when the house does not answer, what was there stays, but a game that has ended does not. */
    fun at(now: Long) = Tiles(next, row.filter { it.until == 0L || it.until > now })

    fun without(away: (Tile) -> Boolean) = Tiles(next.filterNot(away), row.filterNot(away))

    /** Without what somebody has switched off. */
    fun only(places: Set<Place>) = Tiles(if (Place.NEXT in places) next else emptyList(), if (Place.ROW in places) row else emptyList())

    /**
     * In how many seconds they are worth another look, while the app is closed: as the first of what is on now ends, and in half an hour at most. Not before ten minutes have passed: a box has better
     * things to do.
     */
    fun nextLook(now: Long): Long = ((row.mapNotNull { t -> t.until.takeIf { it > now } }.minOrNull() ?: Long.MAX_VALUE) - now).coerceIn(SOONEST, LATEST)

    companion object {
        const val SOONEST = 10 * 60L
        const val LATEST = 30 * 60L
    }
}
