// QuangDevSo-Setup — bộ cài đặt QuangDev Sớ cho Windows (không cần Admin).
//
// Bộ cài MỘT FILE DUY NHẤT: nhúng trọn bộ QuangDevSo.exe, icon/logo
// chùa cổ, hướng dẫn PDF + Markdown + hình ảnh, README/BAT-DAU-O-DAY.
// Cài QuangDevSo.exe (nhúng kèm trong bộ cài) vào
// %LOCALAPPDATA%\QuangDevSo, tạo shortcut Desktop + Start Menu với icon
// chùa cổ, đăng ký mục gỡ cài đặt cho người dùng hiện tại (HKCU, không
// cần Admin) và chép chính bộ cài thành QuangDevSo-Uninstall.exe trong
// thư mục cài. Gỡ cài đặt mặc định GIỮ LẠI dữ liệu (QuangDevSo-data cạnh
// exe và thư mục dự phòng %APPDATA%\QuangDevSo); chỉ xóa dữ liệu khi
// người dùng chọn rõ (/delete-data hoặc trả lời Có ở menu).
//
// Dùng tương tác (menu tiếng Việt, bấm đúp) hoặc dòng lệnh:
//
//	QuangDevSo-Setup.exe /silent [/launch] [/dir <thư-mục>] [/no-shortcut]
//	QuangDevSo-Setup.exe /shortcut        tạo lại shortcut Desktop + Start Menu
//	QuangDevSo-Setup.exe /uninstall /silent [/delete-data]
//	QuangDevSo-Uninstall.exe            (menu gỡ cài đặt)
//
// Dấu gạch chéo (/) và dấu gạch ngang (-) đều dùng được.
//
// Nếu một bản QuangDev Sớ đang chạy (nhận diện qua /api/health trên các
// cổng 8791–8800 như startup.go của phần mềm chính), bộ cài thông báo và
// mở bản đang chạy thay vì cài/gỡ chồng lên hoặc chạy trùng; hãy bấm
// "Thoát phần mềm" trong giao diện rồi chạy lại bộ cài. Cờ /force bỏ qua
// kiểm tra này (không khuyến khích: file exe đang chạy sẽ bị Windows khóa).
//
// Mã thoát: 0 = xong, 1 = lỗi, 2 = sai tham số, 3 = bản cũ đang chạy
// (chưa cài/gỡ gì cả).
package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"quangdev-so/internal/shortcut"
)

//go:embed all:payload
var payloadFS embed.FS

const (
	setupVersion      = "0.6.4"
	appID             = "quangdev-so"
	appName           = "QuangDev Sớ"
	exeName           = "QuangDevSo.exe"
	iconName          = "QuangDevSo.ico"
	uninstName        = "QuangDevSo-Uninstall.exe"
	shortcutName      = "QuangDev Sớ"
	guideShortcutName = "Hướng dẫn QuangDev Sớ"
	docsDirName       = "Huong-dan"
	guidePDFName      = "Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.pdf"
	dataDirName       = "QuangDevSo-data"
	portStart         = 8791
	portCount         = 10 // 8791–8800, khớp startup.go/main.go của phần mềm chính
)

// exitRunning: bản cũ đang chạy, bộ cài chưa làm gì.
const exitRunning = 3

type options struct {
	mode       string // install | uninstall | open | shortcut
	silent     bool
	dir        string
	launch     bool
	noShortcut bool
	deleteData bool
	force      bool
}

// fallbackDirOverride chỉ dùng trong test để trỏ thư mục dữ liệu dự phòng
// vào TempDir thay vì %APPDATA%\QuangDevSo thật.
var fallbackDirOverride string

// installDir là thư mục cài mặc định cho người dùng hiện tại.
func installDir() string {
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		return filepath.Join(base, "QuangDevSo")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "QuangDevSo")
}

