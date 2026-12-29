#!/usr/bin/env bash
# install.sh installs Swarble, or updates it.
#
# On a Mac, run it as yourself: it installs the swarble command in
# ~/.local/bin, which runs Swarble as a background service of yours
# (swarble install) and sets it up in the terminal, if you like:
#
#   curl -fsSL https://raw.githubusercontent.com/swarble/swarble/main/install.sh | bash
#
# On a Linux server (Ubuntu, Debian, Fedora and the like), it installs it as a
# systemd service. Run it as root:
#
#   curl -fsSL https://raw.githubusercontent.com/swarble/swarble/main/install.sh | sudo bash -s -- --domain swarble.example.com
#
# With --domain, Swarble serves HTTPS at that name, with a certificate from
# Let's Encrypt: the name's DNS must point at this server, and ports 80 and
# 443 must be open. Without it, Swarble listens on 127.0.0.1:7700 only: reach
# it through an SSH tunnel (ssh -L 7700:localhost:7700 your-server), or put
# an HTTPS proxy of your own in front of it.
#
# It makes two users. swarble runs the server and owns its data, in
# /var/lib/swarble. swarble-agent runs the agents: it can read the agents'
# folders and write in their workspaces, and nothing else of Swarble's. It
# installs opencode for swarble-agent.
#
# Claude Code and Codex, the runners of Anthropic and OpenAI, are yours to
# add: with --with-claude and --with-codex, or when it asks, if you run it
# in a terminal. Run unattended without them, it leaves them out. You can
# add one later: run it again with its option, or install it yourself, as
# Settings → AI says. Swarble finds it without a restart.
#
# Options:
#   --domain NAME   serve HTTPS at NAME (on Linux)
#   --binary PATH   install this swarble binary, not the latest release
#   --version TAG   install this release, e.g. v0.1.0, not the latest
#   --with-claude   install Claude Code, Anthropic's agent tool, too
#   --with-codex    install Codex, OpenAI's agent tool, too
#
# Running it again updates Swarble and the runners it installed, and keeps
# the domain it serves; the data stays. After it, an admin can install a new
# release from Settings → Updates, through the swarble-update service it
# makes.
set -euo pipefail

REPO=swarble/swarble
DATA=/var/lib/swarble
AGENT_HOME=/var/lib/swarble-agent
BIN=/usr/local/bin/swarble
UNIT=/etc/systemd/system/swarble.service

domain=""
binary=""
version=""
with_claude=""
with_codex=""
while [ $# -gt 0 ]; do
  case "$1" in
    --domain)
      domain="$2"
      # A name: it goes in the service's unit.
      if ! printf '%s' "$domain" | grep -Eq '^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$'; then
        echo "install.sh: --domain $domain isn't a domain name" >&2
        exit 2
      fi
      shift 2
      ;;
    --binary) binary="$2"; shift 2 ;;
    --version) version="$2"; shift 2 ;;
    --with-claude) with_claude=1; shift ;;
    --with-codex) with_codex=1; shift ;;
    *) echo "install.sh: unknown option $1" >&2; exit 2 ;;
  esac
done

say() { printf '\n\033[1m%s\033[0m\n' "$*"; }
fail() { echo "install.sh: $*" >&2; exit 1; }

# wants says whether to install a runner, given its option ($1, 1 if
# given) and a question ($2): yes with its option; else, from a terminal,
# if the person answers yes; no, run unattended.
wants() {
  [ "$1" = 1 ] && return 0
  ( : < /dev/tty ) 2> /dev/null || return 1
  printf '\n%s [y/N] ' "$2" > /dev/tty
  read -r answer < /dev/tty || return 1
  case "$answer" in
    y | Y | yes | Yes | YES) return 0 ;;
  esac
  return 1
}

CLAUDE_QUESTION="Install Claude Code too, Anthropic's agent tool, for agents to run on?"
CODEX_QUESTION="Install Codex too, OpenAI's agent tool, for agents to run on?"

# runs_codex says whether the swarble at $1 runs agents on Codex: a release
# from before Codex has no -codex, and refuses a flag it doesn't know.
runs_codex() {
  help=$("$1" serve -h 2>&1) || true
  case "$help" in
    *"  -codex "*) return 0 ;;
  esac
  return 1
}

