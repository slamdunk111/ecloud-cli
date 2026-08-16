package pandownload

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/tickstep/cloudpan189-api/cloudpan/apierror"
	"github.com/tickstep/cloudpan189-go/internal/taskframework"
)

// ===================== CheckFileValid =====================

func TestCheckFileValid(t *testing.T) {
	// 当前实现为 stub，始终返回 nil
	err := CheckFileValid("/tmp/test.txt", &cloudpan.AppFileEntity{FileId: "1"})
	if err != nil {
		t.Errorf("CheckFileValid stub should return nil, got: %v", err)
	}
}

// ===================== FileExist =====================

func TestFileExist(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name     string
		setup    func() string // returns path to check
		want     bool
	}{
		{"nonzero file", func() string {
			p := filepath.Join(dir, "nonzero.txt")
			 os.WriteFile(p, []byte("data"), 0644)
			 return p
		}, true},
		{"empty file", func() string {
			p := filepath.Join(dir, "empty.txt")
			os.WriteFile(p, []byte{}, 0644)
			return p
		}, false}, // size == 0 → false
		{"nonexistent", func() string {
			return filepath.Join(dir, "nonexistent.txt")
		}, false},
		{"downloading suffix exists", func() string {
			p := filepath.Join(dir, "partial.txt")
			os.WriteFile(p, []byte("data"), 0644)
			os.WriteFile(p+DownloadSuffix, []byte("partial"), 0644)
			return p
		}, false}, // downloading suffix → false
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.setup()
			got := FileExist(path)
			if got != tt.want {
				t.Errorf("FileExist(%q) = %v, want %v", path, got, tt.want)
			}
		})
	}
}

// ===================== handleError =====================

func TestHandleError(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		wantNeedRetry bool
	}{
		{"nil error", nil, true}, // nil → default case → NeedRetry = true
		{"ApiCodeFileNotFound", apierror.NewApiError(apierror.ApiCodeFileNotFoundCode, "not found"), false},
		{"ApiCodeOther", apierror.NewApiError(apierror.ApiCodeFailed, "other"), true},
		{"PathError", &os.PathError{Op: "open", Path: "/tmp/test", Err: os.ErrPermission}, false},
		{"generic error", os.ErrPermission, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dtu := &DownloadTaskUnit{}
			result := &taskframework.TaskUnitRunResult{Err: tt.err}
			dtu.handleError(result)
			if result.NeedRetry != tt.wantNeedRetry {
				t.Errorf("handleError(%v): NeedRetry = %v, want %v", tt.err, result.NeedRetry, tt.wantNeedRetry)
			}
		})
	}
}