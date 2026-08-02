// pc_rm_test.go —— Plan C 扩展 / pc-rm 单元测试
package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
)

type rmHandler struct {
	mkFail     bool // AppMkdir 返回 500
	mkDirs     int32 // mkdir 调用次数
	delCalls   int32 // AppDeleteFile 调用次数
	listCalls  int32 // listFiles 调用次数
	delSucceed bool  // delete 返回 ok=true vs false
	listFail   bool  // listFiles 返回 500
	parentHasSrc bool // listFiles 父目录仍含 src（模拟删除未生效）
}

func (h *rmHandler) Handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/getFolderInfo.action", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		// 返回 src 的 ParentId="PARENT"
		fmt.Fprint(w, `<folderInfo>`+
			`<id>SRC_ID</id>`+
			`<parentFolderId>PARENT</parentFolderId>`+
			`<name>probe.txt</name>`+
			`</folderInfo>`)
	})
	mux.HandleFunc("/createFolder.action", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&h.mkDirs, 1)
		if h.mkFail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<folder><id>NEW_ID</id><parentId>PARENT</parentId><name>pcdelete-test</name></folder>`)
	})
	mux.HandleFunc("/batchDeleteFile.action", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&h.delCalls, 1)
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<fileList><count>1</count></fileList>`)
	})
	mux.HandleFunc("/listFiles.action", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&h.listCalls, 1)
		if h.listFail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		body := `<listFiles><fileList><count>0</count></fileList></listFiles>`
		if h.parentHasSrc {
			body = `<listFiles><fileList><count>1</count>` +
				`<folder><id>SRC_ID</id><parentId>PARENT</parentId><name>probe.txt</name><size>0</size><createDate>0</createDate><lastOpTime>0</lastOpTime><path>/PARENT/probe.txt</path><mediaType>0</mediaType><fileCount>0</fileCount></folder>` +
				`</fileList></listFiles>`
		}
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, body)
	})
	return mux
}

func newTestPanClient4Rm(t *testing.T, h *rmHandler) (*cloudpan.PanClient, func()) {
	srv := httptest.NewServer(h.Handler(t))
	old := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	pc := cloudpan.NewPanClient(
		cloudpan.WebLoginToken{},
		cloudpan.AppLoginToken{SessionKey: "sk", SessionSecret: "ss"},
	)
	return pc, func() { cloudpan.API_URL = old; srv.Close() }
}

// 删除成功 → listFiles 看不到 src → "OK: deleted ..."
func TestExecuteRemove_HappyPath(t *testing.T) {
	h := &rmHandler{} // default parentHasSrc=false
	pc, cleanup := newTestPanClient4Rm(t, h)
	defer cleanup()
	if err := executeRemove(pc, "SRC_ID"); err != nil {
		t.Fatalf("executeRemove: %v", err)
	}
	if c := atomic.LoadInt32(&h.delCalls); c != 1 {
		t.Errorf("delCalls = %d, want 1", c)
	}
	if c := atomic.LoadInt32(&h.listCalls); c != 1 {
		t.Errorf("listCalls = %d, want 1", c)
	}
}

// 删除后 parent 仍含 src → 报错
func TestExecuteRemove_DeleteButParentStillHasSrc_Errors(t *testing.T) {
	h := &rmHandler{parentHasSrc: true}
	pc, cleanup := newTestPanClient4Rm(t, h)
	defer cleanup()
	err := executeRemove(pc, "SRC_ID")
	if err == nil {
		t.Fatal("expected error: src still in parent after delete")
	}
	if !strings.Contains(err.Error(), "仍出现在父目录") {
		t.Errorf("err 应提及 仍出现在父目录，got: %v", err)
	}
}

// 删除后 listFiles 失败 → 报错（即便删除已发出，幂等性破坏，告知用户）
func TestExecuteRemove_ListFilesFails_AfterDeleteEmitted(t *testing.T) {
	h := &rmHandler{listFail: true}
	pc, cleanup := newTestPanClient4Rm(t, h)
	defer cleanup()
	err := executeRemove(pc, "SRC_ID")
	if err == nil {
		t.Fatal("expected error: listFiles 验证失败")
	}
	if !strings.Contains(err.Error(), "验证父目录失败") {
		t.Errorf("err 应提及 验证父目录失败，got: %v", err)
	}
}

// 前置 AppGetBasicFileInfo 失败：源不存在
func TestExecuteRemove_PreCheckFails(t *testing.T) {
	h := &rmHandler{}
	defer func() {
		// cleanup 留空，由内层 srv.Close 兜底
	}()
	// 直接传 "DOES_NOT_EXIST" 不会改 response；改 srv 的 fallback 让 precheck 失败
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getFolderInfo.action") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		h.Handler(t).ServeHTTP(w, r)
	}))
	defer srv.Close()
	old := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	defer func() { cloudpan.API_URL = old }()

	pc := cloudpan.NewPanClient(
		cloudpan.WebLoginToken{},
		cloudpan.AppLoginToken{SessionKey: "sk", SessionSecret: "ss"},
	)
	err := executeRemove(pc, "DOES_NOT_EXIST")
	if err == nil {
		t.Fatal("expected precheck error")
	}
	if !strings.Contains(err.Error(), "不存在") {
		t.Errorf("err 应提及 不存在，got: %v", err)
	}
	if c := atomic.LoadInt32(&h.delCalls); c != 0 {
		t.Errorf("precheck 失败时不应调用 del，got delCalls=%d", c)
	}
}

// CmdPcRm 命令注册校验：--yes flag 必须存在；Usage 标明不可逆
func TestCmdPcRm_Registration_YesFlag_IrreversibleWarning(t *testing.T) {
	cmd := CmdPcRm()
	if cmd.Name != "pc-rm" {
		t.Errorf("Name = %q, want pc-rm", cmd.Name)
	}
	var blob string
	for _, f := range cmd.Flags {
		blob += fmt.Sprintf("%+v\n", f)
	}
	if !strings.Contains(blob, "--yes") {
		t.Errorf("--yes flag missing; blob=%s", blob)
	}
	if !strings.Contains(cmd.Usage, "不可逆") {
		t.Errorf("Usage 应明确 不可逆，got: %s", cmd.Usage)
	}
}
