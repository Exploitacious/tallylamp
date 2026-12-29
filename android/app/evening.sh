#!/usr/bin/env bash
# An evening with the real thing: the server and the synthetic provider of this repo on this machine, and the app on an emulator (or a box) that reaches it.
#   app/evening.sh [-s emulator-5554] [-o shots] [test ...]     from android/, after ./gradlew :app:assembleDebug :app:assembleDebugAndroidTest
#   app/evening.sh -b probe tallylamp.tv.SmokeTest              the app as it is given out, after ./gradlew -Ptests=probe :app:assembleProbe :app:assembleProbeAndroidTest
#   app/evening.sh -u newer.apk tallylamp.tv.UpdateTest         the house has a newer app to give: one built with -PversionCode=2. The box's own Install is pressed, and what comes up after it looked at
#   app/evening.sh -u newer.apk tallylamp.tv.UpdateLeftTest     the same, and somebody presses Home at the box's question
#   app/evening.sh -r tallylamp.tv.BeforeARestartTest           the box is started anew after that, and the app has to be in front by itself
#   app/evening.sh -c full tallylamp.tv.LongWallTest            a provider with 157,000 movie rows, for what has to hold with the lists of a real one
#   app/evening.sh -a tallylamp.tv.change.GroupsOnTvTest        the provider has groups for adults too
#   app/evening.sh -l                                           the lock on the settings, over a process that is ended while it stands there, with a network and without one
#   app/evening.sh -k                                           the log: left by hand, and after the box has ended the app by itself
#   app/evening.sh -A tallylamp.tv.AwkwardTest                  a provider whose lists have everything in them that no page expects, and in front of the house one that answers with words nobody knows
#   app/evening.sh -c empty tallylamp.tv.AwkwardTest            a provider that has nothing at all
#   app/evening.sh -t                                           tiles on the box's home screen, each pressed with the app closed: a movie at its place, a channel, a page, and a word nobody knows
#   app/evening.sh -m 60 tallylamp.tv.HourTest                  an hour of going around, with the memory of the app in the log (tag Hour)
#   app/evening.sh -x 9 tallylamp.tv.ServicesOnTvTest           the subscription ends in nine days, which the house says to every grown-up's screen
#   app/evening.sh -m 30 -S 7 tallylamp.tv.RandomKeysTest      any key at any moment for half an hour, and the same ones again with the same seed; the log has them (tag Keys)
#   app/evening.sh -w tallylamp.tv.AfterPrivateTest tallylamp.tv.WatchPrivatelyTest   and one more after them, in a process of its own: what the last ones left on the box is there
# It takes everything the app had on that device with it. The pictures the tests take land in shots/.
set -euo pipefail
cd "$(dirname "$0")/.."
device=() out="" port=9292 newer="" build=debug lists=demo restart="" minutes=3 locks="" seed="" adult="" next="" ends=0 kills="" awkward=() door="" tiles=""
while getopts s:o:p:u:b:c:m:S:w:x:rlakAt o; do case $o in t) tiles=1 ;; A) awkward=1 ;; k) kills=1 ;; x) ends=$OPTARG ;; w) next=$OPTARG ;; a) adult=-adult-groups ;; l) locks=1 ;; S) seed=$OPTARG ;; m) minutes=$OPTARG ;; c) lists=$OPTARG ;; r) restart=1 ;; b) build=$OPTARG ;; u) newer=$OPTARG ;; s) device=(-s "$OPTARG") ;; o) out=$OPTARG ;; p) port=$OPTARG ;; *) exit 2 ;; esac; done
shift $((OPTIND - 1))
adb=("${ANDROID_HOME:?}/platform-tools/adb" "${device[@]}")
app=io.github.exploitacious.tallylamp
[ "$build" = debug ] || app=$app.$build
work=$(mktemp -d)
mkdir -p "$work/data/app"
[ -z "$newer" ] || cp "$newer" "$work/data/app/tallylamp.apk"
pids=()
trap '[ -z "$locks" ] || net disable || true; for p in "${pids[@]}" $(cat "$work/server.pid" 2>/dev/null); do kill "$p" 2>/dev/null || true; done; wait 2>/dev/null || true; rm -rf "$work"' EXIT

