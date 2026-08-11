// RED 测试骨架 —— Plan C Rev 3 / Commit A / 2026-08-02
// 严格 RED 边界：本文件里函数签名的存在依赖 pc_login.go 等的 helper；
// 测试断言覆盖"行为正确"，故 RED 阶段允许"helper 已存在但行为有差异"造成的断言级失败。
package command

import (
	"flag"
	"io/ioutil"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
	"github.com/tickstep/cloudpan189-go/internal/auth"
)

// ===================== credential resolveCreds =====================

func TestLoginPC_MissingFlags_ReturnsError(t *testing.T) {
	if _, _, err := resolveCreds(ctxOf(nil)); err == nil {
		t.Fatal("no creds → error，got nil")
	}
}

func TestLoginPC_BothMissingEnv_ReturnsError(t *testing.T) {
	os.Unsetenv("CLOUD189_USERNAME")
	os.Unsetenv("CLOUD189_PASSWORD")
	if _, _, err := resolveCreds(ctxOf(nil)); err == nil {
		t.Fatal("全空 → error，got nil")
	}
}

func TestLoginPC_PasswordFile_Success(t *testing.T) {
	dir, err := ioutil.TempDir("", "pwf-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	pwf := filepath.Join(dir, "pwd.txt")
	if err := ioutil.WriteFile(pwf, []byte("hello-from-file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	user, pass, err := resolveCreds(ctxOf(map[string]string{
		"username":      "u",
		"password-file": pwf,
	}))
	if err != nil {
		t.Fatalf("resolveCreds: %v", err)
	}
	if user != "u" {
		t.Errorf("user = %q, want u", user)
	}
	if pass != "hello-from-file" {
		t.Errorf("pass = %q, want hello-from-file", pass)
	}
}

func TestLoginPC_PasswordFile_NotExist(t *testing.T) {
	if _, _, err := resolveCreds(ctxOf(map[string]string{
		"username":      "u",
		"password-file": "/nonexistent/never-exists.txt",
	})); err == nil {
		t.Fatal("不存在 password-file → error，got nil")
	}
}

// ===================== firstNonEmpty =====================

func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "", "x", "y"); got != "x" {
		t.Errorf("firstNonEmpty(_, _, x, y) = %q, want x", got)
	}
	if got := firstNonEmpty(); got != "" {
		t.Errorf("firstNonEmpty() = %q, want empty", got)
	}
}

// ===================== confirmYes =====================

func TestConfirmYes_FlagYes_Bypasses(t *testing.T) {
	if err := confirmYes(ctxOfBool(map[string]bool{"yes": true}), "test"); err != nil {
		t.Fatalf("--yes 应 bypass，got: %v", err)
	}
}

func TestConfirmYes_NoFlag_NonTTY_Rejects(t *testing.T) {
	tmp, err := ioutil.TempFile("", "stdin-")
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	defer os.Remove(tmp.Name())

	oldStdin := os.Stdin
	os.Stdin = tmp
	defer func() { os.Stdin = oldStdin }()

	got := confirmYes(ctxOfBool(nil), "test")
	if got == nil {
		t.Fatal("非 TTY + 无 --yes 应 error，got nil")
	}
	if !strings.Contains(got.Error(), "非交互") {
		t.Errorf("err 应包含 非交互，got: %v", got)
	}
}

// ===================== loginPC AppLogin error 包装 =====================

func TestLoginPC_AppLogin_ServerError_WrapCheck(t *testing.T) {
	old := cloudpan.API_URL
	defer func() { cloudpan.API_URL = old }()
	cloudpan.API_URL = "http://127.0.0.1/1"

	_, err := loginPC(ctxOf(map[string]string{
		"username": "u", "password": "p",
	}))
	if err == nil {
		t.Fatal("unreachable API_URL 应 error，got nil")
	}
	if !strings.Contains(err.Error(), "AppLogin") {
		t.Errorf("err 应 wrap AppLogin，got: %v", err)
	}
	if strings.Contains(err.Error(), "supersecret-pwd") {
		t.Errorf("err 不应泄露密码，got: %v", err)
	}
}

// ===================== pc-mv 写操作门禁 =====================

