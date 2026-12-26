# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM node:24-trixie-slim AS web
WORKDIR /src
COPY web/ web/
# The server embeds web/dist, so it must hold at least the placeholder even
# when there is no web app to build.
RUN --mount=type=cache,target=/root/.npm \
    mkdir -p web/dist && touch web/dist/.keep \
    && if [ -f web/package.json ]; then cd web && npm ci --no-audit --no-fund && npm run build; fi

FROM --platform=$BUILDPLATFORM golang:1.27-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist web/dist
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN test -d cmd/tallylamp || { echo "cmd/tallylamp is not in this tree" >&2; exit 1; }
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/tallylamp ./cmd/tallylamp

# The recognizer that names the language spoken in a few seconds of a film: hear/, on whisper.cpp.
# Built here for the target's kind of processor, without emulating one.
FROM --platform=$BUILDPLATFORM debian:trixie-slim AS hear
ARG TARGETARCH
ARG BUILDARCH
ARG WHISPER=96ec4d9823e9d0211944172da35f9f29134af990
ARG JOBS=8
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates cmake make g++ \
      $(test "$TARGETARCH" = "$BUILDARCH" || { test "$TARGETARCH" = arm64 && echo g++-aarch64-linux-gnu || echo g++-x86-64-linux-gnu; }) \
 && rm -rf /var/lib/apt/lists/*
# whisper.cpp v1.9.6 (MIT).
ADD --checksum=sha256:4d46e659151f31535b3947e322a58b0c604d3cbe93dfb284294e989a19d25ad7 \
    https://github.com/ggml-org/whisper.cpp/archive/${WHISPER}.tar.gz /tmp/whisper.tar.gz
COPY hear/ /hear/
RUN mkdir /whisper && tar -xzf /tmp/whisper.tar.gz -C /whisper --strip-components=1 \
 && if [ "$TARGETARCH" != "$BUILDARCH" ]; then \
      case "$TARGETARCH" in arm64) cpu=aarch64 ;; *) cpu=x86_64 ;; esac; \
      cross="-DCMAKE_SYSTEM_NAME=Linux -DCMAKE_SYSTEM_PROCESSOR=$cpu -DCMAKE_C_COMPILER=$cpu-linux-gnu-gcc -DCMAKE_CXX_COMPILER=$cpu-linux-gnu-g++"; \
    fi \
 && cmake -S /hear -B /build -DWHISPER_SOURCE_DIR=/whisper $cross \
 && cmake --build /build --target hear --parallel "$JOBS" \
 && install -D /build/hear /out/hear

# What both the server and the demo provider run on. ffmpeg converts what a screen
# cannot play; the VA drivers let an AMD or Intel graphics chip do that work
# (Debian has Intel's driver for amd64 only).
FROM debian:trixie-slim AS base
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl ffmpeg mesa-va-drivers tzdata vainfo \
      $(test "$(dpkg --print-architecture)" = amd64 && echo intel-media-va-driver) \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 --user-group --no-create-home --home-dir /nonexistent tallylamp \
 && install -d -o tallylamp -g tallylamp /data /media

# The synthetic provider, to try Tallylamp without a subscription
# (deploy/compose.demo.yml). Not part of the released image.
FROM build AS demo-build
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/fakepanel ./cmd/fakepanel

FROM base AS demo-panel
COPY --from=demo-build /out/fakepanel /usr/local/bin/fakepanel
ENV HOME="/tmp"
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/fakepanel"]

FROM base
LABEL org.opencontainers.image.source="https://github.com/Exploitacious/tallylamp" \
      org.opencontainers.image.description="A house TV for a one-stream IPTV line"
# What the server listens and looks with at night: tesseract reads words burned into the picture (Apache 2.0),
# hear names the language spoken, with OpenAI's Whisper "base" model (MIT), about 60 MB.
# The model's directory is made here: ADD would give one it makes the mode of the file.
RUN apt-get update \
 && apt-get install -y --no-install-recommends tesseract-ocr tesseract-ocr-eng \
 && rm -rf /var/lib/apt/lists/* \
 && install -d -m 755 /usr/share/tallylamp
ADD --checksum=sha256:422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898 --chmod=444 \
    https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-base-q5_1.bin \
    /usr/share/tallylamp/ggml-base-q5_1.bin
COPY --from=hear /out/hear /usr/local/bin/hear
COPY --from=build /out/tallylamp /usr/local/bin/tallylamp
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/tallylamp/
# Only /data, /media and /tmp are written, so the root filesystem can be read only.
ENV TALLYLAMP_LISTEN=":9292" TALLYLAMP_DATA="/data" TALLYLAMP_MEDIA="/media" HOME="/tmp" XDG_CACHE_HOME="/tmp" \
    TALLYLAMP_HEAR="/usr/local/bin/hear" TALLYLAMP_HEAR_MODEL="/usr/share/tallylamp/ggml-base-q5_1.bin" \
    TALLYLAMP_TESSERACT="/usr/bin/tesseract"
VOLUME ["/data", "/media"]
USER 10001:10001
EXPOSE 9292
# The base path can come from TALLYLAMP_BASE_PATH or from the path of TALLYLAMP_PUBLIC_URL.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 CMD \
    p="${TALLYLAMP_BASE_PATH:-}"; u="${TALLYLAMP_PUBLIC_URL#*://}"; \
    if [ -z "$p" ]; then case "$u" in */*) p="${u#*/}";; esac; fi; \
    p="${p#/}"; p="${p%/}"; \
    curl -fsS -o /dev/null "http://127.0.0.1:${TALLYLAMP_LISTEN##*:}${p:+/$p}/api/health" || exit 1
ENTRYPOINT ["/usr/local/bin/tallylamp"]
