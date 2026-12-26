package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed data/templates.json
var templatesJSON []byte

//go:embed data/wishes.json
var wishesJSON []byte

//go:embed data/dict.json
var dictJSON []byte

//go:embed web/index.html
var indexHTML []byte

//go:embed assets/logo.png
var logoPNG []byte

//go:embed assets/quangdev-so.ico
var logoICO []byte

// Phông Hán rút gọn (Noto Serif CJK TC, SIL OFL) nhúng sẵn — xem assets/make_font.py.
//
//go:embed assets/han-subset.woff2
var hanFontWOFF2 []byte

type Field struct {
	Khoa    string `json:"khoa"`
	Nhan    string `json:"nhan"`
	Kieu    string `json:"kieu"`
	BatBuoc bool   `json:"bat_buoc"`
	GoiY    string `json:"goi_y"`
}
type Segment struct {
	Han       string `json:"han"`
	PhienAm   string `json:"phien_am"`
	DichNghia string `json:"dich_nghia"`
}
type Template struct {
	ID          string    `json:"id"`
	Ten         string    `json:"ten"`
	Nhom        string    `json:"nhom"`
	Tang        int       `json:"tang"`
	SuKien      string    `json:"su_kien"`
	PhienBan    string    `json:"phien_ban"`
	TrangThai   string    `json:"trang_thai"`
	Nguon       string    `json:"nguon"`
	NguoiDuyet  string    `json:"nguoi_duyet"`
	NgayDuyet   string    `json:"ngay_duyet,omitempty"`
	GhiChuDuyet string    `json:"ghi_chu_duyet,omitempty"`
	Truong      []Field   `json:"truong"`
	Doan        []Segment `json:"doan"`
	TuTao       bool      `json:"tu_tao,omitempty"`
	NgayCapNhat string    `json:"ngay_cap_nhat,omitempty"`
}
type Wish struct {
	ID      string `json:"id"`
	Nhom    string `json:"nhom"`
	VI      string `json:"vi"`
	Han     string `json:"han"`
	PhienAm string `json:"phien_am"`
}
type HanOption struct {
	Han   string `json:"han"`
	Nghia string `json:"nghia"`
}
type Dict struct {
	Phrases      map[string]string      `json:"phrases"`
	Syllables    map[string]string      `json:"syllables"`
	Alternatives map[string][]HanOption `json:"alternatives"`
}

var templates []Template
var wishes []Wish
var dict Dict

func init() {
	_ = json.Unmarshal(templatesJSON, &templates)
	_ = json.Unmarshal(wishesJSON, &wishes)
	_ = json.Unmarshal(dictJSON, &dict)
}

// ---------- Vietnamese normalize (strip tones) ----------
var toneMap = map[rune]rune{}

func init() {
	groups := map[rune]string{
		'a': "àáảãạăằắẳẵặâầấẩẫậ", 'e': "èéẻẽẹêềếểễệ", 'i': "ìíỉĩị",
		'o': "òóỏõọôồốổỗộơờớởỡợ", 'u': "ùúủũụưừứửữự", 'y': "ỳýỷỹỵ", 'd': "đ",
	}
	for base, chars := range groups {
		for _, c := range chars {
			toneMap[c] = base
			toneMap[unicode.ToUpper(c)] = base
		}
	}
}
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if v, ok := toneMap[r]; ok {
			b.WriteRune(v)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---------- Han numbers ----------
var hanDigits = []string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}

func hanNumber(n int) string {
	if n == 0 {
		return "零"
	}
	if n < 0 {
		return "負" + hanNumber(-n)
	}
	if n >= 10000 {
		hi, lo := n/10000, n%10000
		s := hanNumber(hi) + "萬"
		if lo > 0 {
			if lo < 1000 {
				s += "零"
			}
			s += hanNumber(lo)
		}
		return s
	}
	units := []struct {
		v int
		u string
	}{{1000, "千"}, {100, "百"}, {10, "十"}}
	s := ""
	rest := n
	for _, un := range units {
		d := rest / un.v
		if d > 0 {
			if !(un.v == 10 && d == 1 && s == "") {
				s += hanDigits[d]
			}
			s += un.u
			rest %= un.v
		} else if s != "" && rest > 0 && !strings.HasSuffix(s, "零") {
			s += "零"
		}
	}
	if rest > 0 {
		s += hanDigits[rest]
	}
	return s
}

// Year spoken digit by digit, e.g. 1990 -> 一九九零
func hanYear(y int) string {
	s := ""
	for _, c := range strconv.Itoa(y) {
		s += hanDigits[c-'0']
	}
	return s
}

// ---------- Convert Vietnamese -> Han via dictionary ----------
var punctRe = regexp.MustCompile(`^([^\p{L}\p{N}]*)(.*?)([^\p{L}\p{N}]*)$`)

// ChoiceInfo: một âm có nhiều chữ Hán, người dùng bấm chọn chữ đúng.
type ChoiceInfo struct {
	Khoa    string      `json:"khoa"` // âm đã chuẩn hoá (không dấu), làm khóa lựa chọn
	Am      string      `json:"am"`   // âm gốc người dùng nhập
	Options []HanOption `json:"options"`
	Chon    string      `json:"chon"` // chữ đang dùng
}

// converter mang lựa chọn chữ Hán + từ điển cá nhân của người dùng.
// Thứ tự ưu tiên: chữ đã chọn > từ điển cá nhân > từ điển tích hợp.
// Chữ chưa có ở đâu thì đánh dấu ⟦...⟧, không đoán.
type converter struct {
	choices  map[string]string
	personal map[string]string
	needed   map[string]*ChoiceInfo
}

func newConverter(choices, personal map[string]string) *converter {
	c := &converter{choices: choices, personal: personal, needed: map[string]*ChoiceInfo{}}
	if c.choices == nil {
		c.choices = map[string]string{}
	}
	if c.personal == nil {
		c.personal = map[string]string{}
	}
	return c
}

