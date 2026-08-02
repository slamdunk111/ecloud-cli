// RED 测试骨架 —— Plan C Rev 3 / Commit A / 2026-08-02
// 严格 RED 边界：本文件里函数签名的存在依赖 pc_login.go 等的 helper；
// 测试断言覆盖"行为正确"，故 RED 阶段允许"helper 已存在但行为有差异"造成的断言级失败。
package command

import (
	"flag"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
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
	// isTerminal 通过 os.Stdin.Mode() & CharDevice 判断；
	// 在交互 shell 下 stdin 是 charDevice，此时 confirmYes 走 TTY 询问路径，
	// 跑这个测试时如果没有 yes 输入会被 cancel。这并**不是**我们想覆盖的语义。
	// 我们改为：把 os.Stdin 换成一个普通文件（不是 charDevice），isTerminal 返回 false，
	// confirmYes 应该立即 error 而**不**阻塞等输入。
	tmp, err := ioutil.TempFile("", "stdin-")
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	defer os.Remove(tmp.Name())

	oldStdin := os.Stdin
	os.Stdin = tmp
	defer func() { os.Stdin = oldStdin }()

	// ctxOfBool(nil) 不注册 yes flag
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
	cloudpan.API_URL = "http://127.0.0.1:1" // 不可达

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

// ===================== pc-mv 写操作门禁（直接调 CmdPcMv().Action） =====================

func TestPcMv_ConfirmGate_RejectsNonTTY_NoYes(t *testing.T) {
	// 把 os.Stdin 换为普通文件让 isTerminal 返回 false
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

// ctxOf 构造一个 *cli.Context，flags 是 string 类型 set。
// urfave/cli v1.21.1 的 NewContext 第二个参数是 *flag.FlagSet；
// 我们注册一个空 set 让 ctx 走通，但 resolver 通过 FlagContext 拿值。
// 由于 cli.Context.String/Bool 走 FlagContext.Lookup，与 set 名字一致
// 才取到值；此处直接调用 resolveCreds 接收 *cli.Context，需要保证 flag 有名字。
//
// 实际验证：在 cmd Set 里注册同名 flag；这里我们用 cli.NewContext + 临时的 flag.FlagSet
// 把字符串 flag 装进去。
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
		// 必须 Parse 一次，flag.FlagSet.Args() 才能看到位置参数
		_ = fs.Parse(args)
	}
	return cli.NewContext(cli.NewApp(), fs, nil)
}

// 避免类型未使用
var _ = []string{}
