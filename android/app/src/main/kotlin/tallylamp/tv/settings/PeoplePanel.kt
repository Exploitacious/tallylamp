package tallylamp.tv.settings

import tallylamp.tv.kit.rememberSending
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
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.locks.Door
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Holds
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
import tallylamp.tv.locks.LockDesk
import tallylamp.tv.look.look
import tallylamp.tv.people.meant

/** Who watches here, and what asks for a PIN on this TV. */
@Composable
internal fun people(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val me = boot?.profile
    val grown = me?.kind != "kid"
    return buildList {
        add(Line.Head("Profiles"))
        for (p in boot?.profiles.orEmpty()) add(
            Line.Does(
                "person/${p.id}", p.name, if (p.id == me?.id) "Current profile" else "", if (p.kind == "kid") "Child, ${seesSay(p.sees).lowercase()}" else if (p.hasPin) "PIN enabled" else "",
                "Each profile has its own favorites, progress, languages and reminders." + if (p.kind == "kid") " A child sees only what is allowed for them, on every device." else "",
                before = { Face(p, FACE) }, holds = Holds.EVERYONE,
            ) { if (grown) tv.sheets.show("person") { PersonSheet(p.id) } else tv.open(Page.People) },
        )
        add(Line.Does("person/other", "Switch profile", icon = Icon.PEOPLE, thing = true) { tv.open(Page.People) })
        if (grown) add(Line.Does("person/new", ADD_PROFILE, about = "For an adult, or for a child who sees only what is for children.", icon = Icon.PLUS, thing = true, holds = Holds.EVERYONE) { tv.sheets.show("new") { NewPerson() } })
        if (grown) {
            add(Line.Head("Watching privately"))
            add(Line.Does("private", PRIVATELY, on = boot?.screen?.private == true, about = "Nothing goes into the history, no place is saved, and others only see that something is playing. The player controls have it too.", holds = Holds.TV) { hub.togglePrivate() })
            add(Line.Screen(All.Locks.privateStays))
        }
        add(Line.Head("PIN settings"))
        if (grown) addAll(locksHere(s, desk)) else add(Line.Says("lock/kid", "Only an adult profile can manage locks on this TV."))
    }
}

internal const val ADD_PROFILE = "Add profile"
internal const val PRIVATELY = "Watch privately"

/** What a child may see, as the house keeps it in two words. */
internal fun seesSay(sees: String) = if (sees == "family") "All except adult content" else "Children and family titles"

/** What stands before the settings of this TV, where somebody has chosen that. The house checks the PIN and counts wrong ones. */
@Composable
internal fun Guarded(content: @Composable (own: Boolean) -> Unit) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    // It is decided as the page opens, and not again under somebody's thumb: when the time of the PIN is over, the page stays for as long as they go on pressing.
    // It is of whoever is here, and not of the page: when somebody else is, or the house says only now who it is, it is asked again.
    var open by remember(boot?.profile?.id) { mutableStateOf(false) }
    val door = remember(boot?.profile?.id, boot == null, open) { if (open) Door.Open else Door.of(boot?.profile, boot?.locks, Door.Knew(tv.known.locked, tv.known.kid)) }
    val over = open && Door.of(boot?.profile, boot?.locks, Door.Knew(tv.known.locked, tv.known.kid)) == Door.Pin
    LaunchedEffect(over) {
        if (!over) return@LaunchedEffect
        while (tv.idle < NOBODY) delay(NOBODY - tv.idle)
        tv.sheets.clear() // what was open in it belongs to it
        open = false
    }
    DisposableEffect(hub) { onDispose { hub.closesSettings() } }
    when (door) {
        Door.Open -> {
            if (boot != null) SideEffect { open = true }
            content(false)
        }
        Door.Own -> content(true)
        Door.Wait -> Box(Modifier.fillMaxSize()) {
            Box(Modifier.fillMaxSize(), Alignment.Center) {
                Empty(LOCKED, "Your server checks the PIN, and it isn't answering.", icon = Icon.LOCK, answer = Answer("Try again", icon = Icon.REFRESH) { hub.greet() })
            }
            MainRail(Page.Settings())
        }
        // The pad stands over the page as it does everywhere, and Back leads to where they came from.
        Door.Pin -> LaunchedEffect(Unit) { if (tv.locks.opens(LockDesk.SETTINGS, name = "Settings")) open = true else if (tv.pages.top is Page.Settings) tv.back() }
        Door.GrownUp -> Box(Modifier.fillMaxSize()) {
            Box(Modifier.fillMaxSize(), Alignment.Center) {
                Empty(LOCKED, "Switch to an adult profile with a PIN to open Settings.", icon = Icon.LOCK, answer = Answer("Who's watching?", icon = Icon.PEOPLE) { tv.open(Page.People) })
            }
            MainRail(Page.Settings())
        }
    }
}

// ---- one person ----

internal const val LOCKED = "Settings are locked on this TV"

/** After this long without a key, in milliseconds, whoever presses the next one is not taken for who typed the PIN. */
internal const val NOBODY = 60_000L

private fun save(tv: Tv, p: Profile, how: ProfileRequest, done: String) {
    val hub = tv.hub.value ?: return
    tv.scope.launch {
        when (val a = hub.client.savePerson(p.id, how)) {
            is Good -> tv.notices.say(done, Notices.Kind.GOOD)
            is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
        }
        hub.greet()
    }
}

