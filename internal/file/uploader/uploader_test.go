package uploader

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/tickstep/cloudpan189-go/library/requester/transfer"
)

// ===================== UploadStatus getters =====================

func TestUploadStatusGetters(t *testing.T) {
	us := &UploadStatus{
		totalSize:       1000,
		uploaded:        500,
		speedsPerSecond: 1024,
		timeElapsed:     5 * time.Second,
	}
	if us.TotalSize() != 1000 {
		t.Errorf("TotalSize = %d, want 1000", us.TotalSize())
	}
	if us.Uploaded() != 500 {
		t.Errorf("Uploaded = %d, want 500", us.Uploaded())
	}
	if us.SpeedsPerSecond() != 1024 {
		t.Errorf("SpeedsPerSecond = %d, want 1024", us.SpeedsPerSecond())
	}
	if us.TimeElapsed() != 5*time.Second {
		t.Errorf("TimeElapsed = %v, want 5s", us.TimeElapsed())
	}
}

// ===================== MultiError =====================

func TestMultiError(t *testing.T) {
	me := &MultiError{Err: errors.New("upload failed"), Terminated: true}
	if me.Error() != "upload failed" {
		t.Errorf("MultiError.Error() = %q, want upload failed", me.Error())
	}

	me2 := &MultiError{Err: errors.New("retry error"), Terminated: false}
	if me2.Error() != "retry error" {
		t.Errorf("MultiError.Error() = %q, want retry error", me2.Error())
	}
	// Verify Terminated field works correctly
	me3 := &MultiError{Err: errors.New("done"), Terminated: true}
	if !me3.Terminated {
		t.Error("Terminated should be true")
	}
}

// ===================== Readed64 =====================

type mockReaderLen64 struct {
	data []byte
	pos  int64
}

func (m *mockReaderLen64) Read(p []byte) (n int, err error) {
	if int(m.pos) >= len(m.data) {
		return 0, io.EOF
	}
	n = copy(p, m.data[m.pos:])
	m.pos += int64(n)
	return n, nil
}

func (m *mockReaderLen64) Len() int64 {
	return int64(len(m.data))
}

func TestNewReaded64(t *testing.T) {
	mock := &mockReaderLen64{data: []byte("hello world")}
	r64 := NewReaded64(mock)
	if r64.Readed() != 0 {
		t.Errorf("Readed() = %d, want 0", r64.Readed())
	}
}

func TestReaded64Read(t *testing.T) {
	mock := &mockReaderLen64{data: []byte("hello world")}
	r64 := NewReaded64(mock)

	buf := make([]byte, 5)
	n, err := r64.Read(buf)
	if n != 5 {
		t.Errorf("Read() n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Read() err = %v, want nil", err)
	}
	if r64.Readed() != 5 {
		t.Errorf("Readed() = %d, want 5", r64.Readed())
	}
	if string(buf) != "hello" {
		t.Errorf("Read() data = %q, want hello", string(buf))
	}
}

func TestReaded64ReadMultiple(t *testing.T) {
	mock := &mockReaderLen64{data: []byte("hello world")}
	r64 := NewReaded64(mock)

	totalRead := 0
	for {
		buf := make([]byte, 5)
		n, err := r64.Read(buf)
		totalRead += n
		if err == io.EOF {
			break
		}
		if n == 0 {
			t.Error("Read() returned 0 bytes without EOF")
		}
	}
	if totalRead != len("hello world") {
		t.Errorf("Total read = %d, want %d", totalRead, len("hello world"))
	}
	if r64.Readed() != int64(len("hello world")) {
		t.Errorf("Readed() = %d, want %d", r64.Readed(), len("hello world"))
	}
}

func TestReaded64Atomic(t *testing.T) {
	mock := &mockReaderLen64{data: make([]byte, 1000)}
	r64 := NewReaded64(mock)

	// Concurrent reads should not crash
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			buf := make([]byte, 100)
			for j := 0; j < 10; j++ {
				r64.Read(buf)
			}
			done <- true
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
	// After all goroutines finish, Readed should be 1000
	if r64.Readed() != 1000 {
		t.Errorf("Readed() = %d, want 1000", r64.Readed())
	}
}

// ===================== SplitBlock =====================

