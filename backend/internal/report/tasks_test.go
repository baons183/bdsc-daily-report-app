package report

import (
	"testing"

	"bdscdailyreport/internal/models"
)

func TestTasksText(t *testing.T) {
	one, six, hundred, half := 1.0, 6.0, 100.0, 50.0
	groups := []models.TaskGroup{
		{Nhom: "P-1519B", Items: []models.TaskItem{
			{NoiDung: "Kiem tra alignment", SoGio: &one, PhanTram: &hundred},
			{NoiDung: "Insert blind", SoGio: &six},
		}},
		{Nhom: "", Items: []models.TaskItem{{NoiDung: "Ve sinh", PhanTram: &half}, {NoiDung: "Don dep"}}},
	}
	want := "P-1519B:\n1. Kiem tra alignment (1h, 100%)\n2. Insert blind (6h)\n1. Ve sinh (50%)\n2. Don dep\nGhi chu"
	if got := TasksText(groups, " Ghi chu "); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := TasksText(nil, "chi co ghi chu"); got != "chi co ghi chu" {
		t.Errorf("old rows keep their free text, got %q", got)
	}
	if HasTasks([]models.TaskGroup{{Nhom: "x"}}) {
		t.Errorf("a group without items is not a task")
	}
}
