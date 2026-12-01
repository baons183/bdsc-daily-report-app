package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func parseForm(t *testing.T, fields map[string]string) (resourcesInput, error) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	mw.Close()
	r := httptest.NewRequest("POST", "/", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	return parseResources(r)
}

func TestParseResources(t *testing.T) {
	in, err := parseForm(t, map[string]string{
		"manpower":  `[{"donVi":" BSR ","soNguoi":3,"soGio":6},{"donVi":"","soNguoi":0,"soGio":0}]`,
		"equipment": `[]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !in.present || len(in.manpower) != 1 || in.manpower[0].DonVi != "BSR" || in.manpower[0].GioCong() != 18 {
		t.Errorf("unexpected manpower: %+v", in)
	}
	if in.equipmentJSON.Valid {
		t.Errorf("empty equipment list must be stored as NULL")
	}

	if _, err := parseForm(t, map[string]string{"manpower": `[{"donVi":"BSR","soNguoi":3,"soGio":30}]`}); err == nil {
		t.Errorf("30 hours should be rejected")
	}
	if _, err := parseForm(t, map[string]string{"equipment": `[{"tenThietBi":"","soLuong":1,"soGio":2}]`}); err == nil {
		t.Errorf("equipment without a name should be rejected")
	}
	in, err = parseForm(t, map[string]string{"thietBi": "x"})
	if err != nil || in.present {
		t.Errorf("a form without the Nguon luc fields must report present=false (keeps stored data), got %+v %v", in, err)
	}
}
