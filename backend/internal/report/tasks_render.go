package report

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"bdscdailyreport/internal/models"
)

// Sub-task tables of a single work item's own report (PDF + email), laid out
// like the shift report template: a bold full-width row per equipment group,
// then numbered sub-tasks with hours (and % complete for work already done),
// followed by the free note ("Công việc chung") if any.

func taskHeaders(withPercent bool) ([]string, []float64) {
	if withPercent {
		return []string{"TT", "Công việc", "Thời lượng (giờ)", "% Hoàn thành"}, []float64{12, 118, 30, 30}
	}
	return []string{"TT", "Công việc", "Thời lượng dự kiến (giờ)"}, []float64{12, 138, 40}
}

func taskCells(n int, it models.TaskItem, withPercent bool) []string {
	hours := ""
	if it.SoGio != nil {
		hours = FmtNum(*it.SoGio)
	}
	cells := []string{strconv.Itoa(n), it.NoiDung, hours}
	if withPercent {
		pct := ""
		if it.PhanTram != nil {
			pct = FmtNum(*it.PhanTram) + "%"
		}
		cells = append(cells, pct)
	}
	return cells
}

// pdfTaskSection draws the sub-task table (if any) and the note (if any),
// or emptyMsg when there is neither.
func (b *builder) pdfTaskSection(groups []models.TaskGroup, note string, withPercent bool, emptyMsg string) {
	hasNote := strings.TrimSpace(note) != ""
	if !HasTasks(groups) {
		b.textBox(note, emptyMsg)
		return
	}
	pdf := b.pdf
	headers, widths := taskHeaders(withPercent)
	const lineH = 4.2
	drawHeader := func() {
		pdf.SetFont("Times", "B", 9)
		pdf.SetFillColor(224, 224, 224)
		for i, h := range headers {
			pdf.CellFormat(widths[i], 7, h, "1", 0, "C", true, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Times", "", 9)
	}
	if pdf.GetY()+20 > pageBottom {
		pdf.AddPage()
	}
	drawHeader()
	for _, g := range groups {
		if len(g.Items) == 0 {
			continue
		}
		if name := strings.TrimSpace(g.Nhom); name != "" {
			if pdf.GetY()+7+8 > pageBottom { // keep the group row with its first task
				pdf.AddPage()
				drawHeader()
			}
			pdf.SetFont("Times", "B", 9.5)
			pdf.SetFillColor(242, 242, 242)
			pdf.CellFormat(usableWidth, 6.5, " "+name, "1", 1, "L", true, 0, "")
			pdf.SetFont("Times", "", 9)
		}
		for i, it := range g.Items {
			cells := taskCells(i+1, it, withPercent)
			lines := make([][]string, len(cells))
			maxLines := 1
			for ci, cell := range cells {
				lines[ci] = wrapText(pdf, cell, widths[ci]-2-2*pdf.GetCellMargin())
				if len(lines[ci]) > maxLines {
					maxLines = len(lines[ci])
				}
			}
			rowH := float64(maxLines)*lineH + 1.5
			if pdf.GetY()+rowH > pageBottom {
				pdf.AddPage()
				drawHeader()
			}
			x, y := pdf.GetX(), pdf.GetY()
			for ci := range cells {
				align := "C"
				if ci == 1 {
					align = "L"
				}
				pdf.Rect(x, y, widths[ci], rowH, "D")
				pdf.SetXY(x+1, y+0.75)
				pdf.MultiCell(widths[ci]-2, lineH, strings.Join(lines[ci], "\n"), "", align, false)
				x += widths[ci]
			}
			pdf.SetXY(marginLeft, y+rowH)
		}
	}
	pdf.Ln(2)
	if hasNote {
		b.textBox("Công việc chung: "+strings.TrimSpace(note), "")
	}
}

// emailTaskSection is the same layout as pdfTaskSection, in Outlook-safe
// HTML.
func emailTaskSection(b *strings.Builder, groups []models.TaskGroup, note string, withPercent bool, emptyMsg string) {
	note = strings.TrimSpace(note)
	if !HasTasks(groups) {
		b.WriteString(emailTableStart())
		if note == "" {
			fmt.Fprintf(b, `<tr><td style="font-style:italic;color:#555;">%s</td></tr></table>`, html.EscapeString(emptyMsg))
		} else {
			fmt.Fprintf(b, `<tr><td>%s</td></tr></table>`, htmlText(note))
		}
		return
	}
	headers, _ := taskHeaders(withPercent)
	b.WriteString(emailTableStart())
	b.WriteString(`<tr style="background:#e0e0e0;">`)
	for _, h := range headers {
		fmt.Fprintf(b, `<th>%s</th>`, html.EscapeString(h))
	}
	b.WriteString(`</tr>`)
	for _, g := range groups {
		if len(g.Items) == 0 {
			continue
		}
		if name := strings.TrimSpace(g.Nhom); name != "" {
			fmt.Fprintf(b, `<tr><td colspan="%d" style="background:#f2f2f2;font-weight:bold;">%s</td></tr>`, len(headers), html.EscapeString(name))
		}
		for i, it := range g.Items {
			cells := taskCells(i+1, it, withPercent)
			b.WriteString(`<tr>`)
			for ci, cell := range cells {
				style := ` style="text-align:center;width:90px;"`
				if ci == 0 {
					style = ` style="text-align:center;width:40px;"`
				} else if ci == 1 {
					style = ""
				}
				fmt.Fprintf(b, `<td%s>%s</td>`, style, htmlText(cell))
			}
			b.WriteString(`</tr>`)
		}
	}
	if note != "" {
		fmt.Fprintf(b, `<tr><td colspan="%d"><b>Công việc chung:</b> %s</td></tr>`, len(headers), htmlText(note))
	}
	b.WriteString(`</table>`)
}
