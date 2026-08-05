#!/usr/bin/env bash
# Shadow-install: point the cc-connect systemd unit at the fork binary
# via a drop-in override. The npm package is left untouched.
set -euo pipefail

UNIT_DIR="${HOME}/.config/systemd/user/cc-connect.service.d"
OVERRIDE="${UNIT_DIR}/override.conf"
BIN="${HOME}/.cc-connect/bin/cc-connect"

[ -x "$BIN" ] || { echo "error: ${BIN} missing — run 01-build.sh first" >&2; exit 1; }

mkdir -p "$UNIT_DIR"
cat > "$OVERRIDE" <<EOF
[Service]
# Shadow install: run the omp-native fork build instead of the npm binary.
ExecStart=
ExecStart=${BIN}
EOF

systemctl --user daemon-reload
systemctl --user restart cc-connect

echo "installed: ${OVERRIDE} -> ${BIN}"
