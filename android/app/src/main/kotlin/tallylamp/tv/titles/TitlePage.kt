package tallylamp.tv.titles

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import tallylamp.core.pages.Page
import tallylamp.core.wire.Target
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.PageFrame
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.look.look

/** One film or show: its art, its facts, the button that matters, and what is like it. */
@Composable
fun TitlePage(key: String) {
    val tv = LocalTv.current
    PageFrame(Page.Title(key), "Title") {
        Empty("Its page comes here", key, Modifier.padding(start = look.space.s4), Icon.MOVIES, Answer("Play", icon = Icon.PLAY) { tv.watch(Target(key)) })
    }
}
