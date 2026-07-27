#!/usr/bin/env bash
#
# Build the app locally and deploy it to a VPS, then restart the systemd unit.
#
# Usage:
#   ./deploy/deploy.sh user@vps.example.com
#   VPS_TARGET=user@vps.example.com ./deploy/deploy.sh
#
# Common overrides (env):
#   GOARCH      target arch: amd64 (default) | arm64 | ...
#   REMOTE_DIR  deploy root on the host (default /opt/cmsrank)
#   SERVICE     systemd unit name (default cmsrank)
#   KEEP        releases to keep (default 3)
#   SSH_PORT    ssh port (default 22)
#   APP_USER    service user (default cmsrank)
#
# The ssh user must be able to run `sudo` non-interactively on the VPS
# (or just ssh in as root).
#
# Local-only install (build + install on THIS machine, no ssh):
#   LOCAL_INSTALL=1 ./deploy/deploy.sh
#
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

GOOS="${GOOS:-linux}"
GOARCH="${GOARCH:-amd64}"
REMOTE_DIR="${REMOTE_DIR:-/opt/cmsrank}"
SERVICE="${SERVICE:-cmsrank}"
KEEP="${KEEP:-3}"
SSH_PORT="${SSH_PORT:-22}"
APP_USER="${APP_USER:-cmsrank}"
APP_PORT="${APP_PORT:-8080}"   # must match ADDR in /etc/cmsrank.env on the VPS
VPS_TARGET="${VPS_TARGET:-}"

# Source persistent deploy config (gitignored) if present.
# Copy deploy/config.sh.example -> deploy/config.sh and edit.
if [[ -f "$DIR/config.sh" ]]; then
  # shellcheck source=/dev/null
  source "$DIR/config.sh"
fi

# A positional arg overrides the configured VPS_TARGET.
if [[ -n "${1:-}" ]]; then VPS_TARGET="$1"; fi

LOCAL_INSTALL="${LOCAL_INSTALL:-0}"
if [[ "$LOCAL_INSTALL" == "1" ]]; then VPS_TARGET=""; fi

if [[ -z "$VPS_TARGET" && "$LOCAL_INSTALL" != "1" ]]; then
  echo "usage: $0 user@host" >&2
  echo "       (or put VPS_TARGET in deploy/config.sh, or set LOCAL_INSTALL=1)" >&2
  exit 1
fi

stamp="$(date +%Y%m%d-%H%M%S)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

echo "==> building frontend"
(
  cd frontend
  if [[ ! -d node_modules ]]; then npm ci --no-audit --no-fund; fi
  npm run build
)

echo "==> building backend (${GOOS}/${GOARCH})"
(
  cd backend
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -o "$stage/cmsrank" .
)

# Stage a release: cmsrank binary + dist/.
mkdir -p "$stage/release/dist"
cp "$stage/cmsrank" "$stage/release/cmsrank"
cp -a frontend/dist/. "$stage/release/dist/"

# Installer script (runs as root on the target, via sudo).
cat > "$stage/install.sh" <<'INSTALL'
#!/bin/sh
set -e
STAMP="$1"; REMOTE_DIR="$2"; APP_USER="$3"; SERVICE="$4"; KEEP="$5"; SRC="$6"
install -d -o "$APP_USER" -g "$APP_USER" -m 755 "$REMOTE_DIR/releases"
rm -rf "$REMOTE_DIR/releases/$STAMP"
cp -a "$SRC" "$REMOTE_DIR/releases/$STAMP"
chown -R "$APP_USER:$APP_USER" "$REMOTE_DIR/releases/$STAMP"
ln -sfn "releases/$STAMP" "$REMOTE_DIR/current"
chown -h "$APP_USER:$APP_USER" "$REMOTE_DIR/current"
# Prune old releases beyond the last KEEP. Order by stamp name
# (YYYYMMDD-HHMMSS sorts chronologically), not mtime: cp -a preserves
# source timestamps so mtime ordering is unreliable.
ls -1d "$REMOTE_DIR/releases"/*/ 2>/dev/null | sort -r | tail -n +"$((KEEP+1))" | xargs -r rm -rf
systemctl restart "$SERVICE"
INSTALL

remote_tmp="cmsrank-stage-$stamp"

if [[ "$LOCAL_INSTALL" == "1" ]]; then
  echo "==> installing locally"
  cp -a "$stage/release" "/tmp/$remote_tmp"
  cp "$stage/install.sh" "/tmp/$remote.tmp.install.sh"
  sudo sh "/tmp/$remote.tmp.install.sh" "$stamp" "$REMOTE_DIR" "$APP_USER" "$SERVICE" "$KEEP" "/tmp/$remote_tmp"
  rm -rf "/tmp/$remote_tmp" "/tmp/$remote.tmp.install.sh"
else
  echo "==> uploading to $VPS_TARGET:/tmp/$remote_tmp"
  # tar over ssh — no rsync dependency, works anywhere ssh does.
  ssh -p "$SSH_PORT" "$VPS_TARGET" "rm -rf /tmp/$remote_tmp && install -d /tmp/$remote_tmp"
  (cd "$stage/release" && tar czf - .) \
    | ssh -p "$SSH_PORT" "$VPS_TARGET" "tar xzf - -C /tmp/$remote_tmp"
  scp -P "$SSH_PORT" -q "$stage/install.sh" "$VPS_TARGET:/tmp/$remote_tmp.install.sh"

  echo "==> installing on remote (sudo)"
  ssh -p "$SSH_PORT" "$VPS_TARGET" \
    "sudo sh /tmp/$remote_tmp.install.sh '$stamp' '$REMOTE_DIR' '$APP_USER' '$SERVICE' '$KEEP' '/tmp/$remote_tmp' && rm -f /tmp/$remote_tmp.install.sh"
  # Best-effort cleanup of the staged copy.
  ssh -p "$SSH_PORT" "$VPS_TARGET" "rm -rf /tmp/$remote_tmp" || true
fi

echo "==> health check"
check_url="http://127.0.0.1:${APP_PORT}/api/scoreboards"
if [[ "$LOCAL_INSTALL" == "1" ]]; then
  ok=""
  for i in $(seq 1 10); do curl -fsS "$check_url" >/dev/null 2>&1 && { ok=ok; break; }; sleep 1; done
else
  ok=$(ssh -p "$SSH_PORT" "$VPS_TARGET" \
    "for i in \$(seq 1 10); do curl -fsS $check_url >/dev/null 2>&1 && { echo ok; break; }; sleep 1; done")
fi
if [[ "$ok" == "ok" ]]; then
  echo "    service is up"
else
  echo "    WARNING: health check did not pass; check: journalctl -u $SERVICE -n 80" >&2
fi

echo "==> done. release: $stamp"