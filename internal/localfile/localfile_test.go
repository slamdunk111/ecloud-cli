package localfile

import (
	"crypto/md5"
	"crypto/rand"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/tickstep/library-go/converter"
)

// ===================== EqualLengthMD5 =====================

func TestEqualLengthMD5(t *testing.T) {
	tests := []struct {
		name string
		a, b *LocalFileMeta
		want bool
	}{
		{"both match", &LocalFileMeta{Length: 100, MD5: "abc"}, &LocalFileMeta{Length: 100, MD5: "abc"}, true},
		{"different length", &LocalFileMeta{Length: 100, MD5: "abc"}, &LocalFileMeta{Length: 200, MD5: "abc"}, false},
		{"different md5", &LocalFileMeta{Length: 100, MD5: "abc"}, &LocalFileMeta{Length: 100, MD5: "def"}, false},
		{"both differ", &LocalFileMeta{Length: 100, MD5: "abc"}, &LocalFileMeta{Length: 200, MD5: "def"}, false},
		{"empty md5 same length", &LocalFileMeta{Length: 0, MD5: ""}, &LocalFileMeta{Length: 0, MD5: ""}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.a.EqualLengthMD5(tt.b)
			if got != tt.want {
				t.Errorf("EqualLengthMD5() = %v, want %v", got, tt.want)
			}
		})
	}
}

// ===================== CompleteAbsPath =====================

func TestCompleteAbsPath(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantAbs  bool // whether CompleteAbsPath should make it absolute
	}{
		{"already absolute", "/usr/local/bin", true},
		{"relative path", "relative/path", true},
		{"empty path", "", true},
		{"current dir", ".", true},
		{"parent dir", "..", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lfm := &LocalFileMeta{Path: tt.input}
			lfm.CompleteAbsPath()
			if tt.wantAbs {
				if !filepath.IsAbs(lfm.Path) {
					t.Errorf("CompleteAbsPath() didn't make path absolute: %q", lfm.Path)
				}
			}
			// On macOS, absolute paths should not contain backslashes
			if filepath.IsAbs(lfm.Path) && filepath.Separator == '/' {
				// should be clean forward-slash path
			}
		})
	}
}

// ===================== NewLocalFileEntity =====================

func TestNewLocalFileEntity(t *testing.T) {
	lfc := NewLocalFileEntity("/tmp/test.txt")
	if lfc.Path != "/tmp/test.txt" {
		t.Errorf("Path = %q, want /tmp/test.txt", lfc.Path)
	}
	if lfc.bufSize != DefaultBufSize {
		t.Errorf("bufSize = %d, want %d", lfc.bufSize, DefaultBufSize)
	}
}

func TestNewLocalFileEntityWithBufSize(t *testing.T) {
	lfc := NewLocalFileEntityWithBufSize("/tmp/test.txt", 4096)
	if lfc.bufSize != 4096 {
		t.Errorf("bufSize = %d, want 4096", lfc.bufSize)
	}
	if lfc.bufSize < DefaultBufSize {
		// fix() should bump it up, but constructor doesn't call fix()
		// verify constructor stores the value as-is
	}
}

// ===================== LocalFileEntity.Close =====================

func TestLocalFileEntityClose_NilFile(t *testing.T) {
	lfc := NewLocalFileEntity("/tmp/nonexistent.txt")
	if err := lfc.Close(); err != ErrFileIsNil {
		t.Errorf("Close() on nil file = %v, want ErrFileIsNil", err)
	}
}

// ===================== LocalFileEntity.GetFile =====================

func TestLocalFileEntityGetFile(t *testing.T) {
	lfc := NewLocalFileEntity("/tmp/test.txt")
	if lfc.GetFile() != nil {
		t.Error("GetFile() should return nil before OpenPath")
	}
}

// ===================== ChecksumWriteUnit.handleEnd =====================

