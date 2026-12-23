#!/usr/bin/env python3
"""Run a real Dispatcharr against fakepanel and check the engine contract.

    lab.py check            start, configure, verify, tear down
    lab.py check --keep     leave it running and write its addresses to lab.json
    lab.py down             tear a kept lab down

With LAB_NAME set, everything has that name on it (lab-NAME.json), so that two versions
can run beside each other.

Dispatcharr is configured through its own API as docs describe for Tallylamp: an
XC account with max_streams 1, the Proxy stream profile, an admin API key and a
Standard user with an XC password. Needs Docker, Go and ffprobe.
"""

import argparse
import json
import os
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
NAME = os.environ.get("LAB_NAME", "")
SUFFIX = f"-{NAME}" if NAME else ""
STATE = HERE / f"lab{SUFFIX}.json"  # ignored by git: it holds this lab's passwords
PROJECT = "tallylamp-lab" + SUFFIX


def free_port(host="127.0.0.1"):
    with socket.socket() as s:
        s.bind((host, 0))
        return s.getsockname()[1]


def docker_gateway():
    """The address containers reach this host by (host-gateway)."""
    out = subprocess.run(
        ["docker", "network", "inspect", "bridge", "-f", "{{(index .IPAM.Config 0).Gateway}}"],
        check=True, capture_output=True, text=True, timeout=30,
    )
    return out.stdout.strip()


def compose(args, env):
    cmd = ["docker", "compose", "-p", PROJECT, "-f", str(HERE / "compose.yml"), *args]
    subprocess.run(cmd, check=True, env={**os.environ, **env}, timeout=600)


class API:
    def __init__(self, base):
        self.base = base
        self.token = None
        self.key = None

    def call(self, method, path, body=None, timeout=60, raw=False):
        headers = {"Accept": "application/json"}
        data = None
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        if self.key:
            headers["X-API-Key"] = self.key
        elif self.token:
            headers["Authorization"] = "Bearer " + self.token
        req = urllib.request.Request(self.base + path, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=timeout) as res:
                text = res.read()
        except urllib.error.HTTPError as e:
            # The path alone: query strings here carry XC passwords.
            raise RuntimeError(f"{method} {path.split('?')[0]}: {e.code} {e.read()[:300]!r}") from None
        if raw:
            return text
        return json.loads(text) if text else None


def wait(what, seconds, probe):
    end = time.monotonic() + seconds
    last = None
    while time.monotonic() < end:
        try:
            got = probe()
            if got:
                return got
        except (OSError, RuntimeError, ValueError) as e:
            last = e
        time.sleep(1)
    raise TimeoutError(f"timed out waiting for {what}: {last}")


def rows(answer):
    """A list endpoint answers with a list or with a page of results."""
    return answer["results"] if isinstance(answer, dict) else answer


