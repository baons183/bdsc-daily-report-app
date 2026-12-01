// Package emailer notifies the finished daily report by POSTing a ready-made
// HTML summary to a Power Automate Flow webhook — the same pattern
// MaintenanceReportApp and checksheet-app already use for their own
// notification emails, so no SMTP credentials need to live in this app's
// .env. The Flow itself owns recipients/subject/body; this side only ships
// the content. The PDF is no longer attached — it lives in a
// SharePoint-synced folder and the HTML body links straight to it.
package emailer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type payload struct {
	ReportDate    string `json:"report_date"`
	EmailBodyHTML string `json:"email_body_html"`
}

// SendReportPDF POSTs the ready-to-use HTML email body (report.RenderEmailHTML,
// which already links to the report's SharePoint copy) to the Flow webhook —
// the Flow's "Send an email" action just needs its Body field set to
// email_body_html. A blank flowURL is treated as "email disabled" and
// returns nil without doing anything.
func SendReportPDF(flowURL, emailBodyHTML string, reportDate time.Time) error {
	if flowURL == "" {
		return nil
	}
	return postJSON(flowURL, payload{
		ReportDate:    reportDate.Format("02/01/2006"),
		EmailBodyHTML: emailBodyHTML,
	})
}

type approvalPayload struct {
	ReportDate    string `json:"report_date"`
	ReviewedBy    string `json:"reviewed_by"`
	EmailBodyHTML string `json:"email_body_html"`
}

// SendApprovalReminder notifies the Approvers that reportDate's report has
// just been "Kiểm tra"'d by reviewedByName and is now awaiting their
// Phê duyệt. A blank flowURL is treated as "email disabled". appURL is the
// base URL Approvers use to open the app (config.AppBaseURL) — a blank
// value just omits the link line instead of printing a dead one.
func SendApprovalReminder(flowURL string, reportDate time.Time, reviewedByName, appURL string) error {
	if flowURL == "" {
		return nil
	}
	dateStr := reportDate.Format("02/01/2006")
	linkLine := ""
	if appURL != "" {
		linkLine = fmt.Sprintf(`<p><a href="%s">Mở app để Phê duyệt / Reject</a></p>`, appURL)
	}
	body := fmt.Sprintf(
		`<div style="font-family:Arial,sans-serif;font-size:14px;color:#222;">`+
			`<p>Kính gửi Approver,</p>`+
			`<p>Báo cáo ngày <b>%s</b> đã được <b>%s</b> kiểm tra, cần Phê duyệt (chỉ cần 1 trong 2 Approver phê duyệt là đủ).</p>`+
			`%s`+
			`<p>Vui lòng đăng nhập vào app để Phê duyệt hoặc Reject nếu cần chỉnh sửa lại.</p>`+
			`</div>`,
		dateStr, reviewedByName, linkLine)
	return postJSON(flowURL, approvalPayload{ReportDate: dateStr, ReviewedBy: reviewedByName, EmailBodyHTML: body})
}

func postJSON(flowURL string, v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, flowURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("khong goi duoc Power Automate Flow: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		// Power Automate explains itself in the body (e.g. code
		// "WorkflowTriggerIsNotEnabled" = the Flow is turned off) — pass
		// that on instead of a bare status code.
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		var pa struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(detail, &pa) == nil && pa.Error.Code != "" {
			hint := ""
			if pa.Error.Code == "WorkflowTriggerIsNotEnabled" {
				hint = " (Flow dang TAT - vao Power Automate bam Turn on)"
			}
			return fmt.Errorf("Flow tra ve loi, status %d: %s%s - %s", resp.StatusCode, pa.Error.Code, hint, pa.Error.Message)
		}
		return fmt.Errorf("Flow tra ve loi, status %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	return nil
}

type workItemPayload struct {
	To            string `json:"to"`
	CC            string `json:"cc,omitempty"` // omitted when empty - an empty CC string fails Outlook's Send an email
	Subject       string `json:"subject"`
	ReportDate    string `json:"report_date"`
	EmailBodyHTML string `json:"email_body_html"`
}

// SendWorkItemReport emails one Công việc's own daily report through the
// EMAIL_FLOW_WORKITEM_URL Flow. Unlike the daily report Flow, recipients
// come from the app (to / cc: ";"-separated addresses typed in at send
// time), so the Flow's "Send an email" action must use the to, cc and
// subject fields of this payload. Unlike the other senders, a blank flowURL
// is an error here: the user explicitly asked to send and must be told.
func SendWorkItemReport(flowURL, to, cc, subject string, reportDate time.Time, emailBodyHTML string) error {
	if flowURL == "" {
		return fmt.Errorf("chua cau hinh EMAIL_FLOW_WORKITEM_URL trong .env")
	}
	return postJSON(flowURL, workItemPayload{
		To: to, CC: cc, Subject: subject,
		ReportDate:    reportDate.Format("02/01/2006"),
		EmailBodyHTML: emailBodyHTML,
	})
}
