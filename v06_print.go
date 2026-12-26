package main

// v0.6.0 — Hạng mục 8: in ấn chuyên nghiệp (nhóm D).
//
// Hồ sơ máy in (tên, lề bốn phía, độ lệch hiệu chỉnh, khổ giấy mặc định)
// lưu riêng ở v06-print.json trong dataDir, không đụng quangdev-so-data.json.
// In hàng loạt: API trả danh sách bản in (biến đã điền + kết quả render())
// để giao diện xếp trang rồi gọi hộp thoại in của trình duyệt / lưu PDF.
//
// GIỚI HẠN IN TỪ TRÌNH DUYỆT (nói rõ với người dùng):
//   - Phần mềm không điều khiển trực tiếp máy in: không chọn được máy in,
//     khay giấy, in hai mặt hay số bản từ phía phần mềm — các lựa chọn đó
//     nằm trong hộp thoại in của trình duyệt/hệ điều hành.
//   - Lề/độ lệch ở đây chỉ dịch nội dung trong trang bằng CSS (@page +
//     padding/transform). Trình duyệt có thể cộng thêm lề mặc định của nó
//     hoặc co giãn trang ("Fit to page"); cần đặt lề trình duyệt = None/
//     Minimum và tỉ lệ 100% thì số mm mới khớp trang in thử.
//   - Khổ giấy tuỳ chỉnh chỉ là gợi ý qua @page size; máy in không hỗ trợ
//     khổ đó sẽ tự thay bằng khổ gần nhất.
//   - Muốn PDF: chọn "Save as PDF" trong hộp thoại in.

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- helper dùng chung nhóm D (v06d*) ----------

func v06dErr(w http.ResponseWriter, code int, msg string) {
	http.Error(w, msg, code)
}

func v06dDecode(w http.ResponseWriter, r *http.Request, out any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 20<<20))
	if err := dec.Decode(out); err != nil {
		v06dErr(w, 400, "Dữ liệu gửi lên không đúng định dạng JSON: "+err.Error())
		return false
	}
	return true
}

// v06dAtomicWrite ghi file qua file tạm + rename để không hỏng dữ liệu
// nếu mất điện giữa chừng.
func v06dAtomicWrite(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func v06dClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---------- Hồ sơ máy in ----------

type V06PrintProfile struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"` // tên máy in / tên gợi nhớ, vd "Canon G3010 — giấy vàng"
	Paper          Paper   `json:"paper"`
	MarginTopMM    float64 `json:"margin_top_mm"`
	MarginRightMM  float64 `json:"margin_right_mm"`
	MarginBottomMM float64 `json:"margin_bottom_mm"`
	MarginLeftMM   float64 `json:"margin_left_mm"`
	// Offset: độ lệch hiệu chỉnh đo từ trang in thử. Dương = dịch nội dung
	// sang phải (X) / xuống dưới (Y) để bù máy in kéo giấy lệch.
	OffsetXMM float64 `json:"offset_x_mm"`
	OffsetYMM float64 `json:"offset_y_mm"`
	IsDefault bool    `json:"is_default,omitempty"`
	Note      string  `json:"note,omitempty"`
	CreatedAt int64   `json:"created_at,omitempty"`
	UpdatedAt int64   `json:"updated_at,omitempty"`
}

type v06PrintFile struct {
	Profiles  []V06PrintProfile `json:"profiles"`
	DefaultID string            `json:"default_id,omitempty"`
}

var v06PrintMu sync.Mutex

func v06PrintPath() string { return filepath.Join(dataDir, "v06-print.json") }

func v06LoadPrintFile() v06PrintFile {
	var f v06PrintFile
	if b, err := os.ReadFile(v06PrintPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if f.Profiles == nil {
		f.Profiles = []V06PrintProfile{}
	}
	return f
}

func v06SavePrintFile(f v06PrintFile) error {
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	return v06dAtomicWrite(v06PrintPath(), b)
}

// v06NormalizePrintProfile kẹp mọi số vào khoảng in được và kiểm tra tên.
func v06NormalizePrintProfile(p V06PrintProfile) (V06PrintProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, fmt.Errorf("hồ sơ in cần có tên (vd tên máy in)")
	}
	p.Paper = normalizePaper(p.Paper)
	p.MarginTopMM = v06dClamp(p.MarginTopMM, 0, 60)
	p.MarginRightMM = v06dClamp(p.MarginRightMM, 0, 60)
	p.MarginBottomMM = v06dClamp(p.MarginBottomMM, 0, 60)
	p.MarginLeftMM = v06dClamp(p.MarginLeftMM, 0, 60)
	p.OffsetXMM = v06dClamp(p.OffsetXMM, -25, 25)
	p.OffsetYMM = v06dClamp(p.OffsetYMM, -25, 25)
	// Lề hai phía cộng lại không được nuốt hết khổ giấy.
	if p.MarginLeftMM+p.MarginRightMM >= p.Paper.W-20 {
		return p, fmt.Errorf("lề trái + lề phải quá lớn so với chiều rộng giấy %.0fmm", p.Paper.W)
	}
	if p.MarginTopMM+p.MarginBottomMM >= p.Paper.H-20 {
		return p, fmt.Errorf("lề trên + lề dưới quá lớn so với chiều dài giấy %.0fmm", p.Paper.H)
	}
	return p, nil
}

