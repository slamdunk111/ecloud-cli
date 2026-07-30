package config

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
)

// TestNeedsRefresh 验证主动刷新时机：仅当 ssk 过期时间已过或进入 24h margin 时才刷新；
// 无过期记录(0)视为有效/未知，不主动刷新（避免对老配置无谓打刷新接口）。
func TestNeedsRefresh(t *testing.T) {
	now := time.Now().UnixMilli()
	const day = int64(24 * 60 * 60 * 1000)
	cases := []struct {
		name string
		exp  int64
		want bool
	}{
		{"无过期记录(0) → 不刷新", 0, false},
		{"远未过期(30天后) → 不刷新", now + 30*day, false},
		{"已过期(1天前) → 需刷新", now - day, true},
		{"临近过期(12h后, 落在 24h margin 内) → 需刷新", now + 12*60*60*1000, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := &PanUser{AppToken: cloudpan.AppLoginToken{SskAccessTokenExpiresIn: c.exp}}
			if got := u.NeedsRefresh(); got != c.want {
				t.Errorf("NeedsRefresh(exp=%d) = %v, want %v", c.exp, got, c.want)
			}
		})
	}
}

// TestRefreshAppSession_Success 刷新成功 → sessionKey/secret 更新、accessToken 不变、panClient 重建。
func TestRefreshAppSession_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<userSession><sessionKey>NEW_SK</sessionKey><sessionSecret>NEW_SS</sessionSecret>`+
			`<familySessionKey>NEW_FSK</familySessionKey><familySessionSecret>NEW_FSS</familySessionSecret>`+
			`<loginName>x</loginName></userSession>`)
	}))
	defer srv.Close()
	orig := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	defer func() { cloudpan.API_URL = orig }()

	u := &PanUser{AppToken: cloudpan.AppLoginToken{AccessToken: "OLD_AT", SessionKey: "OLD_SK"}}
	if ok := u.RefreshAppSession(); !ok {
		t.Fatal("RefreshAppSession() = false, want true")
	}
	if u.AppToken.SessionKey != "NEW_SK" {
		t.Errorf("SessionKey = %q, want NEW_SK", u.AppToken.SessionKey)
	}
	if u.AppToken.SessionSecret != "NEW_SS" {
		t.Errorf("SessionSecret = %q, want NEW_SS", u.AppToken.SessionSecret)
	}
	if u.AppToken.FamilySessionKey != "NEW_FSK" {
		t.Errorf("FamilySessionKey = %q, want NEW_FSK", u.AppToken.FamilySessionKey)
	}
	if u.AppToken.AccessToken != "OLD_AT" {
		t.Errorf("AccessToken = %q, want OLD_AT (刷新接口不返回新值)", u.AppToken.AccessToken)
	}
	if u.PanClient() == nil {
		t.Error("panClient 未重建（appToken 按值拷贝，必须重建才生效）")
	}
}

// TestRefreshAppSession_NoAccessToken 无 accessToken → 短路返回 false，不发请求。
func TestRefreshAppSession_NoAccessToken(t *testing.T) {
	u := &PanUser{AppToken: cloudpan.AppLoginToken{AccessToken: ""}}
	if ok := u.RefreshAppSession(); ok {
		t.Error("RefreshAppSession() 空 accessToken = true, want false")
	}
}

// TestRefreshAppSession_ServerError 服务端 500 → 返回 false，token 不变。
func TestRefreshAppSession_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	orig := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	defer func() { cloudpan.API_URL = orig }()

	u := &PanUser{AppToken: cloudpan.AppLoginToken{AccessToken: "AT", SessionKey: "OLD_SK"}}
	if ok := u.RefreshAppSession(); ok {
		t.Error("RefreshAppSession() 服务端 500 = true, want false")
	}
	if u.AppToken.SessionKey != "OLD_SK" {
		t.Error("刷新失败时 SessionKey 不应变")
	}
}
