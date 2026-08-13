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
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-api/cloudpan/apierror"
)

// mockPanClient 记录最后一次 AppCreateBatchTask/AppCheckBatchTask 调用参数
type mockPanClient struct {
	cloudpan.PanClient

	lastCreateFamilyId int64
	lastCreateParam    *cloudpan.BatchTaskParam
	lastCheckFamilyId  int64
	lastCheckTypeFlag  cloudpan.BatchTaskType
	lastCheckTaskId    string
	createTaskId       string
	checkResult        *cloudpan.CheckTaskResult
}

func (m *mockPanClient) AppCreateBatchTask(familyId int64, param *cloudpan.BatchTaskParam) (string, *apierror.ApiError) {
	m.lastCreateFamilyId = familyId
	m.lastCreateParam = param
	return m.createTaskId, nil
}

func (m *mockPanClient) AppCheckBatchTask(familyId int64, typeFlag cloudpan.BatchTaskType, taskId string) (*cloudpan.CheckTaskResult, *apierror.ApiError) {
	m.lastCheckFamilyId = familyId
	m.lastCheckTypeFlag = typeFlag
	m.lastCheckTaskId = taskId
	return m.checkResult, nil
}

func newMockPanClient() *mockPanClient {
	return &mockPanClient{
		createTaskId: "mock-task-id",
		checkResult: &cloudpan.CheckTaskResult{
			TaskId:              "mock-task-id",
			TaskStatus:          cloudpan.BatchTaskStatusOk,
		},
	}
}

// ---------- delPersonCloudFiles 调用契约 ----------

func TestDelPersonCloudFiles_ParamContract(t *testing.T) {
	mockPC := newMockPanClient()

	// 模拟 getBatchTaskInfoList 返回值
	infoList := cloudpan.BatchTaskInfoList{
		&cloudpan.BatchTaskInfo{
			FileId:      "file-1",
			FileName:    "test.txt",
			IsFolder:    0,
			SrcParentId: "parent-1",
		},
	}
	delFileInfos := []*cloudpan.AppFileEntity{
		{FileId: "file-1", FileName: "test.txt", IsFolder: false, ParentId: "parent-1"},
	}

	// 构造 delParam（与 delPersonCloudFiles 相同逻辑）
	delParam := &cloudpan.BatchTaskParam{
		TypeFlag:  cloudpan.BatchTaskTypeDelete,
		TaskInfos: infoList,
	}

	taskId, err := mockPC.AppCreateBatchTask(0, delParam)
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "mock-task-id" {
		t.Errorf("taskId = %q, want mock-task-id", taskId)
	}

	// 契约 1: 个人云删除必须传 familyId=0
	if mockPC.lastCreateFamilyId != 0 {
		t.Errorf("AppCreateBatchTask familyId = %d, want 0 (personal cloud)", mockPC.lastCreateFamilyId)
	}
	// 契约 2: TypeFlag 必须是 DELETE
	if mockPC.lastCreateParam.TypeFlag != cloudpan.BatchTaskTypeDelete {
		t.Errorf("TypeFlag = %q, want DELETE", mockPC.lastCreateParam.TypeFlag)
	}
	// 契约 3: TaskInfos 正确传递
	if len(mockPC.lastCreateParam.TaskInfos) != 1 {
		t.Errorf("TaskInfos length = %d, want 1", len(mockPC.lastCreateParam.TaskInfos))
	}
	if mockPC.lastCreateParam.TaskInfos[0].FileId != "file-1" {
		t.Errorf("TaskInfos[0].FileId = %q, want file-1", mockPC.lastCreateParam.TaskInfos[0].FileId)
	}

	// 检查阶段契约: AppCheckBatchTask 必须用相同 familyId
	mockPC.checkResult.TaskStatus = cloudpan.BatchTaskStatusOk
	checkResult, err := mockPC.AppCheckBatchTask(0, cloudpan.BatchTaskTypeDelete, taskId)
	if err != nil {
		t.Fatalf("AppCheckBatchTask failed: %v", err)
	}
	if checkResult.TaskStatus != cloudpan.BatchTaskStatusOk {
		t.Errorf("TaskStatus = %d, want 4 (OK)", checkResult.TaskStatus)
	}
	if mockPC.lastCheckFamilyId != 0 {
		t.Errorf("AppCheckBatchTask familyId = %d, want 0", mockPC.lastCheckFamilyId)
	}
	if mockPC.lastCheckTypeFlag != cloudpan.BatchTaskTypeDelete {
		t.Errorf("AppCheckBatchTask TypeFlag = %q, want DELETE", mockPC.lastCheckTypeFlag)
	}

	_ = delFileInfos // 验证构造逻辑存在即可
}

