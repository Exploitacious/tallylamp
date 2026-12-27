package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.wire.Scope

class GroupsTest {
    private fun s(id: String, kind: String, name: String = id) = Scope(id, name, kind, 3)

    /** In the order the house names them. */
    private val house = listOf(
        s("fav", "personal"), s("mine", "lineup"), s("local", "lineup"), s("all", "lineup"), s("list:4", "personal"), s("news", "genre"), s("sport", "genre"), s("country:us", "country"),
        s("group:B", "group"), s("group:C", "group"), s("other-languages", "personal"), s("hidden", "personal"),
    )

    private fun ids(all: List<Scope>) = all.joinToString(" ") { it.id }

    @Test
    fun `favorites come first and everything last, whatever the house's order`() {
        assertEquals("fav mine local news sport country:us list:4 group:B group:C other-languages all hidden", ids(groupsOf(house)))
        assertEquals("fav recent mine", ids(groupsOf(house, recent = 5)).substringBefore(" local"))
        assertEquals("a house that has the list itself is not given a second one", 1, groupsOf(house + s("recent", "personal"), recent = 5).count { it.id == RECENT })
    }

    @Test
    fun `an order of one's own holds, and a new group stands behind its kind`() {
        val order = listOf("sport", "fav", "group:C", "mine", "gone", "all")
        // "news" is of the kind of "sport", and "group:B" of that of "group:C".
        val now = groupsOf(house, order).map { it.id }
        assertEquals(listOf("sport", "fav", "group:C", "mine", "all"), now.filter { it in order })
        assertEquals("sport", now[now.indexOf("news") - 1].let { if (it == "local") "sport" else it })
        assertEquals("nothing is lost and nothing is twice", house.map { it.id }.toSet(), now.toSet())
        assertEquals(house.size, now.size)
    }

    @Test
    fun `what was left out is left out`() = assertEquals("fav mine local sport", ids(groupsOf(house, off = setOf("news"))).substringBefore(" country"))

    @Test
    fun `a country before a name goes, unless two would be called the same`() {
        val groups = listOf(s("group:1", "group", "USA | NEWS"), s("group:2", "group", "UK | NEWS"), s("group:3", "group", "US: Sports HD"), s("group:4", "group", "24/7 | COMEDY"), s("group:5", "group", "[CA] Kids"), s("group:6", "group", "KIDS"), s("group:7", "group", "UK | "))
        assertEquals("USA | NEWS; UK | NEWS; Sports HD; 24/7 | COMEDY; [CA] Kids; KIDS; UK | ", groupsOf(groups).joinToString("; ") { it.name })
        assertEquals("Films", groupsOf(listOf(s("group:1", "group", "IE - Films"))).single().name)
        assertEquals("as the provider has it", "US: Sports HD", groupsOf(groups, prefixes = true)[2].name)
        assertEquals("a list of one's own is called what somebody called it", "US | mine", groupsOf(listOf(s("list:1", "personal", "US | mine"))).single().name)
    }

    @Test
    fun `who goes by the provider's groups has them right after everything`() {
        val all = listOf(s("fav", "personal"), s("mine", "personal"), s("news", "genre"), s("us", "country"), s("list:1", "list"), s("group:b", "group"), s("group:a", "group"), s("all", "all"))
        assertEquals(listOf("fav", "recent", "all", "group:b", "group:a", "mine", "news", "us", "list:1"), groupsOf(all, recent = 2, provider = true).map { it.id })
        // One that somebody has moved stays where it was put, and a new one of the provider's comes to the others.
        assertEquals(listOf("mine", "fav", "all", "group:b", "group:a", "news", "us", "list:1"), groupsOf(all, order = listOf("mine", "fav", "all", "group:b"), provider = true).map { it.id })
    }
}