func (f v06PrintFile) find(id string) *V06PrintProfile {
	for i := range f.Profiles {
		if f.Profiles[i].ID == id {
			return &f.Profiles[i]
		}
	}
	return nil
}

func (f v06PrintFile) defaultProfile() *V06PrintProfile {
	if p := f.find(f.DefaultID); p != nil {
		return p
	}
	for i := range f.Profiles {
		if f.Profiles[i].IsDefault {
			return &f.Profiles[i]
		}
	}
	if len(f.Profiles) > 0 {
		return &f.Profiles[0]
	}
	return nil
}

// v06BuiltinPrintProfile: dùng khi chưa tạo hồ sơ in nào (A4, lề 10mm).
func v06BuiltinPrintProfile() V06PrintProfile {
	return V06PrintProfile{
		ID: "mac-dinh", Name: "Mặc định (A4, lề 10mm)",
		Paper:       Paper{W: 210, H: 297},
		MarginTopMM: 10, MarginRightMM: 10, MarginBottomMM: 10, MarginLeftMM: 10,
		IsDefault: true,
	}
}

const v06PrintLimitsNote = "In qua hộp thoại của trình duyệt: phần mềm không chọn được máy in/khay giấy/in hai mặt/số bản. " +
	"Đặt lề trong hộp thoại in = None (hoặc Minimum) và tỉ lệ 100% (tắt 'Fit to page') thì lề/độ lệch mm mới khớp. " +
	"Muốn file PDF thì chọn 'Save as PDF' trong hộp thoại in."

// ---------- Trang in thử (thước + căn lề) ----------

