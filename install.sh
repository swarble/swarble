#!/usr/bin/env bash
# install.sh installs Swarble, or updates it.
#
# On a Mac, run it as yourself: it installs Claude Code if it isn't there,
# and the swarble command in ~/.local/bin, which runs Swarble as a
# background service of yours (swarble install) and sets it up in the
# terminal, if you like:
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
# installs Claude Code and opencode for swarble-agent.
#
# Options:
#   --domain NAME   serve HTTPS at NAME (on Linux)
#   --binary PATH   install this swarble binary, not the latest release
#   --version TAG   install this release, e.g. v0.1.0, not the latest
#
# Running it again updates Swarble and the runners; the data stays.
set -euo pipefail

REPO=swarble/swarble
DATA=/var/lib/swarble
AGENT_HOME=/var/lib/swarble-agent
BIN=/usr/local/bin/swarble
UNIT=/etc/systemd/system/swarble.service

domain=""
binary=""
version=""
while [ $# -gt 0 ]; do
  case "$1" in
    --domain) domain="$2"; shift 2 ;;
    --binary) binary="$2"; shift 2 ;;
    --version) version="$2"; shift 2 ;;
    *) echo "install.sh: unknown option $1" >&2; exit 2 ;;
  esac
done

say() { printf '\n\033[1m%s\033[0m\n' "$*"; }
fail() { echo "install.sh: $*" >&2; exit 1; }

# download puts the release's swarble for this system ($1, e.g. darwin-arm64)
# at $2, or the binary --binary names.
download() {
  if [ -n "$binary" ]; then
    install -m 0755 "$binary" "$2"
    return
  fi
  if [ -n "$version" ]; then
    url="https://github.com/$REPO/releases/download/$version/swarble-$1"
  else
    url="https://github.com/$REPO/releases/latest/download/swarble-$1"
  fi
  curl -fsSL "$url" -o "$2" || fail "couldn't download $url"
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
  if ! command -v claude > /dev/null && [ ! -x "$HOME/.local/bin/claude" ]; then
    say "Installing Claude Code, which agents run on"
    curl -fsSL https://claude.ai/install.sh | bash ||
      echo "Claude Code didn't install: agents can't run on it until it does. Try again later."
  fi
  say "Downloading Swarble"
  tmp=$(mktemp -d)
  download "darwin-$arch" "$tmp/swarble"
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

say "Installing Swarble to $BIN"
tmp=$(mktemp)
download "linux-$arch" "$tmp"
install -m 0755 "$tmp" "$BIN"
rm -f "$tmp"

say "Installing Claude Code and opencode for swarble-agent"
as_agent() { runuser -u swarble-agent -- bash -c "cd ~ && $1"; }
as_agent 'curl -fsSL https://claude.ai/install.sh | bash' ||
  echo "Claude Code didn't install: agents can't run on it until it does. Try again later."
as_agent 'curl -fsSL https://opencode.ai/v2/install | bash' ||
  echo "opencode didn't install: agents can't run on it until it does. Try again later."

if [ -n "$domain" ]; then
  listen="-domain $domain"
  url="https://$domain"
else
  listen="-addr 127.0.0.1:7700"
  url="http://localhost:7700 (through an SSH tunnel: ssh -L 7700:localhost:7700 this-server)"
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
ExecStart=$BIN serve -data $DATA -agent-user swarble-agent -claude $AGENT_HOME/.local/bin/claude -opencode $AGENT_HOME/.opencode/bin/opencode $listen
Restart=on-failure
# New files are swarble's alone, unless Swarble says otherwise.
UMask=0027
# Ports 80 and 443 for HTTPS, and starting agents as swarble-agent. Agents
# start with no capabilities at all: see runner.Account.
AmbientCapabilities=CAP_NET_BIND_SERVICE CAP_SETUID CAP_SETGID
CapabilityBoundingSet=CAP_NET_BIND_SERVICE CAP_SETUID CAP_SETGID
ProtectSystem=full
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable swarble > /dev/null 2>&1
systemctl restart swarble

say "Swarble is running at $url"
echo "Open it now and set it up: whoever opens a new Swarble first becomes its admin."
echo "Or set it up here: sudo -u swarble $BIN setup -data $DATA"
echo "Its log: journalctl -u swarble -f (swarble logs -f). Back it up by copying $DATA."
