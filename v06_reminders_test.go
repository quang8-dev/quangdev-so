package main

// Test v0.6 hạng mục 6: nhắc lịch lễ tự động + thủ công.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func v06TestDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestV06LunarToSolarKnownDates(t *testing.T) {
	cases := []struct {
		day, month, year int
		want             string
	}{
		{1, 1, 2025, "2025-01-29"},  // Tết Ất Tỵ
		{1, 1, 2026, "2026-02-17"},  // Tết Bính Ngọ
		{15, 8, 2025, "2025-10-06"}, // Trung thu 2025
		{10, 3, 2026, "2026-04-26"}, // Giỗ Tổ Hùng Vương 2026
		{15, 1, 2026, "2026-03-03"}, // Rằm tháng Giêng 2026
	}
	for _, c := range cases {
		solar, ok, adj := v06LunarToSolar(c.day, c.month, c.year, false)
		if !ok || adj || solar.Format("2006-01-02") != c.want {
			t.Fatalf("âm %d/%d/%d -> %s (ok=%v adj=%v), muốn %s",
				c.day, c.month, c.year, solar.Format("2006-01-02"), ok, adj, c.want)
		}
	}
	// Ngày 30 tháng thiếu phải lùi về 29 và báo adjusted.
	found := false
	for y := 2024; y <= 2028 && !found; y++ {
		for m := 1; m <= 12; m++ {
			if _, ok := v06LunarToSolarExact(30, m, y, false); !ok {
				solar, ok2, adj := v06LunarToSolar(30, m, y, false)
				if !ok2 || !adj {
					t.Fatalf("30/%d/%d âm: muốn lùi 29, được ok=%v adj=%v", m, y, ok2, adj)
				}
				if l := solarToLunar(solar.Day(), int(solar.Month()), solar.Year()); l.Day != 29 {
					t.Fatalf("30/%d/%d âm lùi sai: %+v", m, y, l)
				}
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("không tìm thấy tháng thiếu để kiểm tra lùi ngày 30")
	}
}

func TestV06LunarSolarRoundTrip(t *testing.T) {
	day := v06TestDate(2024, 1, 1)
	end := v06TestDate(2028, 12, 31)
	for !day.After(end) {
		l := solarToLunar(day.Day(), int(day.Month()), day.Year())
		back, ok, adj := v06LunarToSolar(l.Day, l.Month, l.Year, l.Leap)
		if !ok || adj || !back.Equal(day) {
			t.Fatalf("vòng tròn %s -> âm %+v -> %s (ok=%v adj=%v)",
				day.Format("2006-01-02"), l, back.Format("2006-01-02"), ok, adj)
		}
		day = day.AddDate(0, 0, 1)
	}
}

func TestV06ParseNgayMat(t *testing.T) {
	cases := []struct {
		raw         string
		ok          bool
		kieu        string
		ngay, thang int
		nam         int
	}{
		{"15/8/2020 âm lịch", true, "am", 15, 8, 2020},
		{"15/8/2020 dương lịch", true, "duong", 15, 8, 2020},
		{"15/8/2020", true, "", 15, 8, 2020},
		{"15/8", true, "", 15, 8, 0},
		{"2020-08-15", true, "duong", 15, 8, 2020},
		{"ngày 15 tháng 8 năm 2020", true, "", 15, 8, 2020},
		{"rằm tháng 7 năm 2020", true, "am", 15, 7, 2020},
		{"mùng một tháng Giêng năm 2021", true, "am", 1, 1, 2021},
		{"mùng 10 tháng 3 âm lịch", true, "am", 10, 3, 0},
		{"23 tháng Chạp năm 2019", true, "am", 23, 12, 2019},
		{"không nhớ rõ", false, "", 0, 0, 0},
		{"32/13/2020", false, "", 0, 0, 0},
		{"", false, "", 0, 0, 0},
	}
	for _, c := range cases {
		got := v06ParseNgayMat(c.raw)
		if got.OK != c.ok || (c.ok && (got.Kieu != c.kieu || got.Ngay != c.ngay ||
			got.Thang != c.thang || got.Nam != c.nam)) {
			t.Fatalf("parse %q = %+v, muốn ok=%v kieu=%q %d/%d/%d",
				c.raw, got, c.ok, c.kieu, c.ngay, c.thang, c.nam)
		}
	}
}

func TestV06ParsePlaceFestival(t *testing.T) {
	byID := map[string]Place{}
	for _, p := range places {
		byID[p.ID] = p
	}
	cases := []struct {
		id          string
		ok          bool
		kieu        string
		ngay, thang int
	}{
		{"den-hung", true, "am", 10, 3},
		{"phu-day", true, "am", 3, 3},
		{"tay-thien", true, "am", 15, 2},        // 15 đến 17 tháng 2
		{"ngu-hanh-son", true, "am", 19, 2},     // Quán Thế Âm 19/2 âm
		{"con-son-kiep-bac", true, "am", 20, 8}, // giỗ Trần Hưng Đạo 20/8 âm
		{"con-dao", true, "duong", 23, 1},       // giỗ chị Võ Thị Sáu dương lịch
		{"thanh-dia-la-vang", true, "duong", 15, 8},
		{"mieu-ba-chua-xu", true, "am", 23, 4}, // 23 đến 27 tháng 4
		{"dinh-cau", true, "am", 15, 10},       // 15–16 tháng 10
		{"my-son", false, "", 0, 0},            // tháng Chăm lịch, không ngày cụ thể
		{"chua-mot-cot", false, "", 0, 0},      // rằm/mùng một chung chung
	}
	for _, c := range cases {
		p, exists := byID[c.id]
		if !exists {
			t.Fatalf("places.json thiếu điểm %s", c.id)
		}
		f, ok := v06ParsePlaceFestival(p)
		if ok != c.ok || (ok && (f.Kieu != c.kieu || f.Ngay != c.ngay || f.Thang != c.thang)) {
			t.Fatalf("lễ %s (%q) = %+v ok=%v, muốn ok=%v %s %d/%d",
				c.id, p.LeHoi, f, ok, c.ok, c.kieu, c.ngay, c.thang)
		}
	}
}

func v06FindReminder(list []v06Reminder, loai, titlePart string) *v06Reminder {
	for i := range list {
		if list[i].Loai == loai && strings.Contains(list[i].TieuDe, titlePart) {
			return &list[i]
		}
	}
	return nil
}

func TestV06GenerateGioAndRamMungMot(t *testing.T) {
	store := Store{Profiles: []map[string]any{{
		"ho_ten": "Nguyễn Văn A", "nam_sinh": "1980", "dia_chi": "Hà Nội",
		"nguoi_mat": "Nguyễn Văn B", "ngay_mat": "15/8/2020 âm lịch",
		"quan_he": "cha",
	}}}
	// Giỗ 15/8 âm 2026 = Trung thu 2026; lấy today trước đó 10 ngày.
	gio, ok, _ := v06LunarToSolar(15, 8, 2026, false)
	if !ok {
		t.Fatal("không tính được ngày giỗ mẫu")
	}
	today := gio.AddDate(0, 0, -10)
	list, warnings := v06GenerateReminders(store, v06ReminderFile{}, today, 60)
	if len(warnings) != 0 {
		t.Fatalf("không muốn cảnh báo, được %v", warnings)
	}
	r := v06FindReminder(list, "gio", "Nguyễn Văn B")
	if r == nil {
		t.Fatalf("thiếu nhắc giỗ trong %+v", list)
	}
	if r.NgayDuong != gio.Format("2006-01-02") || r.TemplateID != "so-gio" ||
		r.VanKhanID != "gio-gia-tien" || r.Values["nguoi_mat"] != "Nguyễn Văn B" ||
		r.Values["ngay_cung"] != r.NgayDuong || r.Values["ho_ten"] != "Nguyễn Văn A" {
		t.Fatalf("nhắc giỗ sai: %+v", r)
	}
	if r.ConBaoNhieuNgay != 10 || r.TrangThai != "sap-toi" {
		t.Fatalf("đếm ngày giỗ sai: %+v", r)
	}
	// Rằm/mùng một trong 60 ngày: ít nhất 3 lần, đúng mẫu.
	count := 0
	for _, rem := range list {
		if rem.Loai == "ram-mung-mot" {
			count++
			if rem.TemplateID == "" || rem.VanKhanID == "" && rem.TemplateID == "so-ram-mung-mot" {
				t.Fatalf("nhắc rằm/mùng một thiếu mẫu gợi ý: %+v", rem)
			}
		}
	}
	if count < 3 {
		t.Fatalf("60 ngày phải có ít nhất 3 rằm/mùng một, được %d", count)
	}
	// Rằm tháng 8 là Trung thu, mẫu riêng.
	if v06FindReminder(list, "ram-mung-mot", "Trung thu") == nil {
		t.Fatal("thiếu nhắc Trung thu rằm tháng 8")
	}
	// Danh sách sắp xếp tăng dần theo ngày.
	for i := 1; i < len(list); i++ {
		if list[i].NgayDuong < list[i-1].NgayDuong {
			t.Fatalf("danh sách chưa sắp xếp: %s trước %s", list[i-1].NgayDuong, list[i].NgayDuong)
		}
	}
}

func TestV06Generate49And100AndGioDau(t *testing.T) {
	today := v06TestDate(2026, 12, 26)
	death := today.AddDate(0, 0, -40) // mất 40 ngày trước
	store := Store{Profiles: []map[string]any{{
		"ho_ten": "Trần Thị C", "nguoi_mat": "Trần Văn D",
		"ngay_mat": death.Format("2006-01-02"), // ISO = dương lịch
	}}}
	list, _ := v06GenerateReminders(store, v06ReminderFile{}, today, 60)
	r49 := v06FindReminder(list, "cung-49", "Trần Văn D")
	r100 := v06FindReminder(list, "cung-100", "Trần Văn D")
	if r49 == nil || r100 == nil {
		t.Fatalf("thiếu nhắc 49/100: 49=%v 100=%v", r49, r100)
	}
	if want := death.AddDate(0, 0, 48).Format("2006-01-02"); r49.NgayDuong != want ||
		r49.TemplateID != "so-cung-49-ngay" {
		t.Fatalf("nhắc 49 sai: %+v muốn ngày %s", r49, want)
	}
	if want := death.AddDate(0, 0, 99).Format("2006-01-02"); r100.NgayDuong != want ||
		r100.TemplateID != "so-cung-100-ngay" {
		t.Fatalf("nhắc 100 sai: %+v muốn ngày %s", r100, want)
	}
	// Giỗ đầu: mất năm ngoái theo âm, giỗ năm nay dùng mẫu tiểu tường.
	lunarDeath := solarToLunar(death.Day(), int(death.Month()), death.Year())
	gioDau, ok, _ := v06LunarToSolar(lunarDeath.Day, lunarDeath.Month, lunarDeath.Year+1, lunarDeath.Leap)
	if !ok {
		t.Fatal("không tính được giỗ đầu mẫu")
	}
	list2, _ := v06GenerateReminders(store, v06ReminderFile{}, gioDau.AddDate(0, 0, -5), 30)
	r := v06FindReminder(list2, "gio", "Giỗ đầu")
	if r == nil || r.TemplateID != "so-tieu-tuong" {
		t.Fatalf("giỗ đầu phải dùng mẫu so-tieu-tuong: %+v", r)
	}
}

func TestV06CollectDeceasedWarningsAndInference(t *testing.T) {
	store := Store{
		Profiles: []map[string]any{
			{"ho_ten": "A", "nguoi_mat": "Người E", "ngay_mat": "không nhớ"},
		},
		History: []map[string]any{{
			"template_id": "so-cung-49-ngay", "ten": "Sớ cúng 49 ngày",
			"values": map[string]any{
				"ho_ten": "A", "nguoi_mat": "Người F", "ngay_cung": "2026-12-20",
			},
		}},
	}
	// 49 ngày cúng 20/12/2026 -> mất 02/11/2026 -> 100 ngày 09/02/2027.
	today := v06TestDate(2026, 12, 26)
	list, warnings := v06GenerateReminders(store, v06ReminderFile{}, today, 60)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "Người E") {
		t.Fatalf("phải cảnh báo ngày mất không đọc được: %v", warnings)
	}
	r := v06FindReminder(list, "cung-100", "Người F")
	if r == nil || r.NgayDuong != "2027-02-09" {
		t.Fatalf("suy ngày mất từ lịch sử 49 ngày sai: %+v", r)
	}
	if !strings.Contains(r.GhiChu, "suy ra từ lịch sử") {
		t.Fatalf("nhắc suy ra phải ghi chú nguồn: %q", r.GhiChu)
	}
}