def configure(api, panel_url, creds):
    wait("Dispatcharr to answer", 300, lambda: api.call("GET", "/api/accounts/initialize-superuser/", timeout=5))
    api.call("POST", "/api/accounts/initialize-superuser/",
             {"username": "admin", "password": creds["admin"], "email": "lab@example.invalid"})
    api.token = api.call("POST", "/api/accounts/token/", {"username": "admin", "password": creds["admin"]})["access"]

    # Live streams go through Dispatcharr's proxy, never as a redirect.
    proxy = next(p for p in rows(api.call("GET", "/api/core/streamprofiles/")) if p["name"].lower() == "proxy")
    setting = next(s for s in rows(api.call("GET", "/api/core/settings/")) if s["key"] == "stream_settings")
    value = {**setting["value"], "default_stream_profile": proxy["id"]}
    api.call("PATCH", f"/api/core/settings/{setting['id']}/", {"value": value})

    print("adding the XC account (one stream)")
    account = api.call("POST", "/api/m3u/accounts/", {
        "name": "fakepanel", "account_type": "XC", "server_url": panel_url,
        "username": "demo", "password": "demo", "max_streams": 1, "is_active": True, "enable_vod": True,
    }, timeout=300)

    def settled():
        a = api.call("GET", f"/api/m3u/accounts/{account['id']}/")
        if a["status"] == "error":
            raise SystemExit(f"Dispatcharr could not read the panel: {a.get('last_message')}")
        return a if a["status"] in ("success", "pending_setup", "idle") and a["channel_groups"] else None

    ready = wait("the account's groups", 300, settled)
    groups = [{"channel_group": g["channel_group"], "enabled": True, "auto_channel_sync": True}
              for g in ready["channel_groups"]]
    print(f"syncing {len(groups)} groups into channels")
    api.call("PATCH", f"/api/m3u/accounts/{account['id']}/group-settings/", {"group_settings": groups})
    api.call("POST", f"/api/m3u/refresh/{account['id']}/", {})

    api.call("POST", "/api/accounts/users/", {
        "username": "viewer", "password": creds["viewer"], "user_level": 1,
        "custom_properties": {"xc_password": creds["xc"]},
    })
    # The TV app's own user: one stream, and a new one ends the last, also when that was
    # Tallylamp's (docs/DISPATCHARR.md).
    api.call("POST", "/api/accounts/users/", {
        "username": "tv", "password": secrets.token_hex(12), "user_level": 1, "stream_limit": 1,
        "custom_properties": {"xc_password": creds["tv"]},
    })
    user_limits(api, ignore_same_channel=True)
    return api.call("POST", "/api/accounts/api-keys/generate/", {})["key"]


def user_limits(api, ignore_same_channel):
    """Settings, User Limits: they hold for every user with a stream limit."""
    value = {"terminate_on_limit_exceeded": True, "terminate_oldest": True,
             "prioritize_single_client_channels": True, "ignore_same_channel_connections": ignore_same_channel}
    found = [s for s in rows(api.call("GET", "/api/core/settings/")) if s["key"] == "user_limit_settings"]
    if found:
        api.call("PATCH", f"/api/core/settings/{found[0]['id']}/", {"value": value})
    else:
        api.call("POST", "/api/core/settings/",
                 {"key": "user_limit_settings", "name": "User Limit Settings", "value": value})


def check(api, panel_url, creds):
    xc = f"/player_api.php?username=viewer&password={creds['xc']}"
    info = api.call("GET", xc)
    if str(info["user_info"]["auth"]) != "1":
        raise AssertionError("the viewer's XC login did not work")

    # Channel sync runs in the background: wait until the count stops moving.
    counts = []

    def synced():
        got = api.call("GET", xc + "&action=get_live_streams")
        counts.append(len(got))
        if got and len(counts) > 5 and len(set(counts[-6:])) == 1:
            return got
        time.sleep(2)

    live = wait("the channel sync", 600, synced)
    print(f"viewer sees {len(live)} channels")
    channel = next(c for c in live if c["name"].startswith("US - MERIDIAN NEWS HD"))

    url = f"{api.base}/live/viewer/{creds['xc']}/{channel['stream_id']}.ts"
    print(f"playing {channel['name'].strip()!r}")
    with tempfile.NamedTemporaryFile(suffix=".ts") as out:
        received, seen, started = 0, None, time.monotonic()
        with urllib.request.urlopen(url, timeout=30) as res:
            while time.monotonic() - started < 8 or received < 1_000_000:
                chunk = res.read(65536)
                if not chunk or time.monotonic() - started > 40:
                    break
                out.write(chunk)
                received += len(chunk)
                if seen is None and time.monotonic() - started > 2:
                    seen = api.call("GET", "/proxy/stats/")["live"]
        out.flush()
        probe = subprocess.run(
            ["ffprobe", "-v", "error", "-show_entries", "format=duration:stream=codec_name,width,height",
             "-of", "json", out.name], check=True, capture_output=True, text=True, timeout=60)
    media = json.loads(probe.stdout)
    seconds = float(media["format"]["duration"])
    codecs = sorted({s["codec_name"] for s in media["streams"]})
    print(f"received {received} bytes, {seconds:.1f} s of {'+'.join(codecs)}")
    if seconds < 5:
        raise AssertionError(f"only {seconds:.1f} s of media arrived")
    if not seen or seen["count"] != 1:
        raise AssertionError(f"the admin stats did not show the one stream: {seen}")

    movies = api.call("GET", xc + "&action=get_vod_streams")
    print(f"viewer sees {len(movies)} films")

    with urllib.request.urlopen(panel_url + "/_panel/state", timeout=10) as res:
        state = json.load(res)
    print(f"panel: {state['opens']} opens, {state['violations']} violations, {state['refusals']} refusals")
    if state["violations"] or not state["opens"]:
        raise AssertionError("Dispatcharr did not hold to one connection")