(cd .. && go build -o "$work/fakepanel" ./cmd/fakepanel && go build -o "$work/tallylamp" ./cmd/tallylamp)
door=$port
if [ -n "${awkward[*]}" ]; then # the app talks to the house through it, and everything else to the house itself
	door=$((port + 2))
	awkward=(-awkward -house "http://127.0.0.1:$port" -house-listen "127.0.0.1:$door")
fi
"$work/fakepanel" -listen 127.0.0.1:$((port + 1)) -scale "$lists" "${awkward[@]}" -fast -admin-key test-admin-key -share-live -limit-outside -release 0s -expires "$ends" -connections 2 $adult >"$work/panel.log" 2>&1 &
pids+=($!)
panel=http://127.0.0.1:$((port + 1))
# The emulator reaches this machine's own address as 10.0.2.2, so nothing has to listen to the network.
# The provider behind the engine has a login of its own here too: asked about copies with the engine's, the fake panel takes it for the engine and loses a copy with each question.
serve() {
	TALLYLAMP_LISTEN=127.0.0.1:$port TALLYLAMP_DATA=$work/data TALLYLAMP_MEDIA=$work/media TALLYLAMP_DEMO=1 TALLYLAMP_PASSWORD=evening-lamp TALLYLAMP_PROFILE=Sam \
		TALLYLAMP_SOURCE_URL=$panel TALLYLAMP_SOURCE_USERNAME=demo TALLYLAMP_SOURCE_PASSWORD=demo TALLYLAMP_ENGINE_ADMIN_URL=$panel TALLYLAMP_ENGINE_ADMIN_KEY=test-admin-key \
		TALLYLAMP_PROVIDER_URL=$panel TALLYLAMP_PROVIDER_USERNAME=provider TALLYLAMP_PROVIDER_PASSWORD=provider TALLYLAMP_OPENSUBTITLES_URL=$panel/_fake/opensubtitles/api/v1 TALLYLAMP_TRAKT_URL=$panel/_fake/trakt \
		TALLYLAMP_LENGTHS='The Tin Meridian=2;Small Hours in Vell=2' TALLYLAMP_TV_USERNAME=tv TALLYLAMP_TV_PASSWORD=tv "$work/tallylamp" >>"$work/server.log" 2>&1 &
	echo $! >"$work/server.pid"
}
serve

house=http://127.0.0.1:$port
ask() { curl -sS -b "$work/cookies" -c "$work/cookies" -H "Origin: $house" -H 'Content-Type: application/json' "$@"; }
for i in $(seq 600); do
	ask -o /dev/null "$house/api/health" 2>/dev/null && ask -d '{"password":"evening-lamp","screen":"Setup","kind":"phone"}' "$house/api/signin" | grep -q '"state":"ready"' && break
	[ "$i" = 600 ] && { echo "the server did not come up" >&2; tail -5 "$work/server.log" >&2; exit 1; }
	sleep 0.2
done
for i in $(seq 600); do
	ask "$house/api/boot" | python3 -c 'import json,sys; c=json.load(sys.stdin)["catalog"]; sys.exit(not (c["state"]=="ready" and c["films"] and c["guide"]))' && break
	[ "$lists" != empty ] || [ "$i" -lt 60 ] || break # there is nothing to wait for
	[ "$i" = 600 ] && { echo "the lists did not come" >&2; exit 1; }
	sleep 0.2
done
ask -o /dev/null -d '{"name":"Ada","kind":"adult","color":"docs","pin":"1357"}' "$house/api/profiles"

"${adb[@]}" install -r -t -d "app/build/outputs/apk/$build/app-$build.apk" >/dev/null
"${adb[@]}" install -r -t -d "app/build/outputs/apk/androidTest/$build/app-$build-androidTest.apk" >/dev/null
"${adb[@]}" shell pm clear $app >/dev/null
"${adb[@]}" shell appops set $app REQUEST_INSTALL_PACKAGES default
# A test cannot start the server anew that it talks to, so it asks for that here: Hands.anewTheHouse().
"${adb[@]}" logcat -T 1 -v raw -s Evening:I > >(while read -r word; do
	[ "$word" = "the house starts anew" ] || continue
	kill "$(cat "$work/server.pid")" || true
	while kill -0 "$(cat "$work/server.pid")" 2>/dev/null; do sleep 0.1; done
	sleep 4 # an update takes a moment, and whoever asked for it looks whether the house is gone
	serve
done) &
pids+=($!)

