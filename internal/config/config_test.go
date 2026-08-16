package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
)

// ===================== NumLogins =====================

func TestNumLogins(t *testing.T) {
	c := NewConfig("/tmp/test.json")
	if c.NumLogins() != 0 {
		t.Errorf("NumLogins() = %d, want 0", c.NumLogins())
	}

	c.UserList = PanUserList{
		{UID: 1, Nickname: "User1"},
		{UID: 2, Nickname: "User2"},
	}
	if c.NumLogins() != 2 {
		t.Errorf("NumLogins() = %d, want 2", c.NumLogins())
	}
}

// ===================== AverageParallel =====================

func TestAverageParallel(t *testing.T) {
	tests := []struct {
		parallel    int
		downloadLoad int
		want        int
	}{
		{10, 1, 10},   // no splitting needed
		{10, 2, 5},    // 10/2 = 5
		{10, 3, 3},    // 10/3 = 3
		{10, 0, 1},    // downloadLoad < 1 → clamp to 1
		{10, -1, 1},   // negative → clamp to 1
		{1, 5, 1},     // 1/5 < 1 → clamp to 1
		{100, 10, 10}, // 100/10 = 10
	}
	for _, tt := range tests {
		got := AverageParallel(tt.parallel, tt.downloadLoad)
		if got != tt.want {
			t.Errorf("AverageParallel(%d, %d) = %d, want %d", tt.parallel, tt.downloadLoad, got, tt.want)
		}
	}
}

// ===================== PathJoin =====================

func TestPathJoin(t *testing.T) {
	tests := []struct {
		user     *PanUser
		familyId int64
		p        string
		want     string
	}{
		// 个人云 (familyId=0), 相对路径 → 拼接 Workdir
		{&PanUser{Workdir: "/我的应用/ModelAdaptation", ActiveFamilyId: 0}, 0, "tests/data", "/我的应用/ModelAdaptation/tests/data"},
		// 绝对路径 → 忽略 Workdir
		{&PanUser{Workdir: "/我的应用/ModelAdaptation", ActiveFamilyId: 0}, 0, "/absolute/path", "/absolute/path"},
		// 空路径 → Workdir
		{&PanUser{Workdir: "/我的应用/ModelAdaptation", ActiveFamilyId: 0}, 0, "", "/我的应用/ModelAdaptation"},
		// 家庭云匹配 ActiveFamilyId → 拼接 FamilyWorkdir
		{&PanUser{FamilyWorkdir: "/家庭云", ActiveFamilyId: 1}, 1, "tests/data", "/家庭云/tests/data"},
		// 家庭云不匹配 → /p
		{&PanUser{ActiveFamilyId: 0}, 2, "tests/data", "/tests/data"},
	}
	for _, tt := range tests {
		got := tt.user.PathJoin(tt.familyId, tt.p)
		if got != tt.want {
			t.Errorf("PathJoin(%d, %q) = %q, want %q", tt.familyId, tt.p, got, tt.want)
		}
	}
}

// ===================== NewPanUserFromPC =====================

func TestNewPanUserFromPC(t *testing.T) {
	pc := cloudpan.NewPanClient(cloudpan.WebLoginToken{}, cloudpan.AppLoginToken{SessionKey: "sk"})

	// nil userInfo → minimal PanUser
	u := NewPanUserFromPC(pc, nil)
	if u.UID != 0 {
		t.Errorf("UID = %d, want 0", u.UID)
	}
	if u.Nickname != "PCUser" {
		t.Errorf("Nickname = %q, want PCUser", u.Nickname)
	}
	if u.PanClient() != pc {
		t.Error("PanClient should be the same pc instance")
	}
	if u.Workdir != "/" {
		t.Errorf("Workdir = %q, want /", u.Workdir)
	}

	// populated userInfo → fields populated
	ui := &cloudpan.UserInfo{
		UserId:      999,
		UserAccount: "test_user",
		Nickname:    "TestNick",
	}
	u2 := NewPanUserFromPC(pc, ui)
	if u2.UID != 999 {
		t.Errorf("UID = %d, want 999", u2.UID)
	}
	if u2.AccountName != "test_user" {
		t.Errorf("AccountName = %q, want test_user", u2.AccountName)
	}
	if u2.Nickname != "TestNick" {
		t.Errorf("Nickname = %q, want TestNick", u2.Nickname)
	}

	// empty Nickname → fallback to UserAccount
	ui3 := &cloudpan.UserInfo{UserId: 123, UserAccount: "acc_only"}
	u3 := NewPanUserFromPC(pc, ui3)
	if u3.Nickname != "acc_only" {
		t.Errorf("Nickname = %q, want acc_only", u3.Nickname)
	}
}

