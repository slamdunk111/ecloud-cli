package waitgroup

import (
	"sync"
	"testing"
	"time"
)

// TestNewWaitGroup_Unlimited 验证 parallel<=0 时不创建限流 channel
func TestNewWaitGroup_Unlimited(t *testing.T) {
	wg := NewWaitGroup(0)
	if wg.p != nil {
		t.Error("parallel=0 should not create p channel")
	}
	wg.AddDelta()
	wg.Done()
	wg.Wait()
}

func TestNewWaitGroup_Negative(t *testing.T) {
	wg := NewWaitGroup(-1)
	if wg.p != nil {
		t.Error("parallel<0 should not create p channel")
	}
}

// TestNewWaitGroup_Parallel1 验证 parallel=1 时同一时刻只能有一个 goroutine 在执行
func TestNewWaitGroup_Parallel1(t *testing.T) {
	wg := NewWaitGroup(1)
	maxParallel := 0
	currentParallel := 0
	var mu sync.Mutex

	for i := 0; i < 5; i++ {
		wg.AddDelta()
		go func() {
			mu.Lock()
			currentParallel++
			if currentParallel > maxParallel {
				maxParallel = currentParallel
			}
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
			mu.Lock()
			currentParallel--
			mu.Unlock()
			wg.Done()
		}()
	}
	wg.Wait()
	if maxParallel > 1 {
		t.Errorf("maxParallel = %d, want 1", maxParallel)
	}
}

// TestNewWaitGroup_Parallel3 验证 parallel=3 时最多 3 个并发
func TestNewWaitGroup_Parallel3(t *testing.T) {
	wg := NewWaitGroup(3)
	maxParallel := 0
	currentParallel := 0
	var mu sync.Mutex

	for i := 0; i < 10; i++ {
		wg.AddDelta()
		go func() {
			mu.Lock()
			currentParallel++
			if currentParallel > maxParallel {
				maxParallel = currentParallel
			}
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
			mu.Lock()
			currentParallel--
			mu.Unlock()
			wg.Done()
		}()
	}
	wg.Wait()
	if maxParallel > 3 {
		t.Errorf("maxParallel = %d, want <=3", maxParallel)
	}
}

// TestWaitGroup_Parallel 验证 Parallel() 返回当前并发数
func TestWaitGroup_Parallel(t *testing.T) {
	wg := NewWaitGroup(2)
	wg.AddDelta()
	go func() {
		time.Sleep(50 * time.Millisecond)
		wg.Done()
	}()
	// 等待 goroutine 进入
	time.Sleep(10 * time.Millisecond)
	p := wg.Parallel()
	if p != 1 {
		t.Errorf("Parallel() = %d, want 1", p)
	}
	wg.Wait()
	// Wait() 关闭 channel 后，Parallel() 应返回 0
	if wg.Parallel() != 0 {
		t.Errorf("Parallel() after Wait = %d, want 0", wg.Parallel())
	}
}

// TestWaitGroup_WaitAfterAllDone 验证所有 AddDelta/Done 完成后 Wait 正常返回
func TestWaitGroup_WaitAfterAllDone(t *testing.T) {
	wg := NewWaitGroup(2)
	for i := 0; i < 3; i++ {
		wg.AddDelta()
		go func(n int) {
			time.Sleep(time.Duration(n) * 5 * time.Millisecond)
			wg.Done()
		}(i)
	}
	wg.Wait()
}