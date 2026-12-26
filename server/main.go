// Máy chủ mẫu tối giản cho QuangDev Sớ (v0.6.0, nhóm B) — THÀNH PHẦN ĐỂ
// TRIỂN KHAI SAU, khi Phùng có máy chủ/tên miền. Hiện chưa có máy chủ:
// cập nhật mẫu + thu hồi key dùng file/USB là chính (xem README.md).
//
// Máy chủ này chỉ phát hai file JSON ĐÃ KÝ SỐ do phần mềm QuangDev Sớ xuất
// ra ở máy quản trị:
//
//	GET /quangdev-so/cap-nhat-mau.json  gói cập nhật mẫu ký số
//	GET /quangdev-so/thu-hoi.json       danh sách thu hồi key ký số
//	GET /healthz                        kiểm tra máy chủ sống
//
// Không chứa khóa riêng, không nhận dữ liệu từ máy khách, không có tài
// khoản/đăng nhập. Phần mềm khách tự xác minh chữ ký Ed25519 bằng khóa
// công khai ghim trong exe nên máy chủ bị sửa file cũng không nạp được gói
// giả. HTTPS vẫn bắt buộc khi chạy thật (chống nghe lén/sửa đường truyền,
// và để URL trông đáng tin) — cấp chứng chỉ bằng certbot rồi truyền
// TLS_CERT/TLS_KEY, hoặc đặt sau Caddy/nginx (xem README.md).
//
// Cấu hình bằng biến môi trường:
//
//	ADDR      địa chỉ nghe, mặc định ":8443" khi có TLS, ":8080" khi không
//	DATA_DIR  thư mục chứa hai file JSON, mặc định "./public"
//	TLS_CERT  đường dẫn chứng chỉ PEM (fullchain.pem của Let's Encrypt)
//	TLS_KEY   đường dẫn khóa riêng PEM của chứng chỉ (KHÔNG phải khóa ký
//	          QuangDev Sớ — khóa ký không bao giờ đưa lên máy chủ)
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Hai file cố định được phát — không phục vụ thư mục tùy ý, không liệt kê
// thư mục, không đường dẫn do người dùng nhập (hết cửa path traversal).
var servedFiles = map[string]string{
	"/quangdev-so/cap-nhat-mau.json": "cap-nhat-mau.json",
	"/quangdev-so/thu-hoi.json":      "thu-hoi.json",
}

func newHandler(dataDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	for route, name := range servedFiles {
		route, name := route, name
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "chỉ GET/HEAD", http.StatusMethodNotAllowed)
				return
			}
			f, err := os.Open(filepath.Join(dataDir, name))
			if err != nil {
				http.Error(w, "chưa có file này trên máy chủ", http.StatusNotFound)
				return
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil || info.IsDir() {
				http.Error(w, "file trên máy chủ không đọc được", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			// Máy khách kiểm tra định kỳ: cho phép cache ngắn nhưng luôn
			// hỏi lại máy chủ (ETag/Last-Modified do ServeContent xử lý)
			// để gói mới/thu hồi mới tới khách nhanh.
			w.Header().Set("Cache-Control", "public, max-age=300, must-revalidate")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.ServeContent(w, r, name, info.ModTime(), f)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("QuangDev So — may chu cap nhat mau + thu hoi key (file da ky so).\n" +
			"GET /quangdev-so/cap-nhat-mau.json\nGET /quangdev-so/thu-hoi.json\nGET /healthz\n"))
	})
	return logRequests(mux)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s %s", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start).Round(time.Millisecond))
	})
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "public"
	}
	cert, key := os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")
	addr := os.Getenv("ADDR")
	srv := &http.Server{
		Handler:           newHandler(dataDir),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if cert != "" && key != "" {
		if addr == "" {
			addr = ":8443"
		}
		srv.Addr = addr
		log.Printf("QuangDev Sớ update server (HTTPS) nghe %s, thư mục file: %s", addr, dataDir)
		log.Fatal(srv.ListenAndServeTLS(cert, key))
	}
	if addr == "" {
		addr = ":8080"
	}
	srv.Addr = addr
	log.Printf("CẢNH BÁO: chạy HTTP thường tại %s — chỉ dùng thử nội bộ hoặc sau reverse proxy HTTPS (Caddy/nginx). Chạy thật ra internet phải có HTTPS.", addr)
	log.Printf("QuangDev Sớ update server (HTTP) nghe %s, thư mục file: %s", addr, dataDir)
	log.Fatal(srv.ListenAndServe())
}
