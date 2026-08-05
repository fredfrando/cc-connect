#!/usr/bin/env bash
# Diagnose the shadow install: unit state, running binary, build info,
# startup log, management API. Exits non-zero if any check fails.
set -uo pipefail

BIN="${HOME}/.cc-connect/bin/cc-connect"
LOG="${HOME}/.cc-connect/logs/cc-connect.log"
CONFIG="${HOME}/.cc-connect/config.toml"
PASS=0
FAIL=0

check() { # check <label> <0|1>
  if [ "$2" -eq 0 ]; then
    echo "PASS  $1"
    PASS=$((PASS + 1))
  else
    echo "FAIL  $1"
    FAIL=$((FAIL + 1))
  fi
}

# 1. unit active
if systemctl --user is-active --quiet cc-connect; then
  check "unit cc-connect active" 0
else
  check "unit cc-connect active" 1
fi

# 2. running binary is the shadow path
PID="$(systemctl --user show cc-connect -p MainPID --value)"
CMDLINE="$(tr '\0' ' ' < "/proc/${PID}/cmdline" 2>/dev/null || true)"
case "$CMDLINE" in
  "${BIN}"*) check "MainPID ${PID} runs ${BIN}" 0 ;;
  "") check "MainPID ${PID} has no cmdline (process gone?)" 1 ;;
  *) check "MainPID ${PID} runs unexpected binary: ${CMDLINE}" 1 ;;
esac

# 3. embedded build info
if command -v go >/dev/null 2>&1 && [ -x "$BIN" ]; then
  INFO="$(go version -m "$BIN" 2>/dev/null | grep -o 'main\.version=[^ ]*' | head -1)"
  echo "info  embedded ${INFO:-version unknown}"
fi

# 4. startup log
if [ -f "$LOG" ]; then
  if grep -q 'cc-connect is running' "$LOG"; then
    check "log: daemon started" 0
  else
    check "log: daemon started" 1
  fi
  if grep -q 'telegram: connected' "$LOG"; then
    check "log: telegram connected" 0
  else
    check "log: telegram connected" 1
  fi
  grep 'telegram: registered bot commands' "$LOG" | tail -1 | sed 's/^/info  /'
else
  check "log exists: ${LOG}" 1
fi

# 5. management API (project name read from config; skip if not found)
if [ -f "${HOME}/.cc-connect/.mgmt-token" ]; then
  NAME="$(sed -n '/\[\[projects\]\]/{n;s/^name[[:space:]]*= *"\([^"]*\)".*/\1/p;}' "$CONFIG" 2>/dev/null | head -1)"
  if [ -n "$NAME" ]; then
    CODE="$(curl -s -o /dev/null -w '%{http_code}' \
      -H "Authorization: Bearer $(cat "${HOME}/.cc-connect/.mgmt-token")" \
      "http://localhost:9820/api/v1/projects/${NAME}/sessions")"
    if [ "$CODE" = "200" ]; then
      check "mgmt API project=${NAME} sessions → 200" 0
    else
      check "mgmt API project=${NAME} → HTTP ${CODE}" 1
    fi
  else
    echo "info  no project name found in ${CONFIG} — skipping mgmt API check"
  fi
else
  echo "info  no mgmt token at ${HOME}/.cc-connect/.mgmt-token — skipping mgmt API check"
fi

echo
echo "result: ${PASS} passed, ${FAIL} failed"
[ "$FAIL" -eq 0 ]
