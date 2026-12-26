package main

// v0.6 hạng mục 6: nhắc lịch lễ tự động.
//
// Sinh nhắc từ hồ sơ/lịch sử đã lưu (giỗ theo ngày mất âm lịch, cúng
// 49/100 ngày), rằm — mùng một hằng tháng, một số lễ Tết cố định theo
// âm lịch và lễ hội của điểm du lịch tâm linh (data/places.json, trường
// le_hoi) khi đọc được ngày lễ cụ thể. Người dùng thêm/sửa/xóa được
// nhắc thủ công và tắt từng nhắc tự động đã xem.
//
// Dữ liệu nhắc thủ công + danh sách nhắc đã tắt lưu ở file riêng
// v06-reminders.json trong dataDir; không sửa struct Store và không
// đụng file quangdev-so-data.json.
//
// Gắn vào main.go: registerV06Reminders(mux) cạnh registerPhase4(mux).
// Giao diện mẫu: web/v06-reminders.html. Khi mở phần mềm, giao diện gọi
// GET /api/v06/reminders/due để hiện nhắc đến hạn/sắp tới.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- Kiểu dữ liệu ----------

// v06Reminder: một lần nhắc cụ thể (một ngày dương lịch xác định) trả
// cho giao diện. TemplateID/VanKhanID + Values để mở sẵn mẫu sớ/văn
// khấn gợi ý với thông tin đã điền.
type v06Reminder struct {
	Key             string            `json:"key"` // khóa ổn định của lần nhắc này (để tắt)
	TieuDe          string            `json:"tieu_de"`
	Loai            string            `json:"loai"`       // gio | cung-49 | cung-100 | ram-mung-mot | le-tet | diem-tam-linh | thu-cong
	Nguon           string            `json:"nguon"`      // tu-dong | thu-cong
	NgayDuong       string            `json:"ngay_duong"` // 2006-01-02
	NgayDuongVN     string            `json:"ngay_duong_vn"`
	NgayAm          string            `json:"ngay_am"`
	ConBaoNhieuNgay int               `json:"con_bao_nhieu_ngay"` // âm = đã qua
	TrangThai       string            `json:"trang_thai"`         // da-qua | hom-nay | sap-toi
	DenHan          bool              `json:"den_han"`            // trong khoảng nhắc trước
	NhacTruocNgay   int               `json:"nhac_truoc_ngay"`
	GhiChu          string            `json:"ghi_chu,omitempty"`
	TemplateID      string            `json:"template_id,omitempty"`
	VanKhanID       string            `json:"vankhan_id,omitempty"`
	Values          map[string]string `json:"values,omitempty"`
	ManualID        string            `json:"manual_id,omitempty"` // nếu là nhắc thủ công
}

// v06ManualReminder: nhắc người dùng tự thêm, lưu trong file riêng.
type v06ManualReminder struct {
	ID            string            `json:"id"`
	TieuDe        string            `json:"tieu_de"`
	KieuNgay      string            `json:"kieu_ngay"` // duong | am
	Ngay          int               `json:"ngay"`
	Thang         int               `json:"thang"`
	Nam           int               `json:"nam,omitempty"` // 0 = không cố định năm
	LapLai        string            `json:"lap_lai"`       // mot-lan | hang-nam | hang-thang
	NhacTruocNgay int               `json:"nhac_truoc_ngay"`
	GhiChu        string            `json:"ghi_chu,omitempty"`
	TemplateID    string            `json:"template_id,omitempty"`
	VanKhanID     string            `json:"vankhan_id,omitempty"`
	Values        map[string]string `json:"values,omitempty"`
	Tat           bool              `json:"tat,omitempty"` // tạm tắt, không sinh nhắc
	NgayTao       string            `json:"ngay_tao,omitempty"`
	NgayCapNhat   string            `json:"ngay_cap_nhat,omitempty"`
}

type v06ReminderFile struct {
	PhienBan    int                 `json:"phien_ban"`
	NhacThuCong []v06ManualReminder `json:"nhac_thu_cong"`
	DaTat       []string            `json:"da_tat,omitempty"` // key của nhắc tự động đã tắt
	NgayCapNhat string              `json:"ngay_cap_nhat,omitempty"`
}

var v06ReminderMu sync.Mutex

const v06ReminderFileName = "v06-reminders.json"

// Số ngày đã qua vẫn hiện trong danh sách (nhắc khi mở phần mềm sau
// ngày lễ) và số ngày ân hạn của nhắc đến hạn.
const (
	v06ReminderPastDays  = 7
	v06ReminderGraceDays = 2
)

func v06ReminderDir() string {
	if strings.TrimSpace(dataDir) != "" {
		return dataDir
	}
	return effectiveFallbackDir()
}

func v06ReminderPath() string {
	return filepath.Join(v06ReminderDir(), v06ReminderFileName)
}

// v06LoadReminderFile đọc file nhắc riêng. Chưa có file = rỗng, không
// lỗi. File hỏng trả lỗi để giao diện cảnh báo; bản hỏng được giữ lại
// (đổi tên .hong-...) khi lưu lần sau, không ghi đè mất trắng.
func v06LoadReminderFile() (v06ReminderFile, error) {
	f := v06ReminderFile{PhienBan: 1, NhacThuCong: []v06ManualReminder{}}
	b, err := os.ReadFile(v06ReminderPath())
	if err != nil {
		if os.IsNotExist(err) {
			return f, nil
		}
		return f, fmt.Errorf("không đọc được file nhắc lịch lễ: %v", err)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return v06ReminderFile{PhienBan: 1, NhacThuCong: []v06ManualReminder{}},
			fmt.Errorf("file nhắc lịch lễ (%s) bị hỏng, nhắc thủ công tạm thời không hiện; hãy kiểm tra lại file", v06ReminderFileName)
	}
	if f.NhacThuCong == nil {
		f.NhacThuCong = []v06ManualReminder{}
	}
	return f, nil
}

func v06SaveReminderFile(f v06ReminderFile) error {
	dir := v06ReminderDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("không tạo được thư mục dữ liệu để lưu nhắc: %v", err)
	}
	// File cũ hỏng: giữ lại một bản .hong-<thời gian> trước khi ghi mới.
	if b, err := os.ReadFile(v06ReminderPath()); err == nil && len(b) > 0 {
		var probe v06ReminderFile
		if json.Unmarshal(b, &probe) != nil {
			backup := v06ReminderPath() + ".hong-" + time.Now().Format("20060102-150405")
			_ = os.WriteFile(backup, b, 0644)
		}
	}
	f.PhienBan = 1
	f.NgayCapNhat = time.Now().Format(time.RFC3339)
	if f.NhacThuCong == nil {
		f.NhacThuCong = []v06ManualReminder{}
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	tmp := v06ReminderPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return fmt.Errorf("không lưu được nhắc lịch lễ: %v", err)
	}
	if err := os.Rename(tmp, v06ReminderPath()); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("không lưu được nhắc lịch lễ: %v", err)
	}
	return nil
}

