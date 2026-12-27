package tallylamp.tv.kit

import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.runtime.Composable

/**
 * The names of the rows of a list, every one of them once: a second "cast" is "cast#2". Compose ends the whole app when two rows have one name, and a house, a guide or a provider may well send
 * something twice.
 */
fun <T> once(list: List<T>, name: (T) -> String): List<String> {
    val had = HashMap<String, Int>(list.size * 2)
    return list.map { x ->
        val it = name(x)
        val n = (had[it] ?: 0) + 1
        had[it] = n
        if (n == 1) it else "$it#$n"
    }
}

/** Rows that are known by a [name]. Every list goes through here, and none names its rows by itself (OnceTest). */
fun <T> LazyListScope.each(list: List<T>, name: (T) -> String, row: @Composable LazyItemScope.(i: Int, it: T) -> Unit) {
    val names = once(list, name)
    items(list.size, { names[it] }) { row(it, list[it]) }
}
