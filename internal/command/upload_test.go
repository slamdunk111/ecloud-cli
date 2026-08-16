package command

import (
	"os"
	"path/filepath"
	"testing"
)

// ===================== isExcludeFile =====================

func TestIsExcludeFile_NilOpt(t *testing.T) {
	if isExcludeFile("/data/file.txt", nil) {
		t.Error("nil opt should not exclude")
	}
}

func TestIsExcludeFile_EmptyPatterns(t *testing.T) {
	if isExcludeFile("/data/file.txt", &UploadOptions{ExcludeNames: []string{}}) {
		t.Error("empty patterns should not exclude")
	}
}

func TestIsExcludeFile_Match(t *testing.T) {
	tests := []struct {
		filePath string
		patterns []string
		want     bool
	}{
		{"/data/.gitignore", []string{".git.*"}, true},
		{"/data/readme.md", []string{".*\\.md"}, true},
		{"/data/file.txt", []string{".*\\.md"}, false},
		{"/data/test.go", []string{".*\\.go$"}, true},
		{"/data/notes.txt", []string{".*\\.txt$"}, true},
		{"/data/image.PNG", []string{".*\\.png$"}, false}, // case-sensitive
	}
	for _, tt := range tests {
		got := isExcludeFile(tt.filePath, &UploadOptions{ExcludeNames: tt.patterns})
		if got != tt.want {
			t.Errorf("isExcludeFile(%q, %v) = %v, want %v", tt.filePath, tt.patterns, got, tt.want)
		}
	}
}

func TestIsExcludeFile_MultiplePatterns(t *testing.T) {
	// 第一个 pattern 不匹配，第二个匹配
	if !isExcludeFile("/data/doc.md", &UploadOptions{ExcludeNames: []string{".*\\.txt$", ".*\\.md"}}) {
		t.Error("should match second pattern")
	}
	// 都不匹配
	if isExcludeFile("/data/doc.pdf", &UploadOptions{ExcludeNames: []string{".*\\.txt$", ".*\\.md"}}) {
		t.Error("should not match any pattern")
	}
}

// ===================== WalkAllFile / walkAllFile =====================

func TestWalkAllFile_SingleFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "single.txt")
	if err := os.WriteFile(file, []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var visited []string
	err := WalkAllFile(dir, func(path string, info os.FileInfo, err error) error {
		visited = append(visited, filepath.Base(path))
		return nil
	})
	if err != nil {
		t.Fatalf("WalkAllFile error: %v", err)
	}
	if len(visited) != 1 || visited[0] != "single.txt" {
		t.Errorf("visited = %v, want [single.txt]", visited)
	}
}

func TestWalkAllFile_Directory(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "subdir")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "file.txt"), []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var visited []string
	err := WalkAllFile(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil {
			visited = append(visited, filepath.Base(path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkAllFile error: %v", err)
	}
	// 应访问 dir, subdir, file.txt（WalkAllFile 内部调用 walkAllFile 递归）
	// 目录的 WalkFunc 也会被调用
	if len(visited) < 2 {
		t.Errorf("visited = %v, want at least 2 entries", visited)
	}
}

func TestWalkAllFile_NonexistentPath(t *testing.T) {
	var gotErr error
	err := WalkAllFile("/nonexistent/path/12345", func(path string, info os.FileInfo, err error) error {
		gotErr = err
		return nil // WalkAllFile 遵循 filepath.Walk 语义：walkFn 返回 nil 时不传播 error
	})
	// WalkAllFile 返回 walkFn 的返回值（nil），但 walkFn 收到 error
	if err != nil {
		t.Fatalf("WalkAllFile returned non-nil: %v", err)
	}
	if gotErr == nil {
		t.Error("walkFn should have received an error for nonexistent path")
	}
}