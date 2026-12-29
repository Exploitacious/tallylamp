package tallylamp.core.settings

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.guide.logosShown
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press

class SettingsTest {
    @org.junit.Test
    fun `Undo gives back what a reset took and leaves what was chosen since`() {
        val had = Settings().with(All.Guide.numbers, true).with(All.Guide.hours, 4).with(All.Picture.shape, PictureShape.FILL)
            .with(All.Picture.shape, PictureShape.STRETCH, "c:a")
        val reset = had.without(All.Guide.numbers).without(All.Picture.shape)
        // After the reset: the preview is turned off, and one channel gets a shape anew.
        val since = reset.with(All.Guide.window, false).with(All.Picture.shape, PictureShape.ZOOM, "c:a")
        val back = since.undone(had, reset)
        org.junit.Assert.assertEquals("what the reset took is back", true, back[All.Guide.numbers])
        org.junit.Assert.assertEquals("what was chosen since stays", false, back[All.Guide.window])
        org.junit.Assert.assertEquals("also where it was the same entry", PictureShape.ZOOM, back[All.Picture.shape, "c:a"])
        org.junit.Assert.assertEquals(4, back[All.Guide.hours])
        org.junit.Assert.assertEquals("with nothing in between it is as it was", had, reset.undone(had, reset))
    }

    private val none = Settings()

    @Test
    fun `every setting has one name, words, a default that can be chosen, and survives being written down`() {
        val ids = All.screen.map { it.id } + Person.all.map { it.id }
        assertEquals("a name is there once", ids.size, ids.toSet().size)
        assertTrue("${ids.size}", All.screen.size > 90)
        for (s in All.screen) {
            assertTrue("$s: a name is written down and stays", Regex("[a-z0-9.-]+").matches(s.id))
            assertTrue("$s has no words", s.label.isNotBlank() && s.label[0].isUpperCase() && !s.label.endsWith("."))
            assertFalse("$s: ${s.about}", '\u2014' in s.label + s.about || '!' in s.label + s.about)
            roundTrip(s)
        }
        // Those of a page stand together, in the order of the page.
        assertEquals(All.screen.map { it.group }.distinct(), All.screen.map { it.group }.fold(emptyList<Group>()) { l, g -> if (l.lastOrNull() == g) l else l + g })
        assertEquals(All.screen.map { it.group.ordinal }, All.screen.map { it.group.ordinal }.sorted())
    }

    private fun <T : Any> roundTrip(s: Setting<T>) {
        val values = when (val k = s.kind) {
            is Kind.Number -> k.offered
            is Kind.One<*> -> k.options
            Kind.Switch -> listOf(true, false)
            Kind.Text -> listOf("", "c:us:harbor-news")
            Kind.Keys -> listOf(emptyList(), listOf("b", "a"))
        }
        @Suppress("UNCHECKED_CAST")
        for (v in values as List<T>) {
            val back = Settings.read(Json.parseToJsonElement(none.with(s, v).toJson().toString()))
            assertEquals("$s", v, back[s])
            assertTrue("$s says nothing for $v", v is String || v is List<*> || s.kind.say(v).isNotBlank())
        }
        assertTrue("$s cannot be put back to ${s.default}", s.default is List<*> || s.default in values)
    }

    @Test
    fun `what was said for one channel holds when the general choice changes, also when both were the same`() {
        val here = none.with(All.Picture.elsewhere, Elsewhere.NEVER, "c:us:lumen", said = true)
        assertEquals("said for this one", Elsewhere.NEVER, here.apart(All.Picture.elsewhere, "c:us:lumen"))
        assertEquals(Elsewhere.NEVER, here.with(All.Picture.elsewhere, Elsewhere.ALWAYS)[All.Picture.elsewhere, "c:us:lumen"])
        assertNull("and back to what holds for all", here.without(All.Picture.elsewhere, "c:us:lumen").apart(All.Picture.elsewhere, "c:us:lumen"))
    }

    @Test
    fun `logos are required while neither names nor numbers say which channel it is`() {
        val off = none.with(All.Guide.logos, false)
        assertFalse(logosShown(off))
        assertFalse("the numbers say it", logosShown(off.with(All.Guide.names, false).with(All.Guide.numbers, true)))
        assertTrue("nothing else does", logosShown(off.with(All.Guide.names, false)))
        assertTrue(logosShown(none))
    }

    @Test
    fun `every setting that a line of its own has, says what it does`() {
        val silent = All.screen.filter { it.kind != Kind.Keys && it.id !in OWN && it.about.isBlank() }.map { it.id } + Person.all.filter { it.about.isBlank() }.map { it.id }
        assertEquals(emptyList<String>(), silent)
    }

