package main

// v0.6.0 — Hạng mục 9: quản lý bán hàng (nhóm D). Toàn bộ endpoint adminOnly.
//
// Sổ bán hàng bổ sung lưu v06-sales.json trong dataDir (khách, gói, ngày
// mua/hết hạn, số tiền, ghi chú), tách khỏi sổ key trong store chính.
// Tự gợi ý dòng bán từ IssuedKeys (key đã cấp mà chưa có dòng bán), nhắc
// gia hạn sắp hết hạn trong 30 ngày, phiếu thu HTML in được, thống kê
// doanh thu theo gói/tháng, xuất CSV, và sao lưu sổ key riêng
// (Customers + IssuedKeys + sổ bán) — file sao lưu chứa key bản quyền nên
// chỉ admin tải và phải giữ kín như mật khẩu.

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type V06Sale struct {
	ID           string `json:"id"`
	CustomerID   string `json:"customer_id,omitempty"`
	Customer     string `json:"customer"`
	Plan         string `json:"plan"`                  // id gói: 3m/6m/1y/lifetime hoặc tên tự do
	PurchaseDate string `json:"purchase_date"`         // YYYY-MM-DD
	ExpiryDate   string `json:"expiry_date,omitempty"` // YYYY-MM-DD, rỗng = trọn đời/không rõ
	AmountVND    int64  `json:"amount_vnd"`
	Note         string `json:"note,omitempty"`
	LicenseID    string `json:"license_id,omitempty"` // gắn với IssuedKey nếu có
	Source       string `json:"source,omitempty"`     // manual | issued_key
	CreatedAt    int64  `json:"created_at,omitempty"`
	UpdatedAt    int64  `json:"updated_at,omitempty"`
}

type v06SalesFile struct {
	Sales []V06Sale `json:"sales"`
}

var v06SalesMu sync.Mutex

func v06SalesPath() string { return filepath.Join(dataDir, "v06-sales.json") }

