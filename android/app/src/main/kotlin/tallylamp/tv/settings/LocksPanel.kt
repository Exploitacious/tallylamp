package tallylamp.tv.settings

import tallylamp.tv.kit.SheetWaiting
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.browse.readAnew
import tallylamp.core.wire.EditedChannel
import tallylamp.core.wire.Group as HouseGroup
import tallylamp.core.locks.Door
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Holds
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
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** How long a PIN opens what is locked, in the words of the page. The numbers are the house's (LockRules.minutes). */
private val TIMES = listOf(0 to "Ask every time", 10 to "10 minutes", 30 to "30 minutes", 60 to "1 hour", 120 to "2 hours", -1 to "Until the app restarts")

/**
 * What is locked in the house, and how this TV asks for a PIN. The house keeps it and checks it: nothing that is cleared on the box takes a lock off.
 */
@Composable
internal fun locksHere(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val l = boot?.locks ?: return listOf(lacking("lock/wait", "Locks", "Your server hasn't said yet what is locked here.", locked = false) { hub.greet() })
    val rules = LockRules(l.minutes, l.start, l.settings)
    // On what is locked by now: the choices may have stood for a while, and the rest of the rules is not this press's. Choosing what is chosen already changes nothing, and so asks for no PIN.
    fun save(how: (LockRules) -> LockRules, done: () -> Unit = {}) {
        val was = hub.boot.value?.locks ?: return
        val now = LockRules(was.minutes, was.start, was.settings)
        if (how(now) != now) saveLocks(tv, hub, was, how(now), done) else done()
    }
    return buildList {
        add(Line.Does("lock/things", LOCKED_THINGS, if (l.any) "" else "None", about = "Long press OK on a channel or a group and choose Lock. A locked one asks for an adult's PIN here before it plays or shows its schedule.", holds = Holds.EVERYONE) {
            tv.sheets.show("locked") { LockedThings() }
        })
        if (l.open) add(Line.Does("lock/again", "Lock now", if (l.until > 0) "Open until ${tv.keeping.says.clock(l.until)}" else "Open", about = "A PIN opened what is locked here. This locks it again now.", opens = false, holds = Holds.TV) {
            tv.scope.launch {
                when (val it = hub.client.lockAgain()) {
                    is Good -> {
                        tv.notices.say("Locked again. It asks for a PIN.", Notices.Kind.GOOD)
                        hub.stale()
                    }
                    is Failed -> tv.notices.say(it.say, Notices.Kind.WARN)
                }
            }
        })
        add(Line.Does("lock/open", PIN_FOR, TIMES.firstOrNull { it.first == l.minutes }?.second ?: Say.many(l.minutes, "minute"), about = "Ask every time opens one channel. A time limit keeps locked channels open on this TV. Settings can still ask each time you enter.", holds = Holds.TV) {
            desk.inside("lock/open") {
                val now by hub.boot.collectAsState()
                // The choices stay until the server has answered, so that a PIN is asked over them. Closed first, the pad could come before the ring was back on its row, and then left it at the top of the page.
                Choose(PIN_FOR, TIMES.map { it.first }, { now?.locks?.minutes ?: 0 }, { m -> TIMES.first { it.first == m }.second }, desk, stays = true) { save({ r -> r.copy(minutes = it) }, desk::close) }
            }
        })
        add(Line.Does("lock/start", PIN_AT_START, on = l.start, about = "Nothing from your server shows before the PIN. It isn't asked again if you come back within the time under This TV, ${All.ThisTv.asLeft.label}.", holds = Holds.TV) { needsPin(tv, rules.start) { save({ it.copy(start = !l.start) }) } })
        add(Line.Does("lock/settings", PIN_FOR_SETTINGS, on = l.settings, about = "Also asked before an adult changes shared settings from this TV, such as channel names, numbers and locks.", holds = Holds.TV) { needsPin(tv, rules.settings) { save({ it.copy(settings = !l.settings) }) } })
        // Only where somebody else would find the settings open, because the PIN was given for a channel a moment ago.
        val again = linesOf(Group.PEOPLE, s, leaveOut = setOf(All.Locks.privateStays.id)) // it stands under "Watching privately"
        if (l.settings && l.minutes != 0) addAll(again.filter { it.id == All.Locks.channelsOnly.id })
        addAll(again.filter { it.id != All.Locks.channelsOnly.id })
        if (!l.pin) add(Line.Says("lock/no-pin", "No adult profile has a PIN yet. You set one with the first lock."))
        else if (!l.asks) add(Line.Says("lock/own", "This is an adult's own TV, so it opens what is locked without a PIN. Change that on a phone under Settings, Devices and sign-in."))
    }
}

internal const val LOCKED_THINGS = "Locked channels and groups"
internal const val PIN_FOR = "Remember PIN for"
internal const val PIN_AT_START = "Require a PIN at startup"
internal const val PIN_FOR_SETTINGS = "Require a PIN for Settings"

