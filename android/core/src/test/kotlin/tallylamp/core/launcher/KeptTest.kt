package tallylamp.core.launcher

import kotlin.random.Random
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Card

/** Whose tiles there are, what a word in the launcher means, and what somebody has taken off there. */
class KeptTest {
    private val house = "http://tv.example/"
    private val both = setOf(Place.NEXT, Place.ROW)
    private val sam = Whose(house, "sam", both)
    private val mila = Whose(house, "mila", both)
    private var n = 0
    private val token = { "token-${n++}" }
    private fun tile(id: String, place: Place = Place.NEXT, updated: Long = 0, card: String = id) = Tile(place, id, Kind.FILM, id, "", Face(id), Card(card, "film", id), updated = updated)
    private fun tiles(vararg ids: String) = Tiles(ids.filter { !it.startsWith("c:") }.map { tile(it, updated = 100) }, ids.filter { it.startsWith("c:") }.map { tile(it, Place.ROW) })

    @Test
    fun `they are of whoever is on this screen, and nobody's where the app would ask`() {
        val s = Settings()
        assertEquals("both are on out of the box", sam, Whose.of(house, "sam", true, s))
        assertNull("asked at every start", Whose.of(house, "sam", true, s.with(All.Locks.ask, true)))
        assertNull("a PIN is asked for before the app opens", Whose.of(house, "sam", true, s, closed = true))
        assertNull("nobody was chosen", Whose.of(house, "", true, s))
        assertNull("signed out", Whose.of(house, "sam", false, s))
        assertNull(Whose.of("", "sam", true, s))
        assertEquals(setOf(Place.ROW), Whose.of(house, "sam", true, s.with(All.ThisTv.watchNext, false))?.places)
        assertEquals(setOf(Place.NEXT), Whose.of(house, "sam", true, s.with(All.ThisTv.row, false))?.places)
        assertNull("nothing is wanted", Whose.of(house, "sam", true, s.with(All.ThisTv.row, false).with(All.ThisTv.watchNext, false)))
    }

    @Test
    fun `a word means one thing to one person, and to nobody else anything`() {
        val a = Kept().with(sam, tiles("m:a", "m:b", "c:x"), token = token)
        val word = a.tokens.getValue("next/m:a")
        assertEquals("m:a", a.means(word, sam)?.id)
        assertNull("not to somebody else", a.means(word, mila))
        assertNull("nor in another house", a.means(word, sam.copy(address = "http://other.example/")))
        assertNull("nor when nobody is there", a.means(word, null))
        for (it in listOf(null, "", "next/m:a", "m:a", word.dropLast(1), word.uppercase())) assertNull("$it", a.means(it, sam))
        assertEquals("all are different", 3, a.tokens.values.toSet().size)

        val b = a.with(sam, tiles("m:b", "c:x", "m:new"), token = token)
        assertEquals("what stays keeps its word", a.tokens.getValue("next/m:b"), b.tokens.getValue("next/m:b"))
        assertNull("what is gone means nothing", b.means(word, sam))
        assertNull("nor when it comes back", a.with(sam, tiles("m:b"), token = token).with(sam, tiles("m:a"), token = token).means(word, sam))

        val theirs = b.with(mila, tiles("m:b"), token = token)
        assertNotEquals("the next person has words of their own", b.tokens["next/m:b"], theirs.tokens["next/m:b"])
        assertEquals("and no picture of the last one", emptyMap<String, Made>(), b.copy(pictures = mapOf("next/m:b" to Made("x", Face("x"), true))).with(mila, tiles("m:b"), token = token).pictures)
        assertNull(b.empty().means(b.tokens.getValue("next/m:b"), sam))
        val less = b.only(sam.copy(places = setOf(Place.ROW)))
        assertEquals("a switch takes one half", listOf("row/c:x"), less.tiles.all.map { it.key })
        assertNull(less.means(b.tokens.getValue("next/m:b"), sam))
        assertEquals("m:a", Json.decodeFromString(Kept.serializer(), Json.encodeToString(Kept.serializer(), a)).means(word, sam)?.id)
    }

    @Test
    fun `what was taken off stays off until they watch more of it`() {
        var k = Kept().with(sam, Tiles(listOf(tile("m:a", updated = 100), tile("s:x", card = "s:x/1/2"))), token = token).took(listOf("next/m:a", "next/s:x", "next/m:nothing"), now = 500)
        assertTrue(k.isOff(tile("m:a", updated = 100), 900_000))
        assertFalse("watched on, here or anywhere", k.isOff(tile("m:a", updated = 101), 501))
        assertTrue("the same next episode", k.isOff(tile("s:x", card = "s:x/1/2"), 501))
        assertFalse("that one was begun", k.isOff(tile("s:x", card = "s:x/1/2", updated = 502), 503))
        assertFalse("it was seen, and the next one is there", k.isOff(tile("s:x", card = "s:x/1/3"), 503))
        assertFalse("nobody has said anything about the others", k.isOff(tile("m:b", updated = 1), 501))

        k = k.empty()
        assertTrue("it holds for when they are back", k.copy(whose = sam).isOff(tile("m:a", updated = 100), 501))
        assertFalse("and is nobody else's", k.copy(whose = mila).isOff(tile("m:a", updated = 100), 501))
        assertEquals("another house knows nothing of it", emptyMap<String, Any>(), k.empty(left = true).off)
        val back = k.copy(whose = sam).with(sam, Tiles(listOf(tile("m:a", updated = 101))), token = token).tidied(501)
        assertEquals("what is back is not remembered", setOf("next/s:x"), back.off.getValue("sam").keys)
    }

