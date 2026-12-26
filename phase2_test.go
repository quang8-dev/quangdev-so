package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChooseHanCharacter(t *testing.T) {
	// Mặc định Thanh -> 清, và âm này phải được liệt kê để chọn chữ.
	conv := newConverter(nil, nil)
	h, _ := conv.convert("Nguyễn Văn Thanh", false)
	if h != "阮文清" {
		t.Fatalf("default %q", h)
	}
	found := false
	for _, c := range conv.choiceList() {
		if c.Khoa == "thanh" && len(c.Options) >= 3 && c.Chon == "清" {
			found = true
		}
	}
	if !found {
		t.Fatalf("choice list missing thanh: %+v", conv.choiceList())
	}
	// Người dùng chọn 誠 thì bản Hán đổi theo, kể cả qua render đầy đủ.
	resp := render(RenderReq{
		TemplateID: "so-cau-an",
		Values: map[string]string{"ho_ten": "Nguyễn Văn Thanh", "nam_sinh": "1990",
			"dia_chi": "Hà Nội", "ngay_cung": "2026-12-26", "noi_cung": "tại gia"},
		HanChoices: map[string]string{"thanh": "誠"},
	})
	joined := ""
	for _, s := range resp.Segments {
		joined += s.Han
	}
	if !strings.Contains(joined, "阮文誠") {
		t.Fatalf("chosen han not applied: %q", joined)
	}
}

func TestPersonalDictPriorityAndUnknown(t *testing.T) {
	conv := newConverter(nil, map[string]string{"thom": "香", "thanh": "青"})
	h, unk := conv.convert("Phùng Thơm Thanh", false)
	if h != "馮香青" || len(unk) != 0 {
		t.Fatalf("personal dict: %q unk %v", h, unk)
	}
	// Chữ đã chọn thắng từ điển cá nhân.
	conv = newConverter(map[string]string{"thanh": "誠"}, map[string]string{"thanh": "青"})
	h, _ = conv.convert("Thanh", false)
	if h != "誠" {
		t.Fatalf("choice should win: %q", h)
	}
}

func TestSaveEditTemplateKeepsBuiltin(t *testing.T) {
	store := Store{}
	// Sửa mẫu tích hợp -> thành bản sao riêng, mẫu gốc không đổi.
	orig := *findTemplate("so-cau-an")
	edited := orig
	edited.Ten = "Sớ cầu an (bản nhà mình)"
	saved, err := saveUserTemplate(&store, edited)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "so-cau-an" || !saved.TuTao {
		t.Fatalf("builtin copy not separated: %+v", saved)
	}
	if findTemplate("so-cau-an").Ten != orig.Ten {
		t.Fatal("builtin template was overwritten")
	}
	if len(store.UserTemplates) != 1 {
		t.Fatalf("user templates %d", len(store.UserTemplates))
	}
	// Lưu lại chính bản sao thì cập nhật, không nhân bản thêm.
	saved.Ten = "Sớ cầu an (bản nhà mình v2)"
	again, err := saveUserTemplate(&store, saved)
	if err != nil || again.ID != saved.ID || len(store.UserTemplates) != 1 {
		t.Fatalf("update copy: %+v err %v n=%d", again, err, len(store.UserTemplates))
	}
	// Mẫu mới hoàn toàn + trạng thái/nguồn/người duyệt giữ nguyên.
	nt := Template{ID: "so-nha-minh", Ten: "Sớ nhà mình", Nhom: "Phật giáo", Tang: 1,
		TrangThai: "da-duyet", Nguon: "Sách X trang 1", NguoiDuyet: "Thầy Y",
		Truong: []Field{{Khoa: "ho_ten", Nhan: "Họ tên", Kieu: "text", BatBuoc: true}},
		Doan:   []Segment{{Han: "今有信主{{ho_ten}}", PhienAm: "Kim hữu tín chủ {{ho_ten}}", DichNghia: "Nay có tín chủ {{ho_ten}}"}}}
	if _, err := saveUserTemplate(&store, nt); err != nil {
		t.Fatal(err)
	}
	// Mẫu sai định dạng bị từ chối.
	if _, err := saveUserTemplate(&store, Template{ID: "Có Dấu", Ten: "x"}); err == nil {
		t.Fatal("invalid id accepted")
	}
	if _, err := saveUserTemplate(&store, Template{ID: "ok-id", Ten: "x", TrangThai: "lung-tung"}); err == nil {
		t.Fatal("invalid status accepted")
	}
	// Xóa chỉ mẫu tự tạo.
	if !deleteUserTemplate(&store, "so-nha-minh") || deleteUserTemplate(&store, "so-cau-an") {
		t.Fatal("delete rules wrong")
	}
}