/** It is seen at once, and put back when the house does not take it. */
private fun saveLocks(tv: Tv, hub: Hub, was: Locks, next: LockRules, done: () -> Unit) {
    val screen = hub.boot.value?.screen?.id ?: return
    hub.unlocked(was.copy(minutes = next.minutes, start = next.start, settings = next.settings), "rules")
    tv.scope.launch {
        (hub.client.saveLocks(screen, next, LockRules(was.minutes, was.start, was.settings)) as? Failed)?.let {
            hub.unlocked(was, "rules")
            tv.notices.say(it.say, Notices.Kind.WARN)
        }
        hub.greet()
        done()
    }
}

internal const val NEEDS_PIN = "Set a PIN first"

/** Where another grown-up has a PIN already, a PIN of one's own is one of two ways. */
internal const val PIN_OPTION = "Choose a PIN option"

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
            if (other == null) NEEDS_PIN else PIN_OPTION,
            if (other == null) "Add a PIN to your profile first, so that you can open what you lock." else "Set your own PIN or continue with ${other.name}'s PIN. You'll need an adult's PIN to open locked channels on a shared TV.",
            listOf(Answer("Set PIN", primary = true, icon = Icon.LOCK) {
                tv.sheets.close("needs-pin")
                newPin(tv, me, then)
            }, if (other != null) Answer("Continue with ${other.name}'s PIN") { tv.sheets.close("needs-pin"); then() } else Answer("Cancel") { tv.sheets.close("needs-pin") }),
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
    /** Turned here, and not answered yet. */
    val writing = remember { mutableListOf<String>() }
    var why by remember { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(again) {
        why = ""
        var turned = off - writing
        val groups = hub.client.past { hub.client.groups() }
        val channels = if ((groups as? Failed)?.code == Failed.LEFT) null else hub.client.past { hub.client.changedChannels() }
        val no = groups as? Failed ?: channels as? Failed
        if (no?.code == Failed.LEFT) return@LaunchedEffect Unit.also { tv.sheets.close("locked") }
        if (no != null) why = no.say
        // What was unlocked here before the question went out, and is locked in the answer, somebody has locked again since.
        fun came(groups: List<HouseGroup>, channels: List<EditedChannel>) {
            val locked = groups.filter { it.locked }.map { Locked(it.id, it.name, if (it.gone) "Your provider no longer has this group" else Say.many(it.count, "channel"), true) } +
                channels.filter { it.edit.locked }.map { Locked(it.card.key, it.card.title, if (it.gone) "Not in any list right now" else if (it.card.number > 0) "Channel ${it.card.number}" else "", false) }
            off = off - locked.map { it.key }.filter { it in turned }.toSet()
            all = readAnew(all.orEmpty(), locked, off) { it.key }
        }
        came((groups as? Good)?.value?.groups.orEmpty(), (channels as? Good)?.value.orEmpty())
        // Nothing to show of what did not all come: that nothing is locked is not known, also while it is asked again.
        if (no != null && all.orEmpty().isEmpty()) all = null
        // Read anew as another device locks or unlocks, without a pad over whoever only looks. What was turned here keeps its line.
        hub.changed.collect { what ->
            if (what != "all") return@collect
            turned = off - writing
            val g = hub.client.groups()
            val c = hub.client.changedChannels()
            // What stands here may be old where either did not come, and that is said over it.
            why = ((g as? Failed) ?: (c as? Failed))?.say.orEmpty()
            if (g is Good && c is Good) came(g.value.groups, c.value)
        }
    }
    SideSheet(LOCKED_THINGS, "OK removes the lock for everyone. Press OK again to put it back.") {
        val it = all ?: return@SideSheet if (why.isEmpty()) SheetWaiting { tv.sheets.close() } else Unavailable(why, { tv.sheets.close() }) { again++ }
        if (why.isNotEmpty()) Unavailable(why, { tv.sheets.close() }) { again++ }
        else if (it.isEmpty()) NothingHere("Nothing is locked. Long press OK on a channel or a group and choose Lock.") { tv.sheets.close() }
        fun turn(x: Locked) {
            val on = x.key in off
            off = if (on) off - x.key else off + x.key
            writing += x.key
            tv.scope.launch {
                val no = (if (x.group) hub.client.saveGroup(x.key, tallylamp.core.wire.GroupChange(locked = on)) else hub.client.changeChannel(x.key, tallylamp.core.wire.ChannelChange(locked = on))) as? Failed
                writing -= x.key
                if (no != null) {
                    off = if (on) off + x.key else off - x.key
                    tv.notices.say(no.say, Notices.Kind.WARN)
                } else {
                    tv.notices.say(if (on) "${x.name} is locked." else "${x.name} is unlocked for everyone.", Notices.Kind.GOOD)
                    hub.stale()
                }
            }
        }
        for ((group, part) in listOf(true to it.filter { x -> x.group }, false to it.filter { x -> !x.group })) {
            if (part.isNotEmpty()) MenuPart(if (group) "Groups" else "Channels")
            part.forEachIndexed { i, x -> ListRow(x.name, { turn(x) }, Modifier.focusName("locked/${x.key}", begins = i == 0 && x === it.first()), x.sub, icon = if (x.key in off) Icon.UNLOCK else Icon.LOCK, end = if (x.key in off) "Unlocked" else "Locked") }
        }
    }
}
