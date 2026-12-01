package report

import (
	"encoding/base64"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bdscdailyreport/internal/models"
)

// Báo cáo ngày riêng của MỘT Công việc trọng tâm — sent on demand from the
// Công việc tab to recipients typed in at send time. Only that work item:
// no KPI, Sự cố, Giám sát... Same Outlook-safe inline-styled tables as the
// daily email (RenderEmailHTML).

// emptyResourceRow fills a Manpower / Heavy equipment table that has no
// rows, so the bordered table (with its headers) is still drawn.
const emptyResourceRow = `<tr><td colspan="4" style="text-align:center;font-style:italic;color:#555;">Không có</td></tr>`

var trangThaiText = map[string]string{
	"not_started": "Chưa thực hiện",
	"in_progress": "Đang thực hiện",
	"done":        "Hoàn thành",
}

// WorkItemEmailOptions are the parts of the email the sender can still
// change in the send dialog (defaults: Title = the row's Thiết bị,
// Department = the row's own Phòng (DM), Signer = the row creator's
// full name).
type WorkItemEmailOptions struct {
	Title      string // subject: "Báo cáo ngày <Title> - <ngày báo cáo>"
	Department string // body: "Phòng <Department> xin gửi báo cáo..." ("" = "Ban BDSC")
	Signer     string // "Trân trọng, <Signer>" ("" = no signature)
	// PDFLinkURL: link to this report's PDF (SharePoint copy), shown at the
	// top of the email like the daily report's; "" = no link line.
	PDFLinkURL string
}

// WorkItemEmailSubject is the email subject, e.g.
// "Báo cáo ngày P-1519B - 30/11/2026".
func WorkItemEmailSubject(title string, reportDate time.Time) string {
	return fmt.Sprintf("Báo cáo ngày %s - %s", strings.TrimSpace(title), reportDate.Format("02/01/2006"))
}

