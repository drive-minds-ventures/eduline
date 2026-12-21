package crm

import (
	"context"
	"net/http"
	"slices"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func (m *Module) recordChat(ctx context.Context, r *http.Request, write bool) (recordInfo, string, error) {
	et, id, err := etID(r)
	if err != nil {
		return recordInfo{}, "", err
	}
	record, err := m.recordStudentRef(ctx, et, id)
	if err != nil {
		return recordInfo{}, "", err
	}
	if write && !record.canEdit {
		return recordInfo{}, "", errCantEdit
	}
	student, err := m.studentByContact(ctx, record.contactID)
	if err != nil {
		return recordInfo{}, "", err
	}
	if student == nil || m.chat == nil {
		return recordInfo{}, "", httpx.ErrNotFound
	}
	program, err := m.recordProgram(ctx, student.ID, record)
	if err != nil {
		return recordInfo{}, "", err
	}
	if write {
		conv, err := m.chat.ConversationFor(ctx, student.ID, program)
		return record, conv, err
	}
	var conv string
	err = m.d.DB.QueryRow(ctx, `select c.id from app.conversations c join app.students st on st.account_id = c.student_id
		where c.student_id = $1 and c.program = coalesce(nullif($2, ''), st.group_id, '')`, student.ID, program).Scan(&conv)
	if db.IsNoRows(err) {
		err = httpx.ErrNotFound
	}
	return record, conv, err
}

func (m *Module) checkRecordChat(ctx context.Context, r *http.Request, conv string, write bool) error {
	actual := actualFrom(ctx)
	var role, dashboardRole string
	var teams []string
	var bitrixID *int64
	err := m.d.DB.QueryRow(ctx, `
		select s.role, s.dashboard_role, s.teams, coalesce(s.bitrix_user_id, t.bitrix_user_id)
		from app.staff_members s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id
		where s.account_id = $1 and s.active`, actual.AccountID).Scan(&role, &dashboardRole, &teams, &bitrixID)
	if db.IsNoRows(err) {
		return httpx.ErrForbidden
	}
	if err != nil {
		return err
	}
	if role == "admin" {
		dashboardRole = string(RoleAdmin)
	}
	sameIdentity := bitrixID == nil && actual.BitrixUserID == nil ||
		bitrixID != nil && actual.BitrixUserID != nil && *bitrixID == *actual.BitrixUserID
	if role != string(actual.AppRole) || dashboardRole != string(actual.Role) || !slices.Equal(teams, actual.Teams) || !sameIdentity {
		return httpx.ErrForbidden
	}
	_, current, err := m.recordChat(ctx, r, write)
	if err != nil {
		return err
	}
	if current != conv {
		return httpx.ErrNotFound
	}
	return nil
}

func (m *Module) appAttachmentUpload(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	record, conv, err := m.recordChat(ctx, r, true)
	if err != nil {
		return err
	}
	actor := actualFrom(ctx).AccountID
	if err := m.routeRecordChat(ctx, conv, actor, record); err != nil {
		return err
	}
	if err := m.chat.RecordUpload(w, r, conv, actor, func(ctx context.Context) error {
		return m.checkRecordChat(ctx, r, conv, true)
	}); err != nil {
		return err
	}
	et, id, _ := etID(r)
	m.logAction(ctx, "app.chat.attachment", et, id, LogData{Title: record.title})
	return nil
}

func (m *Module) appAttachmentDownload(w http.ResponseWriter, r *http.Request) error {
	_, conv, err := m.recordChat(r.Context(), r, false)
	if err != nil {
		return err
	}
	return m.chat.RecordDownload(w, r, conv)
}

func (m *Module) appSocket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, conv, err := m.recordChat(ctx, r, false)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m.chat.RecordSocket(w, r, conv, actualFrom(ctx).AccountID, func(ctx context.Context) error {
		return m.checkRecordChat(ctx, r, conv, false)
	})
}

// Record authorization is checked before establishing routing for a contact-only link.
func (m *Module) routeRecordChat(ctx context.Context, conv, actor string, record recordInfo) error {
	_, err := m.d.DB.Exec(ctx, `update app.conversations set
		routing_deal_id = coalesce(routing_deal_id, nullif($4::bigint, 0)),
		consultant_id = coalesce(consultant_id,
			(select account_id from app.staff_members where bitrix_user_id = $2 and active limit 1), $3::uuid)
		where id = $1`, conv, record.ref.AssignedByID, actor, record.dealID)
	return err
}