// convert returns Han text; unknown syllables wrapped in ⟦...⟧ and listed.
func convert(s string) (string, []string) { return convertCtx(s, false) }
func convertCtx(s string, isAddress bool) (string, []string) {
	return newConverter(nil, nil).convert(s, isAddress)
}

func (c *converter) noteChoice(core, key, used string) {
	opts := dict.Alternatives[key]
	if len(opts) < 2 {
		return
	}
	if _, ok := c.needed[key]; !ok {
		c.needed[key] = &ChoiceInfo{Khoa: key, Am: core, Options: opts, Chon: used}
	} else {
		c.needed[key].Chon = used
	}
}

func (c *converter) convert(s string, isAddress bool) (string, []string) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		if n >= 1000 && n <= 9999 {
			return hanYear(n), nil
		}
		return hanNumber(n), nil
	}
	words := strings.Fields(s)
	var out strings.Builder
	var unknown []string
	i := 0
	for i < len(words) {
		matched := false
		for span := 3; span >= 2; span-- {
			if i+span <= len(words) {
				key := normalize(strings.Join(words[i:i+span], " "))
				key = strings.Trim(key, ",.;:")
				if v, ok := c.personal[key]; ok {
					out.WriteString(v)
					i += span
					matched = true
					break
				}
				if v, ok := dict.Phrases[key]; ok {
					out.WriteString(v)
					i += span
					matched = true
					break
				}
			}
		}
		if matched {
			continue
		}
		w := words[i]
		i++
		m := punctRe.FindStringSubmatch(w)
		core := m[2]
		if core == "" {
			out.WriteString(w)
			continue
		}
		if n, err := strconv.Atoi(core); err == nil {
			out.WriteString(hanNumber(n))
			continue
		}
		key := normalize(core)
		used := ""
		if v, ok := c.choices[key]; ok && v != "" {
			used = v
		} else if v, ok := c.personal[key]; ok && v != "" {
			used = v
		} else if isAddress && key == "phuong" {
			used = "坊"
		} else if v, ok := dict.Syllables[key]; ok {
			used = v
		}
		if used != "" {
			out.WriteString(used)
			c.noteChoice(core, key, used)
			if strings.ContainsAny(m[3], ",.;") {
				out.WriteString("，")
			}
			continue
		}
		// unknown: mark clearly, never guess; vẫn gợi ý nếu từ điển có
		// danh sách chữ cho âm này (người dùng chọn là hết lạ).
		c.noteChoice(core, key, "")
		out.WriteString("⟦" + core + "⟧")
		unknown = append(unknown, core)
	}
	return out.String(), unknown
}

func (c *converter) choiceList() []ChoiceInfo {
	out := []ChoiceInfo{}
	for _, v := range c.needed {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Khoa < out[j].Khoa })
	return out
}

// ---------- Lunar calendar (Ho Ngoc Duc algorithm, UTC+7) ----------
func jdFromDate(d, m, y int) int {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	return d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045
}
func jdToDate(jd int) (int, int, int) {
	var a, b, c int
	if jd > 2299160 {
		a = jd + 1 + ((4*jd+274277)/146097*3)/4 - 38
	} else {
		a = jd
	}
	b = a + 1524
	c = (20*b - 2442) / 7305
	d := 365*c + c/4
	e := (b - d) * 10000 / 306001
	day := b - d - (306001*e)/10000
	month := e - 1
	if e > 13 {
		month = e - 13
	}
	year := c - 4715
	if month > 2 {
		year--
	}
	return day, month, year
}
func newMoon(k int) float64 {
	T := float64(k) / 1236.85
	T2, T3 := T*T, T*T*T
	dr := math.Pi / 180
	jd1 := 2415020.75933 + 29.53058868*float64(k) + 0.0001178*T2 - 0.000000155*T3
	jd1 += 0.00033 * math.Sin((166.56+132.87*T-0.009173*T2)*dr)
	M := 359.2242 + 29.10535608*float64(k) - 0.0000333*T2 - 0.00000347*T3
	Mpr := 306.0253 + 385.81691806*float64(k) + 0.0107306*T2 + 0.00001236*T3
	F := 21.2964 + 390.67050646*float64(k) - 0.0016528*T2 - 0.00000239*T3
	c := (0.1734-0.000393*T)*math.Sin(M*dr) + 0.0021*math.Sin(2*M*dr) -
		0.4068*math.Sin(Mpr*dr) + 0.0161*math.Sin(2*Mpr*dr) - 0.0004*math.Sin(3*Mpr*dr) +
		0.0104*math.Sin(2*F*dr) - 0.0051*math.Sin((M+Mpr)*dr) - 0.0074*math.Sin((M-Mpr)*dr) +
		0.0004*math.Sin((2*F+M)*dr) - 0.0004*math.Sin((2*F-M)*dr) - 0.0006*math.Sin((2*F+Mpr)*dr) +
		0.0010*math.Sin((2*F-Mpr)*dr) + 0.0005*math.Sin((2*Mpr+M)*dr)
	deltat := 0.0
	if T < -11 {
		deltat = 0.001 + 0.000839*T + 0.0002261*T2 - 0.00000845*T3 - 0.000000081*T*T3
	} else {
		deltat = -0.000278 + 0.000265*T + 0.000262*T2
	}
	return jd1 + c - deltat
}
func sunLongitude(jdn float64) float64 {
	T := (jdn - 2451545.0) / 36525
	T2 := T * T
	dr := math.Pi / 180
	M := 357.52910 + 35999.05030*T - 0.0001559*T2 - 0.00000048*T*T2
	L0 := 280.46645 + 36000.76983*T + 0.0003032*T2
	dl := (1.914600-0.004817*T-0.000014*T2)*math.Sin(M*dr) +
		(0.019993-0.000101*T)*math.Sin(2*M*dr) + 0.000290*math.Sin(3*M*dr)
	L := L0 + dl
	L = L - 360*math.Floor(L/360)
	return L
}
func sunLonSector(dayNumber int, tz float64) int {
	return int(math.Floor(sunLongitude(float64(dayNumber)-0.5-tz/24) / 30))
}
func newMoonDay(k int, tz float64) int {
	return int(math.Floor(newMoon(k) + 0.5 + tz/24))
}
func lunarMonth11(yy int, tz float64) int {
	off := jdFromDate(31, 12, yy) - 2415021
	k := int(math.Floor(float64(off) / 29.530588853))
	nm := newMoonDay(k, tz)
	if sunLonSector(nm, tz) >= 9 {
		nm = newMoonDay(k-1, tz)
	}
	return nm
}
func leapMonthOffset(a11 int, tz float64) int {
	k := int(math.Floor((float64(a11)-2415021.076998695)/29.530588853 + 0.5))
	last, i := 0, 1
	arc := sunLonSector(newMoonDay(k+i, tz), tz)
	for {
		last = arc
		i++
		arc = sunLonSector(newMoonDay(k+i, tz), tz)
		if arc == last || i >= 14 {
			break
		}
	}
	return i - 1
}

