package tallylamp.core.launcher

import kotlinx.serialization.Serializable
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings

/**
 * Whose tiles stand on the box's home screen, and in which places. The launcher shows no more than the app itself shows to whoever picks up the remote, so where the app would ask who is watching,
 * or for a PIN before it opens ([closed]), there is nobody ([of] is null), and there are no tiles.
 */
@Serializable
data class Whose(val address: String, val person: String, val places: Set<Place>) {
    companion object {
        fun of(address: String, person: String, signedIn: Boolean, s: Settings, closed: Boolean = false): Whose? {
            val places = setOfNotNull(Place.NEXT.takeIf { s[All.ThisTv.watchNext] }, Place.ROW.takeIf { s[All.ThisTv.row] })
            return if (address.isEmpty() || person.isEmpty() || !signedIn || s[All.Locks.ask] || closed || places.isEmpty()) null else Whose(address, person, places)
        }
    }
}

/** A picture that is made: its name, and what it was made of. [whole] is false when one of the house's pictures did not come, and then it is worth another try. */
@Serializable
data class Made(val name: String, val face: Face, val whole: Boolean, val style: Int = 0)

/**
 * Somebody has taken a tile off in the launcher. It stays off until they watch more of it, here or anywhere: [card] is what the tile would have played, [updated] how far the house knew they
 * were, [since] when that was noticed, or in Watch Next when the house last had something that was left out because of it.
 */
@Serializable
data class Off(val card: String, val updated: Long, val since: Long) {
    fun holds(t: Tile, now: Long): Boolean = when {
        // What is on, picked or recorded is not watched on. After a month it may be tried again.
        t.place == Place.ROW -> now - since < 30 * 24 * 3600L
        t.updated > 0 -> t.updated <= updated
        else -> t.card.key == card // the next episode, still the same one
    }
}

/**
 * What the box keeps about its home screen. The launcher is given nothing but random words: a token for each tile, and a name for each picture. What they mean stands here alone, so an intent from
 * anywhere else opens nothing.
 */
@Serializable
data class Kept(
    val whose: Whose? = null,
    /** Something of ours may stand in the launcher. It is said before the first of it is put there, and taken back when the last of it is gone. */
    val there: Boolean = false,
    val tiles: Tiles = Tiles(),
    /** Tiles of the row that somebody has put into Watch Next by hand. */
    val added: List<Tile> = emptyList(),
    /** By [Tile.key]. */
    val tokens: Map<String, String> = emptyMap(),
    val pictures: Map<String, Made> = emptyMap(),
    /** By person, and there by [Tile.key]: it holds when they are back. */
    val off: Map<String, Map<String, Off>> = emptyMap(),
) {
    /** What a press on a tile means, null when it is none of ours or not of whoever is here. */
    fun means(token: String?, whose: Whose?): Tile? =
        if (token == null || whose == null || whose.address != this.whose?.address || whose.person != this.whose.person) null
        else tokens.entries.firstOrNull { it.value == token }?.let { (key, _) -> all.firstOrNull { it.key == key } }

    /** All that has a word and a picture. */
    val all: List<Tile> get() = (tiles.all + added).distinctBy { it.key }

    /** Nobody's any more. What they had taken off is remembered, unless the app has [left] that house. */
    fun empty(left: Boolean = false) = Kept(there = there, off = if (left) emptyMap() else off)

    /** Without what stands in a place that is switched off now. */
    fun only(whose: Whose): Kept = with(whose, tiles.only(whose.places), added.map { it.key }) { error("there is a token for each of them") }

    /**
     * These stand there from now on. What stood there before keeps its token, and nothing else has one.
     *
     * [byHand]: the tiles of the row that somebody has put into Watch Next themselves, which the box does with a copy of them. They stay there, with their word and their picture, also when the row has
     * them no more: until they are taken off again, are over at [now], stand there by themselves, or are [refused] ([Choosing.refused]).
     */
    fun with(whose: Whose, next: Tiles, byHand: Collection<String> = emptyList(), now: Long = 0, refused: Set<String> = emptySet(), token: () -> String): Kept {
        val same = whose.person == this.whose?.person && whose.address == this.whose.address
        val had = if (same) this else Kept()
        val stays = if (Place.NEXT !in whose.places) emptyList() else (next.row + had.tiles.row + had.added).distinctBy { it.key }.filter { t -> t.key in byHand && t.key !in refused && (t.until == 0L || t.until > now) && next.next.none { it.id == t.id } }
        val it = copy(whose = whose, tiles = next, added = stays)
        return it.copy(tokens = it.all.associate { t -> t.key to (had.tokens[t.key] ?: token()) }, pictures = had.pictures.filterKeys { key -> it.all.any { t -> t.key == key } })
    }

    /** The launcher says that these were taken off. */
    fun took(keys: Collection<String>, now: Long): Kept {
        val person = whose?.person ?: return this
        val new = tiles.all.filter { it.key in keys }.associate { it.key to Off(it.card.key, it.updated, now) }
        return if (new.isEmpty()) this else copy(off = off + (person to off[person].orEmpty() + new))
    }

    fun isOff(t: Tile, now: Long): Boolean = off[whose?.person]?.get(t.key)?.holds(t, now) == true

    /**
     * What is back is not remembered any more, nor what nobody has met for three months. [held]: what the house has and was left out just now, because somebody had taken it off. In Watch Next that holds
     * for as long as the house has it, which may be years. In the row it is a month from when it was taken off, whatever the house has.
     */
    fun tidied(now: Long, held: Collection<Tile> = emptyList()): Kept {
        val person = whose?.person ?: return this
        val met = held.filter { it.place == Place.NEXT }.map { it.key }.toSet()
        val mine = off[person].orEmpty().mapValues { (key, o) -> if (key in met) o.copy(since = now) else o }.filter { (key, o) -> now - o.since < 90 * 24 * 3600L && tiles.all.none { it.key == key } }
        return copy(off = if (mine.isEmpty()) off - person else off + (person to mine))
    }
}

/** The names of the pictures, which are all that another app can ask for. */
object Names {
    private const val LONG = 32
    private const val END = ".jpg"
    private val NAME = Regex("/([0-9a-f]{$LONG})\\$END")

    /** A word that nobody can guess: thirty-two letters out of sixteen random [bytes]. */
    fun token(bytes: ByteArray): String = bytes.joinToString("") { "%02x".format(it) }.also { require(it.length == LONG) }
    fun picture(bytes: ByteArray): String = token(bytes) + END

    /** The file of a picture, by the path of an address as it was written, or null: not a name with a way in it, nothing encoded, no other ending. */
    fun of(path: String?): String? = path?.let(NAME::matchEntire)?.let { it.groupValues[1] + END }
}
