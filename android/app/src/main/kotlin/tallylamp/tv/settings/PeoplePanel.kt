package tallylamp.tv.settings

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.background
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.locks.Door
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Setting
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Profile
import tallylamp.core.wire.ProfileRequest
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Face
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.PinPad
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Who watches here, and what asks for a PIN on this TV. */
@Composable
internal fun people(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val me = boot?.profile
    val grown = me?.kind != "kid"
    return buildList {
        add(Line.Head("Who watches here"))
        for (p in boot?.profiles.orEmpty()) add(
            Line.Does(
                "person/${p.id}", p.name, if (p.id == me?.id) "Here now" else "", if (p.kind == "kid") if (p.sees == "family") "A child, sees what is for families" else "A child, sees what is made for children" else if (p.hasPin) "Has a PIN" else "",
                "Favorites, places, languages and reminders are each person's own." + if (p.kind == "kid") " A child sees only what is for them, on every screen." else "", before = { Face(p, 28.dp) },
            ) { if (grown) tv.sheets.show("person") { PersonSheet(p.id) } else tv.open(Page.People) },
        )
        add(Line.Does("person/other", "Somebody else is watching", icon = Icon.PEOPLE) { tv.open(Page.People) })
        if (grown) add(Line.Does("person/new", "Add a person", about = "A grown-up, or a child who sees only what is for children.", icon = Icon.PLUS) { tv.sheets.show("new") { NewPerson() } })
        if (grown) {
            add(Line.Head("Watching privately"))
            add(Line.Does("private", "Watch privately", on = boot?.screen?.private == true, about = "Nothing goes into the history, no place is kept, and others read only that something is on. The buttons over the picture have it too.") { hub.togglePrivate() })
            add(Line.Screen(All.Locks.privateStays))
        }
        add(Line.Head("Locks on this TV"))
        if (grown) addAll(linesOf(Group.PEOPLE, s, leaveOut = setOf(All.Locks.privateStays.id)))
        else add(Line.Says("lock/kid", "A grown-up can lock things here."))
    }
}

/** A lock is put on only by somebody who can take it off again. */
internal fun locks(tv: Tv, it: Setting<Boolean>) {
    val me = tv.hub.value?.boot?.value?.profile
    if (it == All.Locks.ask && tv.hub.value?.boot?.value?.profiles.orEmpty().none { p -> p.hasPin }) {
        // Then it only asks who is there, which is fine and locks nothing.
        tv.settings.choose(it, true)
        return
    }
    if (it == All.Locks.ask || Door.mayLock(me)) {
        tv.settings.choose(it, true)
        return
    }
    if (me == null || me.kind == "kid") return asksGrownUp(tv)
    tv.sheets.show("needs-pin") {
        QuestionSheet(
            "You need a PIN first", "Whoever locks something has to be able to open it again.",
            listOf(Answer("Choose a PIN", primary = true, icon = Icon.LOCK) {
                tv.sheets.close("needs-pin")
                newPin(tv, me) { tv.settings.choose(it, true) }
            }, Answer("Not now") { tv.sheets.close("needs-pin") }),
        )
    }
}

/** What stands before the settings of this TV, where somebody has chosen that. The house checks the PIN and counts wrong ones. */
@Composable
internal fun Guarded(content: @Composable (own: Boolean) -> Unit) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    // It is decided as the page opens, and not again while somebody is in it: the time a PIN counts must not run out under their thumb.
    // It is of whoever is here, and not of the page: when somebody else is, or the house says only now who it is, it is asked again.
    var open by remember(boot?.profile?.id) { mutableStateOf(false) }
    val door = remember(boot?.profile?.id, boot == null, open) { if (open) Door.Open else Door.of(tv.settings.now, boot?.profile, boot?.profiles, tv.opened, BoxClock.now, Door.Knew(tv.known.pins, tv.known.kid)) }
    when (door) {
        Door.Open -> {
            if (boot != null) SideEffect { open = true }
            content(false)
        }
        Door.Own -> content(true)
        Door.Wait -> Box(Modifier.fillMaxSize()) {
            Box(Modifier.fillMaxSize(), Alignment.Center) {
                Empty("Settings are locked on this TV", "Your house checks the PIN, and it isn't answering.", icon = Icon.LOCK, answer = Answer("Look again", icon = Icon.REFRESH) { hub.greet() })
            }
            MainRail(Page.Settings())
        }
        is Door.Pin -> Box(Modifier.fillMaxSize(), Alignment.Center) {
            var wrong by remember { mutableStateOf("") }
            var busy by remember { mutableStateOf(false) }
            PinPad("Settings ask for the PIN of ${door.of.name}", { pin ->
                busy = true
                tv.scope.launch {
                    val no = hub.choose(door.of.id, pin)
                    busy = false
                    if (no == null) {
                        tv.opened = Door.Opened(door.of.id, BoxClock.now)
                        open = true
                    } else wrong = no.say
                }
            }, wrong, busy)
        }
        Door.GrownUp -> Box(Modifier.fillMaxSize()) {
            Box(Modifier.fillMaxSize(), Alignment.Center) {
                Empty("Settings are locked on this TV", "A grown-up with a PIN can open them: they say who they are first.", icon = Icon.LOCK, answer = Answer("Who's watching?", icon = Icon.PEOPLE) { tv.open(Page.People) })
            }
            MainRail(Page.Settings())
        }
    }
}

