#!/usr/bin/env bash
# cloudpan189-go-revive CI — revive lint + go test -cover + JUnit XML + Cobertura coverage
# Phase 0: smoke probe
# Phase 1: revive lint (report-only, not fail-closed)
# Phase 1.5: go vet (report-only)
# Phase 2: go test -v -json -coverprofile
# Phase 3: go test -json → JUnit XML (go-junit-report v2)
# Phase 4: coverprofile → Cobertura XML (gocover-cobertura)
# Phase 5: parse + aggregate (source lib_parse.sh)
set -uo pipefail

START_TS=$(date +%s)
WS="${WORKSPACE}"
CI_REPO_DIR="/workspace/cloudpan189-go-revive"
REVIVE_BIN="/go/bin/revive"
JUNIT_BIN="/go/bin/go-junit-report"
COVER_BIN="/go/bin/gocover-cobertura"

# ── Phase 0: Smoke probe ──
for tool in go "$REVIVE_BIN" "$JUNIT_BIN" "$COVER_BIN"; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "FAIL: $tool not on PATH"
        exit 1
    fi
done
go version
"$REVIVE_BIN" -version 2>&1 || true

cd "$CI_REPO_DIR" || { echo "FAIL: cd $CI_REPO_DIR"; exit 1; }

# ── Phase 1: Revive lint ──
REVIVE_OUT="$WS/revive_report.txt"
REVIVE_EXIT=0
"$REVIVE_BIN" -config "$CI_REPO_DIR/.revive.toml" -formatter plain -set_exit_status ./... \
    > "$REVIVE_OUT" 2>&1 || REVIVE_EXIT=$?
# -set_exit_status: revive exits non-zero when lint issues found
# Lint issues are reported but NOT fail-closed (different severity from test failure)
if [ "$REVIVE_EXIT" -ne 0 ]; then
    echo "REVIVE: lint issues found (exit=$REVIVE_EXIT)"
fi

# ── Phase 1.5: go vet ──
VET_EXIT=0
go vet ./... || VET_EXIT=$?
if [ "$VET_EXIT" -ne 0 ]; then
    echo "VET: issues found (exit=$VET_EXIT)"
fi

# ── Phase 2: go test -v -json -coverprofile (root module + sub-module) ──
TEST_OUT="$WS/go_test_output.txt"
COVER_PROFILE="$WS/coverage_profile.out"
SUB_MODULE="$CI_REPO_DIR/local-libs/cloudpan189-api"
SUB_COVER="$WS/coverage_sub.out"

# 2a: Root module (github.com/tickstep/cloudpan189-go)
go test -v -json -cover -coverprofile="$COVER_PROFILE" ./... > "$TEST_OUT" 2>&1
TEST_EXIT=$?

# 2b: Sub-module (github.com/tickstep/cloudpan189-api) — independent go.mod
# Only tests listed in ci/integration_test_allowlist.txt are pure unit tests
# (no network). All others call real cloud APIs and are excluded from CI.
# Build anchored alternation regex: ^(TestA|TestB|...)$
ALLOWLIST="$CI_REPO_DIR/ci/integration_test_allowlist.txt"
RUN_REGEX="^($(grep -vE '^\s*(#|$)' "$ALLOWLIST" | paste -sd'|' -))$"
SUB_TEST_OUT="$WS/go_test_sub_output.txt"
if [ -d "$SUB_MODULE" ]; then
    cd "$SUB_MODULE" || { echo "FAIL: cd $SUB_MODULE"; exit 1; }
    go test -v -json -cover -coverprofile="$SUB_COVER" \
        -run "$RUN_REGEX" \
        ./... > "$SUB_TEST_OUT" 2>&1
    SUB_EXIT=$?
    cd "$CI_REPO_DIR" || { echo "FAIL: cd $CI_REPO_DIR after sub-module"; exit 1; }
    if [ "$SUB_EXIT" -ne 0 ]; then
        TEST_EXIT=1
        echo "SUB_MODULE: tests failed (exit=$SUB_EXIT)"
    fi
    # Merge coverprofiles (Go format is append-compatible)
    cat "$SUB_COVER" >> "$COVER_PROFILE" 2>/dev/null || true
    # Merge JSON outputs for JUnit conversion
    cat "$SUB_TEST_OUT" >> "$TEST_OUT" 2>/dev/null || true
