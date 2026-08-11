package command

import (
	"strings"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
	"github.com/tickstep/cloudpan189-go/internal/auth"
)

// TestCmdPcLogin_LoginNameDisplay 验证：CmdPcLogin 成功后不依赖 GetUserInfo 直接返回
// RED 阶段预期 FAIL：当前代码调 client.GetUserInfo() → PC token 走 web cookie API → 返回 error
// GREEN 阶段预期 PASS：移除 GetUserInfo 后，Action 返回 nil（仅用 resolvePhone 值输出）
func TestCmdPcLogin_LoginNameDisplay(t *testing.T) {
	// 用 setupTestCache 创建有效缓存，loginPC 从缓存命中返回 PanClient（无网络调用）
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

	// 阻止 loginPC 回退到 AppLogin（真实网络登录）
	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	c := ctxOf(map[string]string{"username": "13812345678"})
	cmd := CmdPcLogin()
	action, ok := cmd.Action.(func(*cli.Context) error)
	if !ok {
		t.Fatalf("CmdPcLogin().Action 类型不匹配")
	}

	// RED 阶段：当前代码调 GetUserInfo() → apiErr != nil → return fmt.Errorf(...)
	// GREEN 阶段：移除 GetUserInfo → return nil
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