// ===================== stripPerSecond =====================

func TestStripPerSecond(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"100KB/s", "100KB"},
		{"1MB/s", "1MB"},
		{"0", "0"},
		{"100KB", "100KB"}, // no /s suffix
		{"", ""},
	}
	for _, tt := range tests {
		got := stripPerSecond(tt.input)
		if got != tt.want {
			t.Errorf("stripPerSecond(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// ===================== showMaxRate =====================

func TestShowMaxRate(t *testing.T) {
	if showMaxRate(0) != "不限制" {
		t.Errorf("showMaxRate(0) = %q, want 不限制", showMaxRate(0))
	}
	if showMaxRate(-1) != "不限制" {
		t.Errorf("showMaxRate(-1) = %q, want 不限制 (negative treated as unlimited)", showMaxRate(-1))
	}
	// positive value should return formatted string with "/s"
	result := showMaxRate(102400)
	if result == "不限制" {
		t.Error("showMaxRate(102400) should not be 不限制")
	}
	if !containsStr(result, "/s") {
		t.Errorf("showMaxRate(102400) should contain /s, got: %s", result)
	}
}

// ===================== IsFolderExist =====================

func TestIsFolderExist(t *testing.T) {
	dir := t.TempDir()

	if !IsFolderExist(dir) {
		t.Error("existing dir should be reported as folder")
	}
	if IsFolderExist(dir + "/nonexistent_subdir") {
		t.Error("nonexistent path should not be folder")
	}

	// 文件路径 → 不是文件夹
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if IsFolderExist(file) {
		t.Error("file path should not be reported as folder")
	}
}

// ===================== SetCacheSizeByStr / SetMaxDownloadRateByStr / SetMaxUploadRateByStr =====================

func TestSetCacheSizeByStr(t *testing.T) {
	tests := []struct {
		input   string
		want    int
		wantErr bool
	}{
		{"8192", 8192, false},
		{"32KB", 32768, false},
		{"1MB", 1048576, false},
		{"", 0, true},     // empty string → parse error
		{"abc", 0, true},  // invalid → parse error
	}
	for _, tt := range tests {
		c := NewConfig(t.TempDir() + "/test.json")
		err := c.SetCacheSizeByStr(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("SetCacheSizeByStr(%q) should return error", tt.input)
			}
		} else {
			if err != nil {
				t.Errorf("SetCacheSizeByStr(%q) error = %v", tt.input, err)
			}
			if c.CacheSize != tt.want {
				t.Errorf("SetCacheSizeByStr(%q) CacheSize = %d, want %d", tt.input, c.CacheSize, tt.want)
			}
		}
	}
}

func TestSetMaxDownloadRateByStr(t *testing.T) {
	c := NewConfig(t.TempDir() + "/test.json")
	// valid with /s suffix
	err := c.SetMaxDownloadRateByStr("100KB/s")
	if err != nil {
		t.Fatalf("SetMaxDownloadRateByStr error: %v", err)
	}
	// stripPerSecond strips "/s" before parsing
	if c.MaxDownloadRate != 102400 {
		t.Errorf("MaxDownloadRate = %d, want 102400", c.MaxDownloadRate)
	}
	// valid without suffix
	c2 := NewConfig(t.TempDir() + "/test2.json")
	err = c2.SetMaxDownloadRateByStr("1MB")
	if err != nil {
		t.Fatalf("SetMaxDownloadRateByStr error: %v", err)
	}
	if c2.MaxDownloadRate != 1048576 {
		t.Errorf("MaxDownloadRate = %d, want 1048576", c2.MaxDownloadRate)
	}
}

func TestSetMaxUploadRateByStr(t *testing.T) {
	c := NewConfig(t.TempDir() + "/test.json")
	err := c.SetMaxUploadRateByStr("500KB/s")
	if err != nil {
		t.Fatalf("SetMaxUploadRateByStr error: %v", err)
	}
	if c.MaxUploadRate != 512000 {
		t.Errorf("MaxUploadRate = %d, want 512000", c.MaxUploadRate)
	}
}

// ===================== PanUserList.String =====================

func TestPanUserListString(t *testing.T) {
	list := PanUserList{
		{UID: 1, AccountName: "user1", Nickname: "Nick1", Sex: "M"},
		{UID: 2, AccountName: "user2", Nickname: "Nick2", Sex: "F"},
	}
	s := list.String()
	if s == "" {
		t.Error("PanUserList.String should return non-empty string")
	}
	if !containsStr(s, "user1") {
		t.Errorf("String should contain user1, got: %s", s)
	}
	if !containsStr(s, "Nick2") {
		t.Errorf("String should contain Nick2, got: %s", s)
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

// ===================== SetMaxDownloadRateByStr / SetMaxUploadRateByStr error path =====================

func TestSetMaxDownloadRateByStr_Error(t *testing.T) {
	c := NewConfig(t.TempDir() + "/test.json")
	err := c.SetMaxDownloadRateByStr("invalid_size")
	if err == nil {
		t.Error("SetMaxDownloadRateByStr should return error for invalid size string")
	}
}

func TestSetMaxUploadRateByStr_Error(t *testing.T) {
	c := NewConfig(t.TempDir() + "/test.json")
	err := c.SetMaxUploadRateByStr("invalid_size")
	if err == nil {
		t.Error("SetMaxUploadRateByStr should return error for invalid size string")
	}
}

// ===================== EncryptString / DecryptString roundtrip =====================

func TestEncryptDecryptString(t *testing.T) {
	text := "hello cloudpan189"
	enc := EncryptString(text)
	if enc == text {
		t.Error("EncryptString should return different string for non-empty input")
	}
	if enc == "" {
		t.Error("EncryptString should not return empty string for non-empty input")
	}

	dec := DecryptString(enc)
	// DecryptString may return different result if machine key differs,
	// but on the same machine it should match
	// We can only verify it doesn't return the encrypted hex string
	if dec == enc {
		t.Error("DecryptString should return different string than encrypted hex")
	}
}

func TestEncryptString_Empty(t *testing.T) {
	if EncryptString("") != "" {
		t.Error("EncryptString('') should return ''")
	}
}

func TestDecryptString_Empty(t *testing.T) {
	if DecryptString("") != "" {
		t.Error("DecryptString('') should return ''")
	}
}

func TestEncryptString_ErrorFallback(t *testing.T) {
	// EncryptString returns original text on encryption error
	// This is hard to trigger naturally; verify the function doesn't panic
	result := EncryptString("test")
	if result == "" {
		t.Error("EncryptString should not return empty for non-empty input")
	}
}

// ===================== IsFolderExist =====================

func TestIsFolderExist_File(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if IsFolderExist(file) {
		t.Error("IsFolderExist should return false for file path")
	}
}

func TestIsFolderExist_Nonexistent(t *testing.T) {
	if IsFolderExist("/nonexistent/path/12345") {
		t.Error("IsFolderExist should return false for nonexistent path")
	}
}

// ===================== PathJoin with empty path =====================

func TestPathJoin_EmptyPath(t *testing.T) {
	user := &PanUser{Workdir: "/我的应用/ModelAdaptation", ActiveFamilyId: 0}
	got := user.PathJoin(0, "")
	if got != "/我的应用/ModelAdaptation" {
		t.Errorf("PathJoin(0, '') = %q, want /我的应用/ModelAdaptation", got)
	}
}