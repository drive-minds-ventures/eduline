package crm

// Deleting students' documents some years after their service ended (3 by default). Off until an admin turns it on in
// Settings → Rules ("privacy.delete_documents"): nothing here deletes anything before that.
//
// The contracts name no period; they end when the service is done. So the years are counted from the day the student's
// last record (deal, course, D4, D2, Seoul, refund) reached an end stage, won or lost, or from their newest file when
// that is later. A student with any record still under way, a KT number in progress, or no record at all is never on
// the list.
//
// What goes: the files the student sent in the app and the files kept only here on their cards (kept.go), which are the
// passport, visa and bank papers. What stays: their information, deals, contracts (the property pledge too), invoices
// and receipts, chats, and whatever Bitrix24 itself holds.
//
// Once on, a student is on the list for a week before their files go (app.document_retention), and an admin can keep
// one. Each deleted file leaves a line in app.documents_deleted: what it was, not its name or content.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

const (
	KindDocRetention = "crm.doc_retention"
	retentionEvery   = 6 * time.Hour
	// retentionWait: how long a student is on the list before their files go.
	retentionWait = 7
	// retentionRun: students one run deletes for, so a mistake is seen before it is everyone's.
	retentionRun = 50
)

var (
	deleteDocs = orgset.Switch(orgset.Def{Key: "privacy.delete_documents", Group: "privacy",
		Label: orgset.Text{MN: "Хуучин сурагчийн бичиг баримтыг устгах", EN: "Delete former students' documents", KO: "이전 학생의 서류 삭제"},
		Hint: orgset.Text{MN: "Асаавал үйлчилгээ нь дууссанаас хойш доорх хугацаа өнгөрсөн сурагчийн бичиг баримтын файл жагсаалтад 7 хоног байгаад бүр мөсөн устна, буцаах боломжгүй. Мэдээлэл, хэлэлцээр, гэрээ, баримт үлдэнэ. Асаахаасаа өмнө Хуучин баримт хэсгээс хэний юу устахыг хараарай.",
			EN: "When on, the document files of students whose service ended longer ago than the years below are on a list for 7 days and are then deleted for good. Their information, deals, contracts and receipts stay. See who and what under Old documents before you turn it on.",
			KO: "켜면 서비스 종료 후 아래 기간이 지난 학생의 서류 파일이 7일간 목록에 표시된 뒤 영구 삭제됩니다. 정보·계약·영수증은 남습니다. 켜기 전에 오래된 서류 화면을 확인하세요."}}, false)
	keepYears = orgset.Number(orgset.Def{Key: "privacy.keep_years", Group: "privacy", Unit: "years", Min: 1, Max: 10,
		Label: orgset.Text{MN: "Бичиг баримтыг хэдэн жил хадгалах вэ", EN: "Years to keep documents", KO: "서류 보관 기간"},
		Hint: orgset.Text{MN: "Сурагчийн хамгийн сүүлийн ажил дууссан өдрөөс тоолно.",
			EN: "Counted from the day the student's last record ended.",
			KO: "학생의 마지막 업무가 끝난 날부터 계산합니다."}}, 3)
)

// Scans that are contracts, not the student's papers: they stay with the deal.
var retentionKeeps = []string{"UF_CRM_11_1792220333406", "UF_CRM_9_1787832157192"}

var retentionTypes = []int{2, spSurgalt, spD4, spD2MN, spD2KR, spRefund}

type retentionRow struct {
	ContactID  int64   `json:"contactId"`
	StudentID  *string `json:"studentId"`
	DealID     *int64  `json:"dealId"`
	Name       string  `json:"name"`
	EndedOn    string  `json:"endedOn"`
	Files      int     `json:"files"`
	ListedAt   *string `json:"listedAt"`  // on the list since; null while the deletion is off
	DeletesOn  *string `json:"deletesOn"` // null: off, or kept
	Keep       bool    `json:"keep"`
	KeepReason string  `json:"keepReason"`
}

// retentionDocs (arguments $1 file fields sent to Bitrix24 as "<et>:<field>", $2 contract scans): every file that may go.
const retentionDocs = `
	select s.bitrix_contact_id as contact, 'app' as source, d.id::text as id, d.object_key, d.label, coalesce(d.uploaded_at, d.created_at) as at
	from app.student_documents d join app.students s on s.account_id = d.student_id
	where s.bitrix_contact_id is not null and d.deleted_at is null
	union all
	select case when f.entity_type_id = 3 then f.item_id else (r.fields->>'contactId')::bigint end, 'card', f.id::text, f.object_key,
		f.entity_type_id || ':' || f.field, f.uploaded_at
	from app.crm_files f left join app.crm_records r on r.entity_type_id = f.entity_type_id and r.id = f.item_id
	where not (f.entity_type_id || ':' || f.field = any($1)) and not (f.field = any($2))
		and (f.entity_type_id = 3 or r.fields->>'contactId' ~ '^[1-9][0-9]{0,17}$')`