func TestTemplatePackExportImport(t *testing.T) {
	src := Store{}
	nt := Template{ID: "so-nha-minh", Ten: "Sớ nhà mình", Nhom: "Phật giáo", Tang: 2,
		TrangThai: "chinh-thuc", Nguon: "Nguồn A", NguoiDuyet: "Người B",
		Doan: []Segment{{Han: "南無阿彌陀佛", PhienAm: "Nam mô A Di Đà Phật", DichNghia: "Kính lễ Phật A Di Đà."}}}
	if _, err := saveUserTemplate(&src, nt); err != nil {
		t.Fatal(err)
	}
	pack := exportPack(src)
	raw, _ := json.Marshal(pack)
	var decoded TemplatePack
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	dst := Store{}
	added, updated, skipped := importPack(&dst, decoded)
	if added != 1 || updated != 0 || skipped != 0 {
		t.Fatalf("import added=%d updated=%d skipped=%d", added, updated, skipped)
	}
	if dst.UserTemplates[0].Nguon != "Nguồn A" || dst.UserTemplates[0].NguoiDuyet != "Người B" ||
		dst.UserTemplates[0].TrangThai != "chinh-thuc" {
		t.Fatalf("source/review lost: %+v", dst.UserTemplates[0])
	}
	// Nhập lại cùng gói -> cập nhật, không trùng lặp.
	added, updated, _ = importPack(&dst, decoded)
	if added != 0 || updated != 1 || len(dst.UserTemplates) != 1 {
		t.Fatalf("reimport added=%d updated=%d n=%d", added, updated, len(dst.UserTemplates))
	}
	// Mẫu trong gói trùng id tích hợp -> bản sao riêng, mẫu gốc nguyên vẹn.
	evil := TemplatePack{Templates: []Template{{ID: "so-cau-an", Ten: "Bản mạo danh", TrangThai: "nhap"}}}
	added, _, _ = importPack(&dst, evil)
	if added != 1 || findTemplate("so-cau-an").Ten == "Bản mạo danh" {
		t.Fatal("builtin id import overwrote original")
	}
}

func TestRenderUserTemplate(t *testing.T) {
	userTemplates = []Template{{ID: "so-nha-minh", Ten: "Sớ nhà mình", TrangThai: "nhap", TuTao: true,
		Truong: []Field{{Khoa: "ho_ten", Nhan: "Họ tên", Kieu: "text", BatBuoc: true}},
		Doan:   []Segment{{Han: "今有信主{{ho_ten}}", PhienAm: "Kim hữu tín chủ {{ho_ten}}", DichNghia: "Nay có tín chủ {{ho_ten}}"}}}}
	defer func() { userTemplates = nil }()
	resp := render(RenderReq{TemplateID: "so-nha-minh", Values: map[string]string{"ho_ten": "Trần Văn Thanh"},
		HanChoices: map[string]string{"thanh": "青"}})
	if len(resp.Segments) != 1 || !strings.Contains(resp.Segments[0].Han, "陳文青") {
		t.Fatalf("user template render %+v", resp.Segments)
	}
}

func readDocxDocument(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("docx is not a valid zip: %v", err)
	}
	names := map[string]bool{}
	var doc string
	for _, f := range zr.File {
		names[f.Name] = true
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			doc = string(b)
		}
	}
	for _, want := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml"} {
		if !names[want] {
			t.Fatalf("docx missing %s", want)
		}
	}
	return doc
}

