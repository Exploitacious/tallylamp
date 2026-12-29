package tallylamp.tv.change

import tallylamp.core.guide.putBack
import tallylamp.tv.kit.Sending
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.Shift
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.Stamped
import tallylamp.core.house.orNull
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
     * [back]: how it was, for Undo; null where nothing can bring that back. [done]: what happens once the house has said yes, such as closing the sheet. [form]: what somebody typed, which stays in its
     * form until then, and a no is said there. [looks]: how the thing that was changed stands, as the house has it; where that is no longer as this change left it, somebody else has had it since, and Undo
     * would write over theirs. Null: it could not be read.
     */
    private fun <T> ask(what: suspend () -> Answer<T>, back: (suspend () -> Answer<*>)?, done: () -> Unit = {}, form: Sending? = null, looks: (suspend () -> Any?)? = null, words: (T) -> String) {
        fun came(value: T) {
            told()
            done()
            val say = words(value)
            if (back == null) return at.tv.notices.say(say, Notices.Kind.GOOD)
            // Looked at once, right after the change.
            val mine = looks?.let { at.tv.scope.async { it() } }
            val moved: suspend () -> String? = { mine?.await()?.let { left -> looks()?.let { now -> if (now == left) null else "" } } }
            at.tv.notices.undo(say, back = {
                does {
                    // Unread is not unchanged: an Undo that cannot see how it stands would write over whatever another screen has made of it.
                    val left = mine?.await()
                    val now = looks?.invoke()
                    val no = if (looks != null && (left == null || now == null)) "Your server didn't say how this stands now, so nothing was undone."
                        else if (left != now) "This has changed again since, so it was left as it is." else null
                    if (no != null) return@does at.tv.notices.say(no, Notices.Kind.WARN)
                    (back() as? Failed)?.let(::warn)
                    hub.stale() // what is one person's alone, such as hiding, the house tells only their other screens
                }
            }, gone = {}, about = listOf("channels", "locks", "hidden", "lists"), moved = moved)
        }
        if (form != null) return form.send(what, ::came)
        does {
            when (val it = what()) {
                is Good -> came(it.value)
                is Failed -> warn(it)
            }
        }
    }

    /**
     * What there was before a change, asked before anything is changed: Undo goes back to that, and not to the opposite of what was done, which is something else for whatever was so already. False when the house does not say
     * it: then nothing is changed either, and it has said why.
     */
    private suspend fun <T> had(ask: suspend () -> Answer<T>, then: suspend (T) -> Unit): Boolean = when (val it = client.past(ask)) {
        is Good -> true.also { _ -> then(it.value) }
        is Failed -> false.also { _ -> warn(it) }
    }

    // ---- one channel ----

    fun channel(c: ChannelRow, set: ChannelChange, back: ChannelChange, words: String, done: () -> Unit = {}, form: Sending? = null) =
        ask({ client.changeChannel(c.key, set) }, { client.changeChannel(c.key, back) }, done, form, looks = editOf(c.key)) { r -> listOf(words, r.say).filter { it.isNotEmpty() }.joinToString(" ") }

    /** What the household has made of a channel. */
    private fun editOf(key: String): suspend () -> Any? = { client.channel(key).orNull()?.let { it.edit ?: ChannelEdit() } }

    /** A group's name and lock. */
    private fun groupNow(id: String): suspend () -> Any? = { client.groups().orNull()?.let { all -> all.groups.firstOrNull { it.id == id }?.let { it.name to it.locked } ?: "gone" } }

    private fun editsOf(keys: Set<String>): suspend () -> Any? = { client.changedChannels().orNull()?.filter { it.card.key in keys }?.associate { it.card.key to it.edit } }

    fun rename(c: ChannelRow, was: ChannelEdit, name: String, form: Sending, done: () -> Unit) =
        channel(c, ChannelChange(name = name), ChannelChange(name = was.name), if (name.isEmpty()) "${c.name} has its original name again." else "Renamed ${c.name} to $name.", done, form)

    fun number(c: ChannelRow, was: ChannelEdit, n: Int, form: Sending, done: () -> Unit) =
        channel(c, ChannelChange(number = n), ChannelChange(number = was.number), if (n == 0) "${c.name} has its original number again." else "${c.name} is now channel $n.", done, form)
    fun logo(c: ChannelRow, was: ChannelEdit, logo: String) = ask(
        { client.changeChannel(c.key, ChannelChange(logo = logo)) },
        // A picture that somebody had put there from an address is gone with the change: only its address would bring it back.
        if (was.logo == "own") null else ({ client.changeChannel(c.key, ChannelChange(logo = was.logo)) }),
        looks = editOf(c.key),
    ) { if (logo.isEmpty()) "${c.name} has its original logo again." else if (logo == "none") "${c.name} shows its name instead of a logo." else "Changed the logo of ${c.name}." }

    fun shift(c: ChannelRow, was: ChannelEdit, minutes: Int) = channel(c, ChannelChange(shift = minutes), ChannelChange(shift = was.shift), moved(c.name, minutes))

    /** On asks for a PIN that somebody has, off for the PIN. One that is locked with its group says so, because taking off its own lock would change nothing. */
    fun lock(c: ChannelRow, on: Boolean) = needsPin(at.tv, !on) {
        does {
            // Without it a channel that its group locks would be said to be unlocked.
            val d = when (val it = client.channel(c.key)) {
                is Good -> it.value
                is Failed -> return@does warn(it)
            }
            val by = d.lockedBy
            if (!on && d.edit?.locked != true && by.isNotEmpty()) return@does at.sheet("locked-by") { LockedBySheet(at, c, by) }
            ask({ client.changeChannel(c.key, ChannelChange(locked = on)) }, { client.changeChannel(c.key, ChannelChange(locked = !on)) }, looks = editOf(c.key)) {
                if (on) "${c.name} is locked." else if (by.isNotEmpty()) "${c.name} is still locked by the ${by.first()} group." else "${c.name} is unlocked for everyone."
            }
        }
    }

    // ---- a group ----

    fun renameGroup(g: Scope, name: String, form: Sending, done: () -> Unit) = ask(
        { client.saveGroup(g.id, GroupChange(name = name)) }, { client.saveGroup(g.id, GroupChange(name = if (g.was.isEmpty() && g.kind != "house") "" else g.name)) }, done, form, looks = groupNow(g.id),
    ) { if (name.isEmpty()) "${g.name} has its original name again." else "Renamed ${g.name} to $name." }

    fun lockGroup(id: String, name: String, on: Boolean) = needsPin(at.tv, !on) {
        ask({ client.saveGroup(id, GroupChange(locked = on)) }, { client.saveGroup(id, GroupChange(locked = !on)) }, looks = groupNow(id)) { if (on) "Locked $name and everything in it." else "Unlocked $name for everyone." }
    }

    /** Everything in it by the same, whatever each was moved by before; Undo gives each its own back. */
    fun shiftGroup(g: Scope, minutes: Int) = does {
        val all = ChannelFilter(scope = g.id, all = true)
        had({ client.changedChannels() }) { was ->
            // Which are in it says what Undo gives back: with half of them it would take the rest away for good.
            had({ keysOf(g.id) }) { in_ ->
                ask({ client.changeChannels(ChannelsChange(where = all, set = ChannelChange(shift = minutes))) }, {
                    val none = client.changeChannels(ChannelsChange(where = all, set = ChannelChange(shift = 0)))
                    back(was.filter { it.card.key in in_ && it.edit.shift != 0 }.associate { it.card.key to it.edit.shift }) { ChannelChange(shift = it) } ?: none
                }, looks = editsOf(in_)) { r -> moved(Say.many(r.count, "channel"), minutes) }
            }
        }
    }

    private suspend fun keysOf(scope: String): Answer<Set<String>> {
        val out = HashSet<String>()
        while (true) {
            val part = when (val it = client.guide(scope, out.size, 100, hours = 0.5, all = true)) {
                is Good -> it.value
                is Failed -> return it
            }
            if (part.channels.isEmpty() || !out.addAll(part.channels.map { it.key }) || out.size >= part.total) return Good(out)
        }
    }

    /** Gives channels back what each had, those together that had the same. The first refusal ends it. */
    private suspend fun <T> back(had: Map<String, T>, set: (T) -> ChannelChange): Answer<*>? {
        var last: Answer<*>? = null
        for ((v, keys) in had.entries.groupBy({ it.value }, { it.key })) last = client.changeChannels(ChannelsChange(keys = keys, set = set(v))).also { if (it is Failed) return it }
        return last
    }

    fun newGroup(name: String, keys: List<String>, forAll: Boolean, form: Sending, done: () -> Unit) {
        if (!forAll) return at.deeds.newList(name, keys, form) { done() }
        ask({ client.addGroup(name, keys) }, null, done, form) { "Created $name for the household." }
    }

    /** A group of the house as a menu opened on it: its stamp, or where the server does not give that without the settings' PIN, the channels that were in it. */
    class Opened(val stamp: String?, val keys: Set<String>?)

    suspend fun opened(g: Scope): Opened {
        client.ownStamp(Stamped.GROUP, g.id, "") // read after what this TV is still writing to it
        val stamp = client.groups().orNull()?.groups?.firstOrNull { it.id == g.id }?.stamp
        // The guide says what is in it and asks for no PIN.
        return Opened(stamp, if (stamp == null) keysOf(g.id).orNull() else null)
    }

    /**
     * Undo makes it anew, with everything that was in it, and with its lock in the same step: a group that comes back open would show to everybody what somebody had locked. [opening]: it as the menu was
     * opened on it. The guide's count is this person's own and says nothing of the group's.
     */
    fun removeGroup(g: Scope, opening: Deferred<Opened>? = null) = does {
        val seen = opening?.await()
        // First what this TV is still writing to it, so that the group is read with that.
        val mine = seen?.stamp?.let { client.ownStamp(Stamped.GROUP, g.id, it) }
        had({ client.groups() }) { all ->
            val was = all.groups.firstOrNull { it.id == g.id } ?: return@had at.tv.notices.say("${g.name} was already deleted.")
            fun changed() = at.tv.notices.say("${g.name} was changed meanwhile, so it was not deleted.", Notices.Kind.WARN)
            // Somebody who has made one of that name meanwhile has it.
            fun delete() = ask({ client.removeGroup(g.id, was.stamp) }, { client.addGroup(was.name, was.keys, was.locked) }, looks = { client.groups().orNull()?.let { now -> now.groups.none { it.name == was.name } } }) { "Deleted ${g.name}." }
            if (if (seen?.stamp != null) was.stamp != seen.stamp && was.stamp != mine else was.name != g.name || was.locked != g.lock.isNotEmpty()) return@had changed()
            if (seen == null || seen.stamp != null) return@had delete()
            if (seen.keys == null) return@had at.tv.notices.say("Your server didn't say what was in ${g.name}, so it was not deleted.", Notices.Kind.WARN)
            had({ keysOf(g.id) }) { now -> if (now == seen.keys) delete() else changed() }
        }
    }

    /** What is in groups of the house and lists of somebody's own, in its order. */
    private suspend fun members(of: List<Scope>): Answer<Map<Scope, List<String>>> {
        val out = HashMap<Scope, List<String>>()
        if (of.any { it.kind == "house" }) when (val all = client.groups()) {
            is Good -> for (g in of) all.value.groups.firstOrNull { it.id == g.id }?.let { out[g] = it.keys }
            is Failed -> return all
        }
        if (of.any { it.kind != "house" }) when (val all = client.lists()) {
            is Good -> for (g in of) all.value.firstOrNull { it.id.removePrefix(OWN_LIST) == g.id.removePrefix(OWN_LIST) }?.let { out[g] = it.keys }
            is Failed -> return all
        }
        return Good(out)
    }

    /** [keys] are in [g] as they were in [had], and everything else in it stays as it is by now. */
    private suspend fun back(g: Scope, had: List<String>, keys: List<String>): Answer<*> {
        if (g.kind != "house") return client.editList(g.id) { putBack(it, had, keys) }
        val now = when (val it = members(listOf(g))) {
            is Good -> it.value[g] ?: return Failed.Refused(404, "gone", "That group doesn't exist anymore.")
            is Failed -> return it
        }
        val next = putBack(now, had, keys)
        return when {
            next == now -> Good(Unit)
            next.isEmpty() -> client.saveGroup(g.id, GroupChange(remove = now)) // no keys at all would say nothing about them
            else -> client.saveGroup(g.id, GroupChange(keys = next))
        }
    }

    /** [keys] into one and out of the other. Undo puts these alone back where they were. */
    private fun puts(keys: List<String>, into: Scope?, outOf: Scope?, done: () -> Unit = {}, words: (Int) -> String) = does {
        val both = listOfNotNull(into, outOf)
        had({ members(both) }) { was ->
            ask({ client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), into = listOfNotNull(into?.id), outOf = listOfNotNull(outOf?.id))) }, {
                var last: Answer<*> = Good(Unit)
                for ((g, had) in was) {
                    last = back(g, had, keys)
                    if (last is Failed) break
                }
                last
            }, done, looks = { members(both).orNull()?.entries?.associate { (g, now) -> g.id to now.filter { it in keys }.toSet() } }) { words(it.count) }
        }
    }

    /** In a group of the house or in a list of somebody's own, and out of it again. */
    fun inGroup(g: Scope, keys: List<String>, on: Boolean, name: String) = puts(keys, g.takeIf { on }, g.takeIf { !on }) { if (on) "Added $name to ${g.name}." else "Removed $name from ${g.name}." }

    /** Into one and out of the other, in one step. */
    fun moves(from: Scope, to: Scope, keys: List<String>, name: String) = puts(keys, to, from) { "Moved $name from ${from.name} to ${to.name}." }

    // ---- many at once ----

    /** How many that would be: the house counts, and nothing has happened yet. */
    suspend fun counts(keys: List<String>): Answer<ChannelsChanged> = client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), `try` = true))

    fun many(keys: List<String>, set: ChannelChange, done: () -> Unit, words: (Int) -> String) = does {
        val change = suspend { client.changeChannels(ChannelsChange(keys = keys, set = set)) }
        // Hiding is one person's own, and what they had hidden before stays hidden with Undo.
        val hides = set.hidden
        if (hides != null) had({ client.hiddenThings() }) { was ->
            val then = was.channels.map { it.key }.toSet()
            val changed = keys.filter { (it in then) != hides }
            ask(change, { if (changed.isEmpty()) Good(Unit) else client.hidden(changed, !hides) }, done, looks = { client.hiddenThings().orNull()?.channels?.map { it.key }?.filter { it in changed }?.toSet() }) { words(it.count) }
        } else had({ client.changedChannels() }) { all ->
            val edits = all.associate { it.card.key to it.edit }
            val was = keys.associateWith { edits[it] ?: ChannelEdit() }
            ask(change, {
                when {
                    set.locked != null -> back(was.mapValues { it.value.locked }.filterValues { it != set.locked }) { ChannelChange(locked = it) }
                    set.shift != null -> back(was.mapValues { it.value.shift }) { ChannelChange(shift = it) }
                    else -> null
                } ?: Good(Unit)
            }, done, looks = editsOf(keys.toSet())) { words(it.count) }
        }
    }

    /** Names, numbers, logos, offsets and locks as the lists have them. */
    fun asTheyCame(keys: List<String>, done: () -> Unit) = ask({ client.changeChannels(ChannelsChange(keys = keys, set = ChannelChange(), reset = true)) }, null, done) { "Reset ${Say.many(it.count, "channel")} to the original." }

    fun manyInto(keys: List<String>, g: Scope, done: () -> Unit) = puts(keys, g, null, done) { "Added ${Say.many(it, "channel")} to ${g.name}." }
    fun manyOutOf(keys: List<String>, g: Scope, done: () -> Unit) = puts(keys, null, g, done) { "Removed ${Say.many(it, "channel")} from ${g.name}." }
}

/** How it is said that listings were moved by [minutes], of one channel or of many. */
internal fun moved(what: String, minutes: Int) = if (minutes == 0) "Listing times for $what are back to normal." else "Listings for $what now show ${Shift.say(minutes)}."

/** One of the lists somebody can put channels into: their own, and those the house has made for everybody. */
internal val Scope.takesChannels get() = id.startsWith(OWN_LIST) || kind == "house"
