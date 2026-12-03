package audit

import "github.com/slashobserve/slashobserve/internal/db/dbsqlc"

func weigh(batch []dbsqlc.InsertAuditEventParams) int {
	total := 0
	for _, row := range batch {
		total += weightOf(row)
	}
	return total
}

func (f *folds) openCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.open)
}
