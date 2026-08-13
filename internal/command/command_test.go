// Copyright (c) 2020 tickstep.
//
// Licensed under the Apache License, Version 2.0 (the "License"));
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-api/cloudpan/apierror"
	"github.com/tickstep/cloudpan189-go/internal/auth"
	"github.com/tickstep/cloudpan189-go/internal/config"
)

// ===================== stale session detection =====================
// Mock 策略：
// - WEB_URL / API_URL override 到 httptest server（均为 var，可注入）
// - httptest server 通过 Cookie 区分 stale/valid PanClient
//   （但 cookie domain .cloud.189.cn 不匹配 httptest Host → 使用 SetCookieForTest 注入）
//
// staleSessionServer:
// - getUserInfoForPortal + Cookie 含 stale_sk → InvalidSessionKey
// - getUserInfoForPortal + Cookie 不含 stale_sk → valid user info (UID=9999, Nickname="PCUser")
// - getSessionForPC → valid session XML
//
// validSessionServer:
// - getUserInfoForPortal → valid user info (UID=999, Nickname="ValidNick")

// setupPCCache 在临时目录中设置有效的 PC token 缓存，供 loginPC fallback 使用。
func setupPCCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLOUD189_CONFIG_DIR", dir)
	t.Setenv("CLOUD189_USERNAME", "13812345678")
	cachePath := dir + "/pc_token_cache.json"
	cache := &auth.PCTokenCache{
		Version: 1,
		Users: map[string]*auth.PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:                "pc_valid_sk",
					SessionSecret:             "pc_valid_ss",
					AccessToken:               "pc_valid_at",
					SskAccessToken:            "pc_valid_ssk",
					SskAccessTokenExpiresIn:   time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
				Nickname: "PCUser",
			},
		},
		ActiveUser: "13812345678",
	}
	if err := auth.SavePCTokenCache(cachePath, cache); err != nil {
		t.Fatalf("setup PC cache: %v", err)
	}
}

// staleSessionServer 通过 Cookie 区分 stale/valid session：
// - Cookie 含 "stale_sk" → InvalidSessionKey（模拟 stale user）
// - Cookie 不含 "stale_sk" → valid user info（模拟 PC PanClient，cookie 为空因为 domain 不匹配）
func staleSessionServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookieHeader := r.Header.Get("Cookie")

		switch {
		case r.URL.Path == "/api/open/user/getUserInfoForPortal.action":
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			if containsStr(cookieHeader, "stale_sk") {
				resp := apierror.ErrorResp{ErrorCode: "InvalidSessionKey"}
				body, _ := json.Marshal(resp)
				w.Write(body)
			} else {
				resp := `{"res_code":0,"DomainName":"9999","LoginName":"pc_user","userExtResp":{"nickName":"PCUser"}}`
				w.Write([]byte(resp))
			}

		case r.URL.Path == "/getSessionForPC.action":
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprint(w, `<userSession>`+
				`<sessionKey>pc_sk</sessionKey>`+
				`<sessionSecret>pc_ss</sessionSecret>`+
				`<familySessionKey>pc_fsk</familySessionKey>`+
				`<familySessionSecret>pc_fss</familySessionSecret>`+
				`<keepAlive>0</keepAlive>`+
				`</userSession>`)

		default:
			http.Error(w, "unexpected: "+r.URL.Path, http.StatusNotFound)
		}
	}))
}

// validSessionServer 始终返回 valid user info。
func validSessionServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/open/user/getUserInfoForPortal.action":
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			resp := `{"res_code":0,"DomainName":"999","LoginName":"valid_user","userExtResp":{"nickName":"ValidNick"}}`
			w.Write([]byte(resp))

		default:
			http.Error(w, "unexpected: "+r.URL.Path, http.StatusNotFound)
		}
	}))
}

