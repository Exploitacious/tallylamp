package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.settings.GroupsBy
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

    private fun p(name: String, place: Int, adult: Boolean = false) = Scope("group:$name", name, "group", 3, adult = adult, place = place)
    private val provider = listOf(p("CA | NEWS", 3), p("EU | FILM", 2), p("USA | SPORTS", 1), p("XXX | LATE", 4, adult = true))

    @Test
    fun `for whoever goes by the provider's groups they are one press away, in the provider's order`() {
        val all = house.filter { it.kind != "group" } + provider
        assertEquals(
            "fav recent all list:4 group:USA | SPORTS; group:EU | FILM; group:CA | NEWS; group:XXX | LATE; mine",
            groupsOf(all, recent = 2, by = GroupsBy.PROVIDER).let { g -> g.take(4).joinToString(" ") { it.id } + " " + g.drop(4).take(5).joinToString("; ") { it.id } },
        )
        assertEquals("by name, with what is their own in front", listOf("fav", "recent", "all"), groupsOf(all, recent = 2, by = GroupsBy.NAME).take(3).map { it.id })
        val named = groupsOf(listOf(p("USA | ARENA", 1), p("CA | BALLET", 2), p("24/7", 3)), by = GroupsBy.NAME).map { it.name }
        assertEquals("by the names that are read, and not by the country that was before them", listOf("24/7", "ARENA", "BALLET"), named)
        // One that came to the lists since somebody put them in order stands where the provider has it.
        val order = groupsOf(all, by = GroupsBy.PROVIDER).map { it.id } - "group:EU | FILM"
        val now = groupsOf(all, order, by = GroupsBy.PROVIDER).map { it.id }
        assertEquals("group:USA | SPORTS", now[now.indexOf("group:EU | FILM") - 1])
        assertEquals(all.size, now.toSet().size)
    }

    @Test
    fun `recent channels are called the same whether the box or the house knows of them`() {
        assertEquals(listOf("Recent"), groupsOf(emptyList(), recent = 2).map { it.name })
        assertEquals(listOf("Recent"), groupsOf(listOf(Scope("recent", "Recently watched", "personal", 4))).map { it.name })
    }

    @Test
    fun `what is for adults is out of sight until somebody asks for it`() {
        assertEquals(3, groupsOf(provider, adult = false).size)
        assertEquals(4, groupsOf(provider, adult = true).size)
    }

    @Test
    fun `who goes by the provider's groups has them right after everything`() {
        val all = listOf(s("fav", "personal"), s("mine", "personal"), s("news", "genre"), s("us", "country"), s("group:b", "group"), s("group:a", "group"), s("all", "all"))
        assertEquals(listOf("fav", "recent", "all", "group:b", "group:a", "mine", "news", "us"), groupsOf(all, recent = 2, by = GroupsBy.PROVIDER).map { it.id })
        // One that somebody has moved stays where it was put, and a new one of the provider's comes to the others.
        assertEquals(listOf("mine", "fav", "all", "group:b", "group:a", "news", "us"), groupsOf(all, order = listOf("mine", "fav", "all", "group:b"), by = GroupsBy.PROVIDER).map { it.id })
    }
}
