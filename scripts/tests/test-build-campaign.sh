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
printf '%s\n' "$*" >> "$CURL_LOG"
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

# Accepted call style: -- followed by -F fields.
printf '{"perms":{"access":true}}' > "$DIR/meta.json"
PATH="$TMP/bin:$PATH" COOKIE="$COOKIE" \
  "$ROOT/scripts/build-campaign.sh" camp_test "flag test" -- -F name=x -F perm_access=1 >/dev/null
grep -q -- '-F perm_access=1' "$CURL_LOG" \
  || { echo "FAIL: -F flag after -- was not forwarded to curl"; exit 1; }

# Requested permission missing from meta.json must fail the script.
printf '{"perms":{"access":false}}' > "$DIR/meta.json"
if PATH="$TMP/bin:$PATH" COOKIE="$COOKIE" \
  "$ROOT/scripts/build-campaign.sh" camp_test "perm test" -F perm_access=1 >"$TMP/out"; then
  echo "FAIL: false perm passed silently"; exit 1
fi
grep -q 'PERMISSOES NAO APLICADAS: perm_access' "$TMP/out" \
  || { echo "FAIL: missing-perm message not printed"; cat "$TMP/out"; exit 1; }

echo "build-campaign.sh OK"
