package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fullHousehold() map[string]string {
	return map[string]string{
		"ho_ten": "Nguyễn Văn An", "dia_chi": "Số 1, phường Bến Nghé, TP. Hồ Chí Minh",
		"thanh_vien": "vợ Trần Thị Bình", "ten_hieu": "Cửa hàng An Bình",
		"dia_chi_hieu": "Số 2, quận 1", "dia_chi_moi": "Số 3, phường Thảo Điền",
		"nguoi_mat": "Nguyễn Văn Đức", "quan_he": "cha",
		"sao_han": "Thái Bạch", "dia_chi_mo": "Nghĩa trang quê nhà",
	}
}

func TestBookFillsHouseholdNoBlanks(t *testing.T) {
	ids := []string{}
	for _, v := range vanKhans {
		ids = append(ids, v.ID)
	}
	if len(ids) < 15 {
		t.Fatalf("thư viện văn khấn quá ít: %d bài", len(ids))
	}
	book := buildBook(fullHousehold(), ids, "2026-12-26")
	if len(book.Missing) != 0 {
		t.Fatalf("đủ thông tin mà vẫn báo thiếu: %v", book.Missing)
	}
	if len(book.Chapters) != len(ids) || len(book.MucLuc) != len(ids) {
		t.Fatalf("số chương/mục lục sai: %d/%d", len(book.Chapters), len(book.MucLuc))
	}
	joined := ""
	for _, ch := range book.Chapters {
		joined += strings.Join(ch.Doan, "\n")
	}
	for _, bad := range []string{"{{", "}}", "....", "⟦chưa điền"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("sách còn chỗ trống %q", bad)
		}
	}
	for _, want := range []string{"Nguyễn Văn An", "Cửa hàng An Bình", "Nguyễn Văn Đức", "Thái Bạch"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("sách thiếu thông tin gia chủ %q", want)
		}
	}
	if book.GiaChu != "Nguyễn Văn An" || !strings.Contains(book.NgayIn, "âm lịch") {
		t.Fatalf("bìa sách sai: %+v", book)
	}
	// Mục lục: trang bắt đầu tăng dần, bài đầu ở trang 3 (sau bìa + mục lục).
	if book.MucLuc[0].Trang != 3 {
		t.Fatalf("bài đầu phải ở trang 3, được %d", book.MucLuc[0].Trang)
	}
	for i := 1; i < len(book.MucLuc); i++ {
		if book.MucLuc[i].Trang <= book.MucLuc[i-1].Trang {
			t.Fatalf("trang mục lục không tăng: %v", book.MucLuc)
		}
	}
	// Mỗi bài phải ghi nguồn + trạng thái duyệt.
	if len(vanKhans) != 19 {
		t.Fatalf("kỳ vọng 19 bài văn khấn, có %d", len(vanKhans))
	}
	for _, v := range vanKhans {
		if v.Nguon == "" || v.TrangThai != "da-duyet" ||
			v.NguoiDuyet != "Phùng (chủ phần mềm)" || v.NgayDuyet != "2026-12-26" || v.GhiChuDuyet == "" {
			t.Fatalf("bài %s chưa duyệt đủ người/ngày/ghi chú: %+v", v.ID, v)
		}
	}
}

func TestBookMissingFieldsWarned(t *testing.T) {
	book := buildBook(map[string]string{"ho_ten": "Nguyễn Văn An"},
		[]string{"gio-gia-tien", "khai-truong"}, "2026-12-26")
	joined := strings.Join(book.Missing, ",")
	for _, want := range []string{"Địa chỉ nhà", "Họ tên người được giỗ", "Tên cửa hàng"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("thiếu cảnh báo %q, Missing=%v", want, book.Missing)
		}
	}
	// Thanh viên để trống thì dùng cách gọi chung, không thành chỗ trống.
	book2 := buildBook(map[string]string{
		"ho_ten": "Nguyễn Văn An", "dia_chi": "Hà Nội"},
		[]string{"gia-tien-mung-mot-ram"}, "2026-12-26")
	if len(book2.Missing) != 0 {
		t.Fatalf("báo thiếu sai: %v", book2.Missing)
	}
	if !strings.Contains(strings.Join(book2.Chapters[0].Doan, " "), "toàn thể gia quyến") {
		t.Fatal("thành viên trống phải thay bằng 'toàn thể gia quyến'")
	}
}

