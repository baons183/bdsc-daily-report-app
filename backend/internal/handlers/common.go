package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"bdscdailyreport/internal/auth"
	appdb "bdscdailyreport/internal/db"
	"bdscdailyreport/internal/window"
)

type Env struct {
	DB                        *sql.DB
	UploadsDir                string
	AssetDBName               string
	CBMExcelPath              string
	EmailFlowApprovalURL      string
	EmailFlowWorkItemURL      string
	AppBaseURL                string
	RSMPdfFolder              string
	ReportsDir                string
	ReportSharePointURLPrefix string
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// nextTTLocked returns the next TT (1-based sequence) for rows of `table`
// falling inside [start, end]. Must run inside a transaction: the UPDLOCK +
// HOLDLOCK hints serialize concurrent callers against the same window so two
// users saving at the same time can never be handed the same TT.
func nextTTLocked(ctx context.Context, tx *sql.Tx, table string, start, end time.Time) (int, error) {
	q := fmt.Sprintf(`SELECT COUNT(*) FROM dbo.%s WITH (UPDLOCK, HOLDLOCK) WHERE NgayBaoCao >= ? AND NgayBaoCao <= ?`, table)
	var count int
	if err := tx.QueryRowContext(ctx, q, window.SQL(start), window.SQL(end)).Scan(&count); err != nil {
		return 0, err
	}
	return count + 1, nil
}

// renumber closes gaps left by a delete: every row of `table` inside the
// window is renumbered 1..N in Id order.
func renumber(ctx context.Context, db *sql.DB, table string, start, end time.Time) error {
	q := fmt.Sprintf(`
;WITH ordered AS (
  SELECT Id, ROW_NUMBER() OVER (ORDER BY Id) AS rn
  FROM dbo.%s WHERE NgayBaoCao >= ? AND NgayBaoCao <= ?
)
UPDATE t SET TT = o.rn
FROM dbo.%s t JOIN ordered o ON t.Id = o.Id`, table, table)
	_, err := db.ExecContext(ctx, q, window.SQL(start), window.SQL(end))
	return err
}

// zeroIfNil turns a blank numeric field into 0 — every number the user can
// type (Sự cố downtime, Công việc tiến độ, KPI) is stored as 0 when left
// empty, never NULL, so reports always show a figure.
func zeroIfNil(ps ...**float64) {
	for _, p := range ps {
		if *p == nil {
			z := 0.0
			*p = &z
		}
	}
}

// normalizeTrangThai maps any "trạng thái thực hiện" value coming from the
// client to one of the 3 fixed states, falling back to "in_progress" for
// anything unrecognized (empty string included) — a freshly entered row is
// assumed to already be underway rather than not started, matching how
// people actually use these tabs (they're reporting work happening today).
// Every Create/Update for SuCo/GiamSat/CongViec/Reliability runs its input
// through this before writing, so the column never holds a value the UI
// (app.js TRANG_THAI map) wouldn't know how to label.
func normalizeTrangThai(s string) string {
	switch s {
	case "not_started", "done":
		return s
	}
	return "in_progress"
}

func currentUser(r *http.Request) *auth.Claims {
	return auth.FromContext(r.Context())
}

// checkOwnership refuses the request (writing a 403) unless the caller is
// Admin, Approver (treated as equal to Admin everywhere except the Quản
// trị tab/APIs themselves — see auth.HasRole), or the original creator of
// the row. Every delete handler must call this before touching the row.
func checkOwnership(w http.ResponseWriter, r *http.Request, createdBy string) bool {
	claims := currentUser(r)
	if claims == nil {
		writeErr(w, 401, "chua dang nhap")
		return false
	}
	if auth.HasRole(claims.Roles, "Admin") || auth.HasRole(claims.Roles, "Approver") || claims.EmployeeCode == createdBy {
		return true
	}
	writeErr(w, 403, "ban khong co quyen sua/xoa du lieu cua nguoi khac")
	return false
}

// checkEditOwnership is checkOwnership plus an allowance for the Moderator
// role, which may edit anyone's row but must never be able to delete one —
// checkOwnership (used by every Delete handler) deliberately does not grant
// Moderator that bypass. Every Update handler calls this one instead.
// (Approver already passes the Moderator check below via auth.HasRole's own
// Approver-equals-Admin-except-Admin-itself rule, so no separate check is
// needed here.)
func checkEditOwnership(w http.ResponseWriter, r *http.Request, createdBy string) bool {
	claims := currentUser(r)
	if claims == nil {
		writeErr(w, 401, "chua dang nhap")
		return false
	}
	if auth.HasRole(claims.Roles, "Admin") || auth.HasRole(claims.Roles, "Moderator") || claims.EmployeeCode == createdBy {
		return true
	}
	writeErr(w, 403, "ban khong co quyen sua du lieu cua nguoi khac")
	return false
}

// checkNotLocked refuses the request (writing a 423 Locked) unless the
// caller is Admin or Approver, or the report that entryTime's row belongs
// to (window.ReportDateForEntry) is still in "draft" status. Every
// Create/Update/Delete handler for SuCo/GiamSat/CongViec calls this — once
// a report is "reviewed" or "approved", nobody but Admin/Approver can touch
// its data anymore (an Approver rejecting is what reopens it for everyone
// else).
func checkNotLocked(w http.ResponseWriter, r *http.Request, db *sql.DB, entryTime time.Time) bool {
	claims := currentUser(r)
	if claims != nil && (auth.HasRole(claims.Roles, "Admin") || auth.HasRole(claims.Roles, "Approver")) {
		return true
	}
	rh, rm := appdb.ReportTime(db, 8, 0)
	reportDate := window.ReportDateForEntry(entryTime, rh, rm).Format("2006-01-02")
	var status string
	err := db.QueryRow(`SELECT Status FROM dbo.ReportApprovals WHERE ReportDate = ?`, reportDate).Scan(&status)
	if err == nil && (status == "reviewed" || status == "approved") {
		writeErr(w, 423, fmt.Sprintf("Báo cáo ngày %s đã được kiểm tra/phê duyệt, không thể sửa dữ liệu — liên hệ Approver để Reject nếu cần chỉnh lại.", reportDate))
		return false
	}
	return true
}
