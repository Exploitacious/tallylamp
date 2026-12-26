package tallylamp.tv.search

import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import tallylamp.core.pages.Page
import tallylamp.tv.frame.PageFrame
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Search: the field, by letters or by voice, and the answers beside it. */
@Composable
fun SearchPage(words: String) {
    var text by rememberSaveable { mutableStateOf(words) }
    PageFrame(Page.Search(words), "Search") {
        Entry(text, { text = it }, { text = it }, Modifier.padding(start = look.space.s24, top = look.space.s16).widthIn(max = 420.dp).focusName("field", begins = true), "Channels, games, movies", Icon.SEARCH)
        Empty("Answers come here", "Press OK on the field and type, or speak.", Modifier.padding(start = look.space.s4))
    }
}
