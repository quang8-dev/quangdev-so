package main

// v0.6 hạng mục 7: nhập sớ cũ thành mẫu tự tạo.
//
// Ba đường nhập, đều thành Template TuTao trạng thái "nhap-cho-duyet"
// lưu vào UserTemplates qua loadStore/saveStore với storeMu:
//   - File Word .docx: đọc word/document.xml trong gói zip, tách đoạn.
//   - Văn bản thuần: dán trực tiếp hoặc file .txt/.md (UTF-8).
//   - Ảnh chụp sớ cũ: gửi Gemini thị giác chép lại nguyên văn khi đã
//     cấu hình Gemini API key (Store.AI); chưa có key báo lỗi rõ ràng.
//
// Nguyên tắc giữ nguyên văn: nội dung nhập nằm ở lớp dịch nghĩa, lớp
// Hán/phiên âm để trống kèm dấu ⟦cần bổ sung⟧, phần mềm không tự dịch,
// không tự đoán chữ. Đoạn nào gần như toàn Hán tự thì giữ ở lớp Hán và
// đánh dấu cần bổ sung dịch nghĩa. Mọi mẫu nhập đều là bản nháp chờ
// người dùng/thầy duyệt, không phải văn mẫu chuẩn.
//
// Gắn vào main.go: registerV06Import(mux). Giao diện mẫu:
// web/v06-import.html.

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Giới hạn kích thước (biến để test hạ xuống kiểm tra đường lỗi).
var (
	v06ImportMaxDocxBytes  int64 = 10 << 20 // 10 MB
	v06ImportMaxTextBytes  int64 = 2 << 20  // 2 MB
	v06ImportMaxImageBytes int64 = 8 << 20  // 8 MB
)

const (
	v06ImportMaxDocXMLBytes = 20 << 20 // document.xml sau giải nén
	v06ImportMaxParagraphs  = 2000
	v06ImportMaxRunes       = 200000
	v06ImportHanMarker      = "⟦chưa có bản Hán — cần bổ sung⟧"
	v06ImportViMarker       = "⟦chưa có bản dịch nghĩa — cần bổ sung⟧"
)

// ---------- Tách đoạn văn bản thuần ----------

// v06SplitParagraphs tách văn bản thành đoạn: đoạn cách nhau dòng
// trống; không có dòng trống thì mỗi dòng là một đoạn. Trong một đoạn,
// các dòng được gộp bằng khoảng trắng (giữ nguyên nội dung chữ).
func v06SplitParagraphs(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	var blocks []string
	if strings.Contains(text, "\n\n") || strings.Contains(text, "\n \n") {
		var cur []string
		flush := func() {
			if len(cur) > 0 {
				blocks = append(blocks, strings.Join(cur, " "))
				cur = nil
			}
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) == "" {
				flush()
			} else {
				cur = append(cur, strings.TrimSpace(line))
			}
		}
		flush()
	} else {
		for _, line := range strings.Split(text, "\n") {
			if s := strings.TrimSpace(line); s != "" {
				blocks = append(blocks, s)
			}
		}
	}
	out := blocks[:0]
	for _, b := range blocks {
		b = strings.Join(strings.Fields(b), " ")
		if b != "" {
			out = append(out, b)
		}
	}
	return out
}

// ---------- Đọc .docx ----------