func TestPcMv_ConfirmGate_RejectsNonTTY_NoYes(t *testing.T) {
	tmp, err := ioutil.TempFile("", "stdin-")
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	defer os.Remove(tmp.Name())
	oldStdin := os.Stdin
	os.Stdin = tmp
	defer func() { os.Stdin = oldStdin }()

	c := ctxOfArgs(map[string]string{
		"username": "u", "password": "p",
	}, nil, []string{"src-id", "dest-id"})
	action, ok := CmdPcMv().Action.(func(*cli.Context) error)
	if !ok {
		t.Fatalf("CmdPcMv().Action 类型不匹配")
	}
	got := action(c)
	if got == nil {
		t.Fatal("pc-mv 无 --yes + 非 TTY 应 error，got nil")
	}
	if !strings.Contains(got.Error(), "非交互") {
		t.Errorf("err 应提及 非交互，got: %v", got)
	}
}

// ===================== dirMarker =====================

func TestDirMarker_FolderTrue(t *testing.T) {
	if got := dirMarker(true); got != "/" {
		t.Errorf("dirMarker(true) = %q, want /", got)
	}
}

func TestDirMarker_FolderFalse(t *testing.T) {
	if got := dirMarker(false); got != "" {
		t.Errorf("dirMarker(false) = %q, want empty", got)
	}
}

// ===================== helpers =====================

func ctxOf(strFlags map[string]string) *cli.Context {
	return ctxOfArgs(strFlags, nil, nil)
}

func ctxOfBool(boolFlags map[string]bool) *cli.Context {
	return ctxOfArgs(nil, boolFlags, nil)
}

func ctxOfArgs(strFlags map[string]string, boolFlags map[string]bool, args []string) *cli.Context {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	for k, v := range strFlags {
		fs.String(k, v, "")
	}
	for k, v := range boolFlags {
		fs.Bool(k, v, "")
	}
	if len(args) > 0 {
		_ = fs.Parse(args)
	}
	return cli.NewContext(cli.NewApp(), fs, nil)
}

var _ = []string{}

// ===================== PC token 缓存集成测试 =====================

func TestLoginPC_CacheHit(t *testing.T) {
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

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = "http://127.0.0.1/1"
	defer func() { cloudpan.API_URL = oldURL }()

	pc, err := loginPC(ctxOf(map[string]string{"username": "13812345678"}))
	if err != nil {
		t.Fatalf("缓存命中应直接返回，got error: %v", err)
	}
	if pc == nil {
		t.Fatal("缓存命中应返回 PanClient，got nil")
	}
	_ = cachePath
}

func TestLoginPC_CacheMiss_RefreshSuccess(t *testing.T) {
	cachePath := setupTestCache(t, &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "old_session_key",
					SessionSecret:        "old_secret",
					AccessToken:          "valid_access_token",
					SskAccessToken:       "cached_ssk",
					SskAccessTokenExpiresIn: time.Now().Add(-1 * time.Hour).UnixMilli(),
				},
				Nickname: "RefreshUser",
			},
		},
		ActiveUser: "",
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getSessionForPC") {
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprint(w, `<userSession>`+
				`<sessionKey>new_session_key</sessionKey>`+
				`<sessionSecret>new_secret</sessionSecret>`+
				`<familySessionKey>new_family_key</familySessionKey>`+
				`<familySessionSecret>new_family_secret</familySessionSecret>`+
				`<keepAlive>0</keepAlive>`+
				`</userSession>`)
			return
		}
		http.Error(w, "unexpected endpoint", http.StatusNotFound)
	}))
	defer srv.Close()

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	defer func() { cloudpan.API_URL = oldURL }()

	pc, err := loginPC(ctxOf(map[string]string{"username": "13812345678"}))
	if err != nil {
		t.Fatalf("refresh 成功应返回 PanClient，got error: %v", err)
	}
	if pc == nil {
		t.Fatal("refresh 成功应返回 PanClient，got nil")
	}

	cache, err := auth.LoadPCTokenCache(cachePath)
	if err != nil {
		t.Fatalf("加载缓存失败: %v", err)
	}
	ut := cache.Users["13812345678"]
	if ut.AppToken.SessionKey != "new_session_key" {
		t.Errorf("refresh 后 SessionKey = %q, want new_session_key", ut.AppToken.SessionKey)
	}
	if ut.AppToken.SskAccessToken != "cached_ssk" {
		t.Errorf("refresh 后应保留 SskAccessToken = %q, want cached_ssk", ut.AppToken.SskAccessToken)
	}
	if cache.ActiveUser != "13812345678" {
		t.Errorf("refresh 后 ActiveUser = %q, want 13812345678", cache.ActiveUser)
	}
}

