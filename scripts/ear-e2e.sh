#!/usr/bin/env bash
# Checks the ear end to end with a built image: the house reads and listens to films through its
# own line, with the image's ffmpeg, hear and tesseract. The speech is made offline by espeak-ng
# and the test runs without a network.
#
#   scripts/ear-e2e.sh [IMAGE]      the image to check; default tallylamp:ear
set -euo pipefail
image=${1:-tallylamp:ear}
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "${work:?}"' EXIT
chmod 755 "$work"

CGO_ENABLED=0 go test -c -o "$work/app.test" ./internal/app
cp scripts/ear-films.sh "$work/"
docker build -q -t tallylamp-ear-e2e -f - "$work" >/dev/null <<DOCKERFILE
FROM $image
USER root
RUN apt-get update && apt-get install -y --no-install-recommends espeak-ng fonts-dejavu-core && rm -rf /var/lib/apt/lists/*
USER 10001:10001
DOCKERFILE
# The film store keeps 1.5 GB of its disk free, so /tmp is larger than what is written to it.
docker run --rm ${CPUS:+--cpuset-cpus "$CPUS"} --network none --read-only --tmpfs /tmp:size=4g --cap-drop ALL --security-opt no-new-privileges \
	-v "$work:/e2e:ro" --entrypoint /bin/sh tallylamp-ear-e2e -c \
	'cd /tmp && sh /e2e/ear-films.sh /tmp/films || exit 1
TALLYLAMP_EAR_E2E=/tmp/films /e2e/app.test -test.run "^TestTheEarWithTheRealRecognizers$" -test.v >/tmp/log 2>&1
status=$?
grep -v "^time=" /tmp/log # the server'"'"'s own log
ls -l /tmp/films/*.mkv
exit $status'
