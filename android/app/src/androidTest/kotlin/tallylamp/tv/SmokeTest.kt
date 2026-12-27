package tallylamp.tv

import android.content.Intent
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import androidx.test.platform.app.InstrumentationRegistry
import java.net.HttpURLConnection
import java.net.URL
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * The app as it is given out, with everything that R8 takes away or renames gone: it uses nothing of the app but its screen, so it runs against that build too
 * (`-Ptests=probe`, `app/evening.sh -b probe`). It is let in, somebody is chosen, and what the house answers is understood.
 */
class SmokeTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val app = InstrumentationRegistry.getInstrumentation().targetContext
    private val house = checkNotNull(InstrumentationRegistry.getArguments().getString("house")) { "run it with app/evening.sh" }
    private var cookie = ""

    private fun phone(path: String, body: String): Int = (URL(house + path).openConnection() as HttpURLConnection).run {
        requestMethod = "POST"
        doOutput = true
        setRequestProperty("Content-Type", "application/json")
        setRequestProperty("Origin", house)
        if (cookie.isNotEmpty()) setRequestProperty("Cookie", cookie)
        outputStream.use { it.write(body.toByteArray()) }
        headerFields["Set-Cookie"]?.firstOrNull()?.let { cookie = it.substringBefore(';') }
        said = (if (responseCode < 400) inputStream else errorStream)?.use { String(it.readBytes()) }.orEmpty()
        responseCode
    }
    private var said = ""

    @Test
    fun itIsLetInAndShowsTheHouse() {
        app.startActivity(Intent().setClassName(app, "tallylamp.tv.MainActivity").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.sees("Pair this TV", 40_000)
        val code = checkNotNull(Hands.find(Regex("\\b[A-Z0-9]{3} [A-Z0-9]{3}\\b"))) { "no code in ${Hands.words}" }
        assertEquals(said, 200, phone("/api/signin", """{"password":"evening-lamp","screen":"Phone","kind":"phone"}"""))
        val sam = checkNotNull(Regex(""""id":"([^"]+)","name":"Sam"""").find(said)) { said }.groupValues[1]
        assertEquals(said, 200, phone("/api/profile", """{"id":"$sam"}"""))
        assertEquals(said, 204, phone("/api/pair/approve", """{"code":"${code.replace(" ", "")}"}"""))
        Hands.sees("Who's watching?")
        Hands.focusOn("Sam")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("View details") // Home, and what leads there
        Hands.hold(KEYCODE_BACK)
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.shot("30-smoke")
    }
}
