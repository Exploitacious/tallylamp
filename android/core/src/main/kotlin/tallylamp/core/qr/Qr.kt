package tallylamp.core.qr

/**
 * QR codes for an address, and nothing more: byte mode, error correction M, versions 1 to 10 (213 bytes). The same as web/src/lib/qr.ts, which says why it is written here and
 * not a library: the one page that needs it is smaller than one. ISO/IEC 18004.
 */
object Qr {
    /** The dark squares by row, without the quiet edge of four that a camera needs around it. Null when [text] is too long. */
    fun of(text: String): Array<BooleanArray>? {
        val raw = text.encodeToByteArray()
        val version = PLAN.withIndex().indexOfFirst { (i, p) -> raw.size <= p.room - if (i < 9) 2 else 3 } + 1
        return if (version == 0) null else Drawing(version, codewords(raw, version)).best()
    }

    /** At level M: error bytes in each block, blocks in the first group, data bytes in each, and blocks in the second group, which have one byte more. */
    private class Plan(val check: Int, val first: Int, val data: Int, val second: Int) {
        val room get() = first * data + second * (data + 1)
    }

    private val PLAN = listOf(
        Plan(10, 1, 16, 0), Plan(16, 1, 28, 0), Plan(26, 1, 44, 0), Plan(18, 2, 32, 0), Plan(24, 2, 43, 0),
        Plan(16, 4, 27, 0), Plan(18, 4, 31, 0), Plan(22, 2, 38, 2), Plan(22, 3, 36, 2), Plan(26, 4, 43, 1),
    )
    private val ALIGN = listOf(intArrayOf(), intArrayOf(18), intArrayOf(22), intArrayOf(26), intArrayOf(30), intArrayOf(34), intArrayOf(22, 38), intArrayOf(24, 42), intArrayOf(26, 46), intArrayOf(28, 50))

    private val EXP = IntArray(512)
    private val LOG = IntArray(256)

    init {
        var x = 1
        for (i in 0 until 255) {
            EXP[i] = x
            EXP[i + 255] = x
            LOG[x] = i
            x = x shl 1 xor if (x and 128 != 0) 0x11D else 0
        }
    }

    private fun times(a: Int, b: Int) = if (a == 0 || b == 0) 0 else EXP[LOG[a] + LOG[b]]

    /** The remainder of the data divided by the generator of degree [n]: what lets a damaged code be read. */
    private fun correction(data: IntArray, n: Int): IntArray {
        var gen = intArrayOf(1)
        for (i in 0 until n) {
            val next = IntArray(gen.size + 1)
            gen.forEachIndexed { k, g ->
                next[k] = next[k] xor g
                next[k + 1] = next[k + 1] xor times(g, EXP[i])
            }
            gen = next
        }
        val rest = IntArray(n)
        for (byte in data) {
            val lead = byte xor rest[0]
            rest.copyInto(rest, 0, 1, n)
            rest[n - 1] = 0
            for (i in 0 until n) rest[i] = rest[i] xor times(gen[i + 1], lead)
        }
        return rest
    }

    /** Data and correction in the order in which they are drawn. */
    private fun codewords(raw: ByteArray, version: Int): IntArray {
        val p = PLAN[version - 1]
        val bits = ArrayList<Int>(p.room * 8)
        fun put(value: Int, n: Int) {
            for (i in n - 1 downTo 0) bits += value shr i and 1
        }
        put(0b0100, 4)
        put(raw.size, if (version < 10) 8 else 16)
        raw.forEach { put(it.toInt() and 0xFF, 8) }
        put(0, minOf(4, p.room * 8 - bits.size))
        while (bits.size % 8 != 0) bits += 0
        val data = IntArray(p.room)
        bits.forEachIndexed { i, b -> data[i / 8] = data[i / 8] or (b shl 7 - i % 8) }
        for ((n, i) in (bits.size / 8 until p.room).withIndex()) data[i] = if (n % 2 == 0) 0xEC else 0x11

        var at = 0
        val blocks = List(p.first + p.second) { i ->
            val n = if (i < p.first) p.data else p.data + 1
            data.copyOfRange(at, at + n).also { at += n }
        }
        val checks = blocks.map { correction(it, p.check) }
        return buildList {
            for (i in 0..p.data) for (b in blocks) if (i < b.size) add(b[i])
            for (i in 0 until p.check) for (c in checks) add(c[i])
        }.toIntArray()
    }

    private val MASKS: List<(Int, Int) -> Boolean> = listOf(
        { x, y -> (x + y) % 2 == 0 },
        { _, y -> y % 2 == 0 },
        { x, _ -> x % 3 == 0 },
        { x, y -> (x + y) % 3 == 0 },
        { x, y -> (y / 2 + x / 3) % 2 == 0 },
        { x, y -> x * y % 2 + x * y % 3 == 0 },
        { x, y -> (x * y % 2 + x * y % 3) % 2 == 0 },
        { x, y -> ((x + y) % 2 + x * y % 3) % 2 == 0 },
    )