func TestChecksumWriteUnitHandleEnd(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		End:            100,
		OnlySliceSum:   false,
	}

	// ptr == End → should return ErrChecksumWriteStop
	wu.ptr = 100
	err := wu.handleEnd()
	if err != ErrChecksumWriteStop {
		t.Errorf("handleEnd() at End = %v, want ErrChecksumWriteStop", err)
	}

	// ptr < End → should return nil
	wu2 := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		End:            100,
		OnlySliceSum:   false,
	}
	wu2.ptr = 50
	err = wu2.handleEnd()
	if err != nil {
		t.Errorf("handleEnd() before End = %v, want nil", err)
	}
}

// ===================== ChecksumWriteUnit.write =====================

func TestChecksumWriteUnitWrite(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		End:            10,
		OnlySliceSum:   false,
	}

	// Write exactly 10 bytes
	n, err := wu.write([]byte("0123456789"))
	if n != 10 {
		t.Errorf("write() n = %d, want 10", n)
	}
	if err != nil {
		t.Errorf("write() err = %v, want nil", err)
	}
	if wu.ptr != 10 {
		t.Errorf("ptr = %d, want 10", wu.ptr)
	}

	// After End, write should return ErrChecksumWriteStop
	_, err = wu.write([]byte("extra"))
	if err != ErrChecksumWriteStop {
		t.Errorf("write() after End = %v, want ErrChecksumWriteStop", err)
	}
}

func TestChecksumWriteUnitWrite_EndLEZero(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		End:            0,
	}
	_, err := wu.write([]byte("data"))
	if err != ErrChecksumWriteStop {
		t.Errorf("write() with End=0 = %v, want ErrChecksumWriteStop", err)
	}
}

// ===================== ChecksumWriteUnit.Write (SliceEnd) =====================

func TestChecksumWriteUnitWrite_SliceEnd(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       5,
		End:            10,
		OnlySliceSum:   true,
	}

	// Write 3 bytes (sliceLeft = 5-0 = 5, lenP = 3, sliceLeft > lenP)
	n, err := wu.Write([]byte("abc"))
	if n != 3 {
		t.Errorf("Write() n = %d, want 3", n)
	}
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}
	if wu.ptr != 3 {
		t.Errorf("ptr = %d, want 3", wu.ptr)
	}

	// Write 3 more bytes (sliceLeft = 5-3 = 2, lenP = 3, sliceLeft <= lenP)
	// This should write 2 bytes to slice, store SliceSum, then write 1 more to full
	_, err = wu.Write([]byte("def"))
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}

	// After SliceEnd reached with OnlySliceSum=true, should return ErrChecksumWriteStop
	_, err = wu.Write([]byte("g"))
	if err != ErrChecksumWriteStop {
		t.Errorf("Write() after OnlySliceSum complete = %v, want ErrChecksumWriteStop", err)
	}
}

func TestChecksumWriteUnitWrite_NoSlice(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       0, // no slice
		End:            5,
		OnlySliceSum:   false,
	}

	n, err := wu.Write([]byte("abcde"))
	if n != 5 {
		t.Errorf("Write() n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}

	// After End reached, should stop
	_, err = wu.Write([]byte("extra"))
	if err != ErrChecksumWriteStop {
		t.Errorf("Write() after End = %v, want ErrChecksumWriteStop", err)
	}
}

func TestChecksumWriteUnitWrite_SliceEndGtEnd(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       100, // > End, clamped to 10
		End:            10,
		OnlySliceSum:   false,
	}

	// Write 10 bytes → fills exactly to End=10, write() returns ErrChecksumWriteStop
	// because handleEnd detects ptr >= End after the write
	n, err := wu.Write([]byte("0123456789"))
	if n != 10 {
		t.Errorf("Write() n = %d, want 10", n)
	}
	// Writing exactly End bytes triggers completion → ErrChecksumWriteStop
	if err != ErrChecksumWriteStop {
		t.Errorf("Write() err = %v, want ErrChecksumWriteStop", err)
	}
	if wu.ptr != 10 {
		t.Errorf("ptr = %d, want 10", wu.ptr)
	}
}

// ===================== writeChecksum =====================

