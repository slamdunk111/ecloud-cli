// Copyright (c) 2020 tickstep.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package command

import (
	"os"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
)

// skipIfNoPCreds 在没有 PC-mode 凭据时跳过测试。
// 需要环境变量 CLOUD189_USERNAME 和 CLOUD189_PASSWORD。
func skipIfNoPCreds(t *testing.T) {
	t.Helper()
	if os.Getenv("CLOUD189_USERNAME") == "" || os.Getenv("CLOUD189_PASSWORD") == "" {
		t.Skip("跳过: 需要 CLOUD189_USERNAME 和 CLOUD189_PASSWORD 环境变量")
	}
}

// loginPCForTest 为 E2E 测试登录并返回 PanClient。
func loginPCForTest(t *testing.T) *cloudpan.PanClient {
	t.Helper()
	skipIfNoPCreds(t)

	pc, err := loginPC(nil)
	if err != nil {
		t.Fatalf("PC login 失败: %v", err)
	}
	if pc == nil {
		t.Fatal("PC login 返回 nil PanClient")
	}
	return pc
}

// ---------- 真实 API 端到端测试 ----------

// TestE2E_PC_LoginAndListRoot 验证 PC login + ls / 能正常返回目录列表
func TestE2E_PC_LoginAndListRoot(t *testing.T) {
	pc := loginPCForTest(t)

	fe, apiErr := pc.AppFileInfoByPath(0, "/")
	if apiErr != nil {
		t.Fatalf("AppFileInfoByPath(/) failed: %v", apiErr)
	}
	if fe.FileId == "" {
		t.Fatal("根目录 FileId 不应为空")
	}
	t.Logf("根目录: FileId=%s, FileName=%s", fe.FileId, fe.FileName)
}

// TestE2E_PC_ListFiles 验证 AppGetAllFileList 能返回文件列表
func TestE2E_PC_ListFiles(t *testing.T) {
	pc := loginPCForTest(t)

	param := cloudpan.NewAppFileListParam()
	param.FamilyId = 0
	param.FileId = "-12"  // 根目录 ID
	param.PageSize = 10

	result, apiErr := pc.AppGetAllFileList(param)
	if apiErr != nil {
		t.Fatalf("AppGetAllFileList failed: %v", apiErr)
	}
	if result == nil {
		t.Fatal("AppGetAllFileList 返回 nil")
	}
	t.Logf("根目录文件列表: %d 个条目", len(result.FileList))
}

// TestE2E_PC_DeleteFile 验证个人云删除操作（BUG-2 修复验证）
// 注意: 此测试会创建并删除一个文件，仅在测试账号上运行
func TestE2E_PC_DeleteFile(t *testing.T) {
	skipIfNoPCreds(t)

	// 先登录
	pc, err := loginPC(nil)
	if err != nil {
		t.Fatalf("PC login 失败: %v", err)
	}

	// 获取根目录信息
	root, apiErr := pc.AppFileInfoByPath(0, "/")
	if apiErr != nil {
		t.Fatalf("AppFileInfoByPath(/) failed: %v", apiErr)
	}

	// 创建一个测试子目录
	createResult, apiErr := pc.AppMkdir(0, root.FileId, "test_rm_e2e")
	if apiErr != nil {
		t.Fatalf("AppMkdir failed: %v", apiErr)
	}
	t.Logf("创建测试目录: FileId=%s, FileName=%s", createResult.FileId, createResult.FileName)
	defer func() {
		// 清理: 如果目录还在，尝试删除
		_, delErr := pc.AppDeleteFile([]string{createResult.FileId})
		if delErr != nil {
			t.Logf("清理删除失败（可忽略，可能是测试中断）: %v", delErr)
		}
	}()

	// 验证目录存在
	fe, apiErr := pc.AppFileInfoByPath(0, "/test_rm_e2e")
	if apiErr != nil {
		t.Fatalf("新创建的目录不存在: %v", apiErr)
	}
	if fe.FileId != createResult.FileId {
		t.Fatalf("FileId 不匹配: got %s, want %s", fe.FileId, createResult.FileId)
	}

	// 删除目录（使用 AppDeleteFile — 这是已知正确的路径）
	ok, apiErr := pc.AppDeleteFile([]string{createResult.FileId})
	if apiErr != nil {
		t.Fatalf("AppDeleteFile failed: %v", apiErr)
	}
	if !ok {
		t.Fatal("AppDeleteFile 返回 false")
	}
	t.Logf("删除成功")

	// 验证目录已删除
	_, apiErr = pc.AppFileInfoByPath(0, "/test_rm_e2e")
	if apiErr == nil {
		t.Fatal("删除后目录仍存在")
	}
	t.Logf("删除后目录不存在（确认删除成功）")
}

// TestE2E_PC_AppCreateBatchTask_PersonalCloud 验证个人云批量任务创建
// 这是 BUG-2 的核心回归测试 — 确保 familyId=0 时使用正确的 SessionKey
func TestE2E_PC_AppCreateBatchTask_PersonalCloud(t *testing.T) {
	skipIfNoPCreds(t)

	pc, err := loginPC(nil)
	if err != nil {
		t.Fatalf("PC login 失败: %v", err)
	}

	// 创建测试目录
	root, apiErr := pc.AppFileInfoByPath(0, "/")
	if apiErr != nil {
		t.Fatalf("AppFileInfoByPath(/) failed: %v", apiErr)
	}

	createResult, apiErr := pc.AppMkdir(0, root.FileId, "test_batch_rm_e2e")
	if apiErr != nil {
		t.Fatalf("AppMkdir failed: %v", apiErr)
	}
	t.Logf("创建测试目录: FileId=%s", createResult.FileId)
	defer func() {
		_, delErr := pc.AppDeleteFile([]string{createResult.FileId})
		if delErr != nil {
			t.Logf("清理删除失败（可忽略）: %v", delErr)
		}
	}()

	// 构建批量删除参数
	delParam := &cloudpan.BatchTaskParam{
		TypeFlag: cloudpan.BatchTaskTypeDelete,
		TaskInfos: cloudpan.BatchTaskInfoList{
			&cloudpan.BatchTaskInfo{
				FileId:      createResult.FileId,
				FileName:    "test_batch_rm_e2e",
				IsFolder:    1,
				SrcParentId: root.FileId,
			},
		},
	}

	// 调用 AppCreateBatchTask(familyId=0) — BUG-2 场景
	taskId, apiErr := pc.AppCreateBatchTask(0, delParam)
	if apiErr != nil {
		t.Fatalf("AppCreateBatchTask(0, ...) failed: %v (BUG-2: 个人云应使用 SessionKey)", apiErr)
	}
	if taskId == "" {
		t.Fatal("AppCreateBatchTask 返回空 taskId")
	}
	t.Logf("批量删除任务创建成功: taskId=%s", taskId)

	// 检查任务状态
	checkResult, apiErr := pc.AppCheckBatchTask(0, cloudpan.BatchTaskTypeDelete, taskId)
	if apiErr != nil {
		t.Fatalf("AppCheckBatchTask failed: %v", apiErr)
	}
	t.Logf("任务状态: %d (4=成功)", checkResult.TaskStatus)

	// 验证目录已删除
	_, apiErr = pc.AppFileInfoByPath(0, "/test_batch_rm_e2e")
	if apiErr == nil {
		t.Fatal("批量删除后目录仍存在")
	}
	t.Logf("批量删除成功（BUG-2 回归验证通过）")
}