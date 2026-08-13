#!/usr/bin/env bash
# ci/tests/test_ci_go.sh — fixture tests for lib_parse.sh
# TDD: RED first (old Phase 5 logic / missing fixtures), GREEN after fix
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
LIB_DIR="$(dirname "$SCRIPT_DIR")"
FIXTURES="$SCRIPT_DIR/fixtures"

source "$LIB_DIR/lib_parse.sh"

assert_eq() {
    local got="$1" want="$2" msg="$3"
    if [ "$got" != "$want" ]; then
        echo "FAIL: $msg: got=$1 want=$2"
        exit 1
    fi
    echo "OK: $msg"
}

# ── Test 1: single testsuite, pass-only ──
result=$(parse_junit_counts "$FIXTURES/junit_pass.xml")
assert_eq "$result" "5 0 0 0" "single suite pass-only"

# ── Test 2: single testsuite, fail+skip ──
result=$(parse_junit_counts "$FIXTURES/junit_fail.xml")
assert_eq "$result" "2 1 0 1" "single suite fail+skip"

# ── Test 3: MULTI testsuite (P0-N1 regression) ──
# go-junit-report v2 outputs one testsuite per Go package for ./...
# cloudpan189-go has multiple packages → multi-suite output is the production shape
result=$(parse_junit_counts "$FIXTURES/junit_multi.xml")
assert_eq "$result" "7 1 0 0" "multi-suite: 5+3 tests, 1 failure in first suite"

# ── Test 4: garbage XML → fail-closed (0 0 1 0) ──
result=$(parse_junit_counts "$FIXTURES/junit_garbage.xml")
assert_eq "$result" "0 0 1 0" "garbage xml → fail-closed error"

# ── Test 5: cobertura with real line-rate ──
result=$(parse_coverage_pct "$FIXTURES/cobertura_sample.xml")
assert_eq "$result" "72.5" "cobertura line-rate parsing"

# ── Test 6: cobertura zero line-rate → "0.0" (not "N/A") ──
result=$(parse_coverage_pct "$FIXTURES/cobertura_zero.xml")
assert_eq "$result" "0.0" "zero coverage → 0.0%"

# ── Test 7: empty file → "N/A" (Phase 4 failure product : > empty file) ──
result=$(parse_coverage_pct "$FIXTURES/cobertura_empty.xml")
assert_eq "$result" "N/A" "empty file → N/A"

# ── Test 8: allowlist file → valid -run regex ──
# ci/integration_test_allowlist.txt lists 7 pure-unit test names
ALLOWLIST="$LIB_DIR/integration_test_allowlist.txt"
if [ ! -f "$ALLOWLIST" ]; then
    echo "FAIL: allowlist file missing: $ALLOWLIST"
    exit 1
fi
# Count non-comment non-empty lines → must be 7
count=$(grep -cvE '^\s*(#|$)' "$ALLOWLIST")
assert_eq "$count" "7" "allowlist has 7 test entries"
# Build regex and verify anchored alternation pattern
regex=$(grep -vE '^\s*(#|$)' "$ALLOWLIST" | paste -sd'|' -)
assert_eq "$regex" "TestXmlParse|TestB64toHex|TestNoCache|TestTimestampe|TestSignatureOfMd5|TestRand|TestDateOfGmtStr" "allowlist regex alternation"

echo "=== All 8 fixture tests passed ==="
