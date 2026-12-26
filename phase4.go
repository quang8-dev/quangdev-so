package main

// Giai đoạn 4 (v0.4): sách Văn khấn cổ truyền cá nhân hoá, trợ lý AI +
// hướng dẫn offline, điểm du lịch tâm linh Bắc — Trung — Nam.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

//go:embed data/vankhan.json
var vanKhanJSON []byte

//go:embed data/places.json
var placesJSON []byte

//go:embed data/guide.json
var guideJSON []byte

// ---------- Sách văn khấn cá nhân hoá ----------

type VanKhanField struct {
	Khoa    string `json:"khoa"`
	Nhan    string `json:"nhan"`
	BatBuoc bool   `json:"bat_buoc"`
}

type VanKhan struct {
	ID          string         `json:"id"`
	Ten         string         `json:"ten"`
	Nhom        string         `json:"nhom"`
	Dip         string         `json:"dip"`
	Nguon       string         `json:"nguon"`
	TrangThai   string         `json:"trang_thai"`
	NguoiDuyet  string         `json:"nguoi_duyet,omitempty"`
	NgayDuyet   string         `json:"ngay_duyet,omitempty"`
	GhiChuDuyet string         `json:"ghi_chu_duyet,omitempty"`
	Truong      []VanKhanField `json:"truong"`
	Doan        []string       `json:"doan"`
}

var vanKhans []VanKhan

type Place struct {
	ID        string `json:"id"`
	Ten       string `json:"ten"`
	Mien      string `json:"mien"` // bac | trung | nam
	Tinh      string `json:"tinh"`
	GioiThieu string `json:"gioi_thieu"`
	DienTich  string `json:"dien_tich"`
	DanhNhan  string `json:"danh_nhan"`
	LeHoi     string `json:"le_hoi"`
	GoiYSo    string `json:"goi_y_so"` // mã mẫu sớ gợi ý
	CauNguyen string `json:"cau_nguyen"`
	LuuY      string `json:"luu_y"`
}

var places []Place

type GuideTopic struct {
	ID      string `json:"id"`
	Ten     string `json:"ten"`
	NoiDung string `json:"noi_dung"`
}

var guideTopics []GuideTopic

func init() {
	_ = json.Unmarshal(vanKhanJSON, &vanKhans)
	_ = json.Unmarshal(placesJSON, &places)
	_ = json.Unmarshal(guideJSON, &guideTopics)
}

func findVanKhan(id string) *VanKhan {
	for i := range vanKhans {
		if vanKhans[i].ID == id {
			return &vanKhans[i]
		}
	}
	return nil
}

// BookChapter: một bài văn khấn đã điền sẵn thông tin gia chủ.
type BookChapter struct {
	VanKhanID string   `json:"vankhan_id"`
	Ten       string   `json:"ten"`
	Dip       string   `json:"dip"`
	Trang     int      `json:"trang"` // trang bắt đầu dự kiến trong sách
	Doan      []string `json:"doan"`
}

type BookResp struct {
	TieuDe   string        `json:"tieu_de"`
	GiaChu   string        `json:"gia_chu"`
	DiaChi   string        `json:"dia_chi"`
	NgayIn   string        `json:"ngay_in"`
	MucLuc   []BookChapter `json:"muc_luc"`
	Chapters []BookChapter `json:"chapters"`
	Missing  []string      `json:"missing"`
}

