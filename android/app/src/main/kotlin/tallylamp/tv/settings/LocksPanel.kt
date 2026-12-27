package tallylamp.tv.settings

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.locks.Door
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.Locks
import tallylamp.core.words.Say
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** How long a PIN opens what is locked, in the words of the page. The numbers are the house's (LockRules.minutes). */
private val TIMES = listOf(0 to "This once", 10 to "10 minutes", 30 to "30 minutes", 60 to "1 hour", 120 to "2 hours", -1 to "Until the app starts again")

/**
 * What is locked in the house, and how this TV asks for a PIN. The house keeps it and checks it: nothing that is cleared on the box takes a lock off.
 */
@Composable
internal fun locksHere(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val l = boot?.locks ?: return listOf(Line.Says("lock/wait", "Your house has not said yet what is locked here."))
    fun save(next: LockRules) = saveLocks(tv, hub, l, next)
    val rules = LockRules(l.minutes, l.start, l.settings)
    return buildList {
        add(Line.Does("lock/things", "Locked channels and groups", if (l.any) "" else "None", about = "Hold OK on a channel or a group and choose Lock. On this TV it asks for a grown-up's PIN then, before it plays and before anybody reads what is on.", icon = Icon.LOCK) {
            tv.sheets.show("locked") { LockedThings() }
        })
        if (l.open) add(Line.Does("lock/again", "Lock them again now", if (l.until > 0) "Open until ${tv.keeping.says.clock(l.until)}" else "Open", about = "A PIN has opened what is locked here. This ends that.", icon = Icon.LOCK) {
            tv.scope.launch {
                when (val it = hub.client.lockAgain()) {
                    is Good -> {
                        tv.notices.say("What is locked asks for a PIN again.", Notices.Kind.GOOD)
                        hub.stale()
                    }
                    is Failed -> tv.notices.say(it.say, Notices.Kind.WARN)
                }
            }
        })
        add(Line.Does("lock/open", "A PIN opens it for", TIMES.firstOrNull { it.first == l.minutes }?.second ?: Say.many(l.minutes, "minute"), about = "This once: the one channel, and the next one is asked for again. With a time everything that is locked is open for so long.", icon = Icon.CLOCK) {
            desk.inside("lock/open") {
                val now by hub.boot.collectAsState()
                Choose("A PIN opens it for", TIMES.map { it.first }, { now?.locks?.minutes ?: 0 }, { m -> TIMES.first { it.first == m }.second }, desk, stays = false) { save(rules.copy(minutes = it)) }
            }
        })
        add(Line.Does("lock/start", "A PIN when the app opens", on = l.start, about = "Nothing of the house is seen before it. Back within a few minutes it is not asked for again (This TV, As it was).", icon = Icon.TV) { needsPin(tv, rules.start) { save(rules.copy(start = !l.start)) } })
        add(Line.Does("lock/settings", "A PIN for the settings", on = l.settings, about = "And for everything a grown-up changes about the house from this TV: names, numbers and locks among it.", icon = Icon.SETTINGS) { needsPin(tv, rules.settings) { save(rules.copy(settings = !l.settings)) } })
        // Only where somebody else would find the settings open, because the PIN was given for a channel a moment ago.
        val again = linesOf(Group.PEOPLE, s, leaveOut = setOf(All.Locks.privateStays.id)) // it stands under "Watching privately"
        if (l.settings && l.minutes != 0) addAll(again.filter { it.id == All.Locks.channelsOnly.id })
        addAll(again.filter { it.id != All.Locks.channelsOnly.id })
        if (!l.pin) add(Line.Says("lock/no-pin", "No grown-up here has a PIN yet. The first lock asks for one."))
        else if (!l.asks) add(Line.Says("lock/own", "This TV is a grown-up's own, and opens what is locked without a PIN. Who a screen belongs to is chosen on a phone: Settings, Screens."))
    }
}

