package tallylamp.tv.kit

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import tallylamp.core.house.Answer

/** What a sheet reads from the server before it can be used: null while it is on its way. Calling the second asks again, which is what "Try again" does when it could not be had. */
@Composable
fun <T> rememberRead(vararg keys: Any?, read: suspend () -> Answer<T>): Pair<Answer<T>?, () -> Unit> {
    var again by remember { mutableIntStateOf(0) }
    val answer by produceState<Answer<T>?>(null, *keys, again) {
        value = null
        value = read()
    }
    return answer to { again++ }
}
