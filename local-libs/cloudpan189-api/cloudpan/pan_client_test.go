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
	"net/url"
	"testing"
)

// ---------- isSameOrTrustedDomain ----------

func TestIsSameOrTrustedDomain_SameHost(t *testing.T) {
	a, _ := url.Parse("https://api.cloud.189.cn")
	b, _ := url.Parse("https://api.cloud.189.cn")
	if !isSameOrTrustedDomain(a, b) {
		t.Error("same host should be trusted")
	}
}

func TestIsSameOrTrustedDomain_SameDomainDifferentSubdomain(t *testing.T) {
	a, _ := url.Parse("https://api.cloud.189.cn")
	b, _ := url.Parse("https://upload.cloud.189.cn")
	if !isSameOrTrustedDomain(a, b) {
		t.Error("subdomains of .cloud.189.cn should be trusted")
	}
}

func TestIsSameOrTrustedDomain_Trusted189Cn(t *testing.T) {
	a, _ := url.Parse("https://api.cloud.189.cn")
	b, _ := url.Parse("https://cdn.189.cn")
	if !isSameOrTrustedDomain(a, b) {
		t.Error(".189.cn should be trusted")
	}
}

func TestIsSameOrTrustedDomain_CrossDomain(t *testing.T) {
	a, _ := url.Parse("https://api.cloud.189.cn")
	b, _ := url.Parse("https://example.com")
	if isSameOrTrustedDomain(a, b) {
		t.Error("cross-domain should not be trusted")
	}
}

func TestIsSameOrTrustedDomain_UntrustedDomain(t *testing.T) {
	a, _ := url.Parse("https://api.cloud.189.cn")
	b, _ := url.Parse("https://malicious.evil.com")
	if isSameOrTrustedDomain(a, b) {
		t.Error("unrelated domain should not be trusted")
	}
}

// ---------- CheckRedirect domain constraint ----------

// checkRedirectForTest mirrors the CheckRedirect logic in NewPanClient.
func checkRedirectForTest(req *http.Request, via []*http.Request) error {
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

func TestCheckRedirect_SameDomain_CopiesAuthHeaders(t *testing.T) {
	// Simulate a same-domain redirect by calling checkRedirectForTest directly
	origReq, _ := http.NewRequest("GET", "https://api.cloud.189.cn/upload", nil)
	origReq.Header.Set("SessionKey", "test-session-key")
	origReq.Header.Set("Signature", "test-signature")

	redirectReq, _ := http.NewRequest("PUT", "https://cdn.cloud.189.cn/redirect", nil)

	err := checkRedirectForTest(redirectReq, []*http.Request{origReq})
	if err != nil {
		t.Fatal(err)
	}

	if redirectReq.Header.Get("SessionKey") != "test-session-key" {
		t.Error("SessionKey should be copied on same-domain redirect")
	}
	if redirectReq.Header.Get("Signature") != "test-signature" {
		t.Error("Signature should be copied on same-domain redirect")
	}
}

func TestCheckRedirect_CrossDomain_DoesNotCopyAuthHeaders(t *testing.T) {
	// Simulate a cross-domain redirect
	origReq, _ := http.NewRequest("GET", "https://api.cloud.189.cn/upload", nil)
	origReq.Header.Set("SessionKey", "secret-session-key")
	origReq.Header.Set("Signature", "secret-signature")
	origReq.Header.Set("X-Custom-Auth", "custom-value")

	redirectReq, _ := http.NewRequest("PUT", "https://evil.com/steal", nil)

	err := checkRedirectForTest(redirectReq, []*http.Request{origReq})
	if err != nil {
		t.Fatal(err)
	}

	if val := redirectReq.Header.Get("SessionKey"); val != "" {
		t.Errorf("SessionKey should NOT be copied cross-domain, got %q", val)
	}
	if val := redirectReq.Header.Get("Signature"); val != "" {
		t.Errorf("Signature should NOT be copied cross-domain, got %q", val)
	}
	if val := redirectReq.Header.Get("X-Custom-Auth"); val != "" {
		t.Errorf("X-Custom-Auth should NOT be copied cross-domain, got %q", val)
	}
}

func TestCheckRedirect_SameDomain_DoesNotOverwriteExistingHeader(t *testing.T) {
	// If redirect target already has a header, don't overwrite it
	origReq, _ := http.NewRequest("GET", "https://api.cloud.189.cn/upload", nil)
	origReq.Header.Set("SessionKey", "original-key")

	redirectReq, _ := http.NewRequest("PUT", "https://api.cloud.189.cn/redirect", nil)
	redirectReq.Header.Set("SessionKey", "new-key")

	err := checkRedirectForTest(redirectReq, []*http.Request{origReq})
	if err != nil {
		t.Fatal(err)
	}

	if redirectReq.Header.Get("SessionKey") != "new-key" {
		t.Error("existing header should not be overwritten")
	}
}
