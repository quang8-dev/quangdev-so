package main

import (
	"strings"
	"testing"
	"time"
)

func TestV06SalesStatsAndCSV(t *testing.T) {
	sales := []V06Sale{
		{ID: "BAN-1", Customer: "Nguyễn, Văn A", Plan: "1y", PurchaseDate: "2026-11-05", ExpiryDate: "2027-11-05", AmountVND: 200000},
		{ID: "BAN-2", Customer: "Trần B", Plan: "1y", PurchaseDate: "2026-12-01", AmountVND: 200000},
		{ID: "BAN-3", Customer: "Lê C", Plan: "lifetime", PurchaseDate: "2026-12-20", AmountVND: 1000000},
	}
	st := v06ComputeSalesStats(sales)
	if st.TotalVND != 1400000 || st.Count != 3 ||
		st.ByPlan["1y"].TotalVND != 400000 || st.ByPlan["1y"].Count != 2 ||
		st.ByMonth["2026-12"].TotalVND != 1200000 ||
		len(st.Months) != 2 || st.Months[0] != "2026-11" {
		t.Fatalf("thống kê sai: %+v", st)
	}
	csvOut := v06SalesCSV(sales, defaultPlans)
	if !strings.HasPrefix(csvOut, "\ufeff") ||
		!strings.Contains(csvOut, `"Nguyễn, Văn A"`) ||
		!strings.Contains(csvOut, "1 năm") || !strings.Contains(csvOut, "1000000") {
		t.Fatalf("CSV sai:\n%s", csvOut)
	}
	if v06FormatVND(1400000) != "1.400.000 ₫" {
		t.Fatalf("định dạng tiền sai: %s", v06FormatVND(1400000))
	}
}

func TestV06SaleSuggestionsAndReminders(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	keys := []IssuedKey{
		{LicenseID: "LIC-1", Customer: "A", Plan: "1y", IssuedAt: now.AddDate(-1, 0, 20).Unix(), ExpiresAt: now.AddDate(0, 0, 10).Unix()},
		{LicenseID: "LIC-2", Customer: "B", Plan: "3m", IssuedAt: now.Unix(), ExpiresAt: now.AddDate(0, 0, -5).Unix()},
		{LicenseID: "LIC-3", Customer: "C", Plan: "1y", IssuedAt: now.Unix(), ExpiresAt: now.AddDate(0, 0, 90).Unix(), Revoked: true},
		{LicenseID: "LIC-4", Customer: "D", Plan: "lifetime", IssuedAt: now.Unix()},
	}
	sales := []V06Sale{{ID: "BAN-9", Customer: "B", Plan: "3m", PurchaseDate: "2026-09-21",
		ExpiryDate: now.AddDate(0, 0, -5).Format("2006-01-02"), AmountVND: 100000, LicenseID: "LIC-2"}}

	sug := v06SaleSuggestions(keys, sales, defaultPlans)
	// LIC-1 + LIC-4 (LIC-2 đã vào sổ, LIC-3 thu hồi).
	if len(sug) != 2 || sug[0].LicenseID != "LIC-1" || sug[0].AmountVND != 200000 || sug[1].ExpiryDate != "" {
		t.Fatalf("gợi ý sai: %+v", sug)
	}

	rem := v06RenewalReminders(sales, keys, now, 30)
	// B quá hạn 5 ngày (từ sổ bán, không trùng LIC-2), A còn 10 ngày.
	if len(rem) != 2 || rem[0].Customer != "B" || rem[0].DaysLeft != -5 ||
		rem[1].Customer != "A" || rem[1].DaysLeft != 10 || rem[1].Source != "issued_key" {
		t.Fatalf("nhắc gia hạn sai: %+v", rem)
	}
}

func TestV06ValidateSaleAndReceipt(t *testing.T) {
	if _, err := v06ValidateSale(V06Sale{Customer: "A", Plan: "1y", PurchaseDate: "26/12/2026"}); err == nil {
		t.Fatal("ngày mua sai định dạng phải lỗi")
	}
	if _, err := v06ValidateSale(V06Sale{Customer: "A", Plan: "1y",
		PurchaseDate: "2026-12-26", ExpiryDate: "2026-01-01"}); err == nil {
		t.Fatal("hết hạn trước ngày mua phải lỗi")
	}
	htmlOut := v06ReceiptHTML(V06Sale{Customer: "<b>A</b>", Plan: "1y",
		PurchaseDate: "2026-12-26", ExpiryDate: "2027-12-26", AmountVND: 200000},
		defaultPlans, defaultPurchaseInfo)
	if !strings.Contains(htmlOut, "PHIẾU THU") || !strings.Contains(htmlOut, "200.000 ₫") ||
		strings.Contains(htmlOut, "<b>A</b>") {
		t.Fatalf("phiếu thu sai hoặc chưa escape:\n%s", htmlOut)
	}
}
