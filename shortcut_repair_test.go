package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShortcutRepairHandlerGuards(t *testing.T) {
	// GET bị từ chối.
	rec := httptest.NewRecorder()
	shortcutRepairHandler(rec, httptest.NewRequest(http.MethodGet, "/api/shortcut/repair", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET phải bị 405, được %d", rec.Code)
	}
	// POST thiếu mã phiên bị từ chối (trang web khác không gọi hộ được).
	req := httptest.NewRequest(http.MethodPost, "/api/shortcut/repair", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	shortcutRepairHandler(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("thiếu mã phiên phải bị 403, được %d", rec.Code)
	}
	// POST đúng mã phiên từ localhost: trên máy test (không phải
	// Windows) phải trả thông báo rõ ràng, không lỗi 500.
	req = httptest.NewRequest(http.MethodPost, "/api/shortcut/repair", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-QDS-Session", sessionToken)
	rec = httptest.NewRecorder()
	shortcutRepairHandler(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "message") {
		t.Fatalf("đúng mã phiên phải trả JSON message, được %d %s", rec.Code, rec.Body.String())
	}
}