tests=$*
morning=""
[ -z "$locks" ] || tests=tallylamp.tv.DoorTest#a_locks
[ -z "$kills" ] || tests=tallylamp.tv.LogOnTvTest#a_leftByHand
[ -z "$tiles" ] || tests=tallylamp.tv.launcher.ColdPressTest
[ -n "$tests" ] || { tests=tallylamp.tv.EveningTest; morning=tallylamp.tv.MorningTest; }
run() { "${adb[@]}" shell am instrument -w -e class "${tests// /,}" -e house "http://10.0.2.2:$port" -e door "http://10.0.2.2:$door" -e minutes "$minutes" ${seed:+-e seed "$seed"} $app.test/androidx.test.runner.AndroidJUnitRunner | tee "$work/said"; }
[ -z "$next" ] || morning=$next
run
if [ -n "$morning" ]; then # each run is a process of its own, and what the last one left on the box is there
	grep -q '^OK (' "$work/said"
	tests=$morning
	run
fi
if [ -n "$kills" ]; then # it is started as somebody starts it, and fails on its own main thread
	grep -q '^OK (' "$work/said"
	"${adb[@]}" shell am start -W -n $app/tallylamp.tv.MainActivity >/dev/null
	sleep 5
	"${adb[@]}" shell am crash $app
	sleep 5
	tests=tallylamp.tv.LogOnTvTest#b_theHouseWasTold
	run
fi
if [ -n "$locks" ]; then
	net() { "${adb[@]}" shell cmd connectivity airplane-mode "$1" >/dev/null; }
	for step in "b_comesBack disable" "c_comesBackWithoutANetwork enable"; do
		grep -q '^OK (' "$work/said"
		"${adb[@]}" shell am force-stop $app
		net "${step#* }"
		sleep 6
		tests="tallylamp.tv.DoorTest#${step% *}"
		run
	done
	net disable
fi
if [ -n "$tiles" ]; then
	grep -q '^OK (' "$work/said"
	media=/sdcard/Android/media/$app/shots
	"${adb[@]}" shell cat "$media/tiles.txt" | tr -d '\r' >"$work/tiles"
	front() { "${adb[@]}" shell dumpsys activity activities | grep -m1 'mResumedActivity' | grep -q "$app"; }
	words() { "${adb[@]}" shell uiautomator dump /sdcard/tiles.xml >/dev/null 2>&1; "${adb[@]}" shell cat /sdcard/tiles.xml | python3 -c 'import html,sys; print(html.unescape(sys.stdin.read()))'; }
	plays() { ask "$house/api/screens" | python3 -c 'import json,sys; sys.exit(not any((s.get("playing") or {}).get("key") == sys.argv[1] for s in json.load(sys.stdin)))' "$1"; }
	silent() { ask "$house/api/screens" | python3 -c 'import json,sys; sys.exit(any(s.get("playing") for s in json.load(sys.stdin)))'; }
	place() { ask "$house/api/library" | python3 -c 'import json,sys; print(int(next((c["progress"]["pos"] for c in json.load(sys.stdin)["continue"] if c["key"] == sys.argv[1]), 0)))' "$1"; }
	sam=$(ask "$house/api/boot" | python3 -c 'import json,sys; print(next(p["id"] for p in json.load(sys.stdin)["profiles"] if p["name"] == "Sam"))')
	ask -o /dev/null -d "{\"id\":\"$sam\"}" "$house/api/profile"
	wait_for() { local what=$1; shift; for i in $(seq 360); do "$@" && return; sleep 0.5; done; echo "not within three minutes: $what" >&2; "${adb[@]}" exec-out screencap -p >"${out:-$work}/tile-failed.png"; exit 1; }
	mkdir -p "${out:-$work}"
	while IFS='|' read -r kind key title intent <&3; do
		"${adb[@]}" shell am force-stop $app </dev/null
		"${adb[@]}" shell input keyevent KEYCODE_HOME </dev/null
		sleep 2
		wait_for "the house knows that the app has ended" silent # nobody told it, so it takes half a minute
		before=$([ "$kind" = film ] && place "$key" || true)
		"${adb[@]}" shell am start -W "'$intent'" </dev/null | grep -E 'Activity|TotalTime|Error' | tr -d '\r' | paste -sd' ' | sed "s/^/$kind: /"
		wait_for "$kind: the app is in front" front
		case $kind in
		film | channel) wait_for "$kind: $title plays" plays "$key"; sleep 8 ;;
		page) wait_for "page: $title" eval 'words | grep -qF "$title"'; silent ;;
		strange) wait_for "Home, as at any start" eval 'words | grep -q "Channels you watch"' ;;
		esac
		"${adb[@]}" exec-out screencap -p >"${out:-$work}/tile-$kind.png" </dev/null
		if [ "$kind" != strange ]; then
			"${adb[@]}" shell input keyevent KEYCODE_BACK </dev/null
			sleep 2
			[ "$kind" != film ] || { wait_for "it goes on from $before s" eval '[ "$(place "$key")" -gt "$before" ]'; echo "film: from $before s to $(place "$key") s"; }
			wait_for "$kind: Home, and not out of the app" eval 'front && words | grep -q "Resume"'
			# The film stands paused in the small picture: nothing under it says that it plays.
			[ "$kind" != film ] || ! words | grep -q 'text="Playing"' || { echo "film: Home says Playing under a paused picture" >&2; exit 1; }
			"${adb[@]}" exec-out screencap -p >"${out:-$work}/tile-$kind-back.png" </dev/null
		fi
		echo "$kind: as it should be"
	done 3<"$work/tiles"
	"${adb[@]}" shell rm -f /sdcard/tiles.xml "$media/tiles.txt"