/** It is seen at once, and put back when the house does not take it. */
private fun saveLocks(tv: Tv, hub: Hub, was: Locks, next: LockRules) {
    val screen = hub.boot.value?.screen?.id ?: return
    hub.unlocked(was.copy(minutes = next.minutes, start = next.start, settings = next.settings), "rules")
    tv.scope.launch {
        (hub.client.saveLocks(screen, next) as? Failed)?.let {
            hub.unlocked(was, "rules")
            tv.notices.say(it.say, Notices.Kind.WARN)
        }
        hub.greet()
    }
}

/** A lock is put on only by somebody who can open it again: without a PIN the way to one is the first step. [on]: it is there already, and taking it off needs none of that. */
internal fun needsPin(tv: Tv, on: Boolean = false, then: () -> Unit) {
    val boot = tv.hub.value?.boot?.value
    val me = boot?.profile
    if (on || Door.mayLock(me)) return then()
    if (me == null || me.kind == "kid") return asksGrownUp(tv)
    // Another grown-up's opens it as well, for whoever is content to ask them.
    val other = boot.profiles.firstOrNull { it.kind != "kid" && it.hasPin && it.id != me.id }
    tv.sheets.show("needs-pin") {
        QuestionSheet(
            "You need a PIN first", if (other == null) "Whoever locks something has to be able to open it again, and nobody here has a PIN yet." else "Whoever locks something has to be able to open it again. So far only ${other.name}'s PIN would.",
            listOf(Answer("Choose a PIN", primary = true, icon = Icon.LOCK) {
                tv.sheets.close("needs-pin")
                newPin(tv, me, then)
            }, if (other != null) Answer("${other.name}'s will do") { tv.sheets.close("needs-pin"); then() } else Answer("Not now") { tv.sheets.close("needs-pin") }),
        )
    }
}

private class Locked(val key: String, val name: String, val sub: String, val group: Boolean)

/** Everything that is locked in the house: OK takes the lock off. */
@Composable
private fun LockedThings() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var all by remember { mutableStateOf<List<Locked>?>(null) }
    var off by remember { mutableStateOf(emptySet<String>()) }
    var why by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        val groups = hub.client.past { hub.client.groups() }
        val channels = hub.client.changedChannels()
        val no = groups as? Failed ?: channels as? Failed
        if (no != null) why = no.say
        all = (groups as? Good)?.value?.groups.orEmpty().filter { it.locked }.map { Locked(it.id, it.name, if (it.gone) "The provider has no such group any more" else Say.many(it.count, "channel"), true) } +
            (channels as? Good)?.value.orEmpty().filter { it.edit.locked }.map { Locked(it.card.key, it.card.title, if (it.gone) "In no list just now" else if (it.card.number > 0) "Channel ${it.card.number}" else "", false) }
    }
    SideSheet("Locked channels and groups", "OK takes a lock off, and puts it on again.") {
        val it = all ?: return@SideSheet Waiting()
        if (why.isNotEmpty()) Words(why, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
        else if (it.isEmpty()) Words("Nothing is locked. Hold OK on a channel or a group and choose Lock.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
        fun turn(x: Locked) {
            val on = x.key in off
            off = if (on) off - x.key else off + x.key
            tv.scope.launch {
                val no = (if (x.group) hub.client.saveGroup(x.key, tallylamp.core.wire.GroupChange(locked = on)) else hub.client.changeChannel(x.key, tallylamp.core.wire.ChannelChange(locked = on))) as? Failed
                if (no != null) {
                    off = if (on) off + x.key else off - x.key
                    tv.notices.say(no.say, Notices.Kind.WARN)
                } else {
                    tv.notices.say(if (on) "${x.name} is locked." else "${x.name} is open for everybody.", Notices.Kind.GOOD)
                    hub.stale()
                }
            }
        }
        for ((group, part) in listOf(true to it.filter { x -> x.group }, false to it.filter { x -> !x.group })) {
            if (part.isNotEmpty()) MenuPart(if (group) "Groups" else "Channels")
            part.forEachIndexed { i, x -> ListRow(x.name, { turn(x) }, Modifier.focusName("locked/${x.key}", begins = i == 0 && x === it.first()), x.sub, icon = Icon.LOCK, end = if (x.key in off) "Open" else "Locked") }
        }
    }
}
