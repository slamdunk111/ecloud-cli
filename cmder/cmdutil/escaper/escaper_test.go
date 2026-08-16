package escaper

import (
	"testing"
)

func TestEscapeByRuneFunc(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		runeFunc RuneFunc
		want     string
	}{
		{"nil func", "hello", nil, "hello"},
		{"no match", "hello", func(r rune) bool { return r == 'x' }, "hello"},
		{"escape space", "hello world", func(r rune) bool { return r == ' ' }, "hello\\ world"},
		{"escape multiple", "a b c", func(r rune) bool { return r == ' ' || r == 'b' }, "a\\ \\b\\ c"},
		{"already escaped", "hello\\ world", func(r rune) bool { return r == ' ' }, "hello\\ world"},
		{"empty string", "", func(r rune) bool { return r == ' ' }, ""},
		{"escape quote", `he"l"lo`, func(r rune) bool { return r == '"' }, `he\"l\"lo`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EscapeByRuneFunc(tt.s, tt.runeFunc)
			if got != tt.want {
				t.Errorf("EscapeByRuneFunc(%q) = %q, want %q", tt.s, got, tt.want)
			}
		})
	}
}

func TestEscape(t *testing.T) {
	got := Escape("hello world", []rune{' '})
	want := "hello\\ world"
	if got != want {
		t.Errorf("Escape = %q, want %q", got, want)
	}
}

func TestEscapeStrings(t *testing.T) {
	ss := []string{"hello world", "foo bar"}
	EscapeStrings(ss, []rune{' '})
	want := []string{"hello\\ world", "foo\\ bar"}
	for i, s := range ss {
		if s != want[i] {
			t.Errorf("EscapeStrings[%d] = %q, want %q", i, s, want[i])
		}
	}
}

func TestEscapeStringsByRuneFunc(t *testing.T) {
	ss := []string{"hello world", "foo bar"}
	EscapeStringsByRuneFunc(ss, func(r rune) bool { return r == ' ' })
	want := []string{"hello\\ world", "foo\\ bar"}
	for i, s := range ss {
		if s != want[i] {
			t.Errorf("EscapeStringsByRuneFunc[%d] = %q, want %q", i, s, want[i])
		}
	}
}
