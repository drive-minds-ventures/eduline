// Package consent is one rule: a student under 18 sends no passport or other identity document before a parent has
// agreed. A parent agrees by joining their child in the app (an active guardian link) or in front of staff, who write
// it down (app.parent_consents). modules/documents asks before it hands out an upload link; the dashboard shows who
// waits (modules/staff/consent.go).
package consent

import (
	"context"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// identity: the papers that say who a person is, by the label of their line (Go and Postgres read it the same way): a
// passport, an identity or residence card, a birth certificate. A parent's counts too.
const identity = `[Пп]асс?порт|[Pp]assport|여권|[Үү]нэмлэх|외국인등록증|신분증|[Тт]өрсний (бүртгэл|гэрчилгээ)|출생증명`

var identityRe = regexp.MustCompile(identity)

// Identity: this line is for an identity document.
func Identity(label string) bool { return identityRe.MatchString(label) }

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// State is a student's parental consent.
type State struct {
	// Needed: under 18 today. A student with no birth date isn't known to be: they are asked for it before the contract.
	Needed bool `json:"needed"`
	// Given: a parent has agreed. By: app (joined in the app) or staff (written down).
	Given bool   `json:"given"`
	By    string `json:"by"`
	// Earlier: they sent an identity document before the rule began, so they go on while staff reach the parent.
	Earlier bool `json:"earlier"`
	// Invited: an invitation to a parent is open.
	Invited    bool       `json:"invited"`
	ParentName string     `json:"parentName"`
	Relation   string     `json:"relation"`
	How        string     `json:"how"`
	Note       string     `json:"note"`
	At         *time.Time `json:"at"`
	// AskedAt: when the app last held an identity document back.
	AskedAt *time.Time `json:"askedAt"`
}

// Blocks: an identity document isn't taken now.
func (s State) Blocks() bool { return s.Needed && !s.Given && !s.Earlier }

// Of reads a student's state (the zero State for someone who isn't a student).
func Of(ctx context.Context, q querier, student string) (State, error) {
	var s State
	var byApp, byStaff bool
	err := q.QueryRow(ctx, `select coalesce(s.birth_date > current_date - interval '18 years', false),
			g.accepted is not null, c.id is not null,
			exists (select 1 from app.guardian_links i where i.student_id = s.account_id and i.status = 'invited' and i.invite_expires_at > now()),
			exists (select 1 from app.student_documents d where d.student_id = s.account_id and d.status = 'uploaded' and d.label ~ $2
				and d.uploaded_at < (select at from app.since where name = 'parent_consent')),
			coalesce(c.parent_name, g.full_name, ''), coalesce(c.relation, g.relation, ''), coalesce(c.how, ''), coalesce(c.note, ''),
			coalesce(c.recorded_at, g.accepted), w.last_at
		from app.students s
		left join app.parent_consents c on c.student_id = s.account_id and c.withdrawn_at is null
		left join app.parent_consent_waits w on w.student_id = s.account_id
		left join lateral (select coalesce(l.accepted_at, l.created_at) as accepted, l.relation, l.full_name from app.guardian_links l
			where l.student_id = s.account_id and l.status = 'active' order by l.accepted_at limit 1) g on true
		where s.account_id = $1`, student, identity).Scan(&s.Needed, &byApp, &byStaff, &s.Invited, &s.Earlier, &s.ParentName, &s.Relation,
		&s.How, &s.Note, &s.At, &s.AskedAt)
	if db.IsNoRows(err) {
		return State{}, nil
	}
	switch {
	case byStaff:
		s.Given, s.By = true, "staff"
	case byApp:
		s.Given, s.By = true, "app"
	}
	return s, err
}

// Waiting: students under 18 with no parent's agreement whose app held an identity document back, or who sent one before
// the rule began. Newest first.
const Waiting = `select s.account_id::text from app.students s
	join app.accounts a on a.id = s.account_id and a.deleted_at is null
	left join app.parent_consent_waits w on w.student_id = s.account_id
	where s.birth_date > current_date - interval '18 years'
		and not exists (select 1 from app.parent_consents c where c.student_id = s.account_id and c.withdrawn_at is null)
		and not exists (select 1 from app.guardian_links g where g.student_id = s.account_id and g.status = 'active')
		and (w.student_id is not null or exists (select 1 from app.student_documents d where d.student_id = s.account_id
			and d.status = 'uploaded' and d.deleted_at is null and d.label ~ '` + identity + `'))
	order by coalesce(w.last_at, s.created_at) desc limit 300`
