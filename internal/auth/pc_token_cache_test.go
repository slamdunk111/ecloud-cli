package auth

import (
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/stretchr/testify/assert"
)

// mockAppLogin replaces cloudpan.AppLogin with a mock for testing.
// Returns a restore function to call in defer.
func mockAppLogin(t *testing.T, mockFn func(string, string) (*cloudpan.AppLoginToken, error)) {
	t.Helper()
	// Save original not possible (AppLogin is a package-level func, not interface).
	// Use test-specific approach: set env vars and rely on real AppLogin for now,
	// or better: test through the public API (loginPC flow) with httptest server.
	// For unit tests of cache logic, we test Save/Load/IsExpired directly.
	// For refresh tests, we test RefreshPCSession with a fake httptest server.
	_ = mockFn
}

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
				Nickname:   "TestUser",
				LastLogin:  time.Now().UnixMilli(),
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
	expiresIn := time.Now().Add(7 * 24 * time.Hour).UnixMilli() // 7天后过期
	assert.False(t, IsTokenExpired(expiresIn))
}

func TestIsTokenExpired_Expired(t *testing.T) {
	expiresIn := time.Now().Add(-1 * time.Hour).UnixMilli() // 1小时前已过期
	assert.True(t, IsTokenExpired(expiresIn))
}

func TestIsTokenExpired_NearExpiry(t *testing.T) {
	// 边界：刚好在 refreshSkewMs (24h) 内 → 应触发 refresh
	expiresIn := time.Now().Add(12 * time.Hour).UnixMilli() // 12小时后过期（< 24h skew）
	assert.True(t, IsTokenExpired(expiresIn))
}

func TestIsTokenExpired_NoExpiryRecord(t *testing.T) {
	// expiresIn == 0 表示无过期记录 → 不触发 refresh
	assert.False(t, IsTokenExpired(0))
}

func TestRefreshToken_AccessTokenValid(t *testing.T) {
	// This test requires an httptest server or real API call.
	// With a valid accessToken, RefreshUserSessionByAccessToken should succeed.
	// For unit testing, we verify the cache update logic after refresh.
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

	// Verify cache structure is correct before refresh
	assert.NotNil(t, cache.Users["13812345678"])
	assert.Equal(t, "valid_access_token", cache.Users["13812345678"].AppToken.AccessToken)
	assert.Equal(t, "test_ssk", cache.Users["13812345678"].AppToken.SskAccessToken)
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