type LunarDate struct {
	Day, Month, Year int
	Leap             bool
}

func solarToLunar(d, m, y int) LunarDate {
	tz := 7.0
	dayNumber := jdFromDate(d, m, y)
	k := int(math.Floor((float64(dayNumber) - 2415021.076998695) / 29.530588853))
	monthStart := newMoonDay(k+1, tz)
	if monthStart > dayNumber {
		monthStart = newMoonDay(k, tz)
	}
	a11 := lunarMonth11(y, tz)
	b11 := a11
	lunarYear := y
	// a11 == monthStart nghĩa là đang ở tháng 11 của năm âm lịch y;
	// chỉ khi a11 ở sau monthStart (đầu năm dương, trước Tết) mới lùi năm.
	if a11 > monthStart {
		lunarYear = y - 1
		a11 = lunarMonth11(y-1, tz)
	} else {
		b11 = lunarMonth11(y+1, tz)
	}
	lunarDay := dayNumber - monthStart + 1
	diff := int(math.Floor(float64(monthStart-a11) / 29))
	lunarLeap := false
	lunarMonth := diff + 11
	if b11-a11 > 365 {
		leapOff := leapMonthOffset(a11, tz)
		if diff >= leapOff {
			lunarMonth = diff + 10
			if diff == leapOff {
				lunarLeap = true
			}
		}
	}
	if lunarMonth > 12 {
		lunarMonth -= 12
	}
	// Months 1-10 following month 11/12 belong to the next lunar year.
	if lunarMonth <= 10 && lunarYear == y-1 {
		lunarYear = y
	}
	return LunarDate{lunarDay, lunarMonth, lunarYear, lunarLeap}
}

// ---------- Can chi ----------
var canNames = []string{"Giáp", "Ất", "Bính", "Đinh", "Mậu", "Kỷ", "Canh", "Tân", "Nhâm", "Quý"}
var chiNames = []string{"Tý", "Sửu", "Dần", "Mão", "Thìn", "Tỵ", "Ngọ", "Mùi", "Thân", "Dậu", "Tuất", "Hợi"}
var canHan = []string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}
var chiHan = []string{"子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"}

func canChiYear(y int) (string, string) {
	c, ch := (y+6)%10, (y+8)%12
	return canNames[c] + " " + chiNames[ch], canHan[c] + chiHan[ch]
}
func canChiMonth(lunarMonth, lunarYear int) (string, string) {
	// month 1 = Dần; can of month1 by year can: Giap/Ky->Binh, At/Canh->Mau, Binh/Tan->Canh, Dinh/Nham->Nham, Mau/Quy->Giap
	yc := (lunarYear + 6) % 10
	start := []int{2, 4, 6, 8, 0, 2, 4, 6, 8, 0}[yc]
	c := (start + lunarMonth - 1) % 10
	ch := (lunarMonth + 1) % 12 // month1 -> Dần(2)
	return canNames[c] + " " + chiNames[ch], canHan[c] + chiHan[ch]
}
func canChiDay(d, m, y int) (string, string) {
	jd := jdFromDate(d, m, y)
	c, ch := (jd+9)%10, (jd+1)%12
	return canNames[c] + " " + chiNames[ch], canHan[c] + chiHan[ch]
}

type Computed struct {
	NgayAm        string    `json:"ngay_am"`
	NgayAmHan     string    `json:"ngay_am_han"`
	CanChiNam     string    `json:"can_chi_nam"`
	CanChiThang   string    `json:"can_chi_thang"`
	CanChiNgay    string    `json:"can_chi_ngay"`
	CanChiNamSinh string    `json:"can_chi_nam_sinh"`
	Tuoi          int       `json:"tuoi"`
	Lunar         LunarDate `json:"lunar"`
}

func compute(values map[string]string) Computed {
	var c Computed
	ns, _ := strconv.Atoi(values["nam_sinh"])
	if t, err := time.Parse("2006-01-02", values["ngay_cung"]); err == nil {
		d, m, y := t.Day(), int(t.Month()), t.Year()
		l := solarToLunar(d, m, y)
		c.Lunar = l
		leap := ""
		if l.Leap {
			leap = " (nhuận)"
		}
		ccY, ccYHan := canChiYear(l.Year)
		ccM, _ := canChiMonth(l.Month, l.Year)
		ccD, _ := canChiDay(d, m, y)
		c.CanChiNam, c.CanChiThang, c.CanChiNgay = ccY, ccM, ccD
		c.NgayAm = fmt.Sprintf("Ngày %d tháng %d%s năm %s (âm lịch)", l.Day, l.Month, leap, ccY)
		leapHan := ""
		if l.Leap {
			leapHan = "閏"
		}
		c.NgayAmHan = ccYHan + "年" + leapHan + hanNumber(l.Month) + "月" + hanNumber(l.Day) + "日"
		if ns > 0 {
			c.Tuoi = y - ns + 1
		}
	}
	if ns > 0 {
		cc, _ := canChiYear(ns)
		c.CanChiNamSinh = cc
	}
	return c
}