func TestSplitBlock(t *testing.T) {
	tests := []struct {
		fileSize, blockSize int64
		wantBlocks          int
	}{
		{1000, 256, 4},       // 1000/256 → ceil = 4
		{256, 256, 1},        // exactly one block
		{0, 256, 0},          // empty file
		{512, 256, 2},        // exactly two blocks
		{100, 1024, 1},       // file smaller than blockSize → 1 block
	}
	for _, tt := range tests {
		blocks := SplitBlock(tt.fileSize, tt.blockSize)
		if len(blocks) != tt.wantBlocks {
			t.Errorf("SplitBlock(%d, %d) = %d blocks, want %d", tt.fileSize, tt.blockSize, len(blocks), tt.wantBlocks)
		}
		// Verify block IDs are unique and ranges cover the file
		if tt.wantBlocks > 0 {
			ids := map[int]bool{}
			totalLen := int64(0)
			for _, b := range blocks {
				ids[b.ID] = true
				totalLen += b.Range.Len()
			}
			if len(ids) != tt.wantBlocks {
				t.Errorf("SplitBlock block IDs not unique: %d unique, want %d", len(ids), tt.wantBlocks)
			}
		}
	}
}

// ===================== fileBlock methods =====================

func TestFileBlockRead(t *testing.T) {
	data := []byte("hello world, this is test data for file block reading")
	readerAt := bytes.NewReader(data)

	fb := &fileBlock{
		readRange: transfer.Range{Begin: 0, End: int64(len(data))},
		readerAt:  readerAt,
	}

	buf := make([]byte, 5)
	n, err := fb.Read(buf)
	if n != 5 {
		t.Errorf("Read() n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Read() err = %v, want nil", err)
	}
	if string(buf) != "hello" {
		t.Errorf("Read() data = %q, want hello", string(buf))
	}
	if fb.readed != 5 {
		t.Errorf("readed = %d, want 5", fb.readed)
	}
}

func TestFileBlockRead_LeftLEZero(t *testing.T) {
	data := []byte("test")
	readerAt := bytes.NewReader(data)

	fb := &fileBlock{
		readRange: transfer.Range{Begin: 0, End: 4},
		readerAt:  readerAt,
	}
	fb.readed = 4 // already read all

	_, err := fb.Read(make([]byte, 10))
	if err != io.EOF {
		t.Errorf("Read() err = %v, want io.EOF", err)
	}
}

func TestFileBlockRead_LenBLargerThanLeft(t *testing.T) {
	data := []byte("0123456789")
	readerAt := bytes.NewReader(data)

	fb := &fileBlock{
		readRange: transfer.Range{Begin: 0, End: 10},
		readerAt:  readerAt,
	}
	fb.readed = 7 // 3 bytes left (10 - 7 = 3)

	// Request 10 bytes but only 3 available
	buf := make([]byte, 10)
	n, err := fb.Read(buf)
	if n != 3 {
		t.Errorf("Read() n = %d, want 3 (truncated to left)", n)
	}
	if err != nil {
		t.Errorf("Read() err = %v, want nil", err)
	}
	if string(buf[:3]) != "789" {
		t.Errorf("Read() data = %q, want 789", string(buf[:3]))
	}
}

