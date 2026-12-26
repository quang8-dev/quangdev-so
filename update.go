package main

// Cập nhật thư viện mẫu ký số (giai đoạn 3).
//
// Gói cập nhật là file JSON gồm nội dung cập nhật + chữ ký Ed25519 bằng
// khóa riêng của QuangDev Sớ; phần mềm xác minh bằng khóa công khai ghim
// trong exe trước khi nạp. Gói sai chữ ký/hỏng bị từ chối. Mẫu tự tạo của
// người dùng không bao giờ bị ghi đè. Trước mỗi lần cập nhật, thư viện
// chính thức hiện tại được sao lưu để khôi phục (rollback) được.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Phiên bản thư viện mẫu tích hợp sẵn trong exe v0.3.
const builtinLibraryVersion = "1.0.0"

type LibraryUpdate struct {
	Loai           string          `json:"loai"` // "quangdev-so-cap-nhat-mau"
	LibraryVersion string          `json:"library_version"`
	ReleasedAt     string          `json:"released_at"` // YYYY-MM-DD
	Note           string          `json:"note,omitempty"`
	Templates      []Template      `json:"templates"`
	ReviewState    json.RawMessage `json:"trang_thai_duyet,omitempty"`
}

type SignedLibraryUpdate struct {
	Update    LibraryUpdate `json:"update"`
	Signature string        `json:"signature"` // base64url Ed25519 trên JSON của Update
}

func SignLibraryUpdate(priv ed25519.PrivateKey, upd LibraryUpdate) (SignedLibraryUpdate, error) {
	if upd.Loai == "" {
		upd.Loai = "quangdev-so-cap-nhat-mau"
	}
	b, err := json.Marshal(upd)
	if err != nil {
		return SignedLibraryUpdate{}, err
	}
	return SignedLibraryUpdate{
		Update:    upd,
		Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, b)),
	}, nil
}

func VerifyLibraryUpdate(pub ed25519.PublicKey, pack SignedLibraryUpdate) error {
	if pack.Update.Loai != "quangdev-so-cap-nhat-mau" {
		return errors.New("file này không phải gói cập nhật mẫu QuangDev Sớ")
	}
	if strings.TrimSpace(pack.Update.LibraryVersion) == "" {
		return errors.New("gói cập nhật thiếu phiên bản thư viện")
	}
	if len(pack.Update.Templates) == 0 {
		return errors.New("gói cập nhật không chứa mẫu nào")
	}
	b, err := json.Marshal(pack.Update)
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(pack.Signature)
	if err != nil {
		return errors.New("gói cập nhật bị hỏng (phần chữ ký)")
	}
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, b, sig) {
		return errors.New("chữ ký gói cập nhật không hợp lệ — gói có thể đã bị sửa, phần mềm từ chối nạp")
	}
	for _, t := range pack.Update.Templates {
		if err := validateTemplate(t); err != nil {
			return fmt.Errorf("mẫu %q trong gói không hợp lệ: %w", t.ID, err)
		}
	}
	return nil
}

// applyLibraryUpdate nạp gói đã xác minh vào store: sao lưu thư viện
// chính thức hiện tại, gộp mẫu theo mã (thêm mới/thay bản chính thức cũ),
// ghi lịch sử cập nhật. Mẫu tự tạo của người dùng không bị đụng tới.
func applyLibraryUpdate(store *Store, pack SignedLibraryUpdate, source string, now time.Time) (added, updated int, err error) {
	if err := VerifyLibraryUpdate(pinnedPublicKey(), pack); err != nil {
		return 0, 0, err
	}
	backup := LibraryBackup{
		Version:   store.LibraryVersion,
		Templates: append([]Template{}, store.UpdatedTemplates...),
		SavedAt:   now.Unix(),
	}
	if backup.Version == "" {
		backup.Version = builtinLibraryVersion
	}
	store.LibraryBackup = &backup

	index := map[string]int{}
	for i, t := range store.UpdatedTemplates {
		index[t.ID] = i
	}
	for _, t := range pack.Update.Templates {
		t.TuTao = false
		if t.NgayCapNhat == "" {
			t.NgayCapNhat = pack.Update.ReleasedAt
		}
		if i, ok := index[t.ID]; ok {
			store.UpdatedTemplates[i] = t
			updated++
		} else {
			index[t.ID] = len(store.UpdatedTemplates)
			store.UpdatedTemplates = append(store.UpdatedTemplates, t)
			added++
		}
	}
	store.LibraryVersion = pack.Update.LibraryVersion
	store.LibraryHistory = append(store.LibraryHistory, LibraryLog{
		Version: pack.Update.LibraryVersion,
		At:      now.Unix(),
		Count:   len(pack.Update.Templates),
		Note:    pack.Update.Note,
		Source:  source,
	})
	return added, updated, nil
}

// rollbackLibrary khôi phục thư viện chính thức về bản sao lưu trước lần
// cập nhật gần nhất. Bản hiện tại trở thành bản sao lưu mới (khôi phục
// ngược lại được nếu đổi ý).
func rollbackLibrary(store *Store, now time.Time) error {
	if store.LibraryBackup == nil {
		return errors.New("chưa có bản sao lưu thư viện nào để khôi phục")
	}
	current := LibraryBackup{
		Version:   store.LibraryVersion,
		Templates: append([]Template{}, store.UpdatedTemplates...),
		SavedAt:   now.Unix(),
	}
	store.LibraryVersion = store.LibraryBackup.Version
	store.UpdatedTemplates = append([]Template{}, store.LibraryBackup.Templates...)
	store.LibraryBackup = &current
	store.LibraryHistory = append(store.LibraryHistory, LibraryLog{
		Version: store.LibraryVersion,
		At:      now.Unix(),
		Count:   len(store.UpdatedTemplates),
		Note:    "Khôi phục thư viện về bản trước lần cập nhật gần nhất",
		Source:  "rollback",
	})
	return nil
}
