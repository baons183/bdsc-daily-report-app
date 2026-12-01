package report

import (
	"encoding/json"
	"fmt"
	"strings"

	"bdscdailyreport/internal/models"
)

// "Công việc đã thực hiện" / "Công việc tiếp theo" as sub-tasks grouped by
// equipment tag (models.TaskGroup), stored as JSON in DoneJson / NextJson.

// DecodeTasks reads DoneJson / NextJson; NULL, empty or malformed = none.
func DecodeTasks(s string) []models.TaskGroup {
	out := []models.TaskGroup{}
	if strings.TrimSpace(s) != "" {
		json.Unmarshal([]byte(s), &out)
	}
	if out == nil {
		out = []models.TaskGroup{}
	}
	return out
}

// FmtTaskItem is one numbered sub-task line, e.g.
// "1. Kiểm tra alignment (1h, 100%)" — hours/percent only when given.
func FmtTaskItem(n int, it models.TaskItem) string {
	var meta []string
	if it.SoGio != nil {
		meta = append(meta, FmtNum(*it.SoGio)+"h")
	}
	if it.PhanTram != nil {
		meta = append(meta, FmtNum(*it.PhanTram)+"%")
	}
	line := fmt.Sprintf("%d. %s", n, strings.TrimSpace(it.NoiDung))
	if len(meta) > 0 {
		line += " (" + strings.Join(meta, ", ") + ")"
	}
	return line
}

// TasksText prints groups as plain lines ("P-1519B:" then its numbered
// sub-tasks), followed by the free note, if any — the single-cell form used
// by the daily/weekly report tables and the app's list views.
func TasksText(groups []models.TaskGroup, note string) string {
	var lines []string
	for _, g := range groups {
		if name := strings.TrimSpace(g.Nhom); name != "" {
			lines = append(lines, name+":")
		}
		for i, it := range g.Items {
			lines = append(lines, FmtTaskItem(i+1, it))
		}
	}
	if note = strings.TrimSpace(note); note != "" {
		lines = append(lines, note)
	}
	return strings.Join(lines, "\n")
}

// HasTasks reports whether any group has at least one sub-task.
func HasTasks(groups []models.TaskGroup) bool {
	for _, g := range groups {
		if len(g.Items) > 0 {
			return true
		}
	}
	return false
}

// FillTaskTexts sets c.DoneText / c.NextText from the sub-tasks + notes.
func FillTaskTexts(c *models.CongViec) {
	c.DoneText = TasksText(c.Done, c.HomNay)
	c.NextText = TasksText(c.Next, c.NgayMai)
}