# updates_itself says whether the swarble at $1 installs a release when
# Swarble asks it to, for the swarble-update service: a release from before
# that has no update -request.
updates_itself() {
  help=$("$1" update -h 2>&1) || true
  case "$help" in
    *"  -request "*) return 0 ;;
  esac
  return 1
}

# download puts the release's swarble for this system ($1, e.g. darwin-arm64)
# at $2, or the binary --binary names.
download() {
  if [ -n "$binary" ]; then
    install -m 0755 "$binary" "$2"
    return
  fi
  tag="$version"
  if [ -z "$tag" ]; then
    # The latest release's tag, from where its download sends.
    latest=$(curl --proto '=https' --tlsv1.2 -fsSI -o /dev/null -w '%{redirect_url}' "https://github.com/$REPO/releases/latest/download/swarble-$1") ||
      fail "couldn't find the latest release of Swarble"
    tag=$(printf '%s' "$latest" | sed -n 's|.*/releases/download/\([^/]*\)/.*|\1|p')
    [ -n "$tag" ] || fail "couldn't find the latest release of Swarble"
  fi
  base="https://github.com/$REPO/releases/download/$tag"
  curl --proto '=https' --tlsv1.2 -fsSL "$base/swarble-$1" -o "$2" || fail "couldn't download $base/swarble-$1"
  case "$tag" in
    v0.1.0-rc.[1-6]) ;; # made before releases had SHA256SUMS and signed Mac programs
    *)
      # It is the one the release's SHA256SUMS lists, and on a Mac, signed by
      # Swarble's Developer ID.
      sums=$(curl --proto '=https' --tlsv1.2 -fsSL "$base/SHA256SUMS") || fail "couldn't download $base/SHA256SUMS"
      want=$(printf '%s\n' "$sums" | awk -v f="swarble-$1" '$2 == f || $2 == "*" f { print $1 }')
      [ -n "$want" ] || fail "release $tag's SHA256SUMS doesn't list swarble-$1"
      if command -v sha256sum > /dev/null; then got=$(sha256sum "$2" | cut -d' ' -f1); else got=$(shasum -a 256 "$2" | cut -d' ' -f1); fi
      [ "$got" = "$want" ] || fail "the swarble downloaded isn't the one release $tag's SHA256SUMS lists: try again"
      if [ "$(uname -s)" = Darwin ]; then
        codesign --verify --strict -R='anchor apple generic and identifier "swarble" and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = "6G7GLH94WF"' "$2" 2> /dev/null ||
          fail "the swarble downloaded from release $tag isn't signed by Swarble"
      fi
      ;;
  esac
  chmod 0755 "$2"
}

if [ "$(uname -s)" = Darwin ]; then
  [ "$(id -u)" != 0 ] || fail "on a Mac, run it as yourself, without sudo: Swarble runs as you"
  [ -z "$domain" ] || fail "--domain is for Linux servers: on a Mac, Swarble serves this computer"
  case "$(uname -m)" in
    arm64) arch=arm64 ;;
    x86_64) arch=amd64 ;;
    *) fail "there is no Swarble for $(uname -m) yet" ;;
  esac
  say "Downloading Swarble"
  tmp=$(mktemp -d)
  download "darwin-$arch" "$tmp/swarble"
  # Claude Code and Codex: yours to add, if they aren't here yet.
  if ! command -v claude > /dev/null && [ ! -x "$HOME/.local/bin/claude" ] && wants "$with_claude" "$CLAUDE_QUESTION"; then
    say "Installing Claude Code"
    curl -fsSL https://claude.ai/install.sh | bash ||
      echo "Claude Code didn't install: agents can't run on it until it does. Try again later."
  fi
  if ! runs_codex "$tmp/swarble"; then
    [ "$with_codex" != 1 ] || echo "This release of Swarble doesn't run Codex yet: Codex isn't installed."
  elif ! command -v codex > /dev/null && [ ! -x "$HOME/.local/bin/codex" ] && wants "$with_codex" "$CODEX_QUESTION"; then
    say "Installing Codex"
    curl -fsSL https://chatgpt.com/codex/install.sh | CODEX_NON_INTERACTIVE=1 sh ||
      echo "Codex didn't install: agents can't run on it until it does. Try again later."
  fi
  say "Installing the swarble command, and Swarble as a background service"
  # It may ask to set Swarble up: from the terminal, not from this script.
  if [ -r /dev/tty ]; then
    "$tmp/swarble" install < /dev/tty
  else
    "$tmp/swarble" install
  fi
  rm -rf "$tmp"
  exit 0
