package auth

import (
	"os"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/stretchr/testify/assert"
)

func TestSaveAndLoadToken(t *testing.T) {
	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "test_session_key",
					SessionSecret:        "test_secret",
					FamilySessionKey:     "test_family_key",
					FamilySessionSecret:  "test_family_secret",
					AccessToken:          "test_access_token",
					RefreshToken:         "test_refresh_token",
					SskAccessToken:       "test_ssk_token",
					SskAccessTokenExpiresIn: time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
				Nickname:    "TestUser",
				LastLogin:   time.Now().UnixMilli(),
				LastRefresh: time.Now().UnixMilli(),
			},
		},
		ActiveUser: "13812345678",
	}

	tmpDir := t.TempDir()
	cachePath := tmpDir + "/pc_token_cache.json"

	err := SavePCTokenCache(cachePath, cache)
	assert.NoError(t, err)

	loaded, err := LoadPCTokenCache(cachePath)
	assert.NoError(t, err)
	assert.Equal(t, cache.Version, loaded.Version)
	assert.Equal(t, "TestUser", loaded.Users["13812345678"].Nickname)
	assert.Equal(t, "test_session_key", loaded.Users["13812345678"].AppToken.SessionKey)
	assert.Equal(t, "test_access_token", loaded.Users["13812345678"].AppToken.AccessToken)
	assert.Equal(t, "13812345678", loaded.ActiveUser)
}

func TestLoadToken_NoCacheFile(t *testing.T) {
	_, err := LoadPCTokenCache("/nonexistent/path/pc_token_cache.json")
	assert.Error(t, err)
}

func TestIsTokenExpired_NotExpired(t *testing.T) {
	expiresIn := time.Now().Add(7 * 24 * time.Hour).UnixMilli()
	assert.False(t, IsTokenExpired(expiresIn))
}

func TestIsTokenExpired_Expired(t *testing.T) {
	expiresIn := time.Now().Add(-1 * time.Hour).UnixMilli()
	assert.True(t, IsTokenExpired(expiresIn))
}

func TestIsTokenExpired_NearExpiry(t *testing.T) {
	expiresIn := time.Now().Add(12 * time.Hour).UnixMilli()
	assert.True(t, IsTokenExpired(expiresIn))
}

func TestIsTokenExpired_NoExpiryRecord(t *testing.T) {
	assert.False(t, IsTokenExpired(0))
}

func TestRefreshToken_AccessTokenValid(t *testing.T) {
	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					AccessToken:          "valid_access_token",
					SskAccessToken:       "test_ssk",
					SskAccessTokenExpiresIn: time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
				Nickname: "TestUser",
			},
		},
		ActiveUser: "13812345678",
	}

	assert.NotNil(t, cache.Users["13812345678"])
	assert.Equal(t, "valid_access_token", cache.Users["13812345678"].AppToken.AccessToken)
	assert.Equal(t, "test_ssk", cache.Users["13812345678"].AppToken.SskAccessToken)
}

// TDD: SavePCTokenCache 应在父目录不存在时自动创建（昨天 E2E 发现的 bug）
func TestSavePCTokenCache_CreatesParentDirs(t *testing.T) {
	tmpDir := t.TempDir()
	cachePath := tmpDir + "/nested/deep/dir/pc_token_cache.json"

	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey:           "test_session_key",
					SskAccessTokenExpiresIn: time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				},
			},
		},
	}

	err := SavePCTokenCache(cachePath, cache)
	if err != nil {
		t.Fatalf("父目录不存在时应自动创建并写入，got error: %v", err)
	}

	loaded, err := LoadPCTokenCache(cachePath)
	if err != nil {
		t.Fatalf("加载缓存失败: %v", err)
	}
	assert.Equal(t, "test_session_key", loaded.Users["13812345678"].AppToken.SessionKey)
}

func TestClearCache(t *testing.T) {
	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {Nickname: "TestUser"},
		},
		ActiveUser: "13812345678",
	}

	tmpDir := t.TempDir()
	cachePath := tmpDir + "/pc_token_cache.json"

	err := SavePCTokenCache(cachePath, cache)
	assert.NoError(t, err)

	// Clear: save empty cache
	emptyCache := &PCTokenCache{Version: 1, Users: map[string]*PCUserToken{}}
	err = SavePCTokenCache(cachePath, emptyCache)
	assert.NoError(t, err)

	loaded, err := LoadPCTokenCache(cachePath)
	assert.NoError(t, err)
	assert.Empty(t, loaded.Users)
	assert.Empty(t, loaded.ActiveUser)
}

// TDD: SavePCTokenCache 在无法创建目录时应返回 error（而非静默失败）
// 这是 loginPC 能 propagation error 的前提条件。
// Root 用户不受文件系统权限限制（CAP_DAC_OVERRIDE），
// 因此该测试在 root 环境下无法触发预期错误，直接 skip。
func TestSavePCTokenCache_ReturnsErrorOnUnwritablePath(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("skipping permission test: running as root bypasses filesystem permissions")
	}
	// 创建只读目录 → SavePCTokenCache 无法创建/写入文件，应返回 error
	tmpDir := t.TempDir()
	readOnlyDir := tmpDir + "/readonly"
	err := os.Mkdir(readOnlyDir, 0500)
	if err != nil {
		t.Fatalf("创建只读目录失败: %v", err)
	}
	// 恢复权限（清理时 rmdir 需要写权限）
	defer os.Chmod(readOnlyDir, 0700)

	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {
				AppToken: cloudpan.AppLoginToken{
					SessionKey: "test_session_key",
				},
			},
		},
	}

	err = SavePCTokenCache(readOnlyDir+"/pc_token_cache.json", cache)
	if err == nil {
		t.Fatal("只读目录应返回 error，got nil")
	}
}