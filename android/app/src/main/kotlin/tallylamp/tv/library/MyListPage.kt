package tallylamp.tv.library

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

/** My list and the history by day. */
@Composable
fun MyListPage() {
    val tv = LocalTv.current
    PageFrame(Page.MyList, "My list") {
        Empty("My list comes here", "What you keep, and what you were reminded of.", Modifier.padding(start = look.space.s4), Icon.LIBRARY, Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
    }
}
