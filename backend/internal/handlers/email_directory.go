package handlers

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"

	"bdscdailyreport/internal/report"
)

// Danh bạ email cho ô chọn người nhận (To/CC) khi gửi báo cáo riêng 1 công
// việc: dbo.EmailDirectory (nạp từ sổ địa chỉ Outlook "Tên <email>; ...",
// tab Quản trị) gộp với email trong danh bạ nhân sự SDTC_BDSC — người có
// trong cả hai thì dùng tên có dấu của SDTC_BDSC.

type directoryEntry struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ListEmailDirectory: GET /api/email-directory → [{name, email}] sorted by name.
func (e *Env) ListEmailDirectory(w http.ResponseWriter, r *http.Request) {
	byEmail := map[string]*directoryEntry{}
	add := func(name, email string, override bool) {
		email = strings.ToLower(strings.TrimSpace(email))
		name = strings.Join(strings.Fields(name), " ")
		if !emailRe.MatchString(email) {
			return
		}
		if cur, ok := byEmail[email]; ok {
			if override && name != "" {
				cur.Name = name
			}
			return
		}
		byEmail[email] = &directoryEntry{Name: name, Email: email}
	}

	rows, err := e.DB.QueryContext(r.Context(), `SELECT Name, Email FROM dbo.EmailDirectory`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for rows.Next() {
		var n, m string
		if rows.Scan(&n, &m) == nil {
			add(n, m, false)
		}
	}
	rows.Close()

	// SDTC_BDSC is optional here: if the mirror DB is unreachable, the
	// imported directory alone is still useful.
	if rows, err := e.DB.QueryContext(r.Context(), fmt.Sprintf(`
		SELECT ISNULL(Name_Vietnamese, ''), Email FROM %s.dbo.SDTC_BDSC WHERE Email LIKE '%%@%%'`, e.AssetDBName)); err == nil {
		for rows.Next() {
			var n, m string
			if rows.Scan(&n, &m) == nil {
				add(n, m, true)
			}
		}
		rows.Close()
	}

	out := make([]directoryEntry, 0, len(byEmail))
	for _, d := range byEmail {
		if d.Name == "" {
			d.Name = strings.SplitN(d.Email, "@", 2)[0]
		}
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := report.FoldVietnamese(out[i].Name), report.FoldVietnamese(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].Email < out[j].Email
	})
	writeJSON(w, 200, out)
}

var (
	outlookEntryRe = regexp.MustCompile(`^(.*?)\s*<\s*([^<>\s]+@[^<>\s]+)\s*>$`)
	bareEmailRe    = regexp.MustCompile(`^[^@\s;,<>"]+@[^@\s;,<>"]+\.[^@\s;,<>"]+$`)
)

// parseDirectoryText reads an Outlook address list: "Tên <email>; Tên <email>"
// (";" or new lines between entries); a bare email is accepted too.
func parseDirectoryText(s string) (entries []directoryEntry, bad []string) {
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if m := outlookEntryRe.FindStringSubmatch(part); m != nil {
			name := strings.Trim(strings.TrimSpace(m[1]), `"'`)
			entries = append(entries, directoryEntry{Name: name, Email: m[2]})
		} else if bareEmailRe.MatchString(part) {
			entries = append(entries, directoryEntry{Email: part})
		} else {
			bad = append(bad, part)
		}
	}
	return
}

// directoryTextFromXLSX flattens a workbook into Outlook-list text. A row
// "Tên | email" (two cells, no "<") becomes "Tên <email>"; otherwise cells
// are concatenated in order — directly when the previous cell stopped in
// the middle of an entry (Excel's 32767-char cell limit can split one),
// else with ";".
func directoryTextFromXLSX(data []byte) (string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	defer f.Close()
	var b strings.Builder
	sep := func() {
		s := b.String()
		if i := strings.LastIndex(s, "<"); i >= 0 && !strings.Contains(s[i:], ">") {
			return // inside "Tên <ema|il>" — continue the same entry
		}
		b.WriteString(";")
	}
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			return "", err
		}
		for _, row := range rows {
			var cells []string
			for _, c := range row {
				if c = strings.TrimSpace(c); c != "" {
					cells = append(cells, c)
				}
			}
			if len(cells) == 2 && !strings.Contains(cells[0]+cells[1], "<") {
				name, email := cells[0], cells[1]
				if bareEmailRe.MatchString(name) && !bareEmailRe.MatchString(email) {
					name, email = email, name
				}
				if bareEmailRe.MatchString(email) {
					sep()
					b.WriteString(name + " <" + email + ">")
					continue
				}
			}
			for _, c := range cells {
				sep()
				b.WriteString(c)
			}
		}
	}
	return b.String(), nil
}

// ImportEmailDirectory: POST /api/email-directory/import (Admin), multipart
// with "file" (.xlsx) and/or "text" (pasted Outlook list). Adds new
// addresses and updates names; never deletes.
func (e *Env) ImportEmailDirectory(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeErr(w, 400, "du lieu gui len khong hop le: "+err.Error())
		return
	}
	text := r.FormValue("text")
	if file, _, err := r.FormFile("file"); err == nil {
		data, err := io.ReadAll(io.LimitReader(file, 20<<20))
		file.Close()
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		t, err := directoryTextFromXLSX(data)
		if err != nil {
			writeErr(w, 400, "khong doc duoc file Excel (.xlsx): "+err.Error())
			return
		}
		text += ";" + t
	}
	entries, bad := parseDirectoryText(text)
	if len(entries) == 0 {
		writeErr(w, 400, "khong tim thay dia chi email nao (dinh dang: Ten <email>; Ten <email>)")
		return
	}
	by := ""
	if u := currentUser(r); u != nil {
		by = u.EmployeeCode
	}

	tx, err := e.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()
	added, updated, unchanged := 0, 0, 0
	seen := map[string]bool{}
	for _, d := range entries {
		email := strings.ToLower(strings.TrimSpace(d.Email))
		name := strings.Join(strings.Fields(d.Name), " ")
		if len(email) > 254 || seen[email] {
			continue
		}
		seen[email] = true
		if name == "" {
			name = strings.SplitN(email, "@", 2)[0]
		}
		if len([]rune(name)) > 200 {
			name = string([]rune(name)[:200])
		}
		var cur string
		err := tx.QueryRowContext(r.Context(), `SELECT Name FROM dbo.EmailDirectory WHERE Email = ?`, email).Scan(&cur)
		switch {
		case err == nil && cur == name:
			unchanged++
		case err == nil:
			if _, err := tx.ExecContext(r.Context(), `UPDATE dbo.EmailDirectory SET Name = ?, UpdatedBy = ?, UpdatedAt = GETDATE() WHERE Email = ?`, name, by, email); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			updated++
		default:
			if _, err := tx.ExecContext(r.Context(), `INSERT INTO dbo.EmailDirectory (Email, Name, UpdatedBy) VALUES (?, ?, ?)`, email, name, by); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			added++
		}
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var total int
	e.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM dbo.EmailDirectory`).Scan(&total)
	if len(bad) > 10 {
		bad = bad[:10]
	}
	writeJSON(w, 200, map[string]interface{}{"added": added, "updated": updated, "unchanged": unchanged, "total": total, "skipped": bad})
}
