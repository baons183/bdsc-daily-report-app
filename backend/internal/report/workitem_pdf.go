package report

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bdscdailyreport/internal/models"
)

// PDF of one Công việc's own daily report — same look as the daily report
// PDF (header box, memo box, Times tables, photo table, signature), but only
// that work item's content, in the same 7 sections as its email.

// WorkItemPDFSubdir is the folder under REPORTS_DIR the work-item PDFs go to
// (kept apart from the daily BaoCaoNgayBDSC_*.pdf files).
const WorkItemPDFSubdir = "CongViec"

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// WorkItemPDFName is e.g. "BaoCaoCongViec_2026-11-30_P-1519B_390.pdf" —
// the row Id keeps two rows on the same Thiết bị/day apart; re-sending the
// same row the same day replaces its earlier PDF.
func WorkItemPDFName(c models.CongViec, reportDate time.Time) string {
	tb := strings.Trim(unsafeFileChars.ReplaceAllString(foldVietnamese(c.ThietBi), "_"), "_")
	if r := []rune(tb); len(r) > 60 {
		tb = string(r[:60])
	}
	if tb == "" {
		tb = "CongViec"
	}
	return fmt.Sprintf("BaoCaoCongViec_%s_%s_%d.pdf", reportDate.Format("2006-01-02"), tb, c.Id)
}

// FoldVietnamese is foldVietnamese lower-cased, for accent-insensitive
// sorting/searching of names.
func FoldVietnamese(s string) string { return strings.ToLower(foldVietnamese(s)) }

// foldVietnamese drops Vietnamese accents (đ -> d) for file names.
func foldVietnamese(s string) string {
	const from = "àáạảãâầấậẩẫăằắặẳẵèéẹẻẽêềếệểễìíịỉĩòóọỏõôồốộổỗơờớợởỡùúụủũưừứựửữỳýỵỷỹđÀÁẠẢÃÂẦẤẬẨẪĂẰẮẶẲẴÈÉẸẺẼÊỀẾỆỂỄÌÍỊỈĨÒÓỌỎÕÔỒỐỘỔỖƠỜỚỢỞỠÙÚỤỦŨƯỪỨỰỬỮỲÝỴỶỸĐ"
	const to = "aaaaaaaaaaaaaaaaaeeeeeeeeeeeiiiiiooooooooooooooooouuuuuuuuuuuyyyyydAAAAAAAAAAAAAAAAAEEEEEEEEEEEIIIIIOOOOOOOOOOOOOOOOOUUUUUUUUUUUYYYYYD"
	fr, tr := []rune(from), []rune(to)
	m := make(map[rune]rune, len(fr))
	for i, r := range fr {
		m[r] = tr[i]
	}
	out := []rune(s)
	for i, r := range out {
		if v, ok := m[r]; ok {
			out[i] = v
		}
	}
	return string(out)
}

