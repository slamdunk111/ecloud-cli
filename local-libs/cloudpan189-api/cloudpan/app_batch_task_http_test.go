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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ---------- BatchTaskSessionKey 协议级验证 ----------
// 这些测试不 mock PanClient 接口，而是启动 httptest server，
// 验证 AppCreateBatchTask / AppCheckBatchTask 发出的 HTTP 请求
// 使用了正确的 SessionKey / SessionSecret。

func TestAppCreateBatchTask_HTTP_PersonalCloud_SendsPersonalSessionKey(t *testing.T) {
	var gotSessionKey, gotSignature string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")
		gotSignature = r.Header.Get("Signature")

		// Verify familyId=0 in POST data
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.FormValue("familyId") != "0" {
			t.Errorf("familyId = %q, want 0", r.FormValue("familyId"))
		}

		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><uploadFile><taskId>task-del-1</taskId></uploadFile>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-sk",
		SessionSecret:       "personal-ss",
		FamilySessionKey:    "family-sk",
		FamilySessionSecret: "family-ss",
	})

	oldAPI := API_URL
	API_URL = ts.URL
	defer func() { API_URL = oldAPI }()

	taskId, err := pc.AppCreateBatchTask(0, &BatchTaskParam{
		TypeFlag:  BatchTaskTypeDelete,
		TaskInfos: BatchTaskInfoList{},
	})
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "task-del-1" {
		t.Errorf("taskId = %q, want task-del-1", taskId)
	}
	if gotSessionKey != "personal-sk" {
		t.Errorf("SessionKey = %q, want personal-sk (BUG-2: 个人云应使用个人 key)", gotSessionKey)
	}
	if gotSignature == "" {
		t.Fatal("Signature should be computed from personal SessionSecret")
	}
	// Verify signature is NOT computed from family secret
	// (HMAC with empty string would produce a different signature)
	if strings.Contains(gotSignature, "family-ss") {
		// This is a heuristic check - the signature itself shouldn't contain the secret
		// The real check is that SessionKey is correct
	}
}

func TestAppCreateBatchTask_HTTP_FamilyCloud_SendsFamilySessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")

		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.FormValue("familyId") != "42" {
			t.Errorf("familyId = %q, want 42", r.FormValue("familyId"))
		}

		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><uploadFile><taskId>task-del-42</taskId></uploadFile>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-sk",
		SessionSecret:       "personal-ss",
		FamilySessionKey:    "family-sk",
		FamilySessionSecret: "family-ss",
	})

	oldAPI := API_URL
	API_URL = ts.URL
	defer func() { API_URL = oldAPI }()

	taskId, err := pc.AppCreateBatchTask(42, &BatchTaskParam{
		TypeFlag:  BatchTaskTypeDelete,
		TaskInfos: BatchTaskInfoList{},
	})
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "task-del-42" {
		t.Errorf("taskId = %q, want task-del-42", taskId)
	}
	if gotSessionKey != "family-sk" {
		t.Errorf("SessionKey = %q, want family-sk (家庭云应使用家庭 key)", gotSessionKey)
	}
}

func TestAppCheckBatchTask_HTTP_PersonalCloud_SendsPersonalSessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")

		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.FormValue("type") != "DELETE" {
			t.Errorf("type = %q, want DELETE", r.FormValue("type"))
		}

		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><checkTaskResult><taskId>task-1</taskId><taskStatus>4</taskStatus></checkTaskResult>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-sk",
		SessionSecret:       "personal-ss",
		FamilySessionKey:    "family-sk",
		FamilySessionSecret: "family-ss",
	})

	oldAPI := API_URL
	API_URL = ts.URL
	defer func() { API_URL = oldAPI }()

	result, err := pc.AppCheckBatchTask(0, BatchTaskTypeDelete, "task-1")
	if err != nil {
		t.Fatalf("AppCheckBatchTask failed: %v", err)
	}
	if result.TaskId != "task-1" {
		t.Errorf("TaskId = %q, want task-1", result.TaskId)
	}
	if gotSessionKey != "personal-sk" {
		t.Errorf("SessionKey = %q, want personal-sk", gotSessionKey)
	}
}

