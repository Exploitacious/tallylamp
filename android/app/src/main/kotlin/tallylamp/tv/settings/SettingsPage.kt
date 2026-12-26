package tallylamp.tv.settings

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Setting
import tallylamp.tv.BuildConfig
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.PageFrame
import tallylamp.tv.frame.UpdateSheet
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/**
 * Settings: groups at the left, choices at the right, the running picture at the top. All that can be chosen is in tallylamp.core.settings.All, with its words and its choices, and in Person what goes
 * with whoever is watching; the page comes in this package. Until then here is what somebody needs to find out about a remote or a version.
 */
@Composable
fun SettingsPage(group: String) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val s by tv.settings.state.collectAsState()
    val boot by hub.boot.collectAsState()

    @Composable
    fun Switch(it: Setting<Boolean>, begins: Boolean = false) = SwitchRow(it.label, s[it], { on -> tv.settings.choose(it, on) }, Modifier.focusName(it.id, begins), it.about)
    PageFrame(Page.Settings(group), "Settings") {
        Column(Modifier.padding(start = look.space.s12, top = look.space.s16).widthIn(max = 480.dp)) {
            Switch(All.About.keys, begins = true)
            Switch(All.Look.still)
            ListRow("Version", { tv.sheets.show("update") { UpdateSheet() } }, Modifier.focusName("version"), "This TV is ${boot?.screen?.name ?: "not let in yet"}", end = BuildConfig.VERSION_NAME)
        }
    }
}
