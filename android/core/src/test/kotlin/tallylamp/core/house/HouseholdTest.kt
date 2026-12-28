package tallylamp.core.house

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class HouseholdTest {
    @Test
    fun `an open page reads the settings again when another device saves them`() = runTest {
        val changed = MutableSharedFlow<String>(extraBufferCapacity = 4)
        var reads = 0
        val page = launch { followHousehold(changed) { reads++ } }
        runCurrent()
        assertEquals("once when it opens", 1, reads)
        changed.emit("favorites")
        runCurrent()
        assertEquals("nothing of the settings changed", 1, reads)
        changed.emit("house")
        runCurrent()
        assertEquals("saved elsewhere", 2, reads)
        changed.emit("all")
        runCurrent()
        assertEquals("events were missed", 3, reads)
        page.cancel()
    }
}