// ---- one person ----

private fun save(tv: Tv, p: Profile, how: ProfileRequest, done: String, then: () -> Unit = {}) {
    val hub = tv.hub.value ?: return
    tv.scope.launch {
        when (val a = hub.client.savePerson(p.id, how)) {
            is Good -> {
                tv.notices.say(done, Notices.Kind.GOOD)
                then()
            }
            is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
        }
        hub.greet()
    }
}

private fun Profile.request() = ProfileRequest(name, kind, color, sees = sees)

/** The new one twice, because nobody sees what they typed. */
private fun newPin(tv: Tv, p: Profile, then: () -> Unit = {}) = tv.sheets.show("pin") {
    var first by remember { mutableStateOf("") }
    var wrong by remember { mutableStateOf("") }
    BackHandler(first.isNotEmpty()) { first = "" }
    Box(Modifier.fillMaxSize().background(look.tones.glass0), Alignment.Center) {
        PinPad(if (first.isEmpty()) "A new PIN for ${p.name}, four digits or more" else "The same once more", { pin ->
            when {
                first.isEmpty() -> {
                    wrong = ""
                    first = pin
                }
                pin != first -> {
                    first = ""
                    wrong = "Those two were not the same. Begin again."
                }
                else -> {
                    tv.sheets.close("pin")
                    save(tv, p, p.request().copy(pin = pin), "${p.name} has a new PIN.", then)
                }
            }
        }, wrong)
    }
}

private val COLORS = listOf("news" to "Blue", "sport" to "Green", "kids" to "Yellow", "film" to "Pink", "music" to "Purple", "docs" to "Cyan", "general" to "Gray")

@Composable
private fun PersonSheet(id: String) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val boot by hub.boot.collectAsState()
    val p = boot?.profiles?.firstOrNull { it.id == id } ?: return
    val here = p.id == boot?.profile?.id
    SideSheet(p.name, if (p.kind == "kid") "A child" else "A grown-up") {
        if (!here) ListRow("Watch as ${p.name}", {
            tv.sheets.close("person")
            tv.open(Page.People)
        }, Modifier.focusName("p/here", begins = true), icon = Icon.PERSON)
        ListRow("Name", { typeName(tv, "What is their name?", p.name, "Name") { save(tv, p, p.request().copy(name = it), "They are called $it now.") } }, Modifier.focusName("p/name", begins = here), end = p.name)
        ListRow("Color", {
            tv.sheets.show("color") {
                SideSheet("Color of ${p.name}") {
                    for ((c, name) in COLORS) ListRow(name, { tv.sheets.close("color"); save(tv, p, p.request().copy(color = c), "${p.name} is ${name.lowercase()} now.") }, Modifier.focusName("color/$c", begins = c == p.color), chosen = c == p.color, before = { Box(Modifier.size(20.dp).background(look.tones.bar(c).mark, CircleShape)) })
                }
            }
        }, Modifier.focusName("p/color"), end = COLORS.firstOrNull { it.first == p.color }?.second.orEmpty())
        if (p.kind == "kid") ListRow("Sees", {
            tv.sheets.show("sees") {
                SideSheet("What ${p.name} sees") {
                    for ((v, name, sub) in listOf(Triple("kids", "What is made for children", "Children's channels, family and animated titles"), Triple("family", "What is for families", "Everything that is not for adults only")))
                        ListRow(name, { tv.sheets.close("sees"); save(tv, p, p.request().copy(sees = v), "$name, from now on.") }, Modifier.focusName("sees/$v", begins = v == p.sees), sub, chosen = v == p.sees, subLines = 2)
                }
            }
        }, Modifier.focusName("p/sees"), end = if (p.sees == "family") "For families" else "For children")
        ListRow(if (p.hasPin) "Change the PIN" else "Give ${p.name} a PIN", { newPin(tv, p) }, Modifier.focusName("p/pin"), "On a TV that everybody uses it is asked for before ${p.name}'s things are shown", icon = Icon.LOCK, subLines = 3)
        if (p.hasPin) ListRow("Take the PIN off", { save(tv, p, p.request().copy(pin = ""), "${p.name} has no PIN any more.") }, Modifier.focusName("p/no-pin"))
        ListRow("Take ${p.name} off", { tv.sheets.show("phone") { OnPhone("People", "settings/people") } }, Modifier.focusName("p/off"), "On a phone, because all of their things go too", icon = Icon.TRASH, subLines = 2)
    }
}

@Composable
private fun NewPerson() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    fun add(kind: String) = typeName(tv, "What is their name?", "", "Name") { name ->
        tv.scope.launch {
            when (val a = hub.client.addPerson(ProfileRequest(name, kind))) {
                is Good -> {
                    tv.sheets.close("new")
                    tv.notices.say("$name can watch here now.", Notices.Kind.GOOD)
                }
                is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
            }
            hub.greet()
        }
    }
    SideSheet("Add a person") {
        ListRow("A child", { add("kid") }, Modifier.focusName("new/kid", begins = true), "Sees only what is for children. Grown-ups need a PIN then.", icon = Icon.PERSON, subLines = 2)
        ListRow("A grown-up", { add("adult") }, Modifier.focusName("new/adult"), icon = Icon.PERSON)
    }
}