// RenderWorkItemEmailHTML builds the email body for work item c, whose
// printed report date is reportDate.
func RenderWorkItemEmailHTML(c models.CongViec, reportDate time.Time, uploadsDir string, opt WorkItemEmailOptions) string {
	var b strings.Builder
	b.WriteString(`<div style="font-family:Arial,sans-serif;font-size:14px;color:#222;">`)
	b.WriteString(`<p>Kính gửi Anh/Chị,</p>`)
	from := "Ban BDSC"
	if d := strings.TrimSpace(opt.Department); d != "" {
		from = "Phòng " + d
	}
	title := strings.TrimSpace(opt.Title)
	if title == "" {
		title = c.ThietBi
	}
	fmt.Fprintf(&b, `<p>%s xin gửi báo cáo ngày %s của công việc <b>%s</b> như bên dưới:</p>`,
		html.EscapeString(from), html.EscapeString(reportDate.Format("02/01/2006")), html.EscapeString(title))
	if opt.PDFLinkURL != "" {
		fmt.Fprintf(&b, `<ul><li><a href="%s">%s</a></li></ul>`, html.EscapeString(opt.PDFLinkURL),
			html.EscapeString("Báo cáo ngày "+title+" - "+reportDate.Format("02/01/2006")+" (PDF)"))
	}

	// 1. Thông tin chung
	emailHeading(&b, "1. THÔNG TIN CÔNG VIỆC")
	b.WriteString(emailTableStart())
	row := func(label, value string) {
		fmt.Fprintf(&b, `<tr><td style="width:180px;background:#f2f2f2;font-weight:bold;">%s</td><td>%s</td></tr>`,
			html.EscapeString(label), htmlText(value))
	}
	row("Thiết bị", c.ThietBi)
	row("Phòng", c.DM)
	row("Nội dung", c.NoiDung)
	row("Kế hoạch", c.KeHoach)
	row("Tiến độ (%)", fmtFloatOrZero(c.TienDo))
	status := trangThaiText[c.TrangThai]
	if status == "" {
		status = trangThaiText["in_progress"]
	}
	row("Trạng thái", status)
	b.WriteString(`</table>`)

	// 2. Nguồn lực
	emailHeading(&b, "2. NGUỒN LỰC THỰC HIỆN")
	{
		b.WriteString(`<table cellpadding="0" cellspacing="0" style="width:100%;border-collapse:collapse;"><tr>`)
		b.WriteString(`<td style="vertical-align:top;width:50%;padding-right:6px;">`)
		b.WriteString(`<div style="font-weight:bold;margin-bottom:4px;">Manpower</div>`)
		b.WriteString(emailTableStart())
		b.WriteString(`<tr style="background:#e0e0e0;"><th>Đơn vị</th><th>Số người</th><th>Số giờ</th><th>Giờ công</th></tr>`)
		if len(c.Manpower) == 0 {
			b.WriteString(emptyResourceRow)
		} else {
			people, total := 0, 0.0
			for _, m := range c.Manpower {
				fmt.Fprintf(&b, `<tr><td>%s</td><td style="text-align:center;">%d</td><td style="text-align:center;">%s</td><td style="text-align:center;">%s</td></tr>`,
					htmlText(m.DonVi), m.SoNguoi, FmtNum(m.SoGio), FmtNum(m.GioCong()))
				people += m.SoNguoi
				total += m.GioCong()
			}
			fmt.Fprintf(&b, `<tr style="font-weight:bold;"><td>Tổng</td><td style="text-align:center;">%d</td><td></td><td style="text-align:center;">%s</td></tr>`, people, FmtNum(total))
		}
		b.WriteString(`</table>`)
		b.WriteString(`</td><td style="vertical-align:top;width:50%;padding-left:6px;">`)
		b.WriteString(`<div style="font-weight:bold;margin-bottom:4px;">Heavy equipment</div>`)
		b.WriteString(emailTableStart())
		b.WriteString(`<tr style="background:#e0e0e0;"><th>Thiết bị</th><th>Số lượng</th><th>Số giờ</th><th>Giờ máy</th></tr>`)
		if len(c.Equipment) == 0 {
			b.WriteString(emptyResourceRow)
		} else {
			total := 0.0
			for _, e := range c.Equipment {
				fmt.Fprintf(&b, `<tr><td>%s</td><td style="text-align:center;">%d</td><td style="text-align:center;">%s</td><td style="text-align:center;">%s</td></tr>`,
					htmlText(e.TenThietBi), e.SoLuong, FmtNum(e.SoGio), FmtNum(e.GioMay()))
				total += e.GioMay()
			}
			fmt.Fprintf(&b, `<tr style="font-weight:bold;"><td>Tổng</td><td></td><td></td><td style="text-align:center;">%s</td></tr>`, FmtNum(total))
		}
		b.WriteString(`</table>`)
		b.WriteString(`</td></tr></table>`)
	}

	// 3-5. Free-text sections, same order as the entry form
	textSection := func(heading, value, empty string) {
		emailHeading(&b, heading)
		b.WriteString(emailTableStart())
		if strings.TrimSpace(value) == "" {
			fmt.Fprintf(&b, `<tr><td style="font-style:italic;color:#555;">%s</td></tr></table>`, html.EscapeString(empty))
			return
		}
		fmt.Fprintf(&b, `<tr><td>%s</td></tr></table>`, htmlText(value))
	}
	emailHeading(&b, "3. CÔNG VIỆC ĐÃ THỰC HIỆN")
	emailTaskSection(&b, c.Done, c.HomNay, true, "(Không có dữ liệu)")
	emailHeading(&b, "4. CÔNG VIỆC TIẾP THEO")
	emailTaskSection(&b, c.Next, c.NgayMai, false, "(Không có dữ liệu)")
	textSection("5. VẤN ĐỀ KỸ THUẬT / LƯU Ý", c.LuuY, "Không có.")
	textSection("6. ĐỀ XUẤT", c.DeXuat, "Không có đề xuất.")

	// 7. Hình ảnh — same compressed JPEGs as the daily email/PDF.
	emailHeading(&b, "7. HÌNH ẢNH")
	shown := 0
	for _, a := range c.Attachments {
		full := filepath.Join(uploadsDir, filepath.FromSlash(a.FilePath))
		if _, err := os.Stat(full); err != nil {
			continue
		}
		imgType, imgData, err := preparePDFImage(full)
		if err != nil {
			continue
		}
		mime := "image/jpeg"
		if imgType == "PNG" {
			mime = "image/png"
		}
		caption := ""
		if m := strings.TrimSpace(a.MoTa); m != "" {
			caption = `<div style="font-weight:bold;margin-bottom:4px;max-width:350px;">` + htmlText(m) + `</div>`
		}
		fmt.Fprintf(&b, `<div style="display:inline-block;vertical-align:top;margin:0 8px 10px 0;">%s<img src="data:%s;base64,%s" style="max-width:350px;max-height:260px;border:1px solid #ccc;"></div>`,
			caption, mime, base64.StdEncoding.EncodeToString(imgData))
		shown++
	}
	if shown == 0 {
		emailEmptyMsg(&b, "(Không có hình ảnh)")
	}

	if signer := strings.TrimSpace(opt.Signer); signer != "" {
		fmt.Fprintf(&b, `<p style="margin-top:18px;">Trân trọng,<br>%s</p>`, htmlText(signer))
	}
	b.WriteString(`</div>`)
	return b.String()
}
