package tallylamp.core.browse

import org.junit.Test
import org.junit.Assert.assertEquals

class VersionsTest {
    @Test
    fun `what the server says twice is said once`() {
        assertEquals("17 MB, 3 minutes. Already saved on the server", versionNotes("17 MB, 3 minutes", "Saved on server", "Already saved on the server."))
        assertEquals("The video plays without conversion", versionNotes("Plays without conversion", "The video plays without conversion."))
        assertEquals("Plays without conversion", versionNotes("Plays without conversion", "Plays without conversion."))
        // Saved alone, and nothing that says it again.
        assertEquals("Saved on server", versionNotes("", "Saved on server"))
    }

    @Test
    fun `the picture stands in the name and not again under it`() {
        assertEquals("stereo, no subtitles", unnamed("SD, stereo, no subtitles", "SD, English, recorded in a movie theater"))
        assertEquals("", unnamed("SD", "SD"))
        // Another picture than the name begins with is news, and so is one that only starts with the same letters.
        assertEquals("4K Dolby Vision, 5.1", unnamed("4K Dolby Vision, 5.1", "4K, English"))
        assertEquals("Stereo", unnamed("Stereo", ""))
    }

    @Test
    fun `every sentence begins with a capital`() {
        assertEquals("About 14 MB, 3 minutes. Plays without conversion", versionNotes("about 14 MB, 3 minutes", "Plays without conversion."))
    }
}