// v06DocxParagraphs đọc đoạn văn từ file .docx: mở gói zip, lấy
// word/document.xml, gom chữ w:t theo từng đoạn w:p. Chữ trong bảng
// cũng được lấy (đoạn nằm trong ô bảng). Không lấy header/footer,
// không lấy chữ đã xóa (w:delText) hay mã trường (w:instrText).
func v06DocxParagraphs(data []byte) ([]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("file không phải .docx hợp lệ (không mở được gói Word). " +
			"Nếu là file .doc cũ hoặc file có mật khẩu, hãy mở bằng Word rồi lưu lại dạng .docx không mật khẩu")
	}
	if len(zr.File) > 2000 {
		return nil, fmt.Errorf("file .docx có quá nhiều thành phần bất thường, phần mềm không nhập để an toàn")
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, fmt.Errorf("file .docx thiếu phần nội dung chính (word/document.xml), có thể file bị hỏng")
	}
	if docFile.UncompressedSize64 > v06ImportMaxDocXMLBytes {
		return nil, fmt.Errorf("nội dung file Word quá lớn (trên %d MB sau giải nén), hãy tách thành file nhỏ hơn",
			v06ImportMaxDocXMLBytes>>20)
	}
	rc, err := docFile.Open()
	if err != nil {
		return nil, fmt.Errorf("không đọc được nội dung file Word: %v", err)
	}
	defer rc.Close()
	xmlData, err := io.ReadAll(io.LimitReader(rc, v06ImportMaxDocXMLBytes+1))
	if err != nil {
		return nil, fmt.Errorf("không đọc được nội dung file Word: %v", err)
	}
	if int64(len(xmlData)) > v06ImportMaxDocXMLBytes {
		return nil, fmt.Errorf("nội dung file Word quá lớn, hãy tách thành file nhỏ hơn")
	}
	return v06ParseDocumentXML(xmlData)
}

// v06ParseDocumentXML tách đoạn từ document.xml bằng bộ đọc XML luồng:
// mỗi w:p là một đoạn, chữ lấy từ w:t, w:tab thành khoảng trắng,
// w:br/w:cr thành xuống dòng (tách đoạn con khi dựng mẫu).
func v06ParseDocumentXML(xmlData []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(xmlData))
	dec.Strict = false
	var paragraphs []string
	var cur strings.Builder
	inPara := false
	inText := false
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			paragraphs = append(paragraphs, s)
		}
		cur.Reset()
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("nội dung file Word bị hỏng (XML không đọc được), hãy mở bằng Word và lưu lại")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				if inPara {
					flush()
				}
				inPara = true
			case "t":
				if inPara {
					inText = true
				}
			case "tab":
				if inPara {
					cur.WriteString(" ")
				}
			case "br", "cr":
				if inPara {
					cur.WriteString("\n")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				flush()
				inPara = false
				inText = false
			case "t":
				inText = false
			}
		case xml.CharData:
			if inPara && inText {
				cur.WriteString(string(t))
			}
		}
		if len(paragraphs) > v06ImportMaxParagraphs {
			return nil, fmt.Errorf("file có quá nhiều đoạn (trên %d), hãy tách thành nhiều mẫu nhỏ", v06ImportMaxParagraphs)
		}
	}
	flush()
	// Đoạn chứa xuống dòng mềm (w:br) tách thành đoạn con.
	var out []string
	total := 0
	for _, p := range paragraphs {
		for _, sub := range strings.Split(p, "\n") {
			if s := strings.Join(strings.Fields(sub), " "); s != "" {
				out = append(out, s)
				total += len([]rune(s))
			}
		}
	}
	if total > v06ImportMaxRunes {
		return nil, fmt.Errorf("nội dung quá dài (trên %d ký tự), hãy tách thành nhiều mẫu nhỏ", v06ImportMaxRunes)
	}
	return out, nil
}

// ---------- Dựng mẫu tự tạo từ đoạn văn ----------

func v06IsCJK(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

// v06MostlyHan: đoạn gần như toàn Hán tự (sớ cũ viết chữ Hán) thì giữ
// ở lớp Hán thay vì lớp dịch nghĩa.
func v06MostlyHan(s string) bool {
	han, letters := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if v06IsCJK(r) {
				han++
			}
		}
	}
	return letters >= 4 && han*2 > letters
}