/** The new one twice, because nobody sees what they typed. */
internal fun newPin(tv: Tv, p: Profile, then: () -> Unit = {}) = tv.sheets.show("pin") {
    var first by remember { mutableStateOf("") }
    var wrong by remember { mutableStateOf("") }
    val sending = rememberSending(tv)
    BackHandler(first.isNotEmpty()) { first = "" }
    Box(Modifier.fillMaxSize().background(look.tones.glass0), Alignment.Center) {
        PinPad(if (first.isEmpty()) newPinSays(p.name) else AGAIN, { pin ->
            when {
                first.isEmpty() -> {
                    wrong = ""
                    first = pin
                }
                pin != first -> {
                    first = ""
                    wrong = "The PINs don't match. Enter a new PIN."
                }
                else -> tv.hub.value?.let { hub ->
                    sending.send({ hub.client.savePerson(p.id, ProfileRequest(pin = pin)) }) {
                        tv.sheets.close("pin")
                        tv.notices.say("${p.name} has a new PIN.", Notices.Kind.GOOD)
                        hub.greet()
                        then()
                    }
                }
            }
        }, wrong, busy = sending.busy, sub = if (sending.busy) "Saving…" else sending.no)
    }
}

internal fun newPinSays(name: String) = "Enter 4 to 8 digits for $name's new PIN"
internal const val AGAIN = "Enter the PIN again"

private val COLORS = listOf("news" to "Blue", "sport" to "Green", "kids" to "Yellow", "film" to "Pink", "music" to "Purple", "docs" to "Teal", "general" to "Gray")

@Composable
private fun PersonSheet(id: String) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val boot by hub.boot.collectAsState()
    val p = boot?.profiles?.firstOrNull { it.id == id }
    // Deleted on a phone meanwhile: the sheet goes with them, and not on standing there with nothing in it.
    if (p == null) return LaunchedEffect(Unit) { tv.sheets.close("person") }
    val here = p.id == boot?.profile?.id
    SideSheet(p.name, if (p.kind == "kid") "Child" else "Adult") {
        if (!here) ListRow("Switch to ${p.name}", {
            tv.sheets.close("person")
            meant = p.id // they are not asked a second time which
            tv.open(Page.People)
        }, Modifier.focusName("p/here", begins = true), icon = Icon.PERSON)
        ListRow("Name", {
            typeName(tv, "Profile name", p.name, "Name") { name, sending ->
                sending.send({ hub.client.savePerson(p.id, ProfileRequest(name = name)) }) {
                    tv.sheets.close("name")
                    tv.notices.say("Profile renamed to $name.", Notices.Kind.GOOD)
                    hub.greet()
                }
            }
        }, Modifier.focusName("p/name", begins = here), end = p.name)
        ListRow("Color", {
            tv.sheets.show("color") {
                SideSheet("${p.name}'s color") {
                    // Each of these sends the one thing that was chosen: the server keeps what is left out, and what another screen set meanwhile with it.
                    for ((c, name) in COLORS) ListRow(name, { tv.sheets.close("color"); if (c != p.color) save(tv, p, ProfileRequest(color = c), "${p.name}'s color is now ${name.lowercase()}.") }, Modifier.focusName("color/$c", begins = c == p.color), chosen = c == p.color, before = { ink -> Swatch(look.tones.bar(c).mark, ink) })
                }
            }
        }, Modifier.focusName("p/color"), end = COLORS.firstOrNull { it.first == p.color }?.second.orEmpty())
        if (p.kind == "kid") ListRow(ALLOWED, {
            tv.sheets.show("sees") {
                SideSheet("What ${p.name} can watch") {
                    for ((v, sub) in listOf("kids" to "Children's channels, and family and animated movies and shows. Search finds nothing else.", "family" to "General TV, movies and shows. Only adult content is blocked."))
                        ListRow(seesSay(v), { tv.sheets.close("sees"); if (v != p.sees) save(tv, p, ProfileRequest(sees = v), "${p.name} can now watch ${seesSay(v).lowercase()}.") }, Modifier.focusName("sees/$v", begins = v == p.sees), sub, chosen = v == p.sees, subLines = 4)
                }
            }
        }, Modifier.focusName("p/sees"), end = seesSay(p.sees))
        ListRow(if (p.hasPin) "Change PIN" else "Set a PIN", { newPin(tv, p) }, Modifier.focusName("p/pin"), "Asked on a shared TV before ${p.name}'s profile opens.", icon = Icon.LOCK, subLines = 3)
        if (p.hasPin) ListRow("Remove PIN", { save(tv, p, ProfileRequest(pin = ""), "PIN removed for ${p.name}.") }, Modifier.focusName("p/no-pin"))
        ListRow("Delete ${p.name}'s profile", { tv.sheets.show("phone") { OnPhone("Profiles", "settings/people") } }, Modifier.focusName("p/off"), "On a phone, because their saved data is deleted too.", icon = Icon.TRASH, subLines = 3)
    }
}

internal const val ALLOWED = "Allowed content"

@Composable
private fun NewPerson() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    fun add(kind: String) = typeName(tv, "Profile name", "", "Name") { name, sending ->
        sending.send({ hub.client.addPerson(ProfileRequest(name, kind)) }) {
            tv.sheets.close("name")
            tv.sheets.close("new")
            tv.notices.say("$name can watch here now.", Notices.Kind.GOOD)
            hub.greet()
        }
    }
    SideSheet(ADD_PROFILE) {
        ListRow("Child", { add("kid") }, Modifier.focusName("new/kid", begins = true), "Sees only what is for children. Each adult profile then needs a PIN.", icon = Icon.PERSON, subLines = 3)
        ListRow("Adult", { add("adult") }, Modifier.focusName("new/adult"), icon = Icon.PERSON)
    }
}
