package taskframework

import (
	"testing"
)

// ===================== TaskInfo =====================

func TestTaskInfo_SetMaxRetry(t *testing.T) {
	ti := &TaskInfo{id: "test", maxRetry: 3, retry: 0}
	if ti.MaxRetry() != 3 {
		t.Errorf("MaxRetry() = %d, want 3", ti.MaxRetry())
	}

	ti.SetMaxRetry(5)
	if ti.MaxRetry() != 5 {
		t.Errorf("MaxRetry() after SetMaxRetry(5) = %d, want 5", ti.MaxRetry())
	}
	if ti.IsExceedRetry() {
		t.Error("IsExceedRetry() should be false when retry(0) < maxRetry(5)")
	}

	ti.SetMaxRetry(0)
	if ti.MaxRetry() != 0 {
		t.Errorf("MaxRetry() after SetMaxRetry(0) = %d, want 0", ti.MaxRetry())
	}
	if !ti.IsExceedRetry() {
		t.Error("IsExceedRetry() should be true when retry(0) >= maxRetry(0)")
	}
}

func TestTaskInfo_IsExceedRetry(t *testing.T) {
	ti := &TaskInfo{id: "test", maxRetry: 3, retry: 0}
	if ti.IsExceedRetry() {
		t.Error("IsExceedRetry() should be false when retry(0) < maxRetry(3)")
	}

	ti.retry = 3
	if !ti.IsExceedRetry() {
		t.Error("IsExceedRetry() should be true when retry(3) >= maxRetry(3)")
	}

	ti.retry = 5
	if !ti.IsExceedRetry() {
		t.Error("IsExceedRetry() should be true when retry(5) > maxRetry(3)")
	}
}

func TestTaskInfo_Id(t *testing.T) {
	ti := &TaskInfo{id: "mytask"}
	if ti.Id() != "mytask" {
		t.Errorf("Id() = %q, want mytask", ti.Id())
	}
}

func TestTaskInfo_Retry(t *testing.T) {
	ti := &TaskInfo{id: "test", maxRetry: 5, retry: 2}
	if ti.Retry() != 2 {
		t.Errorf("Retry() = %d, want 2", ti.Retry())
	}
}
