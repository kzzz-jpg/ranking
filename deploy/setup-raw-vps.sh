#!/usr/bin/env bash
#
# One-shot VPS setup for the /raw origin-isolation (security fix B).
#
# Run on your workstation (it SSHes into the VPS):
#   bash deploy/setup-raw-vps.sh
#
# What it does on the VPS (kzzz@192.168.68.58):
#   1. backs up /etc/cloudflared/config.yml and /etc/cmsrank.env
#   2. adds a raw.rank.kzzz.idv.tw ingress -> 127.0.0.1:8400 (same backend)
#   3. validates the ingress config
#   4. appends BASE_URL / RAW_BASE_URL to /etc/cmsrank.env (if absent)
#   5. creates the DNS CNAME for raw.rank.kzzz.idv.tw via cloudflared
#   6. restarts cloudflared
#
# After this, run:  ./deploy/deploy.sh   (builds + deploys the new code)
#
set -euo pipefail

VPS_TARGET="${VPS_TARGET:-kzzz@192.168.68.58}"
TUNNEL_ID="0816b6d3-7286-4f27-b947-0de20b6b4cd2"
RAW_HOST="raw.kzzz.idv.tw"

echo "==> configuring VPS $VPS_TARGET"
ssh -o ConnectTimeout=10 "$VPS_TARGET" 'bash -s' <<REMOTE
set -e
ts=\$(date +%s)
echo "  backing up config + env"
sudo cp /etc/cloudflared/config.yml /etc/cloudflared/config.yml.bak.\$ts
sudo cp /etc/cmsrank.env /etc/cmsrank.env.bak.\$ts

echo "  writing cloudflared ingress (adding $RAW_HOST)"
sudo tee /etc/cloudflared/config.yml > /dev/null <<'CFG'
tunnel: $TUNNEL_ID
credentials-file: /etc/cloudflared/$TUNNEL_ID.json

ingress:
  - hostname: kzzz.idv.tw
    service: http://localhost:8080
  - hostname: rank.kzzz.idv.tw
    service: http://127.0.0.1:8400
  - hostname: raw.rank.kzzz.idv.tw
    service: http://127.0.0.1:8400
  - service: http_status:404
CFG

echo "  validating ingress"
sudo cloudflared tunnel --config /etc/cloudflared/config.yml ingress validate

echo "  adding BASE_URL / RAW_BASE_URL to /etc/cmsrank.env (if absent)"
if ! grep -q '^RAW_BASE_URL=' /etc/cmsrank.env; then
  sudo tee -a /etc/cmsrank.env > /dev/null <<'ENV'
BASE_URL=https://rank.kzzz.idv.tw
RAW_BASE_URL=https://raw.rank.kzzz.idv.tw
ENV
  echo "    added"
else
  echo "    already present, skipped"
fi

echo "  creating DNS CNAME for $RAW_HOST"
cloudflared tunnel route dns $TUNNEL_ID $RAW_HOST

echo "  restarting cloudflared"
sudo systemctl restart cloudflared

echo "==> VPS infra done"
REMOTE

echo
echo "Next: deploy the new code with:  ./deploy/deploy.sh"