// setupStaleActiveUser 创建一个 stale PanUser 并设为 ActiveUser。
// staleSessionServer → GetUserInfo(stale_sk cookie) → InvalidSessionKey
// → SetupUserByCookie: apiErr.Code == ApiCodeTokenExpiredCode → RefreshCookieToken → 404 → ""
// → appToken.SessionKey != "" → returns basic user (UID=1, Nickname="AppUser")
// → panClient 仍指向 staleSessionServer（GetUserInfo 带 stale_sk cookie → InvalidSessionKey）
func setupStaleActiveUser(t *testing.T, srvURL string) {
	t.Helper()
	origAPI := cloudpan.API_URL
	origWEB := cloudpan.WEB_URL
	cloudpan.API_URL = srvURL
	cloudpan.WEB_URL = srvURL
	t.Cleanup(func() {
		cloudpan.API_URL = origAPI
		cloudpan.WEB_URL = origWEB
	})

	user, apiErr := config.SetupUserByCookie(
		&cloudpan.WebLoginToken{CookieLoginUser: "stale_cookie"},
		&cloudpan.AppLoginToken{SessionKey: "stale_sk", SessionSecret: "stale_ss"},
	)
	if apiErr != nil {
		t.Logf("SetupUserByCookie apiErr (expected for stale): %v", apiErr)
	}
	if user == nil {
		t.Fatal("SetupUserByCookie 应返回 basic user，got nil")
	}

	// 注入 stale_sk cookie 使 httptest server 返回 InvalidSessionKey
	// （cookie domain .cloud.189.cn 不匹配 httptest Host，需 SetCookieForTest）
	user.PanClient().SetCookieForTest(srvURL, "COOKIE_LOGIN_USER", "stale_sk")

	config.Config = config.NewConfig(t.TempDir() + "/stale_config.json")
	config.Config.SetActiveUser(user)
}

// setupValidActiveUser 创建一个 valid PanUser（GetUserInfo 返回正常 user info）。
func setupValidActiveUser(t *testing.T, srvURL string) {
	t.Helper()
	origAPI := cloudpan.API_URL
	origWEB := cloudpan.WEB_URL
	cloudpan.API_URL = srvURL
	cloudpan.WEB_URL = srvURL
	t.Cleanup(func() {
		cloudpan.API_URL = origAPI
		cloudpan.WEB_URL = origWEB
	})

	user, apiErr := config.SetupUserByCookie(
		&cloudpan.WebLoginToken{CookieLoginUser: "valid_cookie"},
		&cloudpan.AppLoginToken{SessionKey: "valid_sk", SessionSecret: "valid_ss"},
	)
	if apiErr != nil {
		t.Fatalf("SetupUserByCookie 应成功（valid session），got error: %v", apiErr)
	}
	if user == nil {
		t.Fatal("SetupUserByCookie 应返回 user，got nil")
	}

	// 注入 valid_sk cookie 使 httptest server 返回 valid user info
	user.PanClient().SetCookieForTest(srvURL, "COOKIE_LOGIN_USER", "valid_sk")

	config.Config = config.NewConfig(t.TempDir() + "/valid_config.json")
	config.Config.SetActiveUser(user)
}

// ===================== GetActiveUser tests =====================

func TestGetActiveUser_StaleSession_FallbackToPC(t *testing.T) {
	srv := staleSessionServer(t)
	defer srv.Close()

	setupPCCache(t)
	setupStaleActiveUser(t, srv.URL)

	user := GetActiveUser()
	if user == nil {
		t.Fatal("GetActiveUser() 返回 nil")
	}

	if user.UID != 9999 {
		t.Errorf("GetActiveUser() UID = %d, want 9999", user.UID)
	}
	if user.Nickname != "PCUser" {
		t.Errorf("GetActiveUser() Nickname = %q, want PCUser", user.Nickname)
	}
}

func TestGetActiveUser_ValidSession_NoFallback(t *testing.T) {
	srv := validSessionServer(t)
	defer srv.Close()

	setupValidActiveUser(t, srv.URL)

	user := GetActiveUser()
	if user == nil {
		t.Fatal("GetActiveUser() 应返回 valid activeUser，got nil")
	}
	if user.AccountName != "valid_user" {
		t.Errorf("GetActiveUser() AccountName = %q, want valid_user", user.AccountName)
	}
	if user.Nickname != "ValidNick" {
		t.Errorf("GetActiveUser() Nickname = %q, want ValidNick", user.Nickname)
	}
}

