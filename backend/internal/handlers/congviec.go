package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"bdscdailyreport/internal/db"
	"bdscdailyreport/internal/models"
	"bdscdailyreport/internal/report"
	"bdscdailyreport/internal/window"
)

func (e *Env) ListCongViec(w http.ResponseWriter, r *http.Request) {
	rh, rm := db.ReportTime(e.DB, 8, 0)
	start, end, ok := listWindow(w, r, rh, rm)
	if !ok {
		return
	}
	out, err := report.FetchCongViec(r.Context(), e.DB, start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for i := range out {
		out[i].ReportDate = window.ReportDateForEntry(out[i].NgayBaoCao, rh, rm).Format("2006-01-02")
	}
	writeJSON(w, 200, out)
}

// ListCongViecYesterday returns yesterday's Công việc rows (the window
// immediately before whatever window ListCongViec/CreateCongViec is
// currently using for "today") — read-only reference data the entry form
// pre-fills from ("Dùng cho báo cáo hôm nay"), since most days repeat the
// same work with only a few fields actually changing (Tiến độ, Hôm nay,
// Ngày mai...). The user still reviews/edits and submits as a normal new
// row — this never writes anything itself.
func (e *Env) ListCongViecYesterday(w http.ResponseWriter, r *http.Request) {
	rh, rm := db.ReportTime(e.DB, 8, 0)
	todayReportDate := window.ReportDateForEntry(time.Now(), rh, rm)
	start, end := window.ReportWindow(todayReportDate, rh, rm)
	out, err := report.FetchCongViec(r.Context(), e.DB, start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, out)
}

func (e *Env) loadAttachments(r *http.Request, congViecId int) []models.Attachment {
	rows, err := e.DB.QueryContext(r.Context(), `SELECT Id, CongViecId, FileName, FilePath, ISNULL(ContentType,''), ISNULL(MoTa,'') FROM dbo.CongViecAttachments WHERE CongViecId = ? ORDER BY Id`, congViecId)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []models.Attachment{}
	for rows.Next() {
		var a models.Attachment
		if err := rows.Scan(&a.Id, &a.CongViecId, &a.FileName, &a.FilePath, &a.ContentType, &a.MoTa); err == nil {
			out = append(out, a)
		}
	}
	return out
}

// CreateCongViec expects multipart/form-data: text fields (thietBi, dm,
// noiDung, keHoach, tienDo, homNay, ngayMai, deXuat, luuY) plus zero or more
// files under the "photos" field.
func (e *Env) CreateCongViec(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		writeErr(w, 400, "khong doc duoc du lieu form: "+err.Error())
		return
	}
	thietBi := r.FormValue("thietBi")
	if thietBi == "" {
		writeErr(w, 400, "thieu Thiet bi")
		return
	}
	tienDo := new(float64) // để trống = 0
	if v := r.FormValue("tienDo"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			tienDo = &f
		}
	}
	now := time.Now()
	if !checkNotLocked(w, r, e.DB, now) {
		return
	}
	rh, rm := db.ReportTime(e.DB, 8, 0)
	start, end := window.EntryWindow(now, rh, rm)

	tx, err := e.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()

	tt, err := nextTTLocked(r.Context(), tx, "CongViec", start, end)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	user := currentUser(r)
	createdBy := ""
	if user != nil {
		createdBy = user.EmployeeCode
	}
	trangThai := normalizeTrangThai(r.FormValue("trangThai"))
	res, err := parseResources(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	tasks, err := parseTasks(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	captions, err := parsePhotoCaptions(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var newID int64
	err = tx.QueryRowContext(r.Context(), `
INSERT INTO dbo.CongViec (TT, ThietBi, DM, NoiDung, KeHoach, TienDo, HomNay, NgayMai, DeXuat, LuuY, NgayBaoCao, CreatedBy, TrangThai, ManpowerJson, EquipmentJson, DoneJson, NextJson)
OUTPUT CAST(INSERTED.Id AS BIGINT)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tt, thietBi, r.FormValue("dm"), r.FormValue("noiDung"), r.FormValue("keHoach"), tienDo,
		r.FormValue("homNay"), r.FormValue("ngayMai"), r.FormValue("deXuat"), r.FormValue("luuY"), now, createdBy, trangThai,
		res.manpowerJSON, res.equipmentJSON, tasks.doneJSON, tasks.nextJSON).Scan(&newID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}

	// Save uploaded photos to disk and record them, still inside the same
	// transaction so a mid-upload failure rolls back the CongViec row too.
	if err := saveCongViecPhotos(r.Context(), tx, e.UploadsDir, newID, r.MultipartForm.File["photos"], captions); err != nil {
		writeErr(w, 500, err.Error())
		return
	}

	if err := tx.Commit(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}

	out := models.CongViec{
		Id: int(newID), TT: tt, ThietBi: thietBi, DM: r.FormValue("dm"), NoiDung: r.FormValue("noiDung"),
		KeHoach: r.FormValue("keHoach"), TienDo: tienDo, HomNay: r.FormValue("homNay"), NgayMai: r.FormValue("ngayMai"),
		DeXuat: r.FormValue("deXuat"), LuuY: r.FormValue("luuY"), NgayBaoCao: now, CreatedBy: createdBy, TrangThai: trangThai,
		Manpower: res.manpower, Equipment: res.equipment, Done: tasks.done, Next: tasks.next,
	}
	report.FillTaskTexts(&out)
	out.Attachments = e.loadAttachments(r, out.Id)
	writeJSON(w, 201, out)
}

func (e *Env) DeleteCongViec(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		writeErr(w, 400, "id khong hop le")
		return
	}
	var ngayBaoCao time.Time
	var createdBy string
	if err := e.DB.QueryRowContext(r.Context(), `SELECT NgayBaoCao, ISNULL(CreatedBy,'') FROM dbo.CongViec WHERE Id = ?`, id).Scan(&ngayBaoCao, &createdBy); err != nil {
		writeErr(w, 404, "khong tim thay dong nay")
		return
	}
	if !checkOwnership(w, r, createdBy) {
		return
	}
	if !checkNotLocked(w, r, e.DB, ngayBaoCao) {
		return
	}
	// delete photo files on disk (CongViecAttachments rows cascade-delete in SQL)
	dir := filepath.Join(e.UploadsDir, "congviec", strconv.Itoa(id))
	os.RemoveAll(dir)
	if _, err := e.DB.ExecContext(r.Context(), `DELETE FROM dbo.CongViec WHERE Id = ?`, id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	rh, rm := db.ReportTime(e.DB, 8, 0)
	start, end := window.EntryWindow(ngayBaoCao, rh, rm)
	if err := renumber(r.Context(), e.DB, "CongViec", start, end); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// saveCongViecPhotos writes each uploaded file to uploads/congviec/<id>/ and
// records it in CongViecAttachments, inside the given transaction — shared
// by Create (new row) and Update (appending more photos to an existing row).
// captions[i] (may be shorter than files) is the caption of files[i].
func saveCongViecPhotos(ctx context.Context, tx *sql.Tx, uploadsDir string, congViecId int64, files []*multipart.FileHeader, captions []string) error {
	if len(files) == 0 {
		return nil
	}
	dir := filepath.Join(uploadsDir, "congviec", strconv.FormatInt(congViecId, 10))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, fh := range files {
		caption := sql.NullString{}
		if i < len(captions) && captions[i] != "" {
			caption = sql.NullString{String: captions[i], Valid: true}
		}
		src, err := fh.Open()
		if err != nil {
			return err
		}
		dst, diskName, err := createUniqueFile(dir, fh.Filename)
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		src.Close()
		dst.Close()
		if copyErr != nil {
			return copyErr
		}
		relPath := filepath.ToSlash(filepath.Join("congviec", strconv.FormatInt(congViecId, 10), diskName))
		contentType := fh.Header.Get("Content-Type")
		if _, err := tx.ExecContext(ctx, `
INSERT INTO dbo.CongViecAttachments (CongViecId, FileName, FilePath, ContentType, MoTa) VALUES (?, ?, ?, ?, ?)`,
			congViecId, fh.Filename, relPath, contentType, caption); err != nil {
			return err
		}
	}
	return nil
}

// createUniqueFile creates name inside dir without ever overwriting an
// existing file: a second upload of the same name (e.g. two phones both
// sending "image.jpg", or adding the same photo again while editing) becomes
// "image (2).jpg", "image (3).jpg"... Overwriting used to leave two
// attachment rows pointing at one file, so the photo showed twice in the
// report and deleting either row would have taken the other's image with it.
func createUniqueFile(dir, name string) (*os.File, string, error) {
	name = filepath.Base(name)
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "anh.jpg"
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		candidate := name
		if i > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		f, err := os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return f, candidate, nil
		}
		if !os.IsExist(err) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("qua nhieu file trung ten %q", name)
}

// DeleteCongViecAttachment removes one photo from a Công việc row — same
// permission as editing that row (checkEditOwnership) and refused once the
// row's report is locked (Kiểm tra/Phê duyệt), like every other change to it.
// Returns the row's remaining attachments.
func (e *Env) DeleteCongViecAttachment(w http.ResponseWriter, r *http.Request) {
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
	var filePath string
	if err := e.DB.QueryRowContext(r.Context(), `SELECT FilePath FROM dbo.CongViecAttachments WHERE Id = ? AND CongViecId = ?`, attID, id).Scan(&filePath); err != nil {
		writeErr(w, 404, "khong tim thay anh nay")
		return
	}
	if _, err := e.DB.ExecContext(r.Context(), `DELETE FROM dbo.CongViecAttachments WHERE Id = ? AND CongViecId = ?`, attID, id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// Rows saved before createUniqueFile existed can share one file (same
	// name uploaded twice) — keep the file while another row still shows it.
	var stillUsed int
	e.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM dbo.CongViecAttachments WHERE FilePath = ?`, filePath).Scan(&stillUsed)
	if stillUsed == 0 {
		full := filepath.Join(e.UploadsDir, filepath.FromSlash(filePath))
		// Only ever delete inside this row's own upload folder.
		rowDir := filepath.Join(e.UploadsDir, "congviec", strconv.Itoa(id)) + string(filepath.Separator)
		if strings.HasPrefix(filepath.Clean(full), rowDir) {
			os.Remove(full)
		}
	}
	writeJSON(w, 200, e.loadAttachments(r, id))
}

// UpdateCongViec expects the same multipart/form-data shape as
// CreateCongViec. Text fields replace the existing values; any new files
// under "photos" are appended to the existing attachments (nothing is
// removed here — single photos are removed via DeleteCongViecAttachment).
func (e *Env) UpdateCongViec(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		writeErr(w, 400, "id khong hop le")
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
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		writeErr(w, 400, "khong doc duoc du lieu form: "+err.Error())
		return
	}
	thietBi := r.FormValue("thietBi")
	if thietBi == "" {
		writeErr(w, 400, "thieu Thiet bi")
		return
	}
	tienDo := new(float64) // để trống = 0
	if v := r.FormValue("tienDo"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			tienDo = &f
		}
	}

	tx, err := e.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()

	res, err := parseResources(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	tasks, err := parseTasks(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	captions, err := parsePhotoCaptions(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
UPDATE dbo.CongViec SET ThietBi=?, DM=?, NoiDung=?, KeHoach=?, TienDo=?, HomNay=?, NgayMai=?, DeXuat=?, LuuY=?, TrangThai=?
WHERE Id=?`,
		thietBi, r.FormValue("dm"), r.FormValue("noiDung"), r.FormValue("keHoach"), tienDo,
		r.FormValue("homNay"), r.FormValue("ngayMai"), r.FormValue("deXuat"), r.FormValue("luuY"), normalizeTrangThai(r.FormValue("trangThai")), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// Only when the form actually carries the Nguồn lực fields — a page
	// loaded before this feature existed must not wipe what was entered.
	if res.present {
		if _, err := tx.ExecContext(r.Context(), `UPDATE dbo.CongViec SET ManpowerJson=?, EquipmentJson=? WHERE Id=?`,
			res.manpowerJSON, res.equipmentJSON, id); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if tasks.present { // same rule for the sub-task tables
		if _, err := tx.ExecContext(r.Context(), `UPDATE dbo.CongViec SET DoneJson=?, NextJson=? WHERE Id=?`,
			tasks.doneJSON, tasks.nextJSON, id); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}

	files := []*multipart.FileHeader{}
	if r.MultipartForm != nil {
		files = r.MultipartForm.File["photos"]
	}
	if err := saveCongViecPhotos(r.Context(), tx, e.UploadsDir, int64(id), files, captions); err != nil {
		writeErr(w, 500, err.Error())
		return
	}

	if err := tx.Commit(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
