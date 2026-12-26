package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNormalizeArgs(t *testing.T) {
	got := normalizeArgs([]string{"/uninstall", "/silent", "/delete-data", `/dir=C:\Apps\QuangDevSo`, "/quiet", "-launch", "thuong"})
	want := []string{"-uninstall", "-silent", "-delete-data", `-dir=C:\Apps\QuangDevSo`, "-silent", "-launch", "thuong"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("normalizeArgs = %v, muốn %v", got, want)
	}
}

func TestInstallFromAndUninstallKeepsData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "QuangDevSo")
	fb := filepath.Join(t.TempDir(), "QuangDevSo-fallback")
	oldFb := fallbackDirOverride
	fallbackDirOverride = fb
	defer func() { fallbackDirOverride = oldFb }()

	o := options{mode: "install", dir: dir, noShortcut: true, silent: true}
	if _, _, err := installFrom(o, []byte("exe-gia"), []byte("ico-gia"), testDocs()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{exeName, iconName, uninstName, "HUONG-DAN.txt", "VERSION.txt"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("thiếu file sau khi cài: %s", f)
		}
	}
	// Dữ liệu người dùng xuất hiện sau khi cài; nâng cấp không được đụng vào.
	dataFile := filepath.Join(dir, dataDirName, "quangdev-so-data.json")
	if err := os.MkdirAll(filepath.Dir(dataFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(fb, 0o755); err != nil {
		t.Fatal(err)
	}
	fbFile := filepath.Join(fb, "quangdev-so-data.json")
	if err := os.WriteFile(fbFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := installFrom(o, []byte("exe-moi"), nil, testDocs()); err != nil {
		t.Fatal("nâng cấp lỗi:", err)
	}
	if _, err := os.Stat(dataFile); err != nil {
		t.Fatal("nâng cấp không được xóa dữ liệu")
	}

	// Gỡ mặc định: mất file chương trình, giữ cả hai nơi dữ liệu.
	if _, err := uninstall(options{mode: "uninstall", dir: dir, silent: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, exeName)); !os.IsNotExist(err) {
		t.Fatal("gỡ cài đặt phải xóa exe")
	}
	if _, err := os.Stat(dataFile); err != nil {
		t.Fatal("gỡ mặc định phải giữ dữ liệu cạnh exe")
	}
	if _, err := os.Stat(fbFile); err != nil {
		t.Fatal("gỡ mặc định phải giữ dữ liệu dự phòng %APPDATA%")
	}

	// Chỉ khi chọn rõ /delete-data mới xóa cả hai nơi dữ liệu.
	if _, err := uninstall(options{mode: "uninstall", dir: dir, silent: true, deleteData: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, dataDirName)); !os.IsNotExist(err) {
		t.Fatal("/delete-data phải xóa QuangDevSo-data")
	}
	if _, err := os.Stat(fb); !os.IsNotExist(err) {
		t.Fatal("/delete-data phải xóa thư mục dữ liệu dự phòng")
	}
}

func TestUnsafeInstallDirRefused(t *testing.T) {
	for _, dir := range []string{"/", ".", "x"} {
		if isSafeInstallDir(dir) {
			t.Fatalf("%q phải bị coi là không an toàn", dir)
		}
	}
	if _, err := uninstall(options{dir: "/", silent: true, deleteData: true}); err == nil {
		t.Fatal("gỡ ở thư mục gốc phải bị từ chối")
	}
}

func portOf(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindRunningHealth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			fmt.Fprint(w, `{"ok":true,"app":"quangdev-so","name":"QuangDev Sớ","version":"0.5.0"}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	port, version := findRunning(portOf(t, srv), 1)
	if port == 0 || version != "0.5.0" {
		t.Fatalf("findRunning = %d, %q; muốn cổng của server, 0.5.0", port, version)
	}
}

func TestFindRunningOldVersionAndOtherApp(t *testing.T) {
	// Bản cũ ≤0.4.1: không có /api/health, nhận diện qua license/status.
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/license/status" {
			fmt.Fprint(w, `{"machine_id":"abc","library_version":"1"}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer old.Close()
	if port, _ := findRunning(portOf(t, old), 1); port == 0 {
		t.Fatal("phải nhận diện được bản cũ qua /api/license/status")
	}

	// Chương trình khác chiếm cổng: không được nhận nhầm.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><title>Trang khác</title></html>")
	}))
	defer other.Close()
	if port, _ := findRunning(portOf(t, other), 1); port != 0 {
		t.Fatal("không được nhận nhầm chương trình khác là QuangDev Sớ")
	}
}

func TestNormalizeArgsShortcut(t *testing.T) {
	got := normalizeArgs([]string{"/shortcut"})
	if len(got) != 1 || got[0] != "-shortcut" {
		t.Fatalf("normalizeArgs /shortcut = %v", got)
	}
}

