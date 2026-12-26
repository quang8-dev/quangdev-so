package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func shutdownReq(method, remoteAddr, token string) *http.Request {
	r := httptest.NewRequest(method, "/api/shutdown", nil)
	r.RemoteAddr = remoteAddr
	if token != "" {
		r.Header.Set("X-QDS-Session", token)
	}
	return r
}

func TestShutdownRejectsMissingOrWrongToken(t *testing.T) {
	called := false
	old := requestShutdown
	requestShutdown = func() { called = true }
	defer func() { requestShutdown = old }()

	for _, tc := range []struct{ name, method, addr, token string }{
		{"thiếu mã phiên", "POST", "127.0.0.1:50000", ""},
		{"sai mã phiên", "POST", "127.0.0.1:50000", "ma-sai"},
		{"không phải localhost", "POST", "192.168.1.50:50000", sessionToken},
		{"GET thay vì POST", "GET", "127.0.0.1:50000", sessionToken},
	} {
		rec := httptest.NewRecorder()
		shutdownHandler(rec, shutdownReq(tc.method, tc.addr, tc.token))
		if rec.Code == http.StatusOK {
			t.Fatalf("%s: phải bị từ chối, lại nhận 200", tc.name)
		}
	}
	time.Sleep(250 * time.Millisecond)
	if called {
		t.Fatal("yêu cầu bị từ chối mà vẫn tắt phần mềm")
	}
}

func TestShutdownAcceptsLocalhostWithToken(t *testing.T) {
	done := make(chan struct{}, 1)
	old := requestShutdown
	requestShutdown = func() { done <- struct{}{} }
	defer func() { requestShutdown = old }()

	rec := httptest.NewRecorder()
	shutdownHandler(rec, shutdownReq("POST", "127.0.0.1:50000", sessionToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("đúng mã phiên từ localhost phải được chấp nhận, nhận %d: %s", rec.Code, rec.Body.String())
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("đúng mã phiên mà không gọi tắt phần mềm")
	}
}

func TestSessionTokenIsRandom(t *testing.T) {
	a, b := newSessionToken(), newSessionToken()
	if a == "" || a == b {
		t.Fatalf("mã phiên phải ngẫu nhiên và khác nhau mỗi lần sinh: %q %q", a, b)
	}
}
