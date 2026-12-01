package report

import (
	"os"
	"strings"
	"testing"

	"bdscdailyreport/internal/models"
)

func TestBoldLineRules(t *testing.T) {
	for line, want := range map[string]bool{
		"P-1519C:":                  true,
		"  PT-1519C:  ":             true,
		"1. Mở: tháo pump casing:":  false, // numbered sub-task
		"1. Lắp giàn giáo (6h)":     false,
		"Công việc chung":           false,
		"":                          false,
	} {
		if got := IsTaskGroupLine(line); got != want {
			t.Errorf("IsTaskGroupLine(%q) = %v", line, got)
		}
	}
	if n := resourceBoldWords("Boom truck ×1: 2 giờ máy"); n != 3 {
		t.Errorf("resourceBoldWords = %d, want 3", n)
	}
	if n := resourceBoldWords("không có hai chấm"); n != 0 {
		t.Errorf("resourceBoldWords no colon = %d", n)
	}
	got := htmlTaskCell("P-1519C:\n1. Lắp <giàn>")
	if got != "<b>P-1519C:</b><br>1. Lắp &lt;giàn&gt;" {
		t.Errorf("htmlTaskCell = %q", got)
	}
	if got := htmlResourceCell("BSR: 5 người – 60 giờ công"); got != "<b>BSR:</b> 5 người – 60 giờ công" {
		t.Errorf("htmlResourceCell = %q", got)
	}
}

// A bold prefix that wraps keeps bolding the right words on the next line.
func TestWrapStyledCarriesBoldWords(t *testing.T) {
	b := newBuilder()
	b.pdf.AddPage()
	b.pdf.SetFont("Times", "", 9)
	lines := wrapStyled(b.pdf, "Xe cẩu bánh lốp loại lớn ×1: 2 giờ máy", 18, resourceBoldWords, 9)
	bold := 0
	for _, l := range lines {
		if l.boldWords == -1 {
			t.Fatalf("unexpected whole-bold line %+v", l)
		}
		bold += l.boldWords
	}
	if bold != 7 { // "Xe cẩu bánh lốp loại lớn ×1:"
		t.Errorf("bold words over wrapped lines = %d, want 7 (%+v)", bold, lines)
	}
}

// BDSC_PREVIEW_PDF=<path> writes a sample Công việc table to look at.
func TestPreviewCongViecTable(t *testing.T) {
	out := os.Getenv("BDSC_PREVIEW_PDF")
	if out == "" {
		t.Skip("set BDSC_PREVIEW_PDF to write a preview")
	}
	done := "P-1519C:\n1. Lắp giàn giáo (6h, 100%)\n2. Khóa spring support và nâng đường ống (2h, 100%)\nPT-1519C:\n1. Kiểm tra tình trạng trip valve (6h, 100%)\nVệ sinh khu vực làm việc"
	next := "P-1519C:\n1. Làm sạch đế bơm và chuẩn bị bề mặt lắp ghép (12h)\nPT-1519C:\n1. Lắp lại throttle valve (4h)"
	rows := []models.CongViec{{TT: 1, ThietBi: "P-1519C", DM: "ROT", NoiDung: "Bảo dưỡng đại tu bơm P-1519C", KeHoach: "30.Nov - 04.Dec", DoneText: done, NextText: next,
		Manpower:  []models.ManpowerItem{{DonVi: "BSR", SoNguoi: 5, SoGio: 12}, {DonVi: "PTSC", SoNguoi: 3, SoGio: 12}},
		Equipment: []models.EquipmentItem{{TenThietBi: "Boom truck", SoLuong: 1, SoGio: 2}, {TenThietBi: "Xe cẩu bánh lốp loại lớn", SoLuong: 1, SoGio: 3}}}}
	b := newBuilder()
	b.pdf.AddPage()
	b.sectionCongViec(rows)
	if err := b.pdf.OutputFileAndClose(out); err != nil {
		t.Fatal(err)
	}
	html := "<html><meta charset=utf-8><body>"
	var sb strings.Builder
	emailCongViecSection(&sb, rows)
	os.WriteFile(out+".html", []byte(html+sb.String()+"</body></html>"), 0o644)
}