func TestGetActivePanClient_StaleSession_Fallback(t *testing.T) {
	srv := staleSessionServer(t)
	defer srv.Close()

	setupPCCache(t)
	setupStaleActiveUser(t, srv.URL)

	pc := GetActivePanClient()
	if pc == nil {
		t.Fatal("GetActivePanClient() 返回 nil")
	}

	// pc should be from PC cache (not stale)
	// PC PanClient's GetUserInfo → server sees no stale_sk cookie → valid info
	_, apiErr := pc.GetUserInfo()
	if apiErr != nil && apiErr.Code == apierror.ApiCodeTokenExpiredCode {
		t.Error("GetActivePanClient() 返回 stale PanClient，应 fallback 到 PC cache")
	}
}

// ===================== boundary value tests =====================

func TestGetActiveUser_StaleSession_LoginPCFail(t *testing.T) {
	// stale session + loginPC(nil) 也失败 → 返回 nil
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/open/user/getUserInfoForPortal.action" {
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			resp := apierror.ErrorResp{ErrorCode: "InvalidSessionKey"}
			body, _ := json.Marshal(resp)
			w.Write(body)
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
	defer srv.Close()

	origAPI := cloudpan.API_URL
	origWEB := cloudpan.WEB_URL
	cloudpan.API_URL = srv.URL
	cloudpan.WEB_URL = srv.URL
	t.Cleanup(func() {
		cloudpan.API_URL = origAPI
		cloudpan.WEB_URL = origWEB
	})

	user, apiErr := config.SetupUserByCookie(
		&cloudpan.WebLoginToken{CookieLoginUser: "stale_cookie"},
		&cloudpan.AppLoginToken{SessionKey: "stale_sk", SessionSecret: "stale_ss"},
	)
	if apiErr != nil {
		t.Logf("SetupUserByCookie apiErr (expected): %v", apiErr)
	}
	if user == nil {
		t.Fatal("SetupUserByCookie 应返回 basic user，got nil")
	}

	user.PanClient().SetCookieForTest(srv.URL, "COOKIE_LOGIN_USER", "stale_sk")

	config.Config = config.NewConfig(t.TempDir() + "/loginpcfail_config.json")
	config.Config.SetActiveUser(user)

	result := GetActiveUser()
	if result != nil {
		t.Errorf("GetActiveUser() stale + loginPC fail = non-nil, want nil")
	}
}

// ===================== helpers =====================

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// alwaysInvalidSessionServer 对所有 GetUserInfo 请求返回 InvalidSessionKey
// （模拟 PC login 成功后但 SSO cookie 不可用的场景）
func alwaysInvalidSessionServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/open/user/getUserInfoForPortal.action" {
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			resp := apierror.ErrorResp{ErrorCode: "InvalidSessionKey"}
			body, _ := json.Marshal(resp)
			w.Write(body)
			return
		}
		http.Error(w, "unexpected: "+r.URL.Path, http.StatusNotFound)
	}))
}

// TestGetActiveUser_PCFallback_GetUserInfoFail_ReturnsMinimalPanUser 验证：
// loginPC(nil) 成功（PC cache 命中），但 pc.GetUserInfo() 失败（SSO cookie 缺失）
// → GetActiveUser() 应返回最小可用 PanUser（UID=0, Nickname="PCUser"），而非 nil
func TestGetActiveUser_PCFallback_GetUserInfoFail_ReturnsMinimalPanUser(t *testing.T) {
	srv := alwaysInvalidSessionServer(t)
	defer srv.Close()

	origAPI := cloudpan.API_URL
	origWEB := cloudpan.WEB_URL
	cloudpan.API_URL = srv.URL
	cloudpan.WEB_URL = srv.URL
	t.Cleanup(func() {
		cloudpan.API_URL = origAPI
		cloudpan.WEB_URL = origWEB
	})

	setupPCCache(t)
	// 不设置 ActiveUser → GetActiveUser 直接走 loginPC(nil) fallback

	user := GetActiveUser()
	if user == nil {
		t.Fatal("GetActiveUser() loginPC 成功 + GetUserInfo 失败应返回最小 PanUser，got nil")
	}
	if user.PanClient() == nil {
		t.Error("GetActiveUser() PanClient 不应为 nil")
	}
	if user.Nickname != "PCUser" {
		t.Errorf("GetActiveUser() Nickname = %q, want PCUser", user.Nickname)
	}
	if user.UID != 0 {
		t.Errorf("GetActiveUser() UID = %d, want 0 (unknown)", user.UID)
	}
}
