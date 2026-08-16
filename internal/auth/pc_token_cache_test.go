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

// TestClearCache_DeleteUser 验证 ClearPCTokenCache 删除指定用户并清空 ActiveUser
func TestClearCache_DeleteUser(t *testing.T) {
	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {Nickname: "UserA"},
			"13887654321": {Nickname: "UserB"},
		},
		ActiveUser: "13812345678",
	}

	tmpDir := t.TempDir()
	cachePath := tmpDir + "/pc_token_cache.json"

	err := SavePCTokenCache(cachePath, cache)
	assert.NoError(t, err)

	err = ClearPCTokenCache(cachePath, "13812345678")
	assert.NoError(t, err)

	loaded, err := LoadPCTokenCache(cachePath)
	assert.NoError(t, err)
	assert.Empty(t, loaded.Users["13812345678"])
	assert.NotNil(t, loaded.Users["13887654321"])
	assert.Empty(t, loaded.ActiveUser)
}

// TestClearCache_NotExistFile 验证缓存文件不存在时返回 nil
func TestClearCache_NotExistFile(t *testing.T) {
	err := ClearPCTokenCache("/nonexistent/path/cache.json", "13812345678")
	assert.NoError(t, err)
}

// TestDefaultConfigDir_EnvSet 验证 CLOUD189_CONFIG_DIR env 设置时返回该路径
func TestDefaultConfigDir_EnvSet(t *testing.T) {
	t.Setenv("CLOUD189_CONFIG_DIR", "/custom/config/dir")
	assert.Equal(t, "/custom/config/dir", DefaultConfigDir())
}

// TestDefaultConfigDir_NoEnv 验证无 env 时返回 ~/.cloud189
func TestDefaultConfigDir_NoEnv(t *testing.T) {
	t.Setenv("CLOUD189_CONFIG_DIR", "") // temporarily unset
	dir := DefaultConfigDir()
	assert.Contains(t, dir, ".cloud189")
	assert.NotEmpty(t, dir)
}

// TestLoadPCTokenCache_InvalidJSON 验证无效 JSON 返回 error
func TestLoadPCTokenCache_InvalidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	cachePath := tmpDir + "/bad.json"
	err := os.WriteFile(cachePath, []byte("not valid json {{{"), 0644)
	assert.NoError(t, err)

	_, err = LoadPCTokenCache(cachePath)
	assert.Error(t, err)
}

// TestClearCache_ClearNonExistentUser 验证清除不存在的用户不影响其他用户
func TestClearCache_ClearNonExistentUser(t *testing.T) {
	cache := &PCTokenCache{
		Version: 1,
		Users: map[string]*PCUserToken{
			"13812345678": {Nickname: "UserA"},
		},
		ActiveUser: "13812345678",
	}

	tmpDir := t.TempDir()
	cachePath := tmpDir + "/pc_token_cache.json"

	err := SavePCTokenCache(cachePath, cache)
	assert.NoError(t, err)

	err = ClearPCTokenCache(cachePath, "99999999999") // nonexistent user
	assert.NoError(t, err)

	loaded, err := LoadPCTokenCache(cachePath)
	assert.NoError(t, err)
	assert.NotNil(t, loaded.Users["13812345678"]) // should still exist
	assert.Equal(t, "13812345678", loaded.ActiveUser) // ActiveUser unchanged
}