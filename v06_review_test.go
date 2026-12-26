package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v06TestEnv trỏ dataDir vào thư mục tạm + làm sạch globals mẫu, trả hàm khôi phục.
func v06TestEnv(t *testing.T) func() {
	t.Helper()
	oldDir, oldUser, oldUpdated := dataDir, userTemplates, updatedTemplates
	dataDir = t.TempDir()
	userTemplates, updatedTemplates = nil, nil
	return func() { dataDir, userTemplates, updatedTemplates = oldDir, oldUser, oldUpdated }
}

func TestV06ReviewProgressStartsAllApproved(t *testing.T) {
	defer v06TestEnv(t)()
	if len(templates) != 99 {
		t.Fatalf("kỳ vọng 99 mẫu tích hợp, có %d", len(templates))
	}
	reviewMu.Lock()
	pack, err := loadReviewState()
	reviewMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	p := computeReviewProgress(pack)
	if p.Total != 99 || p.Draft != 0 || p.Approved != 99 || p.Official != 0 || p.DonePercent != 100 {
		t.Fatalf("tiến độ ban đầu phải là 99/99 đã duyệt: %+v", p)
	}
	if got := p.ByTier["1"].(map[string]int)["tong"]; got != 20 {
		t.Fatalf("tầng 1 phải có 20 mẫu, có %d", got)
	}
	if !templateReviewLocked(templates[0].ID) {
		t.Fatal("mẫu đã duyệt tích hợp phải khóa sửa")
	}
	// Quy tắc ưu tiên: bản ghi người dùng tự đặt thắng trạng thái tích hợp.
	pack.Reviews[templates[0].ID] = TemplateReview{TemplateID: templates[0].ID, Status: ReviewDraft}
	pack.Reviews[templates[1].ID] = TemplateReview{TemplateID: templates[1].ID, Status: ReviewOfficial, Reviewer: "Thầy A"}
	p = computeReviewProgress(pack)
	if p.Draft != 1 || p.Approved != 97 || p.Official != 1 {
		t.Fatalf("trạng thái người dùng tự đặt phải được giữ nguyên: %+v", p)
	}
}

func TestV06ReviewTransitionLockAndHistory(t *testing.T) {
	defer v06TestEnv(t)()
	id := templates[0].ID
	now := time.Date(2026, 12, 26, 21, 0, 0, 0, time.Local)

	// Mẫu tích hợp đã duyệt + khóa sửa; trả về nháp để sửa thì mở khóa.
	if !templateReviewLocked(id) {
		t.Fatal("mẫu đã duyệt tích hợp phải khóa sửa")
	}
	if _, _, err := updateTemplateReviews(reviewUpdateReq{ID: id, Status: ReviewDraft}, now); err != nil {
		t.Fatal(err)
	}
	if templateReviewLocked(id) {
		t.Fatal("trả về nháp phải mở khóa sửa")
	}
	// Nhảy cóc nháp -> chính thức bị chặn.
	if _, skipped, err := updateTemplateReviews(reviewUpdateReq{
		ID: id, Status: ReviewOfficial, Reviewer: "Thầy A",
	}, now); err != nil || len(skipped) != 1 {
		t.Fatalf("nhảy cóc phải bị chặn: skipped=%v err=%v", skipped, err)
	}
	// Duyệt mà không ghi người duyệt bị chặn.
	if _, skipped, _ := updateTemplateReviews(reviewUpdateReq{
		ID: id, Status: ReviewApproved,
	}, now); len(skipped) != 1 {
		t.Fatalf("duyệt thiếu người duyệt phải bị chặn: %v", skipped)
	}
	// Duyệt đúng quy trình + ghi chú dị bản.
	updated, skipped, err := updateTemplateReviews(reviewUpdateReq{
		ID: id, Status: ReviewApproved, Reviewer: "Thầy A",
		VariantNote: "Dị bản: câu nguyện đọc theo bản chùa X",
	}, now)
	if err != nil || len(updated) != 1 || len(skipped) != 0 {
		t.Fatalf("duyệt mẫu thất bại: %v %v %v", updated, skipped, err)
	}
	if updated[0].ReviewedAt != "2026-12-26" || updated[0].Reviewer != "Thầy A" {
		t.Fatalf("người/ngày duyệt sai: %+v", updated[0])
	}
	if !templateReviewLocked(id) {
		t.Fatal("mẫu đã duyệt phải khóa sửa")
	}
	// Lên chính thức (giữ người duyệt cũ), vẫn khóa.
	if _, _, err := updateTemplateReviews(reviewUpdateReq{ID: id, Status: ReviewOfficial}, now); err != nil {
		t.Fatal(err)
	}
	if templateReviewStatus(id) != ReviewOfficial || !templateReviewLocked(id) {
		t.Fatal("mẫu chính thức phải khóa sửa")
	}
	// Hạ từng bước về nháp thì mở khóa, lịch sử giữ đủ.
	if _, _, err := updateTemplateReviews(reviewUpdateReq{ID: id, Status: ReviewApproved}, now); err != nil {
		t.Fatal(err)
	}
	updated, _, err = updateTemplateReviews(reviewUpdateReq{ID: id, Status: ReviewDraft}, now)
	if err != nil || len(updated) != 1 {
		t.Fatalf("trả về nháp thất bại: %v %v", updated, err)
	}
	if templateReviewLocked(id) {
		t.Fatal("trả về nháp phải mở khóa sửa")
	}
	if updated[0].Reviewer != "" || len(updated[0].History) != 5 {
		t.Fatalf("về nháp phải xóa người duyệt hiện tại nhưng giữ lịch sử: %+v", updated[0])
	}
	if updated[0].VariantNote == "" {
		t.Fatal("ghi chú dị bản phải được giữ khi đổi trạng thái")
	}
	// File riêng tồn tại, templates.json gốc không bị đụng.
	if _, err := os.Stat(filepath.Join(dataDir, "v06-review.json")); err != nil {
		t.Fatalf("thiếu file v06-review.json: %v", err)
	}
}

