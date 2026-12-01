package report

import (
	"testing"
	"time"

	"bdscdailyreport/internal/window"
)

// The report run on the 1st (= báo cáo of the previous month's last day)
// must count Lũy kế tháng from the previous month, not reset to 0.
func TestKPIMonthStartFollowsWindowStart(t *testing.T) {
	loc := time.Local
	for _, tc := range []struct {
		runAt time.Time
		want  time.Time
	}{
		{time.Date(2026, 12, 1, 9, 0, 0, 0, loc), time.Date(2026, 11, 1, 9, 1, 0, 0, loc)},  // báo cáo 30/11
		{time.Date(2026, 12, 2, 9, 0, 0, 0, loc), time.Date(2026, 12, 1, 9, 1, 0, 0, loc)},  // báo cáo 01/12: new month
		{time.Date(2026, 11, 15, 9, 0, 0, 0, loc), time.Date(2026, 11, 1, 9, 1, 0, 0, loc)}, // mid-month
	} {
		start, _ := window.ReportWindow(tc.runAt, 9, 0)
		if got := KPIMonthStart(start); !got.Equal(tc.want) {
			t.Errorf("run %v: window start %v -> month start %v, want %v", tc.runAt, start, got, tc.want)
		}
	}
}
