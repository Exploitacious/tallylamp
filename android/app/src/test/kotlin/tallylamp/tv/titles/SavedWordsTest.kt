package tallylamp.tv.titles

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

/** One state, one sentence: what the TV says of a saved movie is what the web app says. */
class SavedWordsTest {
    private val web = generateSequence(File("").absoluteFile) { it.parentFile }.map { File(it, "web/src/routes/titles/HouseLine.svelte") }.first { it.exists() }.readText()

    @Test
    fun `a saved movie is told of in the web app's words`() {
        for (said in listOf(SAVED_PLAYS, OTHER_SAVED)) assertTrue(said, "'$said.'" in web)
    }
}