func TestV06ReviewBulkAndProgress(t *testing.T) {
	defer v06TestEnv(t)()
	ids := []string{templates[0].ID, templates[1].ID, "mau-khong-ton-tai"}
	if _, _, err := updateTemplateReviews(reviewUpdateReq{
		IDs: ids[:2], Status: ReviewDraft,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	updated, skipped, err := updateTemplateReviews(reviewUpdateReq{
		IDs: ids, Status: ReviewApproved, Reviewer: "Cô B", ReviewedAt: "2026-12-25",
	}, time.Now())
	if err != nil || len(updated) != 2 || len(skipped) != 1 {
		t.Fatalf("duyệt hàng loạt sai: updated=%d skipped=%v err=%v", len(updated), skipped, err)
	}
	reviewMu.Lock()
	pack, _ := loadReviewState()
	reviewMu.Unlock()
	p := computeReviewProgress(pack)
	if p.Approved != 99 || p.Draft != 0 {
		t.Fatalf("tiến độ sau duyệt hàng loạt sai: %+v", p)
	}
	// Ngày duyệt sai định dạng bị chặn ngay.
	if _, _, err := updateTemplateReviews(reviewUpdateReq{
		ID: templates[2].ID, Status: ReviewApproved, Reviewer: "Cô B", ReviewedAt: "25/12/2026",
	}, time.Now()); err == nil {
		t.Fatal("ngày duyệt sai định dạng vẫn được nhận")
	}
}

func TestV06ReviewExportImportMerge(t *testing.T) {
	defer v06TestEnv(t)()
	id := templates[0].ID
	now := time.Date(2026, 12, 26, 21, 0, 0, 0, time.Local)
	if _, _, err := updateTemplateReviews(reviewUpdateReq{
		ID: id, Status: ReviewOfficial, Reviewer: "Thầy A", VariantNote: "dị bản 1",
	}, now); err != nil {
		t.Fatal(err)
	}
	b, err := exportReviewStateJSONFor([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	var pack ReviewStatePack
	if err := json.Unmarshal(b, &pack); err != nil || pack.Reviews[id].Status != ReviewOfficial {
		t.Fatalf("xuất trạng thái duyệt sai: %v %+v", err, pack)
	}

	// Máy khác (thư mục dữ liệu mới): nhập vào thì mẫu thành đã duyệt + khóa.
	dataDir = t.TempDir()
	added, updated, skipped, err := importReviewStateJSON(b)
	if err != nil || added != 1 || updated != 0 || skipped != 0 {
		t.Fatalf("nhập trạng thái duyệt sai: +%d ~%d -%d %v", added, updated, skipped, err)
	}
	if !templateReviewLocked(id) {
		t.Fatal("sau khi nhập, mẫu đã duyệt phải khóa sửa")
	}
	// Nhập lại bản cũ hơn (nháp, cap_nhat_luc nhỏ) không làm tụt trạng thái.
	old := ReviewStatePack{Loai: reviewPackLoai, PhienBan: 1, Reviews: map[string]TemplateReview{
		id: {TemplateID: id, Status: ReviewDraft, UpdatedAt: 1},
	}}
	added, updated, skipped, err = importReviewState(old)
	if err != nil || added != 0 || updated != 0 || skipped != 1 {
		t.Fatalf("bản cũ không được ghi đè: +%d ~%d -%d %v", added, updated, skipped, err)
	}
	if templateReviewStatus(id) != ReviewOfficial {
		t.Fatal("trạng thái bị tụt khi nhập gói cũ")
	}
	// Gói cũ không mang trạng thái duyệt (JSON trống) bỏ qua êm.
	if _, _, _, err := importReviewStateJSON(nil); err != nil {
		t.Fatalf("JSON trống phải bỏ qua êm: %v", err)
	}
	// Đã duyệt mà thiếu người duyệt thì không nhận.
	bad := ReviewStatePack{Loai: reviewPackLoai, Reviews: map[string]TemplateReview{
		templates[1].ID: {Status: ReviewOfficial, UpdatedAt: now.Unix() + 100},
	}}
	if _, _, skipped, _ := importReviewState(bad); skipped != 1 {
		t.Fatal("bản ghi chính thức thiếu người duyệt vẫn được nhận")
	}
}

func TestV06ReviewHTTPAdminOnlyAndFilter(t *testing.T) {
	defer v06TestEnv(t)()
	mux := http.NewServeMux()
	registerV06Review(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// GET danh sách + lọc đã duyệt: đủ 99.
	resp, err := http.Get(srv.URL + "/api/v06/review?trang_thai=da-duyet")
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Progress ReviewProgress   `json:"progress"`
		Total    int              `json:"tong_hien_thi"`
		Items    []reviewListItem `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if out.Progress.Total != 99 || out.Total != 99 || len(out.Items) != 99 {
		t.Fatalf("danh sách duyệt sai: %+v tong=%d", out.Progress, out.Total)
	}
	// Lọc tầng 3: 18 mẫu.
	resp, _ = http.Get(srv.URL + "/api/v06/review?tang=3")
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out.Total != 18 {
		t.Fatalf("lọc tầng 3 phải ra 18 mẫu, ra %d", out.Total)
	}

	id := templates[0].ID
	body := `{"id":"` + id + `","trang_thai":"chinh-thuc","nguoi_duyet":"Thầy A"}`
	// POST không đăng nhập quản trị -> 401.
	resp, _ = http.Post(srv.URL+"/api/v06/review/update", "application/json", strings.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("POST duyệt không admin phải 401, nhận %d", resp.StatusCode)
	}
	// Có phiên quản trị -> duyệt được.
	adminMu.Lock()
	adminSessions["v06-test-token"] = &adminSession{label: "test", expires: time.Now().Add(time.Hour)}
	adminMu.Unlock()
	defer func() {
		adminMu.Lock()
		delete(adminSessions, "v06-test-token")
		adminMu.Unlock()
	}()
	req, _ := http.NewRequest("POST", srv.URL+"/api/v06/review/update", strings.NewReader(body))
	req.Header.Set("X-Admin-Token", "v06-test-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || !templateReviewLocked(id) {
		t.Fatalf("POST duyệt có admin phải 200 + khóa mẫu, nhận %d", resp.StatusCode)
	}
	// Lọc chính thức ra đúng 1 mẫu.
	resp, _ = http.Get(srv.URL + "/api/v06/review?trang_thai=chinh-thuc")
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out.Total != 1 || out.Items[0].ID != id || !out.Items[0].KhoaSua {
		t.Fatalf("lọc chính thức sai: %+v", out.Items)
	}
}