// dueRetention: whose files are to go today. only 0 = everyone; else just that contact.
func (m *Module) dueRetention(ctx context.Context, q rowsQuery, years int, only int64) ([]retentionRow, error) {
	sent, ended := []string{}, []string{}
	for et, codes := range rules.FilesToBitrix {
		for _, c := range codes {
			sent = append(sent, et+":"+c)
		}
	}
	for _, pipes := range m.portalNow(ctx, false).Pipelines {
		for _, s := range pipes.Stages {
			if s.Semantics == "success" || s.Semantics == "failure" {
				ended = append(ended, s.ID)
			}
		}
	}
	rows, err := q.Query(ctx, `
		with docs as (`+retentionDocs+`),
		have as (select contact, count(*)::int as files, max(at) as newest from docs where $7 = 0 or contact = $7 group by contact),
		rec as (select (r.fields->>'contactId')::bigint as contact, r.entity_type_id, r.id, r.fields->>'stageId' as stage,
				nullif(r.fields->>'movedTime', '')::timestamptz as moved
			from app.crm_records r where r.entity_type_id = any($3) and r.deleted_at is null and r.fields->>'contactId' ~ '^[1-9][0-9]{0,17}$'
				and not (r.entity_type_id = 2 and r.fields->>'categoryId' = $4)),
		done as (select contact, max(moved) as at, max(id) filter (where entity_type_id = 2) as deal from rec
			where contact in (select contact from have) group by contact
			having bool_and(stage = any($5) and moved is not null)),
		due as (select h.contact, h.files, done.deal, (greatest(done.at, h.newest) at time zone 'Asia/Ulaanbaatar')::date as ended
			from have h join done on done.contact = h.contact)
		select due.contact, s.account_id::text, due.deal,
			coalesce(nullif(trim(concat_ws(' ', s.last_name, s.first_name)), ''), nullif(trim(concat_ws(' ', c.fields->>'LAST_NAME', c.fields->>'NAME')), ''), '№' || due.contact),
			due.ended::text, due.files, to_char(l.listed_at at time zone 'Asia/Ulaanbaatar', 'YYYY-MM-DD'),
			case when not l.keep then to_char((l.listed_at + make_interval(days => $8)) at time zone 'Asia/Ulaanbaatar', 'YYYY-MM-DD') end,
			coalesce(l.keep, false), coalesce(l.keep_reason, '')
		from due
		left join app.students s on s.bitrix_contact_id = due.contact
		left join app.crm_records c on c.entity_type_id = 3 and c.id = due.contact
		left join app.document_retention l on l.contact_id = due.contact
		where due.ended + make_interval(years => $6) <= (now() at time zone 'Asia/Ulaanbaatar')::date
			and not exists (select 1 from app.kt_deals k where k.student_id = s.account_id and k.status not in ('cancelled', 'ended'))
		order by due.ended, due.contact`,
		sent, retentionKeeps, retentionTypes, strconv.Itoa(bitrix.PipelineCustomerCenter), ended, years, only, retentionWait)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (retentionRow, error) {
		var x retentionRow
		return x, r.Scan(&x.ContactID, &x.StudentID, &x.DealID, &x.Name, &x.EndedOn, &x.Files, &x.ListedAt, &x.DeletesOn, &x.Keep, &x.KeepReason)
	})
}

// retentionReady: our copy of the CRM is up to date, so a record under way can't be missed.
func (m *Module) retentionReady(ctx context.Context) bool {
	if m.d.Config.BitrixDemo {
		return true
	}
	for _, et := range append([]int{3}, retentionTypes...) {
		if m.copy == nil || !m.copy.Holds(ctx, et) {
			return false
		}
	}
	return true
}

