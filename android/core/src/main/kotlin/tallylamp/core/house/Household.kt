package tallylamp.core.house

import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.onSubscription

/**
 * Reads the household's settings for a page that stays open: at first, and again when [changed] says that another device
 * saved them. The TV saves them whole, so an old copy would put every old value back.
 */
suspend fun followHousehold(changed: SharedFlow<String>, read: suspend () -> Unit) =
    changed.onSubscription { emit("all") }.filter { it == "house" || it == "all" }.collect { read() }
