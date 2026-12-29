#!/usr/bin/env bash
# Run the whole thing for development: fakepanel on :9900, the server on :9292
# set up against it, and the web dev server on :5173. Ctrl-C stops all three.
# Parts that are not in the tree yet are skipped.
set -euo pipefail
cd "$(dirname "$0")/.."

PANEL=127.0.0.1:9900
SERVER=127.0.0.1:9292
ADMIN_KEY=dev-admin-key
PASSWORD=${TALLYLAMP_PASSWORD:-tallylamp-dev}

pids=()
stop() {
	trap - EXIT INT TERM
	for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
	wait 2>/dev/null || true
}
trap stop EXIT INT TERM

mkdir -p bin
go build -o bin/fakepanel ./cmd/fakepanel
bin/fakepanel -listen "$PANEL" -admin-key "$ADMIN_KEY" -share-live -limit-outside -prewarm &
pids+=($!)

if compgen -G 'cmd/tallylamp/*.go' >/dev/null; then
	go build -o bin/tallylamp ./cmd/tallylamp
	TALLYLAMP_LISTEN="$SERVER" TALLYLAMP_DATA=./data TALLYLAMP_MEDIA=./media TALLYLAMP_DEMO=1 \
		TALLYLAMP_PASSWORD="$PASSWORD" TALLYLAMP_PROFILE=Sam \
		TALLYLAMP_LENGTHS='The Tin Meridian=2;Small Hours in Vell=2' \
		TALLYLAMP_SOURCE_URL="http://$PANEL" TALLYLAMP_SOURCE_USERNAME=demo TALLYLAMP_SOURCE_PASSWORD=demo \
		TALLYLAMP_ENGINE_ADMIN_URL="http://$PANEL" TALLYLAMP_ENGINE_ADMIN_KEY="$ADMIN_KEY" \
		TALLYLAMP_TV_USERNAME=tv TALLYLAMP_TV_PASSWORD=tv \
		bin/tallylamp &
	pids+=($!)
	echo "server: http://$SERVER  household password: $PASSWORD"
else
	echo "no cmd/tallylamp yet: running the panel and the web app only"
fi

if [ -f web/package.json ]; then
	if compgen -G 'cmd/tallylamp/*.go' >/dev/null; then
		TALLYLAMP="http://$SERVER" npm --prefix web run dev &
	else
		npm --prefix web run mock &
	fi
	pids+=($!)
fi

# Any part ending ends the run, so a crash is seen rather than buried.
wait -n
