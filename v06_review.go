package main

// Quy trình duyệt mẫu (v0.6.0, nhóm B).
//
// Mỗi mẫu có trạng thái duyệt riêng: nháp → đã duyệt → chính thức, kèm
// tên người duyệt, ngày duyệt và ghi chú dị bản. Trạng thái duyệt lưu ở
// file RIÊNG v06-review.json trong dataDir — không sửa struct Store, nên
// dữ liệu cũ nạp bình thường. Từ v0.6.2 cả 99 mẫu tích hợp đã được Phùng
// (chủ phần mềm) duyệt hàng loạt ngày 2026-12-26 ngay trong
// data/templates.json (trang_thai "da-duyet", chưa lên "chinh-thuc").
// QUY TẮC ƯU TIÊN: bản ghi trong v06-review.json của người dùng (nếu có)
// luôn thắng trạng thái tích hợp — trạng thái người dùng tự đặt trước đó
// (kể cả trả về nháp để sửa, hay đã lên chính thức) không bị ghi đè âm
// thầm khi nâng cấp; chỉ mẫu chưa có bản ghi riêng mới theo trạng thái
// đã duyệt tích hợp. Xóa file này là mọi mẫu trở về trạng thái tích hợp.
//
// Khóa sửa mẫu: mẫu đã duyệt/chính thức bị khóa sửa nội dung
// (templateReviewLocked). Muốn sửa phải trả mẫu về "nháp" trong quy trình
// duyệt trước (admin), sửa xong duyệt lại từ đầu. Điều phối gắn
// templateReviewLocked vào handler sửa/xóa mẫu.
//
// Gói cập nhật mẫu mang trạng thái duyệt: exportReviewStateJSONFor(ids)
// xuất JSON trạng thái duyệt của các mẫu trong gói để điều phối nhúng vào
// gói ký số (trường mới `trang_thai_duyet` kiểu json.RawMessage trong
// LibraryUpdate, thêm TRƯỚC khi ký để chữ ký bao cả phần này); khi nạp gói
// thì gọi importReviewStateJSON. Gói cũ không có trường này vẫn xác minh
// được (omitempty); gói mới nạp vào bản cũ sẽ bị từ chối chữ ký (an toàn,
// không nạp nửa vời).

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Trạng thái duyệt mẫu. Giá trị khớp validStatus trong main.go để mẫu đã
// duyệt/chính thức đóng gói cập nhật vẫn qua validateTemplate.
const (
	ReviewDraft    = "nhap"       // nháp — chờ duyệt
	ReviewApproved = "da-duyet"   // đã duyệt
	ReviewOfficial = "chinh-thuc" // chính thức
)

var reviewStatusLabel = map[string]string{
	ReviewDraft:    "Nháp — chờ duyệt",
	ReviewApproved: "Đã duyệt",
	ReviewOfficial: "Chính thức",
}

func reviewStatusRank(s string) int {
	switch s {
	case ReviewApproved:
		return 1
	case ReviewOfficial:
		return 2
	default:
		return 0
	}
}

// normalizeReviewStatus đưa các cách viết cũ/khác về 3 trạng thái duyệt.
// Trả về "" nếu không nhận diện được.
func normalizeReviewStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", "-"))) {
	case "nhap", "nhap-cho-duyet", "cho-noi-dung-chuan", "draft", "":
		return ReviewDraft
	case "da-duyet", "approved":
		return ReviewApproved
	case "chinh-thuc", "official":
		return ReviewOfficial
	}
	return ""
}

// ReviewEvent: một lần đổi trạng thái duyệt (lịch sử kiểm toán).
type ReviewEvent struct {
	At       int64  `json:"luc"` // unix
	From     string `json:"tu"`
	To       string `json:"den"`
	Reviewer string `json:"nguoi_duyet,omitempty"`
	Date     string `json:"ngay_duyet,omitempty"` // YYYY-MM-DD
	Note     string `json:"ghi_chu_di_ban,omitempty"`
}

