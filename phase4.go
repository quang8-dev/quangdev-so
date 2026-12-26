package main

// Giai đoạn 4 (v0.4): sách Văn khấn cổ truyền cá nhân hoá, trợ lý AI +
// hướng dẫn offline, điểm du lịch tâm linh Bắc — Trung — Nam.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	ID        string         `json:"id"`
	Ten       string         `json:"ten"`
	Nhom      string         `json:"nhom"`
	Dip       string         `json:"dip"`
	Nguon     string         `json:"nguon"`
	TrangThai string         `json:"trang_thai"`
	Truong    []VanKhanField `json:"truong"`
	Doan      []string       `json:"doan"`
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
		"thanh_vien": "toàn thể gia quyến",
		"ngay_am":    strings.ToLower(ngayAm[:1]) + ngayAm[1:],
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

// AISettings: cấu hình AI tương thích OpenAI. API key chỉ lưu trên máy
// này, không trả qua API trạng thái, không ghi log, không vào sao lưu
// (/api/store không trao đổi trường này).
type AISettings struct {
	BaseURL string `json:"base_url,omitempty"`
	Model   string `json:"model,omitempty"`
	APIKey  string `json:"api_key,omitempty"`
}

func (a AISettings) configured() bool {
	return strings.TrimSpace(a.BaseURL) != "" &&
		strings.TrimSpace(a.Model) != "" &&
		strings.TrimSpace(a.APIKey) != ""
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

// callAI gọi dịch vụ tương thích OpenAI. Chỉ gửi đoạn nội dung người
// dùng chọn; lỗi trả về đã loại API key.
func callAI(cfg AISettings, kind, text, direction string) (string, error) {
	if !cfg.configured() {
		return "", fmt.Errorf("Chưa cấu hình AI. Hãy nhập địa chỉ dịch vụ, tên model và API key của bạn trong mục Trợ lý AI; phần hướng dẫn offline vẫn dùng đầy đủ không cần AI.")
	}
	system, user, err := aiPrompt(kind, text, direction)
	if err != nil {
		return "", err
	}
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
			"configured": cfg.configured(),
			"base_url":   cfg.BaseURL,
			"model":      cfg.Model,
			"note":       "API key chỉ lưu trên máy này, không hiện lại và không nằm trong file sao lưu.",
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
		store.AI = in
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "configured": store.AI.configured()})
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
			"version": "0.4",
		})
	})
}
