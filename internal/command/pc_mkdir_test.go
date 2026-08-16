// pc_mkdir_test.go —— executeMkdir 单元测试
package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
)

// mkdirHandler 架设 createFolder.action 的 httptest 回包
type mkdirHandler struct {
	fail bool // 返回 500 模拟 API error
	empty bool // 返回空 FileId
}

func (h *mkdirHandler) Handler(t *testing.T) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.fail {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		if h.empty {
			fmt.Fprint(w, `<folder></folder>`)
		} else {
			fmt.Fprint(w, `<folder><id>NEW_DIR_ID</id><parentId>PARENT</parentId><name>testdir</name></folder>`)
		}
	})
}

func newMkdirPanClient(t *testing.T, h *mkdirHandler) (*cloudpan.PanClient, func()) {
	t.Helper()
	srv := httptest.NewServer(h.Handler(t))
	old := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	pc := cloudpan.NewPanClient(
		cloudpan.WebLoginToken{},
		cloudpan.AppLoginToken{SessionKey: "sk", SessionSecret: "ss"},
	)
	return pc, func() { cloudpan.API_URL = old; srv.Close() }
}

func TestExecuteMkdir_HappyPath(t *testing.T) {
	h := &mkdirHandler{}
	pc, cleanup := newMkdirPanClient(t, h)
	defer cleanup()

	id, err := executeMkdir(pc, "PARENT_ID", "testdir")
	if err != nil {
		t.Fatalf("executeMkdir error: %v", err)
	}
	if id != "NEW_DIR_ID" {
		t.Errorf("executeMkdir id = %q, want NEW_DIR_ID", id)
	}
}

func TestExecuteMkdir_APIFails(t *testing.T) {
	h := &mkdirHandler{fail: true}
	pc, cleanup := newMkdirPanClient(t, h)
	defer cleanup()

	_, err := executeMkdir(pc, "PARENT_ID", "testdir")
	if err == nil {
		t.Fatal("expected error when API returns 500")
	}
	if !containsStr(err.Error(), "AppMkdir 失败") {
		t.Errorf("err should contain  AppMkdir 失败, got: %v", err)
	}
}

func TestExecuteMkdir_EmptyFileId(t *testing.T) {
	h := &mkdirHandler{empty: true}
	pc, cleanup := newMkdirPanClient(t, h)
	defer cleanup()

	_, err := executeMkdir(pc, "PARENT_ID", "testdir")
	if err == nil {
		t.Fatal("expected error when API returns empty FileId")
	}
	if !containsStr(err.Error(), "AppMkdir 返回空 FileId") {
		t.Errorf("err should contain  AppMkdir 返回空 FileId, got: %v", err)
	}
}

// CmdPcMkdir 命令注册校验
func TestCmdPcMkdir_Registration(t *testing.T) {
	cmd := CmdPcMkdir()
	if cmd.Name != "pc-mkdir" {
		t.Errorf("Name = %q, want pc-mkdir", cmd.Name)
	}
}