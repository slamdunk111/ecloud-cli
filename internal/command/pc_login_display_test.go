package command

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-go/internal/auth"
	"github.com/tickstep/cloudpan189-go/internal/config"
	"github.com/urfave/cli"
)

// ===================== Step 3: CmdPcLogin 移除 GetUserInfo =====================

// TestCmdPcLogin_LoginNameDisplay 验证：CmdPcLogin 成功后不依赖 GetUserInfo 直接返回
// RED 阶段预期 FAIL：当前代码调 client.GetUserInfo() → PC token 走 web cookie API → 返回 error
// GREEN 阶段预期 PASS：移除 GetUserInfo 后，Action 返回 nil（仅用 resolvePhone 值输出）
func TestCmdPcLogin_LoginNameDisplay(t *testing.T) {
	cachePath := setupTestCache(t, &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "cached_session_key",
					SessionSecret:        "cached_secret",
					AccessToken:          "cached_access_token",
					SskAccessToken:       "cached_ssk",
					SskAccessTokenExpiresIn: time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
				Nickname: "CachedUser",
			},
		},
		ActiveUser: "13812345678",
	})
	_ = cachePath

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	c := ctxOf(map[string]string{"username": "13812345678"})
	cmd := CmdPcLogin()
	action, ok := cmd.Action.(func(*cli.Context) error)
	if !ok {
		t.Fatalf("CmdPcLogin().Action 类型不匹配")
	}

	err := action(c)
	if err != nil {
		t.Fatalf("缓存命中应成功登录，got error: %v（当前代码调 GetUserInfo 导致 FAIL）", err)
	}
}

// TestCmdPcLogin_AppLoginFails_ReturnsError 错误路径：loginPC 失败时返回 wrap error
func TestCmdPcLogin_AppLoginFails_ReturnsError(t *testing.T) {
	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	c := ctxOf(map[string]string{"username": "13812345678", "password": "wrong-pwd"})
	cmd := CmdPcLogin()
	action, ok := cmd.Action.(func(*cli.Context) error)
	if !ok {
		t.Fatalf("CmdPcLogin().Action 类型不匹配")
	}
	err := action(c)
	if err == nil {
		t.Fatal("loginPC 失败应返回 error，got nil")
	}
	if !strings.Contains(err.Error(), "AppLogin") {
		t.Errorf("err 应提及 AppLogin，got: %v", err)
	}
	if strings.Contains(err.Error(), "wrong-pwd") {
		t.Errorf("err 不应泄露密码，got: %v", err)
	}
}

// ===================== Step 4.1: GetActivePanClient loginPC fallback =====================

// TestGetActivePanClient_ActiveUserNil_LoginPCFallback nil ActiveUser + env 有凭证 + 缓存命中 → 返回 PanClient
func TestGetActivePanClient_ActiveUserNil_LoginPCFallback(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	cachePath := setupTestCache(t, &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "cached_session_key",
					SessionSecret:        "cached_secret",
					AccessToken:          "cached_access_token",
					SskAccessToken:       "cached_ssk",
					SskAccessTokenExpiresIn: time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
			},
		},
		ActiveUser: "13812345678",
	})
	_ = cachePath
	os.Setenv("CLOUD189_USERNAME", "13812345678")
	os.Setenv("CLOUD189_PASSWORD", "test-pwd")
	defer os.Unsetenv("CLOUD189_USERNAME")
	defer os.Unsetenv("CLOUD189_PASSWORD")

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	pc := GetActivePanClient()
	if pc == nil {
		t.Fatal("nil ActiveUser + env 凭证 + 缓存命中应返回 PanClient（GREEN），当前 nil panic（RED FAIL）")
	}
}

// TestGetActivePanClient_ActiveUserNil_NoCreds_ReturnsNil nil ActiveUser + 无凭证 → 返回 nil（不 panic）
func TestGetActivePanClient_ActiveUserNil_NoCreds_ReturnsNil(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	os.Unsetenv("CLOUD189_USERNAME")
	os.Unsetenv("CLOUD189_PASSWORD")

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	pc := GetActivePanClient()
	if pc != nil {
		t.Fatalf("nil ActiveUser + 无凭证应返回 nil，got %v", pc)
	}
}

// TestGetActivePanClient_LoginPCFails_ReturnsNil nil ActiveUser + env 有凭证但密码错误 → 返回 nil
func TestGetActivePanClient_LoginPCFails_ReturnsNil(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	os.Setenv("CLOUD189_USERNAME", "13812345678")
	os.Setenv("CLOUD189_PASSWORD", "wrong-pwd")
	defer os.Unsetenv("CLOUD189_USERNAME")
	defer os.Unsetenv("CLOUD189_PASSWORD")

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	pc := GetActivePanClient()
	if pc != nil {
		t.Fatalf("登录失败应返回 nil，got %v", pc)
	}
}

// ===================== Step 4.2: parseFamilyId flag-first =====================

func TestParseFamilyId_NoActiveUser_FromFlag(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	c := ctxOf(map[string]string{"familyId": "5"})
	if got := parseFamilyId(c); got != 5 {
		t.Errorf("flag 有值 → 返回 flag 值，got %d", got)
	}
}

func TestParseFamilyId_NoActiveUser_NoFlag_ReturnsZero(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	c := ctxOf(nil)
	if got := parseFamilyId(c); got != 0 {
		t.Errorf("无 flag + nil ActiveUser → 返回 0，got %d", got)
	}
}

func TestParseFamilyId_FlagZero(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	c := ctxOf(map[string]string{"familyId": "0"})
	if got := parseFamilyId(c); got != 0 {
		t.Errorf("flag = 0 → 返回 0，got %d", got)
	}
}

func TestParseFamilyId_FlagNegative(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	c := ctxOf(map[string]string{"familyId": "-1"})
	if got := parseFamilyId(c); got != -1 {
		t.Errorf("flag = -1 → 返回 -1，got %d", got)
	}
}

func TestParseFamilyId_FlagNonNumeric(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	c := ctxOf(map[string]string{"familyId": "abc"})
	if got := parseFamilyId(c); got != 0 {
		t.Errorf("flag = abc → 返回 0，got %d", got)
	}
}

// ===================== Step 4.3: quota nil guard =====================

// TestQuota_NoActiveUser_NoCreds_Error nil ActiveUser + 无凭证 → GetActivePanClient 返回 nil → 不 panic
func TestQuota_NoActiveUser_NoCreds_Error(t *testing.T) {
	origUserList := config.Config.UserList
	config.Config.UserList = nil
	defer func() { config.Config.UserList = origUserList }()

	os.Unsetenv("CLOUD189_USERNAME")
	os.Unsetenv("CLOUD189_PASSWORD")

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	// 当前 quota.go Action 有 config.Config.ActiveUser() == nil nil 检查
	// GREEN 阶段：去掉 nil 检查 → GetActivePanClient() 返回 nil → 输出 "未登录账号"（不 panic）
	pc := GetActivePanClient()
	if pc != nil {
		t.Fatalf("nil ActiveUser + 无凭证应返回 nil，got %v", pc)
	}
}
