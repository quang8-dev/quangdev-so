package main

// Bản quyền QuangDev Sớ (giai đoạn 3), theo mẫu thiết kế QuangDev Lab
// nhưng dùng cặp khóa Ed25519 riêng của QuangDev Sớ (assets/public_key.txt
// ghim trong exe, khóa riêng mã hóa trong assets/admin_key.enc.json,
// mở bằng mật khẩu admin lúc chạy).
//
// Bản v0.3 dùng cặp khóa DEV + mật khẩu admin tạm ghi trong README.
// Trước khi bán PHẢI tạo khóa chính thức bằng mật khẩu thật của Phùng
// (go run ./cmd/keysetup) rồi build lại; key DEV sẽ hết hiệu lực.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

//go:embed assets/public_key.txt
var publicKeyHex string

//go:embed assets/admin_key.enc.json
var adminKeyEncJSON []byte

func pinnedPublicKey() ed25519.PublicKey {
	b, err := hex.DecodeString(strings.TrimSpace(publicKeyHex))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil
	}
	return ed25519.PublicKey(b)
}

// ---- Gói bản quyền ----

type Plan struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Months   int    `json:"months"` // 0 = trọn đời
	PriceVND int64  `json:"price_vnd"`
}

// Giá mặc định TẠM (cùng khung giá QuangDev Lab), sửa được trong khu
// quản trị; Phùng chốt giá bán chính thức sau.
var defaultPlans = []Plan{
	{ID: "3m", Name: "3 tháng", Months: 3, PriceVND: 100000},
	{ID: "6m", Name: "6 tháng", Months: 6, PriceVND: 150000},
	{ID: "1y", Name: "1 năm", Months: 12, PriceVND: 200000},
	{ID: "lifetime", Name: "Trọn đời (gồm cập nhật phiên bản mới)", Months: 0, PriceVND: 1000000},
}

func planByID(id string) (Plan, bool) {
	for _, p := range defaultPlans {
		if p.ID == id {
			return p, true
		}
	}
	return Plan{}, false
}

const (
	TrialDays = 30
	GraceDays = 5
)

// Thông tin liên hệ mua bản quyền mặc định (Phùng đã cung cấp cho
// QuangDev Lab), sửa được trong cài đặt quản trị.
var defaultPurchaseInfo = map[string]string{
	"seller": "QuangDev",
	"zalo":   "0886783572",
	"email":  "quang8@gmail.com",
	"bank":   "NGUYEN QUANG HOA — BIDV 8889199866",
}

// ---- Key bản quyền ----

type License struct {
	Version    int    `json:"v"`
	Product    string `json:"product"`
	ID         string `json:"id"`
	Customer   string `json:"customer"`
	Plan       string `json:"plan"`
	MachineID  string `json:"machine_id"`
	IssuedAt   int64  `json:"issued_at"`
	ExpiresAt  int64  `json:"expires_at"` // 0 = trọn đời
	TransferOf string `json:"transfer_of,omitempty"`
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(b))
}

// SignLicense trả về "QDS1.<payload>.<chữ ký>" (base64url).
func SignLicense(priv ed25519.PrivateKey, lic License) (string, error) {
	payload, err := json.Marshal(lic)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(priv, payload)
	enc := base64.RawURLEncoding
	return "QDS1." + enc.EncodeToString(payload) + "." + enc.EncodeToString(sig), nil
}

// ParseAndVerifyLicense nhận chuỗi key hoặc nội dung file bản quyền
// JSON dạng {"key":"QDS1...."}.
func ParseAndVerifyLicense(pub ed25519.PublicKey, key string) (License, error) {
	var lic License
	key = strings.TrimSpace(key)
	if strings.HasPrefix(key, "{") {
		var wrap struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal([]byte(key), &wrap); err == nil && wrap.Key != "" {
			key = strings.TrimSpace(wrap.Key)
		}
	}
	parts := strings.Split(key, ".")
	if len(parts) != 3 || parts[0] != "QDS1" {
		return lic, errors.New("key không đúng định dạng QuangDev Sớ")
	}
	enc := base64.RawURLEncoding
	payload, err := enc.DecodeString(parts[1])
	if err != nil {
		return lic, errors.New("key bị hỏng (phần dữ liệu)")
	}
	sig, err := enc.DecodeString(parts[2])
	if err != nil {
		return lic, errors.New("key bị hỏng (phần chữ ký)")
	}
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, payload, sig) {
		return lic, errors.New("chữ ký key không hợp lệ")
	}
	if err := json.Unmarshal(payload, &lic); err != nil {
		return lic, errors.New("nội dung key không đọc được")
	}
	if lic.Version != 1 || lic.Product != "quangdev-so" {
		return lic, errors.New("key không phải của QuangDev Sớ hoặc phiên bản chưa hỗ trợ")
	}
	return lic, nil
}