// TemplateReview: trạng thái duyệt hiện tại của một mẫu.
type TemplateReview struct {
	TemplateID  string        `json:"template_id"`
	Status      string        `json:"trang_thai"` // nhap / da-duyet / chinh-thuc
	Reviewer    string        `json:"nguoi_duyet,omitempty"`
	ReviewedAt  string        `json:"ngay_duyet,omitempty"` // YYYY-MM-DD
	VariantNote string        `json:"ghi_chu_di_ban,omitempty"`
	UpdatedAt   int64         `json:"cap_nhat_luc,omitempty"` // unix
	History     []ReviewEvent `json:"lich_su,omitempty"`
}

// ReviewStatePack: dạng xuất/nhập trạng thái duyệt (cũng là định dạng file
// v06-review.json). Điều phối nhúng nguyên JSON này vào gói cập nhật mẫu.
type ReviewStatePack struct {
	Loai      string                    `json:"loai"` // "quangdev-so-trang-thai-duyet"
	PhienBan  int                       `json:"phien_ban"`
	XuatLuc   string                    `json:"xuat_luc,omitempty"`
	Reviews   map[string]TemplateReview `json:"reviews"`
	UpdatedAt int64                     `json:"cap_nhat_luc,omitempty"`
}

const reviewPackLoai = "quangdev-so-trang-thai-duyet"

var reviewMu sync.Mutex

func reviewDataDir() string {
	if dataDir != "" {
		return dataDir
	}
	return effectiveFallbackDir()
}

func reviewPath() string { return filepath.Join(reviewDataDir(), "v06-review.json") }

// loadReviewState đọc file trạng thái duyệt. Chưa có file = chưa duyệt mẫu
// nào (không lỗi). File hỏng thì báo lỗi rõ ràng, không tự ghi đè mất dữ
// liệu duyệt. Người gọi phải giữ reviewMu.
func loadReviewState() (ReviewStatePack, error) {
	pack := ReviewStatePack{Loai: reviewPackLoai, PhienBan: 1, Reviews: map[string]TemplateReview{}}
	b, err := os.ReadFile(reviewPath())
	if os.IsNotExist(err) {
		return pack, nil
	}
	if err != nil {
		return pack, err
	}
	if err := json.Unmarshal(b, &pack); err != nil {
		return pack, fmt.Errorf("file trạng thái duyệt mẫu (v06-review.json) bị hỏng: %v", err)
	}
	if pack.Reviews == nil {
		pack.Reviews = map[string]TemplateReview{}
	}
	for id, rec := range pack.Reviews {
		rec.TemplateID = id
		if st := normalizeReviewStatus(rec.Status); st != "" {
			rec.Status = st
		} else {
			rec.Status = ReviewDraft
		}
		pack.Reviews[id] = rec
	}
	pack.Loai = reviewPackLoai
	if pack.PhienBan == 0 {
		pack.PhienBan = 1
	}
	return pack, nil
}

// saveReviewState ghi nguyên tử (file tạm + đổi tên) để mất điện giữa chừng
// không làm hỏng file duyệt. Người gọi phải giữ reviewMu.
func saveReviewState(pack ReviewStatePack) error {
	pack.Loai = reviewPackLoai
	if pack.PhienBan == 0 {
		pack.PhienBan = 1
	}
	if pack.Reviews == nil {
		pack.Reviews = map[string]TemplateReview{}
	}
	pack.UpdatedAt = time.Now().Unix()
	b, err := json.MarshalIndent(pack, "", " ")
	if err != nil {
		return err
	}
	dir := reviewDataDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp := reviewPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, reviewPath())
}

