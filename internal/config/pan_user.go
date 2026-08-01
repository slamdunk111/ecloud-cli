// Copyright (c) 2020 tickstep.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package config

import (
	"fmt"
	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-api/cloudpan/apierror"
	"github.com/tickstep/library-go/expires/cachemap"
	"github.com/tickstep/library-go/logger"
	"path"
	"path/filepath"
	"time"
)

type PanUser struct {
	UID               uint64                 `json:"uid"`
	Nickname          string                 `json:"nickname"`
	AccountName       string                 `json:"accountName"`
	Sex               string                 `json:"sex"`
	Workdir           string                 `json:"workdir"`
	WorkdirFileEntity cloudpan.AppFileEntity `json:"workdirFileEntity"`

	FamilyWorkdir           string                 `json:"familyWorkdir"`
	FamilyWorkdirFileEntity cloudpan.AppFileEntity `json:"familyWorkdirFileEntity"`

	ActiveFamilyId   int64                  `json:"activeFamilyId"` // 0代表个人云
	ActiveFamilyInfo cloudpan.AppFamilyInfo `json:"activeFamilyInfo"`

	LoginUserName     string `json:"loginUserName"`
	LoginUserPassword string `json:"loginUserPassword"`

	WebToken   cloudpan.WebLoginToken `json:"webToken"`
	AppToken   cloudpan.AppLoginToken `json:"appToken"`
	panClient  *cloudpan.PanClient
	cacheOpMap cachemap.CacheOpMap
}

type PanUserList []*PanUser

func SetupUserByCookie(panUser *PanUser, webToken *cloudpan.WebLoginToken, appToken *cloudpan.AppLoginToken) (user *PanUser, err *apierror.ApiError) {
	tryRefreshWebToken := true

doLoginAct:
	panClient := cloudpan.NewPanClient(*webToken, *appToken)
	if panUser == nil {
		panUser = &PanUser{}
	}
	u := &PanUser{
		WebToken:                *webToken,
		AppToken:                *appToken,
		panClient:               panClient,
		Workdir:                 "/",
		WorkdirFileEntity:       *cloudpan.NewAppFileEntityForRootDir(),
		FamilyWorkdir:           "/",
		FamilyWorkdirFileEntity: *cloudpan.NewAppFileEntityForRootDir(),
	}

	// web api token maybe expired
	userInfo, err := panClient.GetUserInfo()
	if err != nil {
		if err.Code == apierror.ApiCodeTokenExpiredCode && appToken.SessionKey != "" && tryRefreshWebToken {
			tryRefreshWebToken = false

			// 策略 1: RefreshCookieToken（保留，见§3.2）
			// ⚠️ 运行时代价：每次 SetupUserByCookie cookie 过期都会发起一次
			// 真实 HTTP 请求（ssoLogin.action），但该接口已证明必然返回空
			// （§2.2 死路径）。这是一个有意识的"沉默失败"——保留的动机是
			// 未来服务器行为变更时无需重写请求逻辑（回应 R5 P2-3）。
			webCookie := cloudpan.RefreshCookieToken(appToken.SessionKey)
			if webCookie != "" {
				webToken.CookieLoginUser = webCookie
				goto doLoginAct
			}

			// 策略 2: 用存储的凭证通过 AppLogin 完整重登
			// AppLogin 在第 3 步通过 toUrl 302 重定向获取 COOKIE_LOGIN_USER
			// （改动 1 已将该 cookie 写入 AppLoginToken.CookieLoginUser 返回），
			// 无需再调 cloudpan.Login()，避免双重登录请求。
			if panUser.LoginUserName != "" {
				decryptedUser := DecryptString(panUser.LoginUserName)
				decryptedPass := DecryptString(panUser.LoginUserPassword)
				if decryptedUser != "" && decryptedPass != "" {
					newAppToken, appErr := cloudpan.AppLogin(decryptedUser, decryptedPass)
					if appErr == nil && newAppToken.CookieLoginUser != "" {
						// 用 AppLogin 返回的 CookieLoginUser 构造新 webToken
						webToken = &cloudpan.WebLoginToken{CookieLoginUser: newAppToken.CookieLoginUser}
						appToken = newAppToken
						panUser.WebToken = cloudpan.WebLoginToken{CookieLoginUser: newAppToken.CookieLoginUser}
						panUser.AppToken = *newAppToken
						goto doLoginAct  // 重登成功，用新 token 重试
					}
				}
			}
		}
		// 无法获取用户信息，但AppToken有效，返回基本用户对象
		if appToken.SessionKey != "" {
			u.Nickname = "AppUser"
			u.AccountName = "AppUser"
			// 设置一个临时UID避免被判断为未登录
			u.UID = 1
			return u, nil
		}
		return nil, err
	}
	name := "Unknown"
	if userInfo != nil {
		name = userInfo.Nickname
		if name == "" {
			name = userInfo.UserAccount
		}

		// update cloudUser
		u.UID = userInfo.UserId
		u.AccountName = userInfo.UserAccount
	} else {
		// error, maybe the token has expired
		return nil, apierror.NewFailedApiError("cannot get user info, the token has expired")
	}
	u.Nickname = name

	userDetailInfo, err := panClient.GetUserDetailInfo()
	if userDetailInfo != nil {
		if userDetailInfo.Gender == "F" {
			u.Sex = "F"
		} else if userDetailInfo.Gender == "M" {
			u.Sex = "M"
		} else {
			u.Sex = "U"
		}
	} else {
		// error, maybe the token has expired
		// 但仍然返回用户对象
		u.Sex = "U"
	}

	return u, nil
}

