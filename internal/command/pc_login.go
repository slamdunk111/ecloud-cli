// Plan C Rev 3 / GREEN 阶段 helper（与 pc_login_test.go 同步落地）
package command

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
)

func loginPC(c *cli.Context) (*cloudpan.PanClient, error) {
	user, pass, err := resolveCreds(c)
	if err != nil {
		return nil, err
	}
	at, apiErr := cloudpan.AppLogin(user, pass)
	if apiErr != nil {
		return nil, fmt.Errorf("AppLogin 失败: %w", apiErr)
	}
	if at == nil || at.SessionKey == "" {
		return nil, fmt.Errorf("AppLogin 返回空 SessionKey")
	}
	return cloudpan.NewPanClient(cloudpan.WebLoginToken{}, *at), nil
}

func resolveCreds(c *cli.Context) (string, string, error) {
	user := firstNonEmpty(c.String("username"), os.Getenv("CLOUD189_USERNAME"))
	if user == "" {
		return "", "", fmt.Errorf("缺少账号：--username 或 CLOUD189_USERNAME")
	}
	pass := c.String("password")
	if pass == "" {
		pass = os.Getenv("CLOUD189_PASSWORD")
	}
	if pass == "" {
		if pf := c.String("password-file"); pf != "" {
			f, err := os.Open(pf)
			if err != nil {
				return "", "", fmt.Errorf("打开 --password-file 失败: %w", err)
			}
			defer f.Close()
			sc := bufio.NewScanner(f)
			if sc.Scan() {
				pass = strings.TrimRight(sc.Text(), "\r\n")
			}
			if err := sc.Err(); err != nil {
				return "", "", fmt.Errorf("读 --password-file 失败: %w", err)
			}
		}
	}
	if pass == "" {
		return "", "", fmt.Errorf("缺少密码：--password / CLOUD189_PASSWORD / --password-file")
	}
	return user, pass, nil
}

func confirmYes(c *cli.Context, action string) error {
	if c.Bool("yes") {
		return nil
	}
	if !isTerminal(os.Stdin) {
		return fmt.Errorf("非交互环境下必须传 --yes 跳过确认（操作：%s）", action)
	}
	fmt.Printf("确认 %s? (yes/no): ", action)
	var s string
	fmt.Scanln(&s)
	if s != "yes" {
		return fmt.Errorf("cancelled")
	}
	return nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
