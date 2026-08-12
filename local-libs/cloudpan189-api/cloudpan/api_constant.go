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

// WEB_URL 为 var（非 const）以便在单测中注入 httptest mock server 覆盖端点，
// 如 GetUserInfo() 等 WEB_URL 端点。运行期取值不变。
var (
	WEB_URL string = "https://cloud.189.cn"
	AUTH_URL string = "https://open.e.189.cn/api/logbox/oauth2"
)

// API_URL 为 var（非 const）以便在单测中注入 httptest mock server 覆盖端点，
// 见 internal/config/pan_user_test.go 的 TestRefreshAppSession_*。运行期取值不变。
var API_URL string = "https://api.cloud.189.cn"
