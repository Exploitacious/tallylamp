package tallylamp.tv.home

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

/** Home: the lead, and the rows of the server. They come in this package. */
@Composable
fun HomePage() {
    val tv = LocalTv.current
    PageFrame(Page.Home, "Home") {
        Empty("Home comes here", "What is on for you, and what you were watching.", Modifier.padding(start = look.space.s4), Icon.HOME, Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
    }
}
