package tallylamp.core.settings

/**
 * What Tallylamp does as it comes to the front, in the order in which tallylamp.core.pages.Start decides it. The page of settings says it beside "Start screen" and what else goes into it, because
 * one of them alone ("Specific channel") is not the whole truth: what was left a moment ago and a movie that was not finished go before it. StartOrderTest holds these words against Start.
 *
 * [channel]: what the chosen channel is called, null when none is chosen. [pin]: this TV asks for a PIN before it opens (LockRules.start).
 */
fun startOrder(s: Settings, channel: String?, pin: Boolean): List<String> = buildList {
    val opens = s[All.ThisTv.opens]
    val then = when (opens) {
        Opens.HOME -> "Home"
        Opens.GUIDE -> "the guide, with the last channel playing"
        Opens.CHANNEL -> channel ?: LAST
        Opens.LAST -> LAST
        Opens.AS_LEFT -> "the screen you left"
    }
    if (pin) add("It asks for an adult's PIN.")
    // With the question who is watching nothing of what was left comes back: it may be somebody else's.
    if (s[All.Locks.ask]) {
        add("It asks who's watching.")
        add("Then it opens $then.")
        return@buildList
    }
    val within = s[All.ThisTv.asLeft]
    if (within > 0) add("Back within ${All.ThisTv.asLeft.kind.say(within)}: the screen you left" + if (opens == Opens.HOME) ", unless that was full-screen video." else ".")
    if (s[All.ThisTv.resume] && opens != Opens.HOME) add("Otherwise a movie or recording you hadn't finished, if it was on last.")
    add((if (size > 0) "Otherwise " else "It opens ") + "$then.")
}

private const val LAST = "the last channel, or the guide when none has played"
