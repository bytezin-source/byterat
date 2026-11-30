#!/usr/bin/env bash
# Regression for P-P01: extra curl form fields must survive a leading `--`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
TMP="$(mktemp -d)"
ID="test-build-campaign-$$"
DIR="$ROOT/server/builds/$ID"
COOKIE="$TMP/cookie"
CURL_LOG="$TMP/curl.log"
mkdir -p "$TMP/bin" "$DIR"
printf 'session=test\n' > "$COOKIE"
: > "$CURL_LOG"
export CURL_LOG FIXTURE_ID="$ID"

cat > "$TMP/bin/curl" <<'FAKE'
#!/usr/bin/env bash
printf 'ARGV: %s\n' "$*" >> "$CURL_LOG"
# A bare `--` must have been stripped: curl would treat the next -F as a URL.
for a in "$@"; do
  if [ "$a" = "--" ]; then echo "BARE--" >> "$CURL_LOG"; exit 1; fi
done
# The URL must stay the last argument.
last="${*: -1}"
case "$last" in
  */api/build|*/api/build/status*) ;;
  *) echo "BADLAST: $last" >> "$CURL_LOG"; exit 1 ;;
esac
case " $* " in
  *"/api/build "*) printf '{"id":"%s"}' "$FIXTURE_ID" ;;
  *"/api/build/status"*) printf '{"status":"done"}' ;;
  *) printf '{"ok":true}' ;;
esac
FAKE
chmod +x "$TMP/bin/curl"

cleanup() { rm -rf "$TMP" "$DIR"; }
trap cleanup EXIT

printf '{"zip_header_spoof":{"enabled":false}}' > "$DIR/main.report.json"
printf '{"perms":{"access":true}}' > "$DIR/meta.json"

run_build() {
  PATH="$TMP/bin:$PATH" COOKIE="$COOKIE" \
    "$ROOT/scripts/build-campaign.sh" camp_test "$1" "${@:2}"
}

# Accepted call style: -- followed by -F fields.
run_build "flag test" -- -F name=x -F perm_access=1 >/dev/null
grep -q -- '-F perm_access=1' "$CURL_LOG" \
  || { echo "FAIL: -F flag after -- was not forwarded to curl"; exit 1; }
grep -q 'BARE--' "$CURL_LOG" && { echo "FAIL: bare -- reached curl"; exit 1; }

# Attached curl form (-Fname=value) must be recognised by the permission check.
printf '{"perms":{"access":false}}' > "$DIR/meta.json"
if run_build "attached" -Fperm_access=1 >"$TMP/out"; then
  echo "FAIL: attached -F false perm passed silently"; exit 1
fi
grep -q 'PERMISSOES NAO APLICADAS: perm_access' "$TMP/out" \
  || { echo "FAIL: attached -F perm not checked"; cat "$TMP/out"; exit 1; }

# --form is the long form of -F and must pass the same assertion.
if run_build "form" --form perm_access=1 >"$TMP/out"; then
  echo "FAIL: --form false perm passed silently"; exit 1
fi
grep -q 'PERMISSOES NAO APLICADAS: perm_access' "$TMP/out" \
  || { echo "FAIL: --form perm not checked"; cat "$TMP/out"; exit 1; }

# Requested permission missing from meta.json must fail the script.
printf '{"perms":{"access":false}}' > "$DIR/meta.json"
if run_build "perm test" -F perm_access=1 >"$TMP/out"; then
  echo "FAIL: false perm passed silently"; exit 1
fi
grep -q 'PERMISSOES NAO APLICADAS: perm_access' "$TMP/out" \
  || { echo "FAIL: missing-perm message not printed"; cat "$TMP/out"; exit 1; }

# A "done" build without main.report.json is not a success.
printf '{"perms":{"access":true}}' > "$DIR/meta.json"
rm -f "$DIR/main.report.json"
if run_build "no report" >"$TMP/out"; then
  echo "FAIL: build without report passed"; exit 1
fi
grep -q 'main.report.json missing' "$TMP/out" \
  || { echo "FAIL: missing-report message not printed"; cat "$TMP/out"; exit 1; }

# Spoof must be off (Play Protect).
printf '{"zip_header_spoof":{"enabled":true}}' > "$DIR/main.report.json"
if run_build "spoof on" >"$TMP/out"; then
  echo "FAIL: enabled spoof passed"; exit 1
fi
grep -q 'ZIP header spoof diverge' "$TMP/out" \
  || { echo "FAIL: spoof message not printed"; cat "$TMP/out"; exit 1; }

echo "build-campaign.sh OK"
