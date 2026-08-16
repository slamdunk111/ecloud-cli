package panupload

import (
	"os"
	"testing"

	"github.com/tickstep/cloudpan189-go/internal/file/uploader"
	"github.com/tickstep/cloudpan189-go/internal/localfile"
)

// newTestUploadingDatabase 构造内存中的 UploadingDatabase（不依赖文件 I/O）
func newTestUploadingDatabase(list []*Uploading) *UploadingDatabase {
	return &UploadingDatabase{UploadingList: list}
}

// newTestLocalFileMeta 构造测试用的 LocalFileMeta
func newTestLocalFileMeta(path string, length int64, md5 string) *localfile.LocalFileMeta {
	return &localfile.LocalFileMeta{
		Path:    path,
		Length:  length,
		MD5:     md5,
		ModTime: -1, // -1 表示跳过 clearModTimeChange 的 mtime 检查
	}
}

// stateA / stateB 用于区分的不同 InstanceState 指针
var stateA = &uploader.InstanceState{BlockList: []*uploader.BlockState{{ID: 1}}}
var stateB = &uploader.InstanceState{BlockList: []*uploader.BlockState{{ID: 2}}}

// ===================== UpdateUploading =====================

func TestUpdateUploading_NilMeta(t *testing.T) {
	ud := newTestUploadingDatabase(nil)
	ud.UpdateUploading(nil, stateA)
	if len(ud.UploadingList) != 0 {
		t.Error("nil meta should not add entry")
	}
}

func TestUpdateUploading_AppendNew(t *testing.T) {
	ud := newTestUploadingDatabase(nil)
	meta := newTestLocalFileMeta("/data/file.txt", 100, "abc123")
	ud.UpdateUploading(meta, stateA)
	if len(ud.UploadingList) != 1 {
		t.Fatalf("UpdateUploading append: list len = %d, want 1", len(ud.UploadingList))
	}
	if ud.UploadingList[0].State != stateA {
		t.Error("State should be the same pointer")
	}
}

func TestUpdateUploading_UpdateExistingByMD5(t *testing.T) {
	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta("/data/file.txt", 100, "abc123"), State: stateA},
	})
	meta := newTestLocalFileMeta("/data/other.txt", 100, "abc123") // same length+MD5
	ud.UpdateUploading(meta, stateB)
	if len(ud.UploadingList) != 1 {
		t.Fatalf("UpdateUploading should not append when match found, len = %d", len(ud.UploadingList))
	}
	if ud.UploadingList[0].State != stateB {
		t.Error("State pointer should be updated")
	}
	if ud.UploadingList[0].Path != "/data/file.txt" {
		t.Errorf("Path = %q, want /data/file.txt (original)", ud.UploadingList[0].Path)
	}
}

// ===================== Delete =====================

func TestDelete_NilMeta(t *testing.T) {
	ud := newTestUploadingDatabase(nil)
	if ud.Delete(nil) {
		t.Error("nil meta should return false")
	}
}

func TestDelete_ByMD5(t *testing.T) {
	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta("/data/a.txt", 100, "abc123"), State: stateA},
		{LocalFileMeta: newTestLocalFileMeta("/data/b.txt", 200, "def456"), State: stateB},
	})
	meta := newTestLocalFileMeta("/data/c.txt", 100, "abc123") // same length+MD5 as a.txt
	if !ud.Delete(meta) {
		t.Error("Delete should return true when match found")
	}
	if len(ud.UploadingList) != 1 {
		t.Fatalf("Delete should remove one entry, len = %d", len(ud.UploadingList))
	}
	if ud.UploadingList[0].Path != "/data/b.txt" {
		t.Errorf("remaining entry path = %q, want /data/b.txt", ud.UploadingList[0].Path)
	}
}