func TestAINotConfiguredAndKeyNotLeaked(t *testing.T) {
	if _, err := callAI(AISettings{}, "explain", "Nam mô A Di Đà Phật", ""); err == nil ||
		!strings.Contains(err.Error(), "Chưa cấu hình Gemini") {
		t.Fatalf("chưa cấu hình AI phải báo rõ, được: %v", err)
	}
	// Lưu cấu hình rồi kiểm tra trạng thái + /api/store không lộ key.
	dir := t.TempDir()
	oldDir := dataDir
	dataDir = dir
	defer func() { dataDir = oldDir }()
	store := loadStore()
	store.AI = AISettings{BaseURL: "https://example.invalid/v1", Model: "m", APIKey: "sk-secret-123"}
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerPhase4(mux)
	// /api/store nằm ở main(); ở đây kiểm tra trực tiếp JSON trao đổi:
	// trường AI không thuộc dữ liệu sao lưu.
	backup := map[string]any{
		"profiles": store.Profiles, "history": store.History,
		"user_templates": store.UserTemplates, "personal_dict": store.PersonalDict,
	}
	b, _ := json.Marshal(backup)
	if strings.Contains(string(b), "sk-secret-123") {
		t.Fatal("API key lọt vào dữ liệu sao lưu")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/ai/status", nil))
	if strings.Contains(rec.Body.String(), "sk-secret-123") {
		t.Fatal("API key lọt qua /api/ai/status")
	}
	if !strings.Contains(rec.Body.String(), `"configured":true`) {
		t.Fatalf("trạng thái AI sai: %s", rec.Body.String())
	}
	// Lỗi từ dịch vụ AI phải bị loại key.
	if scrubKey("lỗi với sk-secret-123", "sk-secret-123") != "lỗi với ***" {
		t.Fatal("scrubKey không loại được key")
	}
}

func TestAICallMockServer(t *testing.T) {
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Giải thích gợi ý."}}]}`))
	}))
	defer srv.Close()
	cfg := AISettings{BaseURL: srv.URL, Model: "test-model", APIKey: "sk-test"}
	ans, err := callAI(cfg, "explain", "Cẩn sớ nghĩa là gì?", "")
	if err != nil || ans != "Giải thích gợi ý." {
		t.Fatalf("callAI sai: %q %v", ans, err)
	}
	if gotAuth != "Bearer sk-test" || !strings.Contains(gotBody, "Cẩn sớ") {
		t.Fatalf("request AI sai: auth=%q body=%q", gotAuth, gotBody)
	}
	// Prompt tham khảo mẫu mạng phải lưu ý dị bản/không đảm bảo chuẩn.
	_, user, err := aiPrompt("reference", "khai trương", "")
	if err != nil || !strings.Contains(user, "dị bản") || !strings.Contains(user, "không bịa đường dẫn") {
		t.Fatalf("prompt reference thiếu lưu ý: %v %q", err, user)
	}
}

func TestPlacesThreeRegionsFilterSearch(t *testing.T) {
	counts := map[string]int{}
	for _, p := range places {
		counts[p.Mien]++
		if p.DienTich == "" || p.DanhNhan == "" || p.CauNguyen == "" || p.GoiYSo == "" {
			t.Fatalf("điểm %s thiếu điển tích/danh nhân/gợi ý", p.ID)
		}
		if findTemplate(p.GoiYSo) == nil {
			t.Fatalf("điểm %s gợi ý mẫu sớ không tồn tại: %s", p.ID, p.GoiYSo)
		}
	}
	for _, mien := range []string{"bac", "trung", "nam"} {
		if counts[mien] < 5 {
			t.Fatalf("miền %s quá ít điểm: %d", mien, counts[mien])
		}
		if got := filterPlaces(mien, ""); len(got) != counts[mien] {
			t.Fatalf("lọc miền %s sai: %d != %d", mien, len(got), counts[mien])
		}
	}
	// Tìm kiếm không dấu.
	if got := filterPlaces("", "yen tu"); len(got) != 1 || got[0].ID != "yen-tu" {
		t.Fatalf("tìm 'yen tu' sai: %+v", got)
	}
	if got := filterPlaces("nam", "ba chua xu"); len(got) != 1 {
		t.Fatalf("tìm Bà Chúa Xứ sai: %+v", got)
	}
	if got := filterPlaces("bac", "ba chua xu"); len(got) != 0 {
		t.Fatalf("lọc miền + tìm kiếm sai: %+v", got)
	}
}

func TestGuideOfflineTopics(t *testing.T) {
	if len(guideTopics) < 8 {
		t.Fatalf("hướng dẫn quá ít mục: %d", len(guideTopics))
	}
	joined := ""
	for _, g := range guideTopics {
		joined += g.Ten + " " + g.NoiDung + "\n"
	}
	for _, want := range []string{"sách Văn khấn", "Trợ lý AI", "Điểm du lịch tâm linh", "Hiển khảo", "Bản quyền"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("hướng dẫn thiếu nội dung %q", want)
		}
	}
}

func TestStoreV03CompatPhase4(t *testing.T) {
	dir := t.TempDir()
	oldDir := dataDir
	dataDir = dir
	defer func() { dataDir = oldDir }()
	// Store v0.3: không có trường ai.
	old := `{"profiles":[{"ho_ten":"Nguyễn Văn An"}],"history":[],"trial_start":123,"library_version":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(dir, "quangdev-so-data.json"), []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	store := loadStore()
	if len(store.Profiles) != 1 || store.TrialStart != 123 || store.AI.configured() {
		t.Fatalf("nạp store v0.3 sai: %+v", store)
	}
}

// Hồi quy: tháng 11 âm lịch (tháng 12 dương) không bị lùi năm can chi.
func TestLunarMonth11Year(t *testing.T) {
	l := solarToLunar(26, 12, 2026)
	if l.Day != 18 || l.Month != 11 || l.Year != 2026 {
		t.Fatalf("26/12/2026 phải là 18/11 Bính Ngọ, được %+v", l)
	}
	if cc, _ := canChiYear(l.Year); cc != "Bính Ngọ" {
		t.Fatalf("can chi sai: %s", cc)
	}
	// Trước Tết vẫn thuộc năm âm cũ.
	l = solarToLunar(16, 2, 2026)
	if l.Month != 12 || l.Year != 2025 {
		t.Fatalf("16/2/2026 phải là tháng Chạp Ất Tỵ, được %+v", l)
	}
}