func TestWriteChecksum(t *testing.T) {
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{ChecksumWriter: cw, End: 5, OnlySliceSum: false}

	// Single unit, write succeeds
	err := (&LocalFileEntity{}).writeChecksum([]byte("hello"), wu)
	if err != nil {
		t.Errorf("writeChecksum() err = %v, want nil", err)
	}

	// All units stop → ErrChecksumWriteAllStop
	wu2 := &ChecksumWriteUnit{ChecksumWriter: cw, End: 0}
	wu3 := &ChecksumWriteUnit{ChecksumWriter: cw, End: 0}
	err = (&LocalFileEntity{}).writeChecksum([]byte("data"), wu2, wu3)
	if err != ErrChecksumWriteAllStop {
		t.Errorf("writeChecksum() all stop = %v, want ErrChecksumWriteAllStop", err)
	}
}

// ===================== hashChecksumWriter / hash32ChecksumWriter =====================

func TestHashChecksumWriter(t *testing.T) {
	h := md5.New()
	cw := NewHashChecksumWriter(h)

	n, err := cw.Write([]byte("hello"))
	if n != 5 {
		t.Errorf("Write n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Write err = %v, want nil", err)
	}

	sum := cw.Sum()
	if sum == nil {
		t.Error("Sum() should not return nil")
	}
	md5sum := sum.([]byte)
	if len(md5sum) != md5.Size {
		t.Errorf("Sum() len = %d, want %d", len(md5sum), md5.Size)
	}
}

func TestHash32ChecksumWriter(t *testing.T) {
	h := crc32.NewIEEE()
	cw := NewHash32ChecksumWriter(h)

	n, err := cw.Write([]byte("hello"))
	if n != 5 {
		t.Errorf("Write n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Write err = %v, want nil", err)
	}

	sum := cw.Sum()
	if sum == nil {
		t.Error("Sum() should not return nil")
	}
	// Sum() returns uint32
	crc := sum.(uint32)
	if crc != crc32.ChecksumIEEE([]byte("hello")) {
		t.Errorf("Sum() = %d, want %d", crc, crc32.ChecksumIEEE([]byte("hello")))
	}
}

// ===================== GetFileSum (filesystem-based) =====================

