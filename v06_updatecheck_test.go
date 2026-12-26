package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestV06CompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.1.0", "1.0.0", 1},
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.0.1", -1},
		{"2.0", "1.9.9", 1},
		{"1.2.0-nhap", "1.2.0", 0},
		{"", "1.0.0", -1},
	}
	for _, c := range cases {
		if got := v06CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("v06CompareVersions(%q,%q)=%d, muốn %d", c.a, c.b, got, c.want)
		}
	}
}

// Chưa có máy chủ (URL trống): kiểm tra ngay báo rõ dùng file/USB, trạng
// thái vẫn được lưu, chế độ hiển thị là file-usb.
func TestV06UpdateCheckNoURLFileUSBMode(t *testing.T) {
	defer v06TestEnv(t)()
	st, err := v06RunUpdateCheck("thu-cong")
	if err == nil || !strings.Contains(err.Error(), "file/USB") {
		t.Fatalf("chưa cấu hình URL phải báo dùng file/USB: %v", err)
	}
	if st.LastCheckAt == 0 || st.LastOK {
		t.Fatalf("trạng thái lần kiểm tra chưa lưu đúng: %+v", st)
	}
	req := httptest.NewRequest("GET", "/api/v06/update/status", nil)
	view := v06UpdateStatusView(req)
	if view["mode"] != "file-usb" || view["update_url_set"] != false || view["notify"] != false {
		t.Fatalf("chế độ phải là file-usb khi chưa có URL: %+v", view)
	}
	if _, leaked := view["update_url"]; leaked {
		t.Fatal("không đăng nhập quản trị mà vẫn lộ URL cập nhật")
	}
}

// Có URL (máy chủ giả lập bằng httptest, gói ký bằng khóa DEV như phase3
// test): báo bản mẫu mới + áp dụng thu hồi; kiểm tra lại không lỗi.
func TestV06UpdateCheckOnlinePackAndRevocation(t *testing.T) {
	defer v06TestEnv(t)()
	priv, _, err := unlockAdminKey("QuangDev-Dev-2026")
	if err != nil {
		t.Fatal(err)
	}
	pack, err := SignLibraryUpdate(priv, LibraryUpdate{
		LibraryVersion: "1.1.0", ReleasedAt: "2026-12-27", Note: "Bản mẫu mới kiểm thử",
		Templates: []Template{sampleUpdateTemplate("so-kiem-thu-v06", "Sớ kiểm thử v06")},
	})
	if err != nil {
		t.Fatal(err)
	}
	sr, err := SignRevocation(priv, RevocationList{
		Version: 1, Product: "quangdev-so", IssuedAt: time.Now().Unix(),
		RevokedIDs: []string{"QDS-V06-BAD"},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/quangdev-so/cap-nhat-mau.json":
			writeJSON(w, pack)
		case "/quangdev-so/thu-hoi.json":
			writeJSON(w, sr)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store := loadStore()
	store.LibraryVersion = "1.0.0"
	store.Settings.UpdateURL = srv.URL + "/quangdev-so/cap-nhat-mau.json"
	store.Settings.RevocationURL = srv.URL + "/quangdev-so/thu-hoi.json"
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}

	st, err := v06RunUpdateCheck("thu-cong")
	if err != nil {
		t.Fatalf("kiểm tra online thất bại: %v (%+v)", err, st)
	}
	if !st.HasUpdate || st.NewVersion != "1.1.0" || st.TemplateCount != 1 {
		t.Fatalf("phải báo có bản mẫu mới 1.1.0: %+v", st)
	}
	if !st.RevocationChecked || st.RevocationAdded != 1 {
		t.Fatalf("thu hồi phải áp dụng thêm 1 key: %+v", st)
	}
	if got := loadStore(); len(got.RevokedIDs) != 1 || got.LibraryVersion != "1.0.0" {
		t.Fatalf("kiểm tra chỉ báo bản mới, không tự nạp gói; thu hồi phải lưu: %+v", got)
	}
	// Thông báo hiện, bấm "để sau" thì ẩn đúng bản đó.
	req := httptest.NewRequest("GET", "/api/v06/update/status", nil)
	if v06UpdateStatusView(req)["notify"] != true {
		t.Fatal("có bản mới phải bật notify")
	}
	v06UpdateMu.Lock()
	cur := loadV06UpdateState()
	cur.DismissedVersion = "1.1.0"
	_ = saveV06UpdateState(cur)
	v06UpdateMu.Unlock()
	if v06UpdateStatusView(req)["notify"] != false {
		t.Fatal("đã bấm để sau thì không nhắc lại bản đó")
	}
	// Kiểm tra lần hai: thu hồi cùng bản không thêm trùng, không lỗi.
	st, err = v06RunUpdateCheck("dinh-ky")
	if err != nil || st.RevocationAdded != 0 {
		t.Fatalf("kiểm tra lại phải êm: %v %+v", err, st)
	}
}

// Gói sai chữ ký trên máy chủ: báo lỗi, không báo bản mới, không nạp gì.
func TestV06UpdateCheckRejectsBadSignature(t *testing.T) {
	defer v06TestEnv(t)()
	_, otherPriv := testKeypair(t)
	pack, _ := SignLibraryUpdate(otherPriv, LibraryUpdate{
		LibraryVersion: "9.9.9", ReleasedAt: "2026-12-27",
		Templates: []Template{sampleUpdateTemplate("so-la-v06", "Sớ lạ")},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, pack)
	}))
	defer srv.Close()
	store := loadStore()
	store.Settings.UpdateURL = srv.URL + "/cap-nhat-mau.json"
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	st, err := v06RunUpdateCheck("thu-cong")
	if err == nil || st.HasUpdate || st.LibraryError == "" {
		t.Fatalf("gói sai chữ ký phải bị từ chối: %v %+v", err, st)
	}
}

