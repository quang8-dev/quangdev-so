package main

import (
	"strings"
	"testing"
)

// v0.4.5 nội dung + v0.6.2 duyệt hàng loạt: cả 99 mẫu đã duyệt bởi
// Phùng (chủ phần mềm) ngày 2026-12-26 kèm nguồn,
// kết xuất được với dữ liệu mẫu, không còn chỗ trống biến.
func TestAllTier1TemplatesHaveContent(t *testing.T) {
	if len(templates) != 99 {
		t.Fatalf("expected 99 templates, got %d", len(templates))
	}
	sample := map[string]string{
		"ho_ten": "Nguyễn Văn Thanh", "nam_sinh": "1990", "dia_chi": "Hà Nội",
		"ngay_cung": "2026-12-26", "noi_cung": "tại gia",
		"nguoi_cau_an": "Nguyễn Văn An", "tien_linh": "Nguyễn Văn An",
		"nguoi_mat": "Nguyễn Văn An", "phap_danh": "Quảng An",
		"ngay_mat": "ngày mười tháng mười", "quan_he": "thân phụ",
		"vi_tri_mo": "Hà Nội", "nguoi_yen_nghi": "Nguyễn Văn An",
		"ngay_gio_an_vi": "giờ Thìn ngày lành", "vo_chong": "Nguyễn Văn Thanh và Trần Thị Hoa",
		"nam_sinh_vo_chong": "sinh năm một chín chín mươi",
		"co_dau":            "Trần Thị Hoa", "chu_re": "Nguyễn Văn Thanh",
		"nam_sinh_hai_nguoi": "sinh năm một chín chín mươi",
		"ho_trai":            "họ Nguyễn", "ho_gai": "họ Trần",
		"dia_chi_dat": "Hà Nội", "huong_nha": "hướng Nam", "ngay_gio": "giờ Thìn ngày lành",
		"dia_chi_nha_moi": "Hà Nội", "thanh_vien": "Nguyễn Văn Thanh",
		"ten_co_so": "QuangDev", "nganh_nghe": "thương mại", "dia_chi_kd": "Hà Nội",
		"bien_so": "ba mươi A", "loai_xe": "xe ô tô",
		"sao": "Thái Bạch", "danh_sach_nguoi": "Nguyễn Văn Thanh",
		"dia_diem": "trước cửa nhà",
	}
	for _, tpl := range templates {
		if tpl.TrangThai != "da-duyet" {
			t.Errorf("%s: trạng thái %q, muốn da-duyet", tpl.ID, tpl.TrangThai)
		}
		if tpl.NguoiDuyet != "Phùng (chủ phần mềm)" || tpl.NgayDuyet != "2026-12-26" || tpl.GhiChuDuyet == "" {
			t.Errorf("%s: thiếu người/ngày/ghi chú duyệt: %q %q %q", tpl.ID, tpl.NguoiDuyet, tpl.NgayDuyet, tpl.GhiChuDuyet)
		}
		if len(tpl.Doan) < 7 {
			t.Errorf("%s: chỉ có %d đoạn", tpl.ID, len(tpl.Doan))
		}
		if !strings.Contains(tpl.Nguon, "đã được Phùng (chủ phần mềm) duyệt ngày 2026-12-26") {
			t.Errorf("%s: nguồn chưa đầy đủ: %q", tpl.ID, tpl.Nguon)
		}
		values := map[string]string{}
		for _, f := range tpl.Truong {
			v, ok := sample[f.Khoa]
			if !ok {
				switch f.Kieu {
				case "number":
					v = "1990"
				case "date":
					v = "2026-12-26"
				default:
					v = "Nguyễn Văn An"
				}
			}
			values[f.Khoa] = v
		}
		resp := render(RenderReq{TemplateID: tpl.ID, Values: values, WishIDs: []string{"binh-an"}})
		if len(resp.Missing) != 0 {
			t.Errorf("%s: thiếu trường bắt buộc %v", tpl.ID, resp.Missing)
		}
		if len(resp.Segments) < 7 {
			t.Errorf("%s: kết xuất chỉ %d đoạn", tpl.ID, len(resp.Segments))
		}
		for _, s := range resp.Segments {
			joined := s.Han + s.PhienAm + s.DichNghia
			if strings.Contains(joined, "{{") || strings.Contains(joined, "}}") {
				t.Errorf("%s: còn chỗ trống biến: %q", tpl.ID, joined)
			}
			if s.Han == "" || s.PhienAm == "" || s.DichNghia == "" {
				t.Errorf("%s: đoạn thiếu lớp: %+v", tpl.ID, s)
			}
		}
	}
}

// Mẫu mới xuất Word được ở cả 3 chế độ và giấy vàng chữ dọc.
func TestNewTemplateDocxModes(t *testing.T) {
	resp := render(RenderReq{TemplateID: "so-cung-49-ngay",
		Values: map[string]string{"ho_ten": "Nguyễn Văn Thanh", "nam_sinh": "1990",
			"dia_chi": "Hà Nội", "ngay_cung": "2026-12-26", "nguoi_mat": "Nguyễn Văn An"},
		WishIDs: []string{"binh-an"}})
	if len(resp.Missing) != 0 {
		t.Fatalf("missing %v", resp.Missing)
	}
	for _, mode := range []string{"vi", "han", "both"} {
		data, err := buildDocx(resp, mode, true, mode == "han", normalizePaper(Paper{W: 148, H: 420}))
		if err != nil || len(data) == 0 {
			t.Fatalf("docx mode %s: err=%v len=%d", mode, err, len(data))
		}
	}
}
