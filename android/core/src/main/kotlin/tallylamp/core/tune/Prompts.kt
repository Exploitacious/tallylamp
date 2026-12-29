package tallylamp.core.tune

import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.Job
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.Target

/** What the house asks this screen, for as long as it wants to know. */
internal class Prompts(private val desk: Desk, private val time: HouseTime, private val byItself: (Target) -> Unit) {
    private val open = LinkedHashMap<String, Pair<Prompt, Job>>()

    val soonest: Prompt? get() = open.values.minByOrNull { it.first.deadline }?.first

    operator fun get(id: String): Prompt? = open[id]?.first

    fun asks(p: Prompt) {
        withdraw(p.id)
        val wait = (p.deadline * 1000 - time.unix).milliseconds
        // The house keeps what it asked, and tells a screen that comes back all of it, the withdrawal last. What was decided without
        // this screen hours ago is not to start anything now.
        if (!wait.isPositive()) return
        open[p.id] = p to desk.later(wait) {
            open.remove(p.id)
            // What happens at the deadline happens at the server; what is to be played then only this screen can.
            p.options.firstOrNull { it.id == p.default }?.play?.let(byItself)
        }
    }

    fun withdraw(id: String) {
        open.remove(id)?.second?.cancel()
    }

    fun clear() {
        for (id in open.keys.toList()) withdraw(id)
    }
}