// RenderWorkItemPDF writes the PDF of work item c to w.
func RenderWorkItemPDF(w io.Writer, c models.CongViec, reportDate time.Time, uploadsDir string, opt WorkItemEmailOptions) error {
	b := newBuilder()
	b.uploadsDir = uploadsDir

	title := strings.TrimSpace(opt.Title)
	if title == "" {
		title = c.ThietBi
	}
	from := "Ban BDSC"
	if d := strings.TrimSpace(opt.Department); d != "" {
		from = "Phòng " + d
	}
	b.workItemMemo(from, "Báo cáo ngày "+title, reportDate.Format("02/01/2006"))

	// 1. Thông tin công việc
	b.heading("1. THÔNG TIN CÔNG VIỆC")
	status := trangThaiText[c.TrangThai]
	if status == "" {
		status = trangThaiText["in_progress"]
	}
	b.labelValueTable([][2]string{
		{"Thiết bị", c.ThietBi},
		{"Phòng", c.DM},
		{"Nội dung", c.NoiDung},
		{"Kế hoạch", c.KeHoach},
		{"Tiến độ (%)", fmtFloatOrZero(c.TienDo)},
		{"Trạng thái", status},
	})

	// 2. Nguồn lực
	b.heading("2. NGUỒN LỰC THỰC HIỆN")
	b.subheading("Manpower")
	var mp [][]string
	people, manHours := 0, 0.0
	for _, m := range c.Manpower {
		mp = append(mp, []string{m.DonVi, strconv.Itoa(m.SoNguoi), FmtNum(m.SoGio), FmtNum(m.GioCong())})
		people += m.SoNguoi
		manHours += m.GioCong()
	}
	if len(mp) > 0 {
		mp = append(mp, []string{"Tổng", strconv.Itoa(people), "", FmtNum(manHours)})
	} else {
		mp = [][]string{{"Không có", "", "", ""}} // keep the bordered table + headers
	}
	b.table([]string{"Đơn vị", "Số người", "Số giờ", "Giờ công"}, []float64{85, 35, 35, 35}, mp, "Không có")
	b.subheading("Heavy equipment")
	var eq [][]string
	machineHours := 0.0
	for _, e := range c.Equipment {
		eq = append(eq, []string{e.TenThietBi, strconv.Itoa(e.SoLuong), FmtNum(e.SoGio), FmtNum(e.GioMay())})
		machineHours += e.GioMay()
	}
	if len(eq) > 0 {
		eq = append(eq, []string{"Tổng", "", "", FmtNum(machineHours)})
	} else {
		eq = [][]string{{"Không có", "", "", ""}}
	}
	b.table([]string{"Thiết bị", "Số lượng", "Số giờ", "Giờ máy"}, []float64{85, 35, 35, 35}, eq, "Không có")

	// 3-6. Free text, same order as the entry form and the email
	b.heading("3. CÔNG VIỆC ĐÃ THỰC HIỆN")
	b.pdfTaskSection(c.Done, c.HomNay, true, "(Không có dữ liệu)")
	b.heading("4. CÔNG VIỆC TIẾP THEO")
	b.pdfTaskSection(c.Next, c.NgayMai, false, "(Không có dữ liệu)")
	b.heading("5. VẤN ĐỀ KỸ THUẬT / LƯU Ý")
	b.textBox(c.LuuY, "Không có.")
	b.heading("6. ĐỀ XUẤT")
	b.textBox(c.DeXuat, "Không có đề xuất.")

	// 7. Hình ảnh
	b.sectionImagesTitled([]models.CongViec{c}, "7. HÌNH ẢNH", "(Không có hình ảnh)")

	b.preparedBy(opt.Signer)
	return b.pdf.Output(w)
}

