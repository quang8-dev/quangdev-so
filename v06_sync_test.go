package main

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

func TestV06SyncEncryptDecryptWrongPassword(t *testing.T) {
	payload := V06SyncPayload{
		Version: 1, ExportedAt: "2026-12-26T21:00:00+07:00",
		Profiles:     []map[string]any{{"ho_ten": "Nguyễn Văn A"}},
		PersonalDict: map[string]string{"a": "阿"},
	}
	data, err := v06SyncEncryptIter(payload, "mat-khau-dong-bo", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "Nguyễn Văn A") {
		t.Fatal("gói mã hoá lộ nội dung rõ")
	}
	got, err := v06SyncDecrypt(data, "mat-khau-dong-bo")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Profiles) != 1 || got.Profiles[0]["ho_ten"] != "Nguyễn Văn A" {
		t.Fatalf("giải mã sai: %+v", got)
	}
	if _, err := v06SyncDecrypt(data, "sai-mat-khau"); err == nil ||
		!strings.Contains(err.Error(), "không đúng") {
		t.Fatalf("sai mật khẩu phải lỗi rõ ràng, nhận: %v", err)
	}
	// Gói bị sửa 1 ký tự ciphertext cũng phải bị từ chối (GCM).
	tampered := strings.Replace(string(data), `"ciphertext": "`, `"ciphertext": "A`, 1)
	if _, err := v06SyncDecrypt([]byte(tampered), "mat-khau-dong-bo"); err == nil {
		t.Fatal("gói bị sửa phải bị từ chối")
	}
	if _, err := v06SyncEncryptIter(payload, "ngan", 1000); err == nil {
		t.Fatal("mật khẩu quá ngắn phải lỗi")
	}
	if _, err := v06SyncDecrypt([]byte(`{"format":"khac"}`), "mat-khau-dong-bo"); err == nil {
		t.Fatal("file không phải gói đồng bộ phải lỗi")
	}
}