// ---- Trạng thái bản quyền ----

type LicenseState string

const (
	StateTrial        LicenseState = "trial"
	StateActive       LicenseState = "active"
	StateGrace        LicenseState = "grace"
	StateLocked       LicenseState = "locked"
	StateRevoked      LicenseState = "revoked"
	StateWrongMachine LicenseState = "wrong-machine"
)

type LicenseStatus struct {
	State       LicenseState `json:"state"`
	Plan        string       `json:"plan,omitempty"`
	PlanName    string       `json:"plan_name,omitempty"`
	Customer    string       `json:"customer,omitempty"`
	LicenseID   string       `json:"license_id,omitempty"`
	ExpiresAt   int64        `json:"expires_at,omitempty"`
	GraceEndsAt int64        `json:"grace_ends_at,omitempty"`
	DaysLeft    int          `json:"days_left"`
	CanWrite    bool         `json:"can_write"`
	Message     string       `json:"message"`
}

// EvaluateStatus tính trạng thái hiệu lực tại thời điểm now.
// lic == nil nghĩa là chưa kích hoạt, dùng thử từ trialStart.
func EvaluateStatus(now, trialStart time.Time, lic *License, machineID string, revoked map[string]bool) LicenseStatus {
	if lic != nil {
		base := LicenseStatus{Plan: lic.Plan, Customer: lic.Customer, LicenseID: lic.ID, ExpiresAt: lic.ExpiresAt}
		if p, ok := planByID(lic.Plan); ok {
			base.PlanName = p.Name
		}
		if revoked[lic.ID] {
			base.State = StateRevoked
			base.Message = "Key đã bị thu hồi. Vui lòng liên hệ QuangDev để được hỗ trợ. Bạn vẫn xem/in lại được lịch sử sớ và xuất dữ liệu."
			return base
		}
		if lic.MachineID != machineID {
			base.State = StateWrongMachine
			base.Message = "Key này gắn với một máy tính khác. Vui lòng liên hệ QuangDev để chuyển key (được chuyển một lần). Bạn vẫn xem/in lại được lịch sử sớ và xuất dữ liệu."
			return base
		}
		if lic.ExpiresAt == 0 {
			base.State = StateActive
			base.DaysLeft = -1
			base.CanWrite = true
			base.Message = "Bản quyền trọn đời đang hoạt động."
			return base
		}
		return expiryStatus(now, time.Unix(lic.ExpiresAt, 0), base, false)
	}
	exp := trialStart.AddDate(0, 0, TrialDays)
	return expiryStatus(now, exp, LicenseStatus{
		Plan: "trial", PlanName: "Dùng thử 30 ngày (đầy đủ tính năng)", ExpiresAt: exp.Unix(),
	}, true)
}

func expiryStatus(now, exp time.Time, base LicenseStatus, isTrial bool) LicenseStatus {
	graceEnd := exp.AddDate(0, 0, GraceDays)
	base.GraceEndsAt = graceEnd.Unix()
	switch {
	case now.Before(exp):
		if isTrial {
			base.State = StateTrial
		} else {
			base.State = StateActive
		}
		base.CanWrite = true
		base.DaysLeft = int(exp.Sub(now).Hours() / 24)
		base.Message = "Đang trong thời hạn sử dụng."
	case now.Before(graceEnd):
		base.State = StateGrace
		base.CanWrite = true
		base.DaysLeft = int(graceEnd.Sub(now).Hours() / 24)
		base.Message = "Đã hết hạn. Đang trong 5 ngày ân hạn — vui lòng liên hệ QuangDev mua/gia hạn bản quyền. Hết ân hạn sẽ khóa viết sớ mới (vẫn xem/in lại lịch sử và xuất dữ liệu được)."
	default:
		base.State = StateLocked
		base.DaysLeft = 0
		base.Message = "Đã hết hạn và qua thời gian ân hạn: phần mềm khóa viết sớ mới. Bạn vẫn xem/in lại được lịch sử sớ, xuất dữ liệu, và kích hoạt key mới để mở lại ngay."
	}
	return base
}

// currentStatus đọc trạng thái bản quyền từ store tại thời điểm now.
func currentStatus(store Store, now time.Time) LicenseStatus {
	revoked := map[string]bool{}
	for _, id := range store.RevokedIDs {
		revoked[id] = true
	}
	var lic *License
	if strings.TrimSpace(store.LicenseKey) != "" {
		if l, err := ParseAndVerifyLicense(pinnedPublicKey(), store.LicenseKey); err == nil {
			lic = &l
		}
	}
	trialStart := time.Unix(store.TrialStart, 0)
	if store.TrialStart == 0 {
		trialStart = now
	}
	return EvaluateStatus(now, trialStart, lic, MachineID(), revoked)
}