// reviewBaseTemplates: tập mẫu tính tiến độ duyệt — mẫu tích hợp (99 mẫu)
// với bản chính thức từ gói cập nhật ghi đè theo mã, cộng mẫu chính thức
// mới trong gói. Mẫu tự tạo không tính vào tiến độ 99 mẫu, trừ khi
// includeUser=true (để duyệt/khóa cả mẫu tự tạo nếu muốn).
func reviewBaseTemplates(includeUser bool) []Template {
	updated := map[string]Template{}
	for _, t := range updatedTemplates {
		updated[t.ID] = t
	}
	out := make([]Template, 0, len(templates)+len(updatedTemplates))
	seen := map[string]bool{}
	for _, t := range templates {
		if u, ok := updated[t.ID]; ok {
			out = append(out, u)
		} else {
			out = append(out, t)
		}
		seen[t.ID] = true
	}
	for _, t := range updatedTemplates {
		if !seen[t.ID] {
			out = append(out, t)
			seen[t.ID] = true
		}
	}
	if includeUser {
		out = append(out, userTemplates...)
	}
	return out
}

// defaultReviewFor: trạng thái duyệt suy từ chính mẫu khi chưa có bản ghi
// duyệt riêng (mẫu trong gói cập nhật đã ghi "chinh-thuc" + người duyệt thì
// coi như đã chính thức).
func defaultReviewFor(t Template) TemplateReview {
	rec := TemplateReview{TemplateID: t.ID, Status: normalizeReviewStatus(t.TrangThai)}
	if rec.Status == "" {
		rec.Status = ReviewDraft
	}
	if rec.Status != ReviewDraft {
		if r := strings.TrimSpace(t.NguoiDuyet); r != "" && !strings.EqualFold(r, "Chưa duyệt") {
			rec.Reviewer = r
		}
		rec.ReviewedAt = t.NgayDuyet
		if rec.ReviewedAt == "" {
			rec.ReviewedAt = t.NgayCapNhat
		}
		rec.VariantNote = t.GhiChuDuyet
	}
	return rec
}

func effectiveReview(t Template, pack ReviewStatePack) TemplateReview {
	if rec, ok := pack.Reviews[t.ID]; ok {
		return rec
	}
	return defaultReviewFor(t)
}

// templateReviewStatus trả trạng thái duyệt hiện tại của một mẫu
// ("nhap"/"da-duyet"/"chinh-thuc"); mẫu không tồn tại trả "nhap".
func templateReviewStatus(id string) string {
	reviewMu.Lock()
	defer reviewMu.Unlock()
	pack, err := loadReviewState()
	if err != nil {
		return ReviewDraft
	}
	if rec, ok := pack.Reviews[id]; ok {
		return rec.Status
	}
	if t := findTemplate(id); t != nil {
		return defaultReviewFor(*t).Status
	}
	return ReviewDraft
}

// templateReviewLocked: mẫu đã duyệt hoặc chính thức thì khóa sửa nội dung.
// Điều phối gắn vào handler sửa/xóa mẫu, ví dụ:
//
//	if templateReviewLocked(t.ID) {
//	    http.Error(w, "Mẫu đã duyệt nên bị khóa sửa. Hãy trả mẫu về nháp trong quy trình duyệt trước khi sửa.", 423)
//	    return
//	}
func templateReviewLocked(id string) bool {
	return reviewStatusRank(templateReviewStatus(id)) >= reviewStatusRank(ReviewApproved)
}

// ReviewProgress: tiến độ duyệt trên tập mẫu nền (99 mẫu tích hợp + mẫu
// chính thức từ gói cập nhật).
type ReviewProgress struct {
	Total       int            `json:"tong"`
	Draft       int            `json:"nhap"`
	Approved    int            `json:"da_duyet"`
	Official    int            `json:"chinh_thuc"`
	DonePercent float64        `json:"phan_tram_xong"` // % đã duyệt + chính thức
	ByTier      map[string]any `json:"theo_tang"`
}

func computeReviewProgress(pack ReviewStatePack) ReviewProgress {
	p := ReviewProgress{ByTier: map[string]any{}}
	type tierCount struct{ total, done int }
	tiers := map[int]*tierCount{}
	for _, t := range reviewBaseTemplates(false) {
		st := effectiveReview(t, pack).Status
		p.Total++
		tc := tiers[t.Tang]
		if tc == nil {
			tc = &tierCount{}
			tiers[t.Tang] = tc
		}
		tc.total++
		switch st {
		case ReviewApproved:
			p.Approved++
			tc.done++
		case ReviewOfficial:
			p.Official++
			tc.done++
		default:
			p.Draft++
		}
	}
	if p.Total > 0 {
		p.DonePercent = float64(p.Approved+p.Official) * 100 / float64(p.Total)
	}
	for tang, tc := range tiers {
		p.ByTier[strconv.Itoa(tang)] = map[string]int{"tong": tc.total, "da_xong": tc.done}
	}
	return p
}

