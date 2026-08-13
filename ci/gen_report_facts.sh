#!/usr/bin/env bash
# gen_report_facts.sh — extract all CI fact numbers from Jenkins build artifacts
# Purpose: prevent manual transcription errors (test counts, coverage pct, bytes)
# Usage: gen_report_facts.sh <build_number>
#   Reads from /var/jenkins_home/jobs/cloudpan189-go-revive-ut-coverage/builds/<N>/archive/
# Output: KEY=VALUE lines suitable for report insertion
set -uo pipefail

BUILD_N="${1:?Usage: $0 <build_number>}"
ARTIFACT_DIR="/var/jenkins_home/jobs/cloudpan189-go-revive-ut-coverage/builds/${BUILD_N}/archive"

if [ ! -d "$ARTIFACT_DIR" ]; then
    echo "ERROR: artifact dir not found: $ARTIFACT_DIR"
    exit 1
fi

echo "=== Build #${BUILD_N} Facts ==="

# build_summary.txt — single source of truth for test counts + coverage
SUMMARY="$ARTIFACT_DIR/build_summary.txt"
if [ -f "$SUMMARY" ]; then
    echo "# From build_summary.txt:"
    while IFS=': ' read -r key value; do
        [ -n "$key" ] && echo "BUILD_${BUILD_N}_${key}=${value}"
    done < "$SUMMARY"
else
    echo "WARN: build_summary.txt not found"
fi

# JUnit XML — file size
JUNIT="$ARTIFACT_DIR/test_results.xml"
if [ -f "$JUNIT" ]; then
    JUNIT_BYTES=$(stat -c%s "$JUNIT" 2>/dev/null || wc -c < "$JUNIT")
    echo "BUILD_${BUILD_N}_junit_xml_bytes=${JUNIT_BYTES}"
fi

# Cobertura XML — file size + line-rate
COBERTURA="$ARTIFACT_DIR/coverage_report.xml"
if [ -f "$COBERTURA" ]; then
    COV_BYTES=$(stat -c%s "$COBERTURA" 2>/dev/null || wc -c < "$COBERTURA")
    LINE_RATE=$(grep -oP 'line-rate="[0-9.]+"' "$COBERTURA" | head -1 | grep -oP '[0-9.]+')
    PKG_COUNT=$(grep -cP '<class' "$COBERTURA" 2>/dev/null || echo "N/A")
    echo "BUILD_${BUILD_N}_cobertura_xml_bytes=${COV_BYTES}"
    echo "BUILD_${BUILD_N}_line_rate=${LINE_RATE}"
    echo "BUILD_${BUILD_N}_package_count=${PKG_COUNT}"
fi

# revive_report.txt — size (0 bytes = no issues)
REVIVE="$ARTIFACT_DIR/revive_report.txt"
if [ -f "$REVIVE" ]; then
    REVIVE_BYTES=$(stat -c%s "$REVIVE" 2>/dev/null || wc -c < "$REVIVE")
    echo "BUILD_${BUILD_N}_revive_report_bytes=${REVIVE_BYTES}"
    [ "$REVIVE_BYTES" -eq 0 ] && echo "BUILD_${BUILD_N}_revive_issues=0"
fi

# coverage_profile.out — size
PROFILE="$ARTIFACT_DIR/coverage_profile.out"
if [ -f "$PROFILE" ]; then
    PROFILE_BYTES=$(stat -c%s "$PROFILE" 2>/dev/null || wc -c < "$PROFILE")
    echo "BUILD_${BUILD_N}_coverage_profile_bytes=${PROFILE_BYTES}"
fi

# go_test_output.txt — size
GO_OUT="$ARTIFACT_DIR/go_test_output.txt"
if [ -f "$GO_OUT" ]; then
    GO_BYTES=$(stat -c%s "$GO_OUT" 2>/dev/null || wc -c < "$GO_OUT")
    echo "BUILD_${BUILD_N}_go_test_output_bytes=${GO_BYTES}"
fi

echo "=== End Facts ==="
