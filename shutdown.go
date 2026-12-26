package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"time"
)

// sessionToken là mã phiên ngẫu nhiên sinh mỗi lần khởi động, nhúng vào
// trang giao diện. Endpoint tắt phần mềm chỉ chấp nhận yêu cầu kèm mã
// này để trang web khác trên cùng máy không gọi tắt được.
var sessionToken = newSessionToken()

func newSessionToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// Không đọc được nguồn ngẫu nhiên thì dùng thời gian khởi động;
		// vẫn khó đoán hơn mã cố định và endpoint còn kiểm tra localhost.
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b)
}

// requestShutdown được main() gán: tắt máy chủ êm (graceful shutdown)
// để tiến trình thoát hẳn và cổng được giải phóng ngay.
var requestShutdown func()

// isLoopbackRequest kiểm tra yêu cầu đến từ chính máy này.
func isLoopbackRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// shutdownHandler xử lý nút "Thoát phần mềm": chỉ POST từ localhost
// kèm đúng mã phiên mới tắt. Trả lời xong mới tắt để trang kịp hiện
// thông báo "Đã thoát QuangDev Sớ".
func shutdownHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Chỉ chấp nhận POST.", http.StatusMethodNotAllowed)
		return
	}
	if !isLoopbackRequest(r) {
		http.Error(w, "Chỉ tắt được phần mềm từ chính máy này.", http.StatusForbidden)
		return
	}
	got := r.Header.Get("X-QDS-Session")
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sessionToken)) != 1 {
		http.Error(w, "Mã phiên không đúng, không tắt phần mềm.", http.StatusForbidden)
		return
	}
	startupLog("Người dùng bấm Thoát phần mềm, đang tắt hẳn.")
	writeJSON(w, map[string]any{"ok": true, "message": "Đã thoát QuangDev Sớ."})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if requestShutdown != nil {
		go func() {
			// Chờ phản hồi tới trình duyệt rồi mới tắt máy chủ.
			time.Sleep(150 * time.Millisecond)
			requestShutdown()
		}()
	}
}