// validateReviewTransition: quy tắc chuyển trạng thái.
//   - Tiến từng bước: nháp → đã duyệt → chính thức (không nhảy cóc).
//   - Lùi để sửa: đã duyệt → nháp, chính thức → đã duyệt (rồi → nháp).
//   - Duyệt/chính thức bắt buộc có tên người duyệt.
func validateReviewTransition(from, to, reviewer string) error {
	if to == "" {
		return fmt.Errorf("trạng thái duyệt không hợp lệ (chỉ nhận nhap, da-duyet, chinh-thuc)")
	}
	if from == to {
		return fmt.Errorf("mẫu đã ở trạng thái %q rồi", reviewStatusLabel[to])
	}
	fr, tr := reviewStatusRank(from), reviewStatusRank(to)
	if tr > fr+1 {
		return fmt.Errorf("phải duyệt từng bước: nháp → đã duyệt → chính thức, không chuyển thẳng từ %q lên %q",
			reviewStatusLabel[from], reviewStatusLabel[to])
	}
	if tr < fr-1 {
		return fmt.Errorf("hạ trạng thái từng bước một: chính thức → đã duyệt → nháp")
	}
	if tr >= reviewStatusRank(ReviewApproved) && strings.TrimSpace(reviewer) == "" {
		return fmt.Errorf("cần ghi tên người duyệt khi chuyển sang %q", reviewStatusLabel[to])
	}
	return nil
}

type reviewUpdateReq struct {
	IDs         []string `json:"ids"`
	ID          string   `json:"id"`
	Status      string   `json:"trang_thai"`
	Reviewer    string   `json:"nguoi_duyet"`
	ReviewedAt  string   `json:"ngay_duyet"` // YYYY-MM-DD, trống = hôm nay
	VariantNote string   `json:"ghi_chu_di_ban"`
	ClearNote   bool     `json:"xoa_ghi_chu"`
}

// updateTemplateReviews đổi trạng thái duyệt cho một hoặc nhiều mẫu (duyệt
// hàng loạt). Mẫu lỗi từng cái được gom vào skipped, mẫu đúng vẫn áp dụng.
func updateTemplateReviews(req reviewUpdateReq, now time.Time) (updated []TemplateReview, skipped []map[string]string, err error) {
	ids := req.IDs
	if req.ID != "" {
		ids = append([]string{req.ID}, ids...)
	}
	if len(ids) == 0 {
		return nil, nil, fmt.Errorf("chưa chọn mẫu nào để duyệt")
	}
	to := normalizeReviewStatus(req.Status)
	if to == "" || strings.TrimSpace(req.Status) == "" {
		return nil, nil, fmt.Errorf("trạng thái duyệt không hợp lệ (chỉ nhận nhap, da-duyet, chinh-thuc)")
	}
	date := strings.TrimSpace(req.ReviewedAt)
	if date != "" {
		if _, e := time.Parse("2006-01-02", date); e != nil {
			return nil, nil, fmt.Errorf("ngày duyệt phải dạng YYYY-MM-DD (ví dụ 2026-12-26)")
		}
	} else {
		date = now.Format("2006-01-02")
	}
	reviewMu.Lock()
	defer reviewMu.Unlock()
	pack, err := loadReviewState()
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		t := findTemplate(id)
		if t == nil {
			skipped = append(skipped, map[string]string{"id": id, "ly_do": "không tìm thấy mẫu này"})
			continue
		}
		cur := effectiveReview(*t, pack)
		reviewer := strings.TrimSpace(req.Reviewer)
		if reviewer == "" {
			reviewer = cur.Reviewer // duyệt tiếp bước sau giữ người duyệt cũ nếu không ghi mới
		}
		if e := validateReviewTransition(cur.Status, to, reviewer); e != nil {
			skipped = append(skipped, map[string]string{"id": id, "ly_do": e.Error()})
			continue
		}
		rec := cur
		rec.TemplateID = id
		rec.Status = to
		if to == ReviewDraft {
			// Trả về nháp để sửa: xóa người/ngày duyệt hiện tại,
			// lịch sử vẫn giữ để truy vết.
			rec.Reviewer = ""
			rec.ReviewedAt = ""
		} else {
			rec.Reviewer = reviewer
			rec.ReviewedAt = date
		}
		if req.ClearNote {
			rec.VariantNote = ""
		} else if strings.TrimSpace(req.VariantNote) != "" {
			rec.VariantNote = strings.TrimSpace(req.VariantNote)
		}
		rec.UpdatedAt = now.Unix()
		rec.History = append(rec.History, ReviewEvent{
			At: now.Unix(), From: cur.Status, To: to,
			Reviewer: rec.Reviewer, Date: rec.ReviewedAt, Note: rec.VariantNote,
		})
		pack.Reviews[id] = rec
		updated = append(updated, rec)
	}
	if len(updated) > 0 {
		if err := saveReviewState(pack); err != nil {
			return nil, skipped, err
		}
	}
	return updated, skipped, nil
}

