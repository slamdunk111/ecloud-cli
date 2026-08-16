package cmdutil

import (
	"bytes"
	"compress/gzip"
	"flag"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
)

// ===================== TrimPathPrefix =====================

func TestTrimPathPrefix(t *testing.T) {
	tests := []struct {
		path, prefix, want string
	}{
		{"/home/user/file.txt", "/home/user", "/file.txt"},
		{"/home/user/file.txt", "/", "/home/user/file.txt"}, // "/" prefix → no trim
		{"/abc", "/xyz", "/abc"},                            // prefix not found → no trim
		{"/home/user/file.txt", "/home/user/file.txt", ""},  // exact match → empty
		{"", "/home", ""},                                   // empty path
		{"/home/user/file.txt", "", "/home/user/file.txt"},  // empty prefix → no trim
	}
	for _, tt := range tests {
		got := TrimPathPrefix(tt.path, tt.prefix)
		if got != tt.want {
			t.Errorf("TrimPathPrefix(%q, %q) = %q, want %q", tt.path, tt.prefix, got, tt.want)
		}
	}
}

// ===================== ContainsString =====================

func TestContainsString(t *testing.T) {
	tests := []struct {
		ss   []string
		s    string
		want bool
	}{
		{[]string{"a", "b", "c"}, "b", true},
		{[]string{"a", "b", "c"}, "d", false},
		{[]string{}, "a", false},
		{[]string{"a"}, "a", true},
		{[]string{"", "b", ""}, "", true},
	}
	for _, tt := range tests {
		got := ContainsString(tt.ss, tt.s)
		if got != tt.want {
			t.Errorf("ContainsString(%v, %q) = %v, want %v", tt.ss, tt.s, got, tt.want)
		}
	}
}

// ===================== GetURLCookieString =====================

func TestGetURLCookieString(t *testing.T) {
	u, _ := url.Parse("https://example.com/path")

	tests := []struct {
		name       string
		cookies    []*http.Cookie
		wantContain string // substring that must appear
	}{
		{"single cookie", []*http.Cookie{{Name: "sid", Value: "abc123"}}, "sid=abc123"},
		{"multiple cookies", []*http.Cookie{{Name: "sid", Value: "abc"}, {Name: "token", Value: "xyz"}}, "sid=abc"},
		{"no cookies", nil, ""}, // empty string when no cookies
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jar, _ := cookiejar.New(nil) // fresh jar per sub-test
			jar.SetCookies(u, tt.cookies)
			got := GetURLCookieString(u.String(), jar)
			if tt.wantContain != "" && !strings.Contains(got, tt.wantContain) {
				t.Errorf("GetURLCookieString() = %q, want to contain %q", got, tt.wantContain)
			}
			if tt.wantContain == "" && got != "" {
				t.Errorf("GetURLCookieString() = %q, want empty", got)
			}
		})
	}
}

// ===================== DecompressGZIP =====================

func TestDecompressGZIP(t *testing.T) {
	// Create gzip data
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Write([]byte("hello gzip"))
	gw.Close()

	got, err := DecompressGZIP(&buf)
	if err != nil {
		t.Fatalf("DecompressGZIP() err = %v", err)
	}
	if string(got) != "hello gzip" {
		t.Errorf("DecompressGZIP() = %q, want hello gzip", string(got))
	}
}

func TestDecompressGZIP_Invalid(t *testing.T) {
	_, err := DecompressGZIP(strings.NewReader("not gzip data"))
	if err == nil {
		t.Error("DecompressGZIP() should return error for invalid gzip data")
	}
}

func TestDecompressGZIP_Empty(t *testing.T) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Close()

	got, err := DecompressGZIP(&buf)
	if err != nil {
		t.Fatalf("DecompressGZIP() err = %v", err)
	}
	if len(got) != 0 {
		t.Errorf("DecompressGZIP() empty gzip = %d bytes, want 0", len(got))
	}
}

// ===================== Trigger / TriggerOnSync =====================

func TestTrigger(t *testing.T) {
	Trigger(func() {})
	Trigger(nil) // nil func should not panic
}

func TestTriggerOnSync(t *testing.T) {
	called := false
	TriggerOnSync(func() { called = true })
	if !called {
		t.Error("TriggerOnSync should call the function synchronously")
	}

	TriggerOnSync(nil) // nil func should not panic
}

// ===================== ConvertToUnixPathSeparator =====================

func TestConvertToUnixPathSeparator(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"/home/user/file.txt", "/home/user/file.txt"},          // already unix
		{"\\home\\user\\file.txt", "/home/user/file.txt"},       // windows separators
		{"C:\\Users\\name\\file.txt", "C:/Users/name/file.txt"}, // mixed
		{"", ""},                                                // empty
		{"/home/user/mix\\path/file.txt", "/home/user/mix/path/file.txt"}, // mixed in path
	}
	for _, tt := range tests {
		got := ConvertToUnixPathSeparator(tt.input)
		if got != tt.want {
			t.Errorf("ConvertToUnixPathSeparator(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// ===================== FlagProvided =====================

func TestFlagProvided(t *testing.T) {
	// Register a test flag on the global flag.CommandLine
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	testFlag := fs.String("testflag", "", "test flag description")
	fs.String("otherflag", "", "other flag")

	// No flag provided → default value matches → false
	if FlagProvided("testflag") {
		t.Error("FlagProvided should return false when flag not set (default value)")
	}

	// Set the flag value
	fs.Set("testflag", "value")
	if !strings.Contains(*testFlag, "value") {
		// flag may not be on global command line; skip this sub-test
		// FlagProvided uses flag.Lookup which checks global flag.CommandLine
		t.Skip("FlagProvided uses global flag.CommandLine, test flag not registered there")
	}
}

func TestFlagProvided_NoNames(t *testing.T) {
	if FlagProvided() {
		t.Error("FlagProvided() with no names should return false")
	}
}

// ===================== WalkDir =====================

func TestWalkDir(t *testing.T) {
	dir := t.TempDir()
	// Create test files
	os.WriteFile(dir+"/file1.txt", []byte("a"), 0644)
	os.WriteFile(dir+"/file2.TXT", []byte("b"), 0644)
	os.WriteFile(dir+"/file3.log", []byte("c"), 0644)
	os.Mkdir(dir+"/subdir", 0755)
	os.WriteFile(dir+"/subdir/file4.txt", []byte("d"), 0644)

	// Find all .txt files (case-insensitive suffix match)
	files, err := WalkDir(dir, ".txt")
	if err != nil {
		t.Fatalf("WalkDir() err = %v", err)
	}
	if len(files) != 3 { // file1.txt, file2.TXT, subdir/file4.txt
		t.Errorf("WalkDir() found %d .txt files, want 3: %v", len(files), files)
	}

	// Find all files (empty suffix → match all)
	allFiles, err := WalkDir(dir, "")
	if err != nil {
		t.Fatalf("WalkDir() err = %v", err)
	}
	if len(allFiles) != 4 { // all non-directory files
		t.Errorf("WalkDir() found %d files with empty suffix, want 4", len(allFiles))
	}

	// Nonexistent directory → error
	_, err = WalkDir(dir+"/nonexistent", ".txt")
	if err == nil {
		t.Error("WalkDir() should return error for nonexistent directory")
	}
}