// v06PrintTestPageHTML dựng trang HTML tự chứa: khung lề, thước mm hai cạnh,
// dấu góc, chữ thập tâm. In trang này, đo độ lệch thật rồi nhập Offset.
func v06PrintTestPageHTML(p V06PrintProfile) string {
	paper := normalizePaper(p.Paper)
	var ticks strings.Builder
	// Thước ngang (trên) và dọc (trái), vạch mỗi 10mm, số mỗi 50mm.
	for x := 0.0; x <= paper.W; x += 10 {
		h := 4.0
		if int(x)%50 == 0 {
			h = 8
		}
		fmt.Fprintf(&ticks, `<div style="position:absolute;left:%.1fmm;top:0;width:.3mm;height:%.1fmm;background:#000"></div>`, x, h)
		if int(x)%50 == 0 {
			fmt.Fprintf(&ticks, `<div style="position:absolute;left:%.1fmm;top:8.5mm;font-size:3mm;transform:translateX(-50%%)">%.0f</div>`, x, x)
		}
	}
	for y := 0.0; y <= paper.H; y += 10 {
		wd := 4.0
		if int(y)%50 == 0 {
			wd = 8
		}
		fmt.Fprintf(&ticks, `<div style="position:absolute;top:%.1fmm;left:0;height:.3mm;width:%.1fmm;background:#000"></div>`, y, wd)
		if int(y)%50 == 0 && y > 0 {
			fmt.Fprintf(&ticks, `<div style="position:absolute;top:%.1fmm;left:8.5mm;font-size:3mm;transform:translateY(-50%%)">%.0f</div>`, y, y)
		}
	}
	cx, cy := paper.W/2, paper.H/2
	return fmt.Sprintf(`<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8">
<title>Trang in thử — %s</title>
<style>
@page{size:%.1fmm %.1fmm;margin:0}
*{box-sizing:border-box}body{margin:0;font-family:"Segoe UI",sans-serif}
.sheet{position:relative;width:%.1fmm;height:%.1fmm;overflow:hidden;background:#fff}
.shift{position:absolute;inset:0;transform:translate(%.2fmm,%.2fmm)}
.frame{position:absolute;left:%.1fmm;top:%.1fmm;right:%.1fmm;bottom:%.1fmm;border:.4mm solid #7b1e1e}
.info{position:absolute;left:%.1fmm;top:%.1fmm;right:%.1fmm;padding:4mm;font-size:4mm;line-height:1.55}
@media screen{body{background:#eee;padding:12px}.sheet{margin:auto;box-shadow:0 2px 14px rgba(0,0,0,.25)}
.bar{max-width:760px;margin:0 auto 12px;background:#fff8e6;border:1px solid #e0c26a;border-radius:8px;padding:12px 16px}
button{font-size:16px;padding:9px 18px;border:0;border-radius:8px;background:#7b1e1e;color:#fff;cursor:pointer}}
@media print{.bar{display:none}}
</style></head><body>
<div class="bar"><b>Trang in thử căn lề</b> — hồ sơ: %s. Bấm In, trong hộp thoại in đặt
<b>lề = None/Minimum</b>, <b>tỉ lệ 100%%</b> (tắt Fit to page), đúng khổ giấy %.0f×%.0fmm.<br>
%s<br><button onclick="window.print()">In trang thử</button></div>
<div class="sheet"><div class="shift">%s
<div class="frame"></div>
<div style="position:absolute;left:%.1fmm;top:0;width:.3mm;height:%.1fmm;background:#c9a227"></div>
<div style="position:absolute;top:%.1fmm;left:0;height:.3mm;width:%.1fmm;background:#c9a227"></div>
<div class="info"><b>TRANG IN THỬ — QuangDev Sớ</b><br>
Hồ sơ in: %s · Khổ giấy %.0f×%.0fmm<br>
Lề: trên %.1f · phải %.1f · dưới %.1f · trái %.1f mm ·
Độ lệch hiệu chỉnh: X %+.1fmm, Y %+.1fmm<br><br>
Cách căn: khung đỏ là vùng nội dung. Dùng thước kẻ đo khoảng cách từ mép giấy
tới khung đỏ ở bốn phía. Nếu khung lệch sang trái a mm thì tăng độ lệch X thêm
a mm; lệch lên trên b mm thì tăng độ lệch Y thêm b mm (và ngược lại). Lưu lại
hồ sơ in rồi in thử lần nữa cho tới khi khớp. Đường vàng là tâm trang
(%.0f, %.0f mm), thước số ở mép trên/trái tính theo mm từ góc giấy.</div>
</div></div></body></html>`,
		html.EscapeString(p.Name), paper.W, paper.H, paper.W, paper.H,
		p.OffsetXMM, p.OffsetYMM,
		p.MarginLeftMM, p.MarginTopMM, p.MarginRightMM, p.MarginBottomMM,
		p.MarginLeftMM, p.MarginTopMM+14, p.MarginRightMM,
		html.EscapeString(p.Name), paper.W, paper.H, v06PrintLimitsNote,
		ticks.String(), cx, paper.H, cy, paper.W,
		html.EscapeString(p.Name), paper.W, paper.H,
		p.MarginTopMM, p.MarginRightMM, p.MarginBottomMM, p.MarginLeftMM,
		p.OffsetXMM, p.OffsetYMM, cx, cy)
}

// ---------- In nhiều bản / hàng loạt ----------

type v06BatchPrintReq struct {
	TemplateID string            `json:"template_id"`
	Values     map[string]string `json:"values"` // biến chung (ngày cúng, nơi cúng…)
	WishIDs    []string          `json:"wish_ids"`
	WishFree   string            `json:"wish_free"`
	Copies     int               `json:"copies"` // số bản cho mỗi hồ sơ, 1..50
	// Chọn hồ sơ gia chủ đã lưu theo một trong ba cách (ưu tiên theo thứ tự):
	Households       []map[string]any `json:"households"`        // hồ sơ giao diện đã chọn
	HouseholdIndexes []int            `json:"household_indexes"` // chỉ số trong store.Profiles
	HouseholdNames   []string         `json:"household_names"`   // theo ho_ten
	AllHouseholds    bool             `json:"all_households"`    // in mọi hồ sơ đã lưu
	PrintProfileID   string           `json:"print_profile_id"`  // hồ sơ máy in; rỗng = mặc định
}

type v06BatchPrintItem struct {
	Index         int               `json:"index"`
	HouseholdName string            `json:"household_name"`
	Copies        int               `json:"copies"`
	Values        map[string]string `json:"values"` // biến đã điền cho bản này
	Render        RenderResp        `json:"render"`
}