func v06Slugify(s string) string {
	norm := normalize(s)
	var b strings.Builder
	lastDash := true // tránh gạch đầu
	for _, r := range norm {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteRune('-')
			lastDash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// v06UniqueImportID: mã mẫu nhập không trùng mẫu tích hợp/mẫu tự tạo
// đã có (saveUserTemplate ghi đè nếu trùng id người dùng, nên phải tự
// tránh trùng trước khi lưu).
func v06UniqueImportID(base string, existing []Template) string {
	if base == "" {
		base = "so-cu"
	}
	id := "nhap-" + base
	for n := 2; ; n++ {
		taken := isBuiltinID(id)
		for _, t := range existing {
			if t.ID == id {
				taken = true
				break
			}
		}
		if !taken {
			return id
		}
		id = fmt.Sprintf("nhap-%s-%d", base, n)
	}
}

type v06ImportMeta struct {
	Ten     string // tên mẫu (trống = tự đặt)
	Nhom    string
	SuKien  string
	Nguon   string // mô tả nguồn nhập
	Preview bool   // chỉ xem trước, không lưu
}

// v06BuildImportedTemplate dựng Template nháp chờ duyệt từ các đoạn.
func v06BuildImportedTemplate(paragraphs []string, meta v06ImportMeta, existing []Template) (Template, []string, error) {
	if len(paragraphs) == 0 {
		return Template{}, nil, fmt.Errorf("không đọc được đoạn văn nào để nhập")
	}
	if len(paragraphs) > v06ImportMaxParagraphs {
		return Template{}, nil, fmt.Errorf("nội dung có quá nhiều đoạn (trên %d), hãy tách thành nhiều mẫu nhỏ", v06ImportMaxParagraphs)
	}
	total := 0
	for _, p := range paragraphs {
		total += len([]rune(p))
	}
	if total > v06ImportMaxRunes {
		return Template{}, nil, fmt.Errorf("nội dung quá dài (trên %d ký tự), hãy tách thành nhiều mẫu nhỏ", v06ImportMaxRunes)
	}
	ten := strings.TrimSpace(meta.Ten)
	if ten == "" {
		// Đoạn đầu ngắn, không dấu chấm cuối: coi như tiêu đề gợi ý.
		first := paragraphs[0]
		if len([]rune(first)) <= 80 && !strings.HasSuffix(first, ".") && !strings.HasSuffix(first, "。") {
			ten = first
		} else {
			ten = "Sớ cũ nhập " + time.Now().Format("02/01/2006")
		}
	}
	if len([]rune(ten)) > 200 {
		ten = string([]rune(ten)[:200])
	}
	nhom := strings.TrimSpace(meta.Nhom)
	if nhom == "" {
		nhom = "Nhập từ sớ cũ"
	}
	suKien := strings.TrimSpace(meta.SuKien)
	if suKien == "" {
		suKien = "Mẫu nhập từ sớ cũ của gia đình, chờ duyệt"
	}
	var warnings []string
	hanCount := 0
	segs := make([]Segment, 0, len(paragraphs))
	for _, p := range paragraphs {
		if v06MostlyHan(p) {
			hanCount++
			segs = append(segs, Segment{Han: p, PhienAm: "", DichNghia: v06ImportViMarker})
		} else {
			segs = append(segs, Segment{Han: v06ImportHanMarker, PhienAm: "", DichNghia: p})
		}
	}
	if hanCount > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"Có %d đoạn gần như toàn Hán tự nên được giữ ở lớp Hán; lớp dịch nghĩa và phiên âm của các đoạn này cần bổ sung.", hanCount))
	}
	if hanCount < len(paragraphs) {
		warnings = append(warnings,
			"Lớp Hán và phiên âm đang để trống kèm dấu cần bổ sung; phần mềm không tự dịch bản nhập.")
	}
	warnings = append(warnings,
		"Mẫu ở trạng thái nháp chờ duyệt: hãy đối chiếu bản gốc, bổ sung lớp còn thiếu và nhờ thầy/người có kinh nghiệm duyệt trước khi dùng chính thức.")

	nguon := strings.TrimSpace(meta.Nguon)
	if nguon == "" {
		nguon = "Nhập từ sớ cũ"
	}
	nguon += " ngày " + time.Now().Format("02/01/2006") +
		". Nội dung giữ nguyên văn bản nhập; lớp Hán/phiên âm chưa có (trừ đoạn Hán tự gốc), " +
		"cần bổ sung và duyệt. Đây là bản nháp, chưa phải văn mẫu chuẩn."

	tpl := Template{
		ID:         v06UniqueImportID(v06Slugify(ten), existing),
		Ten:        ten,
		Nhom:       nhom,
		Tang:       1,
		SuKien:     suKien,
		PhienBan:   "0.1.0-nhap",
		TrangThai:  "nhap-cho-duyet",
		Nguon:      nguon,
		NguoiDuyet: "Chưa duyệt",
		Truong: []Field{
			{Khoa: "ho_ten", Nhan: "Họ tên tín chủ", Kieu: "text", BatBuoc: false, GoiY: "Điền khi sửa mẫu thêm biến {{ho_ten}}"},
			{Khoa: "nam_sinh", Nhan: "Năm sinh", Kieu: "number", BatBuoc: false},
			{Khoa: "dia_chi", Nhan: "Địa chỉ", Kieu: "text", BatBuoc: false},
			{Khoa: "ngay_cung", Nhan: "Ngày cúng (dương lịch)", Kieu: "date", BatBuoc: false},
			{Khoa: "noi_cung", Nhan: "Nơi cúng", Kieu: "text", BatBuoc: false},
		},
		Doan:  segs,
		TuTao: true,
	}
	return tpl, warnings, nil
}

