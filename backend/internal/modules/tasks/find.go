package tasks

import (
	"net/http"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/find"
)

// Found is a task the dashboard's search found (modules/search).
type Found struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	DueOn        *string `json:"dueOn"`
	AssigneeName string  `json:"assigneeName"`
	Student      string  `json:"student"`
	Score        float64 `json:"score"`
	at           time.Time
}

const tasksTried = 2000

// Find finds tasks by title, note, student or who has them, among the ones the person sees on the board (sees, hidesStudent).
func (m *Module) Find(r *http.Request, q string, limit int) (found []Found, more bool, err error) {
	ctx := r.Context()
	c, err := m.caller(r)
	if err != nil {
		return nil, false, err
	}
	fq := find.Parse(q)
	if fq.Empty() {
		return []Found{}, false, nil
	}
	list, err := c.read(ctx, m.d.DB, `and ($2 or t.assignee_id = $1::uuid or t.created_by = $1::uuid or t.team = any($3::text[])) order by t.created_at desc limit $4`,
		crm.IsAdmin(c.persona), append([]string{}, c.persona.Teams...), tasksTried)
	if err != nil {
		return nil, false, err
	}
	opens := map[[2]int64]bool{}
	for _, t := range list {
		s := fq.Score(find.Text(t.Title, 1), find.Text(t.Student, 0.9), find.Text(t.AssigneeName, 0.75), find.Text(t.Note, 0.75))
		if s == 0 || !c.sees(t) || m.hidesStudent(ctx, c, t, opens) {
			continue
		}
		if t.Status == "done" {
			s *= 0.9
		}
		found = append(found, Found{ID: t.ID, Title: t.Title, Status: t.Status, DueOn: t.DueOn, AssigneeName: t.AssigneeName, Student: t.Student, Score: s, at: t.CreatedAt})
	}
	found, more = find.Best(found, func(f Found) (float64, time.Time) { return f.Score, f.at }, limit)
	return found, more, nil
}