func TestRepairShortcutsNeedsInstalledExe(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "QuangDevSo")
	if _, _, err := repairShortcuts(options{mode: "shortcut", dir: dir, silent: true}); err == nil ||
		!strings.Contains(err.Error(), "cài đặt trước") {
		t.Fatalf("chưa cài mà sửa shortcut phải báo rõ, được: %v", err)
	}
}

func TestInstallWritesLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "QuangDevSo")
	o := options{mode: "install", dir: dir, noShortcut: true, silent: true}
	if _, _, err := installFrom(o, []byte("exe-gia"), nil, testDocs()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "install.log"))
	if err != nil || !strings.Contains(string(b), "Đã cài") {
		t.Fatalf("install.log phải ghi nhật ký cài đặt: %v %q", err, b)
	}
}

func TestPayloadMissingErrorIsClear(t *testing.T) {
	// Bản dev trong repo chỉ có payload/README.txt; nếu payload thật đang
	// có mặt (đang build phát hành) thì bỏ qua.
	if _, err := payloadFS.ReadFile("payload/" + exeName); err == nil {
		t.Skip("payload thật đang có mặt")
	}
	if _, _, err := install(options{dir: filepath.Join(t.TempDir(), "QuangDevSo"), silent: true}); err == nil ||
		!strings.Contains(err.Error(), "thiếu file") {
		t.Fatalf("thiếu payload phải báo rõ, được: %v", err)
	}
}

// testDocs là bộ tài liệu nhúng giả lập đủ thành phần bắt buộc.
func testDocs() []payloadDoc {
	return []payloadDoc{
		{rel: docsDirName + "/" + guidePDFName, data: []byte("%PDF-gia")},
		{rel: docsDirName + "/Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md", data: []byte("# Huong dan")},
		{rel: docsDirName + "/quangdev-so-logo-chua-co.png", data: []byte("png-logo")},
		{rel: docsDirName + "/huong-dan-quangdev-so-images/01-cai-dat.png", data: []byte("png-1")},
		{rel: "BAT-DAU-O-DAY.txt", data: []byte("bat dau")},
		{rel: "README.md", data: []byte("# README")},
	}
}

func TestValidateDocs(t *testing.T) {
	if err := validateDocs(testDocs()); err != nil {
		t.Fatal("bộ tài liệu đủ phải hợp lệ:", err)
	}
	if err := validateDocs(testDocs()[:3]); err == nil {
		t.Fatal("thiếu tài liệu bắt buộc phải báo lỗi")
	}
	noImg := testDocs()
	noImg = append(noImg[:3], noImg[4:]...)
	if err := validateDocs(noImg); err == nil {
		t.Fatal("thiếu hình ảnh hướng dẫn phải báo lỗi")
	}
	bad := append(testDocs(), payloadDoc{rel: "../thoat.txt", data: []byte("x")})
	if err := validateDocs(bad); err == nil {
		t.Fatal("đường dẫn thoát thư mục cài phải bị chặn")
	}
}

func TestInstallFromWritesDocsAndUninstallRemoves(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "QuangDevSo")
	o := options{mode: "install", dir: dir, noShortcut: true, silent: true}
	if _, _, err := installFrom(o, []byte("exe-gia"), []byte("ico-gia"), testDocs()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		filepath.Join(docsDirName, guidePDFName),
		filepath.Join(docsDirName, "Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md"),
		filepath.Join(docsDirName, "huong-dan-quangdev-so-images", "01-cai-dat.png"),
		"BAT-DAU-O-DAY.txt", "README.md",
	} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("thiếu tài liệu sau khi cài: %s", f)
		}
	}
	// Dữ liệu người dùng không bị đụng khi gỡ (mặc định giữ).
	dataFile := filepath.Join(dir, dataDirName, "quangdev-so-data.json")
	if err := os.MkdirAll(filepath.Dir(dataFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := uninstall(options{mode: "uninstall", dir: dir, silent: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, docsDirName)); !os.IsNotExist(err) {
		t.Fatal("gỡ cài đặt phải xóa thư mục hướng dẫn")
	}
	if _, err := os.Stat(dataFile); err != nil {
		t.Fatal("gỡ mặc định phải giữ dữ liệu")
	}
}

func TestCreateShortcutsIncludesGuide(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, docsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, docsDirName, guidePDFName), []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Trên Linux không có cách tạo .lnk nên các kết quả sẽ lỗi, nhưng
	// phải đủ 4 shortcut: phần mềm + hướng dẫn, Desktop + Start Menu.
	results := createShortcuts(dir, "")
	if len(results) != 4 {
		t.Fatalf("muốn 4 shortcut, được %d", len(results))
	}
	folders := map[string]bool{}
	for _, r := range results {
		folders[r.Folder] = true
	}
	for _, want := range []string{"Desktop", "Programs", "Desktop (hướng dẫn)", "Programs (hướng dẫn)"} {
		if !folders[want] {
			t.Fatalf("thiếu shortcut %s trong %v", want, folders)
		}
	}
}
