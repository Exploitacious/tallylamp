#!/usr/bin/env bash
# Cut the one font file the app ships from Archivo's variable source.
#   scripts/font.sh /path/to/Archivo[wdth,wght].ttf
# Needs fonttools and brotli (pip install fonttools brotli). The source is under the OFL:
# https://github.com/Omnibus-Type/Archivo. The weight axis is cut to what we set (400 to 700);
# the width axis is kept whole. Budget: 90 KB (docs/PERFORMANCE.md).
set -euo pipefail
src=${1:?path to the Archivo variable ttf}
out="$(cd "$(dirname "$0")/.." && pwd)/src/assets/archivo.woff2"
tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
latin="U+0020-007E,U+00A0-00FF,U+0131,U+0152-0153,U+02C6,U+02DA,U+02DC,U+2013-2014,U+2018-201A,U+201C-201E,U+2020-2022,U+2026,U+2030,U+2032-2033,U+2039-203A,U+20AC,U+2122,U+2212"
ext="U+0100-0107,U+010A-0113,U+0116-011B,U+011E-011F,U+0122-0123,U+0126-0127,U+012A-012B,U+012E-0131,U+0136-0137,U+0139-013E,U+0141-0148,U+014C-014D,U+0150-0151,U+0154-0161,U+0164-0165,U+016A-016B,U+016E-0173,U+0178-017E,U+0218-021B,U+1E9E"
fonttools varLib.instancer "$src" wght=400:700 -o "$tmp/a.ttf" -q
pyftsubset "$tmp/a.ttf" --unicodes="$latin,$ext" --layout-features='kern,locl,tnum' \
  --flavor=woff2 --no-hinting --desubroutinize --output-file="$out"
ls -l "$out"
