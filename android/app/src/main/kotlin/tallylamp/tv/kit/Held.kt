package tallylamp.tv.kit

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember

private class Holding<T>(var value: T)

/**
 * What a button speaks of, as it was when the ring came to it ([on]): a page stands for long and another device books and cancels meanwhile, and words that turn under the ring are pressed for the
 * wrong thing. It is read anew while the ring is elsewhere, and when [keys] change, such as with what was done on this screen.
 */
@Composable
fun <T> heldWhile(on: Boolean, vararg keys: Any?, read: () -> T): T {
    val now = read()
    val kept = remember(*keys) { Holding(now) }
    if (!on) kept.value = now
    return kept.value
}
