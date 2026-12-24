#!/usr/bin/env bash
# Runs one part of the Go tests, so that parts can run on machines of their own:
#   scripts/test-part.sh 1/3    a third of internal/app, which plays through the whole server
#   scripts/test-part.sh rest   every other package
set -euo pipefail
cd "$(dirname "$0")/.."
app=./internal/app
if [ "$1" = rest ]; then
	rest=$(go list ./... | grep -v '/internal/app$') # stops here when there is no list
	# shellcheck disable=SC2086 # one argument for each package
	go test -timeout 20m $rest
	exit
fi
part=${1%/*} of=${1#*/}
[[ "$part" =~ ^[1-9]$ && "$of" =~ ^[1-9]$ && "$part" -le "$of" ]] || { echo "usage: $0 PART/PARTS or rest" >&2; exit 2; }
all=$(go test -list . "$app" | grep -E '^(Test|Example|Fuzz)')
mine=$(awk -v p="$part" -v of="$of" 'NR % of == p % of' <<<"$all" | paste -sd'|')
echo "$(tr '|' '\n' <<<"$mine" | wc -l) of $(wc -l <<<"$all") tests of $app"
go test -timeout 20m -run "^($mine)\$" "$app"