// buildBook điền thông tin gia chủ vào mọi chỗ trống của các bài đã chọn.
// Trường bắt buộc còn thiếu được liệt kê trong Missing để cảnh báo trước
// khi in; trường không bắt buộc để trống thì thay bằng cách gọi chung,
// sách in ra không còn chỗ "...." phải điền tay.
func buildBook(household map[string]string, ids []string, printDate string) BookResp {
	resp := BookResp{
		TieuDe:  "Văn Khấn Cổ Truyền Việt Nam",
		GiaChu:  strings.TrimSpace(household["ho_ten"]),
		DiaChi:  strings.TrimSpace(household["dia_chi"]),
		Missing: []string{},
	}
	comp := compute(map[string]string{"ngay_cung": printDate})
	ngayAm := comp.NgayAm
	if ngayAm == "" {
		ngayAm = "ngày lành tháng tốt"
	}
	resp.NgayIn = ngayAm
	namCanChi := comp.CanChiNam
	if namCanChi == "" {
		namCanChi = "năm nay"
	}
	defaults := map[string]string{
		"thanh_vien":  "toàn thể gia quyến",
		"ngay_am":     strings.ToLower(ngayAm[:1]) + ngayAm[1:],
		"nam_can_chi": namCanChi,
	}
	missingSeen := map[string]bool{}
	// Trang 1: bìa, trang 2: mục lục, mỗi bài bắt đầu một trang mới;
	// bài dài ước lượng thêm trang theo độ dài để mục lục gần đúng.
	page := 3
	for _, id := range ids {
		vk := findVanKhan(id)
		if vk == nil {
			continue
		}
		for _, f := range vk.Truong {
			if f.BatBuoc && strings.TrimSpace(household[f.Khoa]) == "" && !missingSeen[f.Nhan] {
				missingSeen[f.Nhan] = true
				resp.Missing = append(resp.Missing, f.Nhan)
			}
		}
		ch := BookChapter{VanKhanID: vk.ID, Ten: vk.Ten, Dip: vk.Dip, Trang: page}
		chars := 0
		for _, d := range vk.Doan {
			filled := placeholderRe.ReplaceAllStringFunc(d, func(ph string) string {
				key := placeholderRe.FindStringSubmatch(ph)[1]
				if v := strings.TrimSpace(household[key]); v != "" {
					return v
				}
				if v, ok := defaults[key]; ok {
					return v
				}
				// Thiếu trường bắt buộc: giữ nhãn rõ ràng để người dùng
				// thấy chỗ cần bổ sung; Missing đã cảnh báo và chặn in.
				for _, f := range vk.Truong {
					if f.Khoa == key {
						return "⟦chưa điền: " + f.Nhan + "⟧"
					}
				}
				return "⟦chưa điền⟧"
			})
			ch.Doan = append(ch.Doan, filled)
			chars += len([]rune(filled))
		}
		pages := 1 + chars/2200
		page += pages
		resp.Chapters = append(resp.Chapters, ch)
		resp.MucLuc = append(resp.MucLuc, BookChapter{
			VanKhanID: ch.VanKhanID, Ten: ch.Ten, Dip: ch.Dip, Trang: ch.Trang,
		})
	}
	sort.Strings(resp.Missing)
	return resp
}

// ---------- Điểm du lịch tâm linh ----------