// ---------- Render ----------
type RenderReq struct {
	TemplateID   string            `json:"template_id"`
	Values       map[string]string `json:"values"`
	WishIDs      []string          `json:"wish_ids"`
	WishFree     string            `json:"wish_free"`
	HanChoices   map[string]string `json:"han_choices,omitempty"`
	PersonalDict map[string]string `json:"personal_dict,omitempty"`
}
type RenderResp struct {
	Segments     []Segment    `json:"segments"`
	Unknown      []string     `json:"unknown"`
	Missing      []string     `json:"missing"`
	Computed     Computed     `json:"computed"`
	Template     Template     `json:"template"`
	ChoiceNeeded []ChoiceInfo `json:"choice_needed"`
}

var placeholderRe = regexp.MustCompile(`\{\{([a-z0-9_]+)\}\}`)

// userTemplates: mẫu người dùng tự tạo/sửa, lưu trong store, tách khỏi
// mẫu tích hợp để không bao giờ ghi đè mất mẫu gốc.
var userTemplates []Template

// updatedTemplates: mẫu chính thức nạp từ gói cập nhật thư viện ký số
// (giai đoạn 3). Mẫu trùng mã với mẫu tích hợp sẽ thay thế bản tích hợp;
// mẫu tự tạo của người dùng không bao giờ bị gói cập nhật ghi đè.
var updatedTemplates []Template

func allTemplates() []Template {
	updated := map[string]Template{}
	for _, t := range updatedTemplates {
		updated[t.ID] = t
	}
	out := make([]Template, 0, len(templates)+len(updatedTemplates)+len(userTemplates))
	seen := map[string]bool{}
	for _, t := range templates {
		if u, ok := updated[t.ID]; ok {
			out = append(out, u)
		} else {
			out = append(out, t)
		}
		seen[t.ID] = true
	}
	for _, t := range updatedTemplates {
		if !seen[t.ID] {
			out = append(out, t)
			seen[t.ID] = true
		}
	}
	out = append(out, userTemplates...)
	return out
}

func findTemplate(id string) *Template {
	for i := range userTemplates {
		if userTemplates[i].ID == id {
			return &userTemplates[i]
		}
	}
	for i := range updatedTemplates {
		if updatedTemplates[i].ID == id {
			return &updatedTemplates[i]
		}
	}
	for i := range templates {
		if templates[i].ID == id {
			return &templates[i]
		}
	}
	return nil
}

// isBuiltinID: mẫu tích hợp hoặc mẫu chính thức từ gói cập nhật —
// sửa các mẫu này luôn tạo bản sao riêng, không ghi đè bản gốc.
func isBuiltinID(id string) bool {
	for _, t := range templates {
		if t.ID == id {
			return true
		}
	}
	for _, t := range updatedTemplates {
		if t.ID == id {
			return true
		}
	}
	return false
}

func render(req RenderReq) RenderResp {
	tpl := findTemplate(req.TemplateID)
	resp := RenderResp{Unknown: []string{}, Missing: []string{}}
	if tpl == nil {
		return resp
	}
	resp.Template = *tpl
	comp := compute(req.Values)
	resp.Computed = comp
	for _, f := range tpl.Truong {
		if f.BatBuoc && strings.TrimSpace(req.Values[f.Khoa]) == "" {
			resp.Missing = append(resp.Missing, f.Nhan)
		}
	}
	// wishes
	var wishHan, wishPhien, wishVI []string
	for _, id := range req.WishIDs {
		for _, w := range wishes {
			if w.ID == id {
				wishHan = append(wishHan, w.Han)
				wishPhien = append(wishPhien, w.PhienAm)
				wishVI = append(wishVI, w.VI)
			}
		}
	}
	if strings.TrimSpace(req.WishFree) != "" {
		wishVI = append(wishVI, strings.TrimSpace(req.WishFree))
		wishHan = append(wishHan, "⟦nguyện vọng tự do — chờ bổ sung bản Hán⟧")
	}
	unknownSet := map[string]bool{}
	conv := newConverter(req.HanChoices, req.PersonalDict)
	sub := func(text, layer string) string {
		return placeholderRe.ReplaceAllStringFunc(text, func(ph string) string {
			key := placeholderRe.FindStringSubmatch(ph)[1]
			switch key {
			case "nguyen_vong":
				if layer == "han" {
					return strings.Join(wishHan, "")
				} else if layer == "phien" {
					return strings.Join(wishPhien, " ")
				}
				return strings.Join(wishVI, " ")
			case "ngay_am":
				if layer == "han" {
					return comp.NgayAmHan
				}
				return comp.NgayAm
			case "tuoi":
				if comp.Tuoi > 0 {
					if layer == "han" {
						return hanNumber(comp.Tuoi)
					}
					return strconv.Itoa(comp.Tuoi)
				}
				return "…"
			case "nam_sinh":
				v := req.Values[key]
				if layer == "han" {
					if n, err := strconv.Atoi(v); err == nil {
						return hanYear(n)
					}
				}
				return v
			default:
				v := strings.TrimSpace(req.Values[key])
				if v == "" {
					return ""
				}
				if layer == "han" {
					h, unk := conv.convert(v, strings.Contains(key, "dia_chi") || key == "noi_cung" || key == "dia_diem")
					for _, u := range unk {
						unknownSet[u] = true
					}
					return h
				}
				return v
			}
		})
	}
	for _, s := range tpl.Doan {
		seg := Segment{Han: sub(s.Han, "han"), PhienAm: sub(s.PhienAm, "phien"), DichNghia: sub(s.DichNghia, "vi")}
		if strings.TrimSpace(seg.Han+seg.PhienAm+seg.DichNghia) == "" {
			continue
		}
		resp.Segments = append(resp.Segments, seg)
	}
	for u := range unknownSet {
		resp.Unknown = append(resp.Unknown, u)
	}
	sort.Strings(resp.Unknown)
	resp.ChoiceNeeded = conv.choiceList()
	return resp
}