func (pu *PanUser) PanClient() *cloudpan.PanClient {
	return pu.panClient
}

// PathJoin 合并工作目录和相对路径p, 若p为绝对路径则忽略
func (pu *PanUser) PathJoin(familyId int64, p string) string {
	if path.IsAbs(p) {
		return p
	}
	if familyId > 0 {
		if familyId == pu.ActiveFamilyId {
			return path.Join(pu.FamilyWorkdir, p)
		} else {
			return path.Join("/", p)
		}
	} else {
		return path.Join(pu.Workdir, p)
	}
}

func (pu *PanUser) FreshWorkdirInfo() {
	fe, err := pu.PanClient().AppFileInfoById(pu.ActiveFamilyId, pu.WorkdirFileEntity.FileId)
	if err != nil {
		logger.Verboseln("刷新工作目录信息失败")
		return
	}
	if pu.ActiveFamilyId > 0 {
		pu.FamilyWorkdirFileEntity = *fe
	} else {
		pu.WorkdirFileEntity = *fe
	}
}

// GetSavePath 根据提供的网盘文件路径 panpath, 返回本地储存路径,
// 返回绝对路径, 获取绝对路径出错时才返回相对路径...
func (pu *PanUser) GetSavePath(filePanPath string) string {
	dirStr := filepath.Join(Config.SaveDir, fmt.Sprintf("%d", pu.UID), filePanPath)
	dir, err := filepath.Abs(dirStr)
	if err != nil {
		dir = filepath.Clean(dirStr)
	}
	return dir
}

// refreshSkewMs 主动刷新提前量：ssk 过期前 24h 即触发刷新，留足余量。
const refreshSkewMs = int64(24 * 60 * 60 * 1000)

// NeedsRefresh 缓存 session 的 ssk 是否即将/已过期、需要用 accessToken 主动续期。
// 无过期记录(0) 视为有效/未知，不主动刷新（避免对老配置无谓打刷新接口）。
func (pu *PanUser) NeedsRefresh() bool {
	exp := pu.AppToken.SskAccessTokenExpiresIn
	if exp == 0 {
		return false
	}
	return time.Now().UnixMilli() > exp-refreshSkewMs
}

// RefreshAppSession 用缓存的 accessToken 刷新 PC session（非密码登录）。
// 成功则更新 sessionKey/secret/family* 并重建 panClient；失败返回 false（不影响后续操作或重登回退）。
func (pu *PanUser) RefreshAppSession() bool {
	if pu.AppToken.AccessToken == "" {
		return false
	}
	newToken, err := cloudpan.RefreshUserSessionByAccessToken(pu.AppToken.AccessToken)
	if err != nil || newToken == nil || newToken.SessionKey == "" {
		logger.Verboseln("RefreshAppSession 失败:", err)
		return false
	}
	pu.applyRefreshedToken(newToken)
	logger.Verboseln("RefreshAppSession 成功, sessionKey 已续期")
	return true
}

// applyRefreshedToken 把刷新后的 session 字段写回 AppToken 并重建 panClient
// （NewPanClient 按值拷贝 appToken，必须重建客户端才让新 sessionKey 生效）。
func (pu *PanUser) applyRefreshedToken(newToken *cloudpan.AppLoginToken) {
	pu.AppToken.SessionKey = newToken.SessionKey
	pu.AppToken.SessionSecret = newToken.SessionSecret
	pu.AppToken.FamilySessionKey = newToken.FamilySessionKey
	pu.AppToken.FamilySessionSecret = newToken.FamilySessionSecret
	pu.panClient = cloudpan.NewPanClient(pu.WebToken, pu.AppToken)
}
