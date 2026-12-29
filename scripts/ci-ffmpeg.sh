#!/usr/bin/env bash
# Installs ffmpeg on a test machine at GitHub, as root. The package mirror there is at times so slow that a job never comes to
# its tests: after two minutes the next try goes on from Ubuntu's own, with what is here already.
set -euo pipefail
get() { timeout "${TRY:-120}" apt-get -o Acquire::Retries=4 -o Acquire::http::Timeout=20 "$@"; }
for _ in 1 2 3; do
	if get update && get install -y --no-install-recommends --download-only ffmpeg; then break; fi
	grep -rl azure.archive.ubuntu.com /etc/apt | xargs -r sed -i 's/azure\.archive\.ubuntu\.com/archive.ubuntu.com/g'
done
apt-get install -y --no-install-recommends ffmpeg
