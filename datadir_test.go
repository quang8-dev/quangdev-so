package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Lỗi Phùng gặp 2026-12-26: chạy exe trong file nén, WinRAR giải nén tạm,
// thư mục dữ liệu cạnh exe biến mất nên saveStore ghi file thất bại.
func TestSaveStoreRecreatesDeletedDataDir(t *testing.T) {
	oldDir, oldFb := dataDir, fallbackDirOverride
	defer func() { dataDir, fallbackDirOverride = oldDir, oldFb }()
	fallbackDirOverride = filepath.Join(t.TempDir(), "fallback")

	// Thư mục dữ liệu chưa tồn tại (sâu nhiều cấp).
	dataDir = filepath.Join(t.TempDir(), "Rar$EXa1.rartemp", "QuangDevSo-data")
	if err := saveStore(Store{}); err != nil {
		t.Fatalf("saveStore khi thư mục chưa có: %v", err)
	}
	if _, err := os.Stat(storePath()); err != nil {
		t.Fatalf("file dữ liệu không được tạo: %v", err)
	}

	// Thư mục dữ liệu bị xóa giữa chừng (thư mục tạm bị dọn).
	if err := os.RemoveAll(filepath.Dir(dataDir)); err != nil {
		t.Fatal(err)
	}
	if err := saveStore(Store{}); err != nil {
		t.Fatalf("saveStore sau khi thư mục bị xóa: %v", err)
	}
	if _, err := os.Stat(storePath()); err != nil {
		t.Fatalf("file dữ liệu không được tạo lại: %v", err)
	}
}

func TestSaveStoreFallsBackWhenDataDirUnwritable(t *testing.T) {
	oldDir, oldFb := dataDir, fallbackDirOverride
	defer func() { dataDir, fallbackDirOverride = oldDir, oldFb }()

	// dataDir trỏ vào một file thường: MkdirAll/ghi đều thất bại.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	dataDir = filepath.Join(blocker, "QuangDevSo-data")
	fallbackDirOverride = filepath.Join(t.TempDir(), "QuangDevSo")

	if err := saveStore(Store{}); err != nil {
		t.Fatalf("saveStore phải chuyển sang thư mục dự phòng: %v", err)
	}
	if dataDir != fallbackDirOverride {
		t.Fatalf("dataDir phải cập nhật sang dự phòng, đang là %s", dataDir)
	}
	if _, err := os.Stat(filepath.Join(fallbackDirOverride, "quangdev-so-data.json")); err != nil {
		t.Fatalf("file dự phòng không được tạo: %v", err)
	}
}

func TestIsTempExtractPath(t *testing.T) {
	tempRoot := `C:\Users\Administrator\AppData\Local\Temp`
	cases := []struct {
		path string
		want bool
	}{
		{`C:\Users\Administrator\AppData\Local\Temp\Rar$EXa12012.36968.rartemp\QuangDevSo.exe`, true},
		{`C:\Users\Phung\AppData\Local\Temp\QuangDevSo.exe`, true},
		{`C:\Users\Phung\Desktop\QuangDevSo\QuangDevSo.exe`, false},
		{`D:\PhanMem\QuangDevSo\QuangDevSo.exe`, false},
		{`C:\Program Files\QuangDevSo\QuangDevSo.exe`, false},
	}
	for _, c := range cases {
		if got := isTempExtractPath(c.path, tempRoot); got != c.want {
			t.Errorf("isTempExtractPath(%q) = %v, muốn %v", c.path, got, c.want)
		}
	}
	// Đường dẫn kiểu Unix dưới thư mục tạm của hệ thống.
	if !isTempExtractPath("/tmp/Rar$EXa9.rartemp/QuangDevSo", "/tmp") {
		t.Error("đường dẫn Rar$ kiểu Unix phải bị nhận diện là thư mục tạm")
	}
	if isTempExtractPath("/home/phung/QuangDevSo/QuangDevSo", "/tmp") {
		t.Error("thư mục thật không được nhận diện là thư mục tạm")
	}
}