// v06SaveImportedTemplate lưu mẫu nhập vào UserTemplates (hoặc chỉ xem
// trước). Trả mẫu đã lưu + cảnh báo.
func v06SaveImportedTemplate(paragraphs []string, meta v06ImportMeta) (Template, []string, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	store := loadStore()
	tpl, warnings, err := v06BuildImportedTemplate(paragraphs, meta, store.UserTemplates)
	if err != nil {
		return Template{}, nil, err
	}
	if meta.Preview {
		return tpl, warnings, nil
	}
	saved, err := saveUserTemplate(&store, tpl)
	if err != nil {
		return Template{}, nil, err
	}
	if err := saveStore(store); err != nil {
		return Template{}, nil, err
	}
	syncGlobals(store)
	return saved, warnings, nil
}

func v06ImportResponse(w http.ResponseWriter, tpl Template, warnings []string, preview bool) {
	note := "Đã lưu thành mẫu tự tạo (nháp chờ duyệt) trong thư viện mẫu."
	if preview {
		note = "Xem trước: chưa lưu. Bấm lưu để đưa vào thư viện mẫu tự tạo."
	}
	writeJSON(w, map[string]any{
		"ok": true, "preview": preview, "template": tpl,
		"so_doan": len(tpl.Doan), "canh_bao": warnings, "note": note,
	})
}

// ---------- Ảnh sớ cũ qua Gemini thị giác ----------

// v06DetectImageMIME nhận diện ảnh theo byte đầu file (không tin đuôi
// file). Chỉ nhận định dạng Gemini đọc được.
func v06DetectImageMIME(data []byte) (string, bool) {
	switch {
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg", true
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "image/png", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", true
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif", true
	case len(data) >= 12 && string(data[4:8]) == "ftyp" &&
		(strings.HasPrefix(string(data[8:12]), "heic") ||
			strings.HasPrefix(string(data[8:12]), "heix") ||
			strings.HasPrefix(string(data[8:12]), "mif1") ||
			strings.HasPrefix(string(data[8:12]), "heif")):
		return "image/heic", true
	}
	return "", false
}

