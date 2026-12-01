package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bdscdailyreport/internal/db"
	"bdscdailyreport/internal/emailer"
	"bdscdailyreport/internal/models"
	"bdscdailyreport/internal/report"
	"bdscdailyreport/internal/window"
)

// Báo cáo ngày riêng cho từng Công việc trọng tâm (nút "Gửi báo cáo" ở tab
// Công việc): xem trước nội dung, rồi gửi tới người nhận nhập lúc gửi.
// Quyền giống nút Sửa (checkEditOwnership). Không chặn theo khoá ngày —
// gửi email không sửa dữ liệu.

// loadWorkItemForReport loads row {id} and checks the caller may send it,
// writing the error response itself when not.
func (e *Env) loadWorkItemForReport(w http.ResponseWriter, r *http.Request) (models.CongViec, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, 400, "id khong hop le")
		return models.CongViec{}, false
	}
	c, err := report.FetchCongViecByID(r.Context(), e.DB, id)
	if err == sql.ErrNoRows {
		writeErr(w, 404, "khong tim thay dong nay")
		return c, false
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return c, false
	}
	if !checkEditOwnership(w, r, c.CreatedBy) {
		return c, false
	}
	return c, true
}

// defaultWorkItemTitle is "<Thiết bị>: <Nội dung>" — only Nội dung's first
// line, cut to keep the subject readable (the sender can still edit it).
func defaultWorkItemTitle(c models.CongViec) string {
	tb := strings.TrimSpace(c.ThietBi)
	nd := strings.TrimSpace(strings.SplitN(strings.ReplaceAll(c.NoiDung, "\r\n", "\n"), "\n", 2)[0])
	if r := []rune(nd); len(r) > 150 {
		nd = strings.TrimSpace(string(r[:150])) + "…"
	}
	switch {
	case nd == "":
		return tb
	case tb == "":
		return nd
	}
	return tb + ": " + nd
}

// workItemDefaults: Tiêu đề = "Thiết bị: Nội dung"; Phòng = ô Phòng (DM) của chính
// dòng Công việc; người ký = họ tên (có dấu) của NGƯỜI TẠO dòng trong danh
// bạ SDTC_BDSC — không phải người đang bấm gửi.
func (e *Env) workItemDefaults(r *http.Request, c models.CongViec) report.WorkItemEmailOptions {
	opt := report.WorkItemEmailOptions{Title: defaultWorkItemTitle(c), Department: strings.TrimSpace(c.DM)}
	if c.CreatedBy == "" || !validSQLIdent.MatchString(e.AssetDBName) {
		return opt
	}
	q := fmt.Sprintf(`SELECT TOP 1 ISNULL(NULLIF(LTRIM(RTRIM(Name_Vietnamese)),''), ISNULL(RequesterName,''))
		FROM %s.dbo.SDTC_BDSC WHERE UPPER(LTRIM(RTRIM(EmployeeCode))) = ?`, e.AssetDBName)
	e.DB.QueryRowContext(r.Context(), q, strings.ToUpper(strings.TrimSpace(c.CreatedBy))).Scan(&opt.Signer)
	return opt
}

// withOverrides applies what the sender typed in the dialog; a field left
// out (nil) keeps the default, an empty one clears it (e.g. no signature).
func withOverrides(opt report.WorkItemEmailOptions, title, dept, signer *string) (report.WorkItemEmailOptions, error) {
	clip := func(v *string, max int, name string, dst *string) error {
		if v == nil {
			return nil
		}
		t := strings.TrimSpace(*v)
		if len([]rune(t)) > max {
			return fmt.Errorf("%s qua dai (toi da %d ky tu)", name, max)
		}
		*dst = t
		return nil
	}
	if err := clip(title, 200, "Tieu de", &opt.Title); err != nil {
		return opt, err
	}
	if err := clip(dept, 100, "Phong", &opt.Department); err != nil {
		return opt, err
	}
	if err := clip(signer, 300, "Nguoi ky", &opt.Signer); err != nil {
		return opt, err
	}
	if opt.Title == "" {
		return opt, fmt.Errorf("chua nhap tieu de")
	}
	return opt, nil
}