    @Test
    fun `a number that was chosen elsewhere stands among what can be chosen`() {
        val size = Person.subtitleSize.kind as Kind.Number
        assertEquals("130%", size.say(130))
        assertTrue(130 in size.choices(130) && size.choices(130) == size.choices(130).sorted())
        assertEquals(size.offered, size.choices(150))
    }

    @Test
    fun `only what somebody chose is written down`() {
        val some = none.with(All.Banner.seconds, 8).with(All.Guide.numbers, true)
        assertEquals(setOf("banner.seconds", "guide.numbers"), some.entries.keys)
        assertEquals("back to what it was is as if nobody had touched it", none, some.with(All.Banner.seconds, 5).with(All.Guide.numbers, false))
        assertEquals("""{"version":1,"set":{"banner.seconds":8,"guide.numbers":true}}""", some.toJson().toString())
    }

    @Test
    fun `one channel can be apart from the rest`() {
        val zoom = none.with(All.Picture.shape, PictureShape.ZOOM, "c:us:old-movies")
        assertEquals(PictureShape.ZOOM, zoom[All.Picture.shape, "c:us:old-movies"])
        assertEquals(PictureShape.FIT, zoom[All.Picture.shape, "c:us:harbor-news"])
        assertNull(zoom.apart(All.Picture.shape, "c:us:harbor-news"))
        val all = zoom.with(All.Picture.shape, PictureShape.FILL)
        assertEquals("that one stays", PictureShape.ZOOM, all[All.Picture.shape, "c:us:old-movies"])
        assertEquals("the others follow", PictureShape.FILL, all[All.Picture.shape, "c:us:harbor-news"])
        assertEquals("like the rest is not apart", null, all.with(All.Picture.shape, PictureShape.FILL, "c:us:old-movies").apart(All.Picture.shape, "c:us:old-movies"))
        assertEquals("all as it was", none, all.without(All.Picture.shape))
        assertThrows(IllegalArgumentException::class.java) { none.with(All.Banner.seconds, 8, "c:us:harbor-news") }
    }

    @Test
    fun `the house takes 64 KB, so the oldest of very many single choices go`() {
        var many = none
        for (i in 0 until 1000) many = many.with(All.Picture.soundDelay, 100, "s:a-show-with-a-long-name-of-its-own-2031/10/$i")
        assertTrue("${many.toJson().toString().length} bytes", many.toJson().toString().length < 40_000)
        assertEquals(100, many[All.Picture.soundDelay, "s:a-show-with-a-long-name-of-its-own-2031/10/999"])
        assertEquals("the first ones are gone", 0, many[All.Picture.soundDelay, "s:a-show-with-a-long-name-of-its-own-2031/10/0"])
    }

    @Test
    fun `what a newer app wrote does no harm and is kept`() {
        val text = """{"version":1,"set":{"look.moon":"full","picture.shape":"hologram","banner.seconds":"eight","banner.rate":true,"guide.hours":5,"guide.rows":900}}"""
        val read = Settings.read(Json.parseToJsonElement(text))
        assertEquals("a word nobody knows is as if nothing was said", PictureShape.FIT, read[All.Picture.shape])
        assertEquals(5, read[All.Banner.seconds])
        assertEquals("the rest is read", true, read[All.Banner.rate])
        assertEquals("a number between the ones offered is one", 5, read[All.Guide.hours])
        assertEquals("one beyond them is none", 7, read[All.Guide.rows])
        assertEquals("nothing is lost for the app that knows it", Json.parseToJsonElement(text), read.toJson())
        assertEquals("something else altogether", none, Settings.read(JsonPrimitive("hello")))
        assertEquals(none, Settings.read(Json.parseToJsonElement("""{"banner":{"seconds":8}}""")))
    }

    @Test
    fun `the last Multiview an older version kept for everybody is dropped`() {
        val old = Settings.read(Json.parseToJsonElement("""{"version":1,"set":{"beside.last":["c:us:harbor|0|0||channel|Harbor News"],"guide.hours":5}}"""))
        assertEquals("neither read nor written again", setOf("guide.hours"), old.entries.keys)
    }

