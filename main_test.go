package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertNamesAndPlaces(t *testing.T) {
	h, unk := convert("Nguyễn Văn An")
	if h != "阮文安" || len(unk) != 0 {
		t.Fatalf("got %q unk %v", h, unk)
	}
	h, unk = convert("Phùng Quang Hoa")
	if h != "馮光華" || len(unk) != 0 {
		t.Fatalf("got %q unk %v", h, unk)
	}
	h, _ = convert("Hà Nội")
	if h != "河內" {
		t.Fatalf("place got %q", h)
	}
	h, _ = convertCtx("Số 12, phường Bến Nghé, Quận 1", true)
	if !strings.Contains(h, "號") || !strings.Contains(h, "坊") || !strings.Contains(h, "郡") {
		t.Fatalf("address got %q", h)
	}
}

func TestConvertUnknownFlaggedNotGuessed(t *testing.T) {
	h, unk := convert("Nguyễn Zzzqq")
	if len(unk) != 1 || unk[0] != "Zzzqq" || !strings.Contains(h, "⟦Zzzqq⟧") {
		t.Fatalf("got %q unk %v", h, unk)
	}
}

func TestHanNumbers(t *testing.T) {
	cases := map[int]string{0: "零", 5: "五", 10: "十", 15: "十五", 21: "二十一", 100: "一百", 105: "一百零五", 2026: "二千零二十六"}
	for n, want := range cases {
		if got := hanNumber(n); got != want {
			t.Errorf("hanNumber(%d)=%q want %q", n, got, want)
		}
	}
	if hanYear(1990) != "一九九零" {
		t.Fatalf("hanYear wrong: %q", hanYear(1990))
	}
}

func TestLunarKnownDates(t *testing.T) {
	// Tet 2024: 10/2/2024 = 1/1 Giap Thin; Tet 2025: 29/1/2025 = 1/1 At Ty
	if l := solarToLunar(10, 2, 2024); l.Day != 1 || l.Month != 1 || l.Year != 2024 || l.Leap {
		t.Fatalf("tet2024 %+v", l)
	}
	if l := solarToLunar(29, 1, 2025); l.Day != 1 || l.Month != 1 || l.Year != 2025 {
		t.Fatalf("tet2025 %+v", l)
	}
	// 2025 leap 6th month starts 25/7/2025
	if l := solarToLunar(25, 7, 2025); l.Day != 1 || l.Month != 6 || !l.Leap {
		t.Fatalf("leap2025 %+v", l)
	}
	// Mid-autumn 2025: 6/10/2025 = 15/8
	if l := solarToLunar(6, 10, 2025); l.Day != 15 || l.Month != 8 {
		t.Fatalf("midautumn %+v", l)
	}
}

func TestCanChi(t *testing.T) {
	if cc, _ := canChiYear(2024); cc != "Giáp Thìn" {
		t.Fatalf("year %q", cc)
	}
	if cc, _ := canChiYear(2026); cc != "Bính Ngọ" {
		t.Fatalf("year2026 %q", cc)
	}
	if cc, _ := canChiDay(1, 1, 2000); cc != "Mậu Ngọ" {
		t.Fatalf("day %q", cc)
	}
	c := compute(map[string]string{"ngay_cung": "2025-01-29", "nam_sinh": "1990"})
	if c.CanChiNam != "Ất Tỵ" || c.Tuoi != 36 || c.CanChiNamSinh != "Canh Ngọ" {
		t.Fatalf("compute %+v", c)
	}
}

func TestRenderBilingualAndModesData(t *testing.T) {
	resp := render(RenderReq{
		TemplateID: "so-cau-an",
		Values: map[string]string{"ho_ten": "Nguyễn Văn An", "nam_sinh": "1990",
			"dia_chi": "Hà Nội", "ngay_cung": "2026-12-26", "noi_cung": "tại gia"},
		WishIDs: []string{"binh-an"}, WishFree: "Cầu cho con thi đỗ",
	})
	if len(resp.Missing) != 0 {
		t.Fatalf("missing %v", resp.Missing)
	}
	joinedHan, joinedVI := "", ""
	for _, s := range resp.Segments {
		joinedHan += s.Han
		joinedVI += s.DichNghia
		if s.Han == "" || s.DichNghia == "" {
			t.Fatalf("segment missing layer %+v", s)
		}
	}
	if !strings.Contains(joinedHan, "阮文安") || !strings.Contains(joinedHan, "願家庭平安健康") {
		t.Fatalf("han layer: %q", joinedHan)
	}
	if !strings.Contains(joinedVI, "Nguyễn Văn An") || !strings.Contains(joinedVI, "Cầu cho con thi đỗ") {
		t.Fatalf("vi layer: %q", joinedVI)
	}
	// free wish must be marked in Han layer, not machine-translated
	if !strings.Contains(joinedHan, "chờ bổ sung bản Hán") {
		t.Fatalf("free wish not marked: %q", joinedHan)
	}
}

func TestRenderMissingAndWaitingTemplate(t *testing.T) {
	resp := render(RenderReq{TemplateID: "so-cau-an", Values: map[string]string{}})
	if len(resp.Missing) == 0 {
		t.Fatal("expected missing required fields")
	}
	if len(templates) != 20 {
		t.Fatalf("expected 20 tier-1 templates, got %d", len(templates))
	}
	usable, waiting := 0, 0
	for _, tpl := range templates {
		if len(tpl.Doan) > 0 {
			usable++
		} else if tpl.TrangThai == "cho-noi-dung-chuan" {
			waiting++
		}
		if tpl.Nguon == "" {
			t.Fatalf("template %s missing source", tpl.ID)
		}
	}
	if usable != 20 || waiting != 0 {
		t.Fatalf("usable=%d waiting=%d, muốn cả 20 mẫu dùng được", usable, waiting)
	}
}

func TestStoreSaveLoad(t *testing.T) {
	dataDir = t.TempDir()
	s := Store{Profiles: []map[string]any{{"ho_ten": "Nguyễn Văn An"}}, History: []map[string]any{{"ten": "Sớ cầu an"}}}
	if err := saveStore(s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "quangdev-so-data.json")); err != nil {
		t.Fatal(err)
	}
	got := loadStore()
	if len(got.Profiles) != 1 || got.Profiles[0]["ho_ten"] != "Nguyễn Văn An" || len(got.History) != 1 {
		t.Fatalf("store %+v", got)
	}
}
