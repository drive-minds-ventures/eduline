package training

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Notifier is notifications.Module (an interface, so training doesn't import it).
type Notifier interface {
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

// What a student is told about their level. The dashboard's classes own it: a move of the student's Сургалт record
// (1038) in Bitrix24 sends nothing.
const (
	LevelFinishedTitle = "Баяр хүргэе! 🎉"
	LevelFailedTitle   = "Шалгалтын хариу гарлаа"
	ExamNextTitle      = "Түвшний шалгалт ойртлоо"
)

// notifyStudent opens the student's training. For an academy student the app first switches to that programme.
func (m *Module) notifyStudent(ctx context.Context, tx pgx.Tx, studentID, title, body string, data map[string]any) error {
	var academy bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.student_programs
		where student_id = $1 and group_id = 'academy' and status = 'active')`, studentID).Scan(&academy); err != nil {
		return err
	}
	out := map[string]any{"route": "/training"}
	if academy {
		out["group"] = "academy"
	}
	for k, v := range data {
		out[k] = v
	}
	return m.notify.NotifyTx(ctx, tx, studentID, "app", title, body, out)
}

// levelName: "1A түвшин"'s "1A", or the course title for a course with no level code. "" for no course.
func levelName(ctx context.Context, tx pgx.Tx, courseID *string) (string, error) {
	if courseID == nil {
		return "", nil
	}
	var name string
	err := tx.QueryRow(ctx, `select coalesce(nullif(level_code, ''), title) from app.courses where id = $1`, *courseID).Scan(&name)
	return name, err
}

// notifyGraded: the level exam was passed or failed. next is the level a pass opened (nil: the last one, or a
// corrected grade of an older class, which opens nothing).
func (m *Module) notifyGraded(ctx context.Context, tx pgx.Tx, studentID, courseID string, passed, canChoose bool, next *string) error {
	level, err := levelName(ctx, tx, &courseID)
	if err != nil {
		return err
	}
	if !passed {
		body := level + " түвшний шалгалтад тэнцсэнгүй."
		if canChoose {
			body += " Энэ түвшнээ давтан үзэх ангиа сонгоно уу."
		}
		return m.notifyStudent(ctx, tx, studentID, LevelFailedTitle, body, nil)
	}
	body := "Та " + level + " түвшнийг амжилттай төгслөө."
	if canChoose && next != nil {
		nextLevel, err := levelName(ctx, tx, next)
		if err != nil {
			return err
		}
		body += " Дараагийн " + nextLevel + " түвшний анги, хуваариа сонгоно уу."
	}
	return m.notifyStudent(ctx, tx, studentID, LevelFinishedTitle, body, nil)
}

// notifyExamNext tells the students whose class has only the level exam left, once per class. Call it after their
// chapter was saved. The exam is the curriculum's last step, named "… шалгалт"; a course without one is silent.
func (m *Module) notifyExamNext(ctx context.Context, tx pgx.Tx, classID, courseID string, curriculumVersion int, stepID *string, studentIDs []string) error {
	if stepID == nil || len(studentIDs) == 0 {
		return nil
	}
	var examNext bool
	if err := tx.QueryRow(ctx, `
		select exists (
			select 1 from app.curriculum_steps done
			join app.curriculum_steps last on last.course_id = done.course_id and last.curriculum_version = done.curriculum_version
			where done.id = $1 and done.course_id = $2 and done.curriculum_version = $3
			  and last.title ilike '%шалгалт%'
			  and last.step_order = (select min(n.step_order) from app.curriculum_steps n
			    where n.course_id = $2 and n.curriculum_version = $3 and n.step_order > done.step_order)
			  and last.step_order = (select max(x.step_order) from app.curriculum_steps x
			    where x.course_id = $2 and x.curriculum_version = $3)
		)`, *stepID, courseID, curriculumVersion).Scan(&examNext); err != nil || !examNext {
		return err
	}
	level, err := levelName(ctx, tx, &courseID)
	if err != nil {
		return err
	}
	// Staff may set the chapter back and forward again: the student hears it once.
	rows, err := tx.Query(ctx, `select sid::text from unnest($1::uuid[]) sid
		where not exists (select 1 from app.notifications n where n.account_id = sid and n.data->>'examClassId' = $2)
		order by sid`, studentIDs, classID)
	if err != nil {
		return err
	}
	tell, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, sid := range tell {
		if err := m.notifyStudent(ctx, tx, sid, ExamNextTitle,
			"Та "+level+" түвшний бүх бүлгээ дууслаа. Шалгалтын өдрөө багшаасаа лавлана уу.",
			map[string]any{"examClassId": classID}); err != nil {
			return err
		}
	}
	return nil
}
