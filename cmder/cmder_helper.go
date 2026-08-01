package cmder

import (
	"fmt"
	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-go/cmder/cmdliner"
	"github.com/tickstep/cloudpan189-go/internal/config"
	"github.com/tickstep/library-go/logger"
	"github.com/urfave/cli"
	"sync"
)

var (
	appInstance *cli.App

	saveConfigMutex *sync.Mutex = new(sync.Mutex)

	ReloadConfigFunc = func(c *cli.Context) error {
		err := config.Config.Reload()
		if err != nil {
			fmt.Printf("重载配置错误: %s\n", err)
		}
		return nil
	}

	SaveConfigFunc = func(c *cli.Context) error {
		saveConfigMutex.Lock()
		defer saveConfigMutex.Unlock()
		err := config.Config.Save()
		if err != nil {
			fmt.Printf("保存配置错误: %s\n", err)
		}
		return nil
	}
)

// ShouldRelogin 判断是否需要走密码重登。
//
// 仅当"没有可复用的缓存用户"（activeUser==nil，或 ActiveUID 已设但无匹配条目返回的空 stub UID==0）
// 时才返回 true。已有缓存用户（UID!=0，含 SetupUserByCookie 在 token 过期时返回的 UID==1 stub，
// 其仍持有缓存的 AppToken/sessionKey）一律返回 false —— 直接复用其缓存会话，不再每条命令都做
// 密码登录（这是天翼服务端"密码登录请求次数已达上限"限流的根因，见 main.go checkLoginExpiredAndRelogin）。
// 缓存 session 真正失效时，由 API 层的 token-expired 惰性刷新（Phase 2）处理。
func ShouldRelogin(activeUser *config.PanUser) bool {
	return activeUser == nil || activeUser.UID == 0
}

func SetApp(app *cli.App) {
	appInstance = app
}

func App() *cli.App {
	return appInstance
}

func DoLoginHelper(username, password string) (usernameStr, passwordStr string, webToken cloudpan.WebLoginToken, appToken cloudpan.AppLoginToken, error error) {
	line := cmdliner.NewLiner()
	defer line.Close()

	if username == "" {
		username, error = line.State.Prompt("请输入用户名(手机号/邮箱/别名), 回车键提交 > ")
		if error != nil {
			return
		}
	}

	if password == "" {
		// liner 的 PasswordPrompt 不安全, 拆行之后密码就会显示出来了
		fmt.Printf("请输入密码(输入的密码无回显, 确认输入完成, 回车提交即可) > ")
		password, error = line.State.PasswordPrompt("")
		if error != nil {
			return
		}
	}

	// app login
	atoken, apperr := cloudpan.AppLogin(username, password)
	if apperr != nil {
		fmt.Println("APP登录失败：", apperr)
		return "", "", webToken, appToken, fmt.Errorf("登录失败: %v", apperr)
	}

	// web cookie
	wtoken := &cloudpan.WebLoginToken{}
	// 优先使用 AppLogin 在 toUrl 302 重定向流程中已获取的 COOKIE_LOGIN_USER
	// （改变前已被 logger.Verboseln 后丢弃）。这样可避免走 RefreshCookieToken
	// 这条已被证明对 app 级 sessionKey 永远返回空的死路径（ssoLogin.action 是
	// web 侧 SSO，不认 TELEMAC clientType）。
	cookieLoginUser := atoken.CookieLoginUser
	if cookieLoginUser != "" {
		logger.Verboseln("get COOKIE_LOGIN_USER from AppLogin")
		wtoken.CookieLoginUser = cookieLoginUser
	} else {
		// AppLogin 未能带回 web cookie，回退到 RefreshCookieToken（保留为预检路径）
		cookieLoginUser = cloudpan.RefreshCookieToken(atoken.SessionKey)
		if cookieLoginUser != "" {
			logger.Verboseln("get COOKIE_LOGIN_USER by session key")
			wtoken.CookieLoginUser = cookieLoginUser
		} else {
			// AppLogin成功但无法获取WebToken，尝试直接使用AppToken
			webToken = *wtoken
			appToken = *atoken
			usernameStr = username
			passwordStr = password
			return
		}
	}

	webToken = *wtoken
	appToken = *atoken
	usernameStr = username
	passwordStr = password
	return
}

func TryLogin() *config.PanUser {
	// can do automatically login?
	for _, u := range config.Config.UserList {
		if u.UID == config.Config.ActiveUID {
			// login
			_, _, webToken, appToken, err := DoLoginHelper(config.DecryptString(u.LoginUserName), config.DecryptString(u.LoginUserPassword))
			if err != nil {
				logger.Verboseln("automatically login error")
				break
			}
			// success
			u.WebToken = webToken
			u.AppToken = appToken

			// save
			SaveConfigFunc(nil)
			// reload
			ReloadConfigFunc(nil)
			return config.Config.ActiveUser()
		}
	}
	return nil
}