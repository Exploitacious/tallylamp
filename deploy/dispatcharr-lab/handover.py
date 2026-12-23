#!/usr/bin/env python3
"""How long Dispatcharr keeps the provider's connection after a client has hung up.

    lab.py check --keep --slow     first: a lab to measure on
    handover.py [--times 5] [--only film-film] [--cap 1000000]

Dispatcharr learns that a client is gone when it next writes to it. Until then the
connection counts, and whoever asks for something else is refused. This opens one
stream, reads it for a while, hangs up, asks for the next one at once and goes on asking
until it is let in. What counts is the panel's own log: how long after we hung up the
last stream ended at the provider, and when the next one was asked for there.
It tries the ways there are of hanging up:

    close    close the socket, whatever is still in it
    reset    the same, but the other side gets a reset instead of a goodbye
    told     close it, then tell Dispatcharr's admin API that this client is to be stopped

docs/DISPATCHARR.md has the numbers and says what Tallylamp does about it.
"""

import argparse
import http.client
import json
import socket
import statistics
import struct
import sys
import time
import urllib.parse
import urllib.request
from datetime import datetime
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from lab import STATE  # noqa: E402
from tv import Lab  # noqa: E402

AGENT = "Tallylamp"
STEP = 0.05  # between two requests while we are refused


def request(url):
    """One GET that follows redirects. Returns the connection and its answer."""
    for _ in range(4):
        at = urllib.parse.urlsplit(url)
        conn = http.client.HTTPConnection(at.hostname, at.port, timeout=30)
        conn.request("GET", at.path + (f"?{at.query}" if at.query else ""), headers={"User-Agent": AGENT, "Range": "bytes=0-"})
        # The answer takes the socket over; it is needed to hang up in our own way.
        sock = conn.sock
        res = conn.getresponse()
        if res.status not in (301, 302):
            return sock, res
        url = urllib.parse.urljoin(url, res.getheader("Location"))
        res.close()
        conn.close()
    raise OSError("too many redirects")


def hang_up(sock, res, reset):
    if reset:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("ii", 1, 0))
    res.close()
    sock.close()


def handover(lab, who, mine, theirs, how, watch):
    sock, res = request(lab.url(who, mine))
    if res.status not in (200, 206):
        hang_up(sock, res, False)
        return {"broken": f"the first stream was refused: {res.status}"}
    end = time.monotonic() + watch
    while time.monotonic() < end:
        if not res.read1(1 << 16):
            return {"broken": "the first stream ended by itself"}
    listed = ours(lab)
    hang_up(sock, res, how == "reset")
    began, wall = time.monotonic(), time.time()
    if how == "told":
        for path, body in listed:
            lab.api.call("POST", path, body)
    refused, codes = 0, set()
    while time.monotonic() - began < 15:
        asked = time.monotonic()
        sock, res = request(lab.url(who, theirs))
        if res.status in (200, 206):
            first = res.read1(1 << 16)
            out = {"let_in": asked - began, "first": time.monotonic() - began if first else None, "refused": refused,
                   **provider(lab, wall)}
            hang_up(sock, res, False)
            if codes:
                out["with"] = sorted(codes)
            return out
        refused += 1
        codes.add(res.status)
        hang_up(sock, res, False)
        time.sleep(STEP)
    return {"let_in": None, "first": None, "refused": refused, "with": sorted(codes)}


def provider(lab, since):
    """When the provider saw the last stream end, and the next one asked for."""
    with urllib.request.urlopen(lab.panel + "/_panel/state", timeout=5) as r:
        log = json.load(r)["log"]
    out = {}
    for e in log:
        at = datetime.fromisoformat(e["at"]).timestamp() - since
        if at > 0 and e["event"] in ("close", "open", "handover"):
            out.setdefault("closed" if e["event"] == "close" else "opened", at)
    return out


def ours(lab):
    """What to post to have our own streams stopped."""
    s = lab.api.call("GET", "/proxy/stats/")
    out = []
    for c in s["live"]["channels"]:
        out += [(f"/proxy/ts/stop_client/{c['channel_id']}", {"client_id": x["client_id"]})
                for x in c.get("clients", []) if x["user_agent"] == AGENT]
    for v in s["vod"]["vod_connections"]:
        out += [("/proxy/vod/stop_client/", {"client_id": x["client_id"]})
                for x in v["connections"] if x["user_agent"] == AGENT]
    for c in s["catchup"]["timeshift_sessions"]:
        out += [("/proxy/catchup/stop_client/", {"session_id": c["session_id"]})
                for x in c["connections"] if x["user_agent"] == AGENT]
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--times", type=int, default=5)
    parser.add_argument("--only", default="", help="cases to run, comma separated, such as film-film")
    parser.add_argument("--how", default="close,reset,told")
    parser.add_argument("--who", default="own,tv")
    parser.add_argument("--cap", type=int, default=0, help="bytes per second the provider sends at most")
    parser.add_argument("--watch", type=float, default=4)
    parser.add_argument("--json", default="", help="write the raw results here")
    args = parser.parse_args()
    lab = Lab(json.loads(STATE.read_text()))
    urllib.request.urlopen(urllib.request.Request(f"{lab.panel}/_panel/config?cap={args.cap}", method="POST"), timeout=5).close()
    what = {"live": (("live", 0), ("live", 1)), "film": (("film", 0), ("film", 1)), "past": (("past", 0), ("past", 0))}
    raw = {}
    for a in what:
        for b in what:
            name = f"{a}-{b}"
            if args.only and name not in args.only.split(","):
                continue
            for how in args.how.split(","):
                for who in args.who.split(","):
                    key = f"{name} {how} {who}"
                    raw[key] = []
                    for _ in range(args.times):
                        lab.quiet()
                        raw[key].append(handover(lab, getattr(lab, who), what[a][0], what[b][1], how, args.watch))
                    waits = [r["opened"] for r in raw[key] if r.get("opened") is not None]
                    freed = [r["closed"] for r in raw[key] if r.get("closed") is not None]
                    lost = len(raw[key]) - len(waits)
                    times = f"{statistics.median(waits):5.2f} s (worst {max(waits):.2f})" if waits else "never"
                    times += f", the last one ended after {statistics.median(freed):.2f} s" if freed else ""
                    turned = max((r.get("refused", 0) for r in raw[key]), default=0)
                    codes = sorted({c for r in raw[key] for c in r.get("with", [])})
                    why = {r["broken"] for r in raw[key] if "broken" in r}
                    print(f"{key:22} at the provider after {times}, refused up to {turned} times {codes or ''}"
                          + (f", {lost} without" if lost else "") + (f" {why}" if why else ""), flush=True)
    if args.json:
        Path(args.json).write_text(json.dumps(raw, indent=1))


if __name__ == "__main__":
    main()
