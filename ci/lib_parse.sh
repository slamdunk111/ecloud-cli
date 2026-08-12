#!/usr/bin/env bash
# ci/lib_parse.sh — JUnit XML 计数 + coverage XML line-rate 解析
# 供 ci_go.sh source，也供 test_ci_go.sh source
# 设计: 逐 suite 独立计算 passed，f/e/s 跨 suite 累积

parse_junit_counts() {
    local junit_xml="$1"
    python3 - "$junit_xml" <<'PY'
import sys, xml.etree.ElementTree as ET
try:
    p = f = e = s = 0
    for ts in ET.parse(sys.argv[1]).getroot().iter('testsuite'):
        t  = int(ts.get('tests', 0))
        tf = int(ts.get('failures', 0))   # 逐 suite 局部量
        te = int(ts.get('errors', 0))
        tk = int(ts.get('skipped', 0))
        f += tf; e += te; s += tk
        p += t - tf - te - tk             # 用当前 suite 的值
    print(f"{p} {f} {e} {s}")
except Exception:
    print("0 0 1 0")   # 解析失败 → fail-closed: 1 error
PY
}

parse_coverage_pct() {
    local cover_xml="$1"
    python3 - "$cover_xml" <<'PY'
import sys, xml.etree.ElementTree as ET
try:
    for cov in ET.parse(sys.argv[1]).getroot().iter('coverage'):
        print(f"{float(cov.get('line-rate', 0)) * 100:.1f}")
        break
    else:
        print("N/A")     # 真空文件（Phase 4 失败时 : > 产物）
except Exception:
    print("N/A")
PY
}