func TestV06SyncCollectExcludesSecrets(t *testing.T) {
	v06TestDataDir(t)
	store := Store{
		Profiles:      []map[string]any{{"ho_ten": "A"}},
		History:       []map[string]any{},
		UserTemplates: []Template{{ID: "mau-rieng", Ten: "Mẫu riêng"}},
		PersonalDict:  map[string]string{},
		LicenseKey:    "QDS1-KEY-BAN-QUYEN-BI-MAT",
		Customers:     []Customer{{ID: "KH-1", Name: "Khách bí mật"}},
		IssuedKeys:    []IssuedKey{{LicenseID: "LIC-1", Customer: "Khách bí mật", Key: "QDS1-KEY-DA-CAP"}},
		AI:            AISettings{GeminiAPIKey: "GEMINI-API-KEY-BI-MAT", APIKey: "OPENAI-API-KEY-BI-MAT"},
	}
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "v06-review.json"),
		[]byte(`{"mau-1":"da-duyet"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := v06SyncCollect()
	raw, _ := json.Marshal(payload)
	for _, secret := range []string{"QDS1-KEY-BAN-QUYEN-BI-MAT", "QDS1-KEY-DA-CAP",
		"GEMINI-API-KEY-BI-MAT", "OPENAI-API-KEY-BI-MAT", "Khách bí mật"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("gói đồng bộ chứa dữ liệu cấm: %s", secret)
		}
	}
	if len(payload.Profiles) != 1 || len(payload.UserTemplates) != 1 ||
		!strings.Contains(string(payload.Review), "da-duyet") {
		t.Fatalf("gói thiếu dữ liệu được phép: %s", raw)
	}
}

func TestV06SyncMergeTemplatesAndProfiles(t *testing.T) {
	v06TestDataDir(t)
	store := Store{
		Profiles: []map[string]any{{"ho_ten": "A", "dia_chi": "Cũ"}},
		History:  []map[string]any{{"time": "t1", "template_id": "m1", "values": map[string]any{"ho_ten": "A"}}},
		UserTemplates: []Template{
			{ID: "mau-1", Ten: "Bản máy này", NgayCapNhat: "2026-12-20"},
			{ID: "mau-2", Ten: "Bản mới trên máy này", NgayCapNhat: "2026-12-25"},
		},
		PersonalDict: map[string]string{},
		LicenseKey:   "GIU-NGUYEN-KEY-MAY-NAY",
	}
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	payload := V06SyncPayload{
		Profiles: []map[string]any{
			{"ho_ten": "A", "dia_chi": "Cũ", "nam_sinh": "1980"}, // trùng khoá? dia_chi giống, thêm nam_sinh -> khoá khác
			{"ho_ten": "B"},
		},
		History: []map[string]any{
			{"time": "t1", "template_id": "m1", "values": map[string]any{"ho_ten": "A"}}, // trùng
			{"time": "t2", "template_id": "m1", "values": map[string]any{"ho_ten": "B"}},
		},
		UserTemplates: []Template{
			{ID: "mau-1", Ten: "Bản mới hơn trong gói", NgayCapNhat: "2026-12-26"}, // cập nhật
			{ID: "mau-2", Ten: "Bản cũ trong gói", NgayCapNhat: "2026-12-01"},      // bỏ qua, giữ máy này
			{ID: "mau-3", Ten: "Mẫu mới"},                                          // thêm
		},
		PersonalDict: map[string]string{"x": "某"},
		Review:       json.RawMessage(`{"mau-1":"da-duyet"}`),
	}
	rep, err := v06SyncMerge(payload)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TemplatesAdded != 1 || rep.TemplatesUpdated != 1 || rep.TemplatesSkipped != 1 ||
		len(rep.SkippedTemplateIDs) != 1 || rep.SkippedTemplateIDs[0] != "mau-2" {
		t.Fatalf("báo cáo gộp mẫu sai: %+v", rep)
	}
	if rep.ProfilesAdded != 1 || rep.ProfilesUpdated != 1 {
		t.Fatalf("báo cáo gộp hồ sơ sai: %+v", rep)
	}
	if rep.HistoryAdded != 1 || rep.DictAdded != 1 || rep.Review != "added" {
		t.Fatalf("báo cáo gộp sai: %+v", rep)
	}
	after := loadStore()
	if after.LicenseKey != "GIU-NGUYEN-KEY-MAY-NAY" {
		t.Fatal("gộp đồng bộ không được đụng key bản quyền của máy này")
	}
	byID := map[string]Template{}
	for _, tpl := range after.UserTemplates {
		byID[tpl.ID] = tpl
	}
	if byID["mau-1"].Ten != "Bản mới hơn trong gói" ||
		byID["mau-2"].Ten != "Bản mới trên máy này" || byID["mau-3"].Ten != "Mẫu mới" {
		t.Fatalf("kết quả gộp mẫu sai: %+v", byID)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "v06-review.json")); err != nil {
		t.Fatal("chưa ghi v06-review.json sau gộp")
	}
	// Gộp lần hai cùng gói: không thêm trùng lịch sử/mẫu.
	rep2, err := v06SyncMerge(payload)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.HistoryAdded != 0 || rep2.TemplatesAdded != 0 || rep2.TemplatesUpdated != 0 {
		t.Fatalf("gộp lặp phải idempotent: %+v", rep2)
	}
}

func TestV06MergeReviewPerTemplate(t *testing.T) {
	v06TestDataDir(t)
	local := `{"loai":"quangdev-so-trang-thai-duyet","phien_ban":1,"reviews":{` +
		`"mau-1":{"template_id":"mau-1","trang_thai":"da-duyet","cap_nhat_luc":200},` +
		`"mau-2":{"template_id":"mau-2","trang_thai":"nhap","cap_nhat_luc":100}}}`
	if err := os.WriteFile(filepath.Join(dataDir, "v06-review.json"), []byte(local), 0o600); err != nil {
		t.Fatal(err)
	}
	incoming := json.RawMessage(`{"loai":"quangdev-so-trang-thai-duyet","phien_ban":1,"reviews":{` +
		`"mau-1":{"template_id":"mau-1","trang_thai":"nhap","cap_nhat_luc":150},` +
		`"mau-3":{"template_id":"mau-3","trang_thai":"chinh-thuc","cap_nhat_luc":300}}}`)
	if got := v06MergeReview(incoming); got != "merged" {
		t.Fatalf("kết quả gộp duyệt: %s", got)
	}
	b, _ := os.ReadFile(filepath.Join(dataDir, "v06-review.json"))
	var pack struct {
		Reviews map[string]struct {
			Status string `json:"trang_thai"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal(b, &pack); err != nil {
		t.Fatal(err)
	}
	// mau-1: bản local mới hơn (200>150) giữ nguyên; mau-2 chỉ có local;
	// mau-3 thêm từ gói.
	if pack.Reviews["mau-1"].Status != "da-duyet" || pack.Reviews["mau-2"].Status != "nhap" ||
		pack.Reviews["mau-3"].Status != "chinh-thuc" || len(pack.Reviews) != 3 {
		t.Fatalf("gộp duyệt sai: %s", b)
	}
}

func TestV06WebDAVPushPullBasicAuth(t *testing.T) {
	var stored []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "phung" || pass != "mat-khau-ung-dung" {
			w.WriteHeader(401)
			return
		}
		switch r.Method {
		case http.MethodPut:
			stored, _ = io.ReadAll(r.Body)
			w.WriteHeader(201)
		case http.MethodGet:
			_, _ = w.Write(stored)
		}
	}))
	defer srv.Close()

	url := srv.URL + "/quangdev-so-dong-bo.json"
	if _, err := v06WebDAVRequest(http.MethodPut, url, "phung", "sai", []byte("{}")); err == nil {
		t.Fatal("sai mật khẩu WebDAV phải lỗi")
	}
	if _, err := v06WebDAVRequest(http.MethodPut, url, "phung", "mat-khau-ung-dung", []byte(`{"goi":1}`)); err != nil {
		t.Fatal(err)
	}
	got, err := v06WebDAVRequest(http.MethodGet, url, "phung", "mat-khau-ung-dung", nil)
	if err != nil || string(got) != `{"goi":1}` {
		t.Fatalf("GET WebDAV sai: %v %s", err, got)
	}
	if _, err := v06WebDAVRequest(http.MethodGet, "ftp://example.com/x", "", "", nil); err == nil {
		t.Fatal("URL không phải http/https phải lỗi")
	}
}
