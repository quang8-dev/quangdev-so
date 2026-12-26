package main

// Tự kiểm tra cập nhật mẫu + thu hồi key qua mạng (v0.6.0, nhóm B).
//
// Bối cảnh chốt với Phùng (2026-12-26): CHƯA có máy chủ thật. Luồng chính
// hiện nay là file/USB: xuất gói cập nhật mẫu ký số + danh sách thu hồi ra
// file ở máy quản trị, chép USB sang máy khách, nạp bằng các endpoint sẵn
// có (/api/library/apply-file, /api/license/revocation/import). Phần này
// chỉ bổ sung lớp "khi nào có máy chủ": URL cập nhật/thu hồi để trống sẵn
// trong Settings (khu quản trị → Cài đặt), sau này điền URL vào là kiểm
// tra tay + kiểm tra định kỳ chạy ngay, không cần sửa phần mềm. Thành
// phần máy chủ mẫu để triển khai sau nằm ở thư mục server/.
//
// Tái dùng tối đa logic cũ: fetchJSON + VerifyLibraryUpdate (phase3.go /
// update.go) cho gói mẫu, applyRevocation (license.go) cho thu hồi. Kiểm
// tra chỉ BÁO có bản mẫu mới, không tự nạp (nạp vẫn qua
// /api/library/apply-online hoặc apply-file như cũ); danh sách thu hồi thì
// áp dụng luôn vì đã ký số và chỉ thêm key bị thu hồi, giống endpoint
// /api/license/revocation/check-online sẵn có.
//
// Trạng thái lần kiểm tra cuối + cấu hình định kỳ lưu ở file riêng
// v06-updatecheck.json trong dataDir (không sửa struct Store).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// v06UpdateState: cấu hình + kết quả lần kiểm tra gần nhất.
type v06UpdateState struct {
	Enabled       bool `json:"enabled"`        // kiểm tra định kỳ (chỉ chạy khi đã cấu hình URL)
	IntervalHours int  `json:"interval_hours"` // chu kỳ kiểm tra, giờ

	LastCheckAt int64  `json:"last_check_at,omitempty"` // unix
	NextCheckAt int64  `json:"next_check_at,omitempty"` // unix
	LastSource  string `json:"last_source,omitempty"`   // "thu-cong" / "dinh-ky"
	LastOK      bool   `json:"last_ok"`
	LastError   string `json:"last_error,omitempty"`

	// Kết quả kiểm tra gói mẫu (chỉ báo, chưa nạp).
	LibraryChecked bool   `json:"library_checked,omitempty"`
	CurrentVersion string `json:"current_version,omitempty"`
	HasUpdate      bool   `json:"has_update,omitempty"`
	NewVersion     string `json:"new_version,omitempty"`
	ReleasedAt     string `json:"released_at,omitempty"`
	TemplateCount  int    `json:"template_count,omitempty"`
	Note           string `json:"note,omitempty"`
	LibraryError   string `json:"library_error,omitempty"`

	// Kết quả kiểm tra thu hồi (đã áp dụng nếu chữ ký hợp lệ).
	RevocationChecked  bool   `json:"revocation_checked,omitempty"`
	RevocationAdded    int    `json:"revocation_added,omitempty"`
	RevocationIssuedAt int64  `json:"revocation_issued_at,omitempty"`
	RevocationError    string `json:"revocation_error,omitempty"`

	// Phiên bản người dùng đã bấm "để sau" — không nhắc lại bản đó nữa.
	DismissedVersion string `json:"dismissed_version,omitempty"`
}

func defaultV06UpdateState() v06UpdateState {
	return v06UpdateState{Enabled: true, IntervalHours: 24}
}

var (
	v06UpdateMu       sync.Mutex
	v06UpdateChecking bool

	v06CheckerMu      sync.Mutex
	v06CheckerStop    chan struct{}
	v06CheckerRunning bool
	// Nhịp vòng lặp nền; test rút ngắn các biến này.
	v06CheckerInitialDelay = 90 * time.Second
	v06CheckerTick         = time.Minute
)

func v06UpdateStatePath() string {
	return filepath.Join(reviewDataDir(), "v06-updatecheck.json")
}

// loadV06UpdateState: chưa có file = mặc định (bật định kỳ 24 giờ, nhưng
// chỉ thực sự kiểm tra khi đã điền URL). Người gọi giữ v06UpdateMu hoặc
// chấp nhận đọc bản mới nhất trên đĩa.
func loadV06UpdateState() v06UpdateState {
	st := defaultV06UpdateState()
	b, err := os.ReadFile(v06UpdateStatePath())
	if err != nil {
		return st
	}
	// Giải mã đè lên mặc định: file ghi enabled=false vẫn tắt đúng,
	// trường thiếu lấy mặc định.
	_ = json.Unmarshal(b, &st)
	if st.IntervalHours < 1 {
		st.IntervalHours = 24
	}
	if st.IntervalHours > 720 {
		st.IntervalHours = 720
	}
	return st
}

