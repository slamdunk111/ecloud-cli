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

	"github.com/tickstep/cloudpan189-api/cloudpan/apierror"
)

// xmlErrorServer 返回指定 XML body 的 httptest server（Content-Type: application/xml）。
func xmlErrorServer(t *testing.T, xmlBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml;charset=UTF-8")
		w.Write([]byte(xmlBody))
	}))
}

// xmlBodyReadCloser 实现 io.ReadCloser，用于 mock http.Response.Body。
type xmlBodyReadCloser struct {
	reader *strings.Reader
}

func (r *xmlBodyReadCloser) Read(p []byte) (int, error) { return r.reader.Read(p) }
func (r *xmlBodyReadCloser) Close() error               { return nil }

// newXMLResponse 从 XML 字符串构造 *http.Response（HTTP 200 + XML body）。
func newXMLResponse(xmlBody string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       &xmlBodyReadCloser{reader: strings.NewReader(xmlBody)},
		Header:     http.Header{"Content-Type": []string{"application/xml;charset=UTF-8"}},
	}
}

// ---------- AppUploadFileData ----------

func TestAppUploadFileData_StatusVerifyFailed(t *testing.T) {
	pc := &PanClient{appToken: AppLoginToken{SessionKey: "test", SessionSecret: "test"}}
	mockUpload := func(method, url string, headers map[string]string) (*http.Response, error) {
		return newXMLResponse("<error><code>UploadFileStatusVerifyFailed</code><message>上传文件校验失败</message></error>"), nil
	}
	err := pc.AppUploadFileData(
		"http://example.com/upload", "fileId123", "reqId123",
		&AppFileUploadRange{Offset: 0, Len: 100}, mockUpload,
	)
	if err == nil {
		t.Fatal("expected ApiError for UploadFileStatusVerifyFailed, got nil")
	}
	// AppUploadFileData default 分支使用 NewFailedApiError（string code 无法映射 ApiCode int）
	if err.Code != apierror.ApiCodeFailed {
		t.Errorf("expected code %d (ApiCodeFailed), got %d", apierror.ApiCodeFailed, err.Code)
	}
	if err.Err != "上传文件校验失败" {
		t.Errorf("expected message '上传文件校验失败', got %q", err.Err)
	}
}

func TestAppUploadFileData_OffsetVerifyFailed(t *testing.T) {
	pc := &PanClient{appToken: AppLoginToken{SessionKey: "test", SessionSecret: "test"}}
	mockUpload := func(method, url string, headers map[string]string) (*http.Response, error) {
		return newXMLResponse("<error><code>UploadOffsetVerifyFailed</code><message>偏移校验失败</message></error>"), nil
	}
	err := pc.AppUploadFileData(
		"http://example.com/upload", "fileId123", "reqId123",
		&AppFileUploadRange{Offset: 0, Len: 100}, mockUpload,
	)
	if err == nil {
		t.Fatal("expected ApiError for UploadOffsetVerifyFailed, got nil")
	}
	if err.Code != apierror.ApiCodeFailed {
		t.Errorf("expected code %d (ApiCodeFailed), got %d", apierror.ApiCodeFailed, err.Code)
	}
	if err.Err != "偏移校验失败" {
		t.Errorf("expected message '偏移校验失败', got %q", err.Err)
	}
}

func TestAppUploadFileData_SuccessResponse(t *testing.T) {
	pc := &PanClient{appToken: AppLoginToken{SessionKey: "test", SessionSecret: "test"}}
	mockUpload := func(method, url string, headers map[string]string) (*http.Response, error) {
		return newXMLResponse("<uploadFile><uploadFileId>xxx</uploadFileId></uploadFile>"), nil
	}
	err := pc.AppUploadFileData(
		"http://example.com/upload", "fileId123", "reqId123",
		&AppFileUploadRange{Offset: 0, Len: 100}, mockUpload,
	)
	if err != nil {
		t.Fatalf("expected nil for success response, got %v", err)
	}
}

// ---------- AppUploadFileCommit ----------