    @Test
    fun `two that were changed in different places are put together`() {
        val base = none.with(All.Banner.seconds, 8).with(All.Guide.numbers, true).with(All.Look.theme, Theme.BLACK)
        val mine = base.with(All.Banner.seconds, 10).with(All.Guide.numbers, false).with(All.Picture.shape, PictureShape.ZOOM, "c:a")
        val theirs = base.with(All.Banner.seconds, 3).with(All.Look.theme, Theme.EVENING).with(All.Guide.hours, 4)
        val both = Settings.merged(base, mine, theirs)
        assertEquals("both changed it: whoever stands in front of this screen", 10, both[All.Banner.seconds])
        assertEquals("taken back here", false, both[All.Guide.numbers])
        assertEquals("taken back there", Theme.EVENING, both[All.Look.theme])
        assertEquals("chosen here", PictureShape.ZOOM, both[All.Picture.shape, "c:a"])
        assertEquals("chosen there", 4, both[All.Guide.hours])
        assertEquals("nothing done here", theirs, Settings.merged(base, base, theirs))
        assertEquals("nothing done there", mine, Settings.merged(base, mine, base))
    }

    @Test
    fun `the keys are written down press by press`() {
        val map = KeyMap.DEFAULT.with(Place.WATCHING, Key.UP, Press.HOLD, Action.SEARCH)!!.with(Place.GUIDE, Key("code:131"), Press.SHORT, Action.NOW)!!.with(Place.WATCHING, Key.STOP, Press.SHORT, null)!!
        val s = none.with(All.Banner.seconds, 8).with(map)
        assertEquals(
            mapOf<String, JsonElement>("banner.seconds" to JsonPrimitive(8), "key/watching/up/hold" to JsonPrimitive("open.search"), "key/guide/code:131/press" to JsonPrimitive("time.now"), "key/watching/stop/press" to JsonNull),
            s.entries,
        )
        val back = Settings.read(Json.parseToJsonElement(s.toJson().toString()))
        assertEquals(map, back.keys)
        assertNull("a key that does nothing here", back.keys.action(Place.WATCHING, Key.STOP, Press.SHORT))
        // Somebody else gave another key something to do.
        val theirs = s.with(map.with(Place.WATCHING, Key.RED, Press.SHORT, Action.STATS)!!)
        val mine = s.with(map.with(Place.WATCHING, Key.UP, Press.HOLD, Action.HOME)!!)
        val both = Settings.merged(s, mine, theirs).keys
        assertEquals(listOf(Action.STATS, Action.HOME), listOf(both.action(Place.WATCHING, Key.RED, Press.SHORT), both.action(Place.WATCHING, Key.UP, Press.HOLD)))
        assertEquals("all keys as they were, and nothing else", mapOf<String, JsonElement>("banner.seconds" to JsonPrimitive(8)), s.without(Group.REMOTE).entries)
    }

    @Test
    fun `numbers go up and down and stop at the ends`() {
        val k = All.Banner.seconds.kind as Kind.Number
        assertEquals(8, k.beside(5, 1))
        assertEquals("from one that is not offered", 8, k.beside(6, 1))
        assertEquals(5, k.beside(6, -1))
        assertEquals(30, k.beside(30, 1))
        assertEquals(2, k.beside(2, -1))
    }

    @Test
    fun `what belongs to a person is theirs on every screen`() {
        val text = checkNotNull(javaClass.getResource("/golden/prefs.json")).readText()
        val prefs = tallylamp.core.house.WireJson.decodeFromString(tallylamp.core.wire.Prefs.serializer(), text)
        assertEquals(prefs.skipBack, Person.skipBack.get(prefs))
        assertEquals(20, Person.skipBack.set(prefs, 20).skipBack)
        for (p in Person.all) same(p, prefs)
        assertTrue(Json.parseToJsonElement(text).jsonObject.isNotEmpty())
    }

    private fun <T : Any> same(p: PersonSetting<T>, prefs: tallylamp.core.wire.Prefs) = assertEquals("$p changes something by being shown", prefs, p.set(prefs, p.get(prefs)))

    @Test
    fun `fifteen minutes stand between never and one hour, and no number means something nobody offered`() {
        val k = All.ThisTv.still.kind as Kind.Number
        assertEquals("After 15 minutes", k.say(15))
        assertEquals("After 1 hour", k.say(1))
        assertEquals("one step on from half an hour", 1, k.beside(30, 1))
        assertEquals("and back", 30, k.beside(1, -1))
        assertEquals(8, k.beside(8, 1))
        assertNull(k.read(JsonPrimitive(12)))
        assertEquals("steps of a scale take what lies between them", 7, (All.Banner.seconds.kind as Kind.Number).read(JsonPrimitive(7)))
    }

    @Test
    fun `an Undo of settings holds until something it would put back is changed again`() {
        val had = Settings()
        val after = had.with(All.Banner.clock, false)
        assertTrue(after.holds(had, after))
        assertTrue("another setting is none of its business", after.with(All.Banner.facts, false).holds(had, after))
        assertFalse(had.holds(had, after))
    }
}
