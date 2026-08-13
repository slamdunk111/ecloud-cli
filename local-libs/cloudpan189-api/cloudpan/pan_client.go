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
	// 189 CDN 上传路径会 302 重定向，若不保留会导致认证失败。
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 {
			original := via[0]
			for key, vals := range original.Header {
				if req.Header.Get(key) == "" {
					for _, v := range vals {
						req.Header.Add(key, v)
					}
				}
			}
		}
		return nil
	}

	return &PanClient{
		client: client,
		webToken: webToken,
		appToken: appToken,
	}
}

// SetCookieForTest 为测试注入 cookie（将 httptest server 的 cookie 加入 PanClient 的 cookie jar）。
func (p *PanClient) SetCookieForTest(serverURL string, name string, value string) {
	u, _ := url.Parse(serverURL)
	p.client.Jar.SetCookies(u, []*http.Cookie{
		{Name: name, Value: value, Domain: u.Host, Path: "/"},
	})
}