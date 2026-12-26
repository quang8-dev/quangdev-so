package main

import (
	"crypto/subtle"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"quangdev-so/internal/shortcut"
)

// shortcutRepairHandler xử lý nút "Tạo shortcut Desktop" ở đầu giao
// diện: tạo lại shortcut Desktop + Start Menu trỏ tới chính file exe
// đang chạy, không cần cài lại. Chỉ POST từ localhost kèm mã phiên
// (như nút Thoát phần mềm) để trang web khác không gọi hộ được.
func shortcutRepairHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Chỉ chấp nhận POST.", http.StatusMethodNotAllowed)
		return
	}
	if !isLoopbackRequest(r) {
		http.Error(w, "Chỉ tạo shortcut từ chính máy này.", http.StatusForbidden)
		return
	}
	got := r.Header.Get("X-QDS-Session")
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sessionToken)) != 1 {
		http.Error(w, "Mã phiên không đúng.", http.StatusForbidden)
		return
	}
	if runtime.GOOS != "windows" {
		writeJSON(w, map[string]any{"ok": false,
			"message": "Shortcut Desktop chỉ tạo được trên Windows."})
		return
	}
	exe, err := os.Executable()
	if err != nil {
		writeJSON(w, map[string]any{"ok": false,
			"message": "Không xác định được file phần mềm đang chạy: " + err.Error()})
		return
	}
	dir := filepath.Dir(exe)
	iconPath := filepath.Join(dir, "QuangDevSo.ico")
	if _, err := os.Stat(iconPath); err != nil {
		iconPath = "" // shortcut dùng icon chùa cổ nhúng trong exe
	}
	spec := shortcut.Spec{
		Name: "QuangDev Sớ", Target: exe, WorkDir: dir, IconPath: iconPath,
		Description: appName + " — phần mềm viết sớ song ngữ Hán–Việt",
	}
	desktop := shortcut.Create("Desktop", spec)
	programs := shortcut.Create("Programs", spec)
	// Shortcut mở hướng dẫn PDF kèm theo bộ cài một file (nếu có).
	guidePDF := filepath.Join(dir, "Huong-dan", "Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.pdf")
	if _, err := os.Stat(guidePDF); err == nil {
		guideSpec := shortcut.Spec{
			Name: "Hướng dẫn QuangDev Sớ", Target: guidePDF,
			WorkDir: filepath.Join(dir, "Huong-dan"), IconPath: iconPath,
			Description: "Hướng dẫn cài đặt và sử dụng QuangDev Sớ",
		}
		gd := shortcut.Create("Desktop", guideSpec)
		gp := shortcut.Create("Programs", guideSpec)
		startupLog("Tạo lại shortcut hướng dẫn từ giao diện: %s | %s", gd.Summary(), gp.Summary())
	}
	startupLog("Tạo lại shortcut từ giao diện: %s | %s", desktop.Summary(), programs.Summary())
	if desktop.OK() {
		writeJSON(w, map[string]any{"ok": true,
			"message": "Đã tạo shortcut \"QuangDev Sớ\" trên Desktop tại " + desktop.Path +
				". Bấm đúp shortcut đó để mở phần mềm lần sau."})
		return
	}
	writeJSON(w, map[string]any{"ok": false,
		"message": "Chưa tạo được shortcut Desktop. Cách tạo tay: mở thư mục " + dir +
			", bấm chuột phải QuangDevSo.exe → Send to → Desktop (create shortcut). " +
			"Hoặc chạy QuangDevSo-Setup.exe /shortcut. Chi tiết: " + desktop.Summary()})
}
