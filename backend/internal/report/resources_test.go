package report

import (
	"strings"
	"testing"

	"bdscdailyreport/internal/models"
)

func TestResourceTextAndTotals(t *testing.T) {
	c := models.CongViec{
		Manpower:  []models.ManpowerItem{{DonVi: "BSR", SoNguoi: 3, SoGio: 6}, {DonVi: "PTSC", SoNguoi: 2, SoGio: 6}},
		Equipment: []models.EquipmentItem{{TenThietBi: "Boom truck", SoLuong: 2, SoGio: 1.5}},
	}
	want := "BSR: 3 người – 18 giờ công\nPTSC: 2 người – 12 giờ công\nBoom truck ×2: 3 giờ máy"
	if got := ResourceText(c); got != want {
		t.Errorf("ResourceText:\n got %q\nwant %q", got, want)
	}
	if got := ResourceTotalsText([]models.CongViec{c, {}}); got != "Tổng nguồn lực: 5 người – 30 giờ công; thiết bị nặng: 3 giờ máy" {
		t.Errorf("ResourceTotalsText: %q", got)
	}
	if got := ResourceTotalsText([]models.CongViec{{}}); got != "" {
		t.Errorf("no resources should give no total line, got %q", got)
	}
}

func TestWeeklyResourceSummary(t *testing.T) {
	rows := []models.CongViec{
		{Manpower: []models.ManpowerItem{{DonVi: "BSR", SoNguoi: 3, SoGio: 8}}, Equipment: []models.EquipmentItem{{TenThietBi: "Mobile crane", SoLuong: 1, SoGio: 4}}},
		{Manpower: []models.ManpowerItem{{DonVi: "bsr", SoNguoi: 2, SoGio: 8}, {DonVi: "PTSC", SoNguoi: 1, SoGio: 4}}, Equipment: []models.EquipmentItem{{TenThietBi: "mobile crane ", SoLuong: 1, SoGio: 2}}},
	}
	got := WeeklyResourceSummary(rows)
	for _, line := range []string{"BSR: 40 giờ công", "PTSC: 4 giờ công", "Mobile crane: 6 giờ máy"} {
		if !strings.Contains(got, line) {
			t.Errorf("summary %q missing %q", got, line)
		}
	}
}

func TestDecodeBadJSON(t *testing.T) {
	if got := DecodeManpower("not json"); got == nil || len(got) != 0 {
		t.Errorf("bad JSON should decode to an empty list, got %#v", got)
	}
	if got := DecodeEquipment(""); got == nil || len(got) != 0 {
		t.Errorf("empty should decode to an empty list, got %#v", got)
	}
}
