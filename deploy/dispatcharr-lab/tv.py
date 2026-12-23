#!/usr/bin/env python3
"""Who gets the line when a TV app and Tallylamp want it, on a real Dispatcharr.

    lab.py check --keep --slow     first: a lab to measure on
    tv.py [--times 3] [--only live-live]

It plays both sides itself: a TV app that behaves like TiviMate (when it is cut or
refused it tries again after 1 to 3 seconds, for as long as somebody would wait) and
one stream of ours, opened either as the TV app's own Dispatcharr user or as a user
of our own. For each case it prints how long the TV waited for its first bytes, how
many requests that took, and what became of our stream.

docs/DISPATCHARR.md says which settings follow from this and why.
"""

import argparse
import contextlib
import http.client
import json
import random
import statistics
import sys
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from lab import API, STATE, user_limits  # noqa: E402

PATIENCE = 30  # seconds somebody sits in front of a black TV before this counts as hanging


class Stream:
    """One client reading one address, reconnecting like a TV app when told to."""

    def __init__(self, url, agent, retry=None):
        self.url, self.agent, self.retry = url, agent, retry
        self.began = time.monotonic()
        self.first = None      # seconds from the start to the first bytes
        self.tries = 0
        self.cuts = []         # (seconds from the start, why)
        self.bytes = 0
        self.last = None       # when the last byte came
        self.longest = 0.0     # the longest silence after the first byte
        self.stop = threading.Event()
        self.res = None
        self.thread = threading.Thread(target=self.run, daemon=True)
        self.thread.start()

    def since(self):
        return time.monotonic() - self.began

    def run(self):
        while not self.stop.is_set():
            self.tries += 1
            why = "ended"
            try:
                req = urllib.request.Request(self.url, headers={"User-Agent": self.agent})
                with urllib.request.urlopen(req, timeout=20) as res:
                    self.res = res
                    while not self.stop.is_set():
                        chunk = res.read1(65536)
                        if not chunk:
                            break
                        now = time.monotonic()
                        if self.first is None:
                            self.first = now - self.began
                        elif self.last:
                            self.longest = max(self.longest, now - self.last)
                        self.last = now
                        self.bytes += len(chunk)
            except urllib.error.HTTPError as e:
                why = str(e.code)
            except (OSError, ValueError, http.client.HTTPException) as e:
                why = type(e).__name__
            if self.stop.is_set():
                return
            self.cuts.append((round(self.since(), 1), why))
            if not self.retry:
                return
            self.stop.wait(random.uniform(*self.retry))

    def close(self):
        self.stop.set()
        res = self.res
        if res is not None:
            try:
                # A blocked read does not notice stop: the socket has to go.
                res.fp.raw._sock.shutdown(2)
            except (AttributeError, OSError):
                pass
        self.thread.join(timeout=25)

    def alive(self):
        return self.thread.is_alive() and self.last is not None and time.monotonic() - self.last < 6


def wait(cond, seconds):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if cond():
            return True
        time.sleep(0.05)
    return bool(cond())