// ---------- Âm lịch -> dương lịch ----------

// v06LunarToSolarExact đổi ngày âm sang dương (thuật toán Hồ Ngọc Đức,
// cùng hệ với solarToLunar có sẵn). Trả ok=false nếu ngày âm không tồn
// tại (ví dụ 30 tháng thiếu, hoặc tháng nhuận không có trong năm đó).
func v06LunarToSolarExact(day, month, year int, leap bool) (time.Time, bool) {
	if day < 1 || day > 30 || month < 1 || month > 12 || year < 1900 || year > 2200 {
		return time.Time{}, false
	}
	const tz = 7.0
	var a11, b11 int
	if month < 11 {
		a11 = lunarMonth11(year-1, tz)
		b11 = lunarMonth11(year, tz)
	} else {
		a11 = lunarMonth11(year, tz)
		b11 = lunarMonth11(year+1, tz)
	}
	k := int(0.5 + (float64(a11)-2415021.076998695)/29.530588853)
	off := month - 11
	if off < 0 {
		off += 12
	}
	if b11-a11 > 365 {
		leapOff := leapMonthOffset(a11, tz)
		leapMonth := leapOff - 2
		if leapMonth < 0 {
			leapMonth += 12
		}
		if leap && month != leapMonth {
			return time.Time{}, false
		}
		if leap || off >= leapOff {
			off++
		}
	} else if leap {
		return time.Time{}, false
	}
	monthStart := newMoonDay(k+off, tz)
	solar := v06JDToSolar(monthStart + day - 1)
	d, m, y := solar.Day(), int(solar.Month()), solar.Year()
	// Đối chiếu ngược: ngày 30 của tháng thiếu sẽ rơi sang mùng 1
	// tháng sau — coi như không tồn tại để nơi gọi xử lý.
	back := solarToLunar(d, m, y)
	if back.Day != day || back.Month != month || back.Year != year || back.Leap != leap {
		return time.Time{}, false
	}
	return solar, true
}

// v06LunarToSolar như trên, nhưng ngày 30 rơi vào tháng thiếu thì lùi
// về ngày 29 (phong tục cúng giỗ ngày 30 khi tháng thiếu) và báo
// adjusted=true để ghi chú cho người dùng.
func v06LunarToSolar(day, month, year int, leap bool) (solar time.Time, ok bool, adjusted bool) {
	if solar, ok = v06LunarToSolarExact(day, month, year, leap); ok {
		return solar, true, false
	}
	if day == 30 {
		if solar, ok = v06LunarToSolarExact(29, month, year, leap); ok {
			return solar, true, true
		}
	}
	return time.Time{}, false, false
}

// v06JDToSolar đổi số ngày Julian (hệ jdFromDate của main.go) sang ngày
// dương lịch bằng mốc 01/01/2000. Không dùng jdToDate có sẵn vì hàm đó
// lệch 1 ngày so với jdFromDate (jdToDate(jdFromDate(29,1,2025)) cho
// 30/01/2025); solarToLunar dùng jdFromDate nhất quán nên mốc này khớp.
var v06JDAnchor = jdFromDate(1, 1, 2000)

func v06JDToSolar(jd int) time.Time {
	return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, jd-v06JDAnchor)
}

func v06DateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func v06LunarLabel(l LunarDate) string {
	leap := ""
	if l.Leap {
		leap = " (nhuận)"
	}
	cc, _ := canChiYear(l.Year)
	return fmt.Sprintf("%d/%d%s/%d âm lịch (năm %s)", l.Day, l.Month, leap, l.Year, cc)
}

func v06SolarLunarLabel(solar time.Time) string {
	return v06LunarLabel(solarToLunar(solar.Day(), int(solar.Month()), solar.Year()))
}

// ---------- Đọc ngày mất từ hồ sơ/lịch sử ----------

// v06NgayMat: ngày mất đọc được từ trường ngay_mat (văn bản tự do).
type v06NgayMat struct {
	OK    bool
	Kieu  string // am | duong | "" (không ghi rõ)
	Ngay  int
	Thang int
	Nam   int // 0 nếu không ghi năm
	Nhuan bool
	Note  string
}

