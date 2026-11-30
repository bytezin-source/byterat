#!/usr/bin/env bash
# Helpers shared with scripts/tests/test-dev-server.sh.

# The pid file survives reboots/crashes; only a live panel-server counts.
pid_is_panel() {
  local pid="${1:-}"
  [ -n "$pid" ] || return 1
  kill -0 "$pid" 2>/dev/null || return 1
  ps -p "$pid" -o args= 2>/dev/null | grep -q '[p]anel-server'
}

# A stale server already answering on the port would be reused silently.
port_busy() {
  local base="${1:?base}"
  curl -s -o /dev/null --max-time 1 "$base/"
}
