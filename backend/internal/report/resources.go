package report

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"bdscdailyreport/internal/models"
)

// Nguồn lực (Manpower + Heavy equipment) of a Công việc row: decoding the
// JSON columns, and the text shown for it in the PDF, email and app views.

// DecodeManpower / DecodeEquipment read dbo.CongViec.ManpowerJson /
// EquipmentJson; NULL, empty or malformed JSON is just "nothing entered".
func DecodeManpower(s string) []models.ManpowerItem {
	out := []models.ManpowerItem{}
	if strings.TrimSpace(s) != "" {
		json.Unmarshal([]byte(s), &out)
	}
	if out == nil {
		out = []models.ManpowerItem{}
	}
	return out
}

func DecodeEquipment(s string) []models.EquipmentItem {
	out := []models.EquipmentItem{}
	if strings.TrimSpace(s) != "" {
		json.Unmarshal([]byte(s), &out)
	}
	if out == nil {
		out = []models.EquipmentItem{}
	}
	return out
}

// FmtNum prints a count/hour value without a pointless ".0" (6 -> "6",
// 1.5 -> "1.5").
func FmtNum(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// ResourceLines is the Nguồn lực cell of one Công việc row, one line per
// đơn vị then per heavy equipment, e.g.
//
//	BSR: 3 người – 18 giờ công
//	Mobile crane ×1: 4 giờ máy
//
// (by design no names — only how many people and how many hours).
func ResourceLines(c models.CongViec) []string {
	var out []string
	for _, m := range c.Manpower {
		out = append(out, fmt.Sprintf("%s: %d người – %s giờ công", m.DonVi, m.SoNguoi, FmtNum(m.GioCong())))
	}
	for _, e := range c.Equipment {
		out = append(out, fmt.Sprintf("%s ×%d: %s giờ máy", e.TenThietBi, e.SoLuong, FmtNum(e.GioMay())))
	}
	return out
}

// ResourceText is ResourceLines joined for a table cell: the weekly
// ResourceSummary when set, else this row's own lines.
func ResourceText(c models.CongViec) string {
	if c.ResourceSummary != "" {
		return c.ResourceSummary
	}
	return strings.Join(ResourceLines(c), "\n")
}

// ResourceTotals sums Nguồn lực over rows — the "Tổng" line under the Công
// việc table. any reports whether any row has Nguồn lực at all (no total
// line is printed otherwise).
func ResourceTotals(rows []models.CongViec) (soNguoi int, gioCong, gioMay float64, any bool) {
	for _, c := range rows {
		for _, m := range c.Manpower {
			soNguoi += m.SoNguoi
			gioCong += m.GioCong()
			any = true
		}
		for _, e := range c.Equipment {
			gioMay += e.GioMay()
			any = true
		}
	}
	return
}

// ResourceTotalsText is the text of that "Tổng" line, "" when no row has
// Nguồn lực.
func ResourceTotalsText(rows []models.CongViec) string {
	n, gc, gm, any := ResourceTotals(rows)
	if !any {
		return ""
	}
	return fmt.Sprintf("Tổng nguồn lực: %d người – %s giờ công; thiết bị nặng: %s giờ máy", n, FmtNum(gc), FmtNum(gm))
}

// WeeklyResourceSummary sums one thiết bị's Nguồn lực over every row of a
// date range (Báo cáo tuần): giờ công per đơn vị and giờ máy per equipment,
// first-seen order, names compared case-insensitively. Số người is not
// summed — adding the same crew up day after day means nothing.
func WeeklyResourceSummary(rows []models.CongViec) string {
	type acc struct {
		name  string
		hours float64
	}
	add := func(list []acc, idx map[string]int, name string, h float64) []acc {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if i, ok := idx[key]; ok {
			list[i].hours += h
			return list
		}
		idx[key] = len(list)
		return append(list, acc{name: name, hours: h})
	}
	var people, machines []acc
	pIdx, mIdx := map[string]int{}, map[string]int{}
	for _, c := range rows {
		for _, m := range c.Manpower {
			people = add(people, pIdx, m.DonVi, m.GioCong())
		}
		for _, e := range c.Equipment {
			machines = add(machines, mIdx, e.TenThietBi, e.GioMay())
		}
	}
	var lines []string
	for _, p := range people {
		lines = append(lines, fmt.Sprintf("%s: %s giờ công", p.name, FmtNum(p.hours)))
	}
	for _, m := range machines {
		lines = append(lines, fmt.Sprintf("%s: %s giờ máy", m.name, FmtNum(m.hours)))
	}
	return strings.Join(lines, "\n")
}

// WeeklyResourceTotalText is the "Tổng" line of Báo cáo tuần: giờ công and
// giờ máy over every row of the range ("" when none has Nguồn lực).
func WeeklyResourceTotalText(rows []models.CongViec) string {
	_, gc, gm, any := ResourceTotals(rows)
	if !any {
		return ""
	}
	return fmt.Sprintf("Tổng nguồn lực: %s giờ công; thiết bị nặng: %s giờ máy", FmtNum(gc), FmtNum(gm))
}