func TestDelete_ByPath(t *testing.T) {
	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta("/data/a.txt", 100, "abc123"), State: stateA},
	})
	meta := newTestLocalFileMeta("/data/a.txt", 999, "zzz") // same path, different MD5
	if !ud.Delete(meta) {
		t.Error("Delete should return true when path matches")
	}
	if len(ud.UploadingList) != 0 {
		t.Error("Delete should remove the entry")
	}
}

func TestDelete_NotFound(t *testing.T) {
	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta("/data/a.txt", 100, "abc123"), State: stateA},
	})
	meta := newTestLocalFileMeta("/data/nonexistent.txt", 200, "def456")
	if ud.Delete(meta) {
		t.Error("Delete should return false when no match found")
	}
	if len(ud.UploadingList) != 1 {
		t.Error("Delete should not modify list when no match")
	}
}

// ===================== Search =====================

func TestSearch_NilMeta(t *testing.T) {
	ud := newTestUploadingDatabase(nil)
	if ud.Search(nil) != nil {
		t.Error("nil meta should return nil")
	}
}

func TestSearch_MatchByMD5(t *testing.T) {
	dir := t.TempDir()
	fileA := dir + "/a.txt"
	fileB := dir + "/b.txt"
	os.WriteFile(fileA, []byte("a"), 0644)
	os.WriteFile(fileB, []byte("b"), 0644)

	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta(fileA, 100, "abc123"), State: stateA},
	})
	meta := newTestLocalFileMeta(fileB, 100, "abc123") // same length+MD5

	state := ud.Search(meta)
	if state != stateA {
		t.Error("Search should return state when MD5 matches")
	}
}

func TestSearch_MatchByPath_SameLength(t *testing.T) {
	dir := t.TempDir()
	fileA := dir + "/a.txt"
	os.WriteFile(fileA, []byte("a"), 0644)

	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta(fileA, 100, "abc123"), State: stateA},
	})
	meta := newTestLocalFileMeta(fileA, 100, "abc123") // same path, same length

	state := ud.Search(meta)
	if state != stateA {
		t.Fatal("Search should return state when path matches with same length")
	}
}

func TestSearch_MatchByPath_DifferentLength_DeletesOld(t *testing.T) {
	dir := t.TempDir()
	fileA := dir + "/a.txt"
	os.WriteFile(fileA, []byte("a"), 0644)

	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta(fileA, 100, "abc123"), State: stateA},
		{LocalFileMeta: newTestLocalFileMeta(dir+"/b.txt", 200, "def456"), State: stateB},
	})
	meta := newTestLocalFileMeta(fileA, 999, "zzz") // same path, different length

	state := ud.Search(meta)
	if state != nil {
		t.Error("Search should return nil when path matches but length differs (old entry deleted)")
	}
	if len(ud.UploadingList) != 1 {
		t.Fatalf("Search should delete old entry when length differs, len = %d", len(ud.UploadingList))
	}
	if ud.UploadingList[0].Path != dir+"/b.txt" {
		t.Errorf("remaining entry path = %q, want b.txt", ud.UploadingList[0].Path)
	}
}

func TestSearch_NotFound(t *testing.T) {
	dir := t.TempDir()
	fileA := dir + "/a.txt"
	os.WriteFile(fileA, []byte("a"), 0644)

	ud := newTestUploadingDatabase([]*Uploading{
		{LocalFileMeta: newTestLocalFileMeta(fileA, 100, "abc123"), State: stateA},
	})
	meta := newTestLocalFileMeta(dir+"/nonexistent.txt", 200, "def456")

	if ud.Search(meta) != nil {
		t.Error("Search should return nil when no match found")
	}
	// Search's clearModTimeChange may delete entries with nonexistent paths
	// (the nonexistent meta path is not in the list, so list should be unchanged)
	// But clearModTimeChange only iterates existing list entries, checking their paths
	// fileA exists, so it should not be deleted
	if len(ud.UploadingList) != 1 {
		t.Errorf("Search should not modify list when no match, len = %d", len(ud.UploadingList))
	}
}