fi

[ "$(id -u)" = 0 ] || fail "run it as root, with sudo"
[ "$(uname -s)" = Linux ] || fail "it installs on macOS and Linux"
command -v systemctl > /dev/null || fail "it needs systemd"
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "there is no Swarble for $(uname -m) yet" ;;
esac

say "Installing what agents need: git, curl, setpriv, and the sandbox of Claude Code (bubblewrap, socat)"
if command -v apt-get > /dev/null; then
  DEBIAN_FRONTEND=noninteractive apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ca-certificates curl git util-linux bubblewrap socat > /dev/null
elif command -v dnf > /dev/null; then
  dnf install -y -q ca-certificates curl git util-linux bubblewrap socat
else
  echo "No apt-get or dnf here: install git, curl, util-linux (setpriv), bubblewrap and socat yourself."
fi
command -v setpriv > /dev/null || fail "setpriv (util-linux) is missing"

say "Making the users swarble and swarble-agent"
id swarble-agent > /dev/null 2>&1 ||
  useradd --system --create-home --home-dir "$AGENT_HOME" --shell /bin/bash swarble-agent
id swarble > /dev/null 2>&1 ||
  useradd --system --home-dir "$DATA" --shell /usr/sbin/nologin swarble
# Swarble reads and deletes what agents make, and finds the runners in their
# home: it is in their group.
usermod -aG swarble-agent swarble
chmod 0750 "$AGENT_HOME"

say "Making the data folder, $DATA"
# swarble-agent may pass through the data folder, read the agents' folders,
# and write in the workspaces and the company's files; the database, the
# keys and the company memory are swarble's alone (each run gets a copy of
# the memory in its workspace).
install -d -o swarble -g swarble-agent -m 0710 "$DATA"
install -d -o swarble -g swarble-agent -m 2750 "$DATA/agents"
install -d -o swarble -g swarble-agent -m 2770 "$DATA/workspaces"
install -d -o swarble -g swarble-agent -m 2770 "$DATA/files"
install -d -o swarble -g swarble -m 0700 "$DATA/memory"
# Where Swarble asks the swarble-update service to install a release.
install -d -o swarble -g swarble -m 0700 "$DATA/update"

say "Installing Swarble to $BIN"
tmp=$(mktemp)
download "linux-$arch" "$tmp"
install -m 0755 "$tmp" "$BIN"
rm -f "$tmp"

say "Installing opencode for swarble-agent"
as_agent() { runuser -u swarble-agent -- bash -c "cd ~ && $1"; }
as_agent 'curl -fsSL https://opencode.ai/v2/install | bash' ||
  echo "opencode didn't install: agents can't run on it until it does. Try again later."

# Claude Code and Codex: yours to add. One installed already is updated.
if [ -x "$AGENT_HOME/.local/bin/claude" ] || wants "$with_claude" "$CLAUDE_QUESTION"; then
  say "Installing Claude Code for swarble-agent"
  as_agent 'curl -fsSL https://claude.ai/install.sh | bash' ||
    echo "Claude Code didn't install: agents can't run on it until it does. Try again later."
fi
if ! runs_codex "$BIN"; then
  [ "$with_codex" != 1 ] || echo "This release of Swarble doesn't run Codex yet: Codex isn't installed."
elif [ -x "$AGENT_HOME/.local/bin/codex" ] || wants "$with_codex" "$CODEX_QUESTION"; then
  say "Installing Codex for swarble-agent"
  as_agent 'curl -fsSL https://chatgpt.com/codex/install.sh | CODEX_NON_INTERACTIVE=1 sh' ||
    echo "Codex didn't install: agents can't run on it until it does. Try again later."