func filterPlaces(mien, q string) []Place {
	q = normalize(strings.TrimSpace(q))
	out := []Place{}
	for _, p := range places {
		if mien != "" && p.Mien != mien {
			continue
		}
		if q != "" && !strings.Contains(normalize(p.Ten+" "+p.Tinh+" "+p.DanhNhan+" "+p.GioiThieu), q) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// ---------- Trợ lý AI (online tuỳ chọn, mẫu QuangDev Lab) ----------

// AISettings: cấu hình AI. Nhà cung cấp mặc định từ v0.4.4 là Google
// Gemini (người dùng chỉ dán API key của họ, không phải điền địa chỉ
// dịch vụ); vẫn giữ lựa chọn tương thích OpenAI cũ. API key chỉ lưu
// trên máy này, không trả qua API trạng thái, không ghi log, không vào
// sao lưu (/api/store không trao đổi trường này). Phần mềm không nhúng
// sẵn API key của bất kỳ ai.
type AISettings struct {
	Provider string `json:"provider,omitempty"` // gemini | openai
	// Gemini
	GeminiModel  string `json:"gemini_model,omitempty"`
	GeminiAPIKey string `json:"gemini_api_key,omitempty"`
	// Tương thích OpenAI (cấu hình cũ v0.4.3 trở về trước chỉ có 3 trường này)
	BaseURL string `json:"base_url,omitempty"`
	Model   string `json:"model,omitempty"`
	APIKey  string `json:"api_key,omitempty"`
}

const (
	aiProviderGemini   = "gemini"
	aiProviderOpenAI   = "openai"
	defaultGeminiModel = "gemini-2.5-flash"
)

// geminiBaseURL là địa chỉ Gemini API chính thức. Biến này chỉ để test
// thay bằng máy chủ giả lập; giao diện không cho sửa.
var geminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// provider trả nhà cung cấp đang dùng. Cấu hình cũ (chưa có trường
// provider nhưng đã có địa chỉ dịch vụ OpenAI) giữ nguyên OpenAI để
// không mất cấu hình; máy chưa cấu hình gì thì mặc định Gemini.
func (a AISettings) provider() string {
	switch strings.ToLower(strings.TrimSpace(a.Provider)) {
	case aiProviderOpenAI:
		return aiProviderOpenAI
	case aiProviderGemini:
		return aiProviderGemini
	}
	if strings.TrimSpace(a.BaseURL) != "" {
		return aiProviderOpenAI
	}
	return aiProviderGemini
}

func (a AISettings) geminiModel() string {
	if m := strings.TrimSpace(a.GeminiModel); m != "" {
		return strings.TrimPrefix(m, "models/")
	}
	return defaultGeminiModel
}

func (a AISettings) configured() bool {
	if a.provider() == aiProviderGemini {
		return strings.TrimSpace(a.GeminiAPIKey) != ""
	}
	return strings.TrimSpace(a.BaseURL) != "" &&
		strings.TrimSpace(a.Model) != "" &&
		strings.TrimSpace(a.APIKey) != ""
}

// activeKey trả khóa của nhà cung cấp đang dùng, để loại khóa khỏi lỗi.
func (a AISettings) activeKey() string {
	if a.provider() == aiProviderGemini {
		return a.GeminiAPIKey
	}
	return a.APIKey
}

// aiPrompt dựng lời nhắc theo loại yêu cầu. Mọi kết quả đều là gợi ý,
// người dùng duyệt trước khi đưa vào sớ; AI không thay văn mẫu chuẩn.
func aiPrompt(kind, text, direction string) (system, user string, err error) {
	system = "Bạn là trợ lý ngôn ngữ cho phần mềm viết sớ song ngữ Hán–Việt QuangDev Sớ. " +
		"Trả lời bằng tiếng Việt, rõ ràng, tôn trọng tín ngưỡng. Mọi nội dung bạn đưa ra chỉ là gợi ý tham khảo, " +
		"người dùng sẽ kiểm tra và duyệt trước khi dùng; không khẳng định nội dung là văn mẫu chuẩn đã được duyệt. " +
		"Không bịa nguồn: nếu không chắc về nguồn gốc một mẫu văn, hãy nói rõ là chưa chắc."
	switch kind {
	case "explain":
		user = "Hãy giải thích đoạn sớ/văn khấn sau cho người dùng phổ thông: nghĩa từng ý chính, thuật ngữ khó, dùng trong dịp nào.\n\n" + text
	case "translate":
		if direction == "han-vi" {
			user = "Hãy dịch đoạn Hán văn sau sang tiếng Việt (kèm phiên âm Hán Việt nếu phù hợp), ghi rõ đây là bản dịch gợi ý cần người dùng duyệt:\n\n" + text
		} else {
			user = "Hãy gợi ý bản Hán tự (phồn thể) và phiên âm Hán Việt cho câu tiếng Việt sau, ghi rõ đây là gợi ý dịch cần người dùng duyệt trước khi đưa vào sớ:\n\n" + text
		}
	case "suggest_wish":
		user = "Hãy gợi ý 3 câu nguyện vọng ngắn, trang trọng cho dịp sau, mỗi câu kèm bản Hán tự phồn thể và phiên âm Hán Việt. Ghi rõ là gợi ý để người dùng chọn và duyệt:\n\n" + text
	case "reference":
		user = "Người dùng muốn tham khảo mẫu văn khấn/văn sớ trên mạng cho dịp sau. Bạn không truy cập web trực tiếp trong cuộc gọi này: " +
			"hãy giới thiệu cấu trúc thường gặp, những nguồn sách/trang uy tín người dùng có thể tự tra cứu (tên nguồn cụ thể nếu biết chắc, không bịa đường dẫn), " +
			"và lưu ý mẫu trên mạng có nhiều dị bản, không đảm bảo chuẩn, cần đối chiếu và được thầy duyệt trước khi dùng.\n\nDịp cần tham khảo: " + text
	default:
		return "", "", fmt.Errorf("loại yêu cầu AI không hợp lệ")
	}
	if strings.TrimSpace(text) == "" {
		return "", "", fmt.Errorf("chưa có nội dung để hỏi AI")
	}
	return system, user, nil
}

// callAI gọi nhà cung cấp AI đang cấu hình (Gemini mặc định, hoặc
// tương thích OpenAI). Chỉ gửi đoạn nội dung người dùng chọn; lỗi trả
// về đã loại API key.
func callAI(cfg AISettings, kind, text, direction string) (string, error) {
	if !cfg.configured() {
		if cfg.provider() == aiProviderGemini {
			return "", fmt.Errorf("Chưa cấu hình Gemini. Hãy dán Gemini API key của bạn trong mục Trợ lý AI (lấy key miễn phí tại Google AI Studio: https://aistudio.google.com/apikey); phần hướng dẫn offline vẫn dùng đầy đủ không cần AI.")
		}
		return "", fmt.Errorf("Chưa cấu hình AI. Hãy nhập địa chỉ dịch vụ, tên model và API key của bạn trong mục Trợ lý AI; phần hướng dẫn offline vẫn dùng đầy đủ không cần AI.")
	}
	system, user, err := aiPrompt(kind, text, direction)
	if err != nil {
		return "", err
	}
	if cfg.provider() == aiProviderGemini {
		return callGemini(cfg, system, user)
	}
	return callOpenAICompatible(cfg, system, user)
}

// callGemini gọi Gemini API chính thức: POST
// {geminiBaseURL}/models/{model}:generateContent, khóa gửi qua header
// x-goog-api-key (không nằm trong địa chỉ URL nên không lọt vào log).
func callGemini(cfg AISettings, system, user string) (string, error) {
	model := cfg.geminiModel()
	payload, _ := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": system}},
		},
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": user}}},
		},
	})
	endpoint := strings.TrimSuffix(geminiBaseURL, "/") + "/models/" +
		url.PathEscape(model) + ":generateContent"
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(string(payload)))
	if err != nil {
		return "", fmt.Errorf("tên model Gemini không hợp lệ")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", strings.TrimSpace(cfg.GeminiAPIKey))
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("không gọi được Gemini (kiểm tra mạng Internet): %s",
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
		return "", fmt.Errorf("Gemini đã chặn nội dung này (lý do: %s). Hãy rút ngắn hoặc diễn đạt lại đoạn cần hỏi.",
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

// geminiError dịch lỗi của Google sang tiếng Việt dễ hiểu, đã loại key.
func geminiError(status int, body []byte, key, model string) error {
	var e struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	msg := scrubKey(strings.TrimSpace(e.Error.Message), key)
	detail := ""
	if msg != "" {
		detail = " (" + truncate(msg, 200) + ")"
	}
	switch {
	case status == 400 && (strings.Contains(msg, "API key not valid") ||
		strings.Contains(msg, "API_KEY_INVALID")):
		return fmt.Errorf("Gemini API key không đúng. Hãy kiểm tra lại key đã dán (lấy tại https://aistudio.google.com/apikey), không thừa khoảng trắng%s", detail)
	case status == 400:
		return fmt.Errorf("Gemini từ chối yêu cầu%s", detail)
	case status == 401 || status == 403:
		return fmt.Errorf("Gemini không chấp nhận API key này (key sai, đã bị thu hồi, hoặc chưa bật quyền dùng Gemini API). Hãy tạo key mới tại Google AI Studio rồi dán lại%s", detail)
	case status == 404:
		return fmt.Errorf("Không tìm thấy model Gemini %q. Hãy bấm \"Tải danh sách model\" để chọn model khả dụng với key của bạn%s", model, detail)
	case status == 429:
		return fmt.Errorf("Gemini báo hết hạn mức (quota) của API key. Hãy chờ ít phút rồi thử lại, hoặc kiểm tra hạn mức tại Google AI Studio%s", detail)
	case status >= 500:
		return fmt.Errorf("Máy chủ Gemini đang lỗi (%d), hãy thử lại sau ít phút%s", status, detail)
	default:
		return fmt.Errorf("Gemini trả lỗi %d%s", status, detail)
	}
}

// listGeminiModels tải danh sách model dùng được với API key đã nhập,
// chỉ lấy model hỗ trợ generateContent.
func listGeminiModels(apiKey string) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("Chưa có Gemini API key. Hãy dán key của bạn rồi thử lại.")
	}
	endpoint := strings.TrimSuffix(geminiBaseURL, "/") + "/models?pageSize=200"
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("địa chỉ Gemini API không hợp lệ")
	}
	req.Header.Set("x-goog-api-key", apiKey)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không gọi được Gemini (kiểm tra mạng Internet): %s",
			scrubKey(err.Error(), apiKey))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != 200 {
		return nil, geminiError(resp.StatusCode, body, apiKey, "")
	}
	var out struct {
		Models []struct {
			Name                       string   `json:"name"`
			SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("Gemini trả danh sách model không đúng định dạng")
	}
	models := []string{}
	for _, m := range out.Models {
		for _, method := range m.SupportedGenerationMethods {
			if method == "generateContent" {
				models = append(models, strings.TrimPrefix(m.Name, "models/"))
				break
			}
		}
	}
	sort.Strings(models)
	return models, nil
}

