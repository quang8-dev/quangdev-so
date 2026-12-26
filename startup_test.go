package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func serveOn(t *testing.T, port int, mux *http.ServeMux) {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(ln, mux)
	t.Cleanup(func() { ln.Close() })
}

func TestHealthHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	healthHandler(rec, httptest.NewRequest("GET", "/api/health", nil))
	var h map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if h["ok"] != true || h["app"] != appID || h["version"] != appVersion {
		t.Fatalf("health không đúng: %v", h)
	}
}

func TestChooseListenerFreePort(t *testing.T) {
	start := freePort(t)
	ln, port, existing, _, err := chooseListener(start, 10)
	if err != nil || existing != 0 || port != start {
		t.Fatalf("port=%d existing=%d err=%v", port, existing, err)
	}
	ln.Close()
}

func TestChooseListenerDetectsRunningNewVersion(t *testing.T) {
	start := freePort(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", healthHandler)
	serveOn(t, start, mux)
	ln, _, existing, ver, err := chooseListener(start, 10)
	if err != nil || ln != nil || existing != start || ver != appVersion {
		t.Fatalf("existing=%d ver=%q err=%v", existing, ver, err)
	}
}

func TestChooseListenerDetectsOldVersionWithoutHealth(t *testing.T) {
	start := freePort(t)
	mux := http.NewServeMux()
	// Bản cũ ≤0.4.1: không có /api/health, chỉ có license/status.
	mux.HandleFunc("/api/license/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"machine_id": "QDS-AAAA", "library_version": "1.0.0"})
	})
	serveOn(t, start, mux)
	ln, _, existing, ver, err := chooseListener(start, 10)
	if err != nil || ln != nil || existing != start || ver != "" {
		t.Fatalf("existing=%d ver=%q err=%v", existing, ver, err)
	}
}

func TestChooseListenerSkipsOtherProgram(t *testing.T) {
	start := freePort(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "some other program")
	})
	serveOn(t, start, mux)
	ln, port, existing, _, err := chooseListener(start, 10)
	if err != nil || existing != 0 || port != start+1 {
		t.Fatalf("port=%d existing=%d err=%v", port, existing, err)
	}
	ln.Close()
}