func TestV06ManualReminderOccurrences(t *testing.T) {
	today := v06TestDate(2026, 12, 26)
	file := v06ReminderFile{NhacThuCong: []v06ManualReminder{
		{ID: "tc-1", TieuDe: "Giỗ tổ họ Nguyễn", KieuNgay: "am", Ngay: 10, Thang: 3,
			LapLai: "hang-nam", NhacTruocNgay: 14, TemplateID: "so-le-ho-gio-to"},
		{ID: "tc-2", TieuDe: "Cúng Thần tài mùng 10", KieuNgay: "am", Ngay: 10,
			LapLai: "hang-thang", NhacTruocNgay: 1, TemplateID: "so-than-tai"},
		{ID: "tc-3", TieuDe: "Đã tắt", KieuNgay: "duong", Ngay: 1, Thang: 1,
			LapLai: "hang-nam", Tat: true},
	}}
	list, _ := v06GenerateReminders(Store{}, file, today, 366)
	if v06FindReminder(list, "thu-cong", "Đã tắt") != nil {
		t.Fatal("nhắc thủ công đang tắt không được sinh")
	}
	gioTo := v06FindReminder(list, "thu-cong", "Giỗ tổ")
	if gioTo == nil || gioTo.TemplateID != "so-le-ho-gio-to" || gioTo.ManualID != "tc-1" {
		t.Fatalf("nhắc thủ công hằng năm âm sai: %+v", gioTo)
	}
	// 10/3 âm 2027 phải nằm trong cửa sổ 366 ngày.
	want, ok, _ := v06LunarToSolar(10, 3, 2027, false)
	if !ok || gioTo.NgayDuong != want.Format("2006-01-02") {
		t.Fatalf("giỗ tổ 10/3 âm = %s, muốn %s", gioTo.NgayDuong, want.Format("2006-01-02"))
	}
	monthly := 0
	for _, r := range list {
		if r.ManualID == "tc-2" {
			monthly++
			l := solarToLunar(mustParseDate(t, r.NgayDuong).Day(),
				int(mustParseDate(t, r.NgayDuong).Month()), mustParseDate(t, r.NgayDuong).Year())
			if l.Day != 10 {
				t.Fatalf("nhắc hằng tháng âm rơi sai ngày: %s = %+v", r.NgayDuong, l)
			}
		}
	}
	if monthly < 10 {
		t.Fatalf("nhắc mùng 10 hằng tháng trong 366 ngày quá ít: %d", monthly)
	}
}

