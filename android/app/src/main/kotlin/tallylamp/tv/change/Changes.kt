package tallylamp.tv.change

import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.Shift
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.ChannelEdit
import tallylamp.core.wire.ChannelFilter
import tallylamp.core.wire.ChannelsChange
import tallylamp.core.wire.ChannelsChanged
import tallylamp.core.wire.GroupChange
import tallylamp.core.wire.Scope
import tallylamp.core.words.Say
import tallylamp.tv.guide.Where
import tallylamp.tv.kit.Notices
import tallylamp.tv.settings.needsPin

/**
 * What a grown-up changes about channels and groups with the remote. It is the house's, so it holds on every screen, and the house says what else came of it: a number that was somebody's, for one. Each can be
 * taken back for as long as its sentence stands there. The house tells all screens when something has changed, this one too, so nothing here reads anything again.
 */
internal class Changes(private val at: Where) {
    private val hub get() = at.room.hub
    private val client get() = hub.client
    private fun warn(it: Failed) = at.tv.notices.say(it.say, Notices.Kind.WARN)

    /** Without the house's own word for it, which comes with the stream, this screen has to know by itself. */
    private fun told() {
        if (!hub.link.link.value.up) hub.stale()
    }

    private fun does(what: suspend () -> Unit) {
        at.room.scope.launch { what() }
    }

    /**
     * How something was, read before it is changed so that Undo can bring it back. Where the PIN's time is over the pad comes here, and not only for the change: without this the change would go through
     * with nothing to bring back. Null when somebody left the pad, and then nothing is to be changed.
     */
    private suspend fun <T> before(read: suspend () -> Answer<T>): Answer<T>? = client.past(read).takeUnless { (it as? Failed)?.code == Failed.LEFT }

    /** [back]: how it was, for Undo; null where nothing can bring that back. */
    private fun <T> ask(what: suspend () -> Answer<T>, back: (suspend () -> Answer<*>)?, done: () -> Unit = {}, words: (T) -> String) = does {
        when (val it = what()) {
            is Good -> {
                told()
                done()
                val say = words(it.value)
                if (back == null) at.tv.notices.say(say, Notices.Kind.GOOD) else at.tv.notices.undo(say, back = {
                    does {
                        (back() as? Failed)?.let(::warn)
                        hub.stale() // what is one person's alone, such as hiding, the house tells only their other screens
                    }
                }, gone = {})
            }
            is Failed -> warn(it)
        }
    }

    // ---- one channel ----

    fun channel(c: ChannelRow, set: ChannelChange, back: ChannelChange, words: String) =
        ask({ client.changeChannel(c.key, set) }, { client.changeChannel(c.key, back) }) { r -> listOf(words, r.say).filter { it.isNotEmpty() }.joinToString(" ") }

    fun rename(c: ChannelRow, was: ChannelEdit, name: String) = channel(c, ChannelChange(name = name), ChannelChange(name = was.name), if (name.isEmpty()) "${c.name} has its original name again." else "Renamed ${c.name} to $name.")
    fun number(c: ChannelRow, was: ChannelEdit, n: Int) = channel(c, ChannelChange(number = n), ChannelChange(number = was.number), if (n == 0) "${c.name} has its original number again." else "${c.name} is now channel $n.")
    fun logo(c: ChannelRow, was: ChannelEdit, logo: String) = ask(
        { client.changeChannel(c.key, ChannelChange(logo = logo)) },
        // A picture that somebody had put there from an address is gone with the change: only its address would bring it back.
        if (was.logo == "own") null else ({ client.changeChannel(c.key, ChannelChange(logo = was.logo)) }),
    ) { if (logo.isEmpty()) "${c.name} has its original logo again." else if (logo == "none") "${c.name} shows its name instead of a logo." else "Changed the logo of ${c.name}." }

    fun shift(c: ChannelRow, was: ChannelEdit, minutes: Int) = channel(c, ChannelChange(shift = minutes), ChannelChange(shift = was.shift), moved(c.name, minutes))

    /** On asks for a PIN that somebody has, off for the PIN. One that is locked with its group says so, because taking off its own lock would change nothing. */
    fun lock(c: ChannelRow, on: Boolean) = needsPin(at.tv, !on) {
        does {
            val d = (client.channel(c.key) as? Good)?.value
            val by = d?.lockedBy.orEmpty()
            if (!on && d?.edit?.locked != true && by.isNotEmpty()) return@does at.sheet("locked-by") { LockedBySheet(at, c, by) }
            ask({ client.changeChannel(c.key, ChannelChange(locked = on)) }, { client.changeChannel(c.key, ChannelChange(locked = !on)) }) {
                if (on) "${c.name} is locked." else if (by.isNotEmpty()) "${c.name} is still locked by the ${by.first()} group." else "${c.name} is unlocked."
            }
        }
    }

    // ---- a group ----

    fun renameGroup(g: Scope, name: String) = ask({ client.saveGroup(g.id, GroupChange(name = name)) }, { client.saveGroup(g.id, GroupChange(name = if (g.was.isEmpty() && g.kind != "house") "" else g.name)) }) { if (name.isEmpty()) "${g.name} has its original name again." else "Renamed ${g.name} to $name." }

    fun lockGroup(id: String, name: String, on: Boolean) = needsPin(at.tv, !on) {
        ask({ client.saveGroup(id, GroupChange(locked = on)) }, { client.saveGroup(id, GroupChange(locked = !on)) }) { if (on) "Locked $name and everything in it." else "Unlocked $name." }
    }

