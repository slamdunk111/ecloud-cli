package command

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeNoOldLoginExample 守护测试：README 不应包含已删除的 login 命令示例
func TestReadmeNoOldLoginExample(t *testing.T) {
	// 定位项目根目录的 README.md
	// 从 internal/command/ 向上回溯两级
	dir := strings.Replace(os.Args[0], "command.test", "", 1)
	readmePath := dir + "../../README.md"
	if _, err := os.Stat(readmePath); os.IsNotExist(err) {
		// 从编译产物位置回溯
		readmePath = "../../README.md"
	}
	data, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("读取 README.md 失败: %v", err)
	}
	content := string(data)
	stalePatterns := []string{
		"login -username=",
		"login -password=",
		"cloudpan189-go > login",
	}
	for _, p := range stalePatterns {
		if strings.Contains(content, p) {
			t.Errorf("README.md 包含已过时的登录示例/引用: %q", p)
		}
	}
}
