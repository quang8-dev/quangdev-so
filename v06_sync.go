package main

// v0.6.0 — Hạng mục 10: đồng bộ nhiều máy (nhóm D).
//
// Gói đồng bộ mã hoá bằng mật khẩu người dùng tự đặt (AES-256-GCM +
// PBKDF2-HMAC-SHA256, dùng lại pbkdf2SHA256 của license.go). Gói chứa:
// hồ sơ gia chủ, lịch sử, mẫu tự tạo, từ điển cá nhân, trạng thái duyệt
// (v06-review.json nếu có), cài đặt (giá gói/liên hệ/URL cập nhật) và hồ
// sơ máy in. TUYỆT ĐỐI KHÔNG chứa: API key AI, key bản quyền đang kích
// hoạt, sổ khách hàng/key đã cấp, danh sách thu hồi — các trường đó không
// hề được đọc vào gói (xem v06SyncCollect).
//
// KHÔNG cần máy chủ, không tài khoản đám mây (Phùng chốt 2026-12-26: chưa
// có máy chủ). Đường chính: (1) xuất/nhập file gói mã hoá — chép qua USB,
// Zalo, email tuỳ ý; (2) thư mục dùng chung do người dùng cấu hình (thư mục
// trên USB, ổ mạng nội bộ, hoặc thư mục OneDrive/Google Drive đã đồng bộ
// sẵn bằng phần mềm của hãng — QuangDev Sớ chỉ ghi/đọc một file gói trong
// đó). WebDAV PUT/GET chỉ là tuỳ chọn cấu hình sẵn để sau này có máy chủ
// mới dùng, không bắt buộc; mật khẩu WebDAV nhập mỗi lần, không bao giờ
// được lưu. Mọi đường đều do người dùng chủ động bấm, không chạy nền;
// không dùng thì phần mềm offline hoàn toàn như cũ.
//
// Nhập gói = GỘP, không ghi đè toàn bộ: mẫu tự tạo trùng id chỉ cập nhật
// khi bản trong gói mới hơn (NgayCapNhat) và luôn báo số thêm/cập nhật/bỏ
// qua; trùng id mà cũ hơn hoặc không rõ ngày thì giữ bản trên máy này.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

const (
	v06SyncFormat   = "quangdev-so-sync"
	v06SyncFileName = "quangdev-so-dong-bo.json"
	v06SyncMinPass  = 6
)

// ---------- Gói đồng bộ (phần rõ, trước khi mã hoá) ----------

type V06SyncPayload struct {
	Version       int               `json:"version"`
	ExportedAt    string            `json:"exported_at"`
	Profiles      []map[string]any  `json:"profiles"`
	History       []map[string]any  `json:"history"`
	UserTemplates []Template        `json:"user_templates"`
	PersonalDict  map[string]string `json:"personal_dict,omitempty"`
	Review        json.RawMessage   `json:"review,omitempty"` // nội dung v06-review.json nếu có
	Settings      Settings          `json:"settings,omitempty"`
	PrintProfiles []V06PrintProfile `json:"print_profiles,omitempty"`
	PrintDefault  string            `json:"print_default_id,omitempty"`
}

// v06SyncCollect gom dữ liệu được phép đồng bộ. Cố ý KHÔNG đọc store.AI,
// store.LicenseKey, store.Customers, store.IssuedKeys, store.RevokedIDs.
func v06SyncCollect() V06SyncPayload {
	storeMu.Lock()
	store := loadStore()
	storeMu.Unlock()
	p := V06SyncPayload{
		Version: 1, ExportedAt: time.Now().Format(time.RFC3339),
		Profiles: store.Profiles, History: store.History,
		UserTemplates: store.UserTemplates, PersonalDict: store.PersonalDict,
		Settings: store.Settings,
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "v06-review.json")); err == nil && json.Valid(b) {
		p.Review = json.RawMessage(b)
	}
	v06PrintMu.Lock()
	pf := v06LoadPrintFile()
	v06PrintMu.Unlock()
	p.PrintProfiles = pf.Profiles
	p.PrintDefault = pf.DefaultID
	return p
}

// ---------- Mã hoá / giải mã gói ----------

