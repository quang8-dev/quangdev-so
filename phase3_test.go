package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testKeypair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestSignVerifyLicenseAndTamper(t *testing.T) {
	pub, priv := testKeypair(t)
	lic := License{Version: 1, Product: "quangdev-so", ID: "QDS-TEST",
		Customer: "Nguyễn Văn An", Plan: "1y", MachineID: "QDS-AAAA",
		IssuedAt: 1000, ExpiresAt: 2000}
	key, err := SignLicense(priv, lic)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseAndVerifyLicense(pub, key)
	if err != nil || got.Customer != lic.Customer || got.MachineID != lic.MachineID {
		t.Fatalf("xác minh key đúng thất bại: %+v %v", got, err)
	}
	// File bản quyền JSON cũng đọc được.
	wrap, _ := json.Marshal(map[string]string{"key": key})
	if _, err := ParseAndVerifyLicense(pub, string(wrap)); err != nil {
		t.Fatalf("file bản quyền JSON không đọc được: %v", err)
	}
	// Sửa một ký tự trong payload -> chữ ký sai.
	parts := strings.Split(key, ".")
	b := []byte(parts[1])
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	tampered := parts[0] + "." + string(b) + "." + parts[2]
	if _, err := ParseAndVerifyLicense(pub, tampered); err == nil {
		t.Fatal("key bị sửa vẫn qua xác minh")
	}
	// Khóa công khai khác -> từ chối.
	otherPub, _ := testKeypair(t)
	if _, err := ParseAndVerifyLicense(otherPub, key); err == nil {
		t.Fatal("key ký bằng khóa khác vẫn qua xác minh")
	}
}

func TestLicenseStatesTrialGraceLockedLifetime(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	machine := "QDS-AAAA-BBBB-CCCC-DDDD"

	// Dùng thử còn hạn.
	st := EvaluateStatus(now, now.AddDate(0, 0, -10), nil, machine, nil)
	if st.State != StateTrial || !st.CanWrite {
		t.Fatalf("dùng thử ngày 10 phải viết được: %+v", st)
	}
	// Dùng thử hết 30 ngày, trong 5 ngày ân hạn: vẫn viết được.
	st = EvaluateStatus(now, now.AddDate(0, 0, -32), nil, machine, nil)
	if st.State != StateGrace || !st.CanWrite {
		t.Fatalf("ân hạn phải viết được: %+v", st)
	}
	// Qua ân hạn: khóa viết mới.
	st = EvaluateStatus(now, now.AddDate(0, 0, -40), nil, machine, nil)
	if st.State != StateLocked || st.CanWrite {
		t.Fatalf("qua ân hạn phải khóa viết mới: %+v", st)
	}
	// Key trọn đời đúng máy.
	lic := &License{Version: 1, Product: "quangdev-so", ID: "QDS-LIFE",
		Plan: "lifetime", MachineID: machine}
	st = EvaluateStatus(now, now, lic, machine, nil)
	if st.State != StateActive || !st.CanWrite || st.DaysLeft != -1 {
		t.Fatalf("trọn đời phải hoạt động: %+v", st)
	}
	// Key sai máy bị từ chối.
	st = EvaluateStatus(now, now, lic, "QDS-XXXX-XXXX-XXXX-XXXX", nil)
	if st.State != StateWrongMachine || st.CanWrite {
		t.Fatalf("key sai máy phải bị chặn: %+v", st)
	}
	// Key bị thu hồi.
	st = EvaluateStatus(now, now, lic, machine, map[string]bool{"QDS-LIFE": true})
	if st.State != StateRevoked || st.CanWrite {
		t.Fatalf("key thu hồi phải bị chặn: %+v", st)
	}
	// Key hết hạn -> ân hạn -> khóa.
	exp := &License{Version: 1, Product: "quangdev-so", ID: "QDS-EXP",
		Plan: "3m", MachineID: machine, ExpiresAt: now.AddDate(0, 0, -2).Unix()}
	if st := EvaluateStatus(now, now, exp, machine, nil); st.State != StateGrace || !st.CanWrite {
		t.Fatalf("key hết hạn 2 ngày phải ở ân hạn: %+v", st)
	}
	exp.ExpiresAt = now.AddDate(0, 0, -10).Unix()
	if st := EvaluateStatus(now, now, exp, machine, nil); st.State != StateLocked || st.CanWrite {
		t.Fatalf("key hết hạn 10 ngày phải khóa: %+v", st)
	}
}

func TestRequireWriteLockedButHistoryAllowed(t *testing.T) {
	now := time.Now()
	store := Store{TrialStart: now.AddDate(0, 0, -60).Unix()}
	if err := requireWrite(store, false, now); err == nil {
		t.Fatal("hết hạn phải chặn viết sớ mới")
	}
	if err := requireWrite(store, true, now); err != nil {
		t.Fatalf("in lại từ lịch sử phải được phép khi hết hạn: %v", err)
	}
}

