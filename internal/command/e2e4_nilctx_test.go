package command

import (
	"os"
	"testing"
)

// TestLoginPC_NilCtx_NoPassword_NOptPassword E2E-4 对应测试
// 验证 loginPC(nil) + 无密码时返回 error（不 panic）
func TestLoginPC_NilCtx_NoPassword_NOptPassword(t *testing.T) {
	os.Unsetenv("CLOUD189_USERNAME")
	os.Unsetenv("CLOUD189_PASSWORD")
	
	_, err := loginPC(nil)
	if err == nil {
		t.Fatal("loginPC(nil) + 无密码应返回 error，got nil")
	}
	t.Logf("正确返回 error: %v", err)
}

// TestLoginPC_NilCtx_UsernameOnly_NOptPassword E2E-4 对应测试
// 验证 loginPC(nil) + 有 username 无 password 时返回 error
func TestLoginPC_NilCtx_UsernameOnly_NOptPassword(t *testing.T) {
	os.Setenv("CLOUD189_USERNAME", "18058169312")
	os.Unsetenv("CLOUD189_PASSWORD")
	defer os.Unsetenv("CLOUD189_USERNAME")
	
	_, err := loginPC(nil)
	if err == nil {
		t.Fatal("loginPC(nil) + username 无 password 应返回 error，got nil")
	}
	t.Logf("正确返回 error: %v", err)
}
