package tallylamp.tv.licenses

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.focusName

/** Something this app is made with. [file]: its license, whole, in assets/licenses. */
internal data class Used(val name: String, val by: String, val license: String, val file: String)

/** From assets/licenses/used.tsv. The build reads it too, and stops at a package that no line of it stands for (app/build.gradle.kts, checkLicenses). */
internal fun usedOf(text: String): List<Used> = text.lines().filter { it.isNotBlank() && !it.startsWith("#") }.map { l -> l.split('\t').let { Used(it[0], it[1], it[2], it[3]) } }

/** The notices are written for a page that draws a frame around a text; here all of it is text. */
private fun Context.license(file: String) = assets.open("licenses/$file").bufferedReader().use { it.readText() }.replace(Regex("(?m)^```.*\\n"), "")

/** What Tallylamp is made with. Each opens in full. */
@Composable
internal fun LicensesSheet() {
    val tv = LocalTv.current
    val context = LocalContext.current
    val all = remember { usedOf(context.license("used.tsv")) }
    fun open(title: String, head: String, file: String) = tv.sheets.show("license") {
        val text by produceState<String?>(null, file) { value = withContext(Dispatchers.IO) { listOf(head, context.license(file)).filter { it.isNotEmpty() }.joinToString("\n\n") } }
        Reader(title, text)
    }
    SideSheet("Licenses", "Press OK to read a license.") {
        ListRow("Tallylamp", { open("Tallylamp", "", "LICENSE.txt") }, Modifier.focusName("license/own", begins = true), "MIT License")
        MenuPart("This app is made with")
        all.forEachIndexed { i, u -> ListRow(u.name, { open(u.name, "Copyright ${u.by}", u.file) }, Modifier.focusName("license/$i"), u.license, subLines = 2) }
        MenuPart("Your server")
        ListRow("Third-party notices", { open("Server third-party notices", "", "THIRD_PARTY_NOTICES.md") }, Modifier.focusName("license/house"), "The server, the web app, and speech and text recognition", subLines = 2)
    }
}