func saveV06UpdateState(st v06UpdateState) error {
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return err
	}
	dir := reviewDataDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp := v06UpdateStatePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, v06UpdateStatePath())
}

// v06CompareVersions so hai phiên bản thư viện dạng "1.2.3" (bỏ hậu tố
// "-nhap" v.v.). Trả về -1/0/1.
func v06CompareVersions(a, b string) int {
	parse := func(v string) []int {
		v = strings.TrimSpace(v)
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		parts := strings.Split(v, ".")
		out := make([]int, len(parts))
		for i, p := range parts {
			out[i], _ = strconv.Atoi(strings.TrimSpace(p))
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

const v06NoURLMessage = "Chưa cấu hình URL cập nhật/thu hồi (chưa có máy chủ — để trống là đúng hiện nay). " +
	"Cứ dùng file/USB: xuất gói cập nhật mẫu ký số và danh sách thu hồi ra file ở máy quản trị, " +
	"chép USB sang máy khách rồi nạp ở mục Bản quyền/Cập nhật mẫu. Khi nào có máy chủ, " +
	"điền URL vào khu quản trị → Cài đặt là kiểm tra qua mạng chạy ngay."

// v06RunUpdateCheck kiểm tra ngay một lượt theo URL trong Settings:
// gói mẫu (chỉ báo bản mới) + danh sách thu hồi (áp dụng luôn). Một phía
// lỗi không chặn phía kia; kết quả + lỗi được lưu vào trạng thái.
func v06RunUpdateCheck(source string) (v06UpdateState, error) {
	v06UpdateMu.Lock()
	if v06UpdateChecking {
		st := loadV06UpdateState()
		v06UpdateMu.Unlock()
		return st, fmt.Errorf("đang kiểm tra cập nhật rồi, chờ một chút")
	}
	v06UpdateChecking = true
	v06UpdateMu.Unlock()
	defer func() {
		v06UpdateMu.Lock()
		v06UpdateChecking = false
		v06UpdateMu.Unlock()
	}()

	storeMu.Lock()
	store := loadStore()
	updateURL := strings.TrimSpace(store.Settings.UpdateURL)
	revocationURL := strings.TrimSpace(store.Settings.RevocationURL)
	currentVersion := store.LibraryVersion
	storeMu.Unlock()

	now := time.Now()
	v06UpdateMu.Lock()
	st := loadV06UpdateState()
	v06UpdateMu.Unlock()
	st.LastCheckAt = now.Unix()
	st.LastSource = source
	st.CurrentVersion = currentVersion
	st.NextCheckAt = now.Add(time.Duration(st.IntervalHours) * time.Hour).Unix()
	st.LibraryChecked = false
	st.RevocationChecked = false
	st.LibraryError = ""
	st.RevocationError = ""
	st.RevocationAdded = 0

	if updateURL == "" && revocationURL == "" {
		st.LastOK = false
		st.LastError = v06NoURLMessage
		st.HasUpdate = false
		v06UpdateMu.Lock()
		_ = saveV06UpdateState(st)
		v06UpdateMu.Unlock()
		return st, fmt.Errorf("%s", v06NoURLMessage)
	}

	var errs []string

	// ---- Gói cập nhật mẫu: tải + xác minh chữ ký, chỉ báo bản mới ----
	if updateURL != "" {
		var pack SignedLibraryUpdate
		if err := fetchJSON(updateURL, &pack); err != nil {
			st.LibraryError = err.Error()
			errs = append(errs, "gói mẫu: "+err.Error())
		} else if err := VerifyLibraryUpdate(pinnedPublicKey(), pack); err != nil {
			st.LibraryError = err.Error()
			errs = append(errs, "gói mẫu: "+err.Error())
		} else {
			st.LibraryChecked = true
			st.NewVersion = pack.Update.LibraryVersion
			st.ReleasedAt = pack.Update.ReleasedAt
			st.TemplateCount = len(pack.Update.Templates)
			st.Note = pack.Update.Note
			st.HasUpdate = v06CompareVersions(pack.Update.LibraryVersion, currentVersion) > 0
		}
	}

	// ---- Danh sách thu hồi: tải + áp dụng (đã ký số, chỉ thêm) ----
	if revocationURL != "" {
		var sr SignedRevocation
		if err := fetchJSON(revocationURL, &sr); err != nil {
			st.RevocationError = err.Error()
			errs = append(errs, "thu hồi: "+err.Error())
		} else {
			storeMu.Lock()
			store = loadStore()
			added, err := applyRevocation(&store, sr)
			if err == nil {
				err = saveStore(store)
			}
			storeMu.Unlock()
			if err != nil && strings.Contains(err.Error(), "cũ hơn") {
				// Máy đã có bản thu hồi mới hơn/bằng: coi như đã kiểm tra xong.
				st.RevocationChecked = true
				st.RevocationAdded = 0
				st.RevocationIssuedAt = sr.List.IssuedAt
			} else if err != nil {
				st.RevocationError = err.Error()
				errs = append(errs, "thu hồi: "+err.Error())
			} else {
				st.RevocationChecked = true
				st.RevocationAdded = added
				st.RevocationIssuedAt = sr.List.IssuedAt
			}
		}
	}

	st.LastOK = len(errs) == 0
	st.LastError = strings.Join(errs, "; ")
	v06UpdateMu.Lock()
	_ = saveV06UpdateState(st)
	v06UpdateMu.Unlock()
	if len(errs) > 0 {
		return st, fmt.Errorf("%s", st.LastError)
	}
	return st, nil
}

// v06UpdateStatusView: dạng trả cho giao diện. URL chỉ hiện khi đã đăng
// nhập quản trị; người dùng thường chỉ thấy đã cấu hình hay chưa + thông
// báo bản mẫu mới.
func v06UpdateStatusView(r *http.Request) map[string]any {
	storeMu.Lock()
	store := loadStore()
	storeMu.Unlock()
	v06UpdateMu.Lock()
	st := loadV06UpdateState()
	checking := v06UpdateChecking
	v06UpdateMu.Unlock()

	updateURL := strings.TrimSpace(store.Settings.UpdateURL)
	revocationURL := strings.TrimSpace(store.Settings.RevocationURL)
	notify := st.HasUpdate && st.NewVersion != "" && st.NewVersion != st.DismissedVersion
	view := map[string]any{
		"ok":                   true,
		"mode":                 "file-usb", // chưa có máy chủ: file/USB là luồng chính
		"update_url_set":       updateURL != "",
		"revocation_url_set":   revocationURL != "",
		"enabled":              st.Enabled,
		"interval_hours":       st.IntervalHours,
		"checking":             checking,
		"last_check_at":        st.LastCheckAt,
		"next_check_at":        st.NextCheckAt,
		"last_source":          st.LastSource,
		"last_ok":              st.LastOK,
		"last_error":           st.LastError,
		"library_checked":      st.LibraryChecked,
		"current_version":      store.LibraryVersion,
		"has_update":           st.HasUpdate,
		"notify":               notify,
		"new_version":          st.NewVersion,
		"released_at":          st.ReleasedAt,
		"template_count":       st.TemplateCount,
		"note":                 st.Note,
		"library_error":        st.LibraryError,
		"revocation_checked":   st.RevocationChecked,
		"revocation_added":     st.RevocationAdded,
		"revocation_issued_at": st.RevocationIssuedAt,
		"revocation_error":     st.RevocationError,
		"dismissed_version":    st.DismissedVersion,
		"offline_hint":         "Chưa có máy chủ: cập nhật mẫu và thu hồi key dùng file/USB là chính — xuất gói ký số/danh sách thu hồi ra file ở máy quản trị, chép USB, nạp ở máy khách. URL để trống sẵn; sau này có máy chủ điền vào là dùng.",
	}
	if updateURL != "" || revocationURL != "" {
		view["mode"] = "online"
	}
	if currentAdmin(r) != nil {
		view["update_url"] = updateURL
		view["revocation_url"] = revocationURL
	}
	return view
}

// startV06UpdateChecker chạy goroutine nền kiểm tra định kỳ. Chỉ thực sự
// gọi mạng khi: bật định kỳ + đã cấu hình ít nhất một URL + tới hạn kiểm
// tra. Chưa có máy chủ/URL trống thì vòng lặp nằm im, không lỗi, không
// làm phiền. Gọi nhiều lần chỉ chạy một vòng.
func startV06UpdateChecker() {
	v06CheckerMu.Lock()
	if v06CheckerRunning {
		v06CheckerMu.Unlock()
		return
	}
	stop := make(chan struct{})
	v06CheckerStop = stop
	v06CheckerRunning = true
	v06CheckerMu.Unlock()

	go func() {
		defer func() {
			v06CheckerMu.Lock()
			v06CheckerRunning = false
			v06CheckerMu.Unlock()
		}()
		// Chờ phần mềm khởi động xong + có mạng rồi mới xét lượt đầu.
		select {
		case <-stop:
			return
		case <-time.After(v06CheckerInitialDelay):
		}
		for {
			v06MaybePeriodicCheck()
			select {
			case <-stop:
				return
			case <-time.After(v06CheckerTick):
			}
		}
	}()
}

// stopV06UpdateChecker tắt vòng kiểm tra định kỳ (tắt hẳn phần mềm, hoặc
// test). Bật lại bằng startV06UpdateChecker.
func stopV06UpdateChecker() {
	v06CheckerMu.Lock()
	defer v06CheckerMu.Unlock()
	if v06CheckerRunning && v06CheckerStop != nil {
		close(v06CheckerStop)
		v06CheckerStop = nil
	}
}

func v06MaybePeriodicCheck() {
	v06UpdateMu.Lock()
	st := loadV06UpdateState()
	v06UpdateMu.Unlock()
	if !st.Enabled {
		return
	}
	storeMu.Lock()
	settings := loadStore().Settings
	storeMu.Unlock()
	if strings.TrimSpace(settings.UpdateURL) == "" && strings.TrimSpace(settings.RevocationURL) == "" {
		return // chưa có máy chủ: không gọi mạng, file/USB là luồng chính
	}
	if st.NextCheckAt > 0 && time.Now().Unix() < st.NextCheckAt {
		return
	}
	_, _ = v06RunUpdateCheck("dinh-ky") // lỗi đã lưu vào trạng thái để giao diện hiện
}

// registerV06UpdateCheck đăng ký API kiểm tra cập nhật/thu hồi + khởi động
// vòng kiểm tra định kỳ. Điều phối gọi trong main() cạnh registerPhase3:
//
//	registerV06UpdateCheck(mux)
//
// Endpoint:
//   - GET  /api/v06/update/status — trạng thái lần kiểm tra cuối, có bản
//     mẫu mới không (notify), chế độ file-usb/online.
//   - POST /api/v06/update/check-now — kiểm tra ngay theo URL đã cấu hình
//     (chưa cấu hình URL thì trả ok=false kèm hướng dẫn dùng file/USB).
//   - POST /api/v06/update/config (adminOnly) {enabled, interval_hours}.
//   - POST /api/v06/update/dismiss {version} — ẩn thông báo bản này.
func registerV06UpdateCheck(mux *http.ServeMux) {
	mux.HandleFunc("/api/v06/update/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, v06UpdateStatusView(r))
	})

	mux.HandleFunc("/api/v06/update/check-now", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để kiểm tra cập nhật ngay.", 405)
			return
		}
		_, err := v06RunUpdateCheck("thu-cong")
		view := v06UpdateStatusView(r)
		if err != nil {
			view["ok"] = false
			view["error"] = err.Error()
		}
		writeJSON(w, view)
	})

	mux.HandleFunc("/api/v06/update/config", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để cấu hình kiểm tra định kỳ.", 405)
			return
		}
		var in struct {
			Enabled       *bool `json:"enabled"`
			IntervalHours *int  `json:"interval_hours"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "Cấu hình không đúng định dạng JSON.", 400)
			return
		}
		v06UpdateMu.Lock()
		st := loadV06UpdateState()
		if in.Enabled != nil {
			st.Enabled = *in.Enabled
		}
		if in.IntervalHours != nil {
			if *in.IntervalHours < 1 || *in.IntervalHours > 720 {
				v06UpdateMu.Unlock()
				http.Error(w, "Chu kỳ kiểm tra phải từ 1 đến 720 giờ.", 400)
				return
			}
			st.IntervalHours = *in.IntervalHours
		}
		base := st.LastCheckAt
		if base == 0 {
			base = time.Now().Unix()
		}
		st.NextCheckAt = base + int64(st.IntervalHours)*3600
		err := saveV06UpdateState(st)
		v06UpdateMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, v06UpdateStatusView(r))
	}))

	mux.HandleFunc("/api/v06/update/dismiss", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST.", 405)
			return
		}
		var in struct {
			Version string `json:"version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		v06UpdateMu.Lock()
		st := loadV06UpdateState()
		if strings.TrimSpace(in.Version) != "" {
			st.DismissedVersion = strings.TrimSpace(in.Version)
		} else {
			st.DismissedVersion = st.NewVersion
		}
		err := saveV06UpdateState(st)
		v06UpdateMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, v06UpdateStatusView(r))
	})

	startV06UpdateChecker()
}