// ---------- Storage ----------

// Settings: cấu hình sửa được trong khu quản trị (giai đoạn 3).
type Settings struct {
	PlanPrices    map[string]int64  `json:"plan_prices,omitempty"`    // giá tạm, Phùng chốt sau
	PurchaseInfo  map[string]string `json:"purchase_info,omitempty"`  // liên hệ mua bản quyền
	UpdateURL     string            `json:"update_url,omitempty"`     // URL gói cập nhật mẫu
	RevocationURL string            `json:"revocation_url,omitempty"` // URL danh sách thu hồi
}

type Customer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
	Note    string `json:"note,omitempty"`
	Created int64  `json:"created_at"`
}

// IssuedKey: sổ key đã cấp trong khu quản trị (chỉ máy của Phùng có).
type IssuedKey struct {
	LicenseID     string `json:"license_id"`
	CustomerID    string `json:"customer_id,omitempty"`
	Customer      string `json:"customer"`
	Plan          string `json:"plan"`
	MachineID     string `json:"machine_id"`
	Key           string `json:"key"`
	IssuedAt      int64  `json:"issued_at"`
	ExpiresAt     int64  `json:"expires_at"`
	Revoked       bool   `json:"revoked,omitempty"`
	TransferOf    string `json:"transfer_of,omitempty"`
	TransferCount int    `json:"transfer_count,omitempty"`
	TransferredTo string `json:"transferred_to,omitempty"`
}

// LibraryLog: một lần cập nhật thư viện mẫu.
type LibraryLog struct {
	Version string `json:"version"`
	At      int64  `json:"at"`
	Count   int    `json:"count"`
	Note    string `json:"note,omitempty"`
	Source  string `json:"source,omitempty"` // file / online / rollback
}

// LibraryBackup: bản thư viện chính thức trước lần cập nhật gần nhất,
// để khôi phục (rollback) khi gói mới có vấn đề.
type LibraryBackup struct {
	Version   string     `json:"version"`
	Templates []Template `json:"templates"`
	SavedAt   int64      `json:"saved_at"`
}

type Store struct {
	Profiles      []map[string]any  `json:"profiles"`
	History       []map[string]any  `json:"history"`
	UserTemplates []Template        `json:"user_templates,omitempty"`
	PersonalDict  map[string]string `json:"personal_dict,omitempty"`

	// Giai đoạn 3: bản quyền + cập nhật mẫu. Dữ liệu v0.1/v0.2 không có
	// các trường này vẫn nạp được (giá trị rỗng = dùng thử từ lần chạy đầu).
	TrialStart         int64          `json:"trial_start,omitempty"`
	LicenseKey         string         `json:"license_key,omitempty"`
	RevokedIDs         []string       `json:"revoked_ids,omitempty"`
	RevocationIssuedAt int64          `json:"revocation_issued_at,omitempty"`
	Customers          []Customer     `json:"customers,omitempty"`
	IssuedKeys         []IssuedKey    `json:"issued_keys,omitempty"`
	Settings           Settings       `json:"settings,omitempty"`
	LibraryVersion     string         `json:"library_version,omitempty"`
	UpdatedTemplates   []Template     `json:"updated_templates,omitempty"`
	LibraryHistory     []LibraryLog   `json:"library_history,omitempty"`
	LibraryBackup      *LibraryBackup `json:"library_backup,omitempty"`

	// Giai đoạn 4: cấu hình AI tuỳ chọn. API key chỉ lưu trên máy này;
	// /api/store không trao đổi trường này nên không vào file sao lưu.
	AI AISettings `json:"ai,omitempty"`
}

// plansWithPrices: gói bản quyền kèm giá hiện tại (mặc định tạm hoặc
// giá Phùng đã sửa trong quản trị).
func (s Store) plansWithPrices() []Plan {
	out := make([]Plan, len(defaultPlans))
	copy(out, defaultPlans)
	for i := range out {
		if v, ok := s.Settings.PlanPrices[out[i].ID]; ok && v >= 0 {
			out[i].PriceVND = v
		}
	}
	return out
}

func (s Store) purchaseInfo() map[string]string {
	out := map[string]string{}
	for k, v := range defaultPurchaseInfo {
		out[k] = v
	}
	for k, v := range s.Settings.PurchaseInfo {
		out[k] = v
	}
	return out
}

var storeMu sync.Mutex
var dataDir string

