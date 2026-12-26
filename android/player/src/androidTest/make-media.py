#!/usr/bin/env python3
"""Makes the media in assets/: twelve seconds of a test picture in pieces of one second, as a transport stream (N.ts) and in
fragments (N.m4s with i.mp4). Both carry captions inside the picture, of the old kind (CEA-608: "OLD KIND 1", "OLD KIND 2"...) and
of the newer one (CEA-708: "NEWER KIND 1"...), a new line every two seconds. ffmpeg cannot write captions, so they are put in here. film.mkv and
film.ts are the same twelve seconds as files, with subtitles as words and as pictures. film.narrow.ts is one even color in the old shape.

    python3 make-media.py     (needs ffmpeg with libx264; run it only to change the media)
"""
import pathlib
import struct
import subprocess
import tempfile

FPS, SECONDS = 25, 12
OUT = pathlib.Path(__file__).parent / "assets"


def odd(b):
    """608 bytes carry a parity bit."""
    return b | (0x80 if bin(b).count("1") % 2 == 0 else 0)


def line608(text):
    """A caption that is built out of sight and then shown: pairs of bytes, one for each picture."""
    text += " " * (len(text) % 2)
    pairs = [(0x14, 0x20)] * 2 + [(0x14, 0x2E)] * 2 + [(0x14, 0x70)] * 2
    pairs += [(ord(a), ord(b)) for a, b in zip(text[::2], text[1::2])]
    return pairs + [(0x14, 0x2F)] * 2


