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

/** Movies: shelves with ways in, and the wall with its filters. They come in this package. */
@Composable
fun MoviesPage() {
    val tv = LocalTv.current
    PageFrame(Page.Movies, "Movies") {
        Empty("Movies come here", "Shelves first, and then all of them.", Modifier.padding(start = look.space.s4), Icon.MOVIES, Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
    }
}
