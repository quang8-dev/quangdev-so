package main

// Test v0.6 hạng mục 7: nhập sớ cũ .docx/văn bản/ảnh Gemini.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// v06MakeDocx tự tạo file .docx mẫu (gói zip + document.xml) như Word.
func v06MakeDocx(t *testing.T, paragraphs []string) []byte {
	t.Helper()
	var body strings.Builder
	for _, p := range paragraphs {
		body.WriteString("<w:p><w:r><w:t xml:space=\"preserve\">" +
			xmlEscape(p) + "</w:t></w:r></w:p>")
	}
	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		body.String() + `</w:body></w:document>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/></Types>`,
		"word/document.xml":   document,
	} {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func v06ImportTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	oldDir := dataDir
	dataDir = t.TempDir()
	oldUser, oldUpdated := userTemplates, updatedTemplates
	t.Cleanup(func() {
		dataDir = oldDir
		userTemplates, updatedTemplates = oldUser, oldUpdated
	})
	mux := http.NewServeMux()
	registerV06Import(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func v06PostJSON(t *testing.T, url, body string) (int, map[string]any, string) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

func v06PostFile(t *testing.T, url, filename string, data []byte, fields map[string]string) (int, map[string]any, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

func TestV06DocxParagraphs(t *testing.T) {
	// Đoạn có nhiều run, tab, xuống dòng mềm, chữ đã xóa phải bị bỏ.
	document := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Sớ giỗ cụ tổ</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Nam mô </w:t></w:r><w:r><w:t>A Di Đà Phật</w:t></w:r>` +
		`<w:r><w:tab/></w:r><w:r><w:t>kính lễ.</w:t></w:r>` +
		`<w:del><w:r><w:delText>chữ đã xóa</w:delText></w:r></w:del></w:p>` +
		`<w:p><w:r><w:t>Dòng một</w:t><w:br/><w:t>Dòng hai</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Trong bảng</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`</w:body></w:document>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, _ := zw.Create("word/document.xml")
	_, _ = fw.Write([]byte(document))
	_ = zw.Close()

	paras, err := v06DocxParagraphs(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Sớ giỗ cụ tổ", "Nam mô A Di Đà Phật kính lễ.", "Dòng một", "Dòng hai", "Trong bảng"}
	if len(paras) != len(want) {
		t.Fatalf("đoạn docx = %q, muốn %q", paras, want)
	}
	for i := range want {
		if paras[i] != want[i] {
			t.Fatalf("đoạn %d = %q, muốn %q", i, paras[i], want[i])
		}
	}
	// File không phải zip/docx.
	if _, err := v06DocxParagraphs([]byte("không phải word")); err == nil ||
		!strings.Contains(err.Error(), ".docx") {
		t.Fatalf("file hỏng phải báo lỗi .docx: %v", err)
	}
	// Zip nhưng thiếu document.xml.
	buf.Reset()
	zw = zip.NewWriter(&buf)
	fw, _ = zw.Create("word/styles.xml")
	_, _ = fw.Write([]byte("<x/>"))
	_ = zw.Close()
	if _, err := v06DocxParagraphs(buf.Bytes()); err == nil ||
		!strings.Contains(err.Error(), "document.xml") {
		t.Fatalf("thiếu document.xml phải báo lỗi: %v", err)
	}
}

func TestV06ImportTextAndDocxSaveTemplate(t *testing.T) {
	srv := v06ImportTestServer(t)

	// Nhập văn bản thuần: giữ nguyên văn lớp nghĩa, Hán để dấu cần bổ sung.
	code, out, raw := v06PostJSON(t, srv.URL+"/api/v06/import/text",
		`{"ten":"Sớ giỗ cũ của họ Nguyễn","text":"Sớ giỗ cụ tổ\n\nNam mô A Di Đà Phật.\n\nNay con cháu kính dâng lễ vật, cầu cụ tổ siêu sinh tịnh độ."}`)
	if code != 200 {
		t.Fatalf("nhập văn bản lỗi %d: %s", code, raw)
	}
	tpl, _ := out["template"].(map[string]any)
	if tpl["tu_tao"] != true || tpl["trang_thai"] != "nhap-cho-duyet" ||
		tpl["nguoi_duyet"] != "Chưa duyệt" {
		t.Fatalf("mẫu nhập phải TuTao + nháp chờ duyệt: %v", tpl)
	}
	doan, _ := tpl["doan"].([]any)
	if len(doan) != 3 {
		t.Fatalf("phải có 3 đoạn: %v", doan)
	}
	seg0 := doan[1].(map[string]any)
	if seg0["dich_nghia"] != "Nam mô A Di Đà Phật." ||
		!strings.Contains(seg0["han"].(string), "cần bổ sung") ||
		seg0["phien_am"] != "" {
		t.Fatalf("đoạn nhập sai lớp: %v", seg0)
	}
	if !strings.Contains(tpl["nguon"].(string), "nháp") {
		t.Fatalf("nguồn phải ghi rõ bản nháp: %v", tpl["nguon"])
	}
	// Đã lưu thật vào UserTemplates trong store.
	storeMu.Lock()
	saved := loadStore()
	storeMu.Unlock()
	if len(saved.UserTemplates) != 1 || saved.UserTemplates[0].ID != tpl["id"] {
		t.Fatalf("mẫu nhập chưa lưu vào store: %+v", saved.UserTemplates)
	}
	firstID := tpl["id"].(string)

	// Nhập lại cùng tên: id mới, không ghi đè mẫu cũ.
	code, out, _ = v06PostJSON(t, srv.URL+"/api/v06/import/text",
		`{"ten":"Sớ giỗ cũ của họ Nguyễn","text":"Nội dung khác."}`)
	if code != 200 || out["template"].(map[string]any)["id"] == firstID {
		t.Fatalf("nhập trùng tên phải tạo id riêng: %v", out)
	}
	storeMu.Lock()
	saved = loadStore()
	storeMu.Unlock()
	if len(saved.UserTemplates) != 2 {
		t.Fatalf("phải có 2 mẫu tự tạo, được %d", len(saved.UserTemplates))
	}

	// Xem trước không lưu.
	code, out, _ = v06PostJSON(t, srv.URL+"/api/v06/import/text",
		`{"ten":"Chỉ xem trước","text":"Đoạn xem trước.","preview":true}`)
	if code != 200 || out["preview"] != true {
		t.Fatalf("xem trước lỗi: %v", out)
	}
	storeMu.Lock()
	saved = loadStore()
	storeMu.Unlock()
	if len(saved.UserTemplates) != 2 {
		t.Fatal("xem trước không được lưu mẫu")
	}

	// Nhập file .docx tự tạo.
	docx := v06MakeDocx(t, []string{"Sớ cầu an cũ", "Kính lạy chư Phật mười phương.", "Nguyện gia đình bình an."})
	code, out, raw = v06PostFile(t, srv.URL+"/api/v06/import/file", "so-cau-an-cu.docx", docx, nil)
	if code != 200 {
		t.Fatalf("nhập docx lỗi %d: %s", code, raw)
	}
	tpl = out["template"].(map[string]any)
	if len(tpl["doan"].([]any)) != 3 || !strings.Contains(tpl["nguon"].(string), "so-cau-an-cu.docx") {
		t.Fatalf("mẫu từ docx sai: %v", tpl)
	}

	// Đoạn toàn Hán tự giữ ở lớp Hán.
	code, out, _ = v06PostJSON(t, srv.URL+"/api/v06/import/text",
		`{"ten":"Sớ Hán cũ","text":"南無本師釋迦牟尼佛\n\n今有信主阮文甲，居於河內。"}`)
	if code != 200 {
		t.Fatalf("nhập sớ Hán lỗi %d", code)
	}
	seg := out["template"].(map[string]any)["doan"].([]any)[0].(map[string]any)
	if seg["han"] != "南無本師釋迦牟尼佛" ||
		!strings.Contains(seg["dich_nghia"].(string), "cần bổ sung") {
		t.Fatalf("đoạn Hán phải ở lớp Hán: %v", seg)
	}
}

func TestV06ImportRejectsBadFiles(t *testing.T) {
	srv := v06ImportTestServer(t)

	if code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/file", "cu.doc", []byte("x"), nil); code != 400 ||
		!strings.Contains(raw, ".docx") {
		t.Fatalf(".doc phải bị chặn kèm hướng dẫn: %d %s", code, raw)
	}
	if code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/file", "cu.pdf", []byte("%PDF"), nil); code != 400 ||
		!strings.Contains(raw, "PDF") {
		t.Fatalf(".pdf phải bị chặn kèm hướng dẫn: %d %s", code, raw)
	}
	if code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/file", "anh.jpg",
		[]byte{0xFF, 0xD8, 0xFF, 0x00}, nil); code != 400 || !strings.Contains(raw, "nhập ảnh") {
		t.Fatalf("ảnh gửi nhầm endpoint file phải chỉ sang nhập ảnh: %d %s", code, raw)
	}
	// .txt không phải UTF-8.
	if code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/file", "cu.txt",
		[]byte{0xFF, 0xFE, 0x41, 0x00}, nil); code != 400 || !strings.Contains(raw, "UTF-8") {
		t.Fatalf("txt hỏng mã phải báo UTF-8: %d %s", code, raw)
	}
	// Văn bản trống.
	if code, _, _ := v06PostJSON(t, srv.URL+"/api/v06/import/text", `{"text":"  "}`); code != 400 {
		t.Fatalf("văn bản trống phải 400, được %d", code)
	}
	// File quá lớn: hạ giới hạn trong test.
	oldMax := v06ImportMaxDocxBytes
	v06ImportMaxDocxBytes = 100
	defer func() { v06ImportMaxDocxBytes = oldMax }()
	big := v06MakeDocx(t, []string{strings.Repeat("Nội dung dài. ", 100)})
	if code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/file", "to.docx", big, nil); code != 400 ||
		!strings.Contains(raw, "quá lớn") {
		t.Fatalf("file quá lớn phải bị chặn: %d %s", code, raw)
	}
}

func TestV06ImportImageNoGeminiKey(t *testing.T) {
	srv := v06ImportTestServer(t)
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, []byte("fake")...)
	code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/image", "so-cu.png", png, nil)
	if code != 400 || !strings.Contains(raw, "Gemini API key") ||
		!strings.Contains(raw, "aistudio.google.com/apikey") {
		t.Fatalf("chưa có key phải báo lỗi tiếng Việt rõ ràng: %d %s", code, raw)
	}
	// Trạng thái không lộ key, báo chưa cấu hình.
	resp, err := http.Get(srv.URL + "/api/v06/import/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var st map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&st)
	if st["gemini_configured"] != false {
		t.Fatalf("status sai: %v", st)
	}
}

func TestV06ImportImageWithGeminiMock(t *testing.T) {
	srv := v06ImportTestServer(t)
	// Lưu cấu hình Gemini vào store như người dùng đã dán key.
	storeMu.Lock()
	store := loadStore()
	store.AI = AISettings{Provider: "gemini", GeminiAPIKey: "AIza-test-v06"}
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	storeMu.Unlock()

	var gotPath, gotKey, gotBody string
	withGeminiServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"Sớ giỗ cụ tổ\n\nNam mô A Di Đà Phật.\n\n⟦không đọc rõ⟧ kính dâng lễ vật."}]},"finishReason":"STOP"}]}`))
	})

	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, []byte("fake-png-data")...)
	code, out, raw := v06PostFile(t, srv.URL+"/api/v06/import/image", "anh-so-cu.png", png,
		map[string]string{"ten": "Sớ giỗ từ ảnh"})
	if code != 200 {
		t.Fatalf("nhập ảnh qua Gemini giả lập lỗi %d: %s", code, raw)
	}
	if gotPath != "/v1beta/models/gemini-2.5-flash:generateContent" || gotKey != "AIza-test-v06" {
		t.Fatalf("gọi Gemini sai endpoint/key: %s", gotPath)
	}
	for _, want := range []string{"inlineData", "image/png", "NGUYÊN VĂN", "KHONG_DOC_DUOC"} {
		if !strings.Contains(gotBody, want) {
			t.Fatalf("body Gemini thiếu %q", want)
		}
	}
	if strings.Contains(raw, "AIza-test-v06") {
		t.Fatal("phản hồi làm lộ API key")
	}
	tpl := out["template"].(map[string]any)
	if tpl["trang_thai"] != "nhap-cho-duyet" || len(tpl["doan"].([]any)) != 3 {
		t.Fatalf("mẫu từ ảnh sai: %v", tpl)
	}
	if !strings.Contains(tpl["nguon"].(string), "Gemini") ||
		!strings.Contains(tpl["nguon"].(string), "đối chiếu ảnh gốc") {
		t.Fatalf("nguồn mẫu ảnh phải ghi Gemini + đối chiếu: %v", tpl["nguon"])
	}
	warnings, _ := out["canh_bao"].([]any)
	if len(warnings) == 0 || !strings.Contains(warnings[0].(string), "sai chữ") {
		t.Fatalf("phải cảnh báo chép ảnh có thể sai chữ: %v", out["canh_bao"])
	}
	// Đã lưu vào UserTemplates.
	storeMu.Lock()
	saved := loadStore()
	storeMu.Unlock()
	if len(saved.UserTemplates) != 1 {
		t.Fatalf("mẫu từ ảnh chưa lưu: %d", len(saved.UserTemplates))
	}

	// File không phải ảnh thật (đuôi .png nhưng nội dung lạ) bị chặn
	// trước khi gọi Gemini.
	if code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/image", "gia.png",
		[]byte("không phải ảnh"), nil); code != 400 || !strings.Contains(raw, "ảnh") {
		t.Fatalf("ảnh giả phải bị chặn: %d %s", code, raw)
	}
}

func TestV06ImportImageUnreadable(t *testing.T) {
	srv := v06ImportTestServer(t)
	storeMu.Lock()
	store := loadStore()
	store.AI = AISettings{Provider: "gemini", GeminiAPIKey: "AIza-test-v06"}
	_ = saveStore(store)
	storeMu.Unlock()
	withGeminiServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"KHONG_DOC_DUOC"}]},"finishReason":"STOP"}]}`))
	})
	jpg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}
	code, _, raw := v06PostFile(t, srv.URL+"/api/v06/import/image", "mo.jpg", jpg, nil)
	if code != 422 || !strings.Contains(raw, "chụp lại") {
		t.Fatalf("ảnh không đọc được phải 422 kèm hướng dẫn: %d %s", code, raw)
	}
	storeMu.Lock()
	saved := loadStore()
	storeMu.Unlock()
	if len(saved.UserTemplates) != 0 {
		t.Fatal("ảnh không đọc được không được tạo mẫu")
	}
}