// requireWrite chặn viết sớ mới khi hết hạn; in lại từ lịch sử vẫn được.
func requireWrite(store Store, fromHistory bool, now time.Time) error {
	if fromHistory {
		return nil
	}
	st := currentStatus(store, now)
	if !st.CanWrite {
		return fmt.Errorf("%s", st.Message)
	}
	return nil
}

// ---- Danh sách thu hồi ký số ----

type RevocationList struct {
	Version    int      `json:"v"`
	Product    string   `json:"product"`
	IssuedAt   int64    `json:"issued_at"`
	RevokedIDs []string `json:"revoked_ids"`
}

type SignedRevocation struct {
	List      RevocationList `json:"list"`
	Signature string         `json:"signature"`
}

func SignRevocation(priv ed25519.PrivateKey, rl RevocationList) (SignedRevocation, error) {
	b, err := json.Marshal(rl)
	if err != nil {
		return SignedRevocation{}, err
	}
	return SignedRevocation{List: rl, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, b))}, nil
}

func VerifyRevocation(pub ed25519.PublicKey, sr SignedRevocation) error {
	if sr.List.Product != "quangdev-so" {
		return errors.New("danh sách thu hồi không phải của QuangDev Sớ")
	}
	b, err := json.Marshal(sr.List)
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(sr.Signature)
	if err != nil {
		return errors.New("danh sách thu hồi bị hỏng")
	}
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, b, sig) {
		return errors.New("chữ ký danh sách thu hồi không hợp lệ")
	}
	return nil
}

// applyRevocation gộp danh sách thu hồi đã xác minh vào store
// (chỉ nhận bản mới hơn bản đã có).
func applyRevocation(store *Store, sr SignedRevocation) (added int, err error) {
	if err := VerifyRevocation(pinnedPublicKey(), sr); err != nil {
		return 0, err
	}
	if sr.List.IssuedAt < store.RevocationIssuedAt {
		return 0, errors.New("danh sách thu hồi này cũ hơn bản máy đã có, không nạp")
	}
	seen := map[string]bool{}
	for _, id := range store.RevokedIDs {
		seen[id] = true
	}
	for _, id := range sr.List.RevokedIDs {
		if !seen[id] {
			store.RevokedIDs = append(store.RevokedIDs, id)
			seen[id] = true
			added++
		}
	}
	store.RevocationIssuedAt = sr.List.IssuedAt
	return added, nil
}

// ---- Mã hóa khóa riêng bằng mật khẩu admin (PBKDF2 + AES-256-GCM) ----

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hLen := 32
	numBlocks := (keyLen + hLen - 1) / hLen
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

const pbkdf2Iterations = 210000

type EncryptedKey struct {
	Version    int    `json:"v"`
	Label      string `json:"label"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
	Iterations int    `json:"iterations"`
}

func EncryptPrivateKey(priv ed25519.PrivateKey, password, label string) (EncryptedKey, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return EncryptedKey{}, err
	}
	key := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return EncryptedKey{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return EncryptedKey{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return EncryptedKey{}, err
	}
	ct := gcm.Seal(nil, nonce, []byte(priv), nil)
	return EncryptedKey{
		Version: 1, Label: label,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
		Iterations: pbkdf2Iterations,
	}, nil
}

func DecryptPrivateKey(ek EncryptedKey, password string) (ed25519.PrivateKey, error) {
	salt, err := base64.StdEncoding.DecodeString(ek.Salt)
	if err != nil {
		return nil, err
	}
	nonce, err := base64.StdEncoding.DecodeString(ek.Nonce)
	if err != nil {
		return nil, err
	}
	ct, err := base64.StdEncoding.DecodeString(ek.Ciphertext)
	if err != nil {
		return nil, err
	}
	iter := ek.Iterations
	if iter <= 0 {
		iter = pbkdf2Iterations
	}
	key := pbkdf2SHA256([]byte(password), salt, iter, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, errors.New("mật khẩu admin không đúng")
	}
	if len(pt) != ed25519.PrivateKeySize {
		return nil, errors.New("khóa ký không hợp lệ")
	}
	return ed25519.PrivateKey(pt), nil
}

// unlockAdminKey mở khóa riêng nhúng trong exe bằng mật khẩu admin.
func unlockAdminKey(password string) (ed25519.PrivateKey, string, error) {
	var ek EncryptedKey
	if err := json.Unmarshal(adminKeyEncJSON, &ek); err != nil {
		return nil, "", err
	}
	priv, err := DecryptPrivateKey(ek, password)
	return priv, ek.Label, err
}
