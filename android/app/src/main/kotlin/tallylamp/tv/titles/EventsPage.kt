package tallylamp.tv.titles

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import tallylamp.core.pages.Page
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.PageFrame
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.look.look

/** Games and other events: a board by hour and by sport. */
@Composable
fun EventsPage() {
    val tv = LocalTv.current
    PageFrame(Page.Events, "Events") {
        Empty("Events come here", "Games and shows of today and this week.", Modifier.padding(start = look.space.s4), Icon.EVENTS, Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
    }
}
