// pc_ls_test.go —— Plan C Rev 3 / Commit B
package command

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	_ "github.com/urfave/cli"
)

func TestDirMarker_Ls_FolderTrue(t *testing.T) {
	if got := dirMarker(true); got != "/" {
		t.Errorf("dirMarker(true) = %q, want /", got)
	}
}

func TestDirMarker_Ls_FolderFalse(t *testing.T) {
	if got := dirMarker(false); got != "" {
		t.Errorf("dirMarker(false) = %q, want empty", got)
	}
}

// 根路径短路："/" 直接走 "-11"，不调 AppFileInfoByPath
func TestResolveLsTarget_RootPath_ReturnsDash11(t *testing.T) {
	// pc=nil 在 root 分支不会被触碰
	id, err := resolveLsTarget(nil, "/")
	if err != nil {
		t.Fatalf("resolveLsTarget(/): %v", err)
	}
	if id != "-11" {
		t.Errorf("id = %q, want -11", id)
	}
}

func TestResolveLsTarget_EmptyPath_ReturnsDash11(t *testing.T) {
	id, err := resolveLsTarget(nil, "")
	if err != nil {
		t.Fatalf("resolveLsTarget(empty): %v", err)
	}
	if id != "-11" {
		t.Errorf("id = %q, want -11", id)
	}
}

// 渲染：固定输入 → 固定 TSV 输出
func TestRenderLsList_MixedFolderAndFile(t *testing.T) {
	list := cloudpan.AppFileList{
		&cloudpan.AppFileEntity{FileId: "F1", FileName: "afolder", IsFolder: true},
		&cloudpan.AppFileEntity{FileId: "F2", FileName: "afile.txt", IsFolder: false},
	}
	lines := renderLsList(list)
	if len(lines) != 2 {
		t.Fatalf("len(lines) = %d, want 2", len(lines))
	}
	want0 := "F1\tafolder\t/"
	if lines[0] != want0 {
		t.Errorf("line[0] = %q, want %q", lines[0], want0)
	}
	want1 := "F2\tafile.txt\t"
	if lines[1] != want1 {
		t.Errorf("line[1] = %q, want %q", lines[1], want1)
	}
	if !strings.Contains(lines[0], "\t") {
		t.Errorf("line 缺 TSV 分隔符")
	}
}

func TestRenderLsList_Empty(t *testing.T) {
	if got := renderLsList(cloudpan.AppFileList{}); len(got) != 0 {
		t.Errorf("render empty = %v, want []", got)
	}
}

// pc-ls 命令注册 sanity（不触 Action）
func TestCmdPcLs_Registration(t *testing.T) {
	cmd := CmdPcLs()
	if cmd.Name != "pc-ls" {
		t.Errorf("Name = %q, want pc-ls", cmd.Name)
	}
	var blob string
	for _, f := range cmd.Flags {
		blob += fmt.Sprintf("%+v", f) + "\n"
	}
	for _, want := range []string{"--username", "--password", "--password-file"} {
		if !strings.Contains(blob, want) {
			t.Errorf("missing flag %q (blob=%s)", want, blob)
		}
	}
}

// ===================== resolveLsTarget (API path) =====================
// Note: resolveLsTarget calls pc.AppFileInfoByPath which uses AppGetAllFileList
// internally. The API response format is complex and requires httptest mocking
// of the file listing endpoint. The root/empty path tests below cover the
// short-circuit branches that don't need HTTP.

func TestResolveLsTarget_RootPath(t *testing.T) {
	id, err := resolveLsTarget(nil, "/")
	if err != nil {
		t.Fatalf("resolveLsTarget(/): %v", err)
	}
	if id != "-11" {
		t.Errorf("id = %q, want -11", id)
	}
}

func TestResolveLsTarget_EmptyPath(t *testing.T) {
	id, err := resolveLsTarget(nil, "")
	if err != nil {
		t.Fatalf("resolveLsTarget(empty): %v", err)
	}
	if id != "-11" {
		t.Errorf("id = %q, want -11", id)
	}
}