// exportReviewState xuất trạng thái duyệt hiệu lực của toàn bộ tập mẫu nền
// (kèm cả mẫu chưa có bản ghi riêng, theo trạng thái gốc của mẫu).
func exportReviewState() (ReviewStatePack, error) {
	return exportReviewStateFor(nil)
}

// exportReviewStateFor xuất trạng thái duyệt của các mẫu theo danh sách mã
// (ids rỗng = toàn bộ tập mẫu nền). Dùng khi đóng gói cập nhật mẫu: chỉ
// mang trạng thái duyệt của các mẫu trong gói.
func exportReviewStateFor(ids []string) (ReviewStatePack, error) {
	reviewMu.Lock()
	defer reviewMu.Unlock()
	pack, err := loadReviewState()
	if err != nil {
		return ReviewStatePack{}, err
	}
	out := ReviewStatePack{
		Loai: reviewPackLoai, PhienBan: 1,
		XuatLuc: time.Now().Format(time.RFC3339),
		Reviews: map[string]TemplateReview{},
	}
	if len(ids) == 0 {
		for _, t := range reviewBaseTemplates(false) {
			out.Reviews[t.ID] = effectiveReview(t, pack)
		}
	} else {
		for _, id := range ids {
			if t := findTemplate(id); t != nil {
				out.Reviews[id] = effectiveReview(*t, pack)
			} else if rec, ok := pack.Reviews[id]; ok {
				out.Reviews[id] = rec
			}
		}
	}
	return out, nil
}

// exportReviewStateJSONFor: bản JSON của exportReviewStateFor, sẵn sàng
// nhúng làm json.RawMessage vào gói cập nhật mẫu trước khi ký.
func exportReviewStateJSONFor(ids []string) ([]byte, error) {
	pack, err := exportReviewStateFor(ids)
	if err != nil {
		return nil, err
	}
	return json.Marshal(pack)
}

func exportReviewStateJSON() ([]byte, error) { return exportReviewStateJSONFor(nil) }

