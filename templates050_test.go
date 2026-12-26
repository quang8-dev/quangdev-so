package main

import "testing"

// v0.5.0: thư viện 99 mẫu = 20 tầng 1 + 61 tầng 2 + 18 tầng 3,
// đủ 10 nhóm sự kiện, không mẫu nào chờ nội dung.
func TestLibrary99TemplatesTiersAndGroups(t *testing.T) {
	tiers := map[int]int{}
	groups := map[string]int{}
	ids := map[string]bool{}
	for _, tpl := range templates {
		tiers[tpl.Tang]++
		groups[tpl.Nhom]++
		if ids[tpl.ID] {
			t.Errorf("trùng id mẫu %s", tpl.ID)
		}
		ids[tpl.ID] = true
		if tpl.TrangThai == "cho-noi-dung-chuan" || len(tpl.Doan) < 7 {
			t.Errorf("%s: chưa có nội dung dùng được", tpl.ID)
		}
	}
	if len(templates) != 99 || tiers[1] != 20 || tiers[2] != 61 || tiers[3] != 18 {
		t.Fatalf("tổng %d, theo tầng %v, muốn 99 = 20+61+18", len(templates), tiers)
	}
	if len(groups) != 10 {
		t.Fatalf("có %d nhóm sự kiện %v, muốn 10", len(groups), groups)
	}
}