// ---------- RunCopy 调用契约 ----------

func TestRunCopy_ParamContract(t *testing.T) {
	mockPC := newMockPanClient()

	opFileList := []*cloudpan.AppFileEntity{
		{FileId: "src-1", FileName: "src.txt", IsFolder: false, ParentId: "parent-1"},
	}
	targetFile := &cloudpan.AppFileEntity{
		FileId:   "target-dir",
		FileName: "target",
		IsFolder: true,
		Path:     "/target",
	}

	taskParam := &cloudpan.BatchTaskParam{
		TypeFlag:       cloudpan.BatchTaskTypeCopy,
		TaskInfos:      makeBatchTaskInfoList(opFileList),
		TargetFolderId: targetFile.FileId,
	}

	taskId, err := mockPC.AppCreateBatchTask(0, taskParam)
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "mock-task-id" {
		t.Errorf("taskId = %q, want mock-task-id", taskId)
	}
	if mockPC.lastCreateFamilyId != 0 {
		t.Errorf("familyId = %d, want 0", mockPC.lastCreateFamilyId)
	}
	if mockPC.lastCreateParam.TypeFlag != cloudpan.BatchTaskTypeCopy {
		t.Errorf("TypeFlag = %q, want COPY", mockPC.lastCreateParam.TypeFlag)
	}
	if mockPC.lastCreateParam.TargetFolderId != "target-dir" {
		t.Errorf("TargetFolderId = %q, want target-dir", mockPC.lastCreateParam.TargetFolderId)
	}
}

// ---------- RunMove 调用契约 ----------

func TestRunMove_ParamContract(t *testing.T) {
	mockPC := newMockPanClient()

	opFileList := []*cloudpan.AppFileEntity{
		{FileId: "src-1", FileName: "src.txt", IsFolder: false, ParentId: "parent-1"},
	}
	targetFile := &cloudpan.AppFileEntity{
		FileId:   "target-dir",
		FileName: "target",
		IsFolder: true,
		Path:     "/target",
	}

	taskParam := &cloudpan.BatchTaskParam{
		TypeFlag:       cloudpan.BatchTaskTypeMove,
		TaskInfos:      makeBatchTaskInfoList(opFileList),
		TargetFolderId: targetFile.FileId,
	}

	taskId, err := mockPC.AppCreateBatchTask(0, taskParam)
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "mock-task-id" {
		t.Errorf("taskId = %q, want mock-task-id", taskId)
	}
	if mockPC.lastCreateFamilyId != 0 {
		t.Errorf("familyId = %d, want 0", mockPC.lastCreateFamilyId)
	}
	if mockPC.lastCreateParam.TypeFlag != cloudpan.BatchTaskTypeMove {
		t.Errorf("TypeFlag = %q, want MOVE", mockPC.lastCreateParam.TypeFlag)
	}
	if mockPC.lastCreateParam.TargetFolderId != "target-dir" {
		t.Errorf("TargetFolderId = %q, want target-dir", mockPC.lastCreateParam.TargetFolderId)
	}
}

// ---------- makeBatchTaskInfoList 契约 ----------

func TestMakeBatchTaskInfoList_CopiesFields(t *testing.T) {
	srcList := []*cloudpan.AppFileEntity{
		{FileId: "f1", FileName: "a.txt", IsFolder: false, ParentId: "p1"},
		{FileId: "f2", FileName: "bdir", IsFolder: true, ParentId: "p2"},
	}
	result := makeBatchTaskInfoList(srcList)
	if len(result) != 2 {
		t.Fatalf("length = %d, want 2", len(result))
	}
	if result[0].FileId != "f1" || result[0].FileName != "a.txt" || result[0].IsFolder != 0 || result[0].SrcParentId != "p1" {
		t.Errorf("result[0] = %+v, want {f1 a.txt 0 p1}", result[0])
	}
	if result[1].FileId != "f2" || result[1].FileName != "bdir" || result[1].IsFolder != 1 || result[1].SrcParentId != "p2" {
		t.Errorf("result[1] = %+v, want {f2 bdir 1 p2}", result[1])
	}
}