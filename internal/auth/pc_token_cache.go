package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/tickstep/cloudpan189-api/cloudpan"
)

// refreshSkewMs 主动刷新提前量：ssk 过期前 24h 即触发刷新，留足余量。
// 与旧系统 PanUser.NeedsRefresh() 保持一致。
const refreshSkewMs = int64(24 * 60 * 60 * 1000)

// PCTokenCache PC 模式 token 缓存顶层结构
type PCTokenCache struct {
	Version    int                       `json:"version"`
	Users      map[string]*PCUserToken   `json:"users"`
	ActiveUser string                    `json:"activeUser"`
}

// PCUserToken 单个用户的缓存条目
type PCUserToken struct {
	AppToken    cloudpan.AppLoginToken `json:"appToken"`
	Nickname    string                 `json:"nickname"`
	LastLogin   int64                  `json:"lastLogin"`   // 毫秒时间戳
	LastRefresh int64                  `json:"lastRefresh"` // 毫秒时间戳
}

// defaultCachePath 默认缓存文件路径（与旧系统共用 ~/.cloud189/）
func defaultCachePath() string {
	if dir := os.Getenv("CLOUD189_CONFIG_DIR"); dir != "" {
		return dir + "/pc_token_cache.json"
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		return home + "/.cloud189/pc_token_cache.json"
	}
	return "pc_token_cache.json"
}

// SavePCTokenCache 持久化 token 缓存到 JSON 文件（自动创建父目录）
func SavePCTokenCache(path string, cache *PCTokenCache) error {
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 token 缓存失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("创建缓存目录失败: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("写入 token 缓存文件失败: %w", err)
	}
	return nil
}

// SavePCTokenCacheFn 是 SavePCTokenCache 的可替换引用（测试 seam）。
// 生产环境 = SavePCTokenCache；测试中可替换为 mock。
var SavePCTokenCacheFn = SavePCTokenCache

// LoadPCTokenCache 从 JSON 文件加载 token 缓存
func LoadPCTokenCache(path string) (*PCTokenCache, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 token 缓存文件失败: %w", err)
	}
	var cache PCTokenCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, fmt.Errorf("解析 token 缓存失败: %w", err)
	}
	if cache.Users == nil {
		cache.Users = map[string]*PCUserToken{}
	}
	return &cache, nil
}

// IsTokenExpired 判断 SSK access token 是否已过期或即将过期。
// expiresIn 为毫秒时间戳（SskAccessTokenExpiresIn）。
// 规则：当前时间 > expiresIn - refreshSkewMs(24h) → 视为需要 refresh。
// expiresIn == 0 表示无过期记录 → false（不主动刷新）。
func IsTokenExpired(expiresIn int64) bool {
	if expiresIn == 0 {
		return false
	}
	return time.Now().UnixMilli() > expiresIn-refreshSkewMs
}

// RefreshPCSession 用缓存的 AccessToken 刷新 PC session。
// 返回刷新后的 (PanClient, 新AppLoginToken)；SskAccessToken/SskAccessTokenExpiresIn 保留自原 token。
// refresh 返回的 AppLoginToken 不含 Ssk 字段，需手动合并。
func RefreshPCSession(token *cloudpan.AppLoginToken) (*cloudpan.PanClient, *cloudpan.AppLoginToken, error) {
	if token.AccessToken == "" {
		return nil, nil, fmt.Errorf("AccessToken 为空，无法 refresh")
	}

	newToken, apiErr := cloudpan.RefreshUserSessionByAccessToken(token.AccessToken)
	if apiErr != nil || newToken == nil || newToken.SessionKey == "" {
		return nil, nil, fmt.Errorf("RefreshUserSessionByAccessToken 失败: %v", apiErr)
	}

	// 保留原始 SskAccessToken/SskAccessTokenExpiresIn（refresh 返回的不含这些字段）
	newToken.SskAccessToken = token.SskAccessToken
	newToken.SskAccessTokenExpiresIn = token.SskAccessTokenExpiresIn

	pc := cloudpan.NewPanClient(cloudpan.WebLoginToken{}, *newToken)
	return pc, newToken, nil
}

// ClearPCTokenCache 清除指定用户的 token 缓存
func ClearPCTokenCache(path string, phone string) error {
	cache, err := LoadPCTokenCache(path)
	if err != nil {
		// 缓存文件不存在 → 已经是空，直接返回
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	delete(cache.Users, phone)
	if cache.ActiveUser == phone {
		cache.ActiveUser = ""
	}
	return SavePCTokenCache(path, cache)
}

// DefaultConfigDir 返回默认配置目录路径（~/.cloud189/）
func DefaultConfigDir() string {
	if dir := os.Getenv("CLOUD189_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		return home + "/.cloud189"
	}
	return "."
}
