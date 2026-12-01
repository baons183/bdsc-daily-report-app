package handlers

import (
	"testing"

	"bdscdailyreport/internal/models"
)

func TestParseEmailList(t *testing.T) {
	got, err := parseEmailList(" a@bsr.com.vn; b@bsr.com.vn , A@bsr.com.vn\nc@x.vn ")
	if err != nil || got != "a@bsr.com.vn;b@bsr.com.vn;c@x.vn" {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := parseEmailList(""); err != nil || got != "" {
		t.Errorf("empty: %q %v", got, err)
	}
	for _, bad := range []string{"abc", "a@b", "a b@c.vn", "<a@b.vn>"} {
		if _, err := parseEmailList(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestDefaultWorkItemTitle(t *testing.T) {
	c := models.CongViec{ThietBi: " A-3403-X-01 ", NoiDung: "Thay thế Cell C\r\ndòng 2"}
	if got := defaultWorkItemTitle(c); got != "A-3403-X-01: Thay thế Cell C" {
		t.Errorf("got %q", got)
	}
	if got := defaultWorkItemTitle(models.CongViec{ThietBi: "P-1"}); got != "P-1" {
		t.Errorf("no Noi dung: got %q", got)
	}
}
