#!/usr/bin/env bash
# Revert the shadow install: remove the drop-in override and restart,
# going back to the npm-installed cc-connect binary.
set -euo pipefail

UNIT_DIR="${HOME}/.config/systemd/user/cc-connect.service.d"
OVERRIDE="${UNIT_DIR}/override.conf"

if [ -f "$OVERRIDE" ]; then
  rm -f "$OVERRIDE"
  rmdir "$UNIT_DIR" 2>/dev/null || true
  echo "removed: ${OVERRIDE}"
else
  echo "info: no override at ${OVERRIDE} — nothing to remove"
fi

systemctl --user daemon-reload
systemctl --user restart cc-connect
echo "restarted — now running the npm binary (verify: systemctl --user cat cc-connect)"
