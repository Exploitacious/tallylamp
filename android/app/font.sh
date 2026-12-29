#!/usr/bin/env bash
# The typeface of the app, from the one the web app has (web/scripts/font.sh says how that was cut): the same outlines and axes, as the TTF that Android
# reads. Needs fonttools and brotli: pip install fonttools brotli.
set -euo pipefail
cd "$(dirname "$0")"
python3 - ../../web/src/assets/archivo.woff2 src/main/res/font/archivo.ttf <<'PY'
import sys
from fontTools.ttLib import TTFont
font = TTFont(sys.argv[1])
font.flavor = None
font.save(sys.argv[2])
PY
