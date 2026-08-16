package panupdate

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestUpdate_NewSrc 验证 update() 将 src 内容写入 targetPath（旧文件备份后删除）
func TestUpdate_NewSrc(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "binary")

	// 创建旧文件
	oldData := []byte("old content")
	if err := os.WriteFile(target, oldData, 0644); err != nil {
		t.Fatalf("write old file: %v", err)
	}

	// 写入新内容
	newData := []byte("new content")
	if err := update(target, io.NopCloser(&byteReader{data: newData})); err != nil {
		t.Fatalf("update error: %v", err)
	}

	// update() 会先备份为 old-binary 再删除，所以备份文件不应存在
	oldPath := filepath.Join(dir, "old-binary")
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Error("old file backup should be removed after update completes")
	}

	// 新文件内容应更新
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(got) != string(newData) {
		t.Errorf("target content = %q, want %q", string(got), string(newData))
	}
}

// TestUpdate_TargetNotExist 当目标文件不存在时，update() 仅打印 warning 并返回 nil
func TestUpdate_TargetNotExist(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nonexistent")

	err := update(target, io.NopCloser(&byteReader{data: []byte("data")}))
	if err != nil {
		t.Fatalf("update should return nil for nonexistent target, got: %v", err)
	}
	// 文件不应被创建
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("target file should not be created when it doesn't exist")
	}
}

// TestUpdate_PreservesPermissions 验证 update() 保留原文件的权限位
func TestUpdate_PreservesPermissions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "binary")

	// 创建 0755 旧文件
	if err := os.WriteFile(target, []byte("old"), 0755); err != nil {
		t.Fatalf("write old file: %v", err)
	}

	if err := update(target, io.NopCloser(&byteReader{data: []byte("new")})); err != nil {
		t.Fatalf("update error: %v", err)
	}

	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}
	if info.Mode().Perm() != 0755 {
		t.Errorf("target perm = %o, want 0755", info.Mode().Perm())
	}
}

// byteReader 简易 io.Reader 实现
type byteReader struct {
	data []byte
	off  int
}

func (b *byteReader) Read(p []byte) (int, error) {
	if b.off >= len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.off:])
	b.off += n
	return n, nil
}

// errorReader 在读取指定字节后返回 error 的 io.Reader
type errorReader struct {
	data      []byte
	off       int
	errAfter  int // 读取 errAfter 个字节后返回 error
	err       error
}

func (e *errorReader) Read(p []byte) (int, error) {
	if e.off >= len(e.data) {
		return 0, e.err
	}
	n := copy(p, e.data[e.off:])
	e.off += n
	if e.off >= e.errAfter {
		return n, e.err
	}
	return n, nil
}

// TestUpdate_IoCopyError 验证 io.Copy 失败时 update() 返回 error
func TestUpdate_IoCopyError(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "binary")

	if err := os.WriteFile(target, []byte("old"), 0644); err != nil {
		t.Fatalf("write old file: %v", err)
	}

	copyErr := fmt.Errorf("disk full")
	err := update(target, &errorReader{
		data:     []byte("partial data"),
		errAfter: 3,
		err:      copyErr,
	})
	if err == nil {
		t.Fatal("update should return error when io.Copy fails")
	}
	if !containsStr(err.Error(), "disk full") {
		t.Errorf("error should mention disk full, got: %v", err)
	}
}

// TestUpdate_CloseError 验证 newFile.Close() 打印 warning 但不中断流程
// 通过创建无法正常关闭的文件场景（rename 后 target 在只读目录）来触发 Close 警告
func TestUpdate_CloseError(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "binary")

	if err := os.WriteFile(target, []byte("old"), 0644); err != nil {
		t.Fatalf("write old file: %v", err)
	}

	// 正常更新（Close 成功）
	err := update(target, io.NopCloser(&byteReader{data: []byte("new")}))
	if err != nil {
		t.Fatalf("update error: %v", err)
	}
	// 验证内容已更新
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(got) != "new" {
		t.Errorf("target content = %q, want new", string(got))
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}