func v06LoadSales() []V06Sale {
	var f v06SalesFile
	if b, err := os.ReadFile(v06SalesPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if f.Sales == nil {
		f.Sales = []V06Sale{}
	}
	return f.Sales
}

func v06SaveSales(sales []V06Sale) error {
	b, err := json.MarshalIndent(v06SalesFile{Sales: sales}, "", " ")
	if err != nil {
		return err
	}
	return v06dAtomicWrite(v06SalesPath(), b)
}

func v06ValidateSale(s V06Sale) (V06Sale, error) {
	s.Customer = strings.TrimSpace(s.Customer)
	s.Plan = strings.TrimSpace(s.Plan)
	if s.Customer == "" {
		return s, fmt.Errorf("dòng bán cần tên khách hàng")
	}
	if s.Plan == "" {
		return s, fmt.Errorf("dòng bán cần gói (3m/6m/1y/lifetime hoặc tên gói tự do)")
	}
	if _, err := time.Parse("2006-01-02", s.PurchaseDate); err != nil {
		return s, fmt.Errorf("ngày mua phải dạng YYYY-MM-DD")
	}
	if s.ExpiryDate != "" {
		exp, err := time.Parse("2006-01-02", s.ExpiryDate)
		if err != nil {
			return s, fmt.Errorf("ngày hết hạn phải dạng YYYY-MM-DD hoặc để trống (trọn đời)")
		}
		buy, _ := time.Parse("2006-01-02", s.PurchaseDate)
		if exp.Before(buy) {
			return s, fmt.Errorf("ngày hết hạn không được trước ngày mua")
		}
	}
	if s.AmountVND < 0 {
		return s, fmt.Errorf("số tiền không được âm")
	}
	return s, nil
}

func v06PlanName(plan string, plans []Plan) string {
	for _, p := range plans {
		if p.ID == plan {
			return p.Name
		}
	}
	return plan
}

// v06SaleSuggestions: gợi ý dòng bán từ key đã cấp chưa có trong sổ bán
// (khớp theo license_id). Bỏ qua key đã thu hồi. Số tiền lấy theo bảng giá
// hiện tại — chỉ là gợi ý, admin sửa lại số thực thu khi lưu.
func v06SaleSuggestions(keys []IssuedKey, sales []V06Sale, plans []Plan) []V06Sale {
	linked := map[string]bool{}
	for _, s := range sales {
		if s.LicenseID != "" {
			linked[s.LicenseID] = true
		}
	}
	price := map[string]int64{}
	for _, p := range plans {
		price[p.ID] = p.PriceVND
	}
	out := []V06Sale{}
	for _, k := range keys {
		if k.Revoked || linked[k.LicenseID] {
			continue
		}
		s := V06Sale{
			CustomerID: k.CustomerID, Customer: k.Customer, Plan: k.Plan,
			PurchaseDate: time.Unix(k.IssuedAt, 0).Format("2006-01-02"),
			AmountVND:    price[k.Plan],
			LicenseID:    k.LicenseID, Source: "issued_key",
			Note: "Gợi ý tự động từ key đã cấp — kiểm tra số tiền thực thu trước khi lưu",
		}
		if k.ExpiresAt > 0 {
			s.ExpiryDate = time.Unix(k.ExpiresAt, 0).Format("2006-01-02")
		}
		out = append(out, s)
	}
	return out
}

type v06RenewalReminder struct {
	Customer   string `json:"customer"`
	Plan       string `json:"plan"`
	ExpiryDate string `json:"expiry_date"`
	DaysLeft   int    `json:"days_left"` // âm = đã quá hạn
	LicenseID  string `json:"license_id,omitempty"`
	Source     string `json:"source"` // sales | issued_key
}

// v06RenewalReminders: sắp hết hạn trong `days` ngày tới (mặc định 30) +
// đã quá hạn, gộp sổ bán và key đã cấp chưa vào sổ bán (tránh trùng).
func v06RenewalReminders(sales []V06Sale, keys []IssuedKey, now time.Time, days int) []v06RenewalReminder {
	if days <= 0 {
		days = 30
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	out := []v06RenewalReminder{}
	linked := map[string]bool{}
	add := func(customer, plan, expiry, licenseID, source string) {
		exp, err := time.ParseInLocation("2006-01-02", expiry, now.Location())
		if err != nil {
			return
		}
		left := int(exp.Sub(today).Hours() / 24)
		if left > days {
			return
		}
		out = append(out, v06RenewalReminder{
			Customer: customer, Plan: plan, ExpiryDate: expiry,
			DaysLeft: left, LicenseID: licenseID, Source: source,
		})
	}
	for _, s := range sales {
		if s.LicenseID != "" {
			linked[s.LicenseID] = true
		}
		if s.ExpiryDate != "" {
			add(s.Customer, s.Plan, s.ExpiryDate, s.LicenseID, "sales")
		}
	}
	for _, k := range keys {
		if k.Revoked || k.ExpiresAt <= 0 || linked[k.LicenseID] {
			continue
		}
		add(k.Customer, k.Plan, time.Unix(k.ExpiresAt, 0).Format("2006-01-02"), k.LicenseID, "issued_key")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DaysLeft < out[j].DaysLeft })
	return out
}

type v06SalesStats struct {
	TotalVND int64                    `json:"total_vnd"`
	Count    int                      `json:"count"`
	ByPlan   map[string]v06StatBucket `json:"by_plan"`
	ByMonth  map[string]v06StatBucket `json:"by_month"` // YYYY-MM theo ngày mua
	Months   []string                 `json:"months"`   // đã sắp xếp
}

type v06StatBucket struct {
	Count    int   `json:"count"`
	TotalVND int64 `json:"total_vnd"`
}

func v06ComputeSalesStats(sales []V06Sale) v06SalesStats {
	st := v06SalesStats{
		ByPlan: map[string]v06StatBucket{}, ByMonth: map[string]v06StatBucket{},
		Months: []string{},
	}
	for _, s := range sales {
		st.TotalVND += s.AmountVND
		st.Count++
		b := st.ByPlan[s.Plan]
		b.Count++
		b.TotalVND += s.AmountVND
		st.ByPlan[s.Plan] = b
		month := s.PurchaseDate
		if len(month) >= 7 {
			month = month[:7]
		}
		m := st.ByMonth[month]
		if m.Count == 0 {
			st.Months = append(st.Months, month)
		}
		m.Count++
		m.TotalVND += s.AmountVND
		st.ByMonth[month] = m
	}
	sort.Strings(st.Months)
	return st
}

// v06SalesCSV: BOM UTF-8 để Excel mở đúng tiếng Việt.
func v06SalesCSV(sales []V06Sale, plans []Plan) string {
	var sb strings.Builder
	sb.WriteString("\ufeff")
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{"Mã dòng", "Khách hàng", "Gói", "Ngày mua", "Ngày hết hạn", "Số tiền (VND)", "Mã key (license_id)", "Ghi chú"})
	sorted := append([]V06Sale{}, sales...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].PurchaseDate < sorted[j].PurchaseDate })
	for _, s := range sorted {
		_ = w.Write([]string{s.ID, s.Customer, v06PlanName(s.Plan, plans), s.PurchaseDate,
			s.ExpiryDate, strconv.FormatInt(s.AmountVND, 10), s.LicenseID, s.Note})
	}
	w.Flush()
	return sb.String()
}

