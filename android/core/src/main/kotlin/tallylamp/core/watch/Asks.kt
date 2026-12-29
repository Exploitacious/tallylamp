package tallylamp.core.watch

import tallylamp.core.wire.Prompt
import tallylamp.core.wire.PromptOption

/**
 * The answers to what the house asks, in the order in which they stand: first the one that leaves everything as it is, which is what a stray OK gets. Whatever gives the picture away takes an arrow more.
 */
fun answersOf(p: Prompt): List<PromptOption> = p.options.sortedBy { if (it.id in STAYS) 0 else 1 }

/** "Still watching?": the one answer is yes, and any key is that answer. */
fun isStill(p: Prompt): Boolean = p.options.singleOrNull()?.id == "keep" && p.default != "keep"

/** "Keep watching", "Skip the recording", "Tell me later". */
private val STAYS = setOf("keep", "skip", "remind")

/** For so long after it has come up a key was meant for something else: the finger was on its way already. In milliseconds. */
const val STRAY = 800L