const v06VisionPrompt = "Đây là ảnh chụp một bản sớ/văn khấn cũ. Hãy chép lại NGUYÊN VĂN toàn bộ chữ đọc được trong ảnh, theo đúng thứ tự đọc. " +
	"Giữ nguyên chính tả, dấu câu và chữ Hán tự nếu có; không dịch, không sửa, không thêm bớt, không giải thích. " +
	"Mỗi đoạn văn cách nhau một dòng trống. Chỗ nào không đọc rõ, ghi ⟦không đọc rõ⟧ thay cho phần đó. " +
	"Chỉ trả về văn bản đã chép, không kèm lời dẫn. Nếu ảnh không chứa chữ nào đọc được, chỉ trả về đúng một dòng: KHONG_DOC_DUOC"

// v06CallGeminiVision gửi ảnh người dùng tải lên tới Gemini (cấu hình
// Store.AI) để chép lại văn bản. Ảnh không lưu xuống đĩa; khóa gửi qua
// header như callGemini ở phase4.go, lỗi đã loại khóa.
func v06CallGeminiVision(cfg AISettings, mime string, data []byte) (string, error) {
	if strings.TrimSpace(cfg.GeminiAPIKey) == "" {
		return "", fmt.Errorf("Chưa cấu hình Gemini API key nên chưa đọc được ảnh sớ cũ. " +
			"Hãy dán Gemini API key của bạn trong mục Trợ lý AI (lấy key miễn phí tại " +
			"https://aistudio.google.com/apikey) rồi thử lại; nhập file Word/văn bản vẫn dùng được không cần AI.")
	}
	model := cfg.geminiModel()
	payload, _ := json.Marshal(map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]any{
				{"text": v06VisionPrompt},
				{"inlineData": map[string]string{
					"mimeType": mime,
					"data":     base64.StdEncoding.EncodeToString(data),
				}},
			}},
		},
	})
	endpoint := strings.TrimSuffix(geminiBaseURL, "/") + "/models/" +
		url.PathEscape(model) + ":generateContent"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("tên model Gemini không hợp lệ")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", strings.TrimSpace(cfg.GeminiAPIKey))
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("không gọi được Gemini để đọc ảnh (kiểm tra mạng Internet): %s",
			scrubKey(err.Error(), cfg.GeminiAPIKey))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != 200 {
		return "", geminiError(resp.StatusCode, body, cfg.GeminiAPIKey, model)
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("Gemini trả dữ liệu không đúng định dạng")
	}
	if out.PromptFeedback.BlockReason != "" {
		return "", fmt.Errorf("Gemini đã chặn ảnh này (lý do: %s). Hãy chụp lại rõ hơn hoặc nhập bằng văn bản.",
			out.PromptFeedback.BlockReason)
	}
	if len(out.Candidates) == 0 {
		return "", fmt.Errorf("Gemini không trả kết quả nào, hãy thử lại sau ít phút")
	}
	var sb strings.Builder
	for _, part := range out.Candidates[0].Content.Parts {
		sb.WriteString(part.Text)
	}
	answer := strings.TrimSpace(sb.String())
	if answer == "" {
		return "", fmt.Errorf("Gemini trả kết quả trống (finishReason: %s), hãy thử lại hoặc đổi model",
			out.Candidates[0].FinishReason)
	}
	return answer, nil
}

// ---------- HTTP ----------

func v06ImportMetaFromForm(r *http.Request) v06ImportMeta {
	return v06ImportMeta{
		Ten:     r.FormValue("ten"),
		Nhom:    r.FormValue("nhom"),
		SuKien:  r.FormValue("su_kien"),
		Preview: r.FormValue("preview") == "1" || r.FormValue("preview") == "true",
	}
}

