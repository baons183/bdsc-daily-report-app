package handlers

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"bdscdailyreport/internal/db"
	"bdscdailyreport/internal/models"
	"bdscdailyreport/internal/report"
	"bdscdailyreport/internal/window"
)

type weeklyReportResp struct {
	KPI         []models.KPIEntry    `json:"kpi"`
	SuCo        []models.SuCo        `json:"suco"`
	SuCoSummary map[string]int       `json:"sucoSummary"`
	GiamSat     []models.GiamSat     `json:"giamsat"`
	CBM         []models.CBMRow      `json:"cbm"`
	Reliability []models.Reliability `json:"reliability"`
	CongViec    []models.CongViec    `json:"congviec"`
	// ResourceTotal: Nguồn lực của mọi Công việc trong khoảng ngày, "" nếu
	// không dòng nào có.
	ResourceTotal string            `json:"resourceTotal"`
	Images        []reportImage     `json:"images"`
	DeXuat        []report.NoteItem `json:"deXuat"`
	LuuY          []report.NoteItem `json:"luuY"`
}

// GetWeeklyReport powers the "Báo cáo tuần" tab: the same sections as the
// daily report (KPI, Sự cố, cả 2 phần Giám sát, Công việc, Đề xuất, Lưu ý,
// Hình ảnh), aggregated over an arbitrary user-chosen date range instead of
// the daily 08:01-cutoff window the automated PDF uses — just a plain
// calendar range picked via "?start=&end=YYYY-MM-DD", inclusive of both
// endpoints (00:00:00 through 23:59:59).
func (e *Env) GetWeeklyReport(w http.ResponseWriter, r *http.Request) {
	startStr := r.URL.Query().Get("start")
	endStr := r.URL.Query().Get("end")
	if startStr == "" || endStr == "" {
		writeErr(w, 400, "thieu tham so start/end (YYYY-MM-DD)")
		return
	}
	startD, err := time.ParseInLocation("2006-01-02", startStr, time.Local)
	if err != nil {
		writeErr(w, 400, "start khong hop le, can dang YYYY-MM-DD")
		return
	}
	endD, err := time.ParseInLocation("2006-01-02", endStr, time.Local)
	if err != nil {
		writeErr(w, 400, "end khong hop le, can dang YYYY-MM-DD")
		return
	}
	start := time.Date(startD.Year(), startD.Month(), startD.Day(), 0, 0, 0, 0, time.Local)
	end := time.Date(endD.Year(), endD.Month(), endD.Day(), 23, 59, 59, 0, time.Local)
	if end.Before(start) {
		writeErr(w, 400, "ngay ket thuc phai sau ngay bat dau")
		return
	}

	ctx := r.Context()

	// Sync mỗi ngày trong khoảng đã chọn với file RSM PDF của ngày đó (nếu
	// có) trước khi đọc, để Báo cáo tuần không bị thiếu dữ liệu của những
	// ngày chưa ai mở tab Reliability hoặc sinh báo cáo ngày (chỉ Reliability
	// lấy từ RSM — Sự cố chỉ nhập tay).
	rh, rm := db.ReportTime(e.DB, 8, 0)
	folder := e.effectiveRSMPdfFolder()
	for d := startD; !d.After(endD); d = d.AddDate(0, 0, 1) {
		runAt := time.Date(d.Year(), d.Month(), d.Day(), rh, rm, 0, 0, time.Local).AddDate(0, 0, 1)
		dayStart, dayEnd := window.ReportWindow(runAt, rh, rm)
		yStart, yEnd := window.ReportWindow(d, rh, rm)
		report.CarryForwardReliability(e.DB, yStart, yEnd, dayStart, dayEnd)
		report.SyncReliabilityFromRSM(e.DB, folder, d, dayStart, dayEnd)
	}

	kpi, err := report.FetchWeeklyKPI(ctx, e.DB, start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	suco, err := report.FetchSuCo(ctx, e.DB, start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	giamsat, err := report.FetchGiamSat(ctx, e.DB, start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	cbm := report.ReadCBMExcel(e.effectiveCBMExcelPath(), start, end)
	if included, err := db.GetCBMInclusionSet(e.DB); err == nil {
		cbm = report.FilterCBMIncluded(cbm, included)
	} else {
		cbm = nil
	}
	if cbm == nil {
		cbm = []models.CBMRow{}
	}
	reliability, err := report.FetchReliability(ctx, e.DB, start, end)
	if err != nil {
		reliability = []models.Reliability{}
	} else {
		reliability = report.FilterReliabilityIncluded(reliability)
	}

	reliability = dedupeWeeklyReliability(reliability)
	congviecAll, err := report.FetchCongViec(ctx, e.DB, start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}

	// Cùng 1 thiết bị + chuyên ngành (ThietBi+DM) có thể được cập nhật
	// nhiều ngày trong tuần — bảng Công việc chỉ giữ lại đúng bản ghi của
	// ngày MỚI NHẤT cho mỗi cặp đó, phản ánh đúng tình trạng hiện tại thay
	// vì lặp lại từng ngày. Hình ảnh thì vẫn giữ đầy đủ mọi ngày (tư liệu
	// hiện trường, không phải "trạng thái" nên không gộp).
	// Sắp xếp theo ngày tăng dần để gộp "Hôm nay" đúng thứ tự thời gian.
	sorted := make([]models.CongViec, len(congviecAll))
	copy(sorted, congviecAll)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].NgayBaoCao.Before(sorted[j].NgayBaoCao)
	})

	latestByKey := map[string]models.CongViec{}
	rowsByKey := map[string][]models.CongViec{}
	homNayParts := map[string][]string{}
	order := []string{}
	for _, c := range sorted {
		key := c.ThietBi + "|" + c.DM
		if _, ok := latestByKey[key]; !ok {
			order = append(order, key)
		}
		// Đã sort tăng dần nên bản ghi sau luôn mới hơn hoặc bằng bản trước.
		latestByKey[key] = c
		rowsByKey[key] = append(rowsByKey[key], c)
		if txt := strings.TrimSpace(c.DoneText); txt != "" {
			homNayParts[key] = append(homNayParts[key], "**"+c.NgayBaoCao.Format("02/01")+"**: "+txt)
		}
	}
	congviecLatest := make([]models.CongViec, 0, len(order))
	for i, key := range order {
		c := latestByKey[key]
		// Chỉ có 1 ngày thì giữ nguyên nội dung gốc, không thêm tiền tố ngày. Sửa lại luôn thêm ngày
		if parts := homNayParts[key]; len(parts) > 0 {
			c.DoneText = strings.Join(parts, "\n\n")
		}
		// Nguồn lực: tổng giờ công / giờ máy của thiết bị này cả khoảng
		// ngày đã chọn, không phải chỉ của ngày mới nhất.
		c.ResourceSummary = report.WeeklyResourceSummary(rowsByKey[key])
		c.TT = i + 1
		congviecLatest = append(congviecLatest, c)
	}

	summary := map[string]int{"Accident": 0, "Near Miss": 0, "Technical Event": 0}
	for _, s := range suco {
		if s.LoaiSuCo != "" {
			summary[s.LoaiSuCo]++
		}
	}

	images := []reportImage{}
	for _, c := range congviecAll {
		for _, a := range c.Attachments {
			images = append(images, reportImage{ThietBi: c.ThietBi, FilePath: a.FilePath, MoTa: a.MoTa})
		}
	}

	writeJSON(w, 200, weeklyReportResp{
		KPI:           kpi,
		SuCo:          suco,
		SuCoSummary:   summary,
		GiamSat:       giamsat,
		CBM:           cbm,
		Reliability:   reliability,
		CongViec:      congviecLatest,
		ResourceTotal: report.WeeklyResourceTotalText(congviecAll),
		Images:        images,
		DeXuat:        report.CombineDeXuat(suco, giamsat, congviecLatest),
		LuuY:          report.CombineLuuY(suco, giamsat, congviecLatest),
	})
}

// Keep one latest row per tag (report.TagKey — the same rule the
// Reliability tab's own RSM sync/carry-forward dedupes by), displaying the
// shortest spelling of that tag seen across the range.
func dedupeWeeklyReliability(rows []models.Reliability) []models.Reliability {
	type groupedRow struct {
		row models.Reliability
		tag string
	}

	groups := make([]groupedRow, 0, len(rows))
	index := map[string]int{}
	for _, row := range rows {
		key := report.TagKey(row.ThietBi)
		i, ok := index[key]
		if !ok {
			index[key] = len(groups)
			groups = append(groups, groupedRow{row: row, tag: strings.TrimSpace(row.ThietBi)})
			continue
		}

		group := &groups[i]
		group.tag = report.ShorterTag(group.tag, row.ThietBi)
		if row.NgayBaoCao.After(group.row.NgayBaoCao) {
			group.row = row
		}
	}

	out := make([]models.Reliability, len(groups))
	for i := range groups {
		out[i] = groups[i].row
		out[i].ThietBi = groups[i].tag
		out[i].TT = i + 1
	}
	return out
}