func TestLoginPC_CacheMiss_RefreshFail_AppLogin(t *testing.T) {
	cachePath := setupTestCache(t, &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "old_session_key",
					SessionSecret:        "old_secret",
					AccessToken:          "invalid_access_token",
					SskAccessToken:       "cached_ssk",
					SskAccessTokenExpiresIn: time.Now().Add(-1 * time.Hour).UnixMilli(),
				},
				Nickname: "WillRelogin",
			},
		},
		ActiveUser: "",
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getSessionForPC") {
			http.Error(w, "session refresh failed", http.StatusInternalServerError)
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	defer func() { cloudpan.API_URL = oldURL }()

	_, err := loginPC(ctxOf(map[string]string{
		"username": "13812345678",
		"password": "any-password",
	}))
	if err == nil {
		t.Fatal("refresh 失败 + AppLogin 失败应返回 error，got nil")
	}
	if !strings.Contains(err.Error(), "AppLogin") {
		t.Errorf("err 应包含 AppLogin（回退到完整登录），got: %v", err)
	}

	cache, err := auth.LoadPCTokenCache(cachePath)
	if err != nil {
		t.Fatalf("加载缓存失败: %v", err)
	}
	if cache.ActiveUser == "13812345678" && cache.Users["13812345678"] != nil {
		ut := cache.Users["13812345678"]
		if ut.AppToken.SessionKey != "old_session_key" {
			t.Errorf("回退失败后 SessionKey 不应变 = %q, want old_session_key", ut.AppToken.SessionKey)
		}
	}
}

// TDD: loginPC 在 SavePCTokenCache 失败时应 propagation error 而非 swallow
// RED: 当前代码 _ = auth.SavePCTokenCache() 忽略错误 → 此测试 FAIL
// 使用 auth.SavePCTokenCacheFn seam 注入 mock failure
func TestLoginPC_RefreshSuccess_CacheWriteErrorPropagated(t *testing.T) {
	setupTestCache(t, &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "old_session_key",
					SessionSecret:        "old_secret",
					AccessToken:          "valid_access_token",
					SskAccessToken:       "cached_ssk",
					SskAccessTokenExpiresIn: time.Now().Add(-1 * time.Hour).UnixMilli(),
				},
			},
		},
		ActiveUser: "",
	})

	// refresh httptest server（getSessionForPC action 格式）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getSessionForPC") {
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprint(w, `<userSession>`+
				`<sessionKey>new_session_key</sessionKey>`+
				`<sessionSecret>new_secret</sessionSecret>`+
				`<familySessionKey>new_family_key</familySessionKey>`+
				`<familySessionSecret>new_family_secret</familySessionSecret>`+
				`<keepAlive>0</keepAlive>`+
				`</userSession>`)
			return
		}
		http.Error(w, "unexpected: "+r.URL.Path, http.StatusNotFound)
	}))
	defer srv.Close()

	oldURL := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	defer func() { cloudpan.API_URL = oldURL }()

	// SavePCTokenCacheFn seam: mock 为永远失败
	origFn := auth.SavePCTokenCacheFn
	auth.SavePCTokenCacheFn = func(path string, cache *auth.PCTokenCache) error {
		return fmt.Errorf("mock: 磁盘写入失败（测试注入）")
	}
	defer func() { auth.SavePCTokenCacheFn = origFn }()

	_, err := loginPC(ctxOf(map[string]string{"username": "13812345678"}))
	if err == nil {
		t.Fatal("缓存写入失败时 loginPC 应返回 error，got nil（当前 _ = swallows error → FAIL）")
	}
	if !strings.Contains(err.Error(), "缓存") {
		t.Errorf("err 应提及缓存失败，got: %v", err)
	}
}

// setupTestCache 创建临时缓存文件并写入内容
func setupTestCache(t *testing.T, cache *auth.PCTokenCache) string {
	t.Helper()
	tmpDir := t.TempDir()
	cachePath := tmpDir + "/pc_token_cache.json"
	_ = os.Setenv("CLOUD189_CONFIG_DIR", tmpDir)
	if err := auth.SavePCTokenCache(cachePath, cache); err != nil {
		t.Fatalf("写入测试缓存失败: %v", err)
	}
	return cachePath
}