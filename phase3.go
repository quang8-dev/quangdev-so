package main

// API giai đoạn 3: bản quyền, khu quản trị, cập nhật mẫu online.
//
// Khu quản trị mở bằng mật khẩu admin (mở khóa riêng ký key). Phiên quản
// trị giữ khóa riêng trong bộ nhớ máy, hết hạn sau 2 giờ. Trình sửa mẫu
// (giai đoạn 2) cũng nằm sau đăng nhập quản trị này.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	qrcode "quangdev-so/internal/qrcode"
)

type adminSession struct {
	priv    ed25519.PrivateKey
	label   string
	expires time.Time
}

var (
	adminMu       sync.Mutex
	adminSessions = map[string]*adminSession{}
)

func adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentAdmin(r) == nil {
			http.Error(w, "Cần đăng nhập quản trị (mật khẩu admin) để dùng chức năng này.", 401)
			return
		}
		next(w, r)
	}
}

func currentAdmin(r *http.Request) *adminSession {
	token := r.Header.Get("X-Admin-Token")
	if token == "" {
		token = r.URL.Query().Get("admin_token")
	}
	adminMu.Lock()
	defer adminMu.Unlock()
	s, ok := adminSessions[token]
	if !ok || time.Now().After(s.expires) {
		if ok {
			delete(adminSessions, token)
		}
		return nil
	}
	return s
}

func fetchJSON(url string, out any) error {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("URL chưa cấu hình hoặc không hợp lệ")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("không tải được từ máy chủ cập nhật: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("máy chủ cập nhật trả lỗi %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("dữ liệu từ máy chủ không đúng định dạng JSON")
	}
	return nil
}

