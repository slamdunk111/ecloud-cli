package downloader

import (
	"net/http"
	"testing"

	"github.com/tickstep/cloudpan189-go/library/requester/transfer"
)

// ===================== GetStatusText =====================

func TestGetStatusText(t *testing.T) {
	tests := []struct {
		code StatusCode
		want string
	}{
		{StatusCodeInit, "初始化"},
		{StatusCodeSuccessed, "成功"},
		{StatusCodePending, "等待响应"},
		{StatusCodeDownloading, "下载中"},
		{StatusCodeWaitToWrite, "等待写入数据"},
		{StatusCodeInternalError, "内部错误"},
		{StatusCodeTooManyConnections, "连接数太多"},
		{StatusCodeNetError, "网络错误"},
		{StatusCodeFailed, "下载失败"},
		{StatusCodePaused, "已暂停"},
		{StatusCodeReseted, "已重设连接"},
		{StatusCodeCanceled, "已取消"},
		{StatusCode(99), "未知状态码"}, // default
	}
	for _, tt := range tests {
		got := GetStatusText(tt.code)
		if got != tt.want {
			t.Errorf("GetStatusText(%d) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

// ===================== WorkerStatus =====================

func TestNewWorkerStatus(t *testing.T) {
	ws := NewWorkerStatus()
	if ws.StatusCode() != StatusCodeInit {
		t.Errorf("NewWorkerStatus code = %d, want %d", ws.StatusCode(), StatusCodeInit)
	}
	if ws.StatusText() != "初始化" {
		t.Errorf("NewWorkerStatus text = %q, want 初始化", ws.StatusText())
	}
}

func TestWorkerStatus_SetStatusCode(t *testing.T) {
	ws := NewWorkerStatus()
	ws.SetStatusCode(StatusCodeDownloading)
	if ws.StatusCode() != StatusCodeDownloading {
		t.Errorf("StatusCode = %d, want %d", ws.StatusCode(), StatusCodeDownloading)
	}
	if ws.StatusText() != "下载中" {
		t.Errorf("StatusText = %q, want 下载中", ws.StatusText())
	}
}

// ===================== fixCacheSize =====================

func TestFixCacheSize(t *testing.T) {
	tests := []struct {
		input, want int
	}{
		{8192, 8192},   // already >= 1024, no change
		{500, 1024},    // < 1024, clamp to 1024
		{0, 1024},      // 0, clamp to 1024
		{-1, 1024},     // negative, clamp to 1024
		{1024, 1024},   // exactly 1024, no change
		{65536, 65536}, // large, no change
	}
	for _, tt := range tests {
		size := tt.input
		fixCacheSize(&size)
		if size != tt.want {
			t.Errorf("fixCacheSize(%d) = %d, want %d", tt.input, size, tt.want)
		}
	}
}

// ===================== ParseContentRange =====================

func TestParseContentRange(t *testing.T) {
	tests := []struct {
		input   string
		want    int64
	}{
		{"bytes 0-1023/2048", 2048},
		{"bytes 1024-2047/4096", 4096},
		{"bytes 0-0/100", 100},
		{"invalid", -1},
		{"", -1},
		{"bytes -/-1", -1}, // non-numeric total
	}
	for _, tt := range tests {
		got := ParseContentRange(tt.input)
		if got != tt.want {
			t.Errorf("ParseContentRange(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

// ===================== RandomNumber =====================

func TestRandomNumber(t *testing.T) {
	// min > max: should swap
	got := RandomNumber(10, 5)
	if got < 5 || got >= 10 {
		t.Errorf("RandomNumber(10,5) = %d, want in [5,10)", got)
	}

	// normal range
	got = RandomNumber(0, 100)
	if got < 0 || got >= 100 {
		t.Errorf("RandomNumber(0,100) = %d, want in [0,100)", got)
	}

	// min == max: Intn(0) panics, so this is an edge case
	// The function doesn't handle min==max; Intn(0) would panic
	// We verify the function works for min < max
}

func TestRandomNumber_Distribution(t *testing.T) {
	// Quick sanity: values should be within range over many calls
	min, max := 1, 10
	for i := 0; i < 100; i++ {
		got := RandomNumber(min, max)
		if got < min || got >= max {
			t.Fatalf("RandomNumber(%d,%d) = %d, want in [%d,%d)", min, max, got, min, max)
		}
	}
}

// ===================== Config =====================

func TestNewConfig(t *testing.T) {
	cfg := NewConfig()
	if cfg.MaxParallel != 5 {
		t.Errorf("MaxParallel = %d, want 5", cfg.MaxParallel)
	}
	if cfg.CacheSize != CacheSize {
		t.Errorf("CacheSize = %d, want %d", cfg.CacheSize, CacheSize)
	}
}

func TestConfigFix(t *testing.T) {
	tests := []struct {
		name          string
		input         *Config
		wantParallel  int
		wantCacheSize int
	}{
		{"valid config", &Config{MaxParallel: 5, CacheSize: 8192}, 5, 8192},
		{"maxParallel < 1", &Config{MaxParallel: 0, CacheSize: 8192}, 1, 8192},
		{"maxParallel negative", &Config{MaxParallel: -3, CacheSize: 8192}, 1, 8192},
		{"cacheSize < 1024", &Config{MaxParallel: 5, CacheSize: 500}, 5, 1024},
		{"cacheSize 0", &Config{MaxParallel: 5, CacheSize: 0}, 5, 1024},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.input.Fix()
			if tt.input.MaxParallel != tt.wantParallel {
				t.Errorf("MaxParallel = %d, want %d", tt.input.MaxParallel, tt.wantParallel)
			}
			if tt.input.CacheSize != tt.wantCacheSize {
				t.Errorf("CacheSize = %d, want %d", tt.input.CacheSize, tt.wantCacheSize)
			}
		})
	}
}

func TestConfigCopy(t *testing.T) {
	orig := &Config{
		Mode:        1,
		MaxParallel: 10,
		CacheSize:   16384,
		BlockSize:   512,
		MaxRate:     2048,
		TryHTTP:     true,
		ShowProgress: true,
	}
	copied := orig.Copy()
	if copied.MaxParallel != orig.MaxParallel {
		t.Errorf("MaxParallel = %d, want %d", copied.MaxParallel, orig.MaxParallel)
	}
	if copied.CacheSize != orig.CacheSize {
		t.Errorf("CacheSize = %d, want %d", copied.CacheSize, orig.CacheSize)
	}
	if copied.TryHTTP != orig.TryHTTP {
		t.Errorf("TryHTTP = %v, want %v", copied.TryHTTP, orig.TryHTTP)
	}
	// Verify it's a deep enough copy (modifying copy doesn't affect orig)
	copied.MaxParallel = 99
	if orig.MaxParallel == 99 {
		t.Error("Copy should not share MaxParallel field with original")
	}
}

// ===================== LoadBalancerResponseList =====================

func TestSequentialGet(t *testing.T) {
	lbrl := NewLoadBalancerResponseList([]*LoadBalancerResponse{
		{URL: "url1"},
		{URL: "url2"},
		{URL: "url3"},
	})

	// First cycle: url1, url2, url3
	if r := lbrl.SequentialGet(); r.URL != "url1" {
		t.Errorf("SequentialGet() = %q, want url1", r.URL)
	}
	if r := lbrl.SequentialGet(); r.URL != "url2" {
		t.Errorf("SequentialGet() = %q, want url2", r.URL)
	}
	if r := lbrl.SequentialGet(); r.URL != "url3" {
		t.Errorf("SequentialGet() = %q, want url3", r.URL)
	}

	// Wrap-around: back to url1
	if r := lbrl.SequentialGet(); r.URL != "url1" {
		t.Errorf("SequentialGet() wrap = %q, want url1", r.URL)
	}
}

func TestSequentialGet_Empty(t *testing.T) {
	lbrl := NewLoadBalancerResponseList(nil)
	if r := lbrl.SequentialGet(); r != nil {
		t.Errorf("SequentialGet() on empty list = %v, want nil", r)
	}
}

func TestSequentialGet_SingleElement(t *testing.T) {
	lbrl := NewLoadBalancerResponseList([]*LoadBalancerResponse{
		{URL: "only"},
	})
	// Single element, wrap-around after each call
	for i := 0; i < 5; i++ {
		if r := lbrl.SequentialGet(); r.URL != "only" {
			t.Errorf("SequentialGet() = %q, want only", r.URL)
		}
	}
}

func TestRandomGet(t *testing.T) {
	responses := []*LoadBalancerResponse{
		{URL: "url1"},
		{URL: "url2"},
		{URL: "url3"},
	}
	lbrl := NewLoadBalancerResponseList(responses)

	// RandomGet should always return one of the list items
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		r := lbrl.RandomGet()
		if r == nil {
			t.Fatal("RandomGet() returned nil on non-empty list")
		}
		found := false
		for _, resp := range responses {
			if r == resp {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("RandomGet() returned element not in original list: %q", r.URL)
		}
		seen[r.URL] = true
	}
	// Over 50 calls, should see at least 2 different URLs (probabilistic)
	if len(seen) < 2 {
		t.Errorf("RandomGet() only saw %d distinct URLs, expected at least 2", len(seen))
	}
}

func TestRandomGet_SingleElement(t *testing.T) {
	lbrl := NewLoadBalancerResponseList([]*LoadBalancerResponse{
		{URL: "only"},
	})
	if r := lbrl.RandomGet(); r.URL != "only" {
		t.Errorf("RandomGet() = %q, want only", r.URL)
	}
}

// ===================== DefaultLoadBalancerCompareFunc =====================

func TestDefaultLoadBalancerCompareFunc(t *testing.T) {
	req := &http.Request{Header: http.Header{}}
	req.Header.Set("Server", "nginx")
	req.Header.Set("X-Cache", "HIT")

	tests := []struct {
		name string
		info map[string]string
		resp *http.Response
		want bool
	}{
		{"nil info", nil, &http.Response{Header: http.Header{}}, false},
		{"nil resp", map[string]string{"a": "b"}, nil, false},
		{"both nil", nil, nil, false},
		{"all match", map[string]string{"Server": "nginx", "X-Cache": "HIT"}, &http.Response{Header: http.Header{"Server": []string{"nginx"}, "X-Cache": []string{"HIT"}}}, true},
		{"partial mismatch", map[string]string{"Server": "nginx", "X-Cache": "MISS"}, &http.Response{Header: http.Header{"Server": []string{"nginx"}, "X-Cache": []string{"HIT"}}}, false},
		{"empty info", map[string]string{}, &http.Response{Header: http.Header{}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DefaultLoadBalancerCompareFunc(tt.info, tt.resp)
			if got != tt.want {
				t.Errorf("DefaultLoadBalancerCompareFunc() = %v, want %v", got, tt.want)
			}
		})
	}
}

// ===================== ResetController =====================

func TestResetControllerCanReset(t *testing.T) {
	rc := NewResetController(3)

	// Initially 0 resets, should be able to reset
	if !rc.CanReset() {
		t.Error("CanReset() should be true initially")
	}

	rc.AddResetNum()
	rc.AddResetNum()

	// 2 resets, max 3, should still be able to reset
	if !rc.CanReset() {
		t.Error("CanReset() should be true after 2 resets with max=3")
	}

	rc.AddResetNum()

	// 3 resets, max 3, should NOT be able to reset
	if rc.CanReset() {
		t.Error("CanReset() should be false after 3 resets with max=3")
	}
}

func TestResetControllerAddResetNum(t *testing.T) {
	rc := NewResetController(1)
	rc.AddResetNum()
	if rc.CanReset() {
		t.Error("CanReset() should be false after 1 reset with max=1")
	}
}

func TestResetControllerExpires(t *testing.T) {
	rc := NewResetController(1)
	rc.AddResetNum()
	if rc.CanReset() {
		t.Error("CanReset() should be false after 1 reset")
	}

	// Manually expire by setting currentTime back
	// The ResetController uses expires.Expires with 9s lifetime
	// We can't easily mock time, so verify the basic flow
	// ResetController at least has the update() mechanism
	rc.AddResetNum() // second reset, max=1 → still CanReset=false

	// Verify: CanReset is false when max reached
	if rc.CanReset() {
		t.Error("CanReset() should be false when max=1 and 2 resets added")
	}
}

// ===================== ByLeftDesc.Less =====================

func TestByLeftDescLess(t *testing.T) {
	tests := []struct {
		name     string
		workers  []*Worker
		i, j     int
		wantLess bool // Less(i,j) should return true
	}{
		{
			name: "worker i has more remaining than j",
			workers: []*Worker{
				{wrange: &transfer.Range{Begin: 0, End: 1000}},  // Len = 1000
				{wrange: &transfer.Range{Begin: 0, End: 500}},   // Len = 500
			},
			i: 0, j: 1, wantLess: true, // 1000 > 500 → Less returns true
		},
		{
			name: "worker i has less remaining than j",
			workers: []*Worker{
				{wrange: &transfer.Range{Begin: 0, End: 200}},  // Len = 200
				{wrange: &transfer.Range{Begin: 0, End: 800}},  // Len = 800
			},
			i: 0, j: 1, wantLess: false, // 200 < 800 → Less returns false
		},
		{
			name: "equal remaining",
			workers: []*Worker{
				{wrange: &transfer.Range{Begin: 0, End: 600}},
				{wrange: &transfer.Range{Begin: 0, End: 600}},
			},
			i: 0, j: 1, wantLess: false, // equal → Less returns false
		},
		{
			name: "zero remaining vs positive",
			workers: []*Worker{
				{wrange: &transfer.Range{Begin: 100, End: 100}}, // Len = 0
				{wrange: &transfer.Range{Begin: 0, End: 500}},  // Len = 500
			},
			i: 0, j: 1, wantLess: false, // 0 < 500 → Less returns false
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sorter := ByLeftDesc{WorkerList: tt.workers}
			got := sorter.Less(tt.i, tt.j)
			if got != tt.wantLess {
				t.Errorf("Less(%d,%d) = %v, want %v", tt.i, tt.j, got, tt.wantLess)
			}
		})
	}
}

// ===================== WorkerList.Len/Swap =====================

func TestWorkerListLenSwap(t *testing.T) {
	w1 := &Worker{wrange: &transfer.Range{Begin: 0, End: 1000}}
	w2 := &Worker{wrange: &transfer.Range{Begin: 0, End: 500}}
	wl := WorkerList{w1, w2}

	if wl.Len() != 2 {
		t.Errorf("Len() = %d, want 2", wl.Len())
	}

	wl.Swap(0, 1)
	if wl[0] != w2 || wl[1] != w1 {
		t.Error("Swap(0,1) didn't swap elements correctly")
	}
}

// ===================== ContentRangeRE regex =====================

func TestContentRangeRE(t *testing.T) {
	// Test regex matching directly
	tests := []struct {
		input   string
		want    string // expected submatch group 1
	}{
		{"bytes 0-1023/2048", "2048"},
		{"bytes 1024-2047/4096", "4096"},
		{"bytes 0-0/100", "100"},
		{"prefix 0-999/5000", "5000"}, // regex ^.*? matches any prefix
		{"", ""},                       // empty, no match
	}
	for _, tt := range tests {
		matches := ContentRangeRE.FindStringSubmatch(tt.input)
		var got string
		if len(matches) >= 2 {
			got = matches[1]
		}
		if got != tt.want {
			t.Errorf("ContentRangeRE.FindStringSubmatch(%q)[1] = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// ===================== CacheSize constant =====================

func TestCacheSizeConstant(t *testing.T) {
	if CacheSize != 8192 {
		t.Errorf("CacheSize = %d, want 8192", CacheSize)
	}
}

// ===================== MinParallelSize / MaxParallelWorkerCount =====================

func TestParallelConstants(t *testing.T) {
	if MinParallelSize != 1*1024*1024 {
		t.Errorf("MinParallelSize = %d, want %d", MinParallelSize, 1*1024*1024)
	}
	if MaxParallelWorkerCount != 3 {
		t.Errorf("MaxParallelWorkerCount = %d, want 3", MaxParallelWorkerCount)
	}
}
