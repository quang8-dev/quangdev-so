package main

// Test tích hợp Gemini (v0.4.4): dựng yêu cầu đúng endpoint/header,
// phân tích phản hồi + lỗi Google, key không lộ, cấu hình cũ tương thích.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withGeminiServer(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	old := geminiBaseURL
	geminiBaseURL = srv.URL + "/v1beta"
	t.Cleanup(func() { geminiBaseURL = old; srv.Close() })
}

func TestGeminiCallRequestAndResponse(t *testing.T) {
	var gotPath, gotKey, gotBody string
	withGeminiServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"Cẩn sớ là "},{"text":"kính cẩn dâng sớ."}]},"finishReason":"STOP"}]}`))
	})
	cfg := AISettings{Provider: "gemini", GeminiAPIKey: "AIza-test-key"}
	ans, err := callAI(cfg, "explain", "Cẩn sớ nghĩa là gì?", "")
	if err != nil || ans != "Cẩn sớ là kính cẩn dâng sớ." {
		t.Fatalf("callAI Gemini sai: %q %v", ans, err)
	}
	if gotPath != "/v1beta/models/gemini-2.5-flash:generateContent" {
		t.Fatalf("endpoint Gemini sai: %s", gotPath)
	}
	if gotKey != "AIza-test-key" {
		t.Fatalf("header x-goog-api-key sai: %q", gotKey)
	}
	if strings.Contains(gotPath, "AIza-test-key") {
		t.Fatal("API key nằm trong URL")
	}
	for _, want := range []string{"systemInstruction", "Cẩn sớ nghĩa là gì", "gợi ý"} {
		if !strings.Contains(gotBody, want) {
			t.Fatalf("body Gemini thiếu %q: %s", want, gotBody)
		}
	}
	// Model người dùng chọn được dùng, tiền tố models/ bị bỏ.
	cfg.GeminiModel = "models/gemini-2.5-pro"
	if _, err := callAI(cfg, "explain", "x", ""); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1beta/models/gemini-2.5-pro:generateContent" {
		t.Fatalf("model Gemini người dùng chọn không được dùng: %s", gotPath)
	}
}

func TestGeminiErrorsVietnameseNoKeyLeak(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{400, `{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`, "API key không đúng"},
		{403, `{"error":{"code":403,"message":"Permission denied","status":"PERMISSION_DENIED"}}`, "không chấp nhận API key"},
		{404, `{"error":{"code":404,"message":"models/xyz is not found","status":"NOT_FOUND"}}`, "Không tìm thấy model Gemini"},
		{429, `{"error":{"code":429,"message":"Quota exceeded","status":"RESOURCE_EXHAUSTED"}}`, "hết hạn mức"},
		{500, `{"error":{"code":500,"message":"Internal error","status":"INTERNAL"}}`, "Máy chủ Gemini đang lỗi"},
	}
	for _, c := range cases {
		withGeminiServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		cfg := AISettings{Provider: "gemini", GeminiModel: "xyz", GeminiAPIKey: "AIza-secret-999"}
		_, err := callAI(cfg, "explain", "x", "")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("lỗi %d: muốn chứa %q, được %v", c.status, c.want, err)
		}
		if strings.Contains(err.Error(), "AIza-secret-999") {
			t.Fatalf("lỗi %d làm lộ API key: %v", c.status, err)
		}
	}
	// Chưa cấu hình Gemini phải hướng dẫn lấy key.
	if _, err := callAI(AISettings{}, "explain", "x", ""); err == nil ||
		!strings.Contains(err.Error(), "aistudio.google.com/apikey") {
		t.Fatalf("chưa cấu hình Gemini phải chỉ cách lấy key, được: %v", err)
	}
}

func TestGeminiListModelsAndTestConnection(t *testing.T) {
	withGeminiServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "AIza-test" {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"models":[
			{"name":"models/gemini-2.5-flash","supportedGenerationMethods":["generateContent","countTokens"]},
			{"name":"models/embedding-001","supportedGenerationMethods":["embedContent"]},
			{"name":"models/gemini-2.5-pro","supportedGenerationMethods":["generateContent"]}
		]}`))
	})
	models, err := testAIConnection(AISettings{Provider: "gemini", GeminiAPIKey: "AIza-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0] != "gemini-2.5-flash" || models[1] != "gemini-2.5-pro" {
		t.Fatalf("danh sách model Gemini sai: %v", models)
	}
	if _, err := testAIConnection(AISettings{Provider: "gemini", GeminiAPIKey: "sai"}); err == nil ||
		strings.Contains(err.Error(), "sai") && strings.Contains(err.Error(), "AIza") {
		t.Fatalf("key sai phải báo lỗi không lộ key: %v", err)
	}
}

