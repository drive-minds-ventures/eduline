package training

// The training centre's teachers. A teacher linked to a dashboard account runs their own classes: attendance,
// registrations, payments. One without an account is only a name on the class.

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// TeacherSetup is a teacher with what the settings page needs. AccountOK: the linked person can open the training pages.
type TeacherSetup struct {
	TrainingTeacher
	AccountID   *string `json:"accountId"`
	AccountName string  `json:"accountName"`
	AccountOK   bool    `json:"accountOk"`
	Classes     int     `json:"classes"` // classes not finished yet
}

// TeacherCandidate is a member of staff who isn't a teacher yet.
type TeacherCandidate struct {
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
	InTeam    bool   `json:"inTeam"` // already on the training centre's team
}

const teacherSetupSQL = `
	select t.id::text, t.full_name, t.status, t.account_id::text,
	       coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), ''),
	       coalesce(s.active and a.deleted_at is null and ('surgalt' = any(s.teams) or s.dashboard_role = 'admin' or s.role = 'admin'), false),
	       (select count(*) from app.course_classes cc where cc.teacher_id = t.id and cc.deleted_at is null and cc.status in ('open', 'full', 'in_progress'))
	from app.teachers t left join app.accounts a on a.id = t.account_id left join app.staff_members s on s.account_id = t.account_id
	where t.deleted_at is null`

func scanTeacher(row pgx.Row) (TeacherSetup, error) {
	var t TeacherSetup
	err := row.Scan(&t.ID, &t.FullName, &t.Status, &t.AccountID, &t.AccountName, &t.AccountOK, &t.Classes)
	return t, err
}

// GET /training/teachers/setup: every teacher, and the staff who could be one.
func (m *Module) adminTeacherSetup(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), teacherSetupSQL+` order by t.status, t.full_name`)
	if err != nil {
		return err
	}
	teachers, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (TeacherSetup, error) { return scanTeacher(r) })
	if err != nil {
		return err
	}
	rows, err = m.d.DB.Query(r.Context(), `
		select a.id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), ''), 'surgalt' = any(s.teams)
		from app.staff_members s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.active and not exists (select 1 from app.teachers t where t.account_id = a.id and t.deleted_at is null)
		order by 3 desc, 2`)
	if err != nil {
		return err
	}
	staff, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (c TeacherCandidate, err error) {
		err = r.Scan(&c.AccountID, &c.Name, &c.InTeam)
		return c, err
	})
	if err != nil {
		return err
	}
	if teachers == nil {
		teachers = []TeacherSetup{}
	}
	if staff == nil {
		staff = []TeacherCandidate{}
	}
	return httpx.OK(w, map[string]any{"teachers": teachers, "staff": staff})
}

type teacherIn struct {
	FullName  *string `json:"fullName"`
	AccountID *string `json:"accountId"` // "" takes the link away
	Status    *string `json:"status"`
}

// POST /training/teachers {fullName, accountId?}
func (m *Module) adminCreateTeacher(w http.ResponseWriter, r *http.Request) error {
	return m.saveTeacher(w, r, "")
}

// PATCH /training/teachers/{id} {fullName?, accountId?, status?}
func (m *Module) adminPatchTeacher(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	return m.saveTeacher(w, r, id)
}

func (m *Module) saveTeacher(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	var in teacherIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.FullName != nil {
		name := clipText(strings.TrimSpace(*in.FullName), 120)
		if name == "" {
			return httpx.BadRequest("fullName is required")
		}
		in.FullName = &name
	} else if id == "" {
		return httpx.BadRequest("fullName is required")
	}
	if in.Status != nil && *in.Status != "active" && *in.Status != "inactive" {
		return httpx.BadRequest("status must be active or inactive")
	}
	if in.AccountID != nil && *in.AccountID != "" {
		if _, err := uuid.Parse(*in.AccountID); err != nil {
			return httpx.BadRequest("invalid accountId")
		}
		var staff bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.staff_members where account_id = $1 and active)`, *in.AccountID).Scan(&staff); err != nil {
			return err
		}
		if !staff {
			return httpx.BadRequest("accountId is not an active member of staff")
		}
	}
	created := id == ""
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if created {
			// account_id is unique, also over teachers deleted before: such a row comes back.
			if err := tx.QueryRow(ctx, `insert into app.teachers (full_name, account_id) values ($1, nullif($2, '')::uuid)
				on conflict (account_id) do update set full_name = excluded.full_name, status = 'active', deleted_at = null where app.teachers.deleted_at is not null
				returning id::text`, *in.FullName, deref(in.AccountID)).Scan(&id); err != nil {
				if db.IsNoRows(err) {
					return httpx.NewError(http.StatusConflict, "already_teacher", "This person is already a teacher.")
				}
				return err
			}
		} else {
			tag, err := tx.Exec(ctx, `update app.teachers set full_name = coalesce($2, full_name), status = coalesce($3, status),
				account_id = case when $4::text is null then account_id else nullif($4, '')::uuid end where id = $1 and deleted_at is null`, id, in.FullName, in.Status, in.AccountID)
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				return httpx.NewError(http.StatusConflict, "already_teacher", "This person is already a teacher.")
			}
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return httpx.ErrNotFound
			}
		}
		return audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "training.teacher.save", "training:teacher:"+id, in)
	})
	if err != nil {
		return err
	}
	t, err := scanTeacher(m.d.DB.QueryRow(ctx, teacherSetupSQL+` and t.id = $1`, id))
	if err != nil {
		return err
	}
	if created {
		return httpx.JSON(w, http.StatusCreated, t)
	}
	return httpx.OK(w, t)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