func TestAppUploadFileCommit_StatusVerifyFailed(t *testing.T) {
	srv := xmlErrorServer(t, "<error><code>UploadFileStatusVerifyFailed</code><message>上传文件校验失败</message></error>")
	defer srv.Close()

	origAPI := API_URL
	API_URL = srv.URL
	t.Cleanup(func() { API_URL = origAPI })

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{SessionKey: "test", SessionSecret: "test"})
	_, err := pc.AppUploadFileCommitOverwrite(srv.URL+"/commit", "fileId123", "reqId123", false)
	if err == nil {
		t.Fatal("expected ApiError for UploadFileStatusVerifyFailed, got nil")
	}
	if err.Code != apierror.ApiCodeUploadFileStatusVerifyFailed {
		t.Errorf("expected code %d, got %d", apierror.ApiCodeUploadFileStatusVerifyFailed, err.Code)
	}
}

func TestAppUploadFileCommit_FileNotFound(t *testing.T) {
	srv := xmlErrorServer(t, "<error><code>UploadFileNotFound</code><message>文件不存在</message></error>")
	defer srv.Close()

	origAPI := API_URL
	API_URL = srv.URL
	t.Cleanup(func() { API_URL = origAPI })

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{SessionKey: "test", SessionSecret: "test"})
	_, err := pc.AppUploadFileCommitOverwrite(srv.URL+"/commit", "fileId123", "reqId123", false)
	if err == nil {
		t.Fatal("expected ApiError for UploadFileNotFound, got nil")
	}
	if err.Code != apierror.ApiCodeUploadFileNotFound {
		t.Errorf("expected code %d, got %d", apierror.ApiCodeUploadFileNotFound, err.Code)
	}
}

// ---------- AppGetUploadFileStatus ----------

func TestAppGetUploadFileStatus_ErrorRoot_StatusVerifyFailed(t *testing.T) {
	srv := xmlErrorServer(t, "<error><code>UploadFileStatusVerifyFailed</code><message>上传文件校验失败</message></error>")
	defer srv.Close()

	origAPI := API_URL
	API_URL = srv.URL
	t.Cleanup(func() { API_URL = origAPI })

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{SessionKey: "test", SessionSecret: "test"})
	_, err := pc.AppGetUploadFileStatus("fileId123")
	if err == nil {
		t.Fatal("expected ApiError for UploadFileStatusVerifyFailed, got nil")
	}
	if err.Code != apierror.ApiCodeUploadFileStatusVerifyFailed {
		t.Errorf("expected code %d, got %d", apierror.ApiCodeUploadFileStatusVerifyFailed, err.Code)
	}
}

func TestAppGetUploadFileStatus_ErrorRoot_NotFound(t *testing.T) {
	srv := xmlErrorServer(t, "<error><code>UploadFileNotFound</code><message>文件不存在</message></error>")
	defer srv.Close()

	origAPI := API_URL
	API_URL = srv.URL
	t.Cleanup(func() { API_URL = origAPI })

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{SessionKey: "test", SessionSecret: "test"})
	_, err := pc.AppGetUploadFileStatus("fileId123")
	if err == nil {
		t.Fatal("expected ApiError for UploadFileNotFound, got nil")
	}
	if err.Code != apierror.ApiCodeUploadFileNotFound {
		t.Errorf("expected code %d, got %d", apierror.ApiCodeUploadFileNotFound, err.Code)
	}
}

func TestAppGetUploadFileStatus_SuccessResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml;charset=UTF-8")
		w.Write([]byte("<uploadFile><uploadFileId>xxx</uploadFileId><size>1024</size></uploadFile>"))
	}))
	defer srv.Close()

	origAPI := API_URL
	API_URL = srv.URL
	t.Cleanup(func() { API_URL = origAPI })

	pc := NewPanClient(WebLoginToken{}, AppLoginToken{SessionKey: "test", SessionSecret: "test"})
	result, err := pc.AppGetUploadFileStatus("fileId123")
	if err != nil {
		t.Fatalf("expected nil for success response, got %v", err)
	}
	if result.UploadFileId != "xxx" {
		t.Errorf("expected UploadFileId=xxx, got %s", result.UploadFileId)
	}
}
