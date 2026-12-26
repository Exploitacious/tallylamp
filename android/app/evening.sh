#!/usr/bin/env bash
# An evening with the real thing: the server and the synthetic provider of this repo on this machine, and the app on an emulator (or a box) that reaches it.
#   app/evening.sh [-s emulator-5554] [-o shots] [test ...]     from android/, after ./gradlew :app:assembleDebug :app:assembleDebugAndroidTest
#   app/evening.sh -b probe tallylamp.tv.SmokeTest              the app as it is given out, after ./gradlew -Ptests=probe :app:assembleProbe :app:assembleProbeAndroidTest
#   app/evening.sh -u newer.apk tallylamp.tv.UpdateTest         the house has a newer app to give: one built with -PversionCode=2
#   app/evening.sh -c full tallylamp.tv.LongWallTest            a provider with 157,000 movie rows, for what has to hold with the lists of a real one
# It takes everything the app had on that device with it. The pictures the tests take land in shots/.
set -euo pipefail
cd "$(dirname "$0")/.."
device=() out="" port=9292 newer="" build=debug lists=demo
while getopts s:o:p:u:b:c: o; do case $o in c) lists=$OPTARG ;; b) build=$OPTARG ;; u) newer=$OPTARG ;; s) device=(-s "$OPTARG") ;; o) out=$OPTARG ;; p) port=$OPTARG ;; *) exit 2 ;; esac; done
shift $((OPTIND - 1))
adb=("${ANDROID_HOME:?}/platform-tools/adb" "${device[@]}")
app=io.github.exploitacious.tallylamp
[ "$build" = debug ] || app=$app.$build
work=$(mktemp -d)
mkdir -p "$work/data/app"
[ -z "$newer" ] || cp "$newer" "$work/data/app/tallylamp.apk"
pids=()
trap 'for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done; wait 2>/dev/null || true; rm -rf "$work"' EXIT

(cd .. && go build -o "$work/fakepanel" ./cmd/fakepanel && go build -o "$work/tallylamp" ./cmd/tallylamp)
"$work/fakepanel" -listen 127.0.0.1:$((port + 1)) -scale "$lists" -fast -admin-key test-admin-key -share-live -limit-outside -release 0s >"$work/panel.log" 2>&1 &
pids+=($!)
panel=http://127.0.0.1:$((port + 1))
# The emulator reaches this machine's own address as 10.0.2.2, so nothing has to listen to the network.
TALLYLAMP_LISTEN=127.0.0.1:$port TALLYLAMP_DATA=$work/data TALLYLAMP_MEDIA=$work/media TALLYLAMP_DEMO=1 TALLYLAMP_PASSWORD=evening-lamp TALLYLAMP_PROFILE=Sam \
	TALLYLAMP_SOURCE_URL=$panel TALLYLAMP_SOURCE_USERNAME=demo TALLYLAMP_SOURCE_PASSWORD=demo TALLYLAMP_ENGINE_ADMIN_URL=$panel TALLYLAMP_ENGINE_ADMIN_KEY=test-admin-key \
	TALLYLAMP_TV_USERNAME=tv TALLYLAMP_TV_PASSWORD=tv "$work/tallylamp" >"$work/server.log" 2>&1 &
pids+=($!)

house=http://127.0.0.1:$port
ask() { curl -sS -b "$work/cookies" -c "$work/cookies" -H "Origin: $house" -H 'Content-Type: application/json' "$@"; }
for i in $(seq 600); do
	ask -o /dev/null "$house/api/health" 2>/dev/null && ask -d '{"password":"evening-lamp","screen":"Setup","kind":"phone"}' "$house/api/signin" | grep -q '"state":"ready"' && break
	[ "$i" = 600 ] && { echo "the server did not come up" >&2; tail -5 "$work/server.log" >&2; exit 1; }
	sleep 0.2
done
for i in $(seq 600); do
	ask "$house/api/boot" | python3 -c 'import json,sys; c=json.load(sys.stdin)["catalog"]; sys.exit(not (c["state"]=="ready" and c["films"] and c["guide"]))' && break
	[ "$i" = 600 ] && { echo "the lists did not come" >&2; exit 1; }
	sleep 0.2
done
ask -o /dev/null -d '{"name":"Ada","kind":"adult","color":"docs","pin":"1357"}' "$house/api/profiles"

"${adb[@]}" install -r -t "app/build/outputs/apk/$build/app-$build.apk" >/dev/null
"${adb[@]}" install -r -t "app/build/outputs/apk/androidTest/$build/app-$build-androidTest.apk" >/dev/null
"${adb[@]}" shell pm clear $app >/dev/null
"${adb[@]}" shell appops set $app REQUEST_INSTALL_PACKAGES default
tests=$*
morning=""
[ -n "$tests" ] || { tests=tallylamp.tv.EveningTest; morning=tallylamp.tv.MorningTest; }
run() { "${adb[@]}" shell am instrument -w -e class "${tests// /,}" -e house "http://10.0.2.2:$port" $app.test/androidx.test.runner.AndroidJUnitRunner | tee "$work/said"; }
run
if [ -n "$morning" ]; then # each run is a process of its own, and what the last one left on the box is there
	grep -q '^OK (' "$work/said"
	tests=$morning
	run
fi
if [ -n "$newer" ]; then # and again once it may put in others, for which Android 11 ends the app
	grep -q '^OK (' "$work/said"
	"${adb[@]}" shell appops set $app REQUEST_INSTALL_PACKAGES allow
	run
fi
if [ -n "$out" ]; then
	mkdir -p "$out"
	"${adb[@]}" pull "/sdcard/Android/media/$app/shots/." "$out" >/dev/null || true
	cp "$work/server.log" "$out/server.log"
fi
curl -sS "$panel/_panel/state" | grep -o '"violations":[^,}]*' || true
grep -q '^OK (' "$work/said" # am instrument itself always says that it went well
