# syntax=docker/dockerfile:1

# Swarble in a container: the swarble command, with the web UI inside, and
# the runners to run agents on: Claude Code, Codex and opencode. The release
# workflow builds it from the code at each release, for amd64 and arm64, and
# pushes it to Docker Hub as swarblehq/swarble; compose.yaml runs that one.
#
#   docker compose up -d        (see compose.yaml)
#   make docker                 (builds it from this folder)
#
# Everything it keeps is in /home/swarble, a volume: Swarble's data folder
# (~/.swarble) and the runners' sign-ins. All three runners are in the image,
# so a new image brings new versions of them, and an API key added in
# Settings → AI is all an agent needs.

ARG GO_VERSION=1.25
ARG NODE_VERSION=22
# Where the swarble command comes from: release, the build of a release of
# Swarble, from GitHub (SWARBLE_VERSION names one, like v0.1.0; the latest
# by default); or source, built from this folder, to work on Swarble (make
# docker).
ARG SWARBLE_FROM=release

# A release's swarble. The latest is always fetched, so that building the
# image again finds a new one; a version named is fetched instead.
FROM alpine:3 AS swarble-release
ARG TARGETARCH
ARG SWARBLE_VERSION=latest
ADD --chmod=755 https://github.com/swarble/swarble/releases/latest/download/swarble-linux-${TARGETARCH} /latest/swarble
RUN if [ "$SWARBLE_VERSION" = latest ]; then mv /latest/swarble /swarble; \
    else wget -qO /swarble "https://github.com/swarble/swarble/releases/download/$SWARBLE_VERSION/swarble-linux-$TARGETARCH" && chmod 755 /swarble; fi \
    && /swarble version

# Or swarble built from this folder: first the web UI, which is the same for
# every platform, so it is built once, on the builder's own.
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Then the swarble command, for the image's platform, built on the
# builder's own. SQLite is pure Go: no cgo.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm AS swarble-source
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
# The version Swarble says it is, and compares with the latest release: the
# release it is built from, or after (v0.1.0-rc.3-2-g429c24e, as git describe
# says), unless VERSION says; dev without git.
ARG VERSION
RUN version="${VERSION:-$(git describe --tags --match 'v[0-9]*' 2>/dev/null || echo dev)}" \
    && echo "Swarble $version" \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags "-X main.version=$version" -o /swarble .

# The one SWARBLE_FROM picks.
FROM swarble-${SWARBLE_FROM} AS swarble

# What runs. Node.js is there for the browser's MCP server (npx); git for
# the code repositories; curl for the runners' installers; the rest for
# agents' commands.
FROM node:${NODE_VERSION}-bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git openssh-client python3 ripgrep tini \
    && rm -rf /var/lib/apt/lists/*
# Swarble. The runners come after it: a new release of Swarble brings their
# new versions too.
COPY --from=swarble /swarble /usr/local/bin/swarble

# Claude Code and Codex, the runners of Anthropic and OpenAI, where every
# user finds them, out of the volume. CLAUDE_VERSION and CODEX_VERSION pin a
# version.
ARG CLAUDE_VERSION=latest
ARG CODEX_VERSION=latest
RUN npm install --global --omit=dev --no-audit --no-fund \
        "@anthropic-ai/claude-code@$CLAUDE_VERSION" "@openai/codex@$CODEX_VERSION" \
    && npm cache clean --force && rm -rf /root/.npm \
    && claude --version && codex --version
# opencode 2, where every user finds it, out of the volume. Its installer
# puts it in the home folder of whoever runs it: here, one that passes.
# (npm has opencode 1 only, which Swarble's runs don't work with.)
ARG OPENCODE_VERSION=latest
RUN curl -fsSL https://opencode.ai/v2/install -o /tmp/opencode-install \
    && if [ "$OPENCODE_VERSION" = latest ]; then set --; else set -- --version "$OPENCODE_VERSION"; fi \
    && HOME=/tmp/opencode bash /tmp/opencode-install --no-modify-path "$@" \
    && mv /tmp/opencode/.opencode/bin/opencode /usr/local/bin/opencode \
    && rm -rf /tmp/opencode /tmp/opencode-install \
    && opencode --version

# Google Chrome, for agents allowed a browser: docker compose build
# --build-arg WITH_CHROME=true. Google makes it for amd64 only.
ARG WITH_CHROME=false
RUN if [ "$WITH_CHROME" = "true" ]; then \
        npx -y playwright install --with-deps chrome && rm -rf /var/lib/apt/lists/* /root/.npm; \
    fi


# Swarble, and the agents, run as swarble: a user of the container's own.
RUN useradd --create-home --shell /bin/bash swarble
USER swarble
WORKDIR /home/swarble
# SWARBLE_DOCKER makes Swarble show the runners' commands as docker compose
# exec commands. The runners update with the image, not by themselves. A
# runner left out of the image and installed with Install on Settings → AI
# goes in ~/.local/bin: it is on PATH after the image's, which come first.
# SWARBLE_IMAGE names the published image this is, swarblehq/swarble, which
# Settings → Updates says to pull; "" in one built elsewhere.
ARG SWARBLE_IMAGE=""
ENV HOME=/home/swarble \
    PATH=$PATH:/home/swarble/.local/bin \
    SWARBLE_DOCKER=1 \
    SWARBLE_IMAGE=$SWARBLE_IMAGE \
    DISABLE_AUTOUPDATER=1 \
    OPENCODE_DISABLE_AUTOUPDATE=true
VOLUME ["/home/swarble"]
EXPOSE 7700

# tini forwards Ctrl-C and docker stop to Swarble, and reaps the processes
# agents leave behind.
ENTRYPOINT ["tini", "--", "swarble"]
CMD ["serve", "-addr", "0.0.0.0:7700"]
