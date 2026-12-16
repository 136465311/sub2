#!/usr/bin/env bash
set -u
BASE=/opt/sub2-runtime
printf '%s\n' 'BLUEGREEN_VERIFICATION' "timestamp=$(date -Is)" 'changed_symbol=bluegreen deployment state, Caddy reverse_proxy upstream, sub2api-green container'
printf '%s\n' 'BASELINE:'
printf '%s\n' 'caddy_sha=15e1fcb1db9093081b6fc9569db40ebf22c2d7604bd2eb4f5d21102d2525027 /etc/caddy/Caddyfile'
printf '%s\n' 'compose_sha=e2160450e26238be3a9ae2ebb85a72f0210bc5c13b67dba895184cc33f90b19 /opt/sub2-runtime/compose.yml'
printf '%s\n' 'override_sha=3f9059ebb255153a8e2a4b4489a49afb97ceb273cb1be3d1fdd9995487190e3d /opt/sub2-runtime/compose.override.yml'
curl --fail --silent --show-error --max-time 10 -o /dev/null -w 'blue_health=%{http_code}\n' http://127.0.0.1:8080/health || true
docker ps --format 'names={{.Names}} status={{.Status}} ports={{.Ports}}'
printf '%s\n' 'MODIFIED:'
sha256sum "$BASE/bluegreen.sh" "$BASE/MODIFIED_FILE" "$BASE/DIFF_FILE.patch" "$BASE/ROLLBACK.sh"
bash -n "$BASE/bluegreen.sh"; printf 'bluegreen_bash_n_exit=%s\n' "$?"
bash -n "$BASE/ROLLBACK.sh"; printf 'rollback_bash_n_exit=%s\n' "$?"
"$BASE/bluegreen.sh" status
curl --fail --silent --show-error --max-time 10 -o /dev/null -w 'blue_health=%{http_code}\n' http://127.0.0.1:8080/health || true
curl --fail --silent --show-error --max-time 10 -o /dev/null -w 'green_health=%{http_code}\n' http://127.0.0.1:8081/health || true
curl --silent --show-error --resolve eliaukai.com:443:127.0.0.1 --insecure --max-time 15 -o /dev/null -w 'public_health=%{http_code}\n' https://eliaukai.com/health || true
caddy validate --config /etc/caddy/Caddyfile >/dev/null 2>&1; printf 'caddy_validate_exit=%s\n' "$?"
printf '%s\n' 'ROLLBACK_TEST:'
rm -f /tmp/bluegreen-rollback.sh /tmp/bluegreen-rollback.sh.baseline
cp -af "$BASE/bluegreen.sh" /tmp/bluegreen-rollback.sh
cp -af "$BASE/bluegreen.sh" /tmp/bluegreen-rollback.sh.baseline
printf '\n# rollback-test-change\n' >> /tmp/bluegreen-rollback.sh
sha256sum /tmp/bluegreen-rollback.sh /tmp/bluegreen-rollback.sh.baseline
"$BASE/ROLLBACK.sh" /tmp/bluegreen-rollback.sh
bash -n /tmp/bluegreen-rollback.sh; printf 'restored_bash_n_exit=%s\n' "$?"
sha256sum /tmp/bluegreen-rollback.sh /tmp/bluegreen-rollback.sh.baseline
cmp -s /tmp/bluegreen-rollback.sh /tmp/bluegreen-rollback.sh.baseline; printf 'restored_hash_equal_exit=%s\n' "$?"
printf '%s\n' 'REOPENED_ROLES:'
for f in "$BASE/MODIFIED_FILE" "$BASE/DIFF_FILE.patch" "$BASE/ROLLBACK.sh" "$BASE/VERIFICATION.txt"; do stat -c 'path=%n bytes=%s mode=%a' "$f"; sha256sum "$f"; done