// importReviewState gộp trạng thái duyệt từ gói vào máy này. Bản ghi mới
// hơn (cap_nhat_luc lớn hơn) thắng; bằng nhau thì trạng thái cao hơn
// thắng — nhập gói cũ không làm mẫu đã duyệt tụt xuống nháp. Bản ghi cho
// mẫu chưa có trên máy vẫn được lưu (gói mẫu có thể nạp sau).
func importReviewState(in ReviewStatePack) (added, updated, skipped int, err error) {
	if in.Loai != "" && in.Loai != reviewPackLoai {
		return 0, 0, 0, fmt.Errorf("đây không phải gói trạng thái duyệt mẫu QuangDev Sớ")
	}
	reviewMu.Lock()
	defer reviewMu.Unlock()
	pack, err := loadReviewState()
	if err != nil {
		return 0, 0, 0, err
	}
	for id, rec := range in.Reviews {
		st := normalizeReviewStatus(rec.Status)
		if !slugRe.MatchString(id) || st == "" {
			skipped++
			continue
		}
		rec.TemplateID = id
		rec.Status = st
		if st != ReviewDraft && strings.TrimSpace(rec.Reviewer) == "" {
			skipped++ // đã duyệt/chính thức mà không rõ người duyệt thì không nhận
			continue
		}
		cur, ok := pack.Reviews[id]
		if !ok {
			pack.Reviews[id] = rec
			added++
			continue
		}
		if rec.UpdatedAt > cur.UpdatedAt ||
			(rec.UpdatedAt == cur.UpdatedAt && reviewStatusRank(rec.Status) > reviewStatusRank(cur.Status)) {
			pack.Reviews[id] = rec
			updated++
		} else {
			skipped++
		}
	}
	if added+updated > 0 {
		if err := saveReviewState(pack); err != nil {
			return 0, 0, skipped, err
		}
	}
	return added, updated, skipped, nil
}

// importReviewStateJSON: bản JSON của importReviewState — điều phối gọi
// sau khi nạp gói cập nhật mẫu có kèm trường trang_thai_duyet.
func importReviewStateJSON(b []byte) (added, updated, skipped int, err error) {
	if len(strings.TrimSpace(string(b))) == 0 {
		return 0, 0, 0, nil // gói cũ không mang trạng thái duyệt: bỏ qua êm
	}
	var pack ReviewStatePack
	if err := json.Unmarshal(b, &pack); err != nil {
		return 0, 0, 0, fmt.Errorf("trạng thái duyệt trong gói không đúng định dạng JSON")
	}
	return importReviewState(pack)
}

type reviewListItem struct {
	ID            string        `json:"id"`
	Ten           string        `json:"ten"`
	Nhom          string        `json:"nhom"`
	Tang          int           `json:"tang"`
	SuKien        string        `json:"su_kien"`
	PhienBan      string        `json:"phien_ban"`
	TrangThaiGoc  string        `json:"trang_thai_goc"`
	Nguon         string        `json:"nguon"`
	TrangThai     string        `json:"trang_thai_duyet"`
	TrangThaiNhan string        `json:"trang_thai_duyet_nhan"`
	NguoiDuyet    string        `json:"nguoi_duyet,omitempty"`
	NgayDuyet     string        `json:"ngay_duyet,omitempty"`
	GhiChuDiBan   string        `json:"ghi_chu_di_ban,omitempty"`
	KhoaSua       bool          `json:"khoa_sua"`
	CapNhatLuc    int64         `json:"cap_nhat_luc,omitempty"`
	LichSu        []ReviewEvent `json:"lich_su,omitempty"`
}