    private fun high(v: Int) = 32 - v.countLeadingZeroBits()

    private fun bch(value: Int, poly: Int, n: Int): Int {
        var v = value shl n
        while (high(v) >= high(poly)) v = v xor (poly shl high(v) - high(poly))
        return value shl n or v
    }

    private class Drawing(private val version: Int, private val bytes: IntArray) {
        private val n = version * 4 + 17
        private val grid = Array(n) { BooleanArray(n) }
        private val fixed = Array(n) { BooleanArray(n) }

        private fun set(x: Int, y: Int, on: Boolean) {
            if (x !in 0 until n || y !in 0 until n) return
            grid[y][x] = on
            fixed[y][x] = true
        }

        private fun square(cx: Int, cy: Int, r: Int, on: (Int) -> Boolean) {
            for (dy in -r..r) for (dx in -r..r) set(cx + dx, cy + dy, on(maxOf(kotlin.math.abs(dx), kotlin.math.abs(dy))))
        }

        private fun format(mask: Int) {
            val bits = bch(mask, 0b10100110111, 10) xor 0b101010000010010 // level M is 00
            for (i in 0 until 15) {
                val on = bits shr i and 1 == 1
                set(8, if (i < 6) i else if (i < 8) i + 1 else n - 15 + i, on)
                set(if (i < 8) n - 1 - i else if (i == 8) 7 else 14 - i, 8, on)
            }
            set(8, n - 8, true)
        }

        fun best(): Array<BooleanArray> {
            for (i in 0 until n) {
                set(6, i, i % 2 == 0)
                set(i, 6, i % 2 == 0)
            }
            for ((x, y) in listOf(3 to 3, n - 4 to 3, 3 to n - 4)) square(x, y, 4) { it != 2 && it != 4 }
            val at = if (version > 1) intArrayOf(6) + ALIGN[version - 1] else intArrayOf()
            for ((i, x) in at.withIndex()) for ((k, y) in at.withIndex()) {
                val corner = i == 0 && k == 0 || i == 0 && k == at.lastIndex || i == at.lastIndex && k == 0
                if (!corner) square(x, y, 2) { it != 1 }
            }
            format(0) // keeps the squares free
            if (version >= 7) {
                val bits = bch(version, 0b1111100100101, 12)
                for (i in 0 until 18) {
                    val on = bits shr i and 1 == 1
                    set(n - 11 + i % 3, i / 3, on)
                    set(i / 3, n - 11 + i % 3, on)
                }
            }
            fill()
            val mask = MASKS.indices.minBy { m ->
                flip(m)
                format(m)
                penalty().also { flip(m) }
            }
            flip(mask)
            format(mask)
            return grid
        }

        /** Two columns at a time from the right, up and down again, around everything that is fixed. */
        private fun fill() {
            var i = 0
            var right = n - 1
            while (right > 0) {
                if (right == 6) right = 5
                val up = right + 1 and 2 == 0
                for (k in 0 until n) for (x in intArrayOf(right, right - 1)) {
                    val y = if (up) n - 1 - k else k
                    if (fixed[y][x]) continue
                    grid[y][x] = i < bytes.size * 8 && bytes[i / 8] shr 7 - i % 8 and 1 == 1
                    i++
                }
                right -= 2
            }
        }

        private fun flip(mask: Int) {
            for (y in 0 until n) for (x in 0 until n) if (!fixed[y][x] && MASKS[mask](x, y)) grid[y][x] = !grid[y][x]
        }

        /** How hard it is to read: long runs, blocks, shapes like one of the three corners, and too much of one color. */
        private fun penalty(): Int {
            var bad = 0
            var dark = 0
            fun line(at: (Int) -> Boolean) {
                var run = 0
                for (i in 0 until n) {
                    run = if (i > 0 && at(i) == at(i - 1)) run + 1 else 1
                    if (run == 5) bad += 3 else if (run > 5) bad++
                    if (i + CORNER.size <= n && (CORNER.indices.all { CORNER[it] == at(i + it) } || CORNER.indices.all { CORNER[it] == at(i + CORNER.lastIndex - it) })) bad += 40
                }
            }
            for (k in 0 until n) {
                line { grid[k][it] }
                line { grid[it][k] }
                for (i in 0 until n) {
                    if (grid[k][i]) dark++
                    if (k > 0 && i > 0 && grid[k][i] == grid[k - 1][i] && grid[k][i] == grid[k][i - 1] && grid[k][i] == grid[k - 1][i - 1]) bad += 3
                }
            }
            return bad + kotlin.math.abs(dark * 100.0 / (n * n) - 50).div(5).toInt() * 10
        }

        private companion object {
            val CORNER = booleanArrayOf(true, false, true, true, true, false, true, false, false, false, false)
        }
    }
}