func TestGetFileSum(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	data := []byte("hello world")
	if err := os.WriteFile(f, data, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc, err := GetFileSum(f, CHECKSUM_MD5|CHECKSUM_CRC32)
	if err != nil {
		t.Fatalf("GetFileSum() err = %v", err)
	}
	defer lfc.Close()

	if lfc.Length != int64(len(data)) {
		t.Errorf("Length = %d, want %d", lfc.Length, len(data))
	}

	// Compute expected MD5 manually
	expMD5 := fmt.Sprintf("%x", md5.Sum(data))
	if lfc.MD5 != expMD5 {
		t.Errorf("MD5 = %q, want %q", lfc.MD5, expMD5)
	}

	expectedCRC := crc32.ChecksumIEEE(data)
	if lfc.CRC32 != expectedCRC {
		t.Errorf("CRC32 = %d, want %d", lfc.CRC32, expectedCRC)
	}
}

func TestGetFileSum_Nonexistent(t *testing.T) {
	_, err := GetFileSum("/nonexistent/path.txt", CHECKSUM_MD5)
	if err == nil {
		t.Error("GetFileSum() should return error for nonexistent file")
	}
}

func TestGetFileSum_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(f, []byte{}, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc, err := GetFileSum(f, CHECKSUM_MD5)
	if err != nil {
		t.Fatalf("GetFileSum() err = %v", err)
	}
	defer lfc.Close()

	// Empty file MD5 is cloudpan.DefaultEmptyFileMd5
	if lfc.MD5 == "" {
		t.Error("Empty file MD5 should not be empty string")
	}
}

// ===================== LocalFileEntity.OpenPath =====================

func TestLocalFileEntityOpenPath(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(f, []byte("data"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc := NewLocalFileEntity(f)
	err := lfc.OpenPath()
	if err != nil {
		t.Fatalf("OpenPath() err = %v", err)
	}
	defer lfc.Close()

	if lfc.Length != 4 {
		t.Errorf("Length = %d, want 4", lfc.Length)
	}
	if lfc.Path != f {
		t.Errorf("Path = %q, want %q", lfc.Path, f)
	}
}

func TestLocalFileEntityOpenPath_Nonexistent(t *testing.T) {
	lfc := NewLocalFileEntity("/nonexistent.txt")
	err := lfc.OpenPath()
	if err == nil {
		t.Error("OpenPath() should return error for nonexistent file")
	}
}

// ===================== LocalFileEntity.Sum =====================

func TestLocalFileEntitySum_MD5(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	data := []byte("hello world")
	if err := os.WriteFile(f, data, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc := NewLocalFileEntity(f)
	if lfc.OpenPath() != nil {
		t.Fatalf("OpenPath() err")
	}
	defer lfc.Close()

	if lfc.Sum(CHECKSUM_MD5) != nil {
		t.Fatalf("Sum() err")
	}

	expMD5 := fmt.Sprintf("%x", md5.Sum(data))
	if lfc.MD5 != expMD5 {
		t.Errorf("MD5 = %q, want %q", lfc.MD5, expMD5)
	}
}

func TestLocalFileEntitySum_CRC32(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	data := []byte("hello world")
	if err := os.WriteFile(f, data, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc := NewLocalFileEntity(f)
	if lfc.OpenPath() != nil {
		t.Fatalf("OpenPath() err")
	}
	defer lfc.Close()

	if lfc.Sum(CHECKSUM_CRC32) != nil {
		t.Fatalf("Sum() err")
	}

	expCRC := crc32.ChecksumIEEE(data)
	if lfc.CRC32 != expCRC {
		t.Errorf("CRC32 = %d, want %d", lfc.CRC32, expCRC)
	}
}

func TestLocalFileEntitySum_Both(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	data := []byte("test data")
	if err := os.WriteFile(f, data, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc := NewLocalFileEntity(f)
	if lfc.OpenPath() != nil {
		t.Fatalf("OpenPath() err")
	}
	defer lfc.Close()

	if lfc.Sum(CHECKSUM_MD5 | CHECKSUM_CRC32) != nil {
		t.Fatalf("Sum() err")
	}

	expMD5 := fmt.Sprintf("%x", md5.Sum(data))
	expCRC := crc32.ChecksumIEEE(data)
	if lfc.MD5 != expMD5 {
		t.Errorf("MD5 = %q, want %q", lfc.MD5, expMD5)
	}
	if lfc.CRC32 != expCRC {
		t.Errorf("CRC32 = %d, want %d", lfc.CRC32, expCRC)
	}
}

// ===================== LocalFileEntity.fix =====================

func TestLocalFileEntityFix(t *testing.T) {
	lfc := NewLocalFileEntityWithBufSize("/tmp/test.txt", 500) // < DefaultBufSize
	lfc.fix()
	if lfc.bufSize != DefaultBufSize {
		t.Errorf("fix() bufSize = %d, want %d", lfc.bufSize, DefaultBufSize)
	}

	lfc2 := NewLocalFileEntityWithBufSize("/tmp/test.txt", DefaultBufSize+100)
	lfc2.fix()
	if lfc2.bufSize != DefaultBufSize+100 {
		t.Errorf("fix() bufSize = %d, want %d (unchanged)", lfc2.bufSize, DefaultBufSize+100)
	}
}

// ===================== repeatRead (internal) via writeChecksum =====================

func TestRepeatRead_WriteChecksumAllStop(t *testing.T) {
	// Create a file with some data
	dir := t.TempDir()
	f := filepath.Join(dir, "test.bin")
	data := make([]byte, 1024)
	if _, err := rand.Read(data); err != nil {
		t.Fatalf("rand read: %v", err)
	}
	if err := os.WriteFile(f, data, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc := NewLocalFileEntity(f)
	if err := lfc.OpenPath(); err != nil {
		t.Fatalf("OpenPath() err = %v", err)
	}
	defer lfc.Close()

	// Two ChecksumWriteUnits with End=0 → both immediately stop → ErrChecksumWriteAllStop
	cw1 := NewHashChecksumWriter(md5.New())
	cw2 := NewHashChecksumWriter(md5.New())
	wu1 := &ChecksumWriteUnit{ChecksumWriter: cw1, End: 0}
	wu2 := &ChecksumWriteUnit{ChecksumWriter: cw2, End: 0}

	err := lfc.writeChecksum(nil, wu1, wu2)
	if err != ErrChecksumWriteAllStop {
		t.Errorf("writeChecksum() with End=0 units = %v, want ErrChecksumWriteAllStop", err)
	}
}

// ===================== DefaultBufSize constant =====================

func TestDefaultBufSize(t *testing.T) {
	if DefaultBufSize != int(256*converter.KB) {
		t.Errorf("DefaultBufSize = %d, want %d", DefaultBufSize, int(256*converter.KB))
	}
}

// ===================== CHECKSUM constants =====================

func TestChecksumConstants(t *testing.T) {
	if CHECKSUM_MD5 != 1 {
		t.Errorf("CHECKSUM_MD5 = %d, want 1", CHECKSUM_MD5)
	}
	if CHECKSUM_CRC32 != 2 {
		t.Errorf("CHECKSUM_CRC32 = %d, want 2", CHECKSUM_CRC32)
	}
}

// ===================== ChecksumWriteUnit.Write edge cases =====================

// errorWriter always returns an error on Write
type errorWriter struct {
	err error
}

func (e *errorWriter) Write(p []byte) (n int, err error) { return 0, e.err }
func (e *errorWriter) Sum() interface{}                   { return nil }

func TestChecksumWriteUnitWrite_ChecksumWriterError(t *testing.T) {
	ew := &errorWriter{err: io.ErrUnexpectedEOF}
	wu := &ChecksumWriteUnit{
		ChecksumWriter: ew,
		SliceEnd:       0,
		End:            10,
		OnlySliceSum:   false,
	}

	// write() calls ChecksumWriter.Write which returns error
	_, err := wu.write([]byte("data"))
	if err != io.ErrUnexpectedEOF {
		t.Errorf("write() err = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestChecksumWriteUnitWrite_SliceDoneThenFull(t *testing.T) {
	// ptr reaches SliceEnd but is still < End, OnlySliceSum=false
	// → should store SliceSum and continue writing to full range
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       5,
		End:            10,
		OnlySliceSum:   false,
	}

	// Write 5 bytes to fill slice
	_, err := wu.Write([]byte("abcde"))
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}
	if wu.ptr != 5 {
		t.Errorf("ptr = %d, want 5", wu.ptr)
	}
	if wu.SliceSum == nil {
		t.Error("SliceSum should be set after slice is processed")
	}

	// Continue writing remaining 5 bytes to fill full range
	_, err = wu.Write([]byte("fghij"))
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}
	if wu.ptr != 10 {
		t.Errorf("ptr = %d, want 10", wu.ptr)
	}
}

func TestChecksumWriteUnitWrite_SliceDoneOnlySliceSum(t *testing.T) {
	// OnlySliceSum=true: first Write fills the slice (nil err),
	// second Write finds sliceLeft<=0 → ErrChecksumWriteStop
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       5,
		End:            10,
		OnlySliceSum:   true,
	}

	// Write 5 bytes to fill slice
	n, err := wu.Write([]byte("abcde"))
	if n != 5 {
		t.Errorf("Write() n = %d, want 5", n)
	}
	if err != nil {
		t.Errorf("Write() err = %v, want nil (slice filled)", err)
	}
	if wu.SliceSum == nil {
		t.Error("SliceSum should be set after slice is processed")
	}

	// OnlySliceSum=true, slice done → ErrChecksumWriteStop
	n, err = wu.Write([]byte("fghij"))
	if n != 0 {
		t.Errorf("Write() n = %d, want 0", n)
	}
	if err != ErrChecksumWriteStop {
		t.Errorf("Write() err = %v, want ErrChecksumWriteStop", err)
	}
}

// ===================== LocalFileEntity.OpenPath edge case =====================

func TestLocalFileEntityOpenPath_StatError(t *testing.T) {
	// Create a path where Open succeeds but Stat fails
	// On Unix, opening a directory succeeds but Stat on the file descriptor may fail for certain operations
	// Actually, opening a directory on macOS succeeds with os.Open, but Stat should work
	// Use a symlink to a nonexistent target: Open succeeds, Stat fails
	dir := t.TempDir()
	brokenLink := filepath.Join(dir, "broken")
	if err := os.Symlink("/nonexistent/target", brokenLink); err != nil {
		// macOS may require special permissions for symlinks; skip
		t.Skipf("cannot create symlink: %v", err)
	}

	lfc := NewLocalFileEntity(brokenLink)
	// On macOS, os.Open on a broken symlink may succeed (dereferences at open time)
	// but subsequent Stat should fail
	err := lfc.OpenPath()
	if err == nil {
		t.Error("OpenPath() should return error for broken symlink")
	}
}

// ===================== LocalFileEntity.writeChecksum error propagation =====================

func TestWriteChecksum_WriteError(t *testing.T) {
	ew := &errorWriter{err: io.ErrUnexpectedEOF}
	wu := &ChecksumWriteUnit{ChecksumWriter: ew, End: 10}

	err := (&LocalFileEntity{}).writeChecksum([]byte("data"), wu)
	if err != io.ErrUnexpectedEOF {
		t.Errorf("writeChecksum() err = %v, want io.ErrUnexpectedEOF", err)
	}
}

// ===================== createChecksumWriteUnit edge cases =====================

func TestCreateChecksumWriteUnit(t *testing.T) {
	lfc := &LocalFileEntity{LocalFileMeta: LocalFileMeta{Length: 100}}
	cw := NewHashChecksumWriter(md5.New())

	var capturedSum interface{}
	wu, deferFunc := lfc.createChecksumWriteUnit(cw, false, func(sum interface{}) {
		capturedSum = sum
	})
	defer func() { deferFunc(nil) }()

	if wu.End != 100 {
		t.Errorf("End = %d, want 100", wu.End)
	}
	if !wu.OnlySliceSum {
		t.Error("OnlySliceSum should be true when isAll=false")
	}

	// Verify the defer func captures sum when err is nil
	wu.Sum = []byte("test-sum")
	deferFunc(nil)
	if capturedSum == nil {
		t.Error("defer func should have captured Sum")
	}
}

func TestCreateChecksumWriteUnit_ErrorPath(t *testing.T) {
	lfc := &LocalFileEntity{LocalFileMeta: LocalFileMeta{Length: 100}}
	cw := NewHashChecksumWriter(md5.New())

	var capturedSum interface{}
	wu, deferFunc := lfc.createChecksumWriteUnit(cw, false, func(sum interface{}) {
		capturedSum = sum
	})
	defer func() { deferFunc(io.ErrUnexpectedEOF) }()

	// When err is non-nil, getSumFunc should NOT be called
	wu.Sum = []byte("test-sum")
	deferFunc(io.ErrUnexpectedEOF)
	if capturedSum != nil {
		t.Error("getSumFunc should NOT be called when err is non-nil")
	}
	// wu.Sum should still be set regardless
	if string(wu.Sum.([]byte)) != "test-sum" {
		t.Error("Sum should be set by write logic, defer func only reads it")
	}
}

// ===================== Write: sliceLeft <= 0, OnlySliceSum=false =====================

func TestChecksumWriteUnitWrite_SliceDoneContinueFull(t *testing.T) {
	// sliceLeft <= 0 (ptr >= SliceEnd), OnlySliceSum=false
	// → falls through to write(p) for the full range
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       5,
		End:            10,
		OnlySliceSum:   false,
	}
	wu.ptr = 5 // manually set ptr >= SliceEnd

	// Write 3 bytes (less than remaining End-ptr=5)
	n, err := wu.Write([]byte("abc"))
	if n != 3 {
		t.Errorf("Write() n = %d, want 3", n)
	}
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}
	if wu.ptr != 8 {
		t.Errorf("ptr = %d, want 8", wu.ptr)
	}

	// Write remaining 2 bytes to reach End=10
	n, err = wu.Write([]byte("de"))
	if n != 2 {
		t.Errorf("Write() n = %d, want 2", n)
	}
	if err != nil {
		t.Errorf("Write() err = %v, want nil (ptr reached End)", err)
	}
	if wu.ptr != 10 {
		t.Errorf("ptr = %d, want 10", wu.ptr)
	}
}

// ===================== Write: sliceLeft > lenP =====================

func TestChecksumWriteUnitWrite_SliceLargerThanData(t *testing.T) {
	// sliceLeft > len(p): data is smaller than remaining slice
	// → Write calls write(p) directly (no slice split), SliceSum not set yet
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		SliceEnd:       100,
		End:            100,
		OnlySliceSum:   true,
	}

	// Write only 3 bytes, much less than sliceLeft=100
	n, err := wu.Write([]byte("abc"))
	if n != 3 {
		t.Errorf("Write() n = %d, want 3", n)
	}
	if err != nil {
		t.Errorf("Write() err = %v, want nil", err)
	}
	if wu.ptr != 3 {
		t.Errorf("ptr = %d, want 3", wu.ptr)
	}
	// SliceSum is NOT set because sliceLeft > lenP → write(p) branch, no SliceSum assignment
	if wu.SliceSum != nil {
		t.Error("SliceSum should be nil when sliceLeft > lenP (no split write)")
	}
}

// ===================== write: handleEnd after ptr increment (data > remaining range) =====================

func TestChecksumWriteUnitWrite_DataExceedsRemaining(t *testing.T) {
	// End=10, ptr=8, write 5 bytes → i=2 (left=2 < lenP=5)
	// ptr becomes 10, then handleEnd() triggered → ErrChecksumWriteStop
	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{
		ChecksumWriter: cw,
		End:            10,
		OnlySliceSum:   false,
	}
	wu.ptr = 8

	n, err := wu.write([]byte("abcde"))
	if n != 2 {
		t.Errorf("write() n = %d, want 2 (truncated to remaining range)", n)
	}
	if err != ErrChecksumWriteStop {
		t.Errorf("write() err = %v, want ErrChecksumWriteStop (ptr reached End)", err)
	}
	if wu.ptr != 10 {
		t.Errorf("ptr = %d, want 10", wu.ptr)
	}
}

// ===================== Write: error in slice split path =====================

func TestChecksumWriteUnitWrite_SliceSplitError(t *testing.T) {
	// Error in p[:sliceLeft] write path (slice split mode)
	ew := &errorWriter{err: io.ErrUnexpectedEOF}
	wu := &ChecksumWriteUnit{
		ChecksumWriter: ew,
		SliceEnd:       5,
		End:            10,
		OnlySliceSum:   false,
	}

	_, err := wu.Write([]byte("abcde"))
	if err != io.ErrUnexpectedEOF {
		t.Errorf("Write() err = %v, want io.ErrUnexpectedEOF", err)
	}
}

// ===================== repeatRead with read error =====================

func TestRepeatRead_FileReadError(t *testing.T) {
	// Create a file, open it, then close the file handle to simulate read error
	dir := t.TempDir()
	f := filepath.Join(dir, "test.bin")
	if err := os.WriteFile(f, []byte("hello"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	lfc := NewLocalFileEntity(f)
	if lfc.OpenPath() != nil {
		t.Fatalf("OpenPath() err")
	}

	// Close the file before repeatRead to cause read error
	lfc.file.Close()
	lfc.file = nil // set to nil so repeatRead returns ErrFileIsNil

	cw := NewHashChecksumWriter(md5.New())
	wu := &ChecksumWriteUnit{ChecksumWriter: cw, End: 5}
	err := lfc.repeatRead(wu)
	if err != ErrFileIsNil {
		t.Errorf("repeatRead() err = %v, want ErrFileIsNil", err)
	}
}
