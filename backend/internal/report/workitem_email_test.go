package report

import (
	"strings"
	"testing"
	"time"

	"bdscdailyreport/internal/models"
)

func TestWorkItemEmail(t *testing.T) {
	d := time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local)
	if got := WorkItemEmailSubject(" P-1519B ", d); got != "Báo cáo ngày P-1519B - 30/11/2026" {
		t.Errorf("subject: %q", got)
	}
	c := models.CongViec{ThietBi: "P-1519B"}
	body := RenderWorkItemEmailHTML(c, d, "", WorkItemEmailOptions{Title: "Đại tu P-1519B", Department: "GCCK", Signer: "Bùi Ngọc Thuyên"})
	for _, want := range []string{"Phòng GCCK xin gửi báo cáo ngày 30/11/2026", "<b>Đại tu P-1519B</b>", "Trân trọng,<br>Bùi Ngọc Thuyên"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	body = RenderWorkItemEmailHTML(c, d, "", WorkItemEmailOptions{})
	if !strings.Contains(body, "Ban BDSC xin gửi") || strings.Contains(body, "Trân trọng") {
		t.Errorf("no department -> 'Ban BDSC', no signer -> no signature line")
	}
}