// v06HouseholdValues tách hồ sơ gia chủ (map tự do) thành biến chuỗi +
// lựa chọn chữ Hán đã lưu kèm hồ sơ.
func v06HouseholdValues(h map[string]any) (map[string]string, map[string]string) {
	values := map[string]string{}
	var choices map[string]string
	for k, v := range h {
		switch t := v.(type) {
		case string:
			values[k] = t
		case float64:
			values[k] = strings.TrimSuffix(fmt.Sprintf("%v", t), ".0")
		case map[string]any:
			if k == "han_choices" {
				choices = map[string]string{}
				for ck, cv := range t {
					if s, ok := cv.(string); ok {
						choices[ck] = s
					}
				}
			}
		}
	}
	return values, choices
}

// v06BuildBatchPrint là lõi thuần (test được): gộp biến chung + từng hồ sơ,
// render từng bản. Không có hồ sơ nào -> một bản từ Values (in nhiều bản).
func v06BuildBatchPrint(req v06BatchPrintReq, households []map[string]any, personalDict map[string]string) ([]v06BatchPrintItem, error) {
	if strings.TrimSpace(req.TemplateID) == "" {
		return nil, fmt.Errorf("chưa chọn mẫu sớ (template_id)")
	}
	if findTemplate(req.TemplateID) == nil {
		return nil, fmt.Errorf("không tìm thấy mẫu sớ %q", req.TemplateID)
	}
	copies := req.Copies
	if copies < 1 {
		copies = 1
	}
	if copies > 50 {
		copies = 50
	}
	if len(households) > 200 {
		return nil, fmt.Errorf("mỗi lượt in hàng loạt tối đa 200 hồ sơ (đang chọn %d)", len(households))
	}
	if len(households) == 0 {
		households = []map[string]any{{}}
	}
	items := make([]v06BatchPrintItem, 0, len(households))
	for i, h := range households {
		hv, choices := v06HouseholdValues(h)
		values := map[string]string{}
		for k, v := range req.Values {
			values[k] = v
		}
		for k, v := range hv { // biến của hồ sơ thắng biến chung
			if v != "" {
				values[k] = v
			}
		}
		resp := render(RenderReq{
			TemplateID: req.TemplateID, Values: values,
			WishIDs: req.WishIDs, WishFree: req.WishFree,
			HanChoices: choices, PersonalDict: personalDict,
		})
		items = append(items, v06BatchPrintItem{
			Index: i, HouseholdName: values["ho_ten"], Copies: copies,
			Values: values, Render: resp,
		})
	}
	return items, nil
}

// ---------- Đăng ký endpoint ----------

