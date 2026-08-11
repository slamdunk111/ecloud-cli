// Plan C Rev 3 / GREEN 阶段 helper（与 pc_login_test.go 同步落地）
// 改造：加入 PC token 缓存机制（internal/auth），优先读缓存 → refresh → 完整登录
package command

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"

	"github.com/tickstep/cloudpan189-go/internal/auth"
)

func loginPC(c *cli.Context) (*cloudpan.PanClient, error) {
	phone := resolvePhone(c)

	// 1. 尝试从缓存加载（不需要 creds）
	cachePath := auth.DefaultConfigDir() + "/pc_token_cache.json"
	cache, err := auth.LoadPCTokenCache(cachePath)
	if err == nil {
		if userToken, ok := cache.Users[phone]; ok {
			if !auth.IsTokenExpired(userToken.AppToken.SskAccessTokenExpiresIn) {
				// 缓存命中且 token 未过期 → 直接用
				return cloudpan.NewPanClient(cloudpan.WebLoginToken{}, userToken.AppToken), nil
			}
			// token 过期 → 尝试 refresh
			pc, newToken, refreshErr := auth.RefreshPCSession(&userToken.AppToken)
			if refreshErr == nil {
				// refresh 成功 → 更新缓存（Ssk 字段已在 RefreshPCSession 内合并）
				userToken.AppToken = *newToken
				userToken.LastRefresh = time.Now().UnixMilli()
				cache.ActiveUser = phone
				if err := auth.SavePCTokenCacheFn(cachePath, cache); err != nil {
					return nil, fmt.Errorf("refresh 成功但缓存失败: %w", err)
				}
				return pc, nil
			}
			// refresh 失败 → 回退到完整登录
		}
	}

	// 2. 回退到完整登录（需要 creds）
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

	// 3. 缓存登录结果
	pc := cloudpan.NewPanClient(cloudpan.WebLoginToken{}, *at)
	cache = &auth.PCTokenCache{
		Version:    1,
		Users:      map[string]*auth.PCUserToken{},
		ActiveUser: user,
	}
	cache.Users[user] = &auth.PCUserToken{
		AppToken:    *at,
		Nickname:    "",
		LastLogin:   time.Now().UnixMilli(),
		LastRefresh: time.Now().UnixMilli(),
	}
	if err := auth.SavePCTokenCacheFn(cachePath, cache); err != nil {
		return nil, fmt.Errorf("登录成功但缓存失败: %w", err)
	}

	return pc, nil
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

func resolvePhone(c *cli.Context) string {
	return firstNonEmpty(c.String("username"), os.Getenv("CLOUD189_USERNAME"))
}

// CmdPcLogin PC 模式登录：登录并缓存 token 到 ~/.cloud189/pc_token_cache.json
func CmdPcLogin() cli.Command {
	return cli.Command{
		Name:  "pc-login",
		Usage: "PC 模式登录（AppLogin + token 缓存）",
		Description: `登录天翼云盘 PC 模式，登录后自动缓存 token 到 ~/.cloud189/pc_token_cache.json。
后续 pc-ls/pc-mv/pc-rm/pc-mkdir 命令优先读缓存，token 过期前自动续期。

示例:
  cloudpan189-go pc-login -u=138xxxx -p=xxx
  cloudpan189-go pc-login -u=138xxxx --password-file=/path/to/pass
  cloudpan189-go pc-login --clear    # 清除缓存
  cloudpan189-go pc-login --info     # 显示 token 状态`,
		Category: "天翼云盘账号",
		Action: func(c *cli.Context) error {
			// --clear: 清除缓存
			if c.Bool("clear") {
				cachePath := auth.DefaultConfigDir() + "/pc_token_cache.json"
				phone := resolvePhone(c)
				if phone == "" {
					return fmt.Errorf("缺少账号：--username 或 CLOUD189_USERNAME")
				}
				if err := auth.ClearPCTokenCache(cachePath, phone); err != nil {
					return fmt.Errorf("清除缓存失败: %w", err)
				}
				fmt.Printf("缓存已清除（账号: %s）\n", phone)
				return nil
			}

			// --info: 显示缓存状态
			if c.Bool("info") {
				cachePath := auth.DefaultConfigDir() + "/pc_token_cache.json"
				cache, err := auth.LoadPCTokenCache(cachePath)
				if err != nil {
					fmt.Printf("无缓存（文件不存在或不可读）\n")
					return nil
				}
				phone := resolvePhone(c)
				if phone == "" {
					// 无指定账号 → 列出所有缓存
					if len(cache.Users) == 0 {
						fmt.Printf("缓存为空\n")
						return nil
					}
					fmt.Printf("已缓存账号 (%d):\n", len(cache.Users))
					for p, ut := range cache.Users {
						expired := auth.IsTokenExpired(ut.AppToken.SskAccessTokenExpiresIn)
						status := "有效"
						if ut.AppToken.SskAccessTokenExpiresIn == 0 {
							status = "未知（无过期记录）"
						} else if expired {
							status = fmt.Sprintf("已过期（%s）", formatExpiry(ut.AppToken.SskAccessTokenExpiresIn))
						} else {
							status = fmt.Sprintf("有效（剩余 %s）", formatRemaining(ut.AppToken.SskAccessTokenExpiresIn))
						}
						fmt.Printf("  %s: %s [%s]\n", p, ut.Nickname, status)
					}
					return nil
				}
				// 指定账号 → 显示详情
				if ut, ok := cache.Users[phone]; ok {
					fmt.Printf("账号: %s\n", phone)
					fmt.Printf("  昵称: %s\n", ut.Nickname)
					fmt.Printf("  SessionKey: %s...\n", ut.AppToken.SessionKey[:8])
					if ut.AppToken.SskAccessTokenExpiresIn == 0 {
						fmt.Printf("  SSK Token: 未知（无过期记录）\n")
					} else if auth.IsTokenExpired(ut.AppToken.SskAccessTokenExpiresIn) {
						fmt.Printf("  SSK Token: 已过期（%s）\n", formatExpiry(ut.AppToken.SskAccessTokenExpiresIn))
					} else {
						fmt.Printf("  SSK Token: 有效（剩余 %s）\n", formatRemaining(ut.AppToken.SskAccessTokenExpiresIn))
					}
					fmt.Printf("  上次登录: %s\n", formatTime(ut.LastLogin))
					fmt.Printf("  上次刷新: %s\n", formatTime(ut.LastRefresh))
					fmt.Printf("  activeUser: %s\n", cache.ActiveUser)
				} else {
					fmt.Printf("账号 %s 无缓存\n", phone)
				}
				return nil
			}

			// 正常登录
			client, err := loginPC(c)
			if err != nil {
				return err
			}
			userInfo, apiErr := client.GetUserInfo()
			if apiErr != nil {
				return fmt.Errorf("PC 模式登录失败: 无法获取用户信息: %w", apiErr)
			}
			// 登录成功后更新缓存中的 nickname
			cachePath := auth.DefaultConfigDir() + "/pc_token_cache.json"
			if cache, err := auth.LoadPCTokenCache(cachePath); err == nil {
				if ut, ok := cache.Users[resolvePhone(c)]; ok {
					ut.Nickname = userInfo.Nickname
					if serr := auth.SavePCTokenCacheFn(cachePath, cache); serr != nil {
						fmt.Printf("警告: 更新 nickname 缓存失败: %v\n", serr)
					}
				}
			}
			fmt.Printf("PC 模式登录成功！\n")
			fmt.Printf("  昵称: %s\n", userInfo.Nickname)
			fmt.Printf("  token 已缓存到 %s\n", cachePath)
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
			cli.BoolFlag{
				Name:  "clear",
				Usage: "清除指定账号的 token 缓存",
			},
			cli.BoolFlag{
				Name:  "info",
				Usage: "显示 token 缓存状态",
			},
		},
	}
}

// formatExpiry 格式化过期时间戳为可读字符串
func formatExpiry(ms int64) string {
	return time.UnixMilli(ms).Format("2006-01-02 15:04:05")
}

// formatRemaining 格式化剩余时间
func formatRemaining(ms int64) string {
	remaining := ms - time.Now().UnixMilli()
	if remaining <= 0 {
		return "已过期"
	}
	d := time.Duration(remaining) * time.Millisecond
	h := int(d.Hours())
	if h > 24 {
		return fmt.Sprintf("%d天%d小时", h/24, h%24)
	}
	return fmt.Sprintf("%d小时", h)
}

// formatTime 格式化毫秒时间戳
func formatTime(ms int64) string {
	if ms == 0 {
		return "未知"
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04:05")
}