func mustParseDate(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestV06RemindersHTTPManualCRUDAndDue(t *testing.T) {
	oldDir := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldDir }()
	mux := http.NewServeMux()
	registerV06Reminders(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	post := func(path, body string) (int, map[string]any) {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	get := func(path string) (int, map[string]any) {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// Thêm nhắc thủ công: giỗ tổ 10/3 âm hằng năm.
	code, out := post("/api/v06/reminders/manual/save",
		`{"tieu_de":"Giỗ tổ họ Nguyễn","kieu_ngay":"am","ngay":10,"thang":3,`+
			`"lap_lai":"hang-nam","nhac_truoc_ngay":14,"template_id":"so-le-ho-gio-to"}`)
	if code != 200 {
		t.Fatalf("lưu nhắc thủ công lỗi %d: %v", code, out)
	}
	manual, _ := out["manual"].(map[string]any)
	id, _ := manual["id"].(string)
	if id == "" {
		t.Fatalf("nhắc thủ công thiếu id: %v", out)
	}
	// File riêng tồn tại, không tạo/sửa file store chính.
	if _, err := os.Stat(filepath.Join(dataDir, "v06-reminders.json")); err != nil {
		t.Fatalf("chưa có file v06-reminders.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "quangdev-so-data.json")); !os.IsNotExist(err) {
		t.Fatal("nhắc thủ công không được đụng file store chính")
	}
	// Dữ liệu sai bị chặn.
	if code, _ := post("/api/v06/reminders/manual/save",
		`{"tieu_de":"","kieu_ngay":"am","ngay":10,"thang":3}`); code != 400 {
		t.Fatalf("tiêu đề trống phải 400, được %d", code)
	}
	if code, _ := post("/api/v06/reminders/manual/save",
		`{"tieu_de":"X","kieu_ngay":"duong","ngay":31,"thang":4,"lap_lai":"hang-nam"}`); code != 400 {
		t.Fatalf("31/4 dương phải 400, được %d", code)
	}
	if code, _ := post("/api/v06/reminders/manual/save",
		`{"tieu_de":"X","kieu_ngay":"am","ngay":10,"thang":3,"template_id":"khong-co"}`); code != 400 {
		t.Fatalf("template_id không tồn tại phải 400, được %d", code)
	}

	// Danh sách 60 ngày từ 01/04/2026 chứa giỗ tổ 10/3 âm (26/04/2026)
	// và lễ Đền Hùng cùng ngày.
	code, out = get("/api/v06/reminders?days=60&today=2026-04-01")
	if code != 200 {
		t.Fatalf("danh sách nhắc lỗi %d", code)
	}
	list, _ := out["reminders"].([]any)
	foundManual, foundPlace := false, false
	var manualKey string
	for _, item := range list {
		r, _ := item.(map[string]any)
		if r["manual_id"] == id && r["ngay_duong"] == "2026-04-26" {
			foundManual = true
			manualKey, _ = r["key"].(string)
		}
		if r["loai"] == "diem-tam-linh" && strings.Contains(r["tieu_de"].(string), "Đền Hùng") {
			foundPlace = true
		}
	}
	if !foundManual || !foundPlace {
		t.Fatalf("thiếu nhắc thủ công/Đền Hùng 26/04/2026: manual=%v place=%v list=%v",
			foundManual, foundPlace, list)
	}

	// Đến hạn: 20/04/2026, nhắc trước 14 ngày -> giỗ tổ đến hạn.
	code, out = get("/api/v06/reminders/due?today=2026-04-20")
	if code != 200 {
		t.Fatalf("due lỗi %d", code)
	}
	due, _ := out["due"].([]any)
	foundDue := false
	for _, item := range due {
		if item.(map[string]any)["manual_id"] == id {
			foundDue = true
		}
	}
	if !foundDue {
		t.Fatalf("giỗ tổ phải đến hạn ngày 20/04: %v", due)
	}
	// Tắt lần nhắc này -> không còn trong danh sách.
	if code, _ := post("/api/v06/reminders/dismiss", `{"key":"`+manualKey+`"}`); code != 200 {
		t.Fatalf("dismiss lỗi %d", code)
	}
	_, out = get("/api/v06/reminders?days=60&today=2026-04-01")
	for _, item := range out["reminders"].([]any) {
		if item.(map[string]any)["key"] == manualKey {
			t.Fatal("nhắc đã tắt vẫn hiện")
		}
	}
	// Sửa rồi xóa nhắc thủ công.
	code, out = post("/api/v06/reminders/manual/save",
		`{"id":"`+id+`","tieu_de":"Giỗ tổ (đã sửa)","kieu_ngay":"am","ngay":10,"thang":3,`+
			`"lap_lai":"hang-nam","nhac_truoc_ngay":7}`)
	if code != 200 || out["manual"].(map[string]any)["tieu_de"] != "Giỗ tổ (đã sửa)" {
		t.Fatalf("sửa nhắc lỗi %d: %v", code, out)
	}
	if code, _ := post("/api/v06/reminders/manual/delete", `{"id":"`+id+`"}`); code != 200 {
		t.Fatalf("xóa nhắc lỗi %d", code)
	}
	if code, _ := post("/api/v06/reminders/manual/delete", `{"id":"`+id+`"}`); code != 404 {
		t.Fatalf("xóa nhắc không tồn tại phải 404, được %d", code)
	}
	_, out = get("/api/v06/reminders?days=30&today=2026-04-01")
	if manuals, _ := out["manual"].([]any); len(manuals) != 0 {
		t.Fatalf("sau xóa manual phải rỗng: %v", manuals)
	}
}