fi

# Run again without --domain, it keeps the domain the service serves.
if [ -z "$domain" ] && [ -f "$UNIT" ]; then
  domain=$(sed -n 's/.* -domain \([^ ]*\).*/\1/p' "$UNIT" | head -n 1)
  [ -z "$domain" ] || echo "Swarble keeps serving $domain: --domain changes it."
fi
if [ -n "$domain" ]; then
  listen="-domain $domain"
  url="https://$domain"
else
  listen="-addr 127.0.0.1:7700"
  url="http://localhost:7700 (through an SSH tunnel: ssh -L 7700:localhost:7700 this-server)"
fi

# Where the runners are, for the service: Codex only for a swarble that
# runs it.
runners="-claude $AGENT_HOME/.local/bin/claude -opencode $AGENT_HOME/.opencode/bin/opencode"
if runs_codex "$BIN"; then
  runners="$runners -codex $AGENT_HOME/.local/bin/codex"
fi

say "Writing the service, $UNIT"
cat > "$UNIT" << EOF
[Unit]
Description=Swarble, an office where people and AI agents work together
After=network-online.target
Wants=network-online.target

[Service]
User=swarble
Group=swarble
ExecStart=$BIN serve -data $DATA -agent-user swarble-agent $runners $listen
Restart=on-failure
# New files are swarble's alone, unless Swarble says otherwise.
UMask=0027
# Ports 80 and 443 for HTTPS; starting agents as swarble-agent, and stopping
# them, which takes a signal to another user's process. Agents start with no
# capabilities at all: see runner.Account.
AmbientCapabilities=CAP_NET_BIND_SERVICE CAP_SETUID CAP_SETGID CAP_KILL
CapabilityBoundingSet=CAP_NET_BIND_SERVICE CAP_SETUID CAP_SETGID CAP_KILL
ProtectSystem=full
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
EOF

# The swarble-update service, for Settings → Updates: Swarble may not
# replace $BIN, so when it asks, by writing a file in $DATA/update, systemd
# runs this as root. It installs the latest release, and nothing else.
UPDATER=/etc/systemd/system/swarble-update
if updates_itself "$BIN"; then
  say "Writing the service that updates Swarble from Settings → Updates, $UPDATER.service"
  cat > "$UPDATER.path" << EOF
[Unit]
Description=Swarble's requests to install a new release, from Settings → Updates

[Path]
PathExists=$DATA/update/request

[Install]
WantedBy=paths.target
EOF
  cat > "$UPDATER.service" << EOF
[Unit]
Description=Install the latest release of Swarble, as an admin asked in Settings → Updates

[Service]
Type=oneshot
ExecStart=$BIN update -request $DATA/update
TimeoutStartSec=15min
ProtectSystem=strict
ReadWritePaths=$(dirname "$BIN") $DATA/update
ProtectHome=true
PrivateTmp=true
NoNewPrivileges=true
EOF
else
  # A release from before it: Swarble can't ask.
  systemctl disable --now swarble-update.path > /dev/null 2>&1 || true
  rm -f "$UPDATER.path" "$UPDATER.service"
fi
systemctl daemon-reload
systemctl enable swarble > /dev/null 2>&1
if [ -f "$UPDATER.path" ]; then
  systemctl enable --now swarble-update.path > /dev/null 2>&1
fi
systemctl restart swarble

say "Swarble is running at $url"
echo "Open it now and set it up: it asks for its setup code, which only this server has: sudo cat $DATA/setup-code"
echo "Or set it up here: sudo -u swarble $BIN setup -data $DATA"
echo "Its log: journalctl -u swarble -f (swarble logs -f). Back it up by copying $DATA."
for runner in claude codex; do
  [ -x "$AGENT_HOME/.local/bin/$runner" ] && continue
  [ $runner = codex ] && ! runs_codex "$BIN" && continue
  echo "To add $([ $runner = claude ] && echo 'Claude Code' || echo Codex) later, run this again with --with-$runner."
done
