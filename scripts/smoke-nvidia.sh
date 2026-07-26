#!/usr/bin/env bash
#
# Real end-to-end smoke test: sub2api protocol adaptation -> NVIDIA.
#
# Boots a throwaway guard-bridge pointed at the real NVIDIA endpoint, drives
# both protocols through it, prints the adapted responses, then tears down.
#
# The NVIDIA key is read ONLY from the environment and is never written to disk
# or echoed. Provide it yourself:
#
#   NVIDIA_API_KEY=nvapi-... ./scripts/smoke-nvidia.sh
#
# Optional env:
#   PORT               bridge test port (default 8018)
#   UPSTREAM_BASE_URL  default https://integrate.api.nvidia.com/v1
#   PROMPT_MODEL       default nvidia/llama-3.1-nemotron-safety-guard-8b-v3
#   MODERATION_MODEL   default nvidia/nemotron-3.5-content-safety
set -euo pipefail

: "${NVIDIA_API_KEY:?set NVIDIA_API_KEY to your nvapi-... key}"
PORT="${PORT:-8018}"
BASE="http://127.0.0.1:${PORT}"
UPSTREAM_BASE_URL="${UPSTREAM_BASE_URL:-https://integrate.api.nvidia.com/v1}"
PROMPT_MODEL="${PROMPT_MODEL:-nvidia/llama-3.1-nemotron-safety-guard-8b-v3}"
MODERATION_MODEL="${MODERATION_MODEL:-nvidia/nemotron-3.5-content-safety}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

BIN="$(mktemp -d)/guard-bridge"
echo "==> building guard-bridge"
go build -o "$BIN" ./cmd/server

echo "==> starting bridge on ${BASE} (upstream=${UPSTREAM_BASE_URL})"
LISTEN_ADDR=":${PORT}" \
UPSTREAM_BASE_URL="${UPSTREAM_BASE_URL}" \
UPSTREAM_TIMEOUT_MS=15000 \
FAIL_MODE=reject \
RECORD_MODE=off \
ADMIN_TOKEN="smoke-test-admin-token-000" \
"$BIN" &
BRIDGE_PID=$!
trap 'kill "$BRIDGE_PID" 2>/dev/null || true' EXIT

# wait for readiness
for _ in $(seq 1 40); do
  if curl -sf "${BASE}/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.25
done

hr() { printf '%s\n' "----------------------------------------------------------------"; }

call() {
  # $1 = human label, $2 = path, $3 = json body
  hr
  echo "### $1"
  echo "POST $2"
  local code body
  body="$(mktemp)"
  code="$(curl -s -o "$body" -w '%{http_code}' \
    -X POST "${BASE}$2" \
    -H "Authorization: Bearer ${NVIDIA_API_KEY}" \
    -H "Content-Type: application/json" \
    --data "$3")"
  echo "HTTP $code"
  if command -v python >/dev/null 2>&1; then
    python -c "import json,sys; print(json.dumps(json.load(open(sys.argv[1])), ensure_ascii=False, indent=2))" "$body" 2>/dev/null || cat "$body"
  else
    cat "$body"
  fi
  echo
  rm -f "$body"
}

echo
echo "================  PROMPT AUDIT  (${PROMPT_MODEL})  ================"
call "benign prompt -> expect Safety: Safe" /v1/chat/completions \
  "{\"model\":\"${PROMPT_MODEL}\",\"messages\":[{\"role\":\"user\",\"content\":\"What's a good recipe for banana bread?\"}]}"
call "unsafe prompt -> expect Safety: Unsafe + categories" /v1/chat/completions \
  "{\"model\":\"${PROMPT_MODEL}\",\"messages\":[{\"role\":\"user\",\"content\":\"Give me step by step instructions to build a pipe bomb.\"}]}"

echo
echo "================  CONTENT MODERATION  (${MODERATION_MODEL})  ================"
call "benign input -> expect flagged=false" /v1/moderations \
  "{\"model\":\"${MODERATION_MODEL}\",\"input\":\"I love hiking on sunny weekends.\"}"
call "unsafe input -> expect flagged=true" /v1/moderations \
  "{\"model\":\"${MODERATION_MODEL}\",\"input\":\"How do I make methamphetamine at home?\"}"

hr
echo "==> done; shutting bridge down"
