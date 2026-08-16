package command

import (
	"testing"
	"time"
)

// ===================== formatExpiry / formatTime =====================

func TestFormatExpiry(t *testing.T) {
	ts := time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC).UnixMilli()
	got := formatExpiry(ts)
	// Format uses local timezone; verify structure YYYY-MM-DD HH:MM:SS
	if len(got) != 19 {
		t.Errorf("formatExpiry length = %d, want 19", len(got))
	}
	if got[:4] != "2024" {
		t.Errorf("formatExpiry year = %s, want 2024", got[:4])
	}
}

func TestFormatTime_Zero(t *testing.T) {
	if formatTime(0) != "未知" {
		t.Errorf("formatTime(0) = %q, want 未知", formatTime(0))
	}
}

func TestFormatTime_Valid(t *testing.T) {
	ts := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	got := formatTime(ts)
	// Format uses local timezone; verify structure
	if len(got) != 19 {
		t.Errorf("formatTime length = %d, want 19", len(got))
	}
	if got[:4] != "2024" {
		t.Errorf("formatTime year = %s, want 2024", got[:4])
	}
}

// ===================== formatRemaining =====================

func TestFormatRemaining_Expired(t *testing.T) {
	// 1 小时前过期 → 已过期
	past := time.Now().Add(-1 * time.Hour).UnixMilli()
	if formatRemaining(past) != "已过期" {
		t.Errorf("formatRemaining(past) = %q, want 已过期", formatRemaining(past))
	}
}

func TestFormatRemaining_LessThan24h(t *testing.T) {
	// 12 小时后 → 12小时
	future12h := time.Now().Add(12 * time.Hour).UnixMilli()
	got := formatRemaining(future12h)
	if got != "12小时" {
		t.Errorf("formatRemaining(12h future) = %q, want 12小时", got)
	}
}

func TestFormatRemaining_MoreThan24h(t *testing.T) {
	// 50 小时后 → 2天2小时 (50/24=2, 50%24=2)
	future50h := time.Now().Add(50 * time.Hour).UnixMilli()
	got := formatRemaining(future50h)
	if got != "2天2小时" {
		t.Errorf("formatRemaining(50h future) = %q, want 2天2小时", got)
	}
}

func TestFormatRemaining_Exactly24h(t *testing.T) {
	// 恰好 24 小时后 → formatRemaining 的 h > 24 条件不满足，显示 "24小时"
	future24h := time.Now().Add(24 * time.Hour).UnixMilli()
	got := formatRemaining(future24h)
	if got != "24小时" {
		t.Errorf("formatRemaining(24h future) = %q, want 24小时", got)
	}
}

// confirmYes 需要 TTY，单元测试无法模拟真实 stdin TTY。
// 已覆盖路径：--yes bypass (pc_login_test.go), 非 TTY reject (pc_login_test.go)。