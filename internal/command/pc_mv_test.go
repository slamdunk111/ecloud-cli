// pc_mv_test.go —— Plan C Rev 3 / Commit C
// 用 httptest.NewServer + cloudpan.API_URL 覆盖，覆盖 4 个关键路径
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

// moveHandler 架设移动相关 3 端点的 httptest 回包：
//   - GET  /getFolderInfo.action （前置）
//   - POST /listFiles.action   （移后验证）
//   - POST /batchMoveFile.action （移动 / 回滚）
type moveHandler struct {
	// 可控：第一次 move 调用是否成功
	moveCalls int32
	// 可控：第一次 listFiles 调用的 FileList 是否含 src
	listIncludesSrc bool
	// 第二次 move（回滚）是否成功
	rollbackSucceed bool
	// mock 错误：move 第一次返回 500
	moveFail bool
	// mock 错误：listFiles 第一次返回 500
	listFail bool
}

func (m *moveHandler) Handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/getFolderInfo.action", func(w http.ResponseWriter, r *http.Request) {
		// 返回 src 的 FileInfo 含 ParentId="PARENT"
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<folderInfo>`+
			`<id>SRC_ID</id>`+
			`<parentFolderId>PARENT</parentFolderId>`+
			`<name>src.txt</name>`+
			`</folderInfo>`)
	})
	mux.HandleFunc("/listFiles.action", func(w http.ResponseWriter, r *http.Request) {
		if m.listFail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		// 含 src 或不含，看开关；root 必须为 <listFiles> 再含 <fileList><folder/></fileList>
		body := `<listFiles><fileList>`
		body += `<count>0</count>`
		body += `</fileList></listFiles>`
		if m.listIncludesSrc {
			body = `<listFiles><fileList>` +
				`<count>1</count>` +
				`<folder><id>SRC_ID</id><parentId>DEST</parentId><name>src.txt</name><size>0</size><createDate>0</createDate><lastOpTime>0</lastOpTime><path>/dest/src.txt</path><mediaType>0</mediaType><fileCount>0</fileCount></folder>` +
				`</fileList></listFiles>`
		}
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, body)
	})
	mux.HandleFunc("/batchMoveFile.action", func(w http.ResponseWriter, r *http.Request) {
		calls := atomic.AddInt32(&m.moveCalls, 1)
		if calls == 1 && m.moveFail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		// 全部返回成功
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<fileList><count>0</count></fileList>`)
	})
	return mux
}

// newTestPanClient 建一个走 httptest 的 *cloudpan.PanClient（familyId=0 个人云）
func newTestPanClient(t *testing.T, h *moveHandler) (*cloudpan.PanClient, func()) {
	srv := httptest.NewServer(h.Handler(t))
	old := cloudpan.API_URL
	cloudpan.API_URL = srv.URL
	pc := cloudpan.NewPanClient(
		cloudpan.WebLoginToken{},
		cloudpan.AppLoginToken{SessionKey: "sk", SessionSecret: "ss"},
	)
	return pc, func() { cloudpan.API_URL = old; srv.Close() }
}

func TestExecuteMove_HappyPath(t *testing.T) {
	h := &moveHandler{listIncludesSrc: true}
	pc, cleanup := newTestPanClient(t, h)
	defer cleanup()
	if err := executeMove(pc, "SRC_ID", "DEST"); err != nil {
		t.Fatalf("executeMove: %v", err)
	}
	if atomic.LoadInt32(&h.moveCalls) != 1 {
		t.Errorf("move 调用计数 = %d, want 1（无回滚）", h.moveCalls)
	}
}

// 移后 listFiles 失败：应触发 rollback
func TestExecuteMove_ListFilesFails_RollsBack(t *testing.T) {
	h := &moveHandler{listFail: true, rollbackSucceed: true}
	pc, cleanup := newTestPanClient(t, h)
	defer cleanup()
	err := executeMove(pc, "SRC_ID", "DEST")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "验证目标目录失败") {
		t.Errorf("err 应提及 验证目标目录失败，got: %v", err)
	}
	if !strings.Contains(err.Error(), "已尝试回滚") {
		t.Errorf("err 应提及 已尝试回滚，got: %v", err)
	}
	// 期望: 第一次 move + 第二次 rollback = 2 次
	if c := atomic.LoadInt32(&h.moveCalls); c != 2 {
		t.Errorf("move 调用计数 = %d, want 2（首次 + 回滚）", c)
	}
}

// 移后 listFiles 成功但不含 src：应回滚
func TestExecuteMove_ListFilesNoSrc_RollsBack(t *testing.T) {
	h := &moveHandler{listIncludesSrc: false}
	pc, cleanup := newTestPanClient(t, h)
	defer cleanup()
	err := executeMove(pc, "SRC_ID", "DEST")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "未出现在目标") {
		t.Errorf("err 应提及 未出现在目标，got: %v", err)
	}
	if c := atomic.LoadInt32(&h.moveCalls); c != 2 {
		t.Errorf("move 调用计数 = %d, want 2", c)
	}
}

// Move 本身失败：不回滚（move 都没成功，没东西可回滚）
func TestExecuteMove_MoveFails_NoRollback(t *testing.T) {
	h := &moveHandler{moveFail: true}
	pc, cleanup := newTestPanClient(t, h)
	defer cleanup()
	err := executeMove(pc, "SRC_ID", "DEST")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "移动失败") {
		t.Errorf("err 应提及 移动失败，got: %v", err)
	}
	if c := atomic.LoadInt32(&h.moveCalls); c != 1 {
		t.Errorf("move 调用计数 = %d, want 1（move 失败，不回滚）", c)
	}
}

// CmdPcMv 命令注册校验：--yes flag 必须存在
func TestCmdPcMv_Registration_YesFlag(t *testing.T) {
	cmd := CmdPcMv()
	if cmd.Name != "pc-mv" {
		t.Errorf("Name = %q, want pc-mv", cmd.Name)
	}
	var blob string
	for _, f := range cmd.Flags {
		blob += fmt.Sprintf("%+v\n", f)
	}
	if !strings.Contains(blob, "--yes") {
		t.Errorf("--yes flag missing; blob=%s", blob)
	}
}