class Lab:
    def __init__(self, kept):
        self.kept = kept
        self.api = API(kept["url"])
        self.api.key = kept["adminKey"]
        self.panel = kept["panelUrl"]
        self.tv = (kept["tvUsername"], kept["tvPassword"])
        self.own = (kept["username"], kept["password"])
        self.setup()

    def setup(self):
        listed = self.api.call("GET", self.xc(self.own) + "&action=get_live_streams")
        plain = [c for c in listed if c["name"].startswith("US - ")]
        self.live = [c["stream_id"] for c in plain[:6]]
        self.archive = [c["stream_id"] for c in listed if int(c.get("tv_archive") or 0)][:3]
        films = self.api.call("GET", self.xc(self.own) + "&action=get_vod_streams")
        self.films = [(f["stream_id"], f["container_extension"]) for f in films[:4]]
        # The panel makes a film file the first time somebody asks for it, which
        # takes longer than anybody waits. Not part of what is measured.
        for f in self.films[:2]:
            with contextlib.suppress(OSError):
                urllib.request.urlopen(self.url(self.own, ("film", self.films.index(f))), timeout=5).close()
        with contextlib.suppress(TimeoutError):
            self.quiet()

    def xc(self, who):
        return f"/player_api.php?username={who[0]}&password={who[1]}"

    def url(self, who, what):
        kind, n = what
        base, creds = self.api.base, f"{who[0]}/{who[1]}"
        if kind == "live":
            return f"{base}/live/{creds}/{self.live[n]}.ts"
        if kind == "film":
            return f"{base}/movie/{creds}/{self.films[n][0]}.{self.films[n][1]}"
        at = time.strftime("%Y-%m-%d:%H-%M", time.gmtime(time.time() - 7200))
        return f"{base}/timeshift/{creds}/30/{at}/{self.archive[n]}.ts"

    def ours(self, who, what):
        return Stream(self.url(who, what), "Tallylamp")

    def app(self, what):
        return Stream(self.url(self.tv, what), "TiviMate/5.1.6", retry=(1, 3))

    def stats(self):
        s = self.api.call("GET", "/proxy/stats/")
        live = [(c, x) for c in s["live"]["channels"] for x in c.get("clients", [])]
        return live

    def stop_tv(self):
        for channel, client in self.stats():
            if client["user_agent"].startswith("TiviMate"):
                self.api.call("POST", f"/proxy/ts/stop_client/{channel['channel_id']}", {"client_id": client["client_id"]})

    def quiet(self):
        """Wait until the last case has left the provider."""
        def free():
            with urllib.request.urlopen(self.panel + "/_panel/state", timeout=5) as r:
                return not json.load(r)["active"]
        if not wait(free, 40):
            raise TimeoutError("the line never came free")
        time.sleep(1)

    def violations(self):
        with urllib.request.urlopen(self.panel + "/_panel/state", timeout=5) as r:
            return json.load(r)["violations"]


# ---- the cases ----

def taken(lab, who, mine, theirs, seen=False):
    """We have the line and the TV wants something: how long does it wait?"""
    us = lab.ours(who, mine)
    if not wait(lambda: us.first is not None, 20):
        us.close()
        return {"broken": "our own stream never started"}
    time.sleep(3)
    tv = lab.app(theirs)
    listed = None
    if seen:
        while tv.first is None and tv.since() < PATIENCE:
            if listed is None and any(c["user_agent"].startswith("TiviMate") for _, c in lab.stats()):
                listed = tv.since()
            time.sleep(0.1)
    got = wait(lambda: tv.first is not None, PATIENCE)
    time.sleep(3)
    out = {"tv": tv.first if got else None, "tries": tv.tries, "cuts": tv.cuts, "ours": "still on" if us.alive() else "ended",
           "ended": us.cuts[0][0] - (tv.began - us.began) if us.cuts else None}
    if listed is not None:
        out["listed"] = listed
    tv.close()
    us.close()
    return out


def joined(lab, who, ignore=True):
    """The TV is on a channel, we join it, then the TV moves on."""
    user_limits(lab.api, ignore)
    try:
        tv = lab.app(("live", 0))
        if not wait(lambda: tv.first is not None, PATIENCE):
            tv.close()
            return {"broken": "the TV never started"}
        time.sleep(2)
        us = lab.ours(who, ("live", 0))
        wait(lambda: us.first is not None, 10)
        time.sleep(8)
        fight = len(tv.cuts)
        together = tv.alive() and us.alive()
        tv.close()
        time.sleep(0.3)
        tv = lab.app(("live", 1))
        got = wait(lambda: tv.first is not None, PATIENCE)
        time.sleep(2)
        out = {"together": together, "tv_cut": fight, "tv": tv.first if got else None, "tries": tv.tries, "cuts": tv.cuts,
               "ours": "still on" if us.alive() else "ended"}
        tv.close()
        us.close()
        return out
    finally:
        user_limits(lab.api, True)


