package tallylamp.tv.recordings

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

/** Recordings: on the air, to come, by show, single, and missed ones with the reason. */
@Composable
fun RecordingsPage() {
    val tv = LocalTv.current
    PageFrame(Page.Recordings, "Recordings") {
        Empty("Recordings come here", "What is recorded, and what is to come.", Modifier.padding(start = look.space.s4), Icon.RECORD, Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
    }
}
