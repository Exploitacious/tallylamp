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

/** Shows, in the same way as movies. */
@Composable
fun ShowsPage() {
    val tv = LocalTv.current
    PageFrame(Page.Shows, "Shows") {
        Empty("Shows come here", "Shelves first, and then all of them.", Modifier.padding(start = look.space.s4), Icon.SHOWS, Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
    }
}