func TestExportDocxModesAndPaper(t *testing.T) {
	resp := render(RenderReq{
		TemplateID: "so-cau-an",
		Values: map[string]string{"ho_ten": "Nguyễn Văn Thanh", "nam_sinh": "1990",
			"dia_chi": "Hà Nội", "ngay_cung": "2026-12-26", "noi_cung": "tại gia"},
		WishIDs: []string{"binh-an"}, HanChoices: map[string]string{"thanh": "誠"},
	})
	// Song ngữ + phiên âm, giấy sớ dài tùy chỉnh 210x420.
	data, err := buildDocx(resp, "both", true, false, normalizePaper(Paper{W: 210, H: 420}))
	if err != nil {
		t.Fatal(err)
	}
	doc := readDocxDocument(t, data)
	for _, want := range []string{"阮文誠", "Nguyễn Văn Thanh", "Kim hữu tín chủ", "Sớ cầu an"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("docx both missing %q", want)
		}
	}
	if !strings.Contains(doc, `w:w="11906"`) || !strings.Contains(doc, `w:h="23811"`) {
		t.Fatalf("custom paper size not in docx: %.400s", doc)
	}
	// Chỉ tiếng Việt: không có Hán tự của tên.
	data, _ = buildDocx(resp, "vi", false, false, normalizePaper(Paper{}))
	doc = readDocxDocument(t, data)
	if strings.Contains(doc, "阮文誠") || !strings.Contains(doc, "Nguyễn Văn Thanh") {
		t.Fatal("docx vi-only wrong content")
	}
	if !strings.Contains(doc, `w:h="16838"`) { // A4 297mm
		t.Fatal("docx default A4 height wrong")
	}
	// Chỉ Hán + giấy vàng dọc.
	data, _ = buildDocx(resp, "han", false, true, normalizePaper(Paper{W: 148, H: 420}))
	doc = readDocxDocument(t, data)
	if !strings.Contains(doc, "阮文誠") || !strings.Contains(doc, `w:val="tbRl"`) {
		t.Fatal("docx yellow vertical wrong")
	}
	if strings.Contains(doc, "Nay có tín chủ") {
		t.Fatal("docx yellow should be Han only")
	}
}

func TestNormalizePaper(t *testing.T) {
	if p := normalizePaper(Paper{}); p.W != 210 || p.H != 297 {
		t.Fatalf("default %+v", p)
	}
	if p := normalizePaper(Paper{W: 10, H: 9999}); p.W != 50 || p.H != 600 {
		t.Fatalf("clamp %+v", p)
	}
	if p := normalizePaper(Paper{W: 210, H: 420}); p.W != 210 || p.H != 420 {
		t.Fatalf("long paper %+v", p)
	}
}

func TestStoreV01Compatibility(t *testing.T) {
	dataDir = t.TempDir()
	// Dữ liệu v0.1: chỉ có profiles + history, chưa có user_templates/personal_dict.
	old := `{"profiles":[{"ho_ten":"Nguyễn Văn An","nam_sinh":"1990"}],"history":[{"ten":"Sớ cầu an"}]}`
	if err := os.WriteFile(filepath.Join(dataDir, "quangdev-so-data.json"), []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	s := loadStore()
	if len(s.Profiles) != 1 || len(s.History) != 1 {
		t.Fatalf("v0.1 data lost: %+v", s)
	}
	if s.UserTemplates == nil || s.PersonalDict == nil {
		t.Fatal("new fields not defaulted")
	}
	// Lưu lại theo định dạng mới rồi đọc lại vẫn đủ dữ liệu cũ.
	s.PersonalDict["thom"] = "香"
	if _, err := saveUserTemplate(&s, Template{ID: "so-nha-minh", Ten: "Sớ nhà mình", TrangThai: "nhap"}); err != nil {
		t.Fatal(err)
	}
	if err := saveStore(s); err != nil {
		t.Fatal(err)
	}
	got := loadStore()
	if len(got.Profiles) != 1 || got.PersonalDict["thom"] != "香" || len(got.UserTemplates) != 1 {
		t.Fatalf("roundtrip %+v", got)
	}
}
