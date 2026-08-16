package utils

import (
	"bytes"
	"compress/gzip"
	"flag"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestTrimPathPrefix(t *testing.T) {
	tests := []struct {
		path     string
		prefix   string
		want     string
	}{
		{"/app/data/file.txt", "/app", "/data/file.txt"}, // TrimPrefix keeps leading slash
		{"/app/data/file.txt", "/", "/app/data/file.txt"}, // root prefix returns unchanged
		{"/data/file.txt", "/app", "/data/file.txt"},      // no match returns unchanged
		{"file.txt", "/app", "file.txt"},
	}
	for _, tt := range tests {
		got := TrimPathPrefix(tt.path, tt.prefix)
		if got != tt.want {
			t.Errorf("TrimPathPrefix(%q, %q) = %q, want %q", tt.path, tt.prefix, got, tt.want)
		}
	}
}

func TestContainsString(t *testing.T) {
	tests := []struct {
		ss   []string
		s    string
		want bool
	}{
		{[]string{"a", "b", "c"}, "b", true},
		{[]string{"a", "b", "c"}, "d", false},
		{nil, "a", false},
		{[]string{}, "a", false},
	}
	for _, tt := range tests {
		got := ContainsString(tt.ss, tt.s)
		if got != tt.want {
			t.Errorf("ContainsString(%v, %q) = %v, want %v", tt.ss, tt.s, got, tt.want)
		}
	}
}

func TestGetURLCookieString(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse("https://example.com")
	jar.SetCookies(u, []*http.Cookie{
		{Name: "session", Value: "abc123"},
		{Name: "user", Value: "test"},
	})

	got := GetURLCookieString("https://example.com", jar)
	if !strings.Contains(got, "session=abc123") {
		t.Errorf("GetURLCookieString missing session cookie: %q", got)
	}
	if !strings.Contains(got, "user=test") {
		t.Errorf("GetURLCookieString missing user cookie: %q", got)
	}
}

func TestDecompressGZIP(t *testing.T) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Write([]byte("hello world"))
	gw.Close()

	result, err := DecompressGZIP(&buf)
	if err != nil {
		t.Fatalf("DecompressGZIP error = %v", err)
	}
	if string(result) != "hello world" {
		t.Errorf("DecompressGZIP = %q, want %q", string(result), "hello world")
	}
}

func TestFlagProvided(t *testing.T) {
	// Test with no flags registered
	if FlagProvided("nonexistent") {
		t.Error("FlagProvided should return false for nonexistent flag")
	}

	// Register a test flag
	flag.String("testflag", "", "test flag")

	// Not provided (default value)
	if FlagProvided("testflag") {
		t.Error("FlagProvided should return false when flag has default value")
	}

	// Provided
	flag.Set("testflag", "value")
	if !FlagProvided("testflag") {
		t.Error("FlagProvided should return true when flag is set")
	}

	// Empty names
	if FlagProvided() {
		t.Error("FlagProvided should return false with empty names")
	}
}

func TestTrigger(t *testing.T) {
	var wg sync.WaitGroup
	called := false
	f := func() { called = true; wg.Done() }
	wg.Add(1)
	Trigger(f)
	wg.Wait()
	if !called {
		t.Error("Trigger should have called the function")
	}
}

func TestTriggerOnSync(t *testing.T) {
	called := false
	f := func() { called = true }
	TriggerOnSync(f)
	if !called {
		t.Error("TriggerOnSync should have called the function synchronously")
	}
}

func TestTriggerNil(t *testing.T) {
	Trigger(nil)   // should not panic
	TriggerOnSync(nil) // should not panic
}

func TestParseVersionNum(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"1.0.0", 10000},
		{"1.2.3", 10203},
		{"2.0.0", 20000},
		{"1.0.0-dev", 10000},  // -dev stripped
		{"v1.0.0", 10000},     // v prefix stripped
	}
	for _, tt := range tests {
		got := ParseVersionNum(tt.input)
		if got != tt.want {
			t.Errorf("ParseVersionNum(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestIsExcludeFile(t *testing.T) {
	tests := []struct {
		filePath     string
		excludeNames *[]string
		want         bool
	}{
		{"/data/file.txt", &[]string{}, false},
		{"/data/file.txt", nil, false},
		{"/data/.gitignore", &[]string{".git.*"}, true},
		{"/data/readme.md", &[]string{".*\\.md"}, true},
		{"/data/file.txt", &[]string{".*\\.md"}, false},
		{"/data/test.go", &[]string{".*\\.go$"}, true},
	}
	for _, tt := range tests {
		got := IsExcludeFile(tt.filePath, tt.excludeNames)
		if got != tt.want {
			t.Errorf("IsExcludeFile(%q, %v) = %v, want %v", tt.filePath, tt.excludeNames, got, tt.want)
		}
	}
}