func v06FormatVND(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ".") + " ₫"
	if neg {
		out = "-" + out
	}
	return out
}

// v06ReceiptHTML: phiếu thu tự chứa, in qua trình duyệt (A5/A4 đều được).
func v06ReceiptHTML(s V06Sale, plans []Plan, seller map[string]string) string {
	expiry := s.ExpiryDate
	if expiry == "" {
		expiry = "Trọn đời / không ghi"
	}
	note := ""
	if s.Note != "" {
		note = fmt.Sprintf(`<tr><td>Ghi chú</td><td>%s</td></tr>`, html.EscapeString(s.Note))
	}
	lic := ""
	if s.LicenseID != "" {
		lic = fmt.Sprintf(`<tr><td>Mã bản quyền</td><td>%s</td></tr>`, html.EscapeString(s.LicenseID))
	}
	return fmt.Sprintf(`<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8">
<title>Phiếu thu — %s</title><style>
@page{size:A5;margin:12mm}body{font-family:"Segoe UI",sans-serif;color:#2b2118;max-width:640px;margin:24px auto;padding:0 16px}
h1{color:#7b1e1e;text-align:center;margin-bottom:2px}.sub{text-align:center;color:#6b5d43;margin-top:0}
table{width:100%%;border-collapse:collapse;margin:16px 0}td{border-bottom:1px dotted #d8c690;padding:9px 6px}
td:first-child{font-weight:600;width:38%%}.amount{font-size:22px;font-weight:700;color:#7b1e1e}
.sign{display:flex;justify-content:space-between;margin-top:44px;text-align:center}
@media print{button{display:none}}button{font-size:16px;padding:9px 18px;border:0;border-radius:8px;background:#7b1e1e;color:#fff;cursor:pointer}
</style></head><body>
<h1>PHIẾU THU</h1><p class="sub">QuangDev Sớ — %s</p>
<table>
<tr><td>Người nộp</td><td>%s</td></tr>
<tr><td>Nội dung</td><td>Bản quyền QuangDev Sớ — gói %s</td></tr>
<tr><td>Ngày mua</td><td>%s</td></tr>
<tr><td>Hạn sử dụng</td><td>%s</td></tr>
%s%s
<tr><td>Số tiền</td><td class="amount">%s</td></tr>
</table>
<p class="sub">Liên hệ: %s · Zalo %s · %s</p>
<div class="sign"><div>Người nộp<br><br><br>(ký, ghi rõ họ tên)</div>
<div>Người thu<br><br><br>(ký, ghi rõ họ tên)</div></div>
<p><button onclick="window.print()">In phiếu thu</button></p>
</body></html>`,
		html.EscapeString(s.Customer), html.EscapeString(seller["seller"]),
		html.EscapeString(s.Customer), html.EscapeString(v06PlanName(s.Plan, plans)),
		html.EscapeString(s.PurchaseDate), html.EscapeString(expiry), lic, note,
		v06FormatVND(s.AmountVND),
		html.EscapeString(seller["seller"]), html.EscapeString(seller["zalo"]),
		html.EscapeString(seller["email"]))
}