func registerV06Print(mux *http.ServeMux) {
	// Danh sách hồ sơ in.
	mux.HandleFunc("/api/v06/print/profiles", func(w http.ResponseWriter, r *http.Request) {
		v06PrintMu.Lock()
		defer v06PrintMu.Unlock()
		if r.Method == http.MethodPost { // tạo / cập nhật
			var p V06PrintProfile
			if !v06dDecode(w, r, &p) {
				return
			}
			p, err := v06NormalizePrintProfile(p)
			if err != nil {
				v06dErr(w, 400, err.Error())
				return
			}
			f := v06LoadPrintFile()
			now := time.Now().Unix()
			if p.ID == "" {
				p.ID = newID("IN")
				p.CreatedAt = now
			}
			p.UpdatedAt = now
			replaced := false
			for i := range f.Profiles {
				if f.Profiles[i].ID == p.ID {
					if p.CreatedAt == 0 {
						p.CreatedAt = f.Profiles[i].CreatedAt
					}
					f.Profiles[i] = p
					replaced = true
				}
			}
			if !replaced {
				f.Profiles = append(f.Profiles, p)
			}
			if p.IsDefault || f.DefaultID == "" {
				f.DefaultID = p.ID
				for i := range f.Profiles {
					f.Profiles[i].IsDefault = f.Profiles[i].ID == p.ID
				}
			}
			if err := v06SavePrintFile(f); err != nil {
				v06dErr(w, 500, "Không lưu được hồ sơ in: "+err.Error())
				return
			}
			writeJSON(w, map[string]any{"ok": true, "profile": p, "profiles": f.Profiles, "default_id": f.DefaultID})
			return
		}
		f := v06LoadPrintFile()
		sort.Slice(f.Profiles, func(i, j int) bool { return f.Profiles[i].Name < f.Profiles[j].Name })
		writeJSON(w, map[string]any{
			"profiles": f.Profiles, "default_id": f.DefaultID,
			"builtin": v06BuiltinPrintProfile(), "limits_note": v06PrintLimitsNote,
		})
	})

	mux.HandleFunc("/api/v06/print/profiles/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			ID string `json:"id"`
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		v06PrintMu.Lock()
		defer v06PrintMu.Unlock()
		f := v06LoadPrintFile()
		out := f.Profiles[:0]
		found := false
		for _, p := range f.Profiles {
			if p.ID == in.ID {
				found = true
				continue
			}
			out = append(out, p)
		}
		if !found {
			v06dErr(w, 404, "Không tìm thấy hồ sơ in")
			return
		}
		f.Profiles = out
		if f.DefaultID == in.ID {
			f.DefaultID = ""
			if len(f.Profiles) > 0 {
				f.DefaultID = f.Profiles[0].ID
				f.Profiles[0].IsDefault = true
			}
		}
		if err := v06SavePrintFile(f); err != nil {
			v06dErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "profiles": f.Profiles, "default_id": f.DefaultID})
	})

	mux.HandleFunc("/api/v06/print/profiles/default", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			ID string `json:"id"`
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		v06PrintMu.Lock()
		defer v06PrintMu.Unlock()
		f := v06LoadPrintFile()
		if f.find(in.ID) == nil {
			v06dErr(w, 404, "Không tìm thấy hồ sơ in")
			return
		}
		f.DefaultID = in.ID
		for i := range f.Profiles {
			f.Profiles[i].IsDefault = f.Profiles[i].ID == in.ID
		}
		if err := v06SavePrintFile(f); err != nil {
			v06dErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "default_id": f.DefaultID})
	})

	// Trang in thử: GET ?profile_id=... (rỗng = mặc định/tích hợp).
	mux.HandleFunc("/api/v06/print/test-page", func(w http.ResponseWriter, r *http.Request) {
		v06PrintMu.Lock()
		f := v06LoadPrintFile()
		v06PrintMu.Unlock()
		p := f.find(r.URL.Query().Get("profile_id"))
		if p == nil {
			p = f.defaultProfile()
		}
		prof := v06BuiltinPrintProfile()
		if p != nil {
			prof = *p
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(v06PrintTestPageHTML(prof)))
	})

	// In nhiều bản / hàng loạt: trả danh sách bản in kèm biến đã điền +
	// kết quả render để giao diện xếp trang và in lần lượt qua hộp thoại in.
	mux.HandleFunc("/api/v06/print/batch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var req v06BatchPrintReq
		if !v06dDecode(w, r, &req) {
			return
		}
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		households := req.Households
		if len(households) == 0 && len(req.HouseholdIndexes) > 0 {
			for _, idx := range req.HouseholdIndexes {
				if idx < 0 || idx >= len(store.Profiles) {
					v06dErr(w, 400, fmt.Sprintf("chỉ số hồ sơ %d không tồn tại", idx))
					return
				}
				households = append(households, store.Profiles[idx])
			}
		}
		if len(households) == 0 && len(req.HouseholdNames) > 0 {
			for _, name := range req.HouseholdNames {
				found := false
				for _, p := range store.Profiles {
					if fmt.Sprint(p["ho_ten"]) == name {
						households = append(households, p)
						found = true
						break
					}
				}
				if !found {
					v06dErr(w, 400, "không tìm thấy hồ sơ gia chủ: "+name)
					return
				}
			}
		}
		if len(households) == 0 && req.AllHouseholds {
			households = store.Profiles
		}
		items, err := v06BuildBatchPrint(req, households, store.PersonalDict)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		v06PrintMu.Lock()
		f := v06LoadPrintFile()
		v06PrintMu.Unlock()
		prof := f.find(req.PrintProfileID)
		if prof == nil {
			prof = f.defaultProfile()
		}
		printProfile := v06BuiltinPrintProfile()
		if prof != nil {
			printProfile = *prof
		}
		totalPages := 0
		for _, it := range items {
			totalPages += it.Copies
		}
		writeJSON(w, map[string]any{
			"items": items, "print_profile": printProfile,
			"total_items": len(items), "total_pages": totalPages,
			"limits_note": v06PrintLimitsNote,
			"css_hint": fmt.Sprintf("@page{size:%.1fmm %.1fmm;margin:0} mỗi bản một trang, "+
				"padding:%.1fmm %.1fmm %.1fmm %.1fmm; transform:translate(%.2fmm,%.2fmm); page-break-after:always",
				printProfile.Paper.W, printProfile.Paper.H,
				printProfile.MarginTopMM, printProfile.MarginRightMM,
				printProfile.MarginBottomMM, printProfile.MarginLeftMM,
				printProfile.OffsetXMM, printProfile.OffsetYMM),
		})
	})
}