// Vòng định kỳ: bật + có URL + tới hạn thì tự kiểm tra; tắt được.
func TestV06PeriodicCheckerRunsAndStops(t *testing.T) {
	defer v06TestEnv(t)()
	priv, _, err := unlockAdminKey("QuangDev-Dev-2026")
	if err != nil {
		t.Fatal(err)
	}
	pack, _ := SignLibraryUpdate(priv, LibraryUpdate{
		LibraryVersion: "1.1.0", ReleasedAt: "2026-12-27",
		Templates: []Template{sampleUpdateTemplate("so-dinh-ky-v06", "Sớ định kỳ")},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, pack)
	}))
	defer srv.Close()
	store := loadStore()
	store.Settings.UpdateURL = srv.URL + "/cap-nhat-mau.json"
	if err := saveStore(store); err != nil {
		t.Fatal(err)
	}
	// Trạng thái: bật, đã tới hạn (next_check_at trong quá khứ).
	if err := saveV06UpdateState(v06UpdateState{
		Enabled: true, IntervalHours: 24, NextCheckAt: time.Now().Unix() - 60,
	}); err != nil {
		t.Fatal(err)
	}
	oldDelay, oldTick := v06CheckerInitialDelay, v06CheckerTick
	v06CheckerInitialDelay, v06CheckerTick = 10*time.Millisecond, 20*time.Millisecond
	defer func() { v06CheckerInitialDelay, v06CheckerTick = oldDelay, oldTick }()
	startV06UpdateChecker()
	defer stopV06UpdateChecker()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v06UpdateMu.Lock()
		st := loadV06UpdateState()
		v06UpdateMu.Unlock()
		if st.LastSource == "dinh-ky" && st.HasUpdate {
			return // đã tự kiểm tra định kỳ thành công
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("vòng kiểm tra định kỳ không tự chạy khi tới hạn")
}

// API cấu hình định kỳ cần admin; check-now khi chưa có URL trả ok=false
// kèm hướng dẫn file/USB thay vì lỗi cứng.
func TestV06UpdateHTTPConfigAdminAndCheckNow(t *testing.T) {
	defer v06TestEnv(t)()
	oldDelay := v06CheckerInitialDelay
	v06CheckerInitialDelay = time.Hour // không để vòng nền chạy trong test này
	defer func() { v06CheckerInitialDelay = oldDelay }()
	mux := http.NewServeMux()
	registerV06UpdateCheck(mux)
	defer stopV06UpdateChecker()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v06/update/check-now", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	var view map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&view)
	resp.Body.Close()
	if resp.StatusCode != 200 || view["ok"] != false || view["mode"] != "file-usb" {
		t.Fatalf("check-now chưa có URL phải trả ok=false + file-usb: %d %+v", resp.StatusCode, view)
	}

	resp, _ = http.Post(srv.URL+"/api/v06/update/config", "application/json",
		strings.NewReader(`{"enabled":false,"interval_hours":12}`))
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("cấu hình định kỳ không admin phải 401, nhận %d", resp.StatusCode)
	}
	adminMu.Lock()
	adminSessions["v06-test-token"] = &adminSession{label: "test", expires: time.Now().Add(time.Hour)}
	adminMu.Unlock()
	defer func() {
		adminMu.Lock()
		delete(adminSessions, "v06-test-token")
		adminMu.Unlock()
	}()
	req, _ := http.NewRequest("POST", srv.URL+"/api/v06/update/config",
		strings.NewReader(`{"enabled":false,"interval_hours":12}`))
	req.Header.Set("X-Admin-Token", "v06-test-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(resp.Body).Decode(&view)
	resp.Body.Close()
	if resp.StatusCode != 200 || view["enabled"] != false || view["interval_hours"] != float64(12) {
		t.Fatalf("cấu hình định kỳ có admin sai: %d %+v", resp.StatusCode, view)
	}
	if view["update_url"] == nil {
		t.Fatal("admin phải thấy trường update_url (rỗng khi chưa cấu hình)")
	}
}