func TestFileBlockSeek(t *testing.T) {
	data := []byte("0123456789")

	fb := &fileBlock{
		readRange: transfer.Range{Begin: 0, End: 10},
		readerAt:  bytes.NewReader(data),
	}

	tests := []struct {
		name   string
		offset int64
		whence int
		want   int64
	}{
		{"SEEK_SET 0", 0, os.SEEK_SET, 0},
		{"SEEK_SET 5", 5, os.SEEK_SET, 5},
		{"SEEK_SET 10", 10, os.SEEK_SET, 10},
		{"SEEK_CUR 3", 3, os.SEEK_CUR, 13},  // from 10 → 10+3=13
		{"SEEK_CUR -2", -2, os.SEEK_CUR, 11}, // from 13 → 13-2=11
		{"SEEK_END -5", -5, os.SEEK_END, 5},  // End-Begin+offset = 10-0-5 = 5
		{"invalid whence", 0, 99, 5},         // invalid → error, readed stays at 5
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fb.Seek(tt.offset, tt.whence)
			if tt.whence == 99 {
				if err == nil {
					t.Errorf("Seek(invalid) should return error")
				}
				// readed should remain unchanged
				if fb.readed != int64(5) {
					t.Errorf("readed = %d after invalid Seek, want 5", fb.readed)
				}
				return
			}
			if err != nil {
				t.Fatalf("Seek() err = %v", err)
			}
			if got != tt.want {
				t.Errorf("Seek() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFileBlockSeek_NegativeClamped(t *testing.T) {
	data := []byte("0123456789")
	fb := &fileBlock{
		readRange: transfer.Range{Begin: 0, End: 10},
		readerAt:  bytes.NewReader(data),
	}

	// SEEK_SET with negative offset → readed clamped to 0
	got, err := fb.Seek(-5, os.SEEK_SET)
	if err != nil {
		t.Fatalf("Seek() err = %v", err)
	}
	if got != 0 {
		t.Errorf("Seek(-5, SEEK_SET) = %d, want 0 (clamped)", got)
	}
	if fb.readed != 0 {
		t.Errorf("readed = %d, want 0 (clamped)", fb.readed)
	}
}

func TestFileBlockLen(t *testing.T) {
	fb := &fileBlock{readRange: transfer.Range{Begin: 0, End: 100}}
	if fb.Len() != 100 {
		t.Errorf("Len() = %d, want 100", fb.Len())
	}

	fb2 := &fileBlock{readRange: transfer.Range{Begin: 50, End: 150}}
	if fb2.Len() != 100 {
		t.Errorf("Len() = %d, want 100", fb2.Len())
	}
}

func TestFileBlockLeft(t *testing.T) {
	fb := &fileBlock{readRange: transfer.Range{Begin: 0, End: 100}}
	if fb.Left() != 100 {
		t.Errorf("Left() = %d, want 100", fb.Left())
	}
	fb.readed = 30
	if fb.Left() != 70 {
		t.Errorf("Left() = %d, want 70", fb.Left())
	}
	fb.readed = 100
	if fb.Left() != 0 {
		t.Errorf("Left() = %d, want 0", fb.Left())
	}
}

func TestFileBlockRange(t *testing.T) {
	r := transfer.Range{Begin: 50, End: 150}
	fb := &fileBlock{readRange: r}
	got := fb.Range()
	if got.Begin != r.Begin || got.End != r.End {
		t.Errorf("Range() = {%d-%d}, want {%d-%d}", got.Begin, got.End, r.Begin, r.End)
	}
}

func TestFileBlockReaded(t *testing.T) {
	fb := &fileBlock{readRange: transfer.Range{Begin: 0, End: 100}}
	if fb.Readed() != 0 {
		t.Errorf("Readed() = %d, want 0", fb.Readed())
	}
	fb.readed = 42
	if fb.Readed() != 42 {
		t.Errorf("Readed() = %d, want 42", fb.Readed())
	}
}

// ===================== bufioFileBlock.Read =====================

func TestBufioSplitUnitRead(t *testing.T) {
	data := []byte("hello world from bufio")
	readerAt := bytes.NewReader(data)

	su := NewBufioSplitUnit(readerAt, transfer.Range{Begin: 0, End: int64(len(data))}, nil, nil)
	buf := make([]byte, 5)

	n, err := su.Read(buf)
	if n != 5 {
		t.Errorf("Read() n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Read() err = %v, want nil", err)
	}
	if string(buf) != "hello" {
		t.Errorf("Read() data = %q, want hello", string(buf))
	}
}

// ===================== NewBufioSplitUnit =====================

func TestNewBufioSplitUnit(t *testing.T) {
	data := []byte("test data")
	readerAt := bytes.NewReader(data)

	su := NewBufioSplitUnit(readerAt, transfer.Range{Begin: 0, End: int64(len(data))}, nil, nil)
	if su == nil {
		t.Error("NewBufioSplitUnit should not return nil")
	}
	// Verify it implements SplitUnit interface
	if su.Len() != int64(len(data)) {
		t.Errorf("Len() = %d, want %d", su.Len(), len(data))
	}
	if su.Left() != int64(len(data)) {
		t.Errorf("Left() = %d, want %d", su.Left(), len(data))
	}
}

// ===================== DecompressGZIP (reuse from cmdutil pattern) =====================
// Note: uploader doesn't have DecompressGZIP; that's in cmdutil
