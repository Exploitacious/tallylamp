package tallylamp.core.keys

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class KeyMapTest {
    private val map = KeyMap.DEFAULT

    private fun KeyMap.ids(place: Place, key: Key) =
        "${action(place, key, Press.SHORT)?.id ?: "-"} / ${action(place, key, Press.HOLD)?.id ?: "-"}"

    @Test
    fun `out of the box the keys are what the house is used to`() {
        data class Case(val place: Place, val key: Key, val does: String)
        listOf(
            Case(Place.WATCHING, Key.OK, "show.recent / show.menu"),
            Case(Place.WATCHING, Key.BACK, "guide.beside / open.home"),
            Case(Place.WATCHING, Key.UP, "channel.up / -"),
            Case(Place.WATCHING, Key.DOWN, "channel.down / -"),
            Case(Place.WATCHING, Key.LEFT, "channels.over / channels.beside"),
            Case(Place.WATCHING, Key.RIGHT, "channel.last / show.details"),
            Case(Place.WATCHING, Key.PLAY_PAUSE, "play.toggle / play.live"),
            Case(Place.WATCHING, Key.REWIND, "play.back / -"),
            Case(Place.WATCHING, Key.FORWARD, "play.ahead / -"),
            Case(Place.WATCHING, Key.PAGE_UP, "channel.up / -"),
            Case(Place.WATCHING, Key.VOLUME_UP, "- / -"),
            Case(Place.WATCHING, Key.MUTE, "- / -"),
            Case(Place.WATCHING, Key.DIGITS[4], "channel.number / -"),
            Case(Place.PANEL, Key.OK, "select / options"),
            Case(Place.PANEL, Key.BACK, "back / -"),
            Case(Place.GUIDE, Key.OK, "select / options"),
            Case(Place.GUIDE, Key.BACK, "back / player.return"),
            Case(Place.GUIDE, Key.LEFT, "time.earlier / time.day-back"),
            Case(Place.GUIDE, Key.RIGHT, "time.later / time.day-ahead"),
            Case(Place.GUIDE, Key.REWIND, "page.up / -"),
            Case(Place.GUIDE, Key.FORWARD, "page.down / -"),
            Case(Place.GUIDE, Key.PAGE_DOWN, "page.down / -"),
            Case(Place.CHANNELS, Key.LEFT, "groups.over / -"),
            Case(Place.CHANNELS, Key.RIGHT, "schedule.over / -"),
            Case(Place.GROUPS, Key.LEFT, "open.sections / move.first"),
            Case(Place.MULTIVIEW, Key.OK, "select / options"),
        ).forEach { assertEquals("${it.place.id} ${it.key.id}", it.does, map.ids(it.place, it.key)) }
    }

    @Test
    fun `no place can be left without a way back or to the settings`() {
        assertEquals(emptyList<Place>(), map.stranded())
        // Every place other than full screen has a key that goes back, and Back is it.
        Place.entries.filter { it != Place.WATCHING }.forEach {
            assertTrue(it.id, map.action(it, Key.BACK, Press.SHORT)!!.back)
        }
    }

    @Test
    fun `a change that would strand a place is not taken`() {
        data class Case(val place: Place, val key: Key, val press: Press, val to: Action?)
        listOf(
            Case(Place.CHANNELS, Key.BACK, Press.SHORT, Action.PAGE_UP),
            Case(Place.CHANNELS, Key.BACK, Press.SHORT, null),
            Case(Place.PANEL, Key.BACK, Press.SHORT, Action.NOTHING),
            Case(Place.MULTIVIEW, Key.BACK, Press.SHORT, Action.MENU),
        ).forEach {
            assertNull("$it", map.with(it.place, it.key, it.press, it.to))
            assertEquals("$it", listOf(it.place), map.trying(it.place, it.key, it.press, it.to).stranded())
        }
        // Moving Back to another key first makes it a fair change.
        val moved = map.with(Place.CHANNELS, Key.PLAY_PAUSE, Press.SHORT, Action.BACK)!!
            .with(Place.CHANNELS, Key.BACK, Press.SHORT, Action.PAGE_UP)
        assertNotNull(moved)
        // And now the key that holds the way back cannot be put back by itself.
        assertNull(moved!!.reset(Place.CHANNELS, Key.PLAY_PAUSE))
        assertNotNull(moved.reset(Place.CHANNELS, Key.BACK))
    }

    @Test
    fun `full screen keeps a way to the settings`() {
        // Each of these leaves one way less; the last one would leave none.
        val ways = listOf(
            Key.OK to Press.HOLD, // menu
            Key.BACK to Press.HOLD, // home
        )
        var changed = map
        for ((key, press) in ways) changed = changed.with(Place.WATCHING, key, press, Action.NOTHING)!!
        // What is left goes through other places: the guide and lists lead to the groups and the main menu.
        assertEquals(emptyList<Place>(), changed.stranded())
        for ((key, press) in listOf(
            Key.BACK to Press.SHORT, Key.LEFT to Press.SHORT, Key.LEFT to Press.HOLD, Key.OK to Press.SHORT,
        )) {
            changed = changed.trying(Place.WATCHING, key, press, Action.NOTHING)
        }
        assertEquals(listOf(Place.WATCHING), changed.stranded())
    }

    @Test
    fun `changes are reset per key and whole`() {
        val changed = map.with(Place.WATCHING, Key.UP, Press.SHORT, Action.CHANNEL_DOWN)!!
            .with(Place.WATCHING, Key.DOWN, Press.SHORT, Action.CHANNEL_UP)!!
            .with(Place.WATCHING, Key.DOWN, Press.HOLD, Action.SEARCH)!!
        assertEquals("channel.down / -", changed.ids(Place.WATCHING, Key.UP))
        assertEquals("channel.up / open.search", changed.ids(Place.WATCHING, Key.DOWN))
        assertTrue(changed.isChanged(Place.WATCHING, Key.DOWN))
        assertFalse(changed.isChanged(Place.GUIDE, Key.DOWN))
        val one = changed.reset(Place.WATCHING, Key.DOWN)!!
        assertEquals("channel.down / -", one.ids(Place.WATCHING, Key.DOWN))
        assertEquals("channel.down / -", one.ids(Place.WATCHING, Key.UP))
        assertEquals(KeyMap.DEFAULT, changed.reset())
        // Setting a press to what it is by default leaves no change behind.
        assertEquals(KeyMap.DEFAULT, changed.reset().with(Place.WATCHING, Key.UP, Press.SHORT, Action.CHANNEL_UP))
    }

    @Test
    fun `an added key can be given an action and shows in the table`() {
        val added = Key.ofAndroid(403)
        assertEquals("code:403", added.id)
        assertFalse(added in map.keys(Place.WATCHING))
        val changed = map.with(Place.WATCHING, added, Press.HOLD, Action.SLEEP)!!
        assertEquals("- / sleep.timer", changed.ids(Place.WATCHING, added))
        assertTrue(added in changed.keys(Place.WATCHING))
        assertEquals("- / sleep.timer", KeyMap.read(changed.toJson()).map.ids(Place.WATCHING, added))
    }

    @Test
    fun `changes are written and read back, also what this app does not know`() {
        val text = """
            {"version": 3, "other": true, "changes": {
              "watching": {"up": {"press": "channel.down"}, "down": {"hold": null},
                           "right": {"press": "from.a.newer.app", "doubled": "channel.last"}},
              "projector": {"ok": {"press": "select"}},
              "guide": {"thumbwheel": {"press": "page.up"}}
            }}
        """
        val loaded = KeyMap.read(text)
        assertEquals(emptyList<String>(), loaded.problems)
        assertEquals("channel.down / -", loaded.map.ids(Place.WATCHING, Key.UP))
        assertEquals("channel.down / -", loaded.map.ids(Place.WATCHING, Key.DOWN))
        assertEquals("an unknown action leaves the default", "channel.last / show.details", loaded.map.ids(Place.WATCHING, Key.RIGHT))
        val saved = loaded.map.toJson()
        listOf("from.a.newer.app", "doubled", "projector", "thumbwheel", "\"hold\":null").forEach {
            assertTrue("$it kept in $saved", it in saved)
        }
        assertEquals(loaded.map, KeyMap.read(saved).map)
    }

    @Test
    fun `saved keys that cannot be used say so and do no harm`() {
        data class Case(val text: String, val problems: Int)
        listOf(
            Case("", 1),
            Case("{", 1),
            Case("[]", 1),
            Case("""{"changes": 4}""", 1),
            Case("""{"changes": {"watching": 4}}""", 1),
            Case("""{"changes": {"watching": {"up": "channel.down"}}}""", 1),
            Case("""{"changes": {"watching": {"up": {"press": 7}}}}""", 1),
            Case("""{"changes": {"channels": {"back": {"press": "page.up"}}}}""", 1), // would strand the channel list
        ).forEach {
            val loaded = KeyMap.read(it.text)
            assertEquals(it.text, it.problems, loaded.problems.size)
            assertEquals(it.text, KeyMap.DEFAULT, loaded.map)
        }
        // Only the place that was stranded loses its changes.
        val some = KeyMap.read("""{"changes":{"channels":{"back":{"press":"page.up"}},"watching":{"up":{"press":"channel.down"}}}}""")
        assertEquals("back / -", some.map.ids(Place.CHANNELS, Key.BACK))
        assertEquals("channel.down / -", some.map.ids(Place.WATCHING, Key.UP))
    }

    @Test
    fun `the action ids are what saved changes are written with and stay as they are`() {
        assertEquals(
            """
            move.up move.down move.left move.right move.first select options back
            channel.up channel.down channel.last channel.look-up channel.look-down channel.tune channel.favorite
            channel.number channel.versions
            show.banner show.controls show.banner-controls show.details show.menu show.recent show.history
            channels.over channels.beside groups.over groups.beside schedule.over schedule.beside guide.over
            guide.beside guide-groups.over guide-groups.beside
            time.earlier time.later time.day-back time.day-ahead time.now page.up page.down group.next group.before
            player.return
            play.toggle play.stop play.restart play.live play.back play.ahead play.speed play.elsewhere
            captions.toggle audio.tracks audio.delay picture.shape picture.corner picture.over-apps play.private stats.toggle sleep.timer
            multiview.open record.toggle remind.toggle
            volume.up volume.down volume.mute
            open.search open.home open.sections open.settings open.recordings open.movies open.shows app.exit nothing
            """.trim().split(Regex("\\s+")),
            Action.entries.map { it.id },
        )
    }

    /** The functions a remote can be given in the app this replaces, in our own words. */
    @Test
    fun `every function a key could be given elsewhere has an action`() {
        val wanted = mapOf(
            "tune the next and the one before" to "channel.up channel.down channel.last",
            "look at another channel in the banner" to "channel.look-up channel.look-down channel.tune",
            "favorite" to "channel.favorite",
            "banner, time bar, both, description, menu" to "show.banner show.controls show.banner-controls show.details show.menu",
            "five lists, each over or beside the picture" to "channels.over channels.beside groups.over groups.beside " +
                "schedule.over schedule.beside guide.over guide.beside guide-groups.over guide-groups.beside",
            "moving in the guide" to "time.earlier time.later time.day-back time.day-ahead page.up page.down time.now " +
                "player.return groups.over group.next group.before",
            "playback" to "play.toggle play.stop play.restart play.live captions.toggle play.elsewhere record.toggle",
            "general" to "volume.up volume.down volume.mute back app.exit nothing open.search",
            "player menu" to "audio.tracks picture.shape audio.delay sleep.timer picture.corner multiview.open open.settings",
            "channel menu and recents" to "channel.versions remind.toggle show.recent show.history",
        )
        wanted.forEach { (what, ids) -> ids.split(" ").forEach { assertNotNull("$what: $it", Action.byId(it)) } }
        assertEquals("ids are unique", Action.entries.size, Action.entries.map { it.id }.toSet().size)
    }

    @Test
    fun `android key codes have our names`() {
        listOf(
            23 to Key.OK, 66 to Key.OK, 4 to Key.BACK, 19 to Key.UP, 22 to Key.RIGHT, 82 to Key.MENU,
            85 to Key.PLAY_PAUSE, 126 to Key.PLAY_PAUSE, 89 to Key.REWIND, 90 to Key.FORWARD,
            166 to Key.PAGE_UP, 92 to Key.PAGE_UP, 229 to Key.LAST, 7 to Key.DIGITS[0], 153 to Key.DIGITS[9],
            24 to Key.VOLUME_UP, 186 to Key.BLUE, 9999 to Key("code:9999"),
        ).forEach { (code, key) -> assertEquals("code $code", key, Key.ofAndroid(code)) }
        assertEquals(listOf(0, 9, -1), listOf(Key.DIGITS[0].digit, Key.DIGITS[9].digit, Key.OK.digit))
    }

    @Test
    fun `what can be chosen for a key makes sense where it is pressed, and has what the key does now`() {
        val watching = offers(Place.WATCHING, Key.UP, Action.CHANNEL_UP)
        assertEquals(Offer.entries.filter { it in watching }, watching.keys.toList())
        assertTrue(Action.CHANNEL_LAST in watching.getValue(Offer.CHANNELS))
        assertTrue("there is nothing to choose over the picture", watching.values.flatten().none { it == Action.SELECT || it == Action.MOVE_UP || it == Action.NUMBER })
        assertTrue(Action.SELECT in offers(Place.GUIDE, Key.OK, null).getValue(Offer.GENERAL))
        assertTrue("digits type", Action.NUMBER in offers(Place.WATCHING, Key.DIGITS[3], null).getValue(Offer.CHANNELS))
        for (a in IDLE_ACTIONS) assertTrue("$a does nothing yet, but it is what the key has", a in offers(Place.WATCHING, Key.OK, a).values.flatten())
        for (a in Action.entries) assertTrue(a.offer.label.isNotEmpty())
    }
}
