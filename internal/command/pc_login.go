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

// CmdPcLogin PC 模式专用登录命令：AppLogin 临时登录，不持久化到 ~/.cloud189/
func CmdPcLogin() cli.Command {
	return cli.Command{
		Name:  "pc-login",
		Usage: "PC 模式登录（AppLogin 临时登录，不持久化）",
		Description: `登录天翼云盘 PC 模式，使用 AppLogin 临时登录，不持久化到 ~/.cloud189/

示例:
  cloudpan189-go pc-login -u=138xxxx -p=xxx
  cloudpan189-go pc-login -u=138xxxx --password-file=/path/to/pass`,
		Category: "天翼云盘账号",
		Action: func(c *cli.Context) error {
			client, err := loginPC(c)
			if err != nil {
				return err
			}
			userInfo, apiErr := client.GetUserInfo()
			if apiErr != nil {
				return fmt.Errorf("PC 模式登录失败: 无法获取用户信息: %w", apiErr)
			}
			fmt.Printf("PC 模式登录成功！\n")
			fmt.Printf("  昵称: %s\n", userInfo.Nickname)
			return nil
		},
		Flags: []cli.Flag{
			cli.StringFlag{
				Name:  "username, u",
				Usage: "天翼云盘账号",
			},
			cli.StringFlag{
				Name:  "password, p",
				Usage: "天翼云盘密码",
			},
			cli.StringFlag{
				Name:  "password-file",
				Usage: "密码文件路径（每行一个密码，取第一行）",
			},
		},
	}
}