def down(env, panel_pid=None):
    compose(["down", "-v", "--remove-orphans"], env)
    if panel_pid:
        try:
            os.kill(panel_pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
    STATE.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("command", choices=["check", "down"])
    parser.add_argument("--keep", action="store_true", help="leave the lab running")
    parser.add_argument("--slow", action="store_true", help="give the panel a real provider's delays")
    parser.add_argument("--version", default=os.environ.get("DISPATCHARR_VERSION", "0.35.0"))
    args = parser.parse_args()

    if args.command == "down":
        kept = json.loads(STATE.read_text()) if STATE.exists() else {}
        down({"LAB_PORT": str(kept.get("port", 1)), "DISPATCHARR_VERSION": args.version}, kept.get("panelPid"))
        return 0
    if STATE.exists():
        sys.exit("a lab is already kept: run `lab.py down` first")

    work = Path(tempfile.mkdtemp(prefix="tallylamp-lab-"))
    gateway = docker_gateway()
    port = free_port()
    env = {"LAB_PORT": str(port), "DISPATCHARR_VERSION": args.version}
    panel, ok = None, False
    try:
        binary = work / "fakepanel"
        go = shutil.which("go") or str(Path.home() / ".local/toolchains/go/bin/go")
        subprocess.run([go, "build", "-o", str(binary), "./cmd/fakepanel"], cwd=ROOT, check=True,
                       env={**os.environ, "CGO_ENABLED": "0"}, timeout=600)
        # Bound to the Docker bridge only: the control endpoints take no login.
        panel_port = free_port(gateway)
        log = open(work / "fakepanel.log", "w")
        pace = [] if args.slow else ["-fast"]
        panel = subprocess.Popen([str(binary), *pace, "-listen", f"{gateway}:{panel_port}"],
                                 stdout=log, stderr=subprocess.STDOUT, start_new_session=True)
        panel_url = f"http://{gateway}:{panel_port}"
        wait("fakepanel", 30, lambda: urllib.request.urlopen(panel_url + "/_panel/state", timeout=2))

        print(f"starting Dispatcharr {args.version} on 127.0.0.1:{port}")
        compose(["up", "-d"], env)
        api = API(f"http://127.0.0.1:{port}")
        creds = {k: secrets.token_hex(12) for k in ("admin", "viewer", "xc", "tv")}
        key = configure(api, f"http://host.docker.internal:{panel_port}", creds)
        api.token, api.key = None, key
        check(api, panel_url, creds)
        ok = True
        print(f"PASS: Dispatcharr {args.version}")
        if args.keep:
            fd = os.open(STATE, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
            with os.fdopen(fd, "w") as f:
                json.dump({"port": port, "panelPid": panel.pid, "panelUrl": panel_url,
                           "url": api.base, "username": "viewer", "password": creds["xc"],
                           "tvUsername": "tv", "tvPassword": creds["tv"], "adminKey": key, "adminPassword": creds["admin"]}, f, indent=2)
            print(f"left running; addresses and passwords are in {STATE}")
    finally:
        if not (ok and args.keep):
            if not ok:
                subprocess.run(["docker", "compose", "-p", PROJECT, "-f", str(HERE / "compose.yml"), "logs",
                                "--tail", "40"], env={**os.environ, **env}, check=False, timeout=60)
            if panel:
                panel.terminate()
                panel.wait(timeout=10)
            down(env)
            shutil.rmtree(work, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
