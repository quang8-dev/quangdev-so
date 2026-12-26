package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func v06TestDataDir(t *testing.T) {
	t.Helper()
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
}

func TestV06PrintProfileNormalize(t *testing.T) {
	p, err := v06NormalizePrintProfile(V06PrintProfile{
		Name: " Canon ", Paper: Paper{W: 210, H: 297},
		MarginTopMM: -5, MarginLeftMM: 12, OffsetXMM: 99, OffsetYMM: -99,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Canon" || p.MarginTopMM != 0 || p.OffsetXMM != 25 || p.OffsetYMM != -25 {
		t.Fatalf("kẹp số sai: %+v", p)
	}
	if _, err := v06NormalizePrintProfile(V06PrintProfile{Paper: Paper{W: 210, H: 297}}); err == nil {
		t.Fatal("thiếu tên phải lỗi")
	}
	if _, err := v06NormalizePrintProfile(V06PrintProfile{
		Name: "x", Paper: Paper{W: 100, H: 100}, MarginLeftMM: 50, MarginRightMM: 50,
	}); err == nil {
		t.Fatal("lề nuốt hết giấy phải lỗi")
	}
}

func TestV06PrintProfileCRUDAndTestPage(t *testing.T) {
	v06TestDataDir(t)
	mux := http.NewServeMux()
	registerV06Print(mux)

	body := `{"name":"Máy in nhà","paper":{"w_mm":210,"h_mm":297},"margin_top_mm":10,"margin_right_mm":10,"margin_bottom_mm":10,"margin_left_mm":15,"offset_x_mm":1.5,"offset_y_mm":-2,"is_default":true}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v06/print/profiles", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("tạo hồ sơ in: %d %s", rec.Code, rec.Body)
	}
	var created struct {
		Profile V06PrintProfile `json:"profile"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Profile.ID == "" {
		t.Fatalf("phản hồi tạo hồ sơ sai: %v %s", err, rec.Body)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v06/print/profiles", nil))
	if !strings.Contains(rec.Body.String(), "Máy in nhà") || !strings.Contains(rec.Body.String(), "limits_note") {
		t.Fatalf("danh sách hồ sơ in thiếu dữ liệu: %s", rec.Body)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v06/print/test-page?profile_id="+created.Profile.ID, nil))
	page := rec.Body.String()
	for _, want := range []string{"TRANG IN THỬ", "translate(1.50mm,-2.00mm)", "@page{size:210.0mm 297.0mm", "Máy in nhà"} {
		if !strings.Contains(page, want) {
			t.Fatalf("trang in thử thiếu %q", want)
		}
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v06/print/profiles/delete",
		strings.NewReader(`{"id":"`+created.Profile.ID+`"}`)))
	if rec.Code != 200 || len(v06LoadPrintFile().Profiles) != 0 {
		t.Fatalf("xoá hồ sơ in thất bại: %d %s", rec.Code, rec.Body)
	}
}

func TestV06BatchPrintMergesHouseholds(t *testing.T) {
	if len(templates) == 0 {
		t.Skip("không có mẫu tích hợp")
	}
	req := v06BatchPrintReq{
		TemplateID: templates[0].ID,
		Values:     map[string]string{"ngay_cung": "2026-12-26", "noi_cung": "tại gia", "ho_ten": "Tên chung"},
		Copies:     3,
	}
	households := []map[string]any{
		{"ho_ten": "Nguyễn Văn A", "nam_sinh": float64(1980), "dia_chi": "Hà Nội"},
		{"ho_ten": "Trần Thị B", "nam_sinh": "1990"},
	}
	items, err := v06BuildBatchPrint(req, households, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Copies != 3 {
		t.Fatalf("số bản sai: %+v", items)
	}
	if items[0].Values["ho_ten"] != "Nguyễn Văn A" || items[0].Values["nam_sinh"] != "1980" ||
		items[0].Values["ngay_cung"] != "2026-12-26" || items[1].HouseholdName != "Trần Thị B" {
		t.Fatalf("gộp biến sai: %+v / %+v", items[0].Values, items[1].Values)
	}
	// Không hồ sơ -> một bản từ biến chung, copies kẹp tối đa 50.
	items, err = v06BuildBatchPrint(v06BatchPrintReq{TemplateID: templates[0].ID, Copies: 999}, nil, nil)
	if err != nil || len(items) != 1 || items[0].Copies != 50 {
		t.Fatalf("in nhiều bản một hồ sơ sai: %v %+v", err, items)
	}
	if _, err := v06BuildBatchPrint(v06BatchPrintReq{TemplateID: "khong-co"}, nil, nil); err == nil {
		t.Fatal("mẫu không tồn tại phải lỗi")
	}
}
