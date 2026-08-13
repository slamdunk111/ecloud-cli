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

package cloudpan

import (
	"github.com/tickstep/library-go/requester"
	"net/http"
	"net/url"
	"strings"
)

const (
	// PathSeparator 路径分隔符
	PathSeparator = "/"
)

var (
	cloudpanDomainUrl = &url.URL{
		Scheme: "http",
		Host:   ".cloud.189.cn",
	}
)

type (
	PanClient struct {
		client     *requester.HTTPClient // http 客户端
		webToken WebLoginToken
		appToken AppLoginToken
	}
)


// isSameOrTrustedDomain 判断两个 URL 是否同域或属于可信域列表。
// 可信域：*.cloud.189.cn、*.189.cn。
// 同域或可信域返回 true（可复制 auth headers），跨域返回 false（Go 默认剥离）。
func isSameOrTrustedDomain(original, target *url.URL) bool {
	if original.Hostname() == target.Hostname() {
		return true
	}
	for _, trusted := range []string{".cloud.189.cn", ".189.cn"} {
		if strings.HasSuffix(target.Hostname(), trusted) {
			return true
		}
	}
	return false
}

// makeCheckRedirect 返回 CheckRedirect 函数，在重定向时保留 auth headers。
// 仅同域/可信域（*.cloud.189.cn, *.189.cn）重定向时复制，跨域保持 Go 默认剥离。
func makeCheckRedirect() func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 {
			original := via[0]
			if isSameOrTrustedDomain(original.URL, req.URL) {
				for key, vals := range original.Header {
					if req.Header.Get(key) == "" {
						for _, v := range vals {
							req.Header.Add(key, v)
						}
					}
				}
			}
		}
		return nil
	}
}

func NewPanClient(webToken WebLoginToken, appToken AppLoginToken) *PanClient {
	client := requester.NewHTTPClient()
	client.ResetCookiejar()
	client.Jar.SetCookies(cloudpanDomainUrl, []*http.Cookie{
		&http.Cookie{
			Name:   "COOKIE_LOGIN_USER",
			Value:  webToken.CookieLoginUser,
			Domain: "cloud.189.cn",
			Path: "/",
		},
	})

	// 重定向时保留 auth headers（SessionKey/Signature/Edrive-* 不在 Go 默认安全列表中）。
	client.CheckRedirect = makeCheckRedirect()

	return &PanClient{
		client: client,
		webToken: webToken,
		appToken: appToken,
	}
}

// batchTaskSessionKeys 根据 familyId 返回对应的 sessionKey 和 sessionSecret。
// 个人云 (familyId=0) 使用 SessionKey/SessionSecret，家庭云 (familyId>0) 使用 FamilySessionKey/FamilySessionSecret。
func (p *PanClient) batchTaskSessionKeys(familyId int64) (sessionKey, sessionSecret string) {
	if familyId > 0 {
		return p.appToken.FamilySessionKey, p.appToken.FamilySessionSecret
	}
	return p.appToken.SessionKey, p.appToken.SessionSecret
}

// SetCookieForTest 为测试注入 cookie（将 httptest server 的 cookie 加入 PanClient 的 cookie jar）。
func (p *PanClient) SetCookieForTest(serverURL string, name string, value string) {
	u, _ := url.Parse(serverURL)
	p.client.Jar.SetCookies(u, []*http.Cookie{
		{Name: name, Value: value, Domain: u.Host, Path: "/"},
	})
}