    @Test
    fun `what somebody has put into watch next by hand stays there, with its word and its picture`() {
        val game = tile("c:x", Place.ROW).copy(until = 1000)
        val first = Kept().with(sam, Tiles(row = listOf(tile("m:a", Place.ROW), tile("m:b", Place.ROW), game)), token = token).let { it.copy(pictures = it.all.associate { t -> t.key to Made(t.id, t.face, true) }) }
        val hand = listOf("row/m:a", "row/c:x", "row/m:nobody-knows")
        val later = first.with(sam, Tiles(row = listOf(tile("m:c", Place.ROW))), hand, now = 900, token = token)
        assertEquals("the row has them no more", listOf("row/m:c", "row/m:a", "row/c:x"), later.all.map { it.key })
        assertEquals("m:a", later.means(first.tokens.getValue("row/m:a"), sam)?.id)
        assertNull(later.means(first.tokens.getValue("row/m:b"), sam))
        assertEquals(setOf("row/m:a", "row/c:x"), later.pictures.keys)
        val again = later.with(sam, Tiles(), hand, now = 1001, token = token)
        assertEquals("what is over goes", listOf("row/m:a"), again.all.map { it.key })
        assertEquals("until it stands there by itself", listOf("next/m:a"), again.with(sam, Tiles(listOf(tile("m:a", updated = 1))), hand, 1001, token = token).all.map { it.key })
        assertEquals("or is taken off", emptyList<Tile>(), again.with(sam, Tiles(), emptyList(), 1001, token = token).all)
        assertEquals("or Watch Next is not wanted", emptyList<Tile>(), again.only(sam.copy(places = setOf(Place.ROW))).all)
        assertEquals("it is nobody else's", emptyList<Tile>(), again.with(mila, Tiles(), hand, 1001, token = token).all)
        val now = later.with(sam, Tiles(row = listOf(tile("m:a", Place.ROW).copy(about = "new"))), hand, 1001, token = token)
        assertEquals("while the row has it too, both say the same", listOf("new"), now.all.map { it.about })
    }

    @Test
    fun `however long they do not watch more of it, it stays off`() {
        val day = 24 * 3600L
        val begun = tile("m:a", updated = 100)
        var k = Kept().with(sam, Tiles(listOf(begun)), token = token).took(listOf("next/m:a"), now = 0)
        for (d in 1..200L) {
            // The house lists it for as long as nobody goes on with it, so each time it is chosen, and left out.
            val (held, offered) = listOf(begun).partition { k.isOff(it, d * day) }
            k = k.with(sam, Tiles(offered), now = d * day, token = token).tidied(d * day, held)
            assertEquals("on day $d", emptyList<Tile>(), k.tiles.next)
        }
        assertFalse("then they do", k.isOff(tile("m:a", updated = 101), 201 * day))
        assertEquals("three months after the house has it no more it is forgotten", emptyMap<String, Any>(), k.with(sam, Tiles(), token = token).tidied(291 * day).off)

        val row = Kept().with(sam, tiles("c:x"), token = token).took(listOf("row/c:x"), now = 0)
        assertFalse("a tile of the row is offered again after a month, also when it was left out every day", row.tidied(29 * day, listOf(tile("c:x", Place.ROW))).copy(whose = sam).isOff(tile("c:x", Place.ROW), 31 * day))
    }

    @Test
    fun `a tile of the row that was taken off is not offered again for a month`() {
        val k = Kept().with(sam, tiles("c:x"), token = token).took(listOf("row/c:x"), now = 1000)
        assertTrue(k.isOff(tile("c:x", Place.ROW), 1000 + 29 * 24 * 3600))
        assertFalse(k.isOff(tile("c:x", Place.ROW), 1000 + 31 * 24 * 3600))
        assertEquals("nothing is remembered for ever", emptyMap<String, Any>(), k.with(sam, Tiles(), token = token).tidied(1000 + 91 * 24 * 3600L).off)
    }

    @Test
    fun `a picture has a name that nobody can guess, and that is all another app can ask for`() {
        val name = Names.picture(Random(3).nextBytes(16))
        assertEquals(name, Names.of("/$name"))
        val plain = name.removeSuffix(".jpg")
        val not = listOf(
            null, "", "/", name, "//$name", "/$name/", "/$name/..", "/../$name", "/tiles/$name", "/$plain", "/$plain.png", "/$plain.jpg.jpg", "/${plain.uppercase()}.jpg", "/${plain.dropLast(1)}.jpg", "/${plain}0.jpg",
            "/..%2F..%2Fsign-in", "/%2E%2E%2Fhouse.json", "/../tallylamp/sign-in", "/sign-in", "/house.json", "/$name\u0000", "/$name\n", "/%${plain.drop(1)}.jpg", "/*", "/${plain}xjpg",
        )
        for (it in not) assertNull("$it", Names.of(it))
        assertThrows(IllegalArgumentException::class.java) { Names.token(ByteArray(4)) }
    }
}