func (e *Env) workItemReportDate(c models.CongViec) time.Time {
	rh, rm := db.ReportTime(e.DB, 8, 0)
	return window.ReportDateForEntry(c.NgayBaoCao, rh, rm)
}

// workItemPDFLink is the SharePoint URL the saved PDF will have (same
// REPORT_SHAREPOINT_URL_PREFIX as the daily report, + /CongViec/<file>),
// "" when that prefix isn't configured.
func (e *Env) workItemPDFLink(c models.CongViec, d time.Time) string {
	if e.ReportSharePointURLPrefix == "" {
		return ""
	}
	return strings.TrimRight(e.ReportSharePointURLPrefix, "/") + "/" + report.WorkItemPDFSubdir + "/" + url.PathEscape(report.WorkItemPDFName(c, d))
}

func (e *Env) renderWorkItemReport(c models.CongViec, opt report.WorkItemEmailOptions) (subject, body string, reportDate time.Time) {
	d := e.workItemReportDate(c)
	opt.PDFLinkURL = e.workItemPDFLink(c, d)
	return report.WorkItemEmailSubject(opt.Title, d), report.RenderWorkItemEmailHTML(c, d, e.UploadsDir, opt), d
}

// CongViecReportPDF streams the work item's PDF (same ?title=&department=
// &signer= overrides as the preview) for the "Xem PDF" button — rendered on
// the fly, nothing saved.
func (e *Env) CongViecReportPDF(w http.ResponseWriter, r *http.Request) {
	c, ok := e.loadWorkItemForReport(w, r)
	if !ok {
		return
	}
	opt, err := withOverrides(e.workItemDefaults(r, c), optParam(r, "title"), optParam(r, "department"), optParam(r, "signer"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	d := e.workItemReportDate(c)
	var buf bytes.Buffer
	if err := report.RenderWorkItemPDF(&buf, c, d, e.UploadsDir, opt); err != nil {
		writeErr(w, 500, "khong tao duoc PDF: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+report.WorkItemPDFName(c, d)+`"`)
	w.Write(buf.Bytes())
}

func recipientsKey(thietBi string) string { return strings.ToLower(strings.TrimSpace(thietBi)) }

// savedRecipients returns the To / CC last used for this Thiết bị ("" if none).
func (e *Env) savedRecipients(r *http.Request, c models.CongViec) (to, cc string) {
	e.DB.QueryRowContext(r.Context(), `SELECT ToList, ISNULL(CcList,'') FROM dbo.CongViecReportRecipients WHERE ThietBiKey = ?`,
		recipientsKey(c.ThietBi)).Scan(&to, &cc)
	return
}

// rememberRecipients stores To / CC after a successful send (best-effort).
func (e *Env) rememberRecipients(r *http.Request, c models.CongViec, to, cc string) {
	by := ""
	if u := currentUser(r); u != nil {
		by = u.EmployeeCode
	}
	key := recipientsKey(c.ThietBi)
	if key == "" {
		return
	}
	_, err := e.DB.ExecContext(r.Context(), `
UPDATE dbo.CongViecReportRecipients SET ThietBi=?, ToList=?, CcList=?, UpdatedBy=?, UpdatedAt=GETDATE() WHERE ThietBiKey=?;
IF @@ROWCOUNT = 0
  INSERT INTO dbo.CongViecReportRecipients (ThietBiKey, ThietBi, ToList, CcList, UpdatedBy) VALUES (?, ?, ?, ?, ?);`,
		strings.TrimSpace(c.ThietBi), to, cc, by, key,
		key, strings.TrimSpace(c.ThietBi), to, cc, by)
	if err != nil {
		log.Printf("loi luu danh sach nguoi nhan cho %s: %v", c.ThietBi, err)
	}
}

// optParam returns a query parameter only when it is present at all.
func optParam(r *http.Request, name string) *string {
	if vals, ok := r.URL.Query()[name]; ok && len(vals) > 0 {
		return &vals[0]
	}
	return nil
}

// PreviewCongViecReport returns the email exactly as it would be sent, plus
// the editable fields' current values. Query ?title=&department=&signer=
// override the defaults (live preview while the sender types).
func (e *Env) PreviewCongViecReport(w http.ResponseWriter, r *http.Request) {
	c, ok := e.loadWorkItemForReport(w, r)
	if !ok {
		return
	}
	opt, err := withOverrides(e.workItemDefaults(r, c), optParam(r, "title"), optParam(r, "department"), optParam(r, "signer"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	subject, body, _ := e.renderWorkItemReport(c, opt)
	to, cc := e.savedRecipients(r, c)
	writeJSON(w, 200, map[string]string{"subject": subject, "html": body,
		"title": opt.Title, "department": opt.Department, "signer": opt.Signer,
		"to": to, "cc": cc})
}

var emailRe = regexp.MustCompile(`^[^@\s;,<>"]+@[^@\s;,<>"]+\.[^@\s;,<>"]+$`)

// parseEmailList accepts addresses separated by ";", "," or whitespace and
// returns them ";"-joined (what Outlook's Send an email action expects).
func parseEmailList(s string) (string, error) {
	var out []string
	seen := map[string]bool{}
	for _, a := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == ',' || r == ' ' || r == '\n' || r == '\t' || r == '\r' }) {
		if !emailRe.MatchString(a) {
			return "", fmt.Errorf("dia chi email khong hop le: %s", a)
		}
		if k := strings.ToLower(a); !seen[k] {
			seen[k] = true
			out = append(out, a)
		}
	}
	if len(out) > 50 {
		return "", fmt.Errorf("toi da 50 dia chi")
	}
	return strings.Join(out, ";"), nil
}

// SendCongViecReport emails row {id}'s own daily report. Body: {to, cc}.
func (e *Env) SendCongViecReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		To         string  `json:"to"`
		CC         string  `json:"cc"`
		Title      *string `json:"title"`
		Department *string `json:"department"`
		Signer     *string `json:"signer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, "du lieu khong hop le")
		return
	}
	to, err := parseEmailList(in.To)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if to == "" {
		writeErr(w, 400, "chua nhap nguoi nhan (To)")
		return
	}
	cc, err := parseEmailList(in.CC)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c, ok := e.loadWorkItemForReport(w, r)
	if !ok {
		return
	}
	opt, err := withOverrides(e.workItemDefaults(r, c), in.Title, in.Department, in.Signer)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	subject, body, d := e.renderWorkItemReport(c, opt)

	// Save the PDF next to the daily reports (SharePoint-synced) first — the
	// email links to it; no PDF, no email.
	pdfPath, err := report.GenerateWorkItemPDF(c, d, e.UploadsDir, e.ReportsDir, opt)
	if err != nil {
		writeErr(w, 500, "khong tao duoc PDF: "+err.Error())
		return
	}

	logTarget := fmt.Sprintf("CongViec #%d %s -> %s", c.Id, c.ThietBi, to)
	if cc != "" {
		logTarget += " (cc " + cc + ")"
	}
	if err := emailer.SendWorkItemReport(e.EmailFlowWorkItemURL, to, cc, subject, d, body); err != nil {
		report.LogEmail(e.DB, d, logTarget, "congviec", "FAILED", err.Error())
		writeErr(w, 502, err.Error())
		return
	}
	report.LogEmail(e.DB, d, logTarget, "congviec", "OK", "")
	e.rememberRecipients(r, c, to, cc)
	writeJSON(w, 200, map[string]string{"ok": "true", "subject": subject, "pdf": pdfPath})
}