// registerV06Review đăng ký API quy trình duyệt mẫu. Điều phối gọi trong
// main() cạnh registerPhase3/registerPhase4:
//
//	registerV06Review(mux)
//
// Endpoint:
//   - GET  /api/v06/review?trang_thai=&nhom=&tang=&q=&gom_mau_tu_tao=1
//     danh sách + tiến độ duyệt (progress luôn tính trên tập mẫu nền).
//   - POST /api/v06/review/update (adminOnly) {id|ids, trang_thai,
//     nguoi_duyet, ngay_duyet?, ghi_chu_di_ban?, xoa_ghi_chu?}
//   - GET  /api/v06/review/export?ids=a,b (adminOnly) tải JSON trạng thái duyệt.
//   - POST /api/v06/review/import (adminOnly) nhập JSON trạng thái duyệt.
func registerV06Review(mux *http.ServeMux) {
	mux.HandleFunc("/api/v06/review", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Chỉ dùng GET cho danh sách duyệt mẫu.", 405)
			return
		}
		q := r.URL.Query()
		filterStatus := ""
		if v := q.Get("trang_thai"); v != "" {
			filterStatus = normalizeReviewStatus(v)
			if filterStatus == "" {
				http.Error(w, "Lọc trạng thái không hợp lệ (nhap, da-duyet, chinh-thuc).", 400)
				return
			}
		}
		filterTang, _ := strconv.Atoi(q.Get("tang"))
		filterNhom := strings.TrimSpace(q.Get("nhom"))
		search := normalize(q.Get("q"))
		includeUser := q.Get("gom_mau_tu_tao") == "1"

		reviewMu.Lock()
		pack, err := loadReviewState()
		reviewMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		items := []reviewListItem{}
		for _, t := range reviewBaseTemplates(includeUser) {
			rec := effectiveReview(t, pack)
			if filterStatus != "" && rec.Status != filterStatus {
				continue
			}
			if filterTang != 0 && t.Tang != filterTang {
				continue
			}
			if filterNhom != "" && t.Nhom != filterNhom {
				continue
			}
			if search != "" && !strings.Contains(normalize(t.Ten+" "+t.ID+" "+t.SuKien), search) {
				continue
			}
			items = append(items, reviewListItem{
				ID: t.ID, Ten: t.Ten, Nhom: t.Nhom, Tang: t.Tang, SuKien: t.SuKien,
				PhienBan: t.PhienBan, TrangThaiGoc: t.TrangThai, Nguon: t.Nguon,
				TrangThai: rec.Status, TrangThaiNhan: reviewStatusLabel[rec.Status],
				NguoiDuyet: rec.Reviewer, NgayDuyet: rec.ReviewedAt,
				GhiChuDiBan: rec.VariantNote,
				KhoaSua:     reviewStatusRank(rec.Status) >= reviewStatusRank(ReviewApproved),
				CapNhatLuc:  rec.UpdatedAt, LichSu: rec.History,
			})
		}
		sort.Slice(items, func(i, j int) bool {
			if items[i].Tang != items[j].Tang {
				return items[i].Tang < items[j].Tang
			}
			return items[i].Ten < items[j].Ten
		})
		writeJSON(w, map[string]any{
			"ok": true, "progress": computeReviewProgress(pack),
			"tong_hien_thi": len(items), "items": items,
		})
	})

	mux.HandleFunc("/api/v06/review/update", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để cập nhật duyệt mẫu.", 405)
			return
		}
		var req reviewUpdateReq
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "Dữ liệu duyệt mẫu không đúng định dạng JSON.", 400)
			return
		}
		updated, skipped, err := updateTemplateReviews(req, time.Now())
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if len(updated) == 0 {
			msgs := make([]string, 0, len(skipped))
			for _, s := range skipped {
				msgs = append(msgs, s["id"]+": "+s["ly_do"])
			}
			http.Error(w, "Không cập nhật được mẫu nào. "+strings.Join(msgs, "; "), 400)
			return
		}
		reviewMu.Lock()
		pack, _ := loadReviewState()
		reviewMu.Unlock()
		writeJSON(w, map[string]any{
			"ok": true, "updated": updated, "skipped": skipped,
			"progress": computeReviewProgress(pack),
		})
	}))

	mux.HandleFunc("/api/v06/review/export", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		if v := strings.TrimSpace(r.URL.Query().Get("ids")); v != "" {
			ids = strings.Split(v, ",")
		}
		b, err := exportReviewStateJSONFor(ids)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=quangdev-so-trang-thai-duyet.json")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(b)
	}))

	mux.HandleFunc("/api/v06/review/import", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Chỉ dùng POST để nhập trạng thái duyệt.", 405)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		added, updated, skipped, err := importReviewStateJSON(b)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		reviewMu.Lock()
		pack, _ := loadReviewState()
		reviewMu.Unlock()
		writeJSON(w, map[string]any{
			"ok": true, "added": added, "updated": updated, "skipped": skipped,
			"progress": computeReviewProgress(pack),
		})
	}))
}
