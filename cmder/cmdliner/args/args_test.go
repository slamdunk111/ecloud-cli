package args

import (
	"testing"
)

func TestIsQuote(t *testing.T) {
	tests := []struct {
		r    rune
		want bool
	}{
		{'\'', true},
		{'"', true},
		{'`', true},
		{'a', false},
		{' ', false},
		{'\\', false},
	}
	for _, tt := range tests {
		got := IsQuote(tt.r)
		if got != tt.want {
			t.Errorf("IsQuote(%q) = %v, want %v", tt.r, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"empty", "", nil},
		{"simple", "hello", []string{"hello"}},
		{"two args", "hello world", []string{"hello", "world"}},
		{"single quoted", "'hello world'", []string{"hello world"}},
		{"double quoted", `"hello world"`, []string{"hello world"}},
		{"backtick quoted", "`hello world`", []string{"hello world"}},
		{"escaped space", "hello\\ world", []string{"hello world"}},
		{"escaped quote", "hello\\'world", []string{"hello'world"}},
		{"mixed quotes", `a "b c" 'd e'`, []string{"a", "b c", "d e"}},
		{"extra spaces", "  hello   world  ", []string{"hello", "world"}},
		{"empty quotes", `"" ''`, []string{"", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Parse(tt.line)
			if len(got) != len(tt.want) {
				t.Errorf("Parse(%q) = %v, want %v", tt.line, got, tt.want)
				return
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("Parse(%q)[%d] = %q, want %q", tt.line, i, got[i], tt.want[i])
				}
			}
		})
	}
}