func registerPhase3(mux *http.ServeMux) {
	// ---- Trạng thái bản quyền + thư viện (công khai trên máy này) ----
	mux.HandleFunc("/api/license/status", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if store.TrialStart == 0 {
			store.TrialStart = time.Now().Unix()
			_ = saveStore(store)
		}
		st := currentStatus(store, time.Now())
		writeJSON(w, map[string]any{
			"status": st, "machine_id": MachineID(), "app_version": appVersion,
			"plans": store.plansWithPrices(), "purchase": store.purchaseInfo(),
			"price_note":      "Giá tạm — Phùng chốt giá bán chính thức sau, sửa được trong khu quản trị.",
			"library_version": store.LibraryVersion,
			"library_history": store.LibraryHistory,
			"has_backup":      store.LibraryBackup != nil,
			"update_url_set":  store.Settings.UpdateURL != "",
		})
	})

	// Kích hoạt offline bằng chuỗi key hoặc nội dung file bản quyền.
	mux.HandleFunc("/api/license/activate", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key string `json:"key"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		lic, err := ParseAndVerifyLicense(pinnedPublicKey(), in.Key)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		revoked := map[string]bool{}
		for _, id := range store.RevokedIDs {
			revoked[id] = true
		}
		st := EvaluateStatus(time.Now(), time.Unix(store.TrialStart, 0), &lic, MachineID(), revoked)
		if st.State == StateWrongMachine || st.State == StateRevoked {
			http.Error(w, st.Message, 400)
			return
		}
		if st.State == StateLocked {
			http.Error(w, "Key này đã hết hạn và qua thời gian ân hạn, không kích hoạt được nữa. Vui lòng mua/gia hạn key mới.", 400)
			return
		}
		store.LicenseKey = strings.TrimSpace(in.Key)
		if strings.HasPrefix(store.LicenseKey, "{") {
			var wrap struct {
				Key string `json:"key"`
			}
			if json.Unmarshal([]byte(store.LicenseKey), &wrap) == nil && wrap.Key != "" {
				store.LicenseKey = strings.TrimSpace(wrap.Key)
			}
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "status": currentStatus(store, time.Now())})
	})

	// Nhập danh sách thu hồi từ file (offline).
	mux.HandleFunc("/api/license/revocation/import", func(w http.ResponseWriter, r *http.Request) {
		var sr SignedRevocation
		if err := json.NewDecoder(r.Body).Decode(&sr); err != nil {
			http.Error(w, "File danh sách thu hồi không đúng định dạng.", 400)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		added, err := applyRevocation(&store, sr)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "added": added, "status": currentStatus(store, time.Now())})
	})

	// Kiểm tra thu hồi online qua URL cấu hình.
	mux.HandleFunc("/api/license/revocation/check-online", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		store := loadStore()
		url := store.Settings.RevocationURL
		storeMu.Unlock()
		if url == "" {
			http.Error(w, "Chưa cấu hình URL kiểm tra thu hồi (khu quản trị → Cài đặt). Chưa có máy chủ thật; vẫn nhập được danh sách thu hồi từ file.", 400)
			return
		}
		var sr SignedRevocation
		if err := fetchJSON(url, &sr); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		storeMu.Lock()
		defer storeMu.Unlock()
		store = loadStore()
		added, err := applyRevocation(&store, sr)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "added": added, "status": currentStatus(store, time.Now())})
	})

	// ---- Cập nhật thư viện mẫu ----
	applyPack := func(w http.ResponseWriter, pack SignedLibraryUpdate, source string) {
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		added, updated, err := applyLibraryUpdate(&store, pack, source, time.Now())
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		syncGlobals(store)
		_, _, _, _ = importReviewStateJSON(pack.Update.ReviewState)
		writeJSON(w, map[string]any{"ok": true, "added": added, "updated": updated,
			"library_version": store.LibraryVersion})
	}
	// Nhập gói cập nhật từ file/USB (máy offline).
	mux.HandleFunc("/api/library/apply-file", func(w http.ResponseWriter, r *http.Request) {
		var pack SignedLibraryUpdate
		if err := json.NewDecoder(io.LimitReader(r.Body, 10<<20)).Decode(&pack); err != nil {
			http.Error(w, "File gói cập nhật không đúng định dạng JSON.", 400)
			return
		}
		applyPack(w, pack, "file")
	})
	// Kiểm tra cập nhật online (chưa nạp, chỉ báo phiên bản mới).
	mux.HandleFunc("/api/library/check-online", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		store := loadStore()
		url := store.Settings.UpdateURL
		cur := store.LibraryVersion
		storeMu.Unlock()
		if url == "" {
			http.Error(w, "Chưa cấu hình URL cập nhật mẫu (khu quản trị → Cài đặt). Chưa có máy chủ thật; vẫn nhập được gói cập nhật từ file/USB.", 400)
			return
		}
		var pack SignedLibraryUpdate
		if err := fetchJSON(url, &pack); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		if err := VerifyLibraryUpdate(pinnedPublicKey(), pack); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "current_version": cur,
			"new_version": pack.Update.LibraryVersion, "released_at": pack.Update.ReleasedAt,
			"count": len(pack.Update.Templates), "note": pack.Update.Note,
			"has_update": pack.Update.LibraryVersion != cur})
	})
	// Tải và nạp cập nhật online (xác minh chữ ký trước khi nạp).
	mux.HandleFunc("/api/library/apply-online", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		url := loadStore().Settings.UpdateURL
		storeMu.Unlock()
		if url == "" {
			http.Error(w, "Chưa cấu hình URL cập nhật mẫu (khu quản trị → Cài đặt).", 400)
			return
		}
		var pack SignedLibraryUpdate
		if err := fetchJSON(url, &pack); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		applyPack(w, pack, "online")
	})
	// Khôi phục thư viện về bản trước lần cập nhật gần nhất.
	mux.HandleFunc("/api/library/rollback", func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if err := rollbackLibrary(&store, time.Now()); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		syncGlobals(store)
		writeJSON(w, map[string]any{"ok": true, "library_version": store.LibraryVersion})
	})

	// ---- Đăng nhập quản trị ----
	mux.HandleFunc("/api/admin/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Password string `json:"password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		priv, label, err := unlockAdminKey(in.Password)
		if err != nil {
			http.Error(w, "Mật khẩu admin không đúng.", 401)
			return
		}
		b := make([]byte, 24)
		_, _ = rand.Read(b)
		token := hex.EncodeToString(b)
		adminMu.Lock()
		adminSessions[token] = &adminSession{priv: priv, label: label, expires: time.Now().Add(2 * time.Hour)}
		adminMu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "token": token, "key_label": label})
	})
	mux.HandleFunc("/api/admin/logout", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		adminMu.Lock()
		delete(adminSessions, r.Header.Get("X-Admin-Token"))
		adminMu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	}))

	// ---- Cài đặt quản trị: giá, liên hệ, URL cập nhật/thu hồi ----
	mux.HandleFunc("/api/admin/settings", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if r.Method == http.MethodPost {
			var in Settings
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			store.Settings = in
			if err := saveStore(store); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
		writeJSON(w, map[string]any{"settings": store.Settings,
			"plans": store.plansWithPrices(), "purchase": store.purchaseInfo()})
	}))

	// ---- Khách hàng ----
	mux.HandleFunc("/api/admin/customers", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if r.Method == http.MethodPost {
			var c Customer
			if err := json.NewDecoder(r.Body).Decode(&c); err != nil || strings.TrimSpace(c.Name) == "" {
				http.Error(w, "Khách hàng phải có tên.", 400)
				return
			}
			if c.ID == "" {
				c.ID = newID("KH")
				c.Created = time.Now().Unix()
				store.Customers = append(store.Customers, c)
			} else {
				found := false
				for i := range store.Customers {
					if store.Customers[i].ID == c.ID {
						store.Customers[i] = c
						found = true
					}
				}
				if !found {
					store.Customers = append(store.Customers, c)
				}
			}
			if err := saveStore(store); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "customer": c})
			return
		}
		if store.Customers == nil {
			store.Customers = []Customer{}
		}
		writeJSON(w, map[string]any{"customers": store.Customers})
	}))
	mux.HandleFunc("/api/admin/customers/delete", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		out := store.Customers[:0]
		for _, c := range store.Customers {
			if c.ID != in.ID {
				out = append(out, c)
			}
		}
		store.Customers = out
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	// ---- Tạo / thu hồi / chuyển key ----
	issueKey := func(store *Store, priv ed25519.PrivateKey, customerID, customer, planID, machineID, transferOf string) (IssuedKey, error) {
		plan, ok := planByID(planID)
		if !ok {
			return IssuedKey{}, fmt.Errorf("gói bản quyền không hợp lệ")
		}
		if strings.TrimSpace(customer) == "" || strings.TrimSpace(machineID) == "" {
			return IssuedKey{}, fmt.Errorf("cần tên khách hàng và mã máy của khách")
		}
		now := time.Now()
		var expires int64
		if plan.Months > 0 {
			expires = now.AddDate(0, plan.Months, 0).Unix()
		}
		lic := License{
			Version: 1, Product: "quangdev-so", ID: newID("QDS"),
			Customer: customer, Plan: planID, MachineID: strings.TrimSpace(machineID),
			IssuedAt: now.Unix(), ExpiresAt: expires, TransferOf: transferOf,
		}
		key, err := SignLicense(priv, lic)
		if err != nil {
			return IssuedKey{}, err
		}
		rec := IssuedKey{
			LicenseID: lic.ID, CustomerID: customerID, Customer: customer,
			Plan: planID, MachineID: lic.MachineID, Key: key,
			IssuedAt: lic.IssuedAt, ExpiresAt: expires, TransferOf: transferOf,
		}
		store.IssuedKeys = append(store.IssuedKeys, rec)
		return rec, nil
	}

	mux.HandleFunc("/api/admin/keys", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		sess := currentAdmin(r)
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		if r.Method == http.MethodPost {
			var in struct {
				CustomerID string `json:"customer_id"`
				Customer   string `json:"customer"`
				Plan       string `json:"plan"`
				MachineID  string `json:"machine_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			rec, err := issueKey(&store, sess.priv, in.CustomerID, in.Customer, in.Plan, in.MachineID, "")
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if err := saveStore(store); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "issued": rec,
				"license_file": map[string]string{"key": rec.Key}})
			return
		}
		if store.IssuedKeys == nil {
			store.IssuedKeys = []IssuedKey{}
		}
		writeJSON(w, map[string]any{"keys": store.IssuedKeys})
	}))

	mux.HandleFunc("/api/admin/keys/revoke", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			LicenseID string `json:"license_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		found := false
		for i := range store.IssuedKeys {
			if store.IssuedKeys[i].LicenseID == in.LicenseID {
				store.IssuedKeys[i].Revoked = true
				found = true
			}
		}
		if !found {
			http.Error(w, "Không tìm thấy key này trong sổ cấp key.", 404)
			return
		}
		seen := false
		for _, id := range store.RevokedIDs {
			if id == in.LicenseID {
				seen = true
			}
		}
		if !seen {
			store.RevokedIDs = append(store.RevokedIDs, in.LicenseID)
		}
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	// Chuyển key sang máy mới đúng một lần; key cũ bị thu hồi.
	mux.HandleFunc("/api/admin/keys/transfer", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		sess := currentAdmin(r)
		var in struct {
			LicenseID string `json:"license_id"`
			MachineID string `json:"machine_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		idx := -1
		for i := range store.IssuedKeys {
			if store.IssuedKeys[i].LicenseID == in.LicenseID {
				idx = i
			}
		}
		if idx < 0 {
			http.Error(w, "Không tìm thấy key này trong sổ cấp key.", 404)
			return
		}
		orig := store.IssuedKeys[idx]
		if orig.TransferCount >= 1 {
			http.Error(w, "Key này đã được chuyển máy một lần rồi, không chuyển thêm được.", 400)
			return
		}
		rec, err := issueKey(&store, sess.priv, orig.CustomerID, orig.Customer, orig.Plan, in.MachineID, orig.LicenseID)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		// issueKey đã append vào store; cập nhật lại bản ghi gốc.
		for i := range store.IssuedKeys {
			if store.IssuedKeys[i].LicenseID == orig.LicenseID {
				store.IssuedKeys[i].Revoked = true
				store.IssuedKeys[i].TransferCount++
				store.IssuedKeys[i].TransferredTo = rec.LicenseID
			}
		}
		store.RevokedIDs = append(store.RevokedIDs, orig.LicenseID)
		if err := saveStore(store); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "issued": rec,
			"license_file": map[string]string{"key": rec.Key}})
	}))

	// Xuất danh sách thu hồi ký số để gửi/đưa lên máy chủ.
	mux.HandleFunc("/api/admin/revocation/export", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		sess := currentAdmin(r)
		storeMu.Lock()
		defer storeMu.Unlock()
		store := loadStore()
		ids := store.RevokedIDs
		if ids == nil {
			ids = []string{}
		}
		sr, err := SignRevocation(sess.priv, RevocationList{
			Version: 1, Product: "quangdev-so",
			IssuedAt: time.Now().Unix(), RevokedIDs: ids,
		})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=quangdev-so-thu-hoi.json")
		writeJSON(w, sr)
	}))

	// Mã QR chứa chuỗi key để gửi khách quét/nhập.
	mux.HandleFunc("/api/admin/qr", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("key")
		if key == "" {
			http.Error(w, "Thiếu key.", 400)
			return
		}
		png, err := qrcode.Encode(key, qrcode.Medium, 320)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Disposition", "attachment; filename=quangdev-so-key-qr.png")
		_, _ = w.Write(png)
	}))

	// ---- Tạo gói cập nhật mẫu ký số (quản trị) ----
	// Chọn mẫu theo danh sách mã; để trống = đóng gói toàn bộ mẫu tự tạo
	// (nơi Phùng biên tập mẫu đã duyệt trước khi phát hành).
	mux.HandleFunc("/api/admin/library/create-pack", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		sess := currentAdmin(r)
		var in struct {
			LibraryVersion string   `json:"library_version"`
			Note           string   `json:"note"`
			TemplateIDs    []string `json:"template_ids"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if strings.TrimSpace(in.LibraryVersion) == "" {
			http.Error(w, "Cần phiên bản thư viện mới (ví dụ 1.1.0).", 400)
			return
		}
		storeMu.Lock()
		store := loadStore()
		syncGlobals(store)
		storeMu.Unlock()
		var tpls []Template
		if len(in.TemplateIDs) == 0 {
			tpls = append(tpls, store.UserTemplates...)
		} else {
			for _, id := range in.TemplateIDs {
				if t := findTemplate(id); t != nil {
					cp := *t
					cp.TuTao = false
					tpls = append(tpls, cp)
				}
			}
		}
		if len(tpls) == 0 {
			http.Error(w, "Không có mẫu nào để đóng gói. Hãy biên tập mẫu đã duyệt trong trình sửa mẫu trước.", 400)
			return
		}
		for i := range tpls {
			tpls[i].TuTao = false
			if err := validateTemplate(tpls[i]); err != nil {
				http.Error(w, fmt.Sprintf("Mẫu %q không hợp lệ: %v", tpls[i].ID, err), 400)
				return
			}
		}
		ids := make([]string, 0, len(tpls))
		for _, t := range tpls {
			ids = append(ids, t.ID)
		}
		reviewJSON, _ := exportReviewStateJSONFor(ids)
		pack, err := SignLibraryUpdate(sess.priv, LibraryUpdate{
			LibraryVersion: strings.TrimSpace(in.LibraryVersion),
			ReleasedAt:     time.Now().Format("2006-01-02"),
			Note:           in.Note,
			Templates:      tpls,
			ReviewState:    reviewJSON,
		})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Disposition",
			"attachment; filename=quangdev-so-cap-nhat-mau-"+pack.Update.LibraryVersion+".json")
		writeJSON(w, pack)
	}))
}
