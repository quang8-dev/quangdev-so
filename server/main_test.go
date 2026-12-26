package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerServesSignedFilesOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cap-nhat-mau.json"), []byte(`{"update":{},"signature":"x"}`), 0644); err != nil {
		t.Fatal(err)
	}
	// File bí mật đặt cạnh cũng không được phát ra.
	if err := os.WriteFile(filepath.Join(dir, "bi-mat.txt"), []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newHandler(dir))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/quangdev-so/cap-nhat-mau.json")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("phát gói cập nhật thất bại: %v %v", resp, err)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type sai: %s", ct)
	}
	resp.Body.Close()

	// Chưa đặt file thu hồi -> 404 rõ ràng.
	resp, _ = http.Get(srv.URL + "/quangdev-so/thu-hoi.json")
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("thiếu file thu hồi phải 404, nhận %d", resp.StatusCode)
	}
	// Không phát file khác, không traversal.
	for _, path := range []string{"/bi-mat.txt", "/quangdev-so/../bi-mat.txt", "/public/"} {
		resp, _ = http.Get(srv.URL + path)
		resp.Body.Close()
		if resp.StatusCode == 200 {
			t.Fatalf("đường dẫn %s không được phát file", path)
		}
	}
	// Chỉ GET/HEAD.
	resp, _ = http.Post(srv.URL+"/quangdev-so/cap-nhat-mau.json", "application/json", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST phải bị chặn 405, nhận %d", resp.StatusCode)
	}
	resp, _ = http.Get(srv.URL + "/healthz")
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("healthz phải 200, nhận %d", resp.StatusCode)
	}
}
