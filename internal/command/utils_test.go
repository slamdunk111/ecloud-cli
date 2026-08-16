package command

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-go/internal/config"
)

// ===================== utils_test helpers =====================

// utilsTestServer 返回一个总是返回合法 user info 的 httptest server，
// 供 SetupUserByCookie 创建 PanClient 时使用（避免真实 HTTP 请求）。
func utilsTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/open/user/getUserInfoForPortal.action" {
			w.Header().Set("Content-Type", "application/json;charset=UTF-8")
			resp := `{"res_code":0,"DomainName":"1","LoginName":"test_user","Available":946176,"Capacity":1048576,"userExtResp":{"nickName":"TestUser"}}`
			w.Write([]byte(resp))
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
}

func setupUtilsMockUser(t *testing.T, nickname string, workdir string) *config.PanUser {
	t.Helper()
	srv := utilsTestServer(t)
	t.Cleanup(srv.Close)

	origAPI := cloudpan.API_URL
	origWEB := cloudpan.WEB_URL
	cloudpan.API_URL = srv.URL
	cloudpan.WEB_URL = srv.URL
	t.Cleanup(func() {
		cloudpan.API_URL = origAPI
		cloudpan.WEB_URL = origWEB
	})

	user, err := config.SetupUserByCookie(
		&cloudpan.WebLoginToken{CookieLoginUser: "test_user"},
		&cloudpan.AppLoginToken{SessionKey: "test_sk", SessionSecret: "test_ss"},
	)
	if err != nil {
		t.Fatalf("SetupUserByCookie error: %v", err)
	}
	if user == nil {
		t.Fatal("SetupUserByCookie returned nil")
	}
	user.Nickname = nickname
	user.Workdir = workdir
	user.FamilyWorkdir = workdir
	return user
}

// ===================== IsFamilyCloud / GetFamilyCloudMark =====================

func TestIsFamilyCloud(t *testing.T) {
	tests := []struct {
		familyId int64
		want     bool
	}{
		{0, false},
		{1, true},
		{100, true},
		{-1, false},
	}
	for _, tt := range tests {
		got := IsFamilyCloud(tt.familyId)
		if got != tt.want {
			t.Errorf("IsFamilyCloud(%d) = %v, want %v", tt.familyId, got, tt.want)
		}
	}
}

func TestGetFamilyCloudMark(t *testing.T) {
	tests := []struct {
		familyId int64
		want     string
	}{
		{0, "个人云"},
		{1, "家庭云"},
		{100, "家庭云"},
	}
	for _, tt := range tests {
		got := GetFamilyCloudMark(tt.familyId)
		if got != tt.want {
			t.Errorf("GetFamilyCloudMark(%d) = %q, want %q", tt.familyId, got, tt.want)
		}
	}
}

// ===================== makePathAbsolute =====================

func TestMakePathAbsolute(t *testing.T) {
	user := setupUtilsMockUser(t, "TestUser", "/我的应用/ModelAdaptation")
	config.Config = config.NewConfig(t.TempDir() + "/test_config2.json")
	config.Config.SetActiveUser(user)

	paths, err := makePathAbsolute(0, "tests/UniTS")
	if err != nil {
		t.Fatalf("makePathAbsolute error = %v", err)
	}
	if len(paths) != 1 {
		t.Errorf("makePathAbsolute returned %d paths, want 1", len(paths))
	}
	expected := user.PathJoin(0, "tests/UniTS")
	if paths[0] != expected {
		t.Errorf("makePathAbsolute = %q, want %q", paths[0], expected)
	}
}

// ===================== GetAppFileInfoByPaths =====================

func TestGetAppFileInfoByPaths_Empty(t *testing.T) {
	_, _, err := GetAppFileInfoByPaths(0)
	if err == nil {
		t.Error("GetAppFileInfoByPaths with no paths should return error")
	}
}

// ===================== downloadPrintFormat =====================

func TestDownloadPrintFormat(t *testing.T) {
	format := downloadPrintFormat()
	if format == "" {
		t.Error("downloadPrintFormat should return non-empty string")
	}
}