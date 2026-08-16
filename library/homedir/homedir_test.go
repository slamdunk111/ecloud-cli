package homedir

import (
	"os"
	"testing"
)

func TestDir(t *testing.T) {
	// On macOS, HOME should be set
	os.Unsetenv("HOME")
	// Reset cache to force re-detection
	Reset()

	// macOS: HOME env var should be detected
	os.Setenv("HOME", "/tmp/testhome")
	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error = %v", err)
	}
	if dir != "/tmp/testhome" {
		t.Fatalf("Dir() = %q, want %q", dir, "/tmp/testhome")
	}
}

func TestExpand(t *testing.T) {
	os.Setenv("HOME", "/tmp/testhome")
	Reset()

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
	}{
		{"empty path", "", "", false},
		{"no tilde", "/usr/local", "/usr/local", false},
		{"tilde slash", "~/docs", "/tmp/testhome/docs", false},
		{"tilde only", "~", "/tmp/testhome", false},
		{"tilde no slash", "~user", "", true}, // cannot expand user-specific
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Reset()
			got, err := Expand(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("Expand(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("Expand(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestReset(t *testing.T) {
	os.Setenv("HOME", "/tmp/testhome")
	Reset()

	// First call caches
	_, _ = Dir()

	// Change HOME and reset cache
	os.Setenv("HOME", "/tmp/otherhome")
	Reset()

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error = %v", err)
	}
	if dir != "/tmp/otherhome" {
		t.Fatalf("Dir() = %q after reset, want %q", dir, "/tmp/otherhome")
	}
}