fi

# ── Phase 3: go test -json → JUnit XML (v2, -parser gojson -set-exit-code) ──
JUNIT_XML="$WS/test_results.xml"
cat "$TEST_OUT" | "$JUNIT_BIN" -parser gojson -set-exit-code > "$JUNIT_XML" || true

# ── Phase 4: coverprofile → Cobertura XML ──
# go tool cover has NO -xml flag (go.dev docs confirmed). Use gocover-cobertura bridge.
COVER_XML="$WS/coverage_report.xml"
if [ -s "$COVER_PROFILE" ]; then
    "$COVER_BIN" < "$COVER_PROFILE" > "$COVER_XML" 2>&1 || {
        echo "WARN: gocover-cobertura failed"; : > "$COVER_XML"; }
else
    echo "WARN: empty cover profile"
    : > "$COVER_XML"    # empty file — artifacts archiver won't choke
fi

# ── Phase 5: Parse + aggregate ──
source "$CI_REPO_DIR/ci/lib_parse.sh"

read -r PASSED FAILED ERRORS SKIPPED <<< "$(parse_junit_counts "$JUNIT_XML")"
LINE_PCT=$(parse_coverage_pct "$COVER_XML")

# Test failure fail-closed; lint/vet are informational only
# 只升不降：不覆写 go test 原始退出码
if [ "$FAILED" != "0" ] || [ "$ERRORS" != "0" ]; then
    TEST_EXIT=1
fi

TOTAL=$((PASSED + FAILED + ERRORS + SKIPPED))
[ "$FAILED" = "0" ] && [ "$ERRORS" = "0" ] && STATUS="PASSED" || STATUS="FAILED"

echo "=== Summary ==="
echo "Tests: ${TOTAL} (${PASSED} passed, ${FAILED} failed, ${ERRORS} errors, ${SKIPPED} skipped)"
echo "Coverage: Line ${LINE_PCT}%"
echo "Revive: exit=${REVIVE_EXIT}"
echo "go vet: exit=${VET_EXIT:-0}"
echo "go test: exit=${TEST_EXIT:-0}"

ELAPSED=$(( $(date +%s) - START_TS ))

# Post-build summary (reuse existing jenkins-common wrapper)
DESC=$(python3 /var/jenkins_home/jenkins_wrappers/post_build_summary.py \
    "${PASSED}" "${FAILED:-0}" "${SKIPPED}" "${TOTAL}" \
    "${LINE_PCT}" "N/A" "N/A" "${ELAPSED}" 2>/dev/null || echo "Tests: ${TOTAL} | ${STATUS}")

curl -sf -X POST "http://localhost:8080/job/cloudpan189-go-revive-ut-coverage/${BUILD_NUMBER}/submitDescription" \
    --data-urlencode "description=${DESC}" 2>/dev/null || true

cat > "${WS}/build_summary.txt" << EOF
build_status: ${STATUS}
test_passed: ${PASSED}
test_failed: ${FAILED:-0}
test_errors: ${ERRORS:-0}
test_skipped: ${SKIPPED}
test_total: ${TOTAL}
line_coverage_pct: ${LINE_PCT}
branch_coverage_pct: N/A
revive_exit: ${REVIVE_EXIT}
go_vet_exit: ${VET_EXIT:-0}
go_test_exit: ${TEST_EXIT:-0}
timestamp: $(date -u +%Y-%m-%dT%H:%M:%SZ)
EOF

echo "Done in ${ELAPSED}s"
exit ${TEST_EXIT:-0}
