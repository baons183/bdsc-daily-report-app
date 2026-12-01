package report

import (
	"html"
	"strings"
	"unicode"

	"github.com/go-pdf/fpdf"
)

// In-cell bold for the daily report's Công việc table (PDF + email), same
// rules as the web app (taskHtml / resourceHtml in app.js):
//   - "Công việc đã thực hiện / tiếp theo": an equipment-group line
//     ("P-1519C:" — ends with ":" and does not start with a number) is bold;
//   - "Nguồn lực": the provider / heavy-equipment name before the first ":"
//     ("BSR:", "Boom truck ×1:") is bold.

// IsTaskGroupLine reports whether line is an equipment-group title.
func IsTaskGroupLine(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasSuffix(t, ":") {
		return false
	}
	for _, r := range t {
		return !unicode.IsDigit(r)
	}
	return false
}

// taskBoldWords: -1 (whole line bold) for a group line, else 0.
func taskBoldWords(line string) int {
	if IsTaskGroupLine(line) {
		return -1
	}
	return 0
}

// resourceBoldWords: how many leading words make up "Name:" (0 if no ":").
func resourceBoldWords(line string) int {
	i := strings.Index(line, ":")
	if i <= 0 {
		return 0
	}
	return len(strings.Fields(line[:i+1]))
}

func htmlTaskCell(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if IsTaskGroupLine(l) {
			out = append(out, "<b>"+html.EscapeString(l)+"</b>")
		} else {
			out = append(out, html.EscapeString(l))
		}
	}
	return strings.Join(out, "<br>")
}

func htmlResourceCell(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if i := strings.Index(l, ":"); i > 0 {
			out = append(out, "<b>"+html.EscapeString(l[:i+1])+"</b>"+html.EscapeString(l[i+1:]))
		} else {
			out = append(out, html.EscapeString(l))
		}
	}
	return strings.Join(out, "<br>")
}

// styledLine is one wrapped line of a table cell: its first boldWords words
// are bold (-1 = all of it).
type styledLine struct {
	text      string
	boldWords int
}

// wrapStyled wraps cell text like wrapText, carrying each source line's bold
// words over onto its wrapped pieces. Whole-bold lines are measured in bold.
func wrapStyled(pdf *fpdf.Fpdf, s string, w float64, boldWords func(string) int, size float64) []styledLine {
	var out []styledLine
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		n := boldWords(para)
		if n == -1 {
			pdf.SetFont("Times", "B", size)
			for _, p := range wrapText(pdf, para, w) {
				out = append(out, styledLine{p, -1})
			}
			pdf.SetFont("Times", "", size)
			continue
		}
		width := w
		if n > 0 {
			width = w - 1.5 // bold prefix measures a bit wider than regular
		}
		for _, p := range wrapText(pdf, para, width) {
			k := len(strings.Fields(p))
			bw := n
			if bw > k {
				bw = k
			}
			out = append(out, styledLine{p, bw})
			n -= bw
		}
	}
	return out
}

// drawStyledLines writes lines top-down from (x, y), lineH apart.
func drawStyledLines(pdf *fpdf.Fpdf, x, y, w, lineH float64, lines []styledLine, size float64) {
	for i, l := range lines {
		ly := y + float64(i)*lineH
		words := strings.Fields(l.text)
		bold, rest := l.text, ""
		switch {
		case l.boldWords == -1:
		case l.boldWords <= 0:
			bold, rest = "", l.text
		case l.boldWords < len(words):
			bold, rest = strings.Join(words[:l.boldWords], " "), " "+strings.Join(words[l.boldWords:], " ")
		}
		cx := x
		if bold != "" {
			pdf.SetFont("Times", "B", size)
			bw := pdf.GetStringWidth(bold)
			pdf.SetXY(cx, ly)
			pdf.CellFormat(bw+pdf.GetCellMargin(), lineH, bold, "", 0, "L", false, 0, "")
			cx += bw + pdf.GetCellMargin()
			pdf.SetFont("Times", "", size)
		}
		if rest != "" {
			pdf.SetXY(cx, ly)
			m := pdf.GetCellMargin()
			if bold != "" {
				pdf.SetCellMargin(0)
			}
			pdf.CellFormat(w-(cx-x), lineH, rest, "", 0, "L", false, 0, "")
			pdf.SetCellMargin(m)
		}
	}
}