func TestRevocationSignVerifyApply(t *testing.T) {
	// Dùng cặp khóa DEV nhúng trong exe để applyRevocation xác minh được.
	priv, label, err := unlockAdminKey("QuangDev-Dev-2026")
	if err != nil {
		t.Fatalf("mở khóa DEV bằng mật khẩu tạm thất bại: %v", err)
	}
	if !strings.Contains(label, "DEV") {
		t.Fatalf("nhãn khóa phải ghi DEV: %q", label)
	}
	if _, _, err := unlockAdminKey("sai-mat-khau"); err == nil {
		t.Fatal("mật khẩu admin sai vẫn mở được khóa")
	}
	if _, _, err := unlockAdminKey("quangdev-so-dev-2026"); err == nil {
		t.Fatal("mật khẩu DEV cũ vẫn mở được khóa sau khi đổi sang QuangDev-Dev-2026")
	}
	sr, err := SignRevocation(priv, RevocationList{
		Version: 1, Product: "quangdev-so", IssuedAt: 2000,
		RevokedIDs: []string{"QDS-BAD1", "QDS-BAD2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	store := Store{}
	added, err := applyRevocation(&store, sr)
	if err != nil || added != 2 || len(store.RevokedIDs) != 2 {
		t.Fatalf("nạp danh sách thu hồi sai: added=%d err=%v", added, err)
	}
	// Nạp lại cùng bản: không thêm trùng.
	added, err = applyRevocation(&store, sr)
	if err != nil || added != 0 {
		t.Fatalf("nạp trùng danh sách thu hồi: added=%d err=%v", added, err)
	}
	// Bản cũ hơn bị từ chối.
	old, _ := SignRevocation(priv, RevocationList{
		Version: 1, Product: "quangdev-so", IssuedAt: 1000,
		RevokedIDs: []string{"QDS-OLD"},
	})
	if _, err := applyRevocation(&store, old); err == nil {
		t.Fatal("danh sách thu hồi cũ hơn vẫn được nạp")
	}
	// Chữ ký bị sửa bị từ chối.
	bad := sr
	bad.List.RevokedIDs = []string{"QDS-FAKE"}
	if _, err := applyRevocation(&Store{}, bad); err == nil {
		t.Fatal("danh sách thu hồi bị sửa vẫn được nạp")
	}
}

func sampleUpdateTemplate(id, ten string) Template {
	return Template{
		ID: id, Ten: ten, Nhom: "Phật giáo", Tang: 1,
		SuKien: "Kiểm thử cập nhật", PhienBan: "1.1.0", TrangThai: "chinh-thuc",
		Nguon: "Nguồn kiểm thử", NguoiDuyet: "Người duyệt kiểm thử",
		Truong: []Field{{Khoa: "ho_ten", Nhan: "Họ tên", Kieu: "text", BatBuoc: true}},
		Doan:   []Segment{{Han: "平安", PhienAm: "Bình an", DichNghia: "Bình an."}},
	}
}

func TestLibraryUpdateSignApplyRollback(t *testing.T) {
	priv, _, err := unlockAdminKey("QuangDev-Dev-2026")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	store := Store{
		LibraryVersion: builtinLibraryVersion,
		UserTemplates:  []Template{sampleUpdateTemplate("mau-cua-toi", "Mẫu tự tạo")},
	}
	store.UserTemplates[0].TuTao = true

	pack, err := SignLibraryUpdate(priv, LibraryUpdate{
		LibraryVersion: "1.1.0", ReleasedAt: "2026-12-26",
		Note:      "Bổ sung mẫu kiểm thử",
		Templates: []Template{sampleUpdateTemplate("so-kiem-thu", "Sớ kiểm thử")},
	})
	if err != nil {
		t.Fatal(err)
	}
	added, updated, err := applyLibraryUpdate(&store, pack, "file", now)
	if err != nil || added != 1 || updated != 0 {
		t.Fatalf("nạp gói cập nhật sai: added=%d updated=%d err=%v", added, updated, err)
	}
	if store.LibraryVersion != "1.1.0" || len(store.LibraryHistory) != 1 {
		t.Fatalf("phiên bản/lịch sử thư viện sai: %+v", store.LibraryVersion)
	}
	// Mẫu tự tạo không bị ghi đè.
	if len(store.UserTemplates) != 1 || store.UserTemplates[0].ID != "mau-cua-toi" {
		t.Fatal("gói cập nhật đã đụng vào mẫu tự tạo")
	}
	// Cập nhật tiếp cùng mã mẫu -> updated, không nhân đôi.
	pack2, _ := SignLibraryUpdate(priv, LibraryUpdate{
		LibraryVersion: "1.2.0", ReleasedAt: "2026-12-27",
		Templates: []Template{sampleUpdateTemplate("so-kiem-thu", "Sớ kiểm thử v2")},
	})
	added, updated, err = applyLibraryUpdate(&store, pack2, "online", now)
	if err != nil || added != 0 || updated != 1 || len(store.UpdatedTemplates) != 1 {
		t.Fatalf("cập nhật trùng mã sai: added=%d updated=%d err=%v", added, updated, err)
	}
	// Rollback về bản 1.1.0.
	if err := rollbackLibrary(&store, now); err != nil {
		t.Fatal(err)
	}
	if store.LibraryVersion != "1.1.0" || store.UpdatedTemplates[0].Ten != "Sớ kiểm thử" {
		t.Fatalf("rollback sai: %s %+v", store.LibraryVersion, store.UpdatedTemplates)
	}
	// Gói sai chữ ký (sửa nội dung sau khi ký) bị từ chối.
	bad := pack
	bad.Update.Templates = []Template{sampleUpdateTemplate("so-gia", "Sớ giả")}
	if _, _, err := applyLibraryUpdate(&store, bad, "file", now); err == nil {
		t.Fatal("gói cập nhật bị sửa vẫn được nạp")
	}
	// Gói ký bằng khóa khác bị từ chối.
	_, otherPriv := testKeypair(t)
	foreign, _ := SignLibraryUpdate(otherPriv, LibraryUpdate{
		LibraryVersion: "9.9.9", ReleasedAt: "2026-12-26",
		Templates: []Template{sampleUpdateTemplate("so-la", "Sớ lạ")},
	})
	if _, _, err := applyLibraryUpdate(&store, foreign, "online", now); err == nil {
		t.Fatal("gói ký bằng khóa lạ vẫn được nạp")
	}
}

func TestUpdatedTemplateOverridesBuiltinNotUser(t *testing.T) {
	oldUpdated, oldUser := updatedTemplates, userTemplates
	defer func() { updatedTemplates, userTemplates = oldUpdated, oldUser }()
	if len(templates) == 0 {
		t.Skip("không có mẫu tích hợp")
	}
	builtinID := templates[0].ID
	updatedTemplates = []Template{sampleUpdateTemplate(builtinID, "Bản cập nhật chính thức")}
	userTemplates = []Template{sampleUpdateTemplate("mau-rieng", "Mẫu riêng")}
	all := allTemplates()
	count := 0
	for _, tpl := range all {
		if tpl.ID == builtinID {
			count++
			if tpl.Ten != "Bản cập nhật chính thức" {
				t.Fatalf("mẫu cập nhật không thay bản tích hợp: %q", tpl.Ten)
			}
		}
	}
	if count != 1 {
		t.Fatalf("mẫu tích hợp bị nhân đôi sau cập nhật: %d", count)
	}
	if !isBuiltinID(builtinID) {
		t.Fatal("mẫu cập nhật chính thức phải được bảo vệ như mẫu tích hợp")
	}
}

func TestStoreV02CompatibilityPhase3(t *testing.T) {
	dir := t.TempDir()
	oldDir := dataDir
	dataDir = dir
	defer func() { dataDir = oldDir }()
	// Dữ liệu kiểu v0.2: chỉ profiles/history/user_templates/personal_dict.
	v02 := map[string]any{
		"profiles":       []map[string]any{{"ho_ten": "Trần Thị B"}},
		"history":        []map[string]any{{"ten": "Sớ cầu an"}},
		"user_templates": []Template{sampleUpdateTemplate("mau-v02", "Mẫu v0.2")},
		"personal_dict":  map[string]string{"thom": "香"},
	}
	b, _ := json.Marshal(v02)
	if err := os.WriteFile(filepath.Join(dir, "quangdev-so-data.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	s := loadStore()
	if len(s.Profiles) != 1 || len(s.History) != 1 || len(s.UserTemplates) != 1 {
		t.Fatalf("dữ liệu v0.2 nạp sai: %+v", s)
	}
	if s.LibraryVersion != builtinLibraryVersion {
		t.Fatalf("phiên bản thư viện mặc định sai: %q", s.LibraryVersion)
	}
	// Lưu lại kèm trường giai đoạn 3 rồi nạp lại vẫn nguyên.
	s.TrialStart = 123456
	s.LicenseKey = "QDS1.test.test"
	if err := saveStore(s); err != nil {
		t.Fatal(err)
	}
	got := loadStore()
	if got.TrialStart != 123456 || len(got.Profiles) != 1 {
		t.Fatalf("lưu/nạp store giai đoạn 3 sai: %+v", got)
	}
}

func TestPlansPricesConfigurable(t *testing.T) {
	s := Store{}
	plans := s.plansWithPrices()
	if plans[0].PriceVND != 100000 || plans[3].PriceVND != 1000000 {
		t.Fatalf("giá tạm mặc định sai: %+v", plans)
	}
	s.Settings.PlanPrices = map[string]int64{"1y": 250000}
	plans = s.plansWithPrices()
	if plans[2].PriceVND != 250000 || plans[0].PriceVND != 100000 {
		t.Fatalf("giá sửa trong quản trị không áp dụng: %+v", plans)
	}
	if s.purchaseInfo()["zalo"] == "" {
		t.Fatal("thông tin liên hệ mặc định trống")
	}
	s.Settings.PurchaseInfo = map[string]string{"zalo": "0900000000"}
	if s.purchaseInfo()["zalo"] != "0900000000" || s.purchaseInfo()["email"] == "" {
		t.Fatal("liên hệ sửa trong cài đặt không áp dụng đúng")
	}
}