// testAIConnection kiểm tra cấu hình AI (bản nháp người dùng đang nhập,
// khóa để trống = dùng khóa đã lưu). Gemini: tải danh sách model bằng
// chính key đó. Tương thích OpenAI: gọi GET {base}/models.
func testAIConnection(cfg AISettings) (models []string, err error) {
	if cfg.provider() == aiProviderGemini {
		return listGeminiModels(cfg.GeminiAPIKey)
	}
	if !cfg.configured() {
		return nil, fmt.Errorf("Chưa đủ cấu hình AI tương thích OpenAI (địa chỉ dịch vụ, model, API key).")
	}
	base := strings.TrimSuffix(strings.TrimSpace(cfg.BaseURL), "/")
	req, err := http.NewRequest(http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("địa chỉ dịch vụ AI không hợp lệ")
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không gọi được dịch vụ AI: %s", scrubKey(err.Error(), cfg.APIKey))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("dịch vụ AI trả lỗi %s: %s", resp.Status,
			scrubKey(truncate(string(body), 300), cfg.APIKey))
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &out)
	for _, d := range out.Data {
		if d.ID != "" {
			models = append(models, d.ID)
		}
	}
	sort.Strings(models)
	return models, nil
}

func callOpenAICompatible(cfg AISettings, system, user string) (string, error) {
	base := strings.TrimSuffix(strings.TrimSpace(cfg.BaseURL), "/")
	payload, _ := json.Marshal(map[string]any{
		"model": cfg.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	})
	req, err := http.NewRequest(http.MethodPost, base+"/chat/completions", strings.NewReader(string(payload)))
	if err != nil {
		return "", fmt.Errorf("địa chỉ dịch vụ AI không hợp lệ")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("không gọi được dịch vụ AI: %s", scrubKey(err.Error(), cfg.APIKey))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("dịch vụ AI trả lỗi %s: %s", resp.Status, scrubKey(truncate(string(body), 300), cfg.APIKey))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &out); err != nil || len(out.Choices) == 0 {
		return "", fmt.Errorf("dịch vụ AI trả dữ liệu không đúng định dạng")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

func scrubKey(s, key string) string {
	if key == "" {
		return s
	}
	return strings.ReplaceAll(s, key, "***")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ---------- API giai đoạn 4 ----------

func registerPhase4(mux *http.ServeMux) {
	// Thư viện văn khấn (không kèm nội dung đoạn ở danh sách? Gửi đủ để
	// giao diện hiện nguồn/trạng thái; nội dung dùng khi dựng sách).
	mux.HandleFunc("/api/vankhan", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"vankhan": vanKhans})
	})

	// Dựng sách cá nhân hoá: điền gia chủ, mục lục, cảnh báo thiếu trường.
	// In sách mới là viết nội dung mới nên chịu khóa bản quyền như viết sớ.
	mux.HandleFunc("/api/book/render", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Household map[string]string `json:"household"`
			IDs       []string          `json:"ids"`
			PrintDate string            `json:"print_date"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if len(in.IDs) == 0 {
			http.Error(w, "Hãy chọn ít nhất một bài văn khấn để đưa vào sách.", 400)
			return
		}
		if in.PrintDate == "" {
			in.PrintDate = time.Now().Format("2006-01-02")
		}
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		if err := requireWrite(store, false, time.Now()); err != nil {
			http.Error(w, err.Error(), 423)
			return
		}
		writeJSON(w, buildBook(in.Household, in.IDs, in.PrintDate))
	})

	// Điểm du lịch tâm linh: lọc miền + tìm kiếm không dấu.
	mux.HandleFunc("/api/places", func(w http.ResponseWriter, r *http.Request) {
		mien := r.URL.Query().Get("mien")
		q := r.URL.Query().Get("q")
		list := filterPlaces(mien, q)
		counts := map[string]int{"bac": 0, "trung": 0, "nam": 0}
		for _, p := range places {
			counts[p.Mien]++
		}
		writeJSON(w, map[string]any{"places": list, "counts": counts})
	})

	// Hướng dẫn sử dụng + thuật ngữ, dùng offline.
	mux.HandleFunc("/api/guide", func(w http.ResponseWriter, r *http.Request) {
		q := normalize(strings.TrimSpace(r.URL.Query().Get("q")))
		out := []GuideTopic{}
		for _, g := range guideTopics {
			if q == "" || strings.Contains(normalize(g.Ten+" "+g.NoiDung), q) {
				out = append(out, g)
			}
		}
		writeJSON(w, map[string]any{"guide": out})
	})

	// Trạng thái AI: không bao giờ trả API key.
	mux.HandleFunc("/api/ai/status", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		cfg := loadStore().AI
		storeMu.Unlock()
		writeJSON(w, map[string]any{
			"provider":       cfg.provider(),
			"configured":     cfg.configured(),
			"gemini_model":   cfg.geminiModel(),
			"default_model":  defaultGeminiModel,
			"has_gemini_key": strings.TrimSpace(cfg.GeminiAPIKey) != "",
			"base_url":       cfg.BaseURL,
			"model":          cfg.Model,
			"has_api_key":    strings.TrimSpace(cfg.APIKey) != "",
			"note":           "API key chỉ lưu trên máy này, không hiện lại và không nằm trong file sao lưu.",
		})
	})

	// Lưu cấu hình AI. Để trống API key khi sửa = giữ key cũ.
	mux.HandleFunc("/api/ai/settings", func(w http.ResponseWriter, r *http.Request) {
		var in AISettings
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if strings.TrimSpace(in.APIKey) == "" {
			in.APIKey = store.AI.APIKey
		}
		if strings.TrimSpace(in.GeminiAPIKey) == "" {
			in.GeminiAPIKey = store.AI.GeminiAPIKey
		}
		if in.provider() == aiProviderGemini && strings.TrimSpace(in.GeminiModel) == "" {
			in.GeminiModel = defaultGeminiModel
		}
		store.AI = in
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "configured": store.AI.configured()})
	})

	// Kiểm tra kết nối / tải danh sách model bằng cấu hình đang nhập
	// (khóa để trống = dùng khóa đã lưu). Không lưu gì ở bước này.
	mux.HandleFunc("/api/ai/test", func(w http.ResponseWriter, r *http.Request) {
		var in AISettings
		_ = json.NewDecoder(r.Body).Decode(&in)
		storeMu.Lock()
		saved := loadStore().AI
		storeMu.Unlock()
		if strings.TrimSpace(in.GeminiAPIKey) == "" {
			in.GeminiAPIKey = saved.GeminiAPIKey
		}
		if strings.TrimSpace(in.APIKey) == "" {
			in.APIKey = saved.APIKey
		}
		if strings.TrimSpace(in.BaseURL) == "" {
			in.BaseURL = saved.BaseURL
		}
		if strings.TrimSpace(in.Model) == "" {
			in.Model = saved.Model
		}
		models, err := testAIConnection(in)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		writeJSON(w, map[string]any{
			"ok": true, "provider": in.provider(), "models": models,
			"message": "Kết nối AI thành công.",
		})
	})

	// Hỏi AI: chỉ khi người dùng chủ động bấm; chỉ gửi nội dung đã chọn.
	mux.HandleFunc("/api/ai/ask", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind      string `json:"kind"`
			Text      string `json:"text"`
			Direction string `json:"direction"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if len([]rune(in.Text)) > 6000 {
			http.Error(w, "Nội dung gửi AI quá dài, hãy chọn đoạn ngắn hơn.", 400)
			return
		}
		storeMu.Lock()
		cfg := loadStore().AI
		storeMu.Unlock()
		answer, err := callAI(cfg, in.Kind, in.Text, in.Direction)
		if err != nil {
			code := 502
			if !cfg.configured() {
				code = 400
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]any{
			"ok":     true,
			"answer": answer,
			"note":   "Kết quả AI là gợi ý tham khảo — hãy kiểm tra và duyệt trước khi đưa vào sớ; không thay thế văn mẫu đã được thầy duyệt.",
		})
	})

	// Số lượng tổng quan cho giao diện/báo cáo.
	mux.HandleFunc("/api/phase4/summary", func(w http.ResponseWriter, r *http.Request) {
		counts := map[string]int{}
		for _, p := range places {
			counts[p.Mien]++
		}
		writeJSON(w, map[string]any{
			"vankhan": len(vanKhans), "places": len(places),
			"places_by_region": counts, "guide_topics": len(guideTopics),
			"version": appVersion,
		})
	})
}