// GenerateWorkItemPDF saves the PDF under outDir/CongViec/ and returns its
// path.
func GenerateWorkItemPDF(c models.CongViec, reportDate time.Time, uploadsDir, outDir string, opt WorkItemEmailOptions) (string, error) {
	dir := filepath.Join(outDir, WorkItemPDFSubdir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, WorkItemPDFName(c, reportDate))
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if err := RenderWorkItemPDF(f, c, reportDate, uploadsDir, opt); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	os.Remove(path) // Windows: Rename won't replace an existing file
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

// workItemMemo is the work-item version of letterhead's memo box:
// Đơn vị gửi / Nội dung (bold, wraps) + Ngày.
func (b *builder) workItemMemo(from, subject, date string) {
	pdf := b.pdf
	x0 := marginLeft
	pdf.SetLineWidth(0.3)
	y := pdf.GetY()
	labelW := 28.0
	contentW := usableWidth - labelW
	ngayW := 45.0
	subjW := contentW - ngayW

	r1H := 7.0
	pdf.SetFont("Times", "B", 10.5)
	lines := wrapText(pdf, subject, subjW-4)
	r2H := float64(len(lines))*5 + 3
	if r2H < 8 {
		r2H = 8
	}

	pdf.Rect(x0, y, labelW, r1H, "D")
	pdf.Rect(x0+labelW, y, contentW, r1H, "D")
	pdf.Rect(x0, y+r1H, labelW, r2H, "D")
	pdf.Rect(x0+labelW, y+r1H, subjW, r2H, "D")
	pdf.Rect(x0+labelW+subjW, y+r1H, ngayW, r2H, "D")

	pdf.SetFont("Times", "", 10.5)
	pdf.SetXY(x0+2, y+1.5)
	pdf.CellFormat(labelW-2, 5, "Đơn vị gửi:", "", 0, "L", false, 0, "")
	pdf.SetXY(x0+labelW+2, y+1.5)
	pdf.CellFormat(contentW-4, 5, from, "", 0, "L", false, 0, "")

	pdf.SetXY(x0+2, y+r1H+1.5)
	pdf.CellFormat(labelW-2, 5, "Nội dung", "", 0, "L", false, 0, "")
	pdf.SetFont("Times", "B", 10.5)
	pdf.SetXY(x0+labelW+2, y+r1H+1.5)
	pdf.MultiCell(subjW-4, 5, strings.Join(lines, "\n"), "", "L", false)
	pdf.SetFont("Times", "", 10.5)
	pdf.SetXY(x0+labelW+subjW+2, y+r1H+1.5)
	pdf.CellFormat(ngayW-4, 5, "Ngày: "+date, "", 0, "L", false, 0, "")

	pdf.SetY(y + r1H + r2H + 4)
	pdf.Ln(2)
}

// labelValueTable: 2 bordered columns, grey bold label | wrapped value.
func (b *builder) labelValueTable(rows [][2]string) {
	pdf := b.pdf
	labelW := 40.0
	valW := usableWidth - labelW
	pdf.SetFont("Times", "", 10)
	for _, r := range rows {
		lines := wrapText(pdf, strings.TrimSpace(r[1]), valW-2-2*pdf.GetCellMargin())
		h := float64(len(lines))*4.6 + 2
		if h < 7 {
			h = 7
		}
		if pdf.GetY()+h > pageBottom {
			pdf.AddPage()
		}
		x, y := pdf.GetX(), pdf.GetY()
		pdf.SetFillColor(242, 242, 242)
		pdf.Rect(x, y, labelW, h, "FD")
		pdf.Rect(x+labelW, y, valW, h, "D")
		pdf.SetFont("Times", "B", 10)
		pdf.SetXY(x+1, y+1)
		pdf.CellFormat(labelW-2, 4.6, r[0], "", 0, "L", false, 0, "")
		pdf.SetFont("Times", "", 10)
		pdf.SetXY(x+labelW+1, y+1)
		pdf.MultiCell(valW-2, 4.6, strings.Join(lines, "\n"), "", "L", false)
		pdf.SetXY(marginLeft, y+h)
	}
	pdf.SetFont("Times", "", 11)
	pdf.Ln(2)
}

// textBox: one bordered full-width box of wrapped text (italic emptyMsg
// when blank); long text continues onto the next page line by line.
func (b *builder) textBox(text, emptyMsg string) {
	pdf := b.pdf
	if strings.TrimSpace(text) == "" {
		pdf.SetFont("Times", "I", 10)
		pdf.CellFormat(usableWidth, 7, emptyMsg, "1", 1, "L", false, 0, "")
		pdf.SetFont("Times", "", 11)
		pdf.Ln(2)
		return
	}
	pdf.SetFont("Times", "", 10)
	lines := wrapText(pdf, strings.TrimRight(text, "\r\n "), usableWidth-2-2*pdf.GetCellMargin())
	const lineH = 4.6
	for len(lines) > 0 {
		room := int((pageBottom - pdf.GetY() - 2) / lineH)
		if room < 1 {
			pdf.AddPage()
			continue
		}
		n := len(lines)
		if n > room {
			n = room
		}
		x, y := pdf.GetX(), pdf.GetY()
		h := float64(n)*lineH + 2
		pdf.Rect(x, y, usableWidth, h, "D")
		pdf.SetXY(x+1, y+1)
		pdf.MultiCell(usableWidth-2, lineH, strings.Join(lines[:n], "\n"), "", "L", false)
		pdf.SetXY(marginLeft, y+h)
		lines = lines[n:]
		if len(lines) > 0 {
			pdf.AddPage()
		}
	}
	pdf.SetFont("Times", "", 11)
	pdf.Ln(2)
}

// preparedBy: "NGƯỜI LẬP" sign-off on the right half (name = signer, may be
// several lines, e.g. name + position).
func (b *builder) preparedBy(signer string) {
	pdf := b.pdf
	signer = strings.TrimSpace(signer)
	if pdf.GetY() > pageBottom-35 {
		pdf.AddPage()
	}
	pdf.Ln(6)
	half := usableWidth / 2
	pdf.SetX(marginLeft + half)
	pdf.SetFont("Times", "B", 11)
	pdf.CellFormat(half, 6, "NGƯỜI LẬP", "", 1, "C", false, 0, "")
	pdf.SetX(marginLeft + half)
	pdf.SetFont("Times", "I", 9)
	pdf.CellFormat(half, 5, "(Ký, ghi rõ họ tên)", "", 1, "C", false, 0, "")
	pdf.Ln(10)
	pdf.SetFont("Times", "B", 11)
	for _, l := range strings.Split(signer, "\n") {
		pdf.SetX(marginLeft + half)
		pdf.CellFormat(half, 5, strings.TrimSpace(l), "", 1, "C", false, 0, "")
	}
	pdf.SetFont("Times", "", 11)
}