func storePath() string { return filepath.Join(dataDir, "quangdev-so-data.json") }
func loadStore() Store {
	var s Store
	if b, err := os.ReadFile(storePath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Profiles == nil {
		s.Profiles = []map[string]any{}
	}
	if s.History == nil {
		s.History = []map[string]any{}
	}
	if s.UserTemplates == nil {
		s.UserTemplates = []Template{}
	}
	if s.PersonalDict == nil {
		s.PersonalDict = map[string]string{}
	}
	if s.UpdatedTemplates == nil {
		s.UpdatedTemplates = []Template{}
	}
	if s.LibraryVersion == "" {
		s.LibraryVersion = builtinLibraryVersion
	}
	return s
}

// syncGlobals nạp mẫu tự tạo + mẫu cập nhật chính thức từ store vào bộ nhớ.
func syncGlobals(s Store) {
	userTemplates = s.UserTemplates
	updatedTemplates = s.UpdatedTemplates
}

// fallbackDataDir là nơi lưu dự phòng bền vững: %APPDATA%\QuangDevSo trên
// Windows, ~/.quangdev-so trên hệ khác. Dùng khi exe chạy trong thư mục tạm
// của trình giải nén (WinRAR/zip) hoặc thư mục cạnh exe không ghi được.
func fallbackDataDir() string {
	if runtime.GOOS == "windows" {
		if app := os.Getenv("APPDATA"); app != "" {
			return filepath.Join(app, "QuangDevSo")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".quangdev-so")
}

// fallbackDirOverride chỉ dùng trong test để trỏ thư mục dự phòng vào TempDir.
var fallbackDirOverride string

func effectiveFallbackDir() string {
	if fallbackDirOverride != "" {
		return fallbackDirOverride
	}
	return fallbackDataDir()
}

// isTempExtractPath nhận diện exe đang nằm trong thư mục tạm của trình giải
// nén: WinRAR giải nén tạm vào ...\Temp\Rar$EXa....rartemp\..., các trình
// khác cũng hay chạy exe ngay trong thư mục Temp của Windows. Thư mục đó bị
// xóa bất cứ lúc nào nên không được lưu dữ liệu cạnh exe ở đó.
func isTempExtractPath(path, tempRoot string) bool {
	norm := func(p string) string {
		return strings.ToLower(strings.ReplaceAll(filepath.Clean(p), "\\", "/"))
	}
	p := norm(path)
	if strings.Contains(p, "rar$") || strings.Contains(p, ".rartemp/") {
		return true
	}
	if strings.Contains(p, "/appdata/local/temp/") {
		return true
	}
	if tempRoot != "" {
		t := norm(tempRoot)
		if p == t || strings.HasPrefix(p, t+"/") {
			return true
		}
	}
	return false
}

func writeStoreTo(dir string, b []byte) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "quangdev-so-data.json"), b, 0644)
}

// saveStore tự tạo lại thư mục dữ liệu trước khi ghi (thư mục có thể đã bị
// xóa, ví dụ thư mục tạm của WinRAR). Ghi thất bại thì chuyển sang thư mục
// dự phòng %APPDATA%\QuangDevSo và dùng luôn nơi đó cho các lần sau.
func saveStore(s Store) error {
	b, _ := json.MarshalIndent(s, "", " ")
	if dataDir == "" {
		dataDir = effectiveFallbackDir()
	}
	err := writeStoreTo(dataDir, b)
	if err == nil {
		return nil
	}
	fb := effectiveFallbackDir()
	if fb != dataDir {
		if err2 := writeStoreTo(fb, b); err2 == nil {
			dataDir = fb
			return nil
		} else {
			return fmt.Errorf("không lưu được dữ liệu vào %s (%v) và thư mục dự phòng %s (%v). Hãy giải nén phần mềm ra thư mục thật (ví dụ Desktop hoặc ổ D:) rồi chạy lại, đừng chạy trực tiếp trong file nén", dataDir, err, fb, err2)
		}
	}
	return fmt.Errorf("không lưu được dữ liệu vào %s (%v). Hãy giải nén phần mềm ra thư mục thật (ví dụ Desktop hoặc ổ D:) rồi chạy lại, đừng chạy trực tiếp trong file nén", dataDir, err)
}
func pickDataDir() string {
	if d := os.Getenv("QUANGDEV_SO_DATA"); d != "" {
		_ = os.MkdirAll(d, 0755)
		return d
	}
	exe, err := os.Executable()
	if err == nil && !isTempExtractPath(exe, os.TempDir()) {
		dir := filepath.Join(filepath.Dir(exe), "QuangDevSo-data")
		if os.MkdirAll(dir, 0755) == nil {
			probe := filepath.Join(dir, ".probe")
			if os.WriteFile(probe, []byte("ok"), 0644) == nil {
				_ = os.Remove(probe)
				return dir
			}
		}
	}
	// Exe trong thư mục tạm giải nén hoặc cạnh exe không ghi được:
	// lưu vào %APPDATA%\QuangDevSo để dữ liệu không mất theo thư mục tạm.
	dir := effectiveFallbackDir()
	_ = os.MkdirAll(dir, 0755)
	return dir
}

// ---------- Thư viện mẫu người dùng (giai đoạn 2) ----------
var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
var validStatus = map[string]bool{
	"nhap": true, "da-duyet": true, "chinh-thuc": true,
	"nhap-cho-duyet": true, "cho-noi-dung-chuan": true,
}

func validateTemplate(t Template) error {
	if !slugRe.MatchString(t.ID) {
		return fmt.Errorf("mã mẫu chỉ gồm chữ thường không dấu, số, gạch ngang")
	}
	if strings.TrimSpace(t.Ten) == "" {
		return fmt.Errorf("mẫu phải có tên")
	}
	if t.TrangThai == "" {
		t.TrangThai = "nhap"
	}
	if !validStatus[t.TrangThai] {
		return fmt.Errorf("trạng thái mẫu không hợp lệ: %s", t.TrangThai)
	}
	seen := map[string]bool{}
	for _, f := range t.Truong {
		if !slugRe.MatchString(f.Khoa) {
			return fmt.Errorf("khóa trường không hợp lệ: %s", f.Khoa)
		}
		if seen[f.Khoa] {
			return fmt.Errorf("khóa trường bị trùng: %s", f.Khoa)
		}
		seen[f.Khoa] = true
	}
	return nil
}

// uniqueUserID: mẫu sửa từ mẫu tích hợp luôn thành bản sao riêng,
// không ghi đè mẫu gốc.
func uniqueUserID(base string, existing []Template) string {
	id := base + "-tu-tao"
	for n := 2; ; n++ {
		taken := isBuiltinID(id)
		for _, t := range existing {
			if t.ID == id {
				taken = true
			}
		}
		if !taken {
			return id
		}
		id = fmt.Sprintf("%s-tu-tao-%d", base, n)
	}
}