// RunDocRetention writes the list and deletes for those who were on it a week. It does nothing while the switch is off,
// but forget the list; the week also starts again when the switch is changed.
func (m *Module) RunDocRetention(ctx context.Context) (deleted int, err error) {
	on, err := deleteDocs.Get(ctx, m.d.DB)
	if err != nil {
		return 0, err
	}
	if !on {
		_, err := m.d.DB.Exec(ctx, `delete from app.document_retention where not keep`)
		return 0, err
	}
	if !m.retentionReady(ctx) {
		return 0, errors.New("our copy of the CRM is behind")
	}
	years, err := keepYears.Get(ctx, m.d.DB)
	if err != nil {
		return 0, err
	}
	due, err := m.dueRetention(ctx, m.d.DB, int(years), 0)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, len(due))
	for i, x := range due {
		ids[i] = x.ContactID
	}
	// Whoever isn't due any more (a new deal, a record reopened) leaves the list, and waits the week again if they return.
	if _, err := m.d.DB.Exec(ctx, `delete from app.document_retention where not keep and not (contact_id = any($1))`, ids); err != nil {
		return 0, err
	}
	for _, x := range due {
		if _, err := m.d.DB.Exec(ctx, `insert into app.document_retention (contact_id, ended_on) values ($1, $2::text::date)
			on conflict (contact_id) do update set ended_on = excluded.ended_on`, x.ContactID, x.EndedOn); err != nil {
			return 0, err
		}
	}
	rows, err := m.d.DB.Query(ctx, `select contact_id from app.document_retention where not keep and listed_at <= now() - make_interval(days => $1)
			and not exists (select 1 from app.org_settings where key = 'privacy.delete_documents' and updated_at > now() - make_interval(days => $1))
		order by listed_at, contact_id limit $2`, retentionWait, retentionRun)
	if err != nil {
		return 0, err
	}
	ready, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, c := range ready {
		n, err := m.deleteDocsOf(ctx, c, int(years))
		deleted += n
		if err != nil {
			errs = append(errs, fmt.Errorf("contact %d: %w", c, err))
		}
	}
	return deleted, errors.Join(errs...)
}

// deleteDocsOf looks once more that the student is still due, then deletes: each file first, then its row with the line
// that says so, so a run that stops halfway goes on next time.
func (m *Module) deleteDocsOf(ctx context.Context, contact int64, years int) (int, error) {
	if on, err := deleteDocs.Get(ctx, m.d.DB); err != nil || !on {
		return 0, err
	}
	still, err := m.dueRetention(ctx, m.d.DB, years, contact)
	if err != nil || len(still) != 1 || still[0].Keep {
		return 0, err
	}
	x := still[0]
	sent := []string{}
	for et, codes := range rules.FilesToBitrix {
		for _, c := range codes {
			sent = append(sent, et+":"+c)
		}
	}
	type file struct {
		source, id, key, label string
		at                     time.Time
	}
	rows, err := m.d.DB.Query(ctx, `select source, id, object_key, label, at from (`+retentionDocs+`) d where contact = $3`, sent, retentionKeeps, contact)
	if err != nil {
		return 0, err
	}
	files, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (file, error) {
		var f file
		return f, r.Scan(&f.source, &f.id, &f.key, &f.label, &f.at)
	})
	if err != nil {
		return 0, err
	}
	portal, n := m.portalNow(ctx, false).Portal, 0
	for _, f := range files {
		label := f.label
		if et, code, ok := strings.Cut(f.label, ":"); f.source == "card" && ok {
			if label = "Картын файл"; portal.Fields[et][code] != nil && !strings.HasPrefix(portal.Fields[et][code].Label, "UF_CRM") {
				label = portal.Fields[et][code].Label
			}
		}
		if err := m.d.Storage.Delete(ctx, f.key); err != nil {
			return n, err
		}
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			del := `delete from app.student_documents where id::text = $1`
			if f.source == "card" {
				del = `delete from app.crm_files where id::text = $1`
			}
			tag, err := tx.Exec(ctx, del, f.id)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into app.documents_deleted (contact_id, student_id, source, label, uploaded_at, ended_on)
				values ($1, $2::text::uuid, $3, $4, $5, $6::text::date)`, contact, x.StudentID, f.source, label, f.at, x.EndedOn); err != nil {
				return err
			}
			return audit.Log(ctx, tx, "", "documents.expired", RecordTarget(3, contact), map[string]any{"label": label, "endedOn": x.EndedOn, "years": years})
		}); err != nil {
			return n, err
		}
		n++
	}
	_, err = m.d.DB.Exec(ctx, `delete from app.document_retention where contact_id = $1`, contact)
	return n, err
}

func (m *Module) registerRetention(q *jobs.Queue) {
	next := func(ctx context.Context) {
		var waiting bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null and attempts = 0)`,
			KindDocRetention).Scan(&waiting); err != nil || waiting {
			return
		}
		if err := q.EnqueueAt(ctx, KindDocRetention, struct{}{}, time.Now().Add(retentionEvery)); err != nil {
			slog.WarnContext(ctx, "crm: document retention not queued", "err", err)
		}
	}
	q.Handle(KindDocRetention, func(ctx context.Context, _ json.RawMessage) error {
		// Never retried: the next run is the retry.
		if n, err := m.RunDocRetention(ctx); err != nil || n > 0 {
			slog.InfoContext(ctx, "crm: old documents deleted", "files", n, "err", err)
		}
		next(context.WithoutCancel(ctx))
		return nil
	})
	next(context.Background())
}

