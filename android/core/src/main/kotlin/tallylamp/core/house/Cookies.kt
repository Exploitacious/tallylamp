package tallylamp.core.house

import java.io.IOException
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl

/**
 * Where the sign-in of this screen is kept between two starts of the app: one short text, empty when nobody is signed in. It is
 * as good as the household's password on this screen, so it belongs in the app's private storage and in no backup or log.
 *
 * Both are called from network threads. [read] is called once.
 */
interface CookieStore {
    fun read(): String?
    fun write(text: String)
}

/** For tests, and for a visit that should leave nothing behind. */
class CookiesInMemory(@Volatile var text: String = "") : CookieStore {
    override fun read(): String = text
    override fun write(text: String) {
        this.text = text
    }
}

/** The cookies of one house. They go only to the address they came from, as in a browser. */
internal class HouseCookies(private val address: HttpUrl, private val store: CookieStore) : CookieJar {
    private var all: List<Cookie>? = null

    /** Why the sign-in could not be written down, such as a full disk: it holds until the app ends, and then this screen has to be let in again. Null when it could. */
    @Volatile var unkept: IOException? = null
        private set

    private fun keep(text: String) {
        unkept = try {
            store.write(text)
            null
        } catch (e: IOException) {
            e // whoever asked something of the house gets the answer all the same: this is about the next start
        }
    }

    /** The first line of what is kept: a cookie does not say itself which address it is for. */
    private val whose = "${address.scheme}://${address.host}:${address.port}"

    override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
        if (cookies.isEmpty()) return
        synchronized(this) {
            val now = System.currentTimeMillis()
            val names = cookies.map { it.name to it.path }
            val had = known()
            val next = had.filter { (it.name to it.path) !in names } + cookies.filter { it.expiresAt > now }
            if (next == had) return
            all = next
            keep(if (next.isEmpty()) "" else (listOf(whose) + next).joinToString("\n"))
        }
    }

    override fun loadForRequest(url: HttpUrl): List<Cookie> = synchronized(this) {
        val now = System.currentTimeMillis()
        known().filter { it.expiresAt > now && it.matches(url) }
    }

    fun clear() = synchronized(this) {
        all = emptyList()
        keep("")
    }

    private fun known(): List<Cookie> = all ?: store.read().orEmpty().lines()
        .let { if (it.first() == whose) it.drop(1) else emptyList() }
        .mapNotNull { Cookie.parse(address, it) }
        .also { all = it }
}