// saveUserTemplate thêm mới hoặc cập nhật một mẫu người dùng trong store.
// Trả về mẫu đã lưu (id có thể đã đổi nếu trùng mẫu tích hợp).
func saveUserTemplate(store *Store, t Template) (Template, error) {
	if err := validateTemplate(t); err != nil {
		return t, err
	}
	if t.TrangThai == "" {
		t.TrangThai = "nhap"
	}
	t.TuTao = true
	t.NgayCapNhat = time.Now().Format("2006-01-02")
	if isBuiltinID(t.ID) {
		t.ID = uniqueUserID(t.ID, store.UserTemplates)
	}
	for i := range store.UserTemplates {
		if store.UserTemplates[i].ID == t.ID {
			store.UserTemplates[i] = t
			return t, nil
		}
	}
	store.UserTemplates = append(store.UserTemplates, t)
	return t, nil
}

func deleteUserTemplate(store *Store, id string) bool {
	for i := range store.UserTemplates {
		if store.UserTemplates[i].ID == id {
			store.UserTemplates = append(store.UserTemplates[:i], store.UserTemplates[i+1:]...)
			return true
		}
	}
	return false
}

// Gói thư viện mẫu để xuất/nhập giữa các máy. Chỉ chứa mẫu người dùng;
// mẫu tích hợp đã có sẵn trong phần mềm ở mọi máy.
type TemplatePack struct {
	Loai      string     `json:"loai"`
	PhienBan  int        `json:"phien_ban"`
	XuatLuc   string     `json:"xuat_luc"`
	Templates []Template `json:"templates"`
}

func exportPack(store Store) TemplatePack {
	tpls := store.UserTemplates
	if tpls == nil {
		tpls = []Template{}
	}
	return TemplatePack{Loai: "quangdev-so-thu-vien-mau", PhienBan: 1,
		XuatLuc: time.Now().Format(time.RFC3339), Templates: tpls}
}

// importPack gộp gói mẫu vào store: mẫu trùng id người dùng thì cập nhật,
// mẫu trùng id tích hợp thì thành bản sao riêng. Trả về số thêm/cập nhật/bỏ qua.
func importPack(store *Store, pack TemplatePack) (added, updated, skipped int) {
	for _, t := range pack.Templates {
		if err := validateTemplate(t); err != nil {
			skipped++
			continue
		}
		t.TuTao = true
		if isBuiltinID(t.ID) {
			t.ID = uniqueUserID(t.ID, store.UserTemplates)
		}
		found := false
		for i := range store.UserTemplates {
			if store.UserTemplates[i].ID == t.ID {
				store.UserTemplates[i] = t
				updated++
				found = true
				break
			}
		}
		if !found {
			store.UserTemplates = append(store.UserTemplates, t)
			added++
		}
	}
	return
}

// ---------- Khổ giấy ----------
type Paper struct {
	W float64 `json:"w_mm"`
	H float64 `json:"h_mm"`
}

// normalizePaper: mặc định A4, kẹp kích thước trong khoảng in được.
func normalizePaper(p Paper) Paper {
	if p.W <= 0 || p.H <= 0 {
		return Paper{W: 210, H: 297}
	}
	clamp := func(v float64) float64 {
		if v < 50 {
			return 50
		}
		if v > 600 {
			return 600
		}
		return v
	}
	return Paper{W: clamp(p.W), H: clamp(p.H)}
}

