package main

import (
	"strings"
	"testing"
)

// v0.6.4: thư viện câu nguyện mở rộng 134 câu / 16 nhóm.
func TestWishLibraryExpanded(t *testing.T) {
	if len(wishes) < 120 {
		t.Fatalf("chỉ có %d câu nguyện, muốn ít nhất 120", len(wishes))
	}
	seen := map[string]bool{}
	groups := map[string]int{}
	for _, w := range wishes {
		if seen[w.ID] {
			t.Errorf("trùng id câu nguyện %s", w.ID)
		}
		seen[w.ID] = true
		if w.Nhom == "" || w.VI == "" || w.Han == "" || w.PhienAm == "" {
			t.Errorf("%s: thiếu nhóm/lớp: %+v", w.ID, w)
		}
		groups[w.Nhom]++
		hanChars := 0
		for _, r := range w.Han {
			if r >= '一' && r <= '鿿' {
				hanChars++
			}
		}
		phien := strings.Fields(strings.NewReplacer(",", "", ".", "").Replace(w.PhienAm))
		if hanChars != len(phien) {
			t.Errorf("%s: %d chữ Hán nhưng %d âm phiên âm (%q / %q)", w.ID, hanChars, len(phien), w.Han, w.PhienAm)
		}
	}
	if len(groups) != 16 {
		t.Errorf("có %d nhóm câu nguyện, muốn 16: %v", len(groups), groups)
	}
	for g, n := range groups {
		if n < 8 {
			t.Errorf("nhóm %q chỉ có %d câu", g, n)
		}
	}
	for _, id := range []string{"binh-an", "tai-loc", "hoc-hanh", "truong-tho", "tieu-tai", "con-cai"} {
		if !seen[id] {
			t.Errorf("mất câu nguyện cũ %s (lịch sử cũ sẽ không mở lại đúng)", id)
		}
	}
}

// Chọn nhiều câu nguyện: ghép đúng thứ tự chọn ở cả 3 lớp.
func TestWishMultiSelectOrder(t *testing.T) {
	ids := []string{"tai-loc", "binh-an", "hoc-hanh"}
	resp := render(RenderReq{TemplateID: "so-cau-an",
		Values:  map[string]string{"ho_ten": "Nguyễn Văn Thanh", "nam_sinh": "1990", "dia_chi": "Hà Nội", "ngay_cung": "2026-12-26"},
		WishIDs: ids})
	var han, phien, vi string
	for _, s := range resp.Segments {
		han += s.Han
		phien += s.PhienAm
		vi += s.DichNghia
	}
	byID := map[string]Wish{}
	for _, w := range wishes {
		byID[w.ID] = w
	}
	for _, layer := range []struct {
		name string
		text string
		get  func(Wish) string
	}{
		{"han", han, func(w Wish) string { return w.Han }},
		{"phien", phien, func(w Wish) string { return w.PhienAm }},
		{"vi", vi, func(w Wish) string { return w.VI }},
	} {
		pos := -1
		for _, id := range ids {
			i := strings.Index(layer.text, layer.get(byID[id]))
			if i < 0 {
				t.Errorf("lớp %s thiếu câu %s", layer.name, id)
			} else if i < pos {
				t.Errorf("lớp %s sai thứ tự chọn tại câu %s", layer.name, id)
			}
			pos = i
		}
	}
}