// fallbackDataDir khớp fallbackDataDir() của phần mềm chính: nơi dữ liệu
// được lưu khi không ghi được cạnh exe.
func fallbackDataDir() string {
	if fallbackDirOverride != "" {
		return fallbackDirOverride
	}
	if runtime.GOOS == "windows" {
		if app := os.Getenv("APPDATA"); app != "" {
			return filepath.Join(app, "QuangDevSo")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".quangdev-so")
}

func (o options) targetDir() string {
	if o.dir != "" {
		return o.dir
	}
	return installDir()
}

// isSafeInstallDir chặn gỡ/xóa nhầm vào thư mục gốc hoặc thư mục hệ thống
// của người dùng (ví dụ /dir trỏ nhầm vào %LOCALAPPDATA% hay thư mục nhà).
func isSafeInstallDir(dir string) bool {
	clean := filepath.Clean(dir)
	if clean == "." || clean == string(filepath.Separator) {
		return false
	}
	if vol := filepath.VolumeName(clean); vol != "" && clean == vol+string(filepath.Separator) {
		return false
	}
	// Thư mục cài phải có ít nhất 2 cấp dưới gốc ổ đĩa / thư mục nhà.
	parts := strings.Split(strings.Trim(clean, string(filepath.Separator)), string(filepath.Separator))
	if len(parts) < 2 {
		return false
	}
	for _, env := range []string{"LOCALAPPDATA", "APPDATA", "USERPROFILE", "HOME", "SystemRoot", "ProgramFiles", "ProgramFiles(x86)"} {
		if v := os.Getenv(env); v != "" && strings.EqualFold(clean, filepath.Clean(v)) {
			return false
		}
	}
	if home, err := os.UserHomeDir(); err == nil && strings.EqualFold(clean, filepath.Clean(home)) {
		return false
	}
	return true
}

func payload(name string) ([]byte, error) {
	b, err := payloadFS.ReadFile("payload/" + name)
	if err != nil || len(b) == 0 {
		return nil, fmt.Errorf("bộ cài thiếu file %s nhúng kèm — hãy dùng QuangDevSo-Setup.exe trong gói phát hành, hoặc build lại bằng scripts/build-setup.ps1 (Windows) / scripts/build-setup.sh", name)
	}
	return b, nil
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o755); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

// ---------- Nhận diện bản đang chạy (khớp startup.go) ----------

// probePort kiểm tra cổng có phải QuangDev Sớ đang chạy không. Bản mới có
// /api/health; bản cũ (≤0.4.1) nhận diện qua /api/license/status và tiêu
// đề trang chính. Trả về phiên bản nếu biết.
func probePort(client *http.Client, port int) (version string, ours bool) {
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	if resp, err := client.Get(base + "/api/health"); err == nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		var h struct {
			OK      bool   `json:"ok"`
			App     string `json:"app"`
			Version string `json:"version"`
		}
		if resp.StatusCode == http.StatusOK && json.Unmarshal(body, &h) == nil &&
			h.OK && h.App == appID {
			return h.Version, true
		}
	}
	if resp, err := client.Get(base + "/api/license/status"); err == nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		var s map[string]any
		if resp.StatusCode == http.StatusOK && json.Unmarshal(body, &s) == nil {
			_, hasMachine := s["machine_id"]
			_, hasLib := s["library_version"]
			if hasMachine && hasLib {
				if v, ok := s["app_version"].(string); ok {
					return v, true
				}
				return "", true
			}
		}
	}
	if resp, err := client.Get(base + "/"); err == nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK && strings.Contains(string(body), appName) {
			return "", true
		}
	}
	return "", false
}