def packet708(number, text):
    """One packet for service 1: a window, its text, and the word to show it."""
    window = bytes([0x98, 0x38, 0x40, 0x80, 0x00, 0x1F, 0x11])  # window 0, visible, near the lower left
    body = bytes([0x88, 0x01]) + window + text.encode() + bytes([0x03])
    blocks = b""
    while body:
        blocks += bytes([1 << 5 | len(body[:31])]) + body[:31]
        body = body[31:]
    size = 1 + len(blocks)
    size += size % 2
    return bytes([(number & 3) << 6 | (size // 2 & 63)]) + blocks.ljust(size - 1, b"\0")


def sei(triples):
    cc = b"".join(bytes([0xF8 | 4 | kind, a, b]) for kind, a, b in triples)
    data = bytes([0xB5, 0x00, 0x31]) + b"GA94" + bytes([3, 0x40 | len(triples), 0xFF]) + cc + b"\xff"
    raw = bytes([4, len(data)]) + data + b"\x80"
    safe, zeros = bytearray(), 0
    for b in raw:  # three bytes that would look like the start of something get a fourth between them
        if zeros >= 2 and b <= 3:
            safe.append(3)
            zeros = 0
        safe.append(b)
        zeros = zeros + 1 if b == 0 else 0
    return b"\0\0\0\1\x06" + bytes(safe)


def captions(frame, state={"old": [], "new": []}):
    if frame % (2 * FPS) == 5:
        n = frame // (2 * FPS) + 1
        state["old"] = line608(f"OLD KIND {n}")
        p = packet708(n, f"NEWER KIND {n}")
        state["new"] = [(3 if i == 0 else 2, p[i], p[i + 1]) for i in range(0, len(p), 2)]
    a, b = state["old"].pop(0) if state["old"] else (0, 0)
    out = [(0, odd(a), odd(b))]
    while state["new"] and len(out) < 12:
        out.append(state["new"].pop(0))
    return out


def pgs(second, shown):
    """Subtitles as Blu-rays have them: here a white bar with a hole on black, 240x40 at the lower middle of 1920x1080."""
    def segment(kind, at, body):
        return b"PG" + struct.pack(">IIBH", round(at * 90000), 0, kind, len(body)) + body

    w, h, x, y = 960, 80, 480, 940

    def line(row):
        runs = [(1, w)] if row < 20 or row >= 60 else [(1, 240), (2, 480), (1, 240)]
        return b"".join(struct.pack(">BBBB", 0, 0xC0 | n >> 8, n & 255, color) for color, n in runs) + b"\0\0"

    data = b"".join(line(row) for row in range(h))
    size = len(data) + 4
    palette = b"\0\0" + bytes([1, 235, 128, 128, 255]) + bytes([2, 16, 128, 128, 255])
    window = bytes([1, 0]) + struct.pack(">HHHH", x, y, w, h)

    def screen(number, begins, objects):
        return struct.pack(">HHBHBBBB", 1920, 1080, 0x10, number, begins, 0, 0, len(objects)) + b"".join(objects)

    on = screen(2 * second, 0x80, [struct.pack(">HBBHH", 0, 0, 0, x, y)])
    off = screen(2 * second + 1, 0x00, [])
    thing = struct.pack(">HBB", 0, 0, 0xC0) + size.to_bytes(3, "big") + struct.pack(">HH", w, h) + data
    at, end = second, second + shown
    return (segment(0x16, at, on) + segment(0x17, at, window) + segment(0x14, at, palette) + segment(0x15, at, thing) + segment(0x80, at, b"")
            + segment(0x16, end, off) + segment(0x17, end, window) + segment(0x80, end, b""))


def run(*args):
    subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", *map(str, args)], check=True)


with tempfile.TemporaryDirectory() as tmp:
    tmp = pathlib.Path(tmp)
    run("-f", "lavfi", "-i", f"testsrc=size=320x180:rate={FPS}", "-t", SECONDS, "-c:v", "libx264", "-profile:v", "main", "-preset", "slow", "-crf", 38,
        "-pix_fmt", "yuv420p", "-bf", 0, "-g", FPS, "-keyint_min", FPS, "-sc_threshold", 0, "-x264-params", "aud=1:slices=1", tmp / "bare.h264")
    out, frame = bytearray(), 0
    for nal in (tmp / "bare.h264").read_bytes().replace(b"\0\0\0\1", b"\0\0\1").split(b"\0\0\1")[1:]:
        if nal[0] & 31 in (1, 5):
            out += sei(captions(frame))
            frame += 1
        out += b"\0\0\0\1" + nal
    assert frame == FPS * SECONDS, frame
    (tmp / "said.h264").write_bytes(out)
    OUT.mkdir(exist_ok=True)
    for old in OUT.iterdir():
        if not old.name.startswith("."):
            old.unlink()
    both = ["-r", FPS, "-f", "h264", "-i", tmp / "said.h264", "-f", "lavfi", "-i", f"sine=frequency=330:sample_rate=48000:duration={SECONDS}", "-map", "0:v", "-map", "1:a",
            "-c:v", "copy", "-c:a", "aac", "-b:a", "24k", "-ac", 1, "-f", "hls", "-hls_time", 1, "-hls_list_size", 0]
    run(*both, "-hls_segment_filename", OUT / "%d.ts", tmp / "ts.m3u8")
    run(*both, "-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "i.mp4", "-hls_segment_filename", OUT / "%d.m4s", OUT / "mp4.m3u8")
    (OUT / "mp4.m3u8").unlink()
    # A film as a file: two languages of sound, words in one and subtitles that are pictures in the other. And the same pictures as a broadcaster sends them.
    (tmp / "words.srt").write_text("".join(f"{n + 1}\n00:00:{n * 2:02},200 --> 00:00:{n * 2 + 1:02},900\nLine {n + 1}\n\n" for n in range(SECONDS // 2)))
    (tmp / "pictures.sup").write_bytes(b"".join(pgs(second, 1.8) for second in range(0, SECONDS, 2)))
    film = ["-r", FPS, "-f", "h264", "-i", tmp / "said.h264", "-f", "lavfi", "-i", f"sine=frequency=330:sample_rate=48000:duration={SECONDS}",
            "-f", "lavfi", "-i", f"sine=frequency=550:sample_rate=48000:duration={SECONDS}", "-i", tmp / "words.srt", "-i", tmp / "pictures.sup"]
    run(*film, "-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-map", "4:s", "-c:v", "copy", "-c:a", "aac", "-b:a", "24k", "-ac", 1, "-c:s:0", "srt", "-c:s:1", "copy",
        "-metadata:s:a:0", "language=eng", "-metadata:s:a:1", "language=ger", "-metadata:s:s:0", "language=eng", "-metadata:s:s:1", "language=ger", OUT / "film.mkv")
    run(*film, "-map", "0:v", "-map", "1:a", "-map", "4:s", "-c:v", "copy", "-c:a", "aac", "-b:a", "24k", "-ac", 1, "-c:s", "dvbsub", "-metadata:s:s:0", "language=ger", OUT / "film.ts")
    # Sound as many European channels have it, which most boxes cannot unpack.
    run("-t", 4, "-r", FPS, "-f", "h264", "-i", tmp / "said.h264", "-f", "lavfi", "-t", 4, "-i", "sine=frequency=330:sample_rate=48000", "-map", "0:v", "-map", "1:a", "-c:v", "copy",
        "-c:a", "mp2", "-b:a", "64k", "-ac", 1, OUT / "film.mp2.ts")
    # An old channel: 4:3, and its dots are not square. In one color, so that it is known wherever it is seen.
    run("-f", "lavfi", "-i", f"color=0x3060D0:size=240x192:rate={FPS}", "-f", "lavfi", "-i", "sine=frequency=330:sample_rate=48000", "-t", 6, "-vf", "setsar=16/15",
        "-c:v", "libx264", "-profile:v", "main", "-pix_fmt", "yuv420p", "-bf", 0, "-g", FPS, "-x264-params", "aud=1:slices=1", "-c:a", "aac", "-b:a", "24k", "-ac", 1, OUT / "film.narrow.ts")
print(sum(f.stat().st_size for f in OUT.iterdir()) // 1024, "KB in", len(list(OUT.iterdir())), "files")
