#!/usr/bin/env python3
"""
pc-cli E2E 沙箱可还原
Plan C Rev 3 / 2026-08-02

依赖：测试账号已手工建好 /pc-e2e-sandbox-parent/{pc-e2e-movable,pc-e2e-target}/

用法：
    export TEST_USER="<real-username>"
    export TEST_PASS="<real-password>"
    python3 docs/e2e-pc-cli-2026-08-02.py

退出码：
    0 = E2E 全过（含 rollback）
    1 = 写前检查未过 / 命令失败
    2 = cleanup 时 rollback 失败
"""
import os
import shutil
import subprocess
import sys
import tempfile

BIN = os.environ.get("BIN", "./cloudpan189-go")
TEST_USER = os.environ.get("TEST_USER", "<redacted>")
TEST_PASS = os.environ.get("TEST_PASS", "<redacted>")


def state_run(state, args, capture=False):
    """在 state 上记录 source_dir_id / source_parent_id 后运行 BIN 子命令。"""
    return subprocess.run(
        [BIN] + list(args),
        check=True,
        capture_output=capture,
        text=True,
    )


def grab_id(text, name):
    for line in text.splitlines():
        parts = line.split("\t")
        if len(parts) >= 2 and parts[1] == name:
            return parts[0]
    return ""


def main():
    state = {
        "config_dir": tempfile.mkdtemp(prefix="pc-e2e-"),
        "rolled_back": False,
        "rollback_failed": False,
        "source_dir_id": None,
        "source_parent_id": None,
    }
    os.environ["CLOUD189_CONFIG_DIR"] = state["config_dir"]
    rc = 1  # 默认失败
    try:
        # 0. 编译
        subprocess.run(["go", "build", "-o", BIN, "."], check=True)

        # 1. 隔离断言（无持久化）
        if os.listdir(state["config_dir"]):
            print("FAIL: config dir 非空")
            return 1

        # 2. 阶段 1：所有 ID 写前一次性采集（awk 文件名匹配，非 grep 路径字符串）
        out = state_run(state, ["pc-ls", "-u", TEST_USER, "-p", TEST_PASS, "/"], capture=True).stdout
        sandbox_parent_id = grab_id(out, "pc-e2e-sandbox-parent")
        if not sandbox_parent_id:
            print("FAIL: 父沙箱目录缺失"); return 1

        out = state_run(state, ["pc-ls", "-u", TEST_USER, "-p", TEST_PASS, "/pc-e2e-sandbox-parent"],
                        capture=True).stdout
        source_dir_id = grab_id(out, "pc-e2e-movable")
        if not source_dir_id:
            print("FAIL: 源子目录缺失"); return 1
        dest_dir_id = grab_id(out, "pc-e2e-target")
        if not dest_dir_id:
            print("FAIL: 目标子目录缺失"); return 1
        state["source_dir_id"] = source_dir_id
        state["source_parent_id"] = sandbox_parent_id

        # 3. 阶段 2：写操作
        state_run(state, ["pc-mv", "-u", TEST_USER, "-p", TEST_PASS,
                          source_dir_id, dest_dir_id, "--yes"])

        # 4. 阶段 3：移后断言
        out = state_run(state, ["pc-ls", "-u", TEST_USER, "-p", TEST_PASS,
                                "/pc-e2e-sandbox-parent/pc-e2e-target"],
                        capture=True).stdout
        if source_dir_id not in out:
            print("FAIL: 目标未出现"); return 1

        out = state_run(state, ["pc-ls", "-u", TEST_USER, "-p", TEST_PASS,
                                "/pc-e2e-sandbox-parent"],
                        capture=True).stdout
        if source_dir_id in out:
            print("FAIL: 源仍存在（rollback EXIT trap 会执行）"); return 1

        # 5. 阶段 4：持久化断言（最关键）
        config_json = os.path.join(state["config_dir"], "cloud189_config.json")
        if os.path.exists(config_json):
            print("FAIL: 写了 config.json"); return 1
        print("OK: pc-* 子命令未持久化")

        # 6. 正常出口 → trap 自动 rollback
        print("E2E PASS")
        state["rolled_back"] = True
        state_run(state, ["pc-mv", "-u", TEST_USER, "-p", TEST_PASS,
                          source_dir_id, sandbox_parent_id, "--yes"])
        out = state_run(state, ["pc-ls", "-u", TEST_USER, "-p", TEST_PASS,
                                "/pc-e2e-sandbox-parent"],
                        capture=True).stdout
        if source_dir_id not in out:
            print("FAIL: 正常出口后手动 rollback 失败"); return 1
        rc = 0
        return 0
    except subprocess.CalledProcessError as e:
        print(f"FAIL: command failed: {e}", file=sys.stderr)
        return 1
    finally:
        # 清理：在主路径未到达 §6 时强制 rollback
        try:
            if (not state["rolled_back"]
                    and state["source_dir_id"] is not None
                    and state["source_parent_id"] is not None):
                try:
                    state_run(state, ["pc-mv", "-u", TEST_USER, "-p", TEST_PASS,
                                      state["source_dir_id"], state["source_parent_id"], "--yes"])
                    print("OK rollback")
                except subprocess.CalledProcessError:
                    print("FAIL: rollback failed", file=sys.stderr)
                    state["rollback_failed"] = True
        finally:
            if os.path.isdir(state["config_dir"]):
                shutil.rmtree(state["config_dir"], ignore_errors=True)
        if state["rollback_failed"] and rc == 0:
            rc = 2
    return rc


if __name__ == "__main__":
    sys.exit(main())
