package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	appID      = "quangdev-so"
	appName    = "QuangDev Sớ"
	appVersion = "0.5.0"
)

// healthHandler cho phép bản mới nhận diện bản QuangDev Sớ đang chạy
// trên một cổng (kể cả khi người dùng bấm exe hai lần).
func healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"ok": true, "app": appID, "name": appName, "version": appVersion,
	})
}

// startupLog ghi nhật ký khởi động vào thư mục dữ liệu để chẩn đoán
// khi bấm exe mà không thấy giao diện (exe GUI không có console).
func startupLog(format string, args ...any) {
	line := time.Now().Format("2006-01-02 15:04:05") + " " + fmt.Sprintf(format, args...) + "\n"
	fmt.Print(line)
	if dataDir == "" {
		return
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dataDir, "quangdev-so.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// probeQuangDevSo kiểm tra cổng có phải QuangDev Sớ đang chạy không.
// Bản mới có /api/health; bản cũ (≤0.4.1) chưa có nên nhận diện qua
// /api/license/status và tiêu đề trang chính. Trả về phiên bản nếu biết
// ("" nếu là bản cũ không khai phiên bản).
func probeQuangDevSo(port int) (version string, ours bool) {
	client := &http.Client{Timeout: 800 * time.Millisecond}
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
	// Bản cũ: trang chính có tiêu đề QuangDev Sớ và API bản quyền
	// trả machine_id + library_version.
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

// chooseListener mở cổng trống đầu tiên trong [start, start+count).
// Nếu gặp cổng đang chạy QuangDev Sớ thì trả existingPort > 0 để
// chương trình mở trình duyệt tới bản đó thay vì chạy thêm bản nữa.
// Cổng bị chương trình khác chiếm thì bỏ qua, thử cổng kế tiếp.
func chooseListener(start, count int) (ln net.Listener, port, existingPort int, existingVersion string, err error) {
	var lastErr error
	for p := start; p < start+count; p++ {
		l, listenErr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if listenErr == nil {
			return l, p, 0, "", nil
		}
		lastErr = listenErr
		if v, ours := probeQuangDevSo(p); ours {
			return nil, 0, p, v, nil
		}
		startupLog("Cổng %d đã bị chương trình khác chiếm (%v), thử cổng kế tiếp.", p, listenErr)
	}
	return nil, 0, 0, "", fmt.Errorf("không mở được cổng nào trong dãy %d–%d: %w", start, start+count-1, lastErr)
}

// openBrowser mở trình duyệt mặc định, trên Windows thử rundll32 rồi
// cmd /c start. Trả lỗi để nơi gọi ghi log + hiện thông báo mở tay.
func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run(); err == nil {
			return nil
		} else {
			startupLog("rundll32 không mở được trình duyệt (%v), thử cmd /c start.", err)
		}
		return exec.Command("cmd", "/c", "start", "", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// openBrowserOrWarn mở trình duyệt; không mở được thì hiện hộp thông
// báo tiếng Việt chỉ cách mở tay, không im lặng.
func openBrowserOrWarn(url string) {
	if os.Getenv("NO_BROWSER") != "" {
		startupLog("NO_BROWSER được đặt, không tự mở trình duyệt. Địa chỉ: %s", url)
		return
	}
	if err := openBrowser(url); err != nil {
		startupLog("Không tự mở được trình duyệt tới %s: %v", url, err)
		showMessageBox(appName,
			"QuangDev Sớ đang chạy nhưng không tự mở được trình duyệt.\n\n"+
				"Hãy mở trình duyệt và gõ địa chỉ:\n"+url)
		return
	}
	startupLog("Đã mở trình duyệt tới %s", url)
}
