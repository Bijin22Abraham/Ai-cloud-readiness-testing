#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export LOCAL_UID="$(id -u)" LOCAL_GID="$(id -g)"
mkdir -p reports
run_dir=$(mktemp -d "$PWD/reports/docker-smoke.XXXXXX")
export REPORTS_DIR="$run_dir"
# Isolate this smoke test from any existing Compose project.
export COMPOSE_PROJECT_NAME="readiness-smoke-$(basename "$run_dir" | tr '[:upper:]' '[:lower:]' | tr '.' '-')"
cleanup() { docker compose down --remove-orphans || true; }
trap cleanup EXIT

docker compose config -q
docker compose build mock-service

run_case() {
    local name="$1" ready="$2" expected_exit="$3" expected_passed="$4" expected_failed="$5" actual_exit
    export PAYMENT_READY="$ready"
    export REPORTS_DIR="$run_dir/$name"
    mkdir -p "$REPORTS_DIR"
    docker compose up -d --wait --wait-timeout 60 mock-service
    if docker compose run --rm --no-deps checker; then
        actual_exit=0
    else
        actual_exit=$?
    fi
    if [[ "$actual_exit" != "$expected_exit" ]]; then
        echo "FAIL: $name exit $actual_exit, expected $expected_exit" >&2
        return 1
    fi
    python3 - "$REPORTS_DIR" "$expected_passed" "$expected_failed" <<'PY'
import json, pathlib, sys
folder, passed, failed = pathlib.Path(sys.argv[1]), int(sys.argv[2]), int(sys.argv[3])
files = list(folder.glob('*.json'))
assert len(files) == 1, files
report = json.loads(files[0].read_text())
assert (report['total'], report['passed'], report['failed']) == (5, passed, failed), report
assert report['overall'] == ('READY' if not failed else 'NOT READY'), report
assert report['ai_requested'] is False, report
assert report['ai_analysis']['status'] == 'disabled', report
assert len(report['results']) == 5, report
payment = next(r for r in report['results'] if r['name'] == 'Payment Service')
assert payment['passed'] == (not failed), payment
assert payment['actual_http_status'] == (503 if failed else 200), payment
if failed:
    assert payment['error_type'] == 'HTTP_STATUS_MISMATCH', payment
    assert payment['message'] == 'Database connection unavailable', payment
print('PASS: JSON report verified:', files[0])
PY
    echo "PASS: $name (exit $actual_exit)"
}
run_case all-ready true 0 5 0
run_case payment-unavailable false 1 4 1
echo 'Docker smoke tests: PASS (2/2)'
