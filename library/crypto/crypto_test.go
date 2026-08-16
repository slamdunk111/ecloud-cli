package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

// ===================== CryptoMethodSupport =====================

func TestCryptoMethodSupport(t *testing.T) {
	tests := []struct {
		method string
		want   bool
	}{
		// supported CTR modes
		{"aes-128-ctr", true},
		{"aes-192-ctr", true},
		{"aes-256-ctr", true},
		// supported CFB modes
		{"aes-128-cfb", true},
		{"aes-192-cfb", true},
		{"aes-256-cfb", true},
		// supported OFB modes
		{"aes-128-ofb", true},
		{"aes-192-ofb", true},
		{"aes-256-ofb", true},
		// unsupported methods
		{"aes-128-ecb", false},
		{"aes-256-cbc", false},
		{"des", false},
		{"", false},
		{"unknown", false},
	}
	for _, tt := range tests {
		got := CryptoMethodSupport(tt.method)
		if got != tt.want {
			t.Errorf("CryptoMethodSupport(%q) = %v, want %v", tt.method, got, tt.want)
		}
	}
}

// ===================== EncryptFile + DecryptFile roundtrip =====================

func TestEncryptDecryptRoundtrip(t *testing.T) {
	dir := t.TempDir()
	origPath := filepath.Join(dir, "secret.txt")
	origData := []byte("hello cloudpan189 encrypt test")
	if err := os.WriteFile(origPath, origData, 0644); err != nil {
		t.Fatalf("write orig file: %v", err)
	}

	key := make([]byte, 32) // aes-256 needs 32-byte key
	for i := range key {
		key[i] = byte(i)
	}

	// Encrypt
	encPath, err := EncryptFile("aes-256-ctr", key, origPath, false)
	if err != nil {
		t.Fatalf("EncryptFile() err = %v", err)
	}
	defer os.Remove(encPath)

	// Verify encrypted file exists and has different content
	encData, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatalf("read enc file: %v", err)
	}
	if string(encData) == string(origData) {
		t.Error("Encrypted file should have different content than original")
	}

	// Decrypt
	decPath, err := DecryptFile("aes-256-ctr", key, encPath, false)
	if err != nil {
		t.Fatalf("DecryptFile() err = %v", err)
	}
	defer os.Remove(decPath)

	// Verify decrypted content matches original
	decData, err := os.ReadFile(decPath)
	if err != nil {
		t.Fatalf("read dec file: %v", err)
	}
	if string(decData) != string(origData) {
		t.Errorf("DecryptFile() data = %q, want %q", string(decData), string(origData))
	}
}

func TestEncryptFile_UnsupportedMethod(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	_, err := EncryptFile("des", []byte("12345678"), path, false)
	if err == nil {
		t.Error("EncryptFile() should return error for unsupported method")
	}
	if !containsStr(err.Error(), "unknown encrypt method") {
		t.Errorf("err should contain 'unknown encrypt method', got: %v", err)
	}
}

func TestDecryptFile_UnsupportedMethod(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.encrypt")
	if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	_, err := DecryptFile("des", []byte("12345678"), path, false)
	if err == nil {
		t.Error("DecryptFile() should return error for unsupported method")
	}
	if !containsStr(err.Error(), "unknown decrypt method") {
		t.Errorf("err should contain 'unknown decrypt method', got: %v", err)
	}
}

func TestEncryptFile_Nonexistent(t *testing.T) {
	_, err := EncryptFile("aes-256-ctr", []byte{0}, "/nonexistent/path.txt", false)
	if err == nil {
		t.Error("EncryptFile() should return error for nonexistent file")
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
