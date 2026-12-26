#!/usr/bin/env bash
# The types of the wire contract for the web app and for the TV app, from internal/model and
# internal/api/types.go (tygo.yaml):
#   scripts/types.sh           writes them
#   scripts/types.sh --check   makes them anew somewhere else and fails when they are not what is here
set -euo pipefail
cd "$(dirname "$0")/.."
ts=web/src/lib/api
kt=android/core/src/main/kotlin/tallylamp/core/wire

make_into() { # directory for TypeScript, directory for Kotlin
	mkdir -p "$1" "$2"
	config=$(mktemp ./.tygo-XXXXXX.yaml) # beside go.mod, where tygo looks for the packages
	trap 'rm -f "$config"' RETURN
	sed "s#output_path: $ts/#output_path: $1/#" tygo.yaml >"$config"
	go run github.com/gzuidhof/tygo@v0.2.21 --config "$config" generate
	# tygo does not know that a mapped package's type is imported.
	sed -i.bak -E 's#any /\* (model\.[A-Za-z]+) \*/#\1#g' "$1/types.ts" && rm -f "$1/types.ts.bak"
	go run ./cmd/genwire -out "$2"
}

if [ "${1:-}" != --check ]; then
	make_into "$ts" "$kt"
	exit
fi
new=$(mktemp -d)
trap 'rm -rf "$new"' EXIT
make_into "$new/ts" "$new/kt"
stale=0
diff -u "$ts/types.ts" "$new/ts/types.ts" >&2 || stale=1
diff -u "$ts/model.ts" "$new/ts/model.ts" >&2 || stale=1
diff -ru "$kt" "$new/kt" >&2 || stale=1
if [ "$stale" = 1 ]; then
	echo "The generated types are not what internal/model and internal/api/types.go say. Run make types." >&2
	exit 1
fi
echo "the generated types are up to date"