func TestAIConfigOldCompatAndKeyNotLeaked(t *testing.T) {
	// Cấu hình cũ v0.4.3: chỉ base_url/model/api_key → vẫn là OpenAI.
	old := AISettings{BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini", APIKey: "sk-old"}
	if old.provider() != aiProviderOpenAI || !old.configured() {
		t.Fatalf("cấu hình cũ không giữ OpenAI: %+v", old)
	}
	// Chưa cấu hình gì → mặc định Gemini, model Flash mặc định.
	empty := AISettings{}
	if empty.provider() != aiProviderGemini || empty.geminiModel() != defaultGeminiModel || empty.configured() {
		t.Fatalf("mặc định Gemini sai: %+v", empty)
	}
	// Nạp store cũ có cấu hình OpenAI, lưu lại không mất.
	dir := t.TempDir()
	oldDir := dataDir
	dataDir = dir
	defer func() { dataDir = oldDir }()
	raw := `{"profiles":[],"history":[],"ai":{"base_url":"https://api.openai.com/v1","model":"gpt-4o-mini","api_key":"sk-old-secret"}}`
	if err := os.WriteFile(filepath.Join(dir, "quangdev-so-data.json"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	store := loadStore()
	if store.AI.provider() != aiProviderOpenAI || store.AI.APIKey != "sk-old-secret" {
		t.Fatalf("nạp cấu hình AI cũ sai: %+v", store.AI)
	}
	// Thêm key Gemini, kiểm tra status + sao lưu không lộ cả hai key.
	store.AI.Provider = "gemini"
	store.AI.GeminiAPIKey = "AIza-secret-777"
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerPhase4(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/ai/status", nil))
	body := rec.Body.String()
	if strings.Contains(body, "AIza-secret-777") || strings.Contains(body, "sk-old-secret") {
		t.Fatalf("API key lọt qua /api/ai/status: %s", body)
	}
	for _, want := range []string{`"provider":"gemini"`, `"configured":true`, `"has_gemini_key":true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("status thiếu %s: %s", want, body)
		}
	}
	backup, _ := json.Marshal(map[string]any{
		"profiles": store.Profiles, "history": store.History,
		"user_templates": store.UserTemplates, "personal_dict": store.PersonalDict,
	})
	if strings.Contains(string(backup), "AIza-secret-777") {
		t.Fatal("Gemini API key lọt vào dữ liệu sao lưu")
	}
	// Lưu cấu hình với key để trống = giữ key cũ của từng nhà cung cấp.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/ai/settings",
		strings.NewReader(`{"provider":"gemini","gemini_model":"gemini-2.5-pro","gemini_api_key":""}`))
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("lưu cấu hình Gemini lỗi: %d %s", rec.Code, rec.Body.String())
	}
	after := loadStore()
	if after.AI.GeminiAPIKey != "AIza-secret-777" || after.AI.GeminiModel != "gemini-2.5-pro" ||
		after.AI.APIKey != "sk-old-secret" {
		t.Fatalf("giữ key cũ khi sửa cấu hình sai: %+v", after.AI)
	}
}

func TestGeminiTestEndpointMock(t *testing.T) {
	withGeminiServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-2.5-flash","supportedGenerationMethods":["generateContent"]}]}`))
	})
	dir := t.TempDir()
	oldDir := dataDir
	dataDir = dir
	defer func() { dataDir = oldDir }()
	mux := http.NewServeMux()
	registerPhase4(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/ai/test",
		strings.NewReader(`{"provider":"gemini","gemini_api_key":"AIza-mock"}`))
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "gemini-2.5-flash") ||
		strings.Contains(rec.Body.String(), "AIza-mock") {
		t.Fatalf("/api/ai/test Gemini sai: %d %s", rec.Code, rec.Body.String())
	}
}
