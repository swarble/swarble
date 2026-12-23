# syntax=docker/dockerfile:1

# Swarble in a container: the swarble command, with the web UI and the agent
# templates inside, and Claude Code and opencode to run agents on.
#
#   docker compose up -d        (see compose.yaml)
#
# Everything it keeps is in /home/swarble, a volume: Swarble's data folder
# (~/.swarble) and the runners' sign-ins. The runners themselves are in the
# image, so a new image brings new versions of them.

ARG GO_VERSION=1.25
ARG NODE_VERSION=22

# The web UI.
FROM node:${NODE_VERSION}-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# The swarble command. SQLite is pure Go: no cgo.
FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=${VERSION}" -o /out/swarble .

# What runs. Node.js is there for the runners, and for the browser's MCP
# server (npx); git for the code repositories; the rest for agents' commands.
FROM node:${NODE_VERSION}-bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git openssh-client python3 ripgrep tini \
    && rm -rf /var/lib/apt/lists/*

# The runners, where every user finds them, out of the volume.
ARG CLAUDE_CODE_VERSION=latest
ARG OPENCODE_VERSION=latest
RUN npm install -g --no-audit --no-fund @anthropic-ai/claude-code@${CLAUDE_CODE_VERSION} opencode-ai@${OPENCODE_VERSION} \
    && npm cache clean --force

# Google Chrome, for agents allowed a browser: docker compose build
# --build-arg WITH_CHROME=true. Google makes it for amd64 only.
ARG WITH_CHROME=false
RUN if [ "$WITH_CHROME" = "true" ]; then \
        npx -y playwright install --with-deps chrome && rm -rf /var/lib/apt/lists/* /root/.npm; \
    fi

COPY --from=build /out/swarble /usr/local/bin/swarble

# Swarble, and the agents, run as swarble: a user of the container's own.
RUN useradd --create-home --shell /bin/bash swarble
USER swarble
WORKDIR /home/swarble
# SWARBLE_DOCKER makes Swarble show the runners' commands as docker compose
# exec commands. The runners update with the image, not by themselves.
ENV HOME=/home/swarble \
    SWARBLE_DOCKER=1 \
    DISABLE_AUTOUPDATER=1 \
    OPENCODE_DISABLE_AUTOUPDATE=true
VOLUME ["/home/swarble"]
EXPOSE 7700

# tini forwards Ctrl-C and docker stop to Swarble, and reaps the processes
# agents leave behind.
ENTRYPOINT ["tini", "--", "swarble"]
CMD ["serve", "-addr", "0.0.0.0:7700"]
