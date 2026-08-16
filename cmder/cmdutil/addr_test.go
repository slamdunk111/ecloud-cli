package cmdutil

import (
	"testing"
)

func TestParseHost(t *testing.T) {
	tests := []struct {
		addr   string
		want   string
	}{
		{"192.168.1.1:8080", "192.168.1.1"},
		{"[::1]:8080", "::1"},
		{"example.com:443", "example.com"},
		{"localhost", "localhost"}, // no port → return as-is
		{":8080", ""},             // empty host
	}
	for _, tt := range tests {
		got := ParseHost(tt.addr)
		if got != tt.want {
			t.Errorf("ParseHost(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}