package tallylamp.core.pages

import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Settings

/** What was open when the app was left, and when that was, in milliseconds of a clock that also counts sleep. */
@kotlinx.serialization.Serializable
data class LeftAt(val pages: Pages, val at: Long, /** Which start of the box that clock belongs to. */ val boot: Int = 0, /** Nobody left it: the box went to sleep with the app in front. */ val asleep: Boolean = false)

/** How the app comes up. */
data class Start(val pages: Pages, val plays: Plays) {
    sealed interface Plays {
        data object Nothing : Plays

        /** What was on when the app was left a moment ago, and nothing when nothing was: Tuner.appShown. */
        data object AsItWas : Plays

        /** The last channel, or what a crash interrupted: Tuner.openLast. */
        data object Last : Plays
        data class Channel(val key: String) : Plays
    }

    companion object {
        /**
         * [known]: the house lets this screen in. [person]: somebody was chosen on it. [last]: a channel was on here before. [left] is null when that is unknown. [title]: the last thing on was a
         * movie or a recording that somebody was in the middle of. [closed]: this TV asks for a PIN before it opens.
         * The picture comes first: nothing here waits for an answer of the house.
         */
        fun of(settings: Settings, known: Boolean, person: Boolean, last: Boolean, left: LeftAt?, now: Long, boot: Int, title: Boolean = false, closed: Boolean = false, typed: Boolean = false): Start {
            if (!known) return Start(Pages(Page.Pairing), Plays.Nothing)
            if (asksFirst(settings, left, now, boot, closed)) return Start(Pages(Page.Closed), Plays.Nothing)
            if (!person || settings[All.Locks.ask]) return Start(Pages(Page.People), Plays.Nothing)
            val opens = settings[All.ThisTv.opens]
            val lately = !begins(settings, left, now, boot)
            val pages = left?.pages?.takeUnless { it.top.gate }
            // What somebody was typing into a form is there when they come back, however long that was: the form lies over the page it was opened on.
            if (typed && pages != null) return Start(pages, Plays.AsItWas)
            // Who wants to begin at Home never lands in a picture, also when they were away for a moment only. What they were in the middle of is the first thing there.
            // A box that only slept for a moment is no beginning: the movie that was stopped there is on the screen again.
            if (opens == Opens.HOME && (!lately || pages == null || pages.top == Page.Watching && !left.asleep)) return Start(Pages(Page.Home), Plays.Nothing)
            if (pages != null && lately) return Start(pages, Plays.AsItWas)
            // It goes before what the app opens with otherwise. After hours it asks first, which is the tuner's to know (TunerState.left).
            if (title && settings[All.ThisTv.resume]) return Start(Pages(Page.Watching), Plays.AsItWas)
            if (pages != null && opens == Opens.AS_LEFT) return Start(pages, if (last) Plays.Last else Plays.Nothing)
            return when (opens) {
                Opens.HOME -> Start(Pages(Page.Home), Plays.Nothing)
                Opens.GUIDE -> Start(Pages(Page.Guide), if (last) Plays.Last else Plays.Nothing)
                Opens.CHANNEL -> settings[All.ThisTv.channel].let { key -> if (key.isEmpty()) onLast(last) else Start(Pages(Page.Watching), Plays.Channel(key)) }
                Opens.LAST, Opens.AS_LEFT -> onLast(last)
            }
        }

        /**
         * Whether the app begins, and does not only come back from a moment away: a PIN that opened something "until the app starts again" is over with this, and where one is asked for at the start it is asked for
         * now. The clock begins anew with the box, so what was left before that was left long ago.
         */
        fun begins(settings: Settings, left: LeftAt?, now: Long, boot: Int): Boolean = left == null || left.boot != boot || now - left.at !in 0 until settings[All.ThisTv.asLeft] * 60_000L

        /**
         * Whether the PIN of a TV that asks for one before it opens is asked for now. Whoever left the pad unanswered finds it there again, however soon they are back: a moment away has let nobody in. Then no word of the
         * house is needed for it either, which may not come: somebody has pulled its cable.
         */
        fun asksFirst(settings: Settings, left: LeftAt?, now: Long, boot: Int, closed: Boolean): Boolean = closed && (begins(settings, left, now, boot) || left?.pages?.top == Page.Closed)

        /** Where nothing was on yet, the guide is where one finds something. */
        private fun onLast(last: Boolean) = if (last) Start(Pages(Page.Watching), Plays.Last) else Start(Pages(Page.Guide), Plays.Nothing)
    }
}
