package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"bdscdailyreport/internal/models"
	"bdscdailyreport/internal/report"
)

// Nguồn lực (Manpower + Heavy equipment) of a Công việc row.

type resourcesInput struct {
	present                     bool
	manpower                    []models.ManpowerItem
	equipment                   []models.EquipmentItem
	manpowerJSON, equipmentJSON sql.NullString // NULL when the list is empty
}

// parseResources reads the "manpower" / "equipment" form fields (JSON
// arrays built by the web form), dropping blank rows and rejecting negative
// or absurd numbers. present is false when the form has neither field.
func parseResources(r *http.Request) (resourcesInput, error) {
	in := resourcesInput{manpower: []models.ManpowerItem{}, equipment: []models.EquipmentItem{}}
	if r.MultipartForm != nil {
		_, hasM := r.MultipartForm.Value["manpower"]
		_, hasE := r.MultipartForm.Value["equipment"]
		in.present = hasM || hasE
	}
	if v := strings.TrimSpace(r.FormValue("manpower")); v != "" {
		var raw []models.ManpowerItem
		if err := json.Unmarshal([]byte(v), &raw); err != nil {
			return in, fmt.Errorf("du lieu Manpower khong hop le: %v", err)
		}
		for _, m := range raw {
			m.DonVi = strings.TrimSpace(m.DonVi)
			if m.DonVi == "" && m.SoNguoi == 0 && m.SoGio == 0 {
				continue
			}
			if m.DonVi == "" {
				return in, fmt.Errorf("Manpower: thieu ten Don vi")
			}
			if m.SoNguoi < 0 || m.SoNguoi > 10000 || m.SoGio < 0 || m.SoGio > 24 {
				return in, fmt.Errorf("Manpower %s: so nguoi / so gio khong hop le (so gio tu 0 den 24)", m.DonVi)
			}
			in.manpower = append(in.manpower, m)
		}
	}
	if v := strings.TrimSpace(r.FormValue("equipment")); v != "" {
		var raw []models.EquipmentItem
		if err := json.Unmarshal([]byte(v), &raw); err != nil {
			return in, fmt.Errorf("du lieu Heavy equipment khong hop le: %v", err)
		}
		for _, e := range raw {
			e.TenThietBi = strings.TrimSpace(e.TenThietBi)
			if e.TenThietBi == "" && e.SoLuong == 0 && e.SoGio == 0 {
				continue
			}
			if e.TenThietBi == "" {
				return in, fmt.Errorf("Heavy equipment: thieu ten thiet bi")
			}
			if e.SoLuong < 0 || e.SoLuong > 1000 || e.SoGio < 0 || e.SoGio > 24 {
				return in, fmt.Errorf("Heavy equipment %s: so luong / so gio khong hop le (so gio tu 0 den 24)", e.TenThietBi)
			}
			in.equipment = append(in.equipment, e)
		}
	}
	if len(in.manpower) > 0 {
		b, _ := json.Marshal(in.manpower)
		in.manpowerJSON = sql.NullString{String: string(b), Valid: true}
	}
	if len(in.equipment) > 0 {
		b, _ := json.Marshal(in.equipment)
		in.equipmentJSON = sql.NullString{String: string(b), Valid: true}
	}
	return in, nil
}

// CongViecResourceSuggestions feeds the Đơn vị / Heavy equipment boxes'
// type-ahead: every name used in the last year (plus a few defaults), so
// people keep re-using one spelling — which is also what the planned heavy
// equipment library will be seeded from.
func (e *Env) CongViecResourceSuggestions(w http.ResponseWriter, r *http.Request) {
	rows, err := e.DB.QueryContext(r.Context(), `
SELECT ISNULL(ManpowerJson,''), ISNULL(EquipmentJson,'') FROM dbo.CongViec
WHERE (ManpowerJson IS NOT NULL OR EquipmentJson IS NOT NULL) AND NgayBaoCao >= DATEADD(YEAR, -1, GETDATE())`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	donVi := newNameSet("BSR", "PTSC")
	thietBi := newNameSet("Mobile crane", "Boom truck")
	for rows.Next() {
		var mj, ej string
		if rows.Scan(&mj, &ej) != nil {
			continue
		}
		for _, m := range report.DecodeManpower(mj) {
			donVi.add(m.DonVi)
		}
		for _, eq := range report.DecodeEquipment(ej) {
			thietBi.add(eq.TenThietBi)
		}
	}
	writeJSON(w, 200, map[string][]string{"donVi": donVi.list, "thietBiNang": thietBi.list})
}

// nameSet keeps first-seen spelling, de-duplicated case-insensitively.
type nameSet struct {
	seen map[string]bool
	list []string
}

func newNameSet(defaults ...string) *nameSet {
	s := &nameSet{seen: map[string]bool{}, list: []string{}}
	for _, d := range defaults {
		s.add(d)
	}
	return s
}

func (s *nameSet) add(name string) {
	name = strings.TrimSpace(name)
	key := strings.ToLower(name)
	if name == "" || s.seen[key] {
		return
	}
	s.seen[key] = true
	s.list = append(s.list, name)
}