fi
if [ -n "$newer" ]; then # and again once it may put in others, for which Android 11 ends the app
	grep -q '^OK (' "$work/said"
	"${adb[@]}" shell appops set $app REQUEST_INSTALL_PACKAGES allow
	"${adb[@]}" shell appops set $app SYSTEM_ALERT_WINDOW allow # with this it comes to the front again by itself
	run
	grep -q '^OK (' "$work/said"
	case $tests in *UpdateTest*) ;; *) exit 0 ;; esac
	# The question is the box's, and a test of the app is gone with the app: so it is answered from here, with the remote's own keys.
	version() { "${adb[@]}" shell dumpsys package $app | grep -o 'versionCode=[0-9]*' | head -1; }
	front() { "${adb[@]}" shell dumpsys activity activities | grep -m1 'mResumedActivity'; }
	echo "before: $(version)"
	for key in DPAD_RIGHT DPAD_CENTER; do # Cancel has the focus, and Install is beside it
		[ "$(version)" = versionCode=2 ] && break
		"${adb[@]}" shell input keyevent KEYCODE_$key
		sleep 1
	done
	for i in $(seq 60); do [ "$(version)" = versionCode=2 ] && break; sleep 1; done
	echo "after: $(version)"
	for i in $(seq 20); do front | grep -q "$app" && break; sleep 1; done
	echo "in front: $(front)"
	[ -z "$out" ] || { mkdir -p "$out"; "${adb[@]}" exec-out screencap -p >"$out/23-after-install.png"; }
	[ "$(version)" = versionCode=2 ] && front | grep -q "$app"
	tests=tallylamp.tv.AfterAnUpdateTest
	run
fi
if [ -n "$restart" ]; then
	grep -q '^OK (' "$work/said"
	"${adb[@]}" shell cmd appops write-settings # what a box is allowed is written down after a while, and adb does not wait for that
	"${adb[@]}" reboot
	"${adb[@]}" wait-for-device
	until [ "$("${adb[@]}" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ]; do sleep 2; done
	there=""
	for i in $(seq 60); do "${adb[@]}" shell dumpsys activity activities | grep 'mResumedActivity' | grep -q "$app" && { there=1; break; }; sleep 2; done
	[ -z "$out" ] || { mkdir -p "$out"; "${adb[@]}" exec-out screencap -p >"$out/25-after-a-restart.png"; }
	[ -n "$there" ] && echo "in front after the start of the box" || { echo "the app did not come by itself" >&2; exit 1; }
fi
if [ -n "$out" ]; then
	mkdir -p "$out"
	"${adb[@]}" pull "/sdcard/Android/media/$app/shots/." "$out" >/dev/null || true
	cp "$work/server.log" "$out/server.log"
fi
curl -sS "$panel/_panel/state" | grep -o '"violations":[^,}]*' || true
grep -q '^OK (' "$work/said" # am instrument itself always says that it went well
