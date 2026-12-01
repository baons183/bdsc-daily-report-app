package handlers

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestParseDirectoryText(t *testing.T) {
	got, bad := parseDirectoryText(`Bui Anh Khanh <khanhba@bsr.com.vn>; "Le Anh Tuan (MNT)" <tuanla@bsr.com.vn>;
plain@bsr.com.vn; rac rac; ;`)
	if len(got) != 3 || len(bad) != 1 {
		t.Fatalf("got %+v bad %v", got, bad)
	}
	if got[0].Name != "Bui Anh Khanh" || got[0].Email != "khanhba@bsr.com.vn" {
		t.Errorf("entry 0 = %+v", got[0])
	}
	if got[1].Name != "Le Anh Tuan (MNT)" {
		t.Errorf("quoted name = %q", got[1].Name)
	}
	if got[2].Name != "" || got[2].Email != "plain@bsr.com.vn" {
		t.Errorf("bare = %+v", got[2])
	}
}

func TestDirectoryTextFromXLSX(t *testing.T) {
	f := excelize.NewFile()
	// one Outlook list split across two cells mid-entry (Excel cell limit)
	f.SetCellValue("Sheet1", "A1", "A Nguyen <a@bsr.com.vn>; Nguyen The Hung <th")
	f.SetCellValue("Sheet1", "A2", "ehungnt@bsr.com.vn>; B Tran <b@bsr.com.vn>")
	// a "Tên | email" table row
	f.SetCellValue("Sheet1", "A3", "C Le")
	f.SetCellValue("Sheet1", "B3", "c@bsr.com.vn")
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	text, err := directoryTextFromXLSX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got, bad := parseDirectoryText(text)
	if len(bad) != 0 || len(got) != 4 {
		t.Fatalf("text %q -> %+v bad %v", text, got, bad)
	}
	if got[1].Email != "thehungnt@bsr.com.vn" || got[1].Name != "Nguyen The Hung" {
		t.Errorf("split entry = %+v", got[1])
	}
	if got[3].Name != "C Le" || got[3].Email != "c@bsr.com.vn" {
		t.Errorf("table row = %+v", got[3])
	}
}
