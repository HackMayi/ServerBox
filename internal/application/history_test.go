package application

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHistoryValidationAndMissing(t *testing.T) {
	a := operationTestApp(t)
	h := a.operations().history
	r := HistoryRule{ID: operationID(), Target: OperationTarget{SessionID: "offline", ServerID: "server", Port: 22}, IntervalSeconds: 30, RetentionDays: 7, Enabled: true}
	if err := validateHistoryRule(r); err != nil {
		t.Fatal(err)
	}
	invalid := r
	invalid.IntervalSeconds = 1
	if err := validateHistoryRule(invalid); err == nil {
		t.Fatal("invalid interval accepted")
	}
	h.rules = []HistoryRule{r}
	h.sample = func(context.Context, string) (map[string]any, error) { return nil, context.DeadlineExceeded }
	now := time.Now()
	h.collect(context.Background(), r, now)
	page, err := a.ReadHistory(r.ID, 0, 100)
	if err != nil || len(page.Points) != 1 || page.Points[0].Missing == "" || page.Points[0].MemoryTotal != 0 {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err = a.ReadHistory(r.ID, 0, 501); err == nil {
		t.Fatal("unbounded query")
	}
}
func TestHistoryRotationAndPagination(t *testing.T) {
	a := operationTestApp(t)
	h := a.operations().history
	now := time.Now()
	r := HistoryRule{ID: operationID(), Target: OperationTarget{SessionID: "x", ServerID: "x", Port: 22}, IntervalSeconds: 60, RetentionDays: 7}
	h.rules = []HistoryRule{r}
	old := now.AddDate(0, 0, -8)
	if err := a.save(historyFile(old), []HistoryPoint{{RuleID: r.ID, At: old.UnixMilli()}}); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	for i := 0; i < 6; i++ {
		if err := h.appendLocked(HistoryPoint{RuleID: r.ID, At: now.Add(-time.Duration(i) * time.Second).UnixMilli(), Missing: "offline"}, now); err != nil {
			t.Fatal(err)
		}
	}
	h.mu.Unlock()
	if _, err := os.Stat(a.dir + string(os.PathSeparator) + historyFile(old)); !os.IsNotExist(err) {
		t.Fatal("old history retained")
	}
	page, err := a.ReadHistory(r.ID, 0, 2)
	if err != nil || len(page.Points) != 2 || !page.HasMore {
		t.Fatalf("%+v %v", page, err)
	}
	next, err := a.ReadHistory(r.ID, page.Before, 2)
	if err != nil || len(next.Points) != 2 || next.Points[0].At >= page.Before {
		t.Fatalf("%+v %v", next, err)
	}
}
func TestHistoryDiskSizeBound(t *testing.T) {
	a := operationTestApp(t)
	h := a.operations().history
	now := time.Now()
	r := HistoryRule{ID: operationID(), RetentionDays: 90}
	h.rules = []HistoryRule{r}
	rows := make([]HistoryPoint, historyDayRows)
	for i := range rows {
		rows[i] = HistoryPoint{RuleID: r.ID, At: now.UnixMilli(), Missing: strings.Repeat("x", 160)}
	}
	if err := a.save(historyFile(now), rows[:900]); err != nil {
		t.Fatal(err)
	}
	if err := h.appendLocked(HistoryPoint{RuleID: r.ID, At: now.UnixMilli()}, now); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(a.dir + string(os.PathSeparator) + historyFile(now))
	if err != nil || info.Size() > historyDayLimit {
		t.Fatalf("size bound %v %v", info, err)
	}
}
