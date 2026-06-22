#!/usr/bin/env bash
# Container smoke test — contracts/container-runtime.md AC-CT1/2/3
# Build image, verify static serve + /api/* proxy + X-Forwarded-* passthrough.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DASHBOARD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
IMAGE_NAME="agentkeeper-dashboard-smoke:local"
NETWORK_NAME="ak-dashboard-smoke-$$"

STUB_CUSTOM=""
STUB_DEFAULT=""
DASHBOARD_CUSTOM=""
DASHBOARD_DEFAULT=""
HOST_PORT_CUSTOM=""
HOST_PORT_DEFAULT=""

cleanup() {
  for c in "${DASHBOARD_CUSTOM}" "${DASHBOARD_DEFAULT}" "${STUB_CUSTOM}" "${STUB_DEFAULT}"; do
    [[ -n "${c}" ]] && docker rm -f "${c}" >/dev/null 2>&1 || true
  done
  docker network rm "${NETWORK_NAME}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

log() { printf '==> %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

if ! command -v docker >/dev/null 2>&1; then
  log "Docker CLI not found — skipping smoke test (PASS-with-caveat: Docker unavailable)"
  exit 0
fi

if ! docker info >/dev/null 2>&1; then
  log "Docker daemon not reachable — skipping smoke test (PASS-with-caveat: Docker unavailable)"
  exit 0
fi

pick_free_port() {
  python3 - <<'PY'
import socket
s = socket.socket()
s.bind(("", 0))
print(s.getsockname()[1])
s.close()
PY
}

start_header_echo_stub() {
  local name=$1
  local port=$2
  docker run -d --name "${name}" --network "${NETWORK_NAME}" \
    python:3-alpine python -c "
import json
from http.server import BaseHTTPRequestHandler, HTTPServer

class EchoHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        payload = {
            'path': self.path,
            'headers': {k: v for k, v in self.headers.items()},
        }
        body = json.dumps(payload).encode()
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass

HTTPServer(('0.0.0.0', ${port}), EchoHandler).serve_forever()
"
}

wait_for_http() {
  local url=$1
  local attempts=${2:-30}
  local i
  for ((i = 1; i <= attempts; i++)); do
    if curl -fsS "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

assert_header_passthrough() {
  local base_url=$1
  local response
  response="$(curl -fsS \
    -H 'X-Forwarded-For: 203.0.113.1' \
    -H 'X-Forwarded-Proto: https' \
    -H 'X-Forwarded-Host: dashboard.example.com' \
    -H 'X-Forwarded-Uri: /api/me' \
    "${base_url}/api/health")"

  echo "${response}" | python3 -c "
import json, sys
data = json.load(sys.stdin)
headers = {k.lower(): v for k, v in data['headers'].items()}
expected = {
    'x-forwarded-for': '203.0.113.1',
    'x-forwarded-proto': 'https',
    'x-forwarded-host': 'dashboard.example.com',
    'x-forwarded-uri': '/api/me',
}
for key, value in expected.items():
    actual = headers.get(key)
    if actual != value:
        raise SystemExit(f'header passthrough mismatch for {key}: expected {value!r}, got {actual!r}')
if not data['path'].startswith('/api/health'):
    raise SystemExit(f'unexpected proxied path: {data[\"path\"]!r} (expected /api/health — prefix must be preserved)')
print('header passthrough OK')
"
}

assert_proxied_to_stub() {
  local base_url=$1
  local expected_path_fragment=$2
  local response
  response="$(curl -fsS "${base_url}/api/${expected_path_fragment}")"
  echo "${response}" | python3 -c "
import json, sys
data = json.load(sys.stdin)
path = data.get('path', '')
if '${expected_path_fragment}' not in path:
    raise SystemExit(f'proxy path mismatch: {path!r}')
print('proxy target OK')
"
}

log "Building dashboard image from ${DASHBOARD_DIR}"
docker build -t "${IMAGE_NAME}" "${DASHBOARD_DIR}"

log "Creating isolated docker network ${NETWORK_NAME}"
docker network create "${NETWORK_NAME}" >/dev/null

# --- AC-CT1 / AC-CT2: custom DASHBOARD_API_URL ---
log "Starting custom-upstream echo stub on port 9999"
STUB_CUSTOM="ak-stub-custom-$$"
start_header_echo_stub "${STUB_CUSTOM}" 9999
sleep 2

HOST_PORT_CUSTOM="$(pick_free_port)"
DASHBOARD_CUSTOM="ak-dashboard-custom-$$"
log "Starting dashboard with DASHBOARD_API_URL=http://${STUB_CUSTOM}:9999 (host port ${HOST_PORT_CUSTOM})"
docker run -d --name "${DASHBOARD_CUSTOM}" --network "${NETWORK_NAME}" \
  -e "DASHBOARD_API_URL=http://${STUB_CUSTOM}:9999" \
  -p "${HOST_PORT_CUSTOM}:8080" \
  "${IMAGE_NAME}" >/dev/null

CUSTOM_BASE="http://127.0.0.1:${HOST_PORT_CUSTOM}"
wait_for_http "${CUSTOM_BASE}/" || fail "dashboard (custom upstream) did not become ready"

STATIC_BODY="$(curl -fsS "${CUSTOM_BASE}/")"
echo "${STATIC_BODY}" | grep -qi 'AgentKeeper Dashboard' || fail "static app not served at /"
log "Static app served at / (custom upstream run)"

assert_proxied_to_stub "${CUSTOM_BASE}" "ping-custom"
assert_header_passthrough "${CUSTOM_BASE}"
log "Custom DASHBOARD_API_URL proxy + header passthrough verified"

docker rm -f "${DASHBOARD_CUSTOM}" >/dev/null
DASHBOARD_CUSTOM=""

# --- AC-CT2 (default): unset DASHBOARD_API_URL → http://dashboard-api:8084 ---
log "Starting default-upstream echo stub as dashboard-api:8084"
STUB_DEFAULT="dashboard-api"
docker rm -f "${STUB_DEFAULT}" >/dev/null 2>&1 || true
start_header_echo_stub "${STUB_DEFAULT}" 8084
sleep 2

HOST_PORT_DEFAULT="$(pick_free_port)"
DASHBOARD_DEFAULT="ak-dashboard-default-$$"
log "Starting dashboard without DASHBOARD_API_URL (host port ${HOST_PORT_DEFAULT})"
docker run -d --name "${DASHBOARD_DEFAULT}" --network "${NETWORK_NAME}" \
  -p "${HOST_PORT_DEFAULT}:8080" \
  "${IMAGE_NAME}" >/dev/null

DEFAULT_BASE="http://127.0.0.1:${HOST_PORT_DEFAULT}"
wait_for_http "${DEFAULT_BASE}/" || fail "dashboard (default upstream) did not become ready"

assert_proxied_to_stub "${DEFAULT_BASE}" "ping-default"
log "Default upstream http://dashboard-api:8084 verified when DASHBOARD_API_URL unset"

log "All container smoke checks passed (AC-CT1/2/3)"
