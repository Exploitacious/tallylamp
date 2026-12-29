package tallylamp.core.keys

/**
 * Whoever shows the number being typed: in the app, the tuning machine (tallylamp.core.tune), which collects the digits, asks
 * the house what they can become and decides when they make a number. The key engine collects none; it reports each digit as
 * [KeyOutcome.Digit]. While digits are [shown], OK, Back and Delete are theirs, and they hear when somebody goes on to
 * something else.
 */
interface NumberPad {
    val shown: Boolean

    /** OK: the number as it stands. */
    fun take()

    /** Delete: one digit less. */
    fun erase()

    /** Back, or another key: forget what was typed. */
    fun drop()

    /** Nobody shows any. */
    object None : NumberPad {
        override val shown = false
        override fun take() = Unit
        override fun erase() = Unit
        override fun drop() = Unit
    }
}
