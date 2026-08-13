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

// ---------- batchTaskSessionKeys ----------

func TestBatchTaskSessionKeys_PersonalCloud_UsesSessionKey(t *testing.T) {
	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:         "personal-session-key",
		SessionSecret:      "personal-session-secret",
		FamilySessionKey:   "family-session-key",
		FamilySessionSecret: "family-session-secret",
	})
	sk, ss := pc.batchTaskSessionKeys(0)
	if sk != "personal-session-key" {
		t.Errorf("expected personal SessionKey, got: %s", sk)
	}
	if ss != "personal-session-secret" {
		t.Errorf("expected personal SessionSecret, got: %s", ss)
	}
}

func TestBatchTaskSessionKeys_FamilyCloud_UsesFamilySessionKey(t *testing.T) {
	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:         "personal-session-key",
		SessionSecret:      "personal-session-secret",
		FamilySessionKey:   "family-session-key",
		FamilySessionSecret: "family-session-secret",
	})
	sk, ss := pc.batchTaskSessionKeys(123)
	if sk != "family-session-key" {
		t.Errorf("expected family SessionKey, got: %s", sk)
	}
	if ss != "family-session-secret" {
		t.Errorf("expected family SessionSecret, got: %s", ss)
	}
}

// ---------- AppCreateBatchKey session key selection ----------

func TestAppCreateBatchTask_PersonalCloud_UsesPersonalSessionKey(t *testing.T) {
	// Verify that the Signature header uses personal SessionKey/SessionSecret
	// when familyId=0, by intercepting the outgoing request.
	var gotSessionKey, gotSignature string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")
		// Signature is HMAC(sessionSecret, sessionKey + method + url + date)
		gotSignature = r.Header.Get("Signature")

		// Return a minimal valid XML response
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><uploadFile><taskId>test-task-1</taskId></uploadFile>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-session-key",
		SessionSecret:       "personal-session-secret",
		FamilySessionKey:    "family-session-key",
		FamilySessionSecret: "family-session-secret",
	})
	// Override API_URL to point to our test server
	origAPIURL := API_URL
	API_URL = ts.URL
	defer func() { API_URL = origAPIURL }()

	param := &BatchTaskParam{
		TypeFlag:  BatchTaskTypeDelete,
		TaskInfos: BatchTaskInfoList{},
	}
	taskId, err := pc.AppCreateBatchTask(0, param)
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "test-task-1" {
		t.Errorf("expected taskId 'test-task-1', got: %s", taskId)
	}
	if gotSessionKey != "personal-session-key" {
		t.Errorf("expected SessionKey 'personal-session-key', got: %s", gotSessionKey)
	}
	if gotSignature == "" {
		t.Errorf("expected Signature to be computed from personal SessionSecret")
	}
}

func TestAppCreateBatchTask_FamilyCloud_UsesFamilySessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><uploadFile><taskId>test-task-2</taskId></uploadFile>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-session-key",
		SessionSecret:       "personal-session-secret",
		FamilySessionKey:    "family-session-key",
		FamilySessionSecret: "family-session-secret",
	})
	origAPIURL := API_URL
	API_URL = ts.URL
	defer func() { API_URL = origAPIURL }()

	param := &BatchTaskParam{
		TypeFlag:  BatchTaskTypeDelete,
		TaskInfos: BatchTaskInfoList{},
	}
	taskId, err := pc.AppCreateBatchTask(99, param)
	if err != nil {
		t.Fatalf("AppCreateBatchTask failed: %v", err)
	}
	if taskId != "test-task-2" {
		t.Errorf("expected taskId 'test-task-2', got: %s", taskId)
	}
	if gotSessionKey != "family-session-key" {
		t.Errorf("expected SessionKey 'family-session-key' for family cloud, got: %s", gotSessionKey)
	}
}

// ---------- AppCheckBatchTask session key selection ----------

