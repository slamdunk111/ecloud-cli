package command

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-api/cloudpan/apierror"
	"github.com/tickstep/cloudpan189-go/internal/auth"
	"github.com/tickstep/cloudpan189-go/internal/config"
)

// ===================== quota test helpers =====================

// quotaSuccessServer 返回合法的 user info JSON（含 Available/Capacity）
func quotaSuccessServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/open/user/getUserInfoForPortal.action" {
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			resp := `{"res_code":0,"DomainName":"999","LoginName":"quota_user","Available":946176,"Capacity":1048576,"userExtResp":{"nickName":"QuotaUser"}}`
			w.Write([]byte(resp))
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
}

// quotaTokenExpiredServer 对所有 GetUserInfo 请求返回 InvalidSessionKey
func quotaTokenExpiredServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/open/user/getUserInfoForPortal.action" {
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			resp := apierror.ErrorResp{ErrorCode: "InvalidSessionKey"}
			body, _ := json.Marshal(resp)
			w.Write(body)
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
}

// setupQuotaPCCache 在临时目录中设置有效的 PC token 缓存，
// 供 loginPC(nil) fallback 使用（避免依赖 env creds）。
func setupQuotaPCCache(t *testing.T, cacheDir string) {
	t.Helper()
	cachePath := cacheDir + "/pc_token_cache.json"
	cache := &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:                "pc_quota_sk",
					SessionSecret:             "pc_quota_ss",
					AccessToken:               "pc_quota_at",
					SskAccessToken:            "pc_quota_ssk",
					SskAccessTokenExpiresIn:   time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
				Nickname: "PCUser",
			},
		},
		ActiveUser: "13812345678",
	}
	if err := auth.SavePCTokenCache(cachePath, cache); err != nil {
		t.Fatalf("setup quota PC cache: %v", err)
	}
}

// overrideCloudpanURL 临时替换 cloudpan.API_URL / WEB_URL
func overrideCloudpanURL(t *testing.T, srvURL string) {
	t.Helper()
	origAPI := cloudpan.API_URL
	origWEB := cloudpan.WEB_URL
	cloudpan.API_URL = srvURL
	cloudpan.WEB_URL = srvURL
	t.Cleanup(func() {
		cloudpan.API_URL = origAPI
		cloudpan.WEB_URL = origWEB
	})
}

// ===================== RunGetQuotaInfo tests =====================

func TestRunGetQuotaInfo_Success(t *testing.T) {
	srv := quotaSuccessServer(t)
	defer srv.Close()

	overrideCloudpanURL(t, srv.URL)

	user, apiErr := config.SetupUserByCookie(
		&cloudpan.WebLoginToken{CookieLoginUser: "quota_cookie"},
		&cloudpan.AppLoginToken{SessionKey: "quota_sk", SessionSecret: "quota_ss"},
	)
	if apiErr != nil {
		t.Fatalf("SetupUserByCookie error: %v", apiErr)
	}
	if user == nil {
		t.Fatal("SetupUserByCookie returned nil")
	}

	config.Config = config.NewConfig(t.TempDir() + "/quota_success.json")
	config.Config.SetActiveUser(user)

	q, err := RunGetQuotaInfo()
	if err != nil {
		t.Fatalf("RunGetQuotaInfo error = %v", err)
	}
	if q == nil {
		t.Fatal("RunGetQuotaInfo returned nil")
	}
	if q.UsedSize != 102400 {
		t.Errorf("RunGetQuotaInfo UsedSize = %d, want 102400", q.UsedSize)
	}
	if q.Quota != 1048576 {
		t.Errorf("RunGetQuotaInfo Quota = %d, want 1048576", q.Quota)
	}
}

func TestRunGetQuotaInfo_NoLogin(t *testing.T) {
	// No active user, no PC cache → loginPC(nil) fails → nil PanClient
	t.Setenv("CLOUD189_CONFIG_DIR", t.TempDir()) // empty dir, no cache
	config.Config = config.NewConfig(t.TempDir() + "/quota_nologin.json")
	// ActiveUser() returns nil by default for a fresh config

	_, err := RunGetQuotaInfo()
	if err == nil {
		t.Error("RunGetQuotaInfo should return error when not logged in")
	}
	if err.Error() != "未登录账号" {
		t.Errorf("RunGetQuotaInfo error = %q, want %q", err.Error(), "未登录账号")
	}
}

func TestRunGetQuotaInfo_TokenExpired(t *testing.T) {
	srv := quotaTokenExpiredServer(t)
	defer srv.Close()

	overrideCloudpanURL(t, srv.URL)

	// Set up PC token cache so loginPC(nil) succeeds without env creds
	cacheDir := t.TempDir()
	t.Setenv("CLOUD189_CONFIG_DIR", cacheDir)
	t.Setenv("CLOUD189_USERNAME", "13812345678")
	setupQuotaPCCache(t, cacheDir)

	// No active user → GetActivePanClient() falls through to loginPC(nil) → PC cache → PC PanClient
	// PC PanClient's GetUserInfo() → test server → InvalidSessionKey → ApiCodeTokenExpiredCode
	_, err := RunGetQuotaInfo()
	if err == nil {
		t.Error("RunGetQuotaInfo should return error for token expired")
	}
	wantMsg := "PC-mode 登录不支持 quota 查询（需要 Web cookie），请使用 Web 端登录查看配额"
	if err.Error() != wantMsg {
		t.Errorf("RunGetQuotaInfo error = %q, want %q", err.Error(), wantMsg)
	}
}