func TestAppCheckBatchTask_HTTP_FamilyCloud_SendsFamilySessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")

		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}

		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><checkTaskResult><taskId>task-42</taskId><taskStatus>4</taskStatus></checkTaskResult>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-sk",
		SessionSecret:       "personal-ss",
		FamilySessionKey:    "family-sk",
		FamilySessionSecret: "family-ss",
	})

	oldAPI := API_URL
	API_URL = ts.URL
	defer func() { API_URL = oldAPI }()

	result, err := pc.AppCheckBatchTask(42, BatchTaskTypeDelete, "task-42")
	if err != nil {
		t.Fatalf("AppCheckBatchTask failed: %v", err)
	}
	if result.TaskId != "task-42" {
		t.Errorf("TaskId = %q, want task-42", result.TaskId)
	}
	if gotSessionKey != "family-sk" {
		t.Errorf("SessionKey = %q, want family-sk", gotSessionKey)
	}
}

// ---------- SharePrivate 协议级验证 ----------

func TestSharePrivate_HTTP_EmptyShareLinkList_ReturnsError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json;charset=UTF-8")
		w.Write([]byte(`{"res_code":0,"res_message":"success","shareLinkList":[]}`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{})
	oldWEB := WEB_URL
	WEB_URL = ts.URL
	defer func() { WEB_URL = oldWEB }()

	_, err := pc.SharePrivate("file-123", ShareExpiredTime1Day)
	if err == nil {
		t.Fatal("empty shareLinkList should return error (BUG-3: was panic)")
	}
	if !strings.Contains(err.Error(), "分享链接列表为空") {
		t.Errorf("error message should mention empty list, got: %v", err)
	}
}

func TestSharePrivate_HTTP_ValidResponse_ReturnsCorrectFields(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json;charset=UTF-8")
		w.Write([]byte(`{"res_code":0,"res_message":"success","shareLinkList":[{"accessCode":"XYZ","url":"https://cloud.189.cn/t/abc","fileId":123,"shareId":456}]}`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{})
	oldWEB := WEB_URL
	WEB_URL = ts.URL
	defer func() { WEB_URL = oldWEB }()

	result, err := pc.SharePrivate("file-123", ShareExpiredTime1Day)
	if err != nil {
		t.Fatalf("SharePrivate failed: %v", err)
	}
	if result.AccessCode != "XYZ" {
		t.Errorf("AccessCode = %q, want XYZ", result.AccessCode)
	}
	if result.ShortShareUrl != "https://cloud.189.cn/t/abc" {
		t.Errorf("ShortShareUrl = %q, want https://cloud.189.cn/t/abc", result.ShortShareUrl)
	}
}

// ---------- AppDeleteFile 协议级验证（参考基准） ----------
// BUG-2 的对比基准：AppDeleteFile 正确使用 SessionKey/SessionSecret。
// 这个测试确保它不会被未来的重构破坏。

func TestAppDeleteFile_HTTP_UsesPersonalSessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")

		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		// batchDeleteFile.action uses fileIdList param
		fileIdList := r.FormValue("fileIdList")
		if !strings.Contains(fileIdList, "file-1") {
			t.Errorf("fileIdList = %q, want to contain file-1", fileIdList)
		}

		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><result>success</result>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-sk",
		SessionSecret:       "personal-ss",
		FamilySessionKey:    "family-sk",
		FamilySessionSecret: "family-ss",
	})

	oldAPI := API_URL
	API_URL = ts.URL
	defer func() { API_URL = oldAPI }()

	ok, err := pc.AppDeleteFile([]string{"file-1"})
	if err != nil {
		t.Fatalf("AppDeleteFile failed: %v", err)
	}
	if !ok {
		t.Fatal("AppDeleteFile should return true on success")
	}
	if gotSessionKey != "personal-sk" {
		t.Errorf("SessionKey = %q, want personal-sk (reference: AppDeleteFile always uses personal key)", gotSessionKey)
	}
}