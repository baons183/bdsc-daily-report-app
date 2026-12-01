package handlers

import "testing"

func TestParseTaskGroups(t *testing.T) {
	g, err := parseTaskGroups(`[{"nhom":" P-1 ","items":[{"noiDung":" a ","soGio":2,"phanTram":100},{"noiDung":""}]},{"nhom":"empty","items":[]}]`, "x", true)
	if err != nil || len(g) != 1 || g[0].Nhom != "P-1" || len(g[0].Items) != 1 || g[0].Items[0].NoiDung != "a" {
		t.Fatalf("got %+v %v", g, err)
	}
	g, _ = parseTaskGroups(`[{"nhom":"P","items":[{"noiDung":"a","phanTram":50}]}]`, "x", false)
	if g[0].Items[0].PhanTram != nil {
		t.Errorf("Next must not keep a percent")
	}
	for _, bad := range []string{
		`[{"nhom":"P","items":[{"noiDung":"a","phanTram":101}]}]`,
		`[{"nhom":"P","items":[{"noiDung":"a","soGio":25}]}]`,
		`[{"nhom":"P","items":[{"noiDung":"","soGio":2}]}]`,
		`not json`,
	} {
		if _, err := parseTaskGroups(bad, "x", true); err == nil {
			t.Errorf("%s should be rejected", bad)
		}
	}
}