var (
	v06ISODateRe   = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})`)
	v06SlashDateRe = regexp.MustCompile(`(\d{1,2})\s*[/.\-]\s*(\d{1,2})(?:\s*[/.\-]\s*(\d{4}))?`)
	v06NgayThangRe = regexp.MustCompile(`(?:ngay\s+)?(\d{1,2})\s+thang\s+(\d{1,2}|gieng|chap|muoi\s+mot|muoi\s+hai|muoi|chin|tam|bay|sau|nam|tu|ba|hai)(?:\s+nam\s+(\d{4}))?`)
	v06RamRe       = regexp.MustCompile(`ram\s+thang\s+(\d{1,2}|gieng|chap|muoi\s+mot|muoi\s+hai|muoi|chin|tam|bay|sau|nam|tu|ba|hai)(?:\s+nam\s+(\d{4}))?`)
	v06MungMotRe   = regexp.MustCompile(`mung\s+(?:mot|1)\s+thang\s+(\d{1,2}|gieng|chap|muoi\s+mot|muoi\s+hai|muoi|chin|tam|bay|sau|nam|tu|ba|hai)(?:\s+nam\s+(\d{4}))?`)
	v06MungRe      = regexp.MustCompile(`mung\s+(\d{1,2})\s+thang\s+(\d{1,2}|gieng|chap|muoi\s+mot|muoi\s+hai|muoi|chin|tam|bay|sau|nam|tu|ba|hai)(?:\s+nam\s+(\d{4}))?`)
)

func v06LunarMonthWord(s string) int {
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "gieng":
		return 1
	case "hai":
		return 2
	case "ba":
		return 3
	case "tu":
		return 4
	case "nam":
		return 5
	case "sau":
		return 6
	case "bay":
		return 7
	case "tam":
		return 8
	case "chin":
		return 9
	case "muoi":
		return 10
	case "muoi mot":
		return 11
	case "muoi hai", "chap":
		return 12
	}
	n, _ := strconv.Atoi(s)
	return n
}

// v06ParseNgayMat đọc ngày mất dạng tự do người dùng đã nhập, ví dụ:
// "15/8/2020", "15/8/2020 âm lịch", "ngày 15 tháng 8 năm 2020",
// "rằm tháng 7 năm 2020", "mùng một tháng Giêng", "2020-08-15".
// Không ghi rõ âm/dương thì Kieu để trống — nơi gọi quyết định theo
// ngữ cảnh (giỗ theo âm lịch là phong tục phổ biến) và ghi chú rõ.
func v06ParseNgayMat(raw string) v06NgayMat {
	s := strings.TrimSpace(raw)
	if s == "" {
		return v06NgayMat{}
	}
	norm := normalize(s)
	out := v06NgayMat{}
	switch {
	case strings.Contains(norm, "am lich") || strings.Contains(norm, "(am)") || strings.HasSuffix(norm, " am"):
		out.Kieu = "am"
	case strings.Contains(norm, "duong lich") || strings.Contains(norm, "(duong)") || strings.HasSuffix(norm, " duong"):
		out.Kieu = "duong"
	}
	out.Nhuan = strings.Contains(norm, "nhuan")

	atoi := func(x string) int { n, _ := strconv.Atoi(x); return n }
	valid := func() bool {
		if out.Ngay < 1 || out.Ngay > 31 || out.Thang < 1 || out.Thang > 12 {
			return false
		}
		if out.Kieu == "am" && out.Ngay > 30 {
			return false
		}
		if out.Nam != 0 && (out.Nam < 1900 || out.Nam > 2200) {
			return false
		}
		out.OK = true
		return true
	}

	// ISO yyyy-mm-dd: dạng của ô chọn ngày dương lịch.
	if m := v06ISODateRe.FindStringSubmatch(norm); m != nil {
		out.Nam, out.Thang, out.Ngay = atoi(m[1]), atoi(m[2]), atoi(m[3])
		if out.Kieu == "" {
			out.Kieu = "duong"
		}
		if valid() {
			return out
		}
		return v06NgayMat{}
	}
	// "rằm tháng X", "mùng một tháng X", "mùng N tháng X": chắc chắn âm.
	if m := v06RamRe.FindStringSubmatch(norm); m != nil {
		out.Ngay, out.Thang, out.Nam = 15, v06LunarMonthWord(m[1]), atoi(m[2])
		out.Kieu = "am"
		if valid() {
			return out
		}
	}
	if m := v06MungMotRe.FindStringSubmatch(norm); m != nil {
		out.Ngay, out.Thang, out.Nam = 1, v06LunarMonthWord(m[1]), atoi(m[2])
		out.Kieu = "am"
		if valid() {
			return out
		}
	}
	if m := v06MungRe.FindStringSubmatch(norm); m != nil {
		out.Ngay, out.Thang, out.Nam = atoi(m[1]), v06LunarMonthWord(m[2]), atoi(m[3])
		out.Kieu = "am"
		if valid() {
			return out
		}
	}
	// "15 tháng 8 năm 2020" (tháng chữ: Giêng/Chạp... thì là âm).
	if m := v06NgayThangRe.FindStringSubmatch(norm); m != nil {
		out.Ngay, out.Thang, out.Nam = atoi(m[1]), v06LunarMonthWord(m[2]), atoi(m[3])
		if _, err := strconv.Atoi(m[2]); err != nil && out.Kieu == "" {
			out.Kieu = "am"
		}
		if valid() {
			return out
		}
	}
	// "15/8/2020" hoặc "15/8".
	if m := v06SlashDateRe.FindStringSubmatch(norm); m != nil {
		out.Ngay, out.Thang, out.Nam = atoi(m[1]), atoi(m[2]), atoi(m[3])
		if valid() {
			return out
		}
	}
	return v06NgayMat{}
}

// v06Deceased: một người đã khuất gom từ hồ sơ/lịch sử.
type v06Deceased struct {
	Name           string
	RawNgayMat     string
	Values         map[string]string // thông tin điền sẵn khi mở mẫu
	LunarDay       int               // ngày giỗ âm lịch (0 nếu chưa rõ)
	LunarMonth     int
	LunarLeap      bool
	DeathLunarYear int
	DeathSolar     *time.Time // ngày mất dương lịch (nếu suy ra được)
	Notes          []string
	Warning        string // có tên nhưng không đọc được ngày mất
}

func v06StrVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	}
	return ""
}

func v06ValuesMap(m map[string]any) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"ho_ten", "nam_sinh", "dia_chi", "noi_cung",
		"nguoi_mat", "ngay_mat", "quan_he", "phap_danh", "tien_linh", "ten_ho"} {
		if v := v06StrVal(m, k); v != "" {
			out[k] = v
		}
	}
	return out
}

// Mẫu sớ mà ngày cúng trong lịch sử suy ngược được ngày mất/giỗ.
var v06DeathTemplateDays = map[string]int{
	"so-cung-49-ngay":  48, // cúng ngày thứ 49 = mất + 48 ngày
	"so-cung-100-ngay": 99,
}
var v06GioTemplates = map[string]bool{
	"so-gio": true, "so-tieu-tuong": true, "so-dai-tuong": true,
	"so-le-ho-gio-to": true, "so-cau-sieu": true,
}

// v06CollectDeceased gom người đã khuất từ Profiles + History.
// Hồ sơ là map values phẳng; lịch sử có {template_id, values:{...}}.
// Chỉ đọc, không sửa store.
func v06CollectDeceased(store Store) []v06Deceased {
	type entry struct {
		values     map[string]any
		templateID string
	}
	var entries []entry
	for _, p := range store.Profiles {
		entries = append(entries, entry{p, ""})
	}
	for _, h := range store.History {
		vals, _ := h["values"].(map[string]any)
		if vals == nil {
			continue
		}
		entries = append(entries, entry{vals, v06StrVal(h, "template_id")})
	}

	byKey := map[string]*v06Deceased{}
	var order []*v06Deceased
	get := func(key string) *v06Deceased {
		if d, ok := byKey[key]; ok {
			return d
		}
		d := &v06Deceased{Values: map[string]string{}}
		byKey[key] = d
		order = append(order, d)
		return d
	}

	for _, e := range entries {
		name := v06StrVal(e.values, "nguoi_mat")
		raw := v06StrVal(e.values, "ngay_mat")
		// Khóa ngày mất riêng nếu bản ghi có (dữ liệu mới hơn).
		rawAm := v06StrVal(e.values, "ngay_mat_am")
		rawDuong := v06StrVal(e.values, "ngay_mat_duong")
		if rawAm != "" && raw == "" {
			raw = rawAm + " âm lịch"
		}
		if rawDuong != "" && raw == "" {
			raw = rawDuong + " dương lịch"
		}
		_, isDeathTpl := v06DeathTemplateDays[e.templateID]
		if name == "" && raw == "" && !isDeathTpl && !v06GioTemplates[e.templateID] {
			continue
		}
		if name == "" && raw == "" {
			continue // không có gì để nhắc
		}
		parsed := v06ParseNgayMat(raw)

		// Suy từ ngày cúng trong lịch sử khi chưa đọc được ngày mất.
		var inferredSolar *time.Time
		var inferredLunar *LunarDate
		var inferNote string
		if ngayCung := v06StrVal(e.values, "ngay_cung"); ngayCung != "" {
			if t, err := time.Parse("2006-01-02", ngayCung); err == nil {
				t = v06DateOnly(t)
				if delta, ok := v06DeathTemplateDays[e.templateID]; ok {
					d := t.AddDate(0, 0, -delta)
					inferredSolar = &d
					inferNote = "Ngày mất suy ra từ lịch sử cúng " +
						map[int]string{48: "49 ngày", 99: "100 ngày"}[delta] +
						" ngày " + d.Format("02/01/2006") + " (dương lịch)."
				} else if v06GioTemplates[e.templateID] && e.templateID != "so-cau-sieu" {
					l := solarToLunar(t.Day(), int(t.Month()), t.Year())
					inferredLunar = &l
					inferNote = "Ngày giỗ âm lịch suy ra từ ngày cúng giỗ trong lịch sử (" +
						t.Format("02/01/2006") + " dương lịch)."
				}
			}
		}

		key := normalize(name) + "|"
		switch {
		case parsed.OK:
			key += fmt.Sprintf("%s-%d-%d-%d", parsed.Kieu, parsed.Ngay, parsed.Thang, parsed.Nam)
		case inferredSolar != nil:
			key += "solar-" + inferredSolar.Format("2006-01-02")
		case inferredLunar != nil:
			key += fmt.Sprintf("lunar-%d-%d", inferredLunar.Day, inferredLunar.Month)
		default:
			key += "raw-" + normalize(raw)
		}
		d := get(key)
		if d.Name == "" {
			d.Name = name
		}
		if d.RawNgayMat == "" {
			d.RawNgayMat = raw
		}
		for k, v := range v06ValuesMap(e.values) {
			if d.Values[k] == "" {
				d.Values[k] = v
			}
		}
		if inferNote != "" {
			found := false
			for _, n := range d.Notes {
				if n == inferNote {
					found = true
				}
			}
			if !found {
				d.Notes = append(d.Notes, inferNote)
			}
		}

		// Xác định ngày giỗ âm + ngày mất dương.
		if parsed.OK && d.LunarDay == 0 {
			kieu := parsed.Kieu
			if kieu == "" {
				// Không ghi rõ: hiểu là âm lịch theo phong tục giỗ,
				// ghi chú rõ để người dùng sửa nếu là ngày dương.
				kieu = "am"
				d.Notes = append(d.Notes, "Ngày mất \""+raw+"\" không ghi rõ âm/dương; "+
					"phần mềm hiểu là âm lịch theo phong tục cúng giỗ. Nếu đó là ngày dương lịch, "+
					"hãy sửa trong hồ sơ thành \""+raw+" dương lịch\".")
			}
			if kieu == "am" {
				d.LunarDay, d.LunarMonth, d.LunarLeap = parsed.Ngay, parsed.Thang, parsed.Nhuan
				d.DeathLunarYear = parsed.Nam
				if parsed.Nam > 0 && d.DeathSolar == nil {
					if solar, ok, _ := v06LunarToSolar(parsed.Ngay, parsed.Thang, parsed.Nam, parsed.Nhuan); ok {
						d.DeathSolar = &solar
					}
				}
			} else {
				if parsed.Nam > 0 {
					solar := time.Date(parsed.Nam, time.Month(parsed.Thang), parsed.Ngay, 0, 0, 0, 0, time.UTC)
					if solar.Day() == parsed.Ngay && int(solar.Month()) == parsed.Thang {
						d.DeathSolar = &solar
						l := solarToLunar(parsed.Ngay, parsed.Thang, parsed.Nam)
						d.LunarDay, d.LunarMonth, d.LunarLeap, d.DeathLunarYear = l.Day, l.Month, l.Leap, l.Year
					}
				} else {
					d.Notes = append(d.Notes, "Ngày mất dương lịch \""+raw+"\" thiếu năm nên chưa tính được ngày giỗ âm lịch.")
				}
			}
		}
		if d.DeathSolar == nil && inferredSolar != nil {
			d.DeathSolar = inferredSolar
			l := solarToLunar(inferredSolar.Day(), int(inferredSolar.Month()), inferredSolar.Year())
			if d.LunarDay == 0 {
				d.LunarDay, d.LunarMonth, d.LunarLeap, d.DeathLunarYear = l.Day, l.Month, l.Leap, l.Year
			}
		}
		if d.LunarDay == 0 && inferredLunar != nil {
			d.LunarDay, d.LunarMonth, d.LunarLeap = inferredLunar.Day, inferredLunar.Month, inferredLunar.Leap
		}
		if d.LunarDay == 0 && d.DeathSolar == nil && name != "" {
			if raw != "" {
				d.Warning = "Chưa đọc được ngày mất của " + name + " (\"" + raw +
					"\") nên chưa tạo nhắc giỗ. Hãy ghi dạng 15/8/2020 âm lịch hoặc 15/8/2020 dương lịch."
			} else {
				d.Warning = "Hồ sơ/lịch sử có " + name + " nhưng chưa có ngày mất nên chưa tạo nhắc giỗ."
			}
		} else {
			d.Warning = ""
		}
	}

	out := make([]v06Deceased, 0, len(order))
	for _, d := range order {
		if d.Name == "" {
			d.Name = "người thân"
		}
		if d.Values["nguoi_mat"] == "" {
			d.Values["nguoi_mat"] = d.Name
		}
		out = append(out, *d)
	}
	return out
}

// ---------- Lễ hội điểm tâm linh (places.json) ----------

type v06Festival struct {
	Kieu  string // am | duong
	Ngay  int
	Thang int
}

var (
	// "15 đến 17 tháng 2", "21–22 tháng 8", "mùng 4 đến 16 tháng Giêng"
	v06FestRangeRe = regexp.MustCompile(`(?:mung\s+)?(\d{1,2})\s*(?:den|[-–—])\s*(?:mung\s+)?\d{1,2}\s+thang\s+(\d{1,2}|gieng|chap)`)
	// "mùng 10 tháng 3", "15 tháng Giêng", "23 tháng 1 dương lịch"
	v06FestThangRe = regexp.MustCompile(`(?:mung\s+)?(\d{1,2})\s+thang\s+(\d{1,2}|gieng|chap)`)
	// "20/8", "15/8"
	v06FestSlashRe = regexp.MustCompile(`(\d{1,2})/(\d{1,2})`)
)

// v06ParsePlaceFestival đọc ngày lễ chính từ câu le_hoi tự do của một
// điểm tâm linh. Chỉ nhận ngày cụ thể ghi rõ; câu chung chung kiểu
// "rằm, mùng một, Phật đản, Vu Lan quanh năm" hoặc "tháng 3 và tháng 7"
// (không có ngày) thì không sinh nhắc riêng — rằm/mùng một đã có nhắc
// hằng tháng. Ngày dạng d/m: có chữ "âm lịch" trong câu thì là âm,
// ngược lại hiểu là dương (ví dụ La Vang 15/8 dương, giỗ Trần Hưng Đạo
// 20/8 âm vì câu có ghi âm lịch).
func v06ParsePlaceFestival(p Place) (v06Festival, bool) {
	norm := normalize(p.LeHoi)
	if strings.TrimSpace(norm) == "" {
		return v06Festival{}, false
	}
	atoi := func(x string) int { n, _ := strconv.Atoi(x); return n }
	kieu := "am"
	if strings.Contains(norm, "duong lich") {
		kieu = "duong"
	}
	if m := v06FestRangeRe.FindStringSubmatch(norm); m != nil {
		f := v06Festival{kieu, atoi(m[1]), v06LunarMonthWord(m[2])}
		if f.Ngay >= 1 && f.Ngay <= 30 && f.Thang >= 1 && f.Thang <= 12 {
			return f, true
		}
	}
	if m := v06FestThangRe.FindStringSubmatch(norm); m != nil {
		f := v06Festival{kieu, atoi(m[1]), v06LunarMonthWord(m[2])}
		if f.Ngay >= 1 && f.Ngay <= 31 && f.Thang >= 1 && f.Thang <= 12 {
			return f, true
		}
	}
	if m := v06FestSlashRe.FindStringSubmatch(norm); m != nil {
		k := "duong"
		if strings.Contains(norm, "am lich") {
			k = "am"
		}
		f := v06Festival{k, atoi(m[1]), atoi(m[2])}
		if f.Ngay >= 1 && f.Ngay <= 31 && f.Thang >= 1 && f.Thang <= 12 {
			return f, true
		}
	}
	return v06Festival{}, false
}

// ---------- Sinh nhắc ----------

func v06FinishReminder(r v06Reminder, solar, today time.Time) v06Reminder {
	r.NgayDuong = solar.Format("2006-01-02")
	r.NgayDuongVN = solar.Format("02/01/2006")
	r.NgayAm = v06SolarLunarLabel(solar)
	r.ConBaoNhieuNgay = int(solar.Sub(today).Hours() / 24)
	switch {
	case r.ConBaoNhieuNgay < 0:
		r.TrangThai = "da-qua"
	case r.ConBaoNhieuNgay == 0:
		r.TrangThai = "hom-nay"
	default:
		r.TrangThai = "sap-toi"
	}
	r.DenHan = r.ConBaoNhieuNgay <= r.NhacTruocNgay &&
		r.ConBaoNhieuNgay >= -v06ReminderGraceDays
	if r.Values == nil {
		r.Values = map[string]string{}
	}
	if _, ok := r.Values["ngay_cung"]; !ok {
		r.Values["ngay_cung"] = r.NgayDuong
	}
	return r
}

func v06InWindow(solar, start, end time.Time) bool {
	return !solar.Before(start) && !solar.After(end)
}

// v06AnnualLunarOccurrences: các lần xảy ra của một ngày âm lịch hằng
// năm trong cửa sổ [start, end], kèm ghi chú nếu phải lùi 30 -> 29.
func v06AnnualLunarOccurrences(day, month int, leap bool, start, end time.Time) []struct {
	Solar    time.Time
	Adjusted bool
} {
	var out []struct {
		Solar    time.Time
		Adjusted bool
	}
	for y := start.Year() - 1; y <= end.Year()+1; y++ {
		solar, ok, adj := v06LunarToSolar(day, month, y, leap)
		if ok && v06InWindow(solar, start, end) {
			out = append(out, struct {
				Solar    time.Time
				Adjusted bool
			}{solar, adj})
		}
	}
	return out
}

func v06AnnualSolarOccurrences(day, month int, start, end time.Time) []time.Time {
	var out []time.Time
	for y := start.Year() - 1; y <= end.Year()+1; y++ {
		solar := time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if solar.Day() != day || int(solar.Month()) != month {
			continue // 29/2 năm không nhuận, 31/4...
		}
		if v06InWindow(solar, start, end) {
			out = append(out, solar)
		}
	}
	return out
}

// Lễ Tết cố định theo âm lịch ngoài rằm/mùng một (đã sinh riêng).
var v06FixedLunarFestivals = []struct {
	Ngay, Thang int
	TieuDe      string
	TemplateID  string
	VanKhanID   string
	NhacTruoc   int
}{
	{5, 5, "Tết Đoan ngọ (mùng 5 tháng 5 âm lịch)", "so-cung-doan-ngo", "", 3},
	{23, 12, "Cúng ông Công, ông Táo (23 tháng Chạp)", "so-cung-ong-cong-ong-tao", "ong-cong-ong-tao", 3},
	{30, 12, "Đêm giao thừa (30 tháng Chạp)", "so-giao-thua", "giao-thua", 3},
}

// v06RamMungMotInfo: tiêu đề + mẫu gợi ý cho rằm/mùng một từng tháng,
// các rằm lớn có mẫu riêng.
func v06RamMungMotInfo(l LunarDate) (tieuDe, templateID, vanKhanID string, nhacTruoc int) {
	if l.Day == 1 {
		if l.Month == 1 {
			return "Mùng một Tết Nguyên đán", "so-cung-tet-nguyen-dan", "tet-nguyen-dan", 7
		}
		return fmt.Sprintf("Mùng một tháng %d âm lịch", l.Month),
			"so-ram-mung-mot", "than-linh-mung-mot-ram", 1
	}
	// Rằm (15).
	switch l.Month {
	case 1:
		return "Rằm tháng Giêng — Tết Thượng nguyên (Nguyên tiêu)", "so-cung-thuong-nguyen", "ram-thang-gieng", 3
	case 4:
		return "Rằm tháng 4 — Lễ Phật đản", "so-cung-phat-dan", "", 3
	case 7:
		return "Rằm tháng 7 — Vu Lan báo hiếu", "so-vu-lan-bao-hieu", "vu-lan", 7
	case 8:
		return "Rằm tháng 8 — Tết Trung thu", "so-cung-trung-thu", "", 3
	case 10:
		return "Rằm tháng 10 — Tết Hạ nguyên", "so-cung-ha-nguyen", "", 3
	}
	return fmt.Sprintf("Rằm tháng %d âm lịch", l.Month),
		"so-ram-mung-mot", "than-linh-mung-mot-ram", 1
}

// v06GenerateReminders sinh mọi lần nhắc trong [today-7, today+days],
// đã loại nhắc tự động bị tắt và nhắc thủ công đang tắt, sắp xếp theo
// ngày. Trả kèm cảnh báo (ngày mất không đọc được...).
func v06GenerateReminders(store Store, file v06ReminderFile, today time.Time, days int) ([]v06Reminder, []string) {
	today = v06DateOnly(today)
	start := today.AddDate(0, 0, -v06ReminderPastDays)
	end := today.AddDate(0, 0, days)
	dismissed := map[string]bool{}
	for _, k := range file.DaTat {
		dismissed[k] = true
	}
	var out []v06Reminder
	var warnings []string
	add := func(r v06Reminder, solar time.Time) {
		r = v06FinishReminder(r, solar, today)
		if r.Key == "" {
			r.Key = r.Loai + "|" + r.NgayDuong + "|" + normalize(r.TieuDe)
		}
		if dismissed[r.Key] {
			return
		}
		out = append(out, r)
	}

	// 1) Giỗ + 49/100 ngày từ hồ sơ/lịch sử.
	for _, d := range v06CollectDeceased(store) {
		if d.Warning != "" {
			warnings = append(warnings, d.Warning)
		}
		note := strings.Join(d.Notes, " ")
		if d.LunarDay > 0 {
			for _, occ := range v06AnnualLunarOccurrences(d.LunarDay, d.LunarMonth, d.LunarLeap, start, end) {
				l := solarToLunar(occ.Solar.Day(), int(occ.Solar.Month()), occ.Solar.Year())
				tpl, title := "so-gio", "Giỗ "+d.Name
				if d.DeathLunarYear > 0 {
					switch l.Year - d.DeathLunarYear {
					case 1:
						tpl, title = "so-tieu-tuong", "Giỗ đầu (tiểu tường) "+d.Name
					case 2:
						tpl, title = "so-dai-tuong", "Giỗ hết (đại tường) "+d.Name
					}
				}
				vals := map[string]string{}
				for k, v := range d.Values {
					vals[k] = v
				}
				ghiChu := note
				if occ.Adjusted {
					ghiChu = strings.TrimSpace(ghiChu + " Tháng này thiếu ngày 30 nên cúng giỗ ngày 29 âm lịch.")
				}
				add(v06Reminder{
					Key:           "gio|" + occ.Solar.Format("2006-01-02") + "|" + normalize(d.Name),
					TieuDe:        title,
					Loai:          "gio",
					Nguon:         "tu-dong",
					NhacTruocNgay: 7,
					GhiChu:        ghiChu,
					TemplateID:    tpl,
					VanKhanID:     "gio-gia-tien",
					Values:        vals,
				}, occ.Solar)
			}
		}
		if d.DeathSolar != nil {
			for _, c := range []struct {
				delta int
				loai  string
				title string
				tpl   string
			}{
				{48, "cung-49", "Cúng 49 ngày (thất thứ bảy) " + d.Name, "so-cung-49-ngay"},
				{99, "cung-100", "Cúng 100 ngày (tốt khốc, bách nhật) " + d.Name, "so-cung-100-ngay"},
			} {
				solar := d.DeathSolar.AddDate(0, 0, c.delta)
				if !v06InWindow(solar, start, end) {
					continue
				}
				vals := map[string]string{}
				for k, v := range d.Values {
					vals[k] = v
				}
				add(v06Reminder{
					Key:           c.loai + "|" + solar.Format("2006-01-02") + "|" + normalize(d.Name),
					TieuDe:        c.title,
					Loai:          c.loai,
					Nguon:         "tu-dong",
					NhacTruocNgay: 7,
					GhiChu:        note,
					TemplateID:    c.tpl,
					VanKhanID:     "cau-sieu",
					Values:        vals,
				}, solar)
			}
		}
	}

	// 2) Rằm — mùng một hằng tháng: quét từng ngày trong cửa sổ.
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		l := solarToLunar(day.Day(), int(day.Month()), day.Year())
		if l.Day != 1 && l.Day != 15 {
			continue
		}
		title, tpl, vk, nhac := v06RamMungMotInfo(l)
		add(v06Reminder{
			TieuDe:        title,
			Loai:          "ram-mung-mot",
			Nguon:         "tu-dong",
			NhacTruocNgay: nhac,
			TemplateID:    tpl,
			VanKhanID:     vk,
		}, day)
	}

	// 3) Lễ Tết cố định theo âm lịch.
	for _, f := range v06FixedLunarFestivals {
		for _, occ := range v06AnnualLunarOccurrences(f.Ngay, f.Thang, false, start, end) {
			ghiChu := ""
			title := f.TieuDe
			if occ.Adjusted {
				// Giao thừa năm tháng Chạp thiếu: 29 Chạp.
				ghiChu = "Năm nay tháng Chạp thiếu ngày 30 nên giao thừa vào 29 tháng Chạp."
				title = "Đêm giao thừa (29 tháng Chạp, năm nay không có 30)"
			}
			add(v06Reminder{
				TieuDe:        title,
				Loai:          "le-tet",
				Nguon:         "tu-dong",
				NhacTruocNgay: f.NhacTruoc,
				GhiChu:        ghiChu,
				TemplateID:    f.TemplateID,
				VanKhanID:     f.VanKhanID,
			}, occ.Solar)
		}
	}

	// 4) Lễ hội điểm du lịch tâm linh đọc được ngày cụ thể.
	for _, p := range places {
		fest, ok := v06ParsePlaceFestival(p)
		if !ok {
			continue
		}
		var occs []time.Time
		if fest.Kieu == "am" {
			for _, occ := range v06AnnualLunarOccurrences(fest.Ngay, fest.Thang, false, start, end) {
				occs = append(occs, occ.Solar)
			}
		} else {
			occs = v06AnnualSolarOccurrences(fest.Ngay, fest.Thang, start, end)
		}
		for _, solar := range occs {
			add(v06Reminder{
				Key:           "diem-tam-linh|" + solar.Format("2006-01-02") + "|" + p.ID,
				TieuDe:        "Lễ hội " + p.Ten + " (" + p.Tinh + ")",
				Loai:          "diem-tam-linh",
				Nguon:         "tu-dong",
				NhacTruocNgay: 7,
				GhiChu:        p.LeHoi,
				TemplateID:    p.GoiYSo,
				Values:        map[string]string{"noi_cung": p.Ten},
			}, solar)
		}
	}

	// 5) Nhắc thủ công.
	for _, m := range file.NhacThuCong {
		if m.Tat {
			continue
		}
		for _, solar := range v06ManualOccurrences(m, start, end) {
			vals := map[string]string{}
			for k, v := range m.Values {
				vals[k] = v
			}
			add(v06Reminder{
				Key:           "thu-cong|" + solar.Format("2006-01-02") + "|" + m.ID,
				TieuDe:        m.TieuDe,
				Loai:          "thu-cong",
				Nguon:         "thu-cong",
				NhacTruocNgay: m.NhacTruocNgay,
				GhiChu:        m.GhiChu,
				TemplateID:    m.TemplateID,
				VanKhanID:     m.VanKhanID,
				Values:        vals,
				ManualID:      m.ID,
			}, solar)
		}
	}

	priority := map[string]int{
		"gio": 0, "cung-49": 1, "cung-100": 1, "thu-cong": 2,
		"le-tet": 3, "ram-mung-mot": 4, "diem-tam-linh": 5,
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].NgayDuong != out[j].NgayDuong {
			return out[i].NgayDuong < out[j].NgayDuong
		}
		if priority[out[i].Loai] != priority[out[j].Loai] {
			return priority[out[i].Loai] < priority[out[j].Loai]
		}
		return out[i].TieuDe < out[j].TieuDe
	})
	if out == nil {
		out = []v06Reminder{}
	}
	return out, warnings
}

func v06ManualOccurrences(m v06ManualReminder, start, end time.Time) []time.Time {
	switch m.LapLai {
	case "hang-thang":
		var out []time.Time
		if m.KieuNgay == "am" {
			for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
				l := solarToLunar(day.Day(), int(day.Month()), day.Year())
				if l.Day == m.Ngay {
					out = append(out, day)
				}
			}
			return out
		}
		// Dương lịch hằng tháng: ngày 31 rơi vào tháng thiếu thì
		// lấy ngày cuối tháng.
		cur := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
		for !cur.After(end) {
			last := cur.AddDate(0, 1, -1).Day()
			day := m.Ngay
			if day > last {
				day = last
			}
			solar := time.Date(cur.Year(), cur.Month(), day, 0, 0, 0, 0, time.UTC)
			if v06InWindow(solar, start, end) {
				out = append(out, solar)
			}
			cur = cur.AddDate(0, 1, 0)
		}
		return out
	case "hang-nam":
		if m.KieuNgay == "am" {
			var out []time.Time
			for _, occ := range v06AnnualLunarOccurrences(m.Ngay, m.Thang, false, start, end) {
				out = append(out, occ.Solar)
			}
			return out
		}
		return v06AnnualSolarOccurrences(m.Ngay, m.Thang, start, end)
	default: // mot-lan
		if m.Nam <= 0 {
			return nil
		}
		if m.KieuNgay == "am" {
			if solar, ok, _ := v06LunarToSolar(m.Ngay, m.Thang, m.Nam, false); ok &&
				v06InWindow(solar, start, end) {
				return []time.Time{solar}
			}
			return nil
		}
		solar := time.Date(m.Nam, time.Month(m.Thang), m.Ngay, 0, 0, 0, 0, time.UTC)
		if solar.Day() == m.Ngay && int(solar.Month()) == m.Thang &&
			v06InWindow(solar, start, end) {
			return []time.Time{solar}
		}
		return nil
	}
}

// ---------- Nhắc thủ công: kiểm tra dữ liệu ----------

func v06ValidateManual(m *v06ManualReminder) error {
	m.TieuDe = strings.TrimSpace(m.TieuDe)
	if m.TieuDe == "" {
		return fmt.Errorf("nhắc phải có tiêu đề")
	}
	if len([]rune(m.TieuDe)) > 200 {
		return fmt.Errorf("tiêu đề nhắc quá dài (tối đa 200 ký tự)")
	}
	if m.KieuNgay == "" {
		m.KieuNgay = "am"
	}
	if m.KieuNgay != "am" && m.KieuNgay != "duong" {
		return fmt.Errorf("kiểu ngày phải là \"am\" (âm lịch) hoặc \"duong\" (dương lịch)")
	}
	if m.LapLai == "" {
		if m.Nam > 0 {
			m.LapLai = "mot-lan"
		} else {
			m.LapLai = "hang-nam"
		}
	}
	switch m.LapLai {
	case "mot-lan":
		if m.Nam < 1900 || m.Nam > 2200 {
			return fmt.Errorf("nhắc một lần phải ghi năm đầy đủ")
		}
		if m.Thang < 1 || m.Thang > 12 {
			return fmt.Errorf("tháng không hợp lệ")
		}
	case "hang-nam":
		if m.Thang < 1 || m.Thang > 12 {
			return fmt.Errorf("tháng không hợp lệ")
		}
		m.Nam = 0
	case "hang-thang":
		m.Thang, m.Nam = 0, 0
	default:
		return fmt.Errorf("lặp lại phải là mot-lan, hang-nam hoặc hang-thang")
	}
	maxDay := 31
	if m.KieuNgay == "am" {
		maxDay = 30
	}
	if m.Ngay < 1 || m.Ngay > maxDay {
		return fmt.Errorf("ngày không hợp lệ (1–%d)", maxDay)
	}
	if m.KieuNgay == "duong" && m.LapLai != "hang-thang" {
		// Chặn 31/4, 30/2... (29/2 hằng năm vẫn cho phép).
		year := m.Nam
		if year == 0 {
			year = 2024 // năm nhuận để 29/2 hợp lệ
		}
		solar := time.Date(year, time.Month(m.Thang), m.Ngay, 0, 0, 0, 0, time.UTC)
		if solar.Day() != m.Ngay || int(solar.Month()) != m.Thang {
			return fmt.Errorf("ngày %d/%d dương lịch không tồn tại", m.Ngay, m.Thang)
		}
	}
	if m.KieuNgay == "am" && m.LapLai == "mot-lan" {
		if _, ok, _ := v06LunarToSolar(m.Ngay, m.Thang, m.Nam, false); !ok {
			return fmt.Errorf("ngày %d/%d/%d âm lịch không tồn tại", m.Ngay, m.Thang, m.Nam)
		}
	}
	if m.NhacTruocNgay < 0 || m.NhacTruocNgay > 90 {
		return fmt.Errorf("số ngày nhắc trước phải từ 0 đến 90")
	}
	m.TemplateID = strings.TrimSpace(m.TemplateID)
	if m.TemplateID != "" && findTemplate(m.TemplateID) == nil {
		return fmt.Errorf("không tìm thấy mẫu sớ gợi ý %q", m.TemplateID)
	}
	m.VanKhanID = strings.TrimSpace(m.VanKhanID)
	if m.VanKhanID != "" && findVanKhan(m.VanKhanID) == nil {
		return fmt.Errorf("không tìm thấy bài văn khấn gợi ý %q", m.VanKhanID)
	}
	if len(m.Values) > 30 {
		return fmt.Errorf("thông tin điền sẵn quá nhiều trường")
	}
	for k, v := range m.Values {
		if len([]rune(v)) > 1000 {
			return fmt.Errorf("trường %s quá dài", k)
		}
	}
	return nil
}

// ---------- HTTP ----------

func v06ReminderParams(r *http.Request) (today time.Time, days int, err error) {
	today = v06DateOnly(time.Now())
	if s := strings.TrimSpace(r.URL.Query().Get("today")); s != "" {
		t, e := time.Parse("2006-01-02", s)
		if e != nil {
			return today, 0, fmt.Errorf("tham số today phải dạng 2006-01-02")
		}
		today = v06DateOnly(t)
	}
	days = 60
	if s := strings.TrimSpace(r.URL.Query().Get("days")); s != "" {
		n, e := strconv.Atoi(s)
		if e != nil || n < 1 || n > 366 {
			return today, 0, fmt.Errorf("tham số days phải từ 1 đến 366")
		}
		days = n
	}
	return today, days, nil
}

func v06LoadStoreAndReminders() (Store, v06ReminderFile, error) {
	storeMu.Lock()
	store := loadStore()
	storeMu.Unlock()
	v06ReminderMu.Lock()
	file, err := v06LoadReminderFile()
	v06ReminderMu.Unlock()
	return store, file, err
}

func registerV06Reminders(mux *http.ServeMux) {
	// Danh sách nhắc sắp tới (mặc định 60 ngày, kèm 7 ngày đã qua
	// gần nhất) + nhắc thủ công để sửa + cảnh báo đọc ngày mất.
	mux.HandleFunc("/api/v06/reminders", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Chỉ dùng GET cho danh sách nhắc.", 405)
			return
		}
		today, days, err := v06ReminderParams(r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		store, file, loadErr := v06LoadStoreAndReminders()
		list, warnings := v06GenerateReminders(store, file, today, days)
		if loadErr != nil {
			warnings = append([]string{loadErr.Error()}, warnings...)
		}
		counts := map[string]int{"tong": len(list)}
		for _, rem := range list {
			counts[rem.Loai]++
			if rem.DenHan {
				counts["den_han"]++
			}
		}
		writeJSON(w, map[string]any{
			"ok":        true,
			"today":     today.Format("2006-01-02"),
			"today_am":  v06SolarLunarLabel(today),
			"days":      days,
			"reminders": list,
			"manual":    file.NhacThuCong,
			"counts":    counts,
			"canh_bao":  warnings,
			"note": "Nhắc giỗ tính theo ngày mất âm lịch đọc từ hồ sơ/lịch sử; " +
				"rằm — mùng một và lễ Tết theo âm lịch Việt Nam (UTC+7). " +
				"Bấm một nhắc để mở sẵn mẫu sớ/văn khấn gợi ý.",
		})
	})

	// Nhắc đến hạn khi mở phần mềm: trong khoảng nhắc trước của từng
	// nhắc, hoặc vừa qua trong 2 ngày ân hạn, chưa bị tắt.
	mux.HandleFunc("/api/v06/reminders/due", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Chỉ dùng GET cho nhắc đến hạn.", 405)
			return
		}
		today, _, err := v06ReminderParams(r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		store, file, loadErr := v06LoadStoreAndReminders()
		// Sinh đủ xa để bắt nhắc có nhắc-trước dài (tối đa 90 ngày).
		list, warnings := v06GenerateReminders(store, file, today, 90)
		due := []v06Reminder{}
		for _, rem := range list {
			if rem.DenHan {
				due = append(due, rem)
			}
		}
		if loadErr != nil {
			warnings = append([]string{loadErr.Error()}, warnings...)
		}
		msg := "Hôm nay không có lễ nào đến hạn nhắc."
		if len(due) > 0 {
			msg = fmt.Sprintf("Có %d nhắc lễ đến hạn/sắp tới, gần nhất: %s (%s dương lịch, %s).",
				len(due), due[0].TieuDe, due[0].NgayDuongVN, due[0].NgayAm)
		}
		writeJSON(w, map[string]any{
			"ok": true, "today": today.Format("2006-01-02"),
			"today_am": v06SolarLunarLabel(today),
			"due":      due, "so_luong": len(due), "message": msg,
			"canh_bao": warnings,
		})
	})

	// Thêm mới (id trống) hoặc sửa nhắc thủ công.
	mux.HandleFunc("/api/v06/reminders/manual/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để lưu nhắc thủ công.", 405)
			return
		}
		var in v06ManualReminder
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			http.Error(w, "Dữ liệu nhắc không đúng định dạng JSON.", 400)
			return
		}
		// Mẫu tự tạo nằm trong store: nạp vào bộ nhớ để kiểm tra
		// template_id gợi ý cho đúng.
		storeMu.Lock()
		syncGlobals(loadStore())
		storeMu.Unlock()
		if err := v06ValidateManual(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		v06ReminderMu.Lock()
		defer v06ReminderMu.Unlock()
		file, _ := v06LoadReminderFile()
		now := time.Now().Format("2006-01-02")
		found := -1
		for i := range file.NhacThuCong {
			if in.ID != "" && file.NhacThuCong[i].ID == in.ID {
				found = i
				break
			}
		}
		if found >= 0 {
			in.NgayTao = file.NhacThuCong[found].NgayTao
			in.NgayCapNhat = now
			file.NhacThuCong[found] = in
		} else {
			in.ID = fmt.Sprintf("tc-%d", time.Now().UnixNano())
			in.NgayTao, in.NgayCapNhat = now, now
			file.NhacThuCong = append(file.NhacThuCong, in)
		}
		if err := v06SaveReminderFile(file); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "manual": in})
	})

	mux.HandleFunc("/api/v06/reminders/manual/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để xóa nhắc thủ công.", 405)
			return
		}
		var in struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in)
		v06ReminderMu.Lock()
		defer v06ReminderMu.Unlock()
		file, _ := v06LoadReminderFile()
		for i := range file.NhacThuCong {
			if file.NhacThuCong[i].ID == in.ID {
				file.NhacThuCong = append(file.NhacThuCong[:i], file.NhacThuCong[i+1:]...)
				if err := v06SaveReminderFile(file); err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				writeJSON(w, map[string]bool{"ok": true})
				return
			}
		}
		http.Error(w, "Không tìm thấy nhắc thủ công này.", 404)
	})

	// Tắt một lần nhắc tự động (theo key, chỉ lần đó; năm sau nhắc lại).
	mux.HandleFunc("/api/v06/reminders/dismiss", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để tắt nhắc.", 405)
			return
		}
		var in struct {
			Key string `json:"key"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in)
		in.Key = strings.TrimSpace(in.Key)
		if in.Key == "" || len(in.Key) > 300 {
			http.Error(w, "Thiếu khóa nhắc cần tắt.", 400)
			return
		}
		v06ReminderMu.Lock()
		defer v06ReminderMu.Unlock()
		file, _ := v06LoadReminderFile()
		for _, k := range file.DaTat {
			if k == in.Key {
				writeJSON(w, map[string]bool{"ok": true})
				return
			}
		}
		file.DaTat = append(file.DaTat, in.Key)
		// Dọn khóa cũ quá 2 năm để file không phình vô hạn: khóa chứa
		// ngày dạng ...|2006-01-02|... ở giữa.
		cutoff := time.Now().AddDate(-2, 0, 0).Format("2006-01-02")
		kept := file.DaTat[:0]
		for _, k := range file.DaTat {
			parts := strings.Split(k, "|")
			if len(parts) >= 2 && parts[1] < cutoff && len(parts[1]) == 10 {
				continue
			}
			kept = append(kept, k)
		}
		file.DaTat = kept
		if err := v06SaveReminderFile(file); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
}