    /** Everything in it by the same, whatever each was moved by before; Undo gives each its own back. */
    fun shiftGroup(g: Scope, minutes: Int) = does {
        val had = before { client.changedChannels() } ?: return@does
        val all = ChannelFilter(scope = g.id, all = true)
        ask({ client.changeChannels(ChannelsChange(where = all, set = ChannelChange(shift = minutes))) }, (had as? Good)?.let { h ->
            suspend {
                val none = client.changeChannels(ChannelsChange(where = all, set = ChannelChange(shift = 0)))
                val in_ = keysOf(g.id)
                back(h.value.filter { it.card.key in in_ && it.edit.shift != 0 }.associate { it.card.key to it.edit.shift }) { ChannelChange(shift = it) } ?: none
            }
        }) { r -> moved(Say.many(r.count, "channel"), minutes) }
    }

    private suspend fun keysOf(scope: String): Set<String> {
        val out = HashSet<String>()
        while (true) {
            val part = (client.guide(scope, out.size, 100, hours = 0.5, all = true) as? Good)?.value ?: return out
            if (part.channels.isEmpty() || !out.addAll(part.channels.map { it.key }) || out.size >= part.total) return out
        }
    }

    /** Gives channels back what each had, those together that had the same. The first refusal ends it. */
    private suspend fun <T> back(had: Map<String, T>, set: (T) -> ChannelChange): Answer<*>? {
        var last: Answer<*>? = null
        for ((v, keys) in had.entries.groupBy({ it.value }, { it.key })) last = client.changeChannels(ChannelsChange(keys = keys, set = set(v))).also { if (it is Failed) return it }
        return last
    }

    fun newGroup(name: String, keys: List<String>, forAll: Boolean) {
        if (!forAll) return at.deeds.newList(name, keys)
        ask({ client.addGroup(name, keys) }, null) { "Created $name for the household." }
    }

    fun removeGroup(g: Scope) = does {
        val had = before { client.groups() } ?: return@does
        // A group that cannot be read is not deleted: there would be nothing to make it again from.
        if (had is Failed) return@does warn(had)
        val keys = (had as Good).value.groups.firstOrNull { it.id == g.id }?.keys.orEmpty()
        ask({ client.removeGroup(g.id) }, { client.addGroup(g.name, keys) }) { "Deleted ${g.name}." }
    }

    /** In a group of the house or in a list of somebody's own, and out of it again. */
    fun inGroup(g: Scope, keys: List<String>, on: Boolean, name: String) {
        val into = listOf(g.id)
        val change = { yes: Boolean -> ChannelsChange(keys = keys, set = ChannelChange(), into = if (yes) into else emptyList(), outOf = if (yes) emptyList() else into) }
        ask({ client.changeChannels(change(on)) }, { client.changeChannels(change(!on)) }) { if (on) "Added $name to ${g.name}." else "Removed $name from ${g.name}." }
    }

    /** Into one and out of the other, in one step. */
    fun moves(from: Scope, to: Scope, keys: List<String>, name: String) =
        ask({ client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), into = listOf(to.id), outOf = listOf(from.id))) }, { client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), into = listOf(from.id), outOf = listOf(to.id))) }) { "Moved $name from ${from.name} to ${to.name}." }

    // ---- many at once ----

    /** How many that would be: the house counts, and nothing has happened yet. */
    suspend fun counts(keys: List<String>): Answer<ChannelsChanged> = client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), `try` = true))

    fun many(keys: List<String>, set: ChannelChange, done: () -> Unit, words: (Int) -> String) = does {
        val had = ((before { client.changedChannels() } ?: return@does) as? Good)?.value?.associate { it.card.key to it.edit }
        val undo: (suspend () -> Answer<*>)? = had?.let { h ->
            suspend {
                val was = keys.associateWith { h[it] ?: ChannelEdit() }
                when {
                    set.locked != null -> back(was.mapValues { it.value.locked }.filterValues { it != set.locked }) { ChannelChange(locked = it) }
                    set.shift != null -> back(was.mapValues { it.value.shift }) { ChannelChange(shift = it) }
                    set.hidden != null -> client.hidden(keys, !set.hidden!!)
                    else -> null
                } ?: Good(Unit)
            }
        }
        ask({ client.changeChannels(ChannelsChange(keys = keys, set = set)) }, undo, done) { words(it.count) }
    }

    /** Names, numbers, logos, offsets and locks as the lists have them. */
    fun asTheyCame(keys: List<String>, done: () -> Unit) = ask({ client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), reset = true)) }, null, done) { "Reset ${Say.many(it.count, "channel")} to the original." }

    fun manyInto(keys: List<String>, g: Scope, done: () -> Unit) = ask(
        { client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), into = listOf(g.id))) }, { client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), outOf = listOf(g.id))) }, done,
    ) { "Added ${Say.many(it.count, "channel")} to ${g.name}." }

    fun manyOutOf(keys: List<String>, g: Scope, done: () -> Unit) = ask(
        { client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), outOf = listOf(g.id))) }, { client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), into = listOf(g.id))) }, done,
    ) { "Removed ${Say.many(it.count, "channel")} from ${g.name}." }
}

/** How it is said that listings were moved by [minutes], of one channel or of many. */
internal fun moved(what: String, minutes: Int) = if (minutes == 0) "Listing times for $what are back to normal." else "Listings for $what now show ${Shift.say(minutes)}."

/** One of the lists somebody can put channels into: their own, and those the house has made for everybody. */
internal val Scope.takesChannels get() = id.startsWith(OWN_LIST) || kind == "house"