def takeover(lab, who, seconds=30):
    """An adult takes the line from the TV, whose app keeps trying to come back."""
    tv = lab.app(("live", 0))
    if not wait(lambda: tv.first is not None, PATIENCE):
        tv.close()
        return {"broken": "the TV never started"}
    time.sleep(3)
    us = Stream(lab.url(who, ("live", 1)), "Tallylamp", retry=(0.2, 0.4))
    time.sleep(0.3)
    lab.stop_tv()
    began = time.monotonic()
    wait(lambda: us.first is not None, 20)
    while time.monotonic() - began < seconds:
        time.sleep(0.5)
    out = {"us": us.first, "our_cuts": len(us.cuts), "longest": us.longest, "tv_tries": tv.tries,
           "tv_answers": sorted({w for _, w in tv.cuts})}
    tv.close()
    us.close()
    return out


def seek(lab, who):
    """The TV plays a film and jumps around in it: each jump is a new request."""
    tv = lab.app(("film", 1))
    if not wait(lambda: tv.first is not None, PATIENCE):
        tv.close()
        return {"broken": "the TV never started"}
    time.sleep(2)
    waits = []
    for _ in range(3):
        tv.close()
        tv = lab.app(("film", 1))
        waits.append(tv.first if wait(lambda: tv.first is not None, PATIENCE) else None)
        time.sleep(1)
    tv.close()
    return {"tv": max(waits) if None not in waits else None, "tries": tv.tries, "cuts": tv.cuts, "ours": "not on"}


def cases(lab):
    tv, own = lab.tv, lab.own
    live, other, film, film2, past = ("live", 0), ("live", 1), ("film", 0), ("film", 1), ("past", 0)
    return {
        "live-live": lambda: taken(lab, tv, live, other, seen=True),
        "live-live-own": lambda: taken(lab, own, live, other),
        "live-same": lambda: taken(lab, tv, live, live),
        "live-same-own": lambda: taken(lab, own, live, live),
        "film-live": lambda: taken(lab, tv, film, live, seen=True),
        "film-live-own": lambda: taken(lab, own, film, live),
        "live-film": lambda: taken(lab, tv, live, film),
        "film-film": lambda: taken(lab, tv, film, film2),
        "past-live": lambda: taken(lab, tv, past, live),
        "live-past": lambda: taken(lab, tv, live, past),
        "film-seek": lambda: seek(lab, tv),
        "join-then-leave": lambda: joined(lab, tv),
        "join-then-leave-own": lambda: joined(lab, own),
        "join-counting-all": lambda: joined(lab, tv, ignore=False),
        "take": lambda: takeover(lab, own),
        "take-as-tv": lambda: takeover(lab, tv),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--times", type=int, default=3)
    parser.add_argument("--only", default="", help="cases to run, comma separated")
    parser.add_argument("--json", default="", help="write the raw results here")
    args = parser.parse_args()
    lab = Lab(json.loads(STATE.read_text()))
    raw = {}
    for name, run in cases(lab).items():
        if args.only and name not in args.only.split(","):
            continue
        raw[name] = []
        for _ in range(args.times):
            lab.quiet()
            before = lab.violations()
            raw[name].append(run())
            # Dispatcharr's own doing: it opened the next stream more than half a
            # second before it had closed the last one.
            raw[name][-1]["overlaps"] = lab.violations() - before
        waits = [r["tv"] for r in raw[name] if "tv" in r]
        line = f"{name:22}"
        if waits:
            hung = sum(w is None for w in waits)
            ok = [w for w in waits if w is not None]
            line += f" TV waits {statistics.median(ok):4.1f} s (worst {max(ok):.1f})" if ok else " TV never gets a picture"
            line += f", hung {hung} of {len(waits)}" if hung else ""
            line += f", requests {max(r['tries'] for r in raw[name] if 'tries' in r)}"
        print(line, flush=True)
        for r in raw[name]:
            print("    " + json.dumps({k: round(v, 2) if isinstance(v, float) else v for k, v in r.items()}), flush=True)
    if args.json:
        Path(args.json).write_text(json.dumps(raw, indent=1))


if __name__ == "__main__":
    main()