// v06ReadUpload đọc file tải lên trong form multipart, giới hạn kích
// thước. Trả nội dung + tên file gốc (chỉ tên, không đường dẫn).
func v06ReadUpload(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return nil, "", fmt.Errorf("không đọc được file tải lên (file quá lớn hoặc form không đúng định dạng)")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, "", fmt.Errorf("chưa chọn file để nhập")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("không đọc được file tải lên: %v", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, "", fmt.Errorf("file quá lớn (tối đa %d MB), hãy nén/chia nhỏ rồi nhập lại", maxBytes>>20)
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("file trống, không có nội dung để nhập")
	}
	return data, filepath.Base(header.Filename), nil
}

func registerV06Import(mux *http.ServeMux) {
	// Trạng thái nhập ảnh: đã có Gemini key chưa (không trả key).
	mux.HandleFunc("/api/v06/import/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Chỉ dùng GET cho trạng thái nhập sớ cũ.", 405)
			return
		}
		storeMu.Lock()
		cfg := loadStore().AI
		storeMu.Unlock()
		writeJSON(w, map[string]any{
			"ok":                true,
			"gemini_configured": strings.TrimSpace(cfg.GeminiAPIKey) != "",
			"gemini_model":      cfg.geminiModel(),
			"max_docx_mb":       v06ImportMaxDocxBytes >> 20,
			"max_text_mb":       v06ImportMaxTextBytes >> 20,
			"max_image_mb":      v06ImportMaxImageBytes >> 20,
			"note": "Nhập Word/văn bản dùng offline. Nhập ảnh gửi ảnh tới Google Gemini " +
				"bằng API key của bạn để chép lại chữ; ảnh không lưu trong phần mềm. " +
				"Mọi mẫu nhập là bản nháp chờ duyệt, lớp Hán/phiên âm cần bổ sung.",
		})
	})

	// Nhập văn bản thuần dán trực tiếp.
	mux.HandleFunc("/api/v06/import/text", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để nhập văn bản.", 405)
			return
		}
		var in struct {
			Ten     string `json:"ten"`
			Nhom    string `json:"nhom"`
			SuKien  string `json:"su_kien"`
			Text    string `json:"text"`
			Preview bool   `json:"preview"`
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, v06ImportMaxTextBytes+(64<<10)))
		if err != nil {
			http.Error(w, "Văn bản quá dài (tối đa 2 MB), hãy tách thành nhiều mẫu nhỏ.", 400)
			return
		}
		if err := json.Unmarshal(body, &in); err != nil {
			http.Error(w, "Dữ liệu nhập không đúng định dạng JSON.", 400)
			return
		}
		if strings.TrimSpace(in.Text) == "" {
			http.Error(w, "Chưa có văn bản để nhập. Hãy dán nội dung sớ cũ vào ô văn bản.", 400)
			return
		}
		meta := v06ImportMeta{Ten: in.Ten, Nhom: in.Nhom, SuKien: in.SuKien,
			Nguon: "Nhập từ văn bản dán trực tiếp", Preview: in.Preview}
		tpl, warnings, err := v06SaveImportedTemplate(v06SplitParagraphs(in.Text), meta)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		v06ImportResponse(w, tpl, warnings, in.Preview)
	})

	// Nhập file .docx hoặc .txt/.md.
	mux.HandleFunc("/api/v06/import/file", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để nhập file.", 405)
			return
		}
		data, filename, err := v06ReadUpload(w, r, v06ImportMaxDocxBytes)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		meta := v06ImportMetaFromForm(r)
		ext := strings.ToLower(path.Ext(filename))
		var paragraphs []string
		switch ext {
		case ".docx":
			paragraphs, err = v06DocxParagraphs(data)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			meta.Nguon = "Nhập từ file Word \"" + filename + "\""
		case ".txt", ".md", ".text":
			if int64(len(data)) > v06ImportMaxTextBytes {
				http.Error(w, "File văn bản quá lớn (tối đa 2 MB), hãy tách thành nhiều mẫu nhỏ.", 400)
				return
			}
			if !utf8.Valid(data) {
				http.Error(w, "File văn bản không phải UTF-8 nên chữ tiếng Việt có thể hỏng. "+
					"Hãy mở bằng Notepad/Word, lưu lại dạng UTF-8 (hoặc .docx) rồi nhập lại.", 400)
				return
			}
			paragraphs = v06SplitParagraphs(string(data))
			meta.Nguon = "Nhập từ file văn bản \"" + filename + "\""
		case ".doc":
			http.Error(w, "File .doc (Word cũ) chưa nhập trực tiếp được. Hãy mở bằng Word, "+
				"lưu lại dạng .docx rồi nhập lại.", 400)
			return
		case ".pdf":
			http.Error(w, "File PDF chưa nhập trực tiếp được. Hãy sao chép chữ trong PDF dán vào ô văn bản, "+
				"hoặc chụp ảnh từng trang và dùng nhập ảnh qua Gemini.", 400)
			return
		case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic", ".heif":
			http.Error(w, "Đây là file ảnh: hãy dùng mục nhập ảnh sớ cũ (Gemini đọc ảnh) thay vì nhập file.", 400)
			return
		default:
			http.Error(w, "Định dạng file chưa hỗ trợ. Hãy nhập file .docx, .txt hoặc .md; "+
				"ảnh sớ cũ dùng mục nhập ảnh.", 400)
			return
		}
		if meta.Ten == "" {
			meta.Ten = strings.TrimSuffix(filename, path.Ext(filename))
		}
		tpl, warnings, err := v06SaveImportedTemplate(paragraphs, meta)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		v06ImportResponse(w, tpl, warnings, meta.Preview)
	})

	// Nhập ảnh sớ cũ qua Gemini thị giác.
	mux.HandleFunc("/api/v06/import/image", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để nhập ảnh.", 405)
			return
		}
		storeMu.Lock()
		cfg := loadStore().AI
		storeMu.Unlock()
		if strings.TrimSpace(cfg.GeminiAPIKey) == "" {
			http.Error(w, "Chưa cấu hình Gemini API key nên chưa đọc được ảnh sớ cũ. "+
				"Hãy dán Gemini API key của bạn trong mục Trợ lý AI (lấy key miễn phí tại "+
				"https://aistudio.google.com/apikey) rồi thử lại; nhập file Word/văn bản vẫn dùng được không cần AI.", 400)
			return
		}
		data, filename, err := v06ReadUpload(w, r, v06ImportMaxImageBytes)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		mime, ok := v06DetectImageMIME(data)
		if !ok {
			http.Error(w, "File không phải ảnh Gemini đọc được. Hãy dùng ảnh JPG, PNG, WEBP, GIF hoặc HEIC chụp rõ chữ.", 400)
			return
		}
		text, err := v06CallGeminiVision(cfg, mime, data)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		if strings.TrimSpace(text) == "KHONG_DOC_DUOC" {
			http.Error(w, "Gemini không đọc được chữ nào trong ảnh này. Hãy chụp lại gần hơn, đủ sáng, "+
				"thẳng trang giấy, hoặc nhập bằng văn bản.", 422)
			return
		}
		meta := v06ImportMetaFromForm(r)
		meta.Nguon = "Nhập từ ảnh \"" + filename + "\" chép lại bằng Gemini (" + cfg.geminiModel() +
			"); bản chép tự động có thể sai chữ, bắt buộc đối chiếu ảnh gốc"
		if meta.Ten == "" {
			meta.Ten = "Sớ cũ từ ảnh " + strings.TrimSuffix(filename, path.Ext(filename))
		}
		tpl, warnings, err := v06SaveImportedTemplate(v06SplitParagraphs(text), meta)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		warnings = append([]string{
			"Văn bản do Gemini chép từ ảnh có thể sai chữ, thiếu dòng hoặc nhầm Hán tự — hãy đối chiếu từng đoạn với ảnh gốc trước khi duyệt.",
		}, warnings...)
		v06ImportResponse(w, tpl, warnings, meta.Preview)
	})
}