type v06SyncEnvelope struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	Iterations int    `json:"iterations"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
	CreatedAt  string `json:"created_at"`
	Note       string `json:"note"`
}

func v06SyncEncrypt(payload V06SyncPayload, password string) ([]byte, error) {
	return v06SyncEncryptIter(payload, password, pbkdf2Iterations)
}

func v06SyncEncryptIter(payload V06SyncPayload, password string, iter int) ([]byte, error) {
	if len([]rune(password)) < v06SyncMinPass {
		return nil, fmt.Errorf("mật khẩu gói đồng bộ cần ít nhất %d ký tự (nên dài hơn, và nhớ kỹ — quên là không mở lại được gói)", v06SyncMinPass)
	}
	plain, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256([]byte(password), salt, iter, 32) // AES-256
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, []byte(v06SyncFormat))
	env := v06SyncEnvelope{
		Format: v06SyncFormat, Version: 1, KDF: "PBKDF2-HMAC-SHA256",
		Iterations: iter,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
		CreatedAt:  time.Now().Format(time.RFC3339),
		Note:       "Gói đồng bộ QuangDev Sớ, mã hoá AES-256-GCM bằng mật khẩu người dùng đặt. Không chứa API key AI hay key bản quyền.",
	}
	return json.MarshalIndent(env, "", " ")
}

func v06SyncDecrypt(data []byte, password string) (V06SyncPayload, error) {
	var env v06SyncEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return V06SyncPayload{}, fmt.Errorf("file không phải gói đồng bộ QuangDev Sớ (không đọc được JSON)")
	}
	if env.Format != v06SyncFormat {
		return V06SyncPayload{}, fmt.Errorf("file không phải gói đồng bộ QuangDev Sớ (format=%q)", env.Format)
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil {
		return V06SyncPayload{}, fmt.Errorf("gói đồng bộ bị hỏng (salt)")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return V06SyncPayload{}, fmt.Errorf("gói đồng bộ bị hỏng (nonce)")
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return V06SyncPayload{}, fmt.Errorf("gói đồng bộ bị hỏng (ciphertext)")
	}
	iter := env.Iterations
	if iter <= 0 {
		iter = pbkdf2Iterations
	}
	if iter > 2_000_000 {
		return V06SyncPayload{}, fmt.Errorf("gói đồng bộ khai số vòng khoá bất thường, từ chối mở")
	}
	key := pbkdf2SHA256([]byte(password), salt, iter, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return V06SyncPayload{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return V06SyncPayload{}, err
	}
	plain, err := gcm.Open(nil, nonce, ct, []byte(v06SyncFormat))
	if err != nil {
		return V06SyncPayload{}, fmt.Errorf("mật khẩu gói đồng bộ không đúng, hoặc gói đã bị sửa/hỏng — chưa gộp dữ liệu nào")
	}
	var p V06SyncPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		return V06SyncPayload{}, fmt.Errorf("nội dung gói đồng bộ không đọc được")
	}
	return p, nil
}

// ---------- Gộp dữ liệu ----------

type V06SyncReport struct {
	ProfilesAdded      int      `json:"profiles_added"`
	ProfilesUpdated    int      `json:"profiles_updated"`
	HistoryAdded       int      `json:"history_added"`
	TemplatesAdded     int      `json:"templates_added"`
	TemplatesUpdated   int      `json:"templates_updated"`
	TemplatesSkipped   int      `json:"templates_skipped"` // trùng id, bản trên máy giữ nguyên
	SkippedTemplateIDs []string `json:"skipped_template_ids,omitempty"`
	DictAdded          int      `json:"dict_added"`
	DictUpdated        int      `json:"dict_updated"`
	Review             string   `json:"review"` // none|added|merged|kept_existing
	SettingsUpdated    bool     `json:"settings_updated"`
	PrintAdded         int      `json:"print_added"`
	PrintUpdated       int      `json:"print_updated"`
	ExportedAt         string   `json:"exported_at,omitempty"`
}

// v06ProfileKey khớp cách giao diện lưu hồ sơ: một hồ sơ cho mỗi họ tên.
func v06ProfileKey(p map[string]any) string {
	name := strings.ToLower(strings.TrimSpace(fmt.Sprint(p["ho_ten"])))
	if name == "" || name == "<nil>" {
		b, _ := json.Marshal(p)
		return string(b)
	}
	return name
}

func v06HistoryKey(h map[string]any) string {
	name := ""
	if v, ok := h["values"].(map[string]any); ok {
		name = fmt.Sprint(v["ho_ten"])
	}
	return fmt.Sprint(h["time"]) + "|" + fmt.Sprint(h["template_id"]) + "|" + name
}

// v06MergeTemplates gộp mẫu tự tạo: trùng id chỉ thay khi bản gói mới hơn
// hẳn theo NgayCapNhat; còn lại giữ bản hiện tại và ghi vào skipped.
func v06MergeTemplates(cur, incoming []Template, rep *V06SyncReport) []Template {
	idx := map[string]int{}
	for i, t := range cur {
		idx[t.ID] = i
	}
	for _, t := range incoming {
		if t.ID == "" {
			rep.TemplatesSkipped++
			continue
		}
		i, exists := idx[t.ID]
		if !exists {
			idx[t.ID] = len(cur)
			cur = append(cur, t)
			rep.TemplatesAdded++
			continue
		}
		if reflect.DeepEqual(cur[i], t) {
			continue // giống hệt, không tính là bỏ qua
		}
		if t.NgayCapNhat != "" && t.NgayCapNhat > cur[i].NgayCapNhat {
			cur[i] = t
			rep.TemplatesUpdated++
		} else {
			rep.TemplatesSkipped++
			rep.SkippedTemplateIDs = append(rep.SkippedTemplateIDs, t.ID)
		}
	}
	return cur
}

// v06MergeReview gộp trạng thái duyệt (v06-review.json, định dạng của hạng
// mục duyệt mẫu: {"reviews": {template_id: {..., "cap_nhat_luc": unix}}}):
// gộp theo từng mẫu, bản có cap_nhat_luc mới hơn thắng, mẫu chỉ có ở máy
// này được giữ nguyên. Định dạng lạ thì gộp khoá cấp 1; không gộp được thì
// giữ bản trên máy này, không ghi đè âm thầm.
func v06MergeReview(incoming json.RawMessage) string {
	if len(incoming) == 0 {
		return "none"
	}
	path := filepath.Join(dataDir, "v06-review.json")
	cur, err := os.ReadFile(path)
	if err != nil {
		if v06dAtomicWrite(path, incoming) == nil {
			return "added"
		}
		return "kept_existing"
	}
	var curObj, inObj map[string]json.RawMessage
	if json.Unmarshal(cur, &curObj) != nil || json.Unmarshal(incoming, &inObj) != nil {
		return "kept_existing"
	}
	updatedAt := func(raw json.RawMessage) int64 {
		var v struct {
			UpdatedAt int64 `json:"cap_nhat_luc"`
		}
		_ = json.Unmarshal(raw, &v)
		return v.UpdatedAt
	}
	var curReviews, inReviews map[string]json.RawMessage
	if json.Unmarshal(curObj["reviews"], &curReviews) == nil &&
		json.Unmarshal(inObj["reviews"], &inReviews) == nil && inReviews != nil {
		if curReviews == nil {
			curReviews = map[string]json.RawMessage{}
		}
		for id, rev := range inReviews {
			if old, ok := curReviews[id]; !ok || updatedAt(rev) > updatedAt(old) {
				curReviews[id] = rev
			}
		}
		mergedReviews, err := json.Marshal(curReviews)
		if err != nil {
			return "kept_existing"
		}
		for k, v := range inObj {
			if k != "reviews" {
				curObj[k] = v
			}
		}
		curObj["reviews"] = mergedReviews
	} else {
		for k, v := range inObj {
			curObj[k] = v
		}
	}
	merged, err := json.MarshalIndent(curObj, "", " ")
	if err != nil || v06dAtomicWrite(path, merged) != nil {
		return "kept_existing"
	}
	return "merged"
}

// v06SyncMerge gộp gói đã giải mã vào dữ liệu máy này và trả báo cáo.
func v06SyncMerge(p V06SyncPayload) (V06SyncReport, error) {
	rep := V06SyncReport{ExportedAt: p.ExportedAt, Review: "none"}

	storeMu.Lock()
	store := loadStore()

	profIdx := map[string]int{}
	for i, pr := range store.Profiles {
		profIdx[v06ProfileKey(pr)] = i
	}
	for _, pr := range p.Profiles {
		k := v06ProfileKey(pr)
		if i, ok := profIdx[k]; ok {
			if !reflect.DeepEqual(store.Profiles[i], pr) {
				store.Profiles[i] = pr
				rep.ProfilesUpdated++
			}
		} else {
			profIdx[k] = len(store.Profiles)
			store.Profiles = append(store.Profiles, pr)
			rep.ProfilesAdded++
		}
	}

	histSeen := map[string]bool{}
	for _, h := range store.History {
		histSeen[v06HistoryKey(h)] = true
	}
	for _, h := range p.History {
		if k := v06HistoryKey(h); !histSeen[k] {
			histSeen[k] = true
			store.History = append(store.History, h)
			rep.HistoryAdded++
		}
	}

	store.UserTemplates = v06MergeTemplates(store.UserTemplates, p.UserTemplates, &rep)

	if store.PersonalDict == nil {
		store.PersonalDict = map[string]string{}
	}
	for k, v := range p.PersonalDict {
		if cur, ok := store.PersonalDict[k]; !ok {
			store.PersonalDict[k] = v
			rep.DictAdded++
		} else if cur != v {
			store.PersonalDict[k] = v
			rep.DictUpdated++
		}
	}

	// Cài đặt: chỉ nhận trường có giá trị trong gói, không xoá cài đặt local.
	if len(p.Settings.PlanPrices) > 0 {
		if store.Settings.PlanPrices == nil {
			store.Settings.PlanPrices = map[string]int64{}
		}
		for k, v := range p.Settings.PlanPrices {
			if store.Settings.PlanPrices[k] != v {
				store.Settings.PlanPrices[k] = v
				rep.SettingsUpdated = true
			}
		}
	}
	if len(p.Settings.PurchaseInfo) > 0 {
		if store.Settings.PurchaseInfo == nil {
			store.Settings.PurchaseInfo = map[string]string{}
		}
		for k, v := range p.Settings.PurchaseInfo {
			if v != "" && store.Settings.PurchaseInfo[k] != v {
				store.Settings.PurchaseInfo[k] = v
				rep.SettingsUpdated = true
			}
		}
	}
	if p.Settings.UpdateURL != "" && p.Settings.UpdateURL != store.Settings.UpdateURL {
		store.Settings.UpdateURL = p.Settings.UpdateURL
		rep.SettingsUpdated = true
	}
	if p.Settings.RevocationURL != "" && p.Settings.RevocationURL != store.Settings.RevocationURL {
		store.Settings.RevocationURL = p.Settings.RevocationURL
		rep.SettingsUpdated = true
	}

	if err := saveStore(store); err != nil {
		storeMu.Unlock()
		return rep, fmt.Errorf("không lưu được dữ liệu sau khi gộp: %v", err)
	}
	syncGlobals(store)
	storeMu.Unlock()

	rep.Review = v06MergeReview(p.Review)

	if len(p.PrintProfiles) > 0 {
		v06PrintMu.Lock()
		pf := v06LoadPrintFile()
		idx := map[string]int{}
		for i, pr := range pf.Profiles {
			idx[pr.ID] = i
		}
		for _, pr := range p.PrintProfiles {
			if i, ok := idx[pr.ID]; ok {
				if pr.UpdatedAt > pf.Profiles[i].UpdatedAt {
					pf.Profiles[i] = pr
					rep.PrintUpdated++
				}
			} else {
				idx[pr.ID] = len(pf.Profiles)
				pf.Profiles = append(pf.Profiles, pr)
				rep.PrintAdded++
			}
		}
		if pf.DefaultID == "" && p.PrintDefault != "" {
			pf.DefaultID = p.PrintDefault
		}
		_ = v06SavePrintFile(pf)
		v06PrintMu.Unlock()
	}
	return rep, nil
}

// ---------- Cấu hình thư mục dùng chung / WebDAV (không lưu mật khẩu) ----------

type v06SyncConfig struct {
	SharedDir  string `json:"shared_dir,omitempty"`
	WebDAVURL  string `json:"webdav_url,omitempty"`
	WebDAVUser string `json:"webdav_user,omitempty"`
	// KHÔNG có trường mật khẩu: mật khẩu WebDAV nhập mỗi lần dùng.
}

var v06SyncMu sync.Mutex

func v06SyncConfigPath() string { return filepath.Join(dataDir, "v06-sync.json") }

func v06LoadSyncConfig() v06SyncConfig {
	var c v06SyncConfig
	if b, err := os.ReadFile(v06SyncConfigPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func v06SaveSyncConfig(c v06SyncConfig) error {
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	return v06dAtomicWrite(v06SyncConfigPath(), b)
}

// ---------- WebDAV (PUT/GET + Basic Auth, không lưu mật khẩu) ----------

func v06WebDAVRequest(method, rawURL, user, pass string, body []byte) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("địa chỉ WebDAV phải bắt đầu bằng http:// hoặc https:// (nên dùng https)")
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, u.String(), rd)
	if err != nil {
		return nil, err
	}
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	if method == http.MethodPut {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không kết nối được WebDAV: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, fmt.Errorf("WebDAV từ chối đăng nhập (%s) — kiểm tra tên đăng nhập/mật khẩu ứng dụng", resp.Status)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("WebDAV trả lỗi %s", resp.Status)
	}
	return data, nil
}

// ---------- Đăng ký endpoint ----------

func registerV06Sync(mux *http.ServeMux) {
	// Trạng thái + cấu hình (chỉ thư mục/URL/tên đăng nhập, không mật khẩu).
	mux.HandleFunc("/api/v06/sync/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var in v06SyncConfig
			if !v06dDecode(w, r, &in) {
				return
			}
			v06SyncMu.Lock()
			defer v06SyncMu.Unlock()
			cfg := v06LoadSyncConfig()
			cfg.SharedDir = strings.TrimSpace(in.SharedDir)
			cfg.WebDAVURL = strings.TrimSpace(in.WebDAVURL)
			cfg.WebDAVUser = strings.TrimSpace(in.WebDAVUser)
			if err := v06SaveSyncConfig(cfg); err != nil {
				v06dErr(w, 500, err.Error())
				return
			}
			writeJSON(w, map[string]any{"ok": true, "config": cfg})
			return
		}
		cfg := v06LoadSyncConfig()
		out := map[string]any{
			"config": cfg,
			"note": "Không cần máy chủ, không tài khoản đám mây: đồng bộ bằng file gói mã hoá " +
				"(chép qua USB/Zalo/email) hoặc thư mục dùng chung là chính; WebDAV chỉ là tuỳ chọn " +
				"cấu hình sẵn để sau này có máy chủ mới dùng. Đồng bộ chỉ chạy khi bạn bấm nút; " +
				"không dùng thì phần mềm offline hoàn toàn. Gói mã hoá bằng mật khẩu bạn đặt, " +
				"không chứa API key AI/key bản quyền/sổ key. Mật khẩu WebDAV không được lưu.",
		}
		if cfg.SharedDir != "" {
			if fi, err := os.Stat(filepath.Join(cfg.SharedDir, v06SyncFileName)); err == nil {
				out["shared_package_modified"] = fi.ModTime().Format(time.RFC3339)
				out["shared_package_bytes"] = fi.Size()
			}
		}
		writeJSON(w, out)
	})

	// Xuất gói mã hoá (tải file).
	mux.HandleFunc("/api/v06/sync/export", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			Password string `json:"password"`
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		data, err := v06SyncEncrypt(v06SyncCollect(), in.Password)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+v06SyncFileName+`"`)
		_, _ = w.Write(data)
	})

	// Nhập gói: {password, package: <nội dung file gói dạng object hoặc chuỗi>}
	mux.HandleFunc("/api/v06/sync/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			Password string          `json:"password"`
			Package  json.RawMessage `json:"package"`
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		raw := []byte(in.Package)
		var asString string
		if json.Unmarshal(in.Package, &asString) == nil {
			raw = []byte(asString)
		}
		payload, err := v06SyncDecrypt(raw, in.Password)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		rep, err := v06SyncMerge(payload)
		if err != nil {
			v06dErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "report": rep})
	})

	// Thư mục dùng chung: ghi gói vào thư mục người dùng cấu hình.
	mux.HandleFunc("/api/v06/sync/folder/push", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			Password string `json:"password"`
			Dir      string `json:"dir"` // rỗng = thư mục đã cấu hình
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		dir := strings.TrimSpace(in.Dir)
		if dir == "" {
			dir = v06LoadSyncConfig().SharedDir
		}
		if dir == "" {
			v06dErr(w, 400, "Chưa cấu hình thư mục dùng chung")
			return
		}
		data, err := v06SyncEncrypt(v06SyncCollect(), in.Password)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		path := filepath.Join(dir, v06SyncFileName)
		if err := v06dAtomicWrite(path, data); err != nil {
			v06dErr(w, 500, "Không ghi được vào thư mục dùng chung: "+err.Error())
			return
		}
		// Nhớ thư mục cho lần sau (chỉ đường dẫn, không mật khẩu).
		v06SyncMu.Lock()
		cfg := v06LoadSyncConfig()
		cfg.SharedDir = dir
		_ = v06SaveSyncConfig(cfg)
		v06SyncMu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "path": path, "bytes": len(data)})
	})

	// Thư mục dùng chung: đọc gói trong thư mục và gộp.
	mux.HandleFunc("/api/v06/sync/folder/pull", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in struct {
			Password string `json:"password"`
			Dir      string `json:"dir"`
		}
		if !v06dDecode(w, r, &in) {
			return
		}
		dir := strings.TrimSpace(in.Dir)
		if dir == "" {
			dir = v06LoadSyncConfig().SharedDir
		}
		if dir == "" {
			v06dErr(w, 400, "Chưa cấu hình thư mục dùng chung")
			return
		}
		data, err := os.ReadFile(filepath.Join(dir, v06SyncFileName))
		if err != nil {
			v06dErr(w, 404, "Chưa có gói đồng bộ trong thư mục dùng chung (máy kia cần bấm 'Gửi lên thư mục' trước)")
			return
		}
		payload, err := v06SyncDecrypt(data, in.Password)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		rep, err := v06SyncMerge(payload)
		if err != nil {
			v06dErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "report": rep})
	})

	// WebDAV: PUT gói lên / GET gói về. Mật khẩu WebDAV chỉ dùng trong
	// request này, không lưu; chỉ lưu URL + tên đăng nhập nếu được yêu cầu.
	type webdavReq struct {
		URL          string `json:"url"`
		Username     string `json:"username"`
		WebDAVPass   string `json:"webdav_password"`
		SyncPassword string `json:"sync_password"`
		SaveConfig   bool   `json:"save_config"`
	}
	webdavTarget := func(in webdavReq) (string, string) {
		cfg := v06LoadSyncConfig()
		rawURL := strings.TrimSpace(in.URL)
		if rawURL == "" {
			rawURL = cfg.WebDAVURL
		}
		user := strings.TrimSpace(in.Username)
		if user == "" {
			user = cfg.WebDAVUser
		}
		if in.SaveConfig {
			v06SyncMu.Lock()
			cfg.WebDAVURL, cfg.WebDAVUser = rawURL, user
			_ = v06SaveSyncConfig(cfg)
			v06SyncMu.Unlock()
		}
		return rawURL, user
	}

	mux.HandleFunc("/api/v06/sync/webdav/push", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in webdavReq
		if !v06dDecode(w, r, &in) {
			return
		}
		rawURL, user := webdavTarget(in)
		data, err := v06SyncEncrypt(v06SyncCollect(), in.SyncPassword)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		if _, err := v06WebDAVRequest(http.MethodPut, rawURL, user, in.WebDAVPass, data); err != nil {
			v06dErr(w, 502, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "bytes": len(data)})
	})

	mux.HandleFunc("/api/v06/sync/webdav/pull", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			v06dErr(w, 405, "Chỉ dùng POST")
			return
		}
		var in webdavReq
		if !v06dDecode(w, r, &in) {
			return
		}
		rawURL, user := webdavTarget(in)
		data, err := v06WebDAVRequest(http.MethodGet, rawURL, user, in.WebDAVPass, nil)
		if err != nil {
			v06dErr(w, 502, err.Error())
			return
		}
		payload, err := v06SyncDecrypt(data, in.SyncPassword)
		if err != nil {
			v06dErr(w, 400, err.Error())
			return
		}
		rep, err := v06SyncMerge(payload)
		if err != nil {
			v06dErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "report": rep})
	})
}
