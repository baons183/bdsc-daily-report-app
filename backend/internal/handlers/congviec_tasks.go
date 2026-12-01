package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bdscdailyreport/internal/models"
)

// Sub-tasks ("Công việc đã thực hiện" / "tiếp theo" grouped by equipment)
// and photo captions of a Công việc row.

type tasksInput struct {
	present            bool
	done, next         []models.TaskGroup
	doneJSON, nextJSON sql.NullString // NULL when there is no sub-task
}

// parseTaskGroups validates one "done" / "next" JSON field: trims text,
// drops empty sub-tasks and groups left with none, checks hours (0-24) and
// percent (0-100, Done only — withPercent false clears it).
func parseTaskGroups(raw, label string, withPercent bool) ([]models.TaskGroup, error) {
	out := []models.TaskGroup{}
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	var groups []models.TaskGroup
	if err := json.Unmarshal([]byte(raw), &groups); err != nil {
		return out, fmt.Errorf("du lieu %s khong hop le: %v", label, err)
	}
	if len(groups) > 50 {
		return out, fmt.Errorf("%s: toi da 50 nhom", label)
	}
	for _, g := range groups {
		g.Nhom = strings.TrimSpace(g.Nhom)
		if len([]rune(g.Nhom)) > 200 {
			return out, fmt.Errorf("%s: ten nhom qua dai", label)
		}
		items := []models.TaskItem{}
		for _, it := range g.Items {
			it.NoiDung = strings.TrimSpace(it.NoiDung)
			if !withPercent {
				it.PhanTram = nil
			}
			if it.NoiDung == "" && it.SoGio == nil && it.PhanTram == nil {
				continue
			}
			if it.NoiDung == "" {
				return out, fmt.Errorf("%s %s: co dong chua nhap noi dung cong viec", label, g.Nhom)
			}
			if len([]rune(it.NoiDung)) > 1000 {
				return out, fmt.Errorf("%s: noi dung cong viec qua dai", label)
			}
			if it.SoGio != nil && (*it.SoGio < 0 || *it.SoGio > 24) {
				return out, fmt.Errorf("%s \"%s\": thoi luong phai tu 0 den 24 gio", label, it.NoiDung)
			}
			if it.PhanTram != nil && (*it.PhanTram < 0 || *it.PhanTram > 100) {
				return out, fmt.Errorf("%s \"%s\": %% hoan thanh phai tu 0 den 100", label, it.NoiDung)
			}
			items = append(items, it)
		}
		if len(items) > 200 {
			return out, fmt.Errorf("%s: qua nhieu cong viec trong 1 nhom", label)
		}
		if len(items) == 0 {
			continue
		}
		g.Items = items
		out = append(out, g)
	}
	return out, nil
}

// parseTasks reads the "done" / "next" form fields. present is false when
// the form has neither (a page loaded before this feature existed), so an
// update then leaves the stored sub-tasks alone.
func parseTasks(r *http.Request) (tasksInput, error) {
	var in tasksInput
	if r.MultipartForm != nil {
		_, hasD := r.MultipartForm.Value["done"]
		_, hasN := r.MultipartForm.Value["next"]
		in.present = hasD || hasN
	}
	var err error
	if in.done, err = parseTaskGroups(r.FormValue("done"), "Cong viec da thuc hien", true); err != nil {
		return in, err
	}
	if in.next, err = parseTaskGroups(r.FormValue("next"), "Cong viec tiep theo", false); err != nil {
		return in, err
	}
	if len(in.done) > 0 {
		b, _ := json.Marshal(in.done)
		in.doneJSON = sql.NullString{String: string(b), Valid: true}
	}
	if len(in.next) > 0 {
		b, _ := json.Marshal(in.next)
		in.nextJSON = sql.NullString{String: string(b), Valid: true}
	}
	return in, nil
}

const maxCaptionLen = 500

func cleanCaption(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > maxCaptionLen {
		return "", fmt.Errorf("mo ta anh qua dai (toi da %d ky tu)", maxCaptionLen)
	}
	return s, nil
}

// parsePhotoCaptions reads "photoCaptions": a JSON array of strings, in the
// same order as the uploaded "photos" files.
func parsePhotoCaptions(r *http.Request) ([]string, error) {
	raw := strings.TrimSpace(r.FormValue("photoCaptions"))
	if raw == "" {
		return nil, nil
	}
	var caps []string
	if err := json.Unmarshal([]byte(raw), &caps); err != nil {
		return nil, fmt.Errorf("mo ta anh khong hop le: %v", err)
	}
	for i := range caps {
		c, err := cleanCaption(caps[i])
		if err != nil {
			return nil, err
		}
		caps[i] = c
	}
	return caps, nil
}

// UpdateCongViecAttachmentCaption sets one photo's caption. Body: {moTa}.
// Same permission/lock rules as deleting that photo.
func (e *Env) UpdateCongViecAttachmentCaption(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, 400, "id khong hop le")
		return
	}
	attID, err := strconv.Atoi(r.PathValue("attId"))
	if err != nil {
		writeErr(w, 400, "id anh khong hop le")
		return
	}
	var in struct {
		MoTa string `json:"moTa"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, "du lieu khong hop le")
		return
	}
	caption, err := cleanCaption(in.MoTa)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var createdBy string
	var ngayBaoCao time.Time
	if err := e.DB.QueryRowContext(r.Context(), `SELECT ISNULL(CreatedBy,''), NgayBaoCao FROM dbo.CongViec WHERE Id = ?`, id).Scan(&createdBy, &ngayBaoCao); err != nil {
		writeErr(w, 404, "khong tim thay dong nay")
		return
	}
	if !checkEditOwnership(w, r, createdBy) {
		return
	}
	if !checkNotLocked(w, r, e.DB, ngayBaoCao) {
		return
	}
	val := sql.NullString{String: caption, Valid: caption != ""}
	res, err := e.DB.ExecContext(r.Context(), `UPDATE dbo.CongViecAttachments SET MoTa = ? WHERE Id = ? AND CongViecId = ?`, val, attID, id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, 404, "khong tim thay anh nay")
		return
	}
	writeJSON(w, 200, e.loadAttachments(r, id))
}
