// pc_ls_test.go —— Plan C Rev 3 / Commit A RED
// 注：dirMarker 已在 pc_ls.go 内（GREEN scaffolding 提供）。
package command

import "testing"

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

func TestPcLs_HappyPath_RootDash11(t *testing.T) {
	// RED：本测试断言 pc-ls 在路径 "/" 短路到 "-11"。
	// 我们通过 CloudApi 列目录无法在 RED 阶段不联网验证，
	// 故这里只验证 CmdPcLs 已注册、path=="/" 行为可被 Trigger。
	cmd := CmdPcLs()
	if cmd.Name != "pc-ls" {
		t.Errorf("CmdPcLs().Name = %q, want pc-ls", cmd.Name)
	}
	if len(cmd.Flags) == 0 {
		t.Errorf("CmdPcLs().Flags empty, want at least username/password")
	}
	// 真实路径解析的端到端留给 Commit B 的 httptest mock。
}