func TestAppCheckBatchTask_PersonalCloud_UsesPersonalSessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><checkTaskResult><taskId>test-task-1</taskId><taskStatus>4</taskStatus></checkTaskResult>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-session-key",
		SessionSecret:       "personal-session-secret",
		FamilySessionKey:    "family-session-key",
		FamilySessionSecret: "family-session-secret",
	})
	origAPIURL := API_URL
	API_URL = ts.URL
	defer func() { API_URL = origAPIURL }()

	result, err := pc.AppCheckBatchTask(0, BatchTaskTypeDelete, "test-task-1")
	if err != nil {
		t.Fatalf("AppCheckBatchTask failed: %v", err)
	}
	if result.TaskId != "test-task-1" {
		t.Errorf("expected taskId 'test-task-1', got: %s", result.TaskId)
	}
	if gotSessionKey != "personal-session-key" {
		t.Errorf("expected SessionKey 'personal-session-key', got: %s", gotSessionKey)
	}
}

func TestAppCheckBatchTask_FamilyCloud_UsesFamilySessionKey(t *testing.T) {
	var gotSessionKey string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSessionKey = r.Header.Get("SessionKey")
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><checkTaskResult><taskId>test-task-2</taskId><taskStatus>4</taskStatus></checkTaskResult>`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:          "personal-session-key",
		SessionSecret:       "personal-session-secret",
		FamilySessionKey:    "family-session-key",
		FamilySessionSecret: "family-session-secret",
	})
	origAPIURL := API_URL
	API_URL = ts.URL
	defer func() { API_URL = origAPIURL }()

	result, err := pc.AppCheckBatchTask(99, BatchTaskTypeDelete, "test-task-2")
	if err != nil {
		t.Fatalf("AppCheckBatchTask failed: %v", err)
	}
	if result.TaskId != "test-task-2" {
		t.Errorf("expected taskId 'test-task-2', got: %s", result.TaskId)
	}
	if gotSessionKey != "family-session-key" {
		t.Errorf("expected SessionKey 'family-session-key' for family cloud, got: %s", gotSessionKey)
	}
}

// ---------- BUG-3: SharePrivate empty list guard ----------

func TestSharePrivate_EmptyShareLinkList_ReturnsError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json;charset=UTF-8")
		// Return response with empty shareLinkList
		w.Write([]byte(`{"res_code":0,"res_message":"success","shareLinkList":[]}`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{})
	// Override WEB_URL to point to our test server
	origWEBURL := WEB_URL
	WEB_URL = ts.URL
	defer func() { WEB_URL = origWEBURL }()

	result, err := pc.SharePrivate("some-file-id", ShareExpiredTime1Day)
	if err == nil {
		t.Fatal("expected error for empty shareLinkList, got nil")
	}
	if result != nil {
		t.Errorf("expected nil result, got: %v", result)
	}
	if !strings.Contains(err.Error(), "分享链接列表为空") {
		t.Errorf("expected error message containing '分享链接列表为空', got: %v", err)
	}
}

func TestSharePrivate_ValidShareLinkList_ReturnsResult(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json;charset=UTF-8")
		w.Write([]byte(`{"res_code":0,"res_message":"success","shareLinkList":[{"accessCode":"abc123","url":"https://cloud.189.cn/t/xyz","fileId":12345,"shareId":67890}]}`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{})
	origWEBURL := WEB_URL
	WEB_URL = ts.URL
	defer func() { WEB_URL = origWEBURL }()

	result, err := pc.SharePrivate("some-file-id", ShareExpiredTime1Day)
	if err != nil {
		t.Fatalf("SharePrivate failed: %v", err)
	}
	if result.AccessCode != "abc123" {
		t.Errorf("expected AccessCode 'abc123', got: %s", result.AccessCode)
	}
	if result.ShortShareUrl != "https://cloud.189.cn/t/xyz" {
		t.Errorf("expected ShortShareUrl 'https://cloud.189.cn/t/xyz', got: %s", result.ShortShareUrl)
	}
}

// ---------- XML parsing edge cases ----------

func TestAppCheckBatchTask_XMLParseFailure(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		// Return invalid XML
		w.Write([]byte(`not valid xml`))
	}))
	defer ts.Close()

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{
		SessionKey:    "sk",
		SessionSecret: "ss",
	})
	origAPIURL := API_URL
	API_URL = ts.URL
	defer func() { API_URL = origAPIURL }()

	_, err := pc.AppCheckBatchTask(0, BatchTaskTypeDelete, "task-1")
	if err == nil {
		t.Fatal("expected error for invalid XML, got nil")
	}
}