// ---------- HTTP ----------
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	dataDir = pickDataDir()
	bootStore := loadStore()
	if bootStore.TrialStart == 0 {
		// Lần chạy đầu (kể cả nâng cấp từ v0.1/v0.2): bắt đầu 30 ngày dùng thử.
		bootStore.TrialStart = time.Now().Unix()
		_ = saveStore(bootStore)
	}
	syncGlobals(bootStore)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", healthHandler)
	mux.HandleFunc("/api/shutdown", shutdownHandler)
	mux.HandleFunc("/api/shortcut/repair", shortcutRepairHandler)
	registerPhase3(mux)
	registerPhase4(mux)
	registerV06Review(mux)
	registerV06UpdateCheck(mux)
	registerV06Reminders(mux)
	registerV06Import(mux)
	registerV06Print(mux)
	registerV06Sales(mux)
	registerV06Sync(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Nhúng mã phiên để nút "Thoát phần mềm" gọi được endpoint tắt;
		// trang web khác không biết mã này nên không tắt hộ được.
		page := strings.Replace(string(indexHTML), "__QDS_SESSION__", sessionToken, 1)
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(logoPNG)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(logoICO)
	})
	mux.HandleFunc("/han-subset.woff2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(hanFontWOFF2)
	})
	mux.HandleFunc("/api/templates", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"templates": allTemplates(), "wishes": wishes})
	})
	mux.HandleFunc("/api/templates/save", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var t Template
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if templateReviewLocked(t.ID) {
			http.Error(w, "Mẫu đã duyệt nên bị khóa sửa. Muốn sửa, quản trị đưa mẫu về trạng thái nháp trong mục Duyệt mẫu trước.", 423)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		saved, err := saveUserTemplate(&store, t)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		syncGlobals(store)
		writeJSON(w, map[string]any{"ok": true, "template": saved})
	}))
	mux.HandleFunc("/api/templates/delete", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if isBuiltinID(in.ID) {
			http.Error(w, "Không xóa được mẫu tích hợp; mẫu gốc luôn được giữ.", 400)
			return
		}
		if templateReviewLocked(in.ID) {
			http.Error(w, "Mẫu đã duyệt nên bị khóa xóa. Muốn xóa, quản trị đưa mẫu về trạng thái nháp trong mục Duyệt mẫu trước.", 423)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if !deleteUserTemplate(&store, in.ID) {
			http.Error(w, "Không tìm thấy mẫu người dùng này.", 404)
			return
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		syncGlobals(store)
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/templates/export", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		defer storeMu.Unlock()
		w.Header().Set("Content-Disposition", "attachment; filename=quangdev-so-thu-vien-mau.json")
		writeJSON(w, exportPack(loadStore()))
	}))
	mux.HandleFunc("/api/templates/import", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var pack TemplatePack
		if err := json.NewDecoder(r.Body).Decode(&pack); err != nil {
			http.Error(w, "File gói mẫu không đúng định dạng JSON.", 400)
			return
		}
		if len(pack.Templates) == 0 {
			http.Error(w, "Gói mẫu trống, không có mẫu nào để nhập.", 400)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		added, updated, skipped := importPack(&store, pack)
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		syncGlobals(store)
		writeJSON(w, map[string]any{"ok": true, "added": added, "updated": updated, "skipped": skipped})
	}))
	mux.HandleFunc("/api/export-docx", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			RenderReq
			Mode        string `json:"mode"`
			ShowPhien   bool   `json:"show_phien"`
			Yellow      bool   `json:"yellow"`
			Paper       Paper  `json:"paper"`
			FromHistory bool   `json:"from_history"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		// Hết hạn bản quyền: khóa viết sớ mới, in/xuất lại từ lịch sử vẫn được.
		if err := requireWrite(loadStore(), in.FromHistory, time.Now()); err != nil {
			http.Error(w, err.Error(), 423)
			return
		}
		resp := render(in.RenderReq)
		if len(resp.Missing) > 0 {
			http.Error(w, "Còn thiếu thông tin bắt buộc: "+strings.Join(resp.Missing, ", "), 400)
			return
		}
		data, err := buildDocx(resp, in.Mode, in.ShowPhien, in.Yellow, normalizePaper(in.Paper))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		name := "quangdev-so"
		if resp.Template.ID != "" {
			name = resp.Template.ID
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
		w.Header().Set("Content-Disposition", "attachment; filename="+name+".docx")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/api/render", func(w http.ResponseWriter, r *http.Request) {
		var req RenderReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeJSON(w, render(req))
	})
	mux.HandleFunc("/api/calc", func(w http.ResponseWriter, r *http.Request) {
		var values map[string]string
		_ = json.NewDecoder(r.Body).Decode(&values)
		writeJSON(w, compute(values))
	})
	mux.HandleFunc("/api/convert", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text         string            `json:"text"`
			HanChoices   map[string]string `json:"han_choices,omitempty"`
			PersonalDict map[string]string `json:"personal_dict,omitempty"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		conv := newConverter(in.HanChoices, in.PersonalDict)
		h, unk := conv.convert(in.Text, false)
		writeJSON(w, map[string]any{"han": h, "unknown": unk, "choice_needed": conv.choiceList()})
	})
	// /api/store chỉ trao đổi dữ liệu người dùng (hồ sơ, lịch sử, mẫu tự
	// tạo, từ điển cá nhân). Sổ khách hàng/key đã cấp, key kích hoạt và
	// cài đặt quản trị không đi qua API này; khôi phục sao lưu cũng không
	// ghi đè các phần đó.
	mux.HandleFunc("/api/store", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		defer storeMu.Unlock()
		if r.Method == http.MethodPost {
			var s Store
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			cur := loadStore()
			cur.Profiles = s.Profiles
			cur.History = s.History
			cur.UserTemplates = s.UserTemplates
			cur.PersonalDict = s.PersonalDict
			if err := saveStore(cur); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			syncGlobals(cur)
			writeJSON(w, map[string]bool{"ok": true})
			return
		}
		s := loadStore()
		writeJSON(w, map[string]any{
			"profiles": s.Profiles, "history": s.History,
			"user_templates": s.UserTemplates, "personal_dict": s.PersonalDict,
		})
	})
	startPort := 8791
	if v := os.Getenv("PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			startPort = n
		}
	}
	startupLog("Khởi động %s v%s, thư mục dữ liệu: %s", appName, appVersion, dataDir)
	ln, port, existingPort, existingVersion, err := chooseListener(startPort, 10)
	if err != nil {
		startupLog("Lỗi khởi động: %v", err)
		showMessageBox(appName,
			"QuangDev Sớ không khởi động được vì các cổng 8791–8800 đều đang bị chương trình khác chiếm.\n\n"+
				"Hãy đóng bớt chương trình đang chạy, hoặc mở Task Manager đóng QuangDevSo.exe cũ rồi chạy lại.\n\n"+
				"Chi tiết lỗi: "+err.Error())
		os.Exit(1)
	}
	if existingPort > 0 {
		url := fmt.Sprintf("http://127.0.0.1:%d", existingPort)
		ver := existingVersion
		if ver == "" {
			ver = "cũ (trước v0.4.2)"
		}
		startupLog("Đã có %s bản %s đang chạy tại %s; mở trình duyệt tới bản đó, không chạy thêm.", appName, ver, url)
		openBrowserOrWarn(url)
		if existingVersion != appVersion {
			showMessageBox(appName,
				"Một bản QuangDev Sớ "+ver+" đang chạy sẵn tại "+url+" nên bản mới chưa khởi động.\n\n"+
					"Muốn dùng bản v"+appVersion+": mở Task Manager, đóng QuangDevSo.exe đang chạy, rồi bấm chạy lại file mới.")
		}
		return
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := "http://" + addr
	startupLog("%s v%s đang chạy tại %s", appName, appVersion, url)
	srv := &http.Server{Handler: mux}
	requestShutdown = func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	go openBrowserOrWarn(url)
	if err := srv.Serve(ln); err != nil {
		if err == http.ErrServerClosed {
			// Người dùng bấm "Thoát phần mềm": thoát hẳn, cổng đã trống
			// nên bấm exe chạy lại ngay được.
			startupLog("Đã thoát hẳn %s, cổng %d đã được giải phóng.", appName, port)
			return
		}
		startupLog("Lỗi máy chủ: %v", err)
		showMessageBox(appName,
			"QuangDev Sớ gặp lỗi và phải dừng.\n\n"+
				"Hãy chạy lại phần mềm; nếu vẫn lỗi, mở tay địa chỉ "+url+
				" hoặc đóng QuangDevSo.exe trong Task Manager rồi chạy lại.\n\nChi tiết: "+err.Error())
		os.Exit(1)
	}
}
