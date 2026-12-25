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
COPY --from=build /out/tallylamp /usr/local/bin/tallylamp
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/tallylamp/
# Only /data, /media and /tmp are written, so the root filesystem can be read only.
ENV TALLYLAMP_LISTEN=":9292" TALLYLAMP_DATA="/data" TALLYLAMP_MEDIA="/media" HOME="/tmp" XDG_CACHE_HOME="/tmp"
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