/* ───────────── The admin's page ───────────── */

func retentionAdmin(ctx context.Context) error {
	if !IsAdmin(personaFrom(ctx)) || actualFrom(ctx).Role != RoleAdmin {
		return httpx.ErrForbidden
	}
	return nil
}

// GET /admin/v1/crm/document-retention → {on, years, waitDays, items, deleted, deletedCount}: who would lose which files
// today, whether the deletion is on or not, and what was deleted. Admins.
func (m *Module) retentionList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := retentionAdmin(ctx); err != nil {
		return err
	}
	return m.answerRetention(w, r)
}

func (m *Module) answerRetention(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	on, err := deleteDocs.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	years, err := keepYears.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	items, err := m.dueRetention(ctx, m.d.DB, int(years), 0)
	if err != nil {
		return err
	}
	type gone struct {
		ContactID int64  `json:"contactId"`
		Name      string `json:"name"`
		Label     string `json:"label"`
		Source    string `json:"source"`
		EndedOn   string `json:"endedOn"`
		DeletedAt string `json:"deletedAt"`
	}
	rows, err := m.d.DB.Query(ctx, `select d.contact_id, coalesce(nullif(trim(concat_ws(' ', c.fields->>'LAST_NAME', c.fields->>'NAME')), ''), '№' || d.contact_id),
			d.label, d.source, d.ended_on::text, to_char(d.deleted_at at time zone 'Asia/Ulaanbaatar', 'YYYY-MM-DD')
		from app.documents_deleted d left join app.crm_records c on c.entity_type_id = 3 and c.id = d.contact_id order by d.id desc limit 200`)
	if err != nil {
		return err
	}
	deleted, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (gone, error) {
		var g gone
		return g, r.Scan(&g.ContactID, &g.Name, &g.Label, &g.Source, &g.EndedOn, &g.DeletedAt)
	})
	if err != nil {
		return err
	}
	var count int
	if err := m.d.DB.QueryRow(ctx, `select count(*)::int from app.documents_deleted`).Scan(&count); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"on": on, "years": int(years), "waitDays": retentionWait, "ready": m.retentionReady(ctx),
		"items": items, "deleted": deleted, "deletedCount": count})
}

// PUT /admin/v1/crm/document-retention/{contactID} {keep, reason}: keep one student's files, or put them back on the list
// (the week starts again).
func (m *Module) retentionKeep(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := retentionAdmin(ctx); err != nil {
		return err
	}
	contact, err := strconv.ParseInt(chi.URLParam(r, "contactID"), 10, 64)
	if err != nil {
		return httpx.ErrNotFound
	}
	var in struct {
		Keep   bool   `json:"keep"`
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if len([]rune(in.Reason)) > 500 {
		return httpx.BadRequest("reason must have at most 500 characters")
	}
	years, err := keepYears.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	due, err := m.dueRetention(ctx, m.d.DB, int(years), contact)
	if err != nil {
		return err
	}
	if len(due) != 1 {
		return httpx.NewError(http.StatusConflict, "not_listed", "Энэ сурагч жагсаалтад алга. Хуудсаа дахин ачаална уу.")
	}
	by := actualFrom(ctx).AccountID
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.document_retention (contact_id, ended_on, keep, keep_reason, keep_by) values ($1, $2::text::date, $3, $4, $5)
			on conflict (contact_id) do update set keep = excluded.keep, keep_reason = excluded.keep_reason, keep_by = excluded.keep_by, listed_at = now()`,
			contact, due[0].EndedOn, in.Keep, in.Reason, by); err != nil {
			return err
		}
		return audit.Log(ctx, tx, by, "documents.keep", RecordTarget(3, contact), map[string]any{"keep": in.Keep, "reason": in.Reason})
	}); err != nil {
		return err
	}
	return m.answerRetention(w, r)
}