// findRunning quét các cổng 8791–8800, trả về cổng + phiên bản của bản
// QuangDev Sớ đang chạy (port = 0 nếu không có bản nào đang chạy).
func findRunning(start, count int) (port int, version string) {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	for p := start; p < start+count; p++ {
		if v, ours := probePort(client, p); ours {
			return p, v
		}
	}
	return 0, ""
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// runningError báo bản cũ đang chạy. Ở chế độ tương tác (hoặc khi người
// dùng muốn mở phần mềm) thì mở luôn bản đang chạy trong trình duyệt thay
// vì chạy trùng một bản nữa.
func runningError(o options, port int, version string) error {
	ver := ""
	if version != "" {
		ver = " v" + version
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	fmt.Printf("Một bản %s%s đang chạy tại %s\n", appName, ver, url)
	if !o.silent || o.launch {
		if err := openBrowser(url); err == nil {
			fmt.Println("Đã mở bản đang chạy trong trình duyệt.")
		} else {
			fmt.Println("Hãy mở trình duyệt và gõ:", url)
		}
	}
	fmt.Println("Chưa cài/gỡ gì cả. Muốn cài bản mới hoặc gỡ cài đặt, hãy bấm \"Thoát phần mềm\"")
	fmt.Println("ở góc phải giao diện (hoặc đóng QuangDevSo.exe trong Task Manager) rồi chạy lại bộ cài.")
	return errRunning
}

var errRunning = fmt.Errorf("bản cũ đang chạy")

// ---------- Cài đặt ----------

const guideText = `QuangDev Sớ — hướng dẫn nhanh
================================

MỞ PHẦN MỀM
- Đây là bộ cài một file duy nhất: phần mềm, hướng dẫn PDF/Markdown kèm
  hình ảnh và logo chùa cổ đều nhúng sẵn trong file Setup, không cần
  giải nén zip. Cài xong có shortcut "QuangDev Sớ" (phần mềm) và
  "Hướng dẫn QuangDev Sớ" (mở hướng dẫn PDF) trên Desktop + Start Menu.
- Bấm đúp shortcut "QuangDev Sớ" trên Desktop (hoặc trong Start Menu).
  Trình duyệt tự mở giao diện tại http://127.0.0.1:8791/
- Nếu Windows SmartScreen cảnh báo (bản chưa ký số): bấm
  More info -> Run anyway nếu tin tưởng nguồn file.
- Dùng xong bấm nút "Thoát phần mềm" ở góc phải giao diện để đóng hẳn,
  không chạy nền. Đóng tab trình duyệt thôi thì phần mềm vẫn chạy nền;
  bấm đúp shortcut lần nữa sẽ mở lại đúng bản đang chạy.

DỮ LIỆU
- Dữ liệu (hồ sơ tín chủ, lịch sử sớ, bản quyền, cấu hình AI) nằm trong
  thư mục QuangDevSo-data cạnh file exe; nếu không ghi được cạnh exe,
  phần mềm tự dùng %APPDATA%\QuangDevSo.
- Nâng cấp bằng bộ cài mới không làm mất dữ liệu.
- Hãy sao lưu dữ liệu bằng nút sao lưu JSON trong phần mềm trước khi
  gỡ cài đặt kèm xóa dữ liệu.

THIẾU SHORTCUT TRÊN DESKTOP
- Chạy QuangDevSo-Setup.exe /shortcut (hoặc chọn mục 4 trong menu bộ
  cài, hoặc bấm nút "Tạo shortcut Desktop" ở đầu giao diện phần mềm)
  để tạo lại shortcut Desktop + Start Menu mà không cài lại.
- Tạo tay: mở thư mục cài (%LOCALAPPDATA%\QuangDevSo), bấm chuột phải
  QuangDevSo.exe -> Send to -> Desktop (create shortcut).
- Nhật ký cài đặt/shortcut ghi ở install.log trong thư mục cài.

GỠ CÀI ĐẶT
- Vào Settings -> Apps -> QuangDev Sớ -> Uninstall, hoặc chạy
  QuangDevSo-Uninstall.exe trong thư mục cài.
- Mặc định dữ liệu được GIỮ LẠI; chỉ bị xóa khi bạn chọn rõ
  "xóa luôn dữ liệu" (hoặc cờ /delete-data khi gỡ im lặng).

CÀI/GỠ IM LẶNG (dành cho quản trị)
- Cài:  QuangDevSo-Setup.exe /silent /launch
- Gỡ:   QuangDevSo-Setup.exe /uninstall /silent
- Gỡ kèm xóa dữ liệu: thêm /delete-data
- Tạo lại shortcut: QuangDevSo-Setup.exe /shortcut
`

// payloadDoc là một tài liệu nhúng trong bộ cài (hướng dẫn PDF/Markdown,
// hình ảnh hướng dẫn, README, BAT-DAU-O-DAY, logo), ghi vào thư mục cài
// theo đường dẫn tương đối rel (dùng dấu /).
type payloadDoc struct {
	rel  string
	data []byte
}

// requiredDocs là các tài liệu bắt buộc phải có trong payload/docs khi
// build bộ cài một file duy nhất; thiếu bất kỳ file nào (kể cả không có
// hình ảnh hướng dẫn) thì bộ cài báo lỗi rõ ràng thay vì cài thiếu.
var requiredDocs = []string{
	docsDirName + "/" + guidePDFName,
	docsDirName + "/Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md",
	docsDirName + "/quangdev-so-logo-chua-co.png",
	"BAT-DAU-O-DAY.txt",
	"README.md",
}

// validateDocs kiểm tra danh sách tài liệu nhúng: đủ file bắt buộc, có
// hình ảnh hướng dẫn, đường dẫn an toàn (không thoát khỏi thư mục cài),
// không file rỗng/trùng. Tách riêng để test được không cần payload thật.
func validateDocs(docs []payloadDoc) error {
	seen := map[string]bool{}
	images := 0
	for _, d := range docs {
		clean := filepath.ToSlash(filepath.Clean(d.rel))
		if clean != d.rel || strings.HasPrefix(clean, "../") || clean == ".." ||
			filepath.IsAbs(d.rel) || strings.Contains(d.rel, "\\") {
			return fmt.Errorf("đường dẫn tài liệu nhúng không an toàn: %q", d.rel)
		}
		if len(d.data) == 0 {
			return fmt.Errorf("tài liệu nhúng rỗng: %s", d.rel)
		}
		if seen[d.rel] {
			return fmt.Errorf("tài liệu nhúng trùng: %s", d.rel)
		}
		seen[d.rel] = true
		if strings.HasPrefix(d.rel, docsDirName+"/huong-dan-quangdev-so-images/") &&
			strings.HasSuffix(strings.ToLower(d.rel), ".png") {
			images++
		}
	}
	for _, req := range requiredDocs {
		if !seen[req] {
			return fmt.Errorf("bộ cài thiếu tài liệu nhúng %s — hãy build lại bằng scripts/build-setup.sh hoặc scripts/build-setup.ps1", req)
		}
	}
	if images == 0 {
		return fmt.Errorf("bộ cài thiếu hình ảnh hướng dẫn nhúng kèm — hãy build lại bằng scripts/build-setup.sh hoặc scripts/build-setup.ps1")
	}
	return nil
}

// payloadDocs đọc toàn bộ tài liệu nhúng dưới payload/docs (cấu trúc thư
// mục khớp cấu trúc ghi vào thư mục cài).
func payloadDocs() ([]payloadDoc, error) {
	var docs []payloadDoc
	err := fs.WalkDir(payloadFS, "payload/docs", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := payloadFS.ReadFile(path)
		if err != nil {
			return err
		}
		docs = append(docs, payloadDoc{rel: strings.TrimPrefix(path, "payload/docs/"), data: b})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("không đọc được tài liệu nhúng trong bộ cài: %w — hãy dùng file Setup trong gói phát hành, hoặc build lại bằng scripts/build-setup.sh", err)
	}
	if err := validateDocs(docs); err != nil {
		return nil, err
	}
	return docs, nil
}

func copySelf(dst string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if abs, _ := filepath.Abs(self); strings.EqualFold(abs, dst) {
		return nil
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	return writeFile(dst, b)
}

// installFrom ghi các file chương trình vào thư mục cài. Tách khỏi việc
// đọc payload nhúng để test được. Không bao giờ đụng vào dữ liệu người
// dùng (QuangDevSo-data / %APPDATA%\QuangDevSo).
func installFrom(o options, exe, icon []byte, docs []payloadDoc) (string, []shortcut.Result, error) {
	dir := o.targetDir()
	if !isSafeInstallDir(dir) {
		return "", nil, fmt.Errorf("thư mục cài không an toàn: %s — hãy chọn thư mục riêng, ví dụ %%LOCALAPPDATA%%\\QuangDevSo", dir)
	}
	if err := writeFile(filepath.Join(dir, exeName), exe); err != nil {
		return "", nil, fmt.Errorf("không ghi được vào %s: %w (nếu %s đang chạy, hãy bấm \"Thoát phần mềm\" rồi thử lại)", dir, err, appName)
	}
	iconPath := ""
	if len(icon) > 0 {
		p := filepath.Join(dir, iconName)
		if err := writeFile(p, icon); err == nil {
			iconPath = p
		}
	}
	for _, d := range docs {
		if err := writeFile(filepath.Join(dir, filepath.FromSlash(d.rel)), d.data); err != nil {
			return "", nil, fmt.Errorf("không ghi được tài liệu %s vào thư mục cài: %w", d.rel, err)
		}
	}
	_ = writeFile(filepath.Join(dir, "HUONG-DAN.txt"), []byte(guideText))
	_ = writeFile(filepath.Join(dir, "VERSION.txt"), []byte(appName+" "+setupVersion+"\n"))
	if err := copySelf(filepath.Join(dir, uninstName)); err != nil {
		return "", nil, err
	}
	var results []shortcut.Result
	if !o.noShortcut {
		results = createShortcuts(dir, iconPath)
	}
	if err := registerUninstall(dir, iconPath); err != nil {
		fmt.Println("Cảnh báo: không đăng ký được mục gỡ cài đặt trong Settings:", err)
		appendInstallLog(dir, "Không đăng ký được mục gỡ cài đặt trong Settings: "+err.Error())
	}
	appendInstallLog(dir, "Đã cài "+appName+" "+setupVersion+" vào "+dir)
	for _, r := range results {
		appendInstallLog(dir, r.Summary())
	}
	return dir, results, nil
}

// createShortcuts tạo shortcut Desktop + Start Menu bằng nhiều cách dự
// phòng (PowerShell -ExecutionPolicy Bypass, VBScript/cscript, ghi trực
// tiếp .lnk), nhiều vị trí Desktop thật (kể cả OneDrive chuyển hướng),
// và chỉ coi là xong khi kiểm chứng file .lnk tồn tại. Xem
// internal/shortcut.
func createShortcuts(dir, iconPath string) []shortcut.Result {
	spec := shortcut.Spec{
		Name: shortcutName, Target: filepath.Join(dir, exeName), WorkDir: dir,
		IconPath:    iconPath,
		Description: appName + " — phần mềm viết sớ song ngữ Hán–Việt",
	}
	results := []shortcut.Result{
		shortcut.Create("Desktop", spec),
		shortcut.Create("Programs", spec),
	}
	// Shortcut mở hướng dẫn PDF (Desktop + Start Menu), icon chùa cổ như
	// phần mềm. Chỉ tạo khi file hướng dẫn đã có trong thư mục cài.
	guidePDF := filepath.Join(dir, docsDirName, guidePDFName)
	if _, err := os.Stat(guidePDF); err == nil {
		guideSpec := shortcut.Spec{
			Name: guideShortcutName, Target: guidePDF,
			WorkDir: filepath.Join(dir, docsDirName), IconPath: iconPath,
			Description: "Hướng dẫn cài đặt và sử dụng " + appName,
		}
		for _, folder := range []string{"Desktop", "Programs"} {
			r := shortcut.Create(folder, guideSpec)
			r.Folder = folder + " (hướng dẫn)"
			results = append(results, r)
		}
	}
	return results
}

// appendInstallLog ghi nhật ký cài đặt vào thư mục cài để chẩn đoán khi
// shortcut không xuất hiện (cửa sổ console đóng nhanh, không kịp đọc).
func appendInstallLog(dir, line string) {
	f, err := os.OpenFile(filepath.Join(dir, "install.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(time.Now().Format("2006-01-02 15:04:05") + " " + line + "\n")
}

// reportShortcuts in kết quả tạo shortcut; nếu Desktop thất bại thì
// hướng dẫn tạo tay và (ở chế độ tương tác) hiện MessageBox rõ ràng.
// Trả về true nếu shortcut Desktop đã có thật.
func reportShortcuts(o options, dir string, results []shortcut.Result) bool {
	desktopOK := o.noShortcut
	for _, r := range results {
		fmt.Println(r.Summary())
		if r.Folder == "Desktop" && r.OK() {
			desktopOK = true
		}
	}
	if desktopOK {
		return true
	}
	manual := "Phần mềm đã cài xong nhưng chưa tạo được shortcut trên Desktop.\n\n" +
		"Cách tạo lại ngay:\n" +
		"1. Chạy QuangDevSo-Setup.exe /shortcut (hoặc mở bộ cài, chọn mục 4).\n" +
		"2. Hoặc mở thư mục cài " + dir + ", bấm chuột phải QuangDevSo.exe -> Send to -> Desktop (create shortcut).\n" +
		"3. Hoặc mở phần mềm rồi bấm nút \"Tạo shortcut Desktop\" ở đầu giao diện.\n\n" +
		"Chi tiết lỗi ghi ở install.log trong thư mục cài."
	fmt.Println(manual)
	if !o.silent {
		showMessageBox(appName+" — chưa tạo được shortcut Desktop", manual)
	}
	return false
}

// repairShortcuts là chế độ /shortcut: tạo lại shortcut Desktop + Start
// Menu cho bản đã cài, không cài lại, không đụng dữ liệu. Chạy được cả
// khi phần mềm đang mở.
func repairShortcuts(o options) (string, []shortcut.Result, error) {
	dir := o.targetDir()
	if !isSafeInstallDir(dir) {
		return "", nil, fmt.Errorf("thư mục không an toàn: %s", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, exeName)); err != nil {
		return "", nil, fmt.Errorf("chưa thấy %s trong %s — hãy cài đặt trước (chọn mục 1), hoặc chỉ đúng thư mục bằng /dir", exeName, dir)
	}
	iconPath := filepath.Join(dir, iconName)
	if _, err := os.Stat(iconPath); err != nil {
		iconPath = ""
	}
	results := createShortcuts(dir, iconPath)
	for _, r := range results {
		appendInstallLog(dir, "[sửa shortcut] "+r.Summary())
	}
	return dir, results, nil
}

func install(o options) (string, []shortcut.Result, error) {
	exe, err := payload(exeName)
	if err != nil {
		return "", nil, err
	}
	icon, _ := payloadFS.ReadFile("payload/" + iconName) // thiếu icon: shortcut dùng icon chùa cổ của chính exe
	docs, err := payloadDocs()
	if err != nil {
		return "", nil, err
	}
	return installFrom(o, exe, icon, docs)
}

// ---------- Gỡ cài đặt ----------

// uninstall gỡ file chương trình, shortcut và mục đăng ký gỡ cài đặt.
// Dữ liệu chỉ bị xóa khi deleteData = true (người dùng chọn rõ).
func uninstall(o options) (string, error) {
	dir := o.targetDir()
	if !isSafeInstallDir(dir) {
		return "", fmt.Errorf("thư mục gỡ không an toàn: %s — bộ cài từ chối gỡ ở đây để tránh xóa nhầm", dir)
	}
	shortcut.Remove("Desktop", shortcutName)
	shortcut.Remove("Programs", shortcutName)
	shortcut.Remove("Desktop", guideShortcutName)
	shortcut.Remove("Programs", guideShortcutName)
	unregisterUninstall()
	for _, f := range []string{exeName, iconName, "HUONG-DAN.txt", "VERSION.txt",
		"BAT-DAU-O-DAY.txt", "README.md", "install.log"} {
		_ = os.Remove(filepath.Join(dir, f))
	}
	_ = os.RemoveAll(filepath.Join(dir, docsDirName))
	if o.deleteData {
		_ = os.RemoveAll(filepath.Join(dir, dataDirName))
		// Thư mục dự phòng %APPDATA%\QuangDevSo cũng là dữ liệu của phần
		// mềm; chỉ xóa ở đây vì người dùng đã chọn rõ xóa dữ liệu. Thư mục
		// dữ liệu tùy chỉnh qua biến môi trường QUANGDEV_SO_DATA không bị đụng.
		if fb := fallbackDataDir(); fb != "" && isSafeInstallDir(fb) {
			_ = os.RemoveAll(fb)
		}
	}
	scheduleSelfDelete(filepath.Join(dir, uninstName), dir)
	return dir, nil
}

// ---------- Menu tương tác ----------

func ask(r *bufio.Reader, prompt, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", prompt, def)
	} else {
		fmt.Printf("%s: ", prompt)
	}
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func askYes(r *bufio.Reader, prompt string, def bool) bool {
	d := "c/K"
	if def {
		d = "C/k"
	}
	v := strings.ToLower(ask(r, prompt+" ("+d+")", ""))
	if v == "" {
		return def
	}
	return v == "c" || v == "co" || v == "có" || v == "y" || v == "yes"
}

func interactive(o options) options {
	r := bufio.NewReader(os.Stdin)
	fmt.Println("========================================")
	fmt.Println("  QuangDev Sớ", setupVersion, "— bộ cài đặt")
	fmt.Println("  Không cần quyền Admin.")
	fmt.Println("  Cài vào:", o.targetDir())
	fmt.Println("========================================")
	fmt.Println("1. Cài đặt / nâng cấp QuangDev Sớ")
	fmt.Println("2. Gỡ cài đặt QuangDev Sớ")
	fmt.Println("3. Mở bản QuangDev Sớ đang chạy")
	fmt.Println("4. Tạo lại shortcut Desktop + Start Menu (không cài lại)")
	fmt.Println("0. Thoát")
	switch ask(r, "Chọn", "1") {
	case "1":
		o.mode = "install"
		o.launch = askYes(r, "Cài xong mở phần mềm luôn?", true)
	case "2":
		o.mode = "uninstall"
		if !askYes(r, "Gỡ cài đặt? Dữ liệu mặc định được giữ lại", true) {
			o.mode = ""
			return o
		}
		o.deleteData = askYes(r, "XÓA LUÔN dữ liệu (hồ sơ, lịch sử sớ, bản quyền, cấu hình AI)? Chọn Không để giữ lại", false)
		if o.deleteData && !askYes(r, "Chắc chắn xóa dữ liệu? Không khôi phục được nếu chưa sao lưu", false) {
			o.deleteData = false
		}
	case "3":
		o.mode = "open"
	case "4":
		o.mode = "shortcut"
	default:
		o.mode = ""
	}
	return o
}

// confirmUninstall hỏi xác nhận khi gỡ bằng cờ nhưng không im lặng.
func confirmUninstall(o options) (options, bool) {
	r := bufio.NewReader(os.Stdin)
	fmt.Println("Gỡ", appName, "khỏi:", o.targetDir())
	if !askYes(r, "Tiếp tục gỡ? Dữ liệu mặc định được giữ lại", true) {
		return o, false
	}
	if !o.deleteData {
		o.deleteData = askYes(r, "XÓA LUÔN dữ liệu (hồ sơ, lịch sử sớ, bản quyền, cấu hình AI)?", false)
	}
	return o, true
}

func run(o options) error {
	switch o.mode {
	case "shortcut":
		dir, results, err := repairShortcuts(o)
		if err != nil {
			return err
		}
		if reportShortcuts(o, dir, results) {
			if !o.silent {
				showMessageBox(appName+" — đã tạo shortcut",
					"Đã tạo shortcut \"QuangDev Sớ\" trên Desktop và trong Start Menu.\nBấm đúp shortcut trên Desktop để mở phần mềm.")
			}
			return nil
		}
		return fmt.Errorf("chưa tạo được shortcut Desktop — xem hướng dẫn ở trên và install.log trong %s", dir)
	case "open":
		port, version := findRunning(portStart, portCount)
		if port == 0 {
			return fmt.Errorf("không thấy bản %s nào đang chạy trên cổng %d–%d — hãy mở shortcut %q trên Desktop", appName, portStart, portStart+portCount-1, shortcutName)
		}
		ver := ""
		if version != "" {
			ver = " v" + version
		}
		url := fmt.Sprintf("http://127.0.0.1:%d/", port)
		fmt.Printf("Đang mở %s%s tại %s\n", appName, ver, url)
		if err := openBrowser(url); err != nil {
			fmt.Println("Không tự mở được trình duyệt, hãy gõ tay:", url)
		}
		return nil
	case "install", "uninstall":
		if !o.force {
			if port, version := findRunning(portStart, portCount); port != 0 {
				return runningError(o, port, version)
			}
		}
	default:
		return fmt.Errorf("chưa chọn thao tác")
	}

	if o.mode == "install" {
		dir, results, err := install(o)
		if err != nil {
			return err
		}
		fmt.Println("Đã cài", appName, setupVersion, "vào:", dir)
		if reportShortcuts(o, dir, results) && !o.noShortcut {
			fmt.Println("Mở shortcut \"QuangDev Sớ\" trên Desktop hoặc trong Start Menu.")
		}
		fmt.Println("Dữ liệu cũ (nếu có) được giữ nguyên.")
		if o.launch {
			cmd := exec.Command(filepath.Join(dir, exeName))
			cmd.Dir = dir
			if err := cmd.Start(); err != nil {
				fmt.Println("Không tự mở được phần mềm:", err)
			} else {
				fmt.Println("Đang mở", appName+"…")
			}
		}
		return nil
	}

	dir, err := uninstall(o)
	if err != nil {
		return err
	}
	fmt.Println("Đã gỡ", appName, "khỏi:", dir)
	if o.deleteData {
		fmt.Println("Đã xóa cả dữ liệu theo yêu cầu.")
	} else {
		fmt.Println("Dữ liệu được giữ lại trong", filepath.Join(dir, dataDirName),
			"(và %APPDATA%\\QuangDevSo nếu có); cài lại sẽ dùng tiếp.")
	}
	return nil
}

// normalizeArgs đổi cờ kiểu Windows (/silent, /uninstall, /dir=...) sang
// dạng gói flag của Go hiểu được (-silent...), đồng thời nhận các bí danh
// quen thuộc /quiet, /verysilent, /S.
func normalizeArgs(args []string) []string {
	known := map[string]string{
		"silent": "silent", "quiet": "silent", "verysilent": "silent", "s": "silent",
		"uninstall": "uninstall", "install": "install", "open": "open",
		"shortcut": "shortcut", "repair-shortcut": "shortcut",
		"launch": "launch", "no-shortcut": "no-shortcut", "noshortcut": "no-shortcut",
		"delete-data": "delete-data", "deletedata": "delete-data",
		"force": "force", "dir": "dir", "help": "help", "?": "help", "h": "help",
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		if len(a) > 1 && a[0] == '/' {
			name, val, hasVal := strings.Cut(a[1:], "=")
			if canon, ok := known[strings.ToLower(name)]; ok {
				if hasVal {
					out = append(out, "-"+canon+"="+val)
				} else {
					out = append(out, "-"+canon)
				}
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

func main() {
	var o options
	fs := flag.NewFlagSet("QuangDevSo-Setup", flag.ContinueOnError)
	installF := fs.Bool("install", false, "cài đặt / nâng cấp (mặc định)")
	uninstallF := fs.Bool("uninstall", false, "gỡ cài đặt")
	openF := fs.Bool("open", false, "mở bản QuangDev Sớ đang chạy")
	shortcutF := fs.Bool("shortcut", false, "tạo lại shortcut Desktop + Start Menu cho bản đã cài (không cài lại)")
	fs.BoolVar(&o.silent, "silent", false, "cài/gỡ im lặng, không hỏi (dùng kèm /uninstall để gỡ)")
	fs.StringVar(&o.dir, "dir", "", "thư mục cài (mặc định %LOCALAPPDATA%\\QuangDevSo)")
	fs.BoolVar(&o.launch, "launch", false, "mở phần mềm sau khi cài")
	fs.BoolVar(&o.noShortcut, "no-shortcut", false, "không tạo shortcut Desktop/Start Menu")
	fs.BoolVar(&o.deleteData, "delete-data", false, "khi gỡ: xóa luôn dữ liệu (mặc định giữ lại)")
	fs.BoolVar(&o.force, "force", false, "bỏ qua kiểm tra bản đang chạy (không khuyến khích)")
	fs.Usage = func() {
		fmt.Println("QuangDev Sớ", setupVersion, "— bộ cài đặt (không cần Admin)")
		fmt.Println("Cách dùng:")
		fmt.Println("  QuangDevSo-Setup.exe                  menu tiếng Việt")
		fmt.Println("  QuangDevSo-Setup.exe /silent /launch  cài im lặng rồi mở phần mềm")
		fmt.Println("  QuangDevSo-Setup.exe /uninstall /silent            gỡ im lặng, giữ dữ liệu")
		fmt.Println("  QuangDevSo-Setup.exe /uninstall /silent /delete-data  gỡ và xóa dữ liệu")
		fmt.Println("  QuangDevSo-Setup.exe /shortcut        tạo lại shortcut Desktop + Start Menu")
		fs.PrintDefaults()
	}
	if err := fs.Parse(normalizeArgs(os.Args[1:])); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(2)
	}

	switch {
	case *uninstallF:
		o.mode = "uninstall"
	case *openF:
		o.mode = "open"
	case *shortcutF:
		o.mode = "shortcut"
	case *installF:
		o.mode = "install"
	}
	// Bản chép thành file gỡ cài đặt mặc định gỡ chính nó.
	if o.mode == "" {
		if self, err := os.Executable(); err == nil &&
			strings.EqualFold(filepath.Base(self), uninstName) {
			o.mode = "uninstall"
		}
	}
	if o.mode == "" {
		if o.silent {
			o.mode = "install" // /silent một mình = cài im lặng
		} else {
			o = interactive(o)
			if o.mode == "" {
				fmt.Println("Đã hủy.")
				return
			}
		}
	} else if o.mode == "uninstall" && !o.silent {
		var ok bool
		o, ok = confirmUninstall(o)
		if !ok {
			fmt.Println("Đã hủy.")
			return
		}
	}

	if err := run(o); err != nil {
		if err == errRunning {
			if !o.silent {
				fmt.Print("Nhấn Enter để đóng...")
				_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
			}
			os.Exit(exitRunning)
		}
		fmt.Fprintln(os.Stderr, "Lỗi:", err)
		if !o.silent {
			fmt.Print("Nhấn Enter để đóng...")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
	if !o.silent {
		fmt.Print("Nhấn Enter để đóng...")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
}