func registerV06Sales(mux *http.ServeMux) {
	// Danh sách + tạo/cập nhật dòng bán.
	mux.HandleFunc("/api/v06/sales", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		v06SalesMu.Lock()
		defer v06SalesMu.Unlock()
		if r.Method == http.MethodPost {
			var s V06Sale
			if !v06dDecode(w, r, &s) {
				return
			}
			s, err := v06ValidateSale(s)
			if err != nil {
				v06dErr(w, 400, err.Error())
				return
			}
			sales := v06LoadSales()
			now := time.Now().Unix()
			if s.ID == "" {
				s.ID = newID("BAN")
				s.CreatedAt = now
				if s.Source == "" {
					s.Source = "manual"
				}
			}
			s.UpdatedAt = now
			replaced := false
			for i := range sales {
				if sales[i].ID == s.ID {
					if s.CreatedAt == 0 {
						s.CreatedAt = sales[i].CreatedAt
					}
					sales[i] = s
					replaced = true
				}
			}
			if !replaced {
				sales = append(sales, s)
			}
			if err := v06SaveSales(sales); err != nil {
				v06dErr(w, 500, "Không lưu được sổ bán hàng: "+err.Error())
				return
			}
			writeJSON(w, map[string]any{"ok": true, "sale": s, "sales": sales})
			return
		}
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		sales := v06LoadSales()
		writeJSON(w, map[string]any{
			"sales":       sales,
			"suggestions": v06SaleSuggestions(store.IssuedKeys, sales, store.plansWithPrices()),
			"plans":       store.plansWithPrices(),
		})
	}))

	mux.HandleFunc("/api/v06/sales/delete", adminOnly(func(w http.ResponseWriter, r *http.Request) {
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
		v06SalesMu.Lock()
		defer v06SalesMu.Unlock()
		sales := v06LoadSales()
		out := sales[:0]
		found := false
		for _, s := range sales {
			if s.ID == in.ID {
				found = true
				continue
			}
			out = append(out, s)
		}
		if !found {
			v06dErr(w, 404, "Không tìm thấy dòng bán")
			return
		}
		if err := v06SaveSales(out); err != nil {
			v06dErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "sales": out})
	}))

	// Nhận một gợi ý từ key đã cấp thành dòng bán thật.
	mux.HandleFunc("/api/v06/sales/from-key", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			LicenseID string `json:"license_id"`
			AmountVND *int64 `json:"amount_vnd"` // số thực thu nếu khác giá gợi ý
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		v06SalesMu.Lock()
		defer v06SalesMu.Unlock()
		sales := v06LoadSales()
		for _, sug := range v06SaleSuggestions(store.IssuedKeys, sales, store.plansWithPrices()) {
			if sug.LicenseID == in.LicenseID {
				if in.AmountVND != nil {
					sug.AmountVND = *in.AmountVND
				}
				sug.ID = newID("BAN")
				sug.CreatedAt = time.Now().Unix()
				sug.UpdatedAt = sug.CreatedAt
				sug.Note = ""
				sales = append(sales, sug)
				if err := v06SaveSales(sales); err != nil {
					v06dErr(w, 500, err.Error())
					return
				}
				writeJSON(w, map[string]any{"ok": true, "sale": sug, "sales": sales})
				return
			}
		}
		v06dErr(w, 404, "Không có gợi ý cho key này (đã vào sổ bán hoặc đã thu hồi)")
	}))

	// Nhắc gia hạn: ?days=30 (mặc định 30).
	mux.HandleFunc("/api/v06/sales/reminders", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		v06SalesMu.Lock()
		sales := v06LoadSales()
		v06SalesMu.Unlock()
		rem := v06RenewalReminders(sales, store.IssuedKeys, time.Now(), days)
		if days <= 0 {
			days = 30
		}
		writeJSON(w, map[string]any{"days": days, "reminders": rem})
	}))

	mux.HandleFunc("/api/v06/sales/stats", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		v06SalesMu.Lock()
		sales := v06LoadSales()
		v06SalesMu.Unlock()
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		writeJSON(w, map[string]any{
			"stats": v06ComputeSalesStats(sales), "plans": store.plansWithPrices(),
		})
	}))

	mux.HandleFunc("/api/v06/sales/export.csv", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		v06SalesMu.Lock()
		sales := v06LoadSales()
		v06SalesMu.Unlock()
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="quangdev-so-ban-hang.csv"`)
		_, _ = w.Write([]byte(v06SalesCSV(sales, store.plansWithPrices())))
	}))

	// Phiếu thu HTML: ?id=<mã dòng bán>
	mux.HandleFunc("/api/v06/sales/receipt", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		v06SalesMu.Lock()
		sales := v06LoadSales()
		v06SalesMu.Unlock()
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		for _, s := range sales {
			if s.ID == id {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(v06ReceiptHTML(s, store.plansWithPrices(), store.purchaseInfo())))
				return
			}
		}
		v06dErr(w, 404, "Không tìm thấy dòng bán để in phiếu thu")
	}))

	// Sao lưu sổ key riêng: Customers + IssuedKeys + sổ bán.
	// CHỨA KEY BẢN QUYỀN — giữ file như mật khẩu, không gửi qua kênh công khai.
	mux.HandleFunc("/api/v06/sales/key-backup", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		store := loadStore()
		storeMu.Unlock()
		v06SalesMu.Lock()
		sales := v06LoadSales()
		v06SalesMu.Unlock()
		customers := store.Customers
		if customers == nil {
			customers = []Customer{}
		}
		keys := store.IssuedKeys
		if keys == nil {
			keys = []IssuedKey{}
		}
		w.Header().Set("Content-Disposition", `attachment; filename="quangdev-so-sao-luu-so-key.json"`)
		writeJSON(w, map[string]any{
			"format":      "quangdev-so-key-backup",
			"version":     1,
			"exported_at": time.Now().Format(time.RFC3339),
			"warning":     "File này chứa key bản quyền đã cấp. Giữ kín như mật khẩu, không gửi qua kênh công khai.",
			"customers":   customers,
			"issued_keys": keys,
			"sales":       sales,
		})
	}))
}
