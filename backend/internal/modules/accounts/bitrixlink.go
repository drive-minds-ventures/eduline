package accounts

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// Ported from the former Supabase edge function `bitrix-link`.
// Find the contact by phone, then email; create one if none. Then reuse the open deal in the group's
// pipeline or create one at its first stage. Never moves a stage (stage moves fire robots).
// TODO(Myangaa): per the task list, create contact+deal only *after a package is picked*; today it runs on profile save.

type LinkResult struct {
	Status    string `json:"status"` // matched | created | skipped | error
	ContactID int64  `json:"contactId,omitempty"`
	DealID    int64  `json:"dealId,omitempty"`
}

func (m *Module) LinkBitrix(ctx context.Context, accountID string) (LinkResult, error) {
	return m.LinkBitrixGroup(ctx, accountID, "")
}

func (m *Module) LinkBitrixGroup(ctx context.Context, accountID, targetGroup string) (LinkResult, error) {
	var (
		email, phone, groupID              *string
		first, last, applyFrom, prevStatus string
		contactID                          *int64
	)
	err := m.d.DB.QueryRow(ctx, `
		select a.email, a.phone, s.first_name, s.last_name, s.group_id, s.apply_from, s.bitrix_contact_id, s.bitrix_status
		from app.accounts a join app.students s on s.account_id = a.id where a.id = $1`, accountID).
		Scan(&email, &phone, &first, &last, &groupID, &applyFrom, &contactID, &prevStatus)
	if err != nil {
		return LinkResult{}, err
	}
	group := strings.TrimSpace(targetGroup)
	if group == "" {
		group = deref(groupID)
	}

	bx := m.d.Bitrix
	if !bx.WriteEnabled() {
		_, err := m.d.DB.Exec(ctx, `update app.students set bitrix_status = 'skipped' where account_id = $1 and bitrix_contact_id is null`, accountID)
		return LinkResult{Status: "skipped"}, err
	}

	res, err := m.link(ctx, bx, linkInput{email: deref(email), phone: deref(phone), first: first, last: last,
		group: group, applyFrom: applyFrom, contactID: contactID, prevStatus: prevStatus})
	if err != nil {
		slog.ErrorContext(ctx, "bitrix link", "account", accountID, "group", group, "err", err)
		_, _ = m.d.DB.Exec(ctx, `update app.students set bitrix_status = 'error', bitrix_error = left($2, 500) where account_id = $1`,
			accountID, err.Error())
		return LinkResult{Status: "error"}, err
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var dummy int
		if err := tx.QueryRow(ctx, `select 1 from app.students where account_id = $1 for update`, accountID).Scan(&dummy); err != nil {
			return err
		}
		var spStatus string
		spErr := tx.QueryRow(ctx, `select status from app.student_programs where student_id = $1 and group_id = $2`, accountID, group).Scan(&spStatus)
		if spErr != nil && !db.IsNoRows(spErr) {
			return spErr
		}
		// If the program was withdrawn while the remote Bitrix call was in flight, record only the contact link.
		if spErr == nil && spStatus != "active" {
			_, err := tx.Exec(ctx, `
				update app.students set bitrix_contact_id = $2, bitrix_status = $3,
				  bitrix_error = null, bitrix_linked_at = now() where account_id = $1`,
				accountID, res.ContactID, res.Status)
			return err
		}
		if spErr == nil {
			if _, err := tx.Exec(ctx, `
				update app.student_programs set bitrix_deal_id = $3, updated_at = now()
				where student_id = $1 and group_id = $2`, accountID, group, res.DealID); err != nil {
				return err
			}
		}
		var primaryGroup *string
		var primaryDeal *int64
		rows, err := tx.Query(ctx, `
			select group_id, bitrix_deal_id from app.student_programs
			where student_id = $1 and status = 'active'
			order by case when group_id in ('language', 'higher') then 0 else 1 end, enrolled_at asc`, accountID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var g string
			var d *int64
			if err := rows.Scan(&g, &d); err != nil {
				rows.Close()
				return err
			}
			if primaryGroup == nil {
				gCopy := g
				primaryGroup = &gCopy
			}
			if primaryDeal == nil && d != nil {
				primaryDeal = d
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if primaryDeal == nil {
			dealID := res.DealID
			primaryDeal = &dealID
		}
		_, err = tx.Exec(ctx, `
			update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3,
			  group_id = coalesce($5, group_id), bitrix_status = $4,
			  bitrix_error = null, bitrix_linked_at = now() where account_id = $1`,
			accountID, res.ContactID, primaryDeal, res.Status, primaryGroup)
		return err
	})
	return res, err
}

type linkInput struct {
	email, phone, first, last, group, applyFrom, prevStatus string
	contactID                                               *int64
}

func (m *Module) link(ctx context.Context, bx *bitrix.Client, in linkInput) (LinkResult, error) {
	res := LinkResult{Status: "matched"}
	if in.prevStatus == "created" {
		res.Status = "created"
	}
	if in.contactID != nil {
		res.ContactID = *in.contactID
	} else {
		var err error
		res.Status = "matched"
		if in.phone != "" {
			res.ContactID, err = findContact(ctx, bx, "PHONE", phoneVariants(in.phone))
		}
		if err == nil && res.ContactID == 0 && in.email != "" {
			res.ContactID, err = findContact(ctx, bx, "EMAIL", []string{in.email})
		}
		if err != nil {
			return res, err
		}
	}
	if res.ContactID == 0 {
		fields := map[string]any{
			"NAME":               firstNonEmpty(in.first, in.email, "Eduline app"),
			"OPENED":             "Y",
			"SOURCE_DESCRIPTION": "Eduline student app",
		}
		if in.last != "" {
			fields["LAST_NAME"] = in.last
		}
		if in.phone != "" {
			fields["PHONE"] = []map[string]string{{"VALUE": in.phone, "VALUE_TYPE": "MOBILE"}}
		}
		if in.email != "" {
			fields["EMAIL"] = []map[string]string{{"VALUE": in.email, "VALUE_TYPE": "HOME"}}
		}
		var id json64
		if err := bx.Call(ctx, "crm.contact.add", map[string]any{"fields": fields}, &id); err != nil {
			return res, err
		}
		res.ContactID, res.Status = int64(id), "created"
	}

	category := bitrix.DealPipeline(in.group, in.applyFrom)
	var open []struct {
		ID string `json:"ID"`
	}
	if err := bx.Call(ctx, "crm.deal.list", map[string]any{
		"filter": map[string]any{"CONTACT_ID": res.ContactID, "CATEGORY_ID": category, "CLOSED": "N"},
		"select": []string{"ID"},
		"order":  map[string]string{"ID": "DESC"},
	}, &open); err != nil {
		return res, err
	}
	if len(open) > 0 {
		res.DealID, _ = strconv.ParseInt(open[0].ID, 10, 64)
		return res, nil
	}
	name := strings.TrimSpace(in.last + " " + in.first)
	var deal json64
	err := bx.Call(ctx, "crm.deal.add", map[string]any{"fields": map[string]any{
		"TITLE":              "Апп бүртгэл: " + firstNonEmpty(name, in.email),
		"CATEGORY_ID":        category,
		"CONTACT_ID":         res.ContactID,
		"SOURCE_DESCRIPTION": "Eduline student app",
		"COMMENTS":           "Eduline оюутны аппаас бүртгүүлсэн.",
	}}, &deal)
	res.DealID = int64(deal)
	return res, err
}

func findContact(ctx context.Context, bx *bitrix.Client, typ string, values []string) (int64, error) {
	// Bitrix returns [] when nothing matches and {"CONTACT":[ids]} otherwise.
	var raw json.RawMessage
	if err := bx.Call(ctx, "crm.duplicate.findbycomm", map[string]any{"entity_type": "CONTACT", "type": typ, "values": values}, &raw); err != nil {
		return 0, err
	}
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		return 0, nil
	}
	var obj struct{ CONTACT []json64 }
	if err := json.Unmarshal(raw, &obj); err != nil {
		return 0, err
	}
	var best int64
	for _, v := range obj.CONTACT {
		id := int64(v)
		// Several matches: oldest (lowest id); staff confirm the link.
		if id > 0 && (best == 0 || id < best) {
			best = id
		}
	}
	return best, nil
}

// "+97699112233" → international and local forms, since staff type either.
func phoneVariants(phone string) []string {
	local := strings.TrimPrefix(strings.TrimPrefix(phone, "+976"), "+82")
	out := []string{phone, local}
	if strings.HasPrefix(phone, "+82") {
		out = append(out, "0"+local)
	}
	return out
}

// json64 decodes Bitrix ids that arrive as either 123 or "123".
type json64 int64

func (j *json64) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	*j = json64(n)
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
