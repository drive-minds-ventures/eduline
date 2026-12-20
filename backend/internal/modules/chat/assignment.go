package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type dealAssignment struct {
	ID         int64
	ContactID  int64
	AssignedID int64
}

func (m *Module) actorBitrixID(ctx context.Context, account string) (int64, error) {
	var id int64
	err := m.d.DB.QueryRow(ctx, `
		select coalesce(s.bitrix_user_id, t.bitrix_user_id, 0) from app.staff_members s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id
		where s.account_id = $1 and s.active`, account).Scan(&id)
	if db.IsNoRows(err) {
		err = httpx.ErrNotFound
	}
	return id, err
}

func (m *Module) readDealAssignment(ctx context.Context, deal, contact int64) (dealAssignment, error) {
	if deal == 0 || contact == 0 || !m.d.Bitrix.Configured() {
		return dealAssignment{}, httpx.ErrNotFound
	}
	// Security decisions use the current owner: our copy of the CRM, which Bitrix24's events keep current within
	// seconds (a dashboard change is there before Bitrix24 has it), else Bitrix24 itself, never a cached answer.
	if m.crm != nil {
		if got, ok := m.crm.CopiedDeal(ctx, deal); ok {
			if item := decodeAssignment(got); item.ID == deal && item.ContactID == contact {
				return item, nil
			}
			return dealAssignment{}, httpx.ErrNotFound
		}
	}
	var result struct{ Item map[string]any }
	if err := m.d.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": deal}, &result); err != nil {
		var apiErr *bitrix.APIError
		if errors.As(err, &apiErr) && (apiErr.Status == 404 || apiErr.Code == "NOT_FOUND") {
			return dealAssignment{}, httpx.ErrNotFound
		}
		return dealAssignment{}, err
	}
	item := decodeAssignment(result.Item)
	if item.ID != deal || item.ContactID != contact {
		return dealAssignment{}, httpx.ErrNotFound
	}
	return item, nil
}

func decodeAssignment(item map[string]any) dealAssignment {
	number := func(value any) int64 {
		switch v := value.(type) {
		case int64:
			return v
		case float64:
			return int64(v)
		case json.Number:
			n, _ := v.Int64()
			return n
		case string:
			n, _ := strconv.ParseInt(v, 10, 64)
			return n
		default:
			return 0
		}
	}
	return dealAssignment{number(item["id"]), number(item["contactId"]), number(item["assignedById"])}
}

func (m *Module) actorOwnsDeal(ctx context.Context, p auth.Principal, deal, contact int64) (dealAssignment, error) {
	assignment, err := m.readDealAssignment(ctx, deal, contact)
	if err != nil {
		return dealAssignment{}, err
	}
	if p.StaffRole == auth.RoleAdmin {
		return assignment, nil
	}
	bitrixID, err := m.actorBitrixID(ctx, p.AccountID)
	if err != nil {
		return dealAssignment{}, err
	}
	if bitrixID <= 0 || assignment.AssignedID != bitrixID {
		return dealAssignment{}, httpx.ErrNotFound
	}
	return assignment, nil
}

// assignedDeals returns IDs and matching contact IDs from all pages of the current consultant's deals.
func (m *Module) assignedDeals(ctx context.Context, account string) ([]int64, []int64, error) {
	if !m.d.Bitrix.Configured() {
		return nil, nil, nil
	}
	owner, err := m.actorBitrixID(ctx, account)
	if err != nil || owner == 0 {
		return nil, nil, err
	}
	var deals, contacts []int64
	students := [][2]int{{2, bitrix.PipelineCourse}, {2, bitrix.PipelineLanguage}, {2, bitrix.PipelineDegreeMN}, {2, bitrix.PipelineDegreeKR}}
	filter := map[string]any{"assignedById": owner}
	if m.crm != nil && m.crm.Copied(ctx, students) {
		// Students' deals from our copy, which answers every page from one query; Bitrix24 then only lists the
		// Customer Center's, which aren't copied.
		if deals, contacts, err = m.copiedDeals(ctx, owner); err != nil {
			return nil, nil, err
		}
		filter["categoryId"] = bitrix.PipelineCustomerCenter
	}
	for start := 0; ; {
		res, err := m.d.Bitrix.CallFull(ctx, "crm.item.list", map[string]any{
			"entityTypeId": 2,
			"filter":       filter,
			"select":       []string{"id", "contactId", "assignedById"},
			"start":        start,
		})
		if err != nil {
			return nil, nil, err
		}
		var page struct{ Items []map[string]any }
		if err := json.Unmarshal(res.Result, &page); err != nil {
			return nil, nil, err
		}
		for _, record := range page.Items {
			a := decodeAssignment(record)
			if a.ID > 0 && a.ContactID > 0 && a.AssignedID == owner {
				deals, contacts = append(deals, a.ID), append(contacts, a.ContactID)
			}
		}
		if res.Next == nil || *res.Next <= start {
			return deals, contacts, nil
		}
		start = *res.Next
	}
}

// copiedDeals: the owner's deals outside the Customer Center, from our copy.
func (m *Module) copiedDeals(ctx context.Context, owner int64) (deals, contacts []int64, err error) {
	page := func(start int) bitrix.Cmd {
		return bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2,
			"filter": map[string]any{"assignedById": owner, "!categoryId": bitrix.PipelineCustomerCenter},
			"select": []string{"id", "contactId", "assignedById"}, "order": map[string]string{"id": "ASC"}, "useOriginalUfNames": "Y", "start": start}}
	}
	cmds := map[string]bitrix.Cmd{"p0": page(0)}
	for {
		res, err := m.crm.Batch(ctx, cmds)
		if err != nil {
			return nil, nil, err
		}
		for k := range cmds {
			if msg := res.Errors[k]; msg != "" {
				return nil, nil, errors.New(msg)
			}
			var p struct{ Items []map[string]any }
			if err := json.Unmarshal(res.Results[k], &p); err != nil {
				return nil, nil, err
			}
			for _, record := range p.Items {
				if a := decodeAssignment(record); a.ID > 0 && a.ContactID > 0 && a.AssignedID == owner {
					deals, contacts = append(deals, a.ID), append(contacts, a.ContactID)
				}
			}
		}
		total := min(res.Totals["p0"], 5000)
		if _, first := cmds["p0"]; !first || total <= 50 {
			return deals, contacts, nil
		}
		cmds = map[string]bitrix.Cmd{}
		for start := 50; start < total; start += 50 {
			cmds[fmt.Sprintf("p%d", start)] = page(start)
		}
	}
}

func (m *Module) accountForBitrixOwner(ctx context.Context, owner int64) (*string, error) {
	if owner <= 0 {
		return nil, nil
	}
	var account string
	err := m.d.DB.QueryRow(ctx, `
		select s.account_id from app.staff_members s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id
		where s.active and s.role in ('consultant', 'admin')
		  and coalesce(s.bitrix_user_id, t.bitrix_user_id) = $1
		order by s.account_id limit 1`, owner).Scan(&account)
	if db.IsNoRows(err) || err != nil {
		if db.IsNoRows(err) {
			err = nil
		}
		return nil, err
	}
	return &account, nil
}

// actorOwnsAnyStudentDeal checks the primary deal first, then any other active student_programs deal,
// keeping conversation authorization in sync with the multi-deal inbox query in staff.go.
func (m *Module) actorOwnsAnyStudentDeal(ctx context.Context, p auth.Principal, studentID string, primaryDeal, contact int64) (dealAssignment, error) {
	if primaryDeal > 0 {
		assignment, err := m.actorOwnsDeal(ctx, p, primaryDeal, contact)
		if err == nil || !errors.Is(err, httpx.ErrNotFound) {
			return assignment, err
		}
	}
	rows, qErr := m.d.DB.Query(ctx, `
		select bitrix_deal_id from app.student_programs
		where student_id = $1 and status = 'active' and bitrix_deal_id is not null and bitrix_deal_id <> $2`,
		studentID, primaryDeal)
	if qErr != nil {
		return dealAssignment{}, qErr
	}
	var extras []int64
	for rows.Next() {
		var d int64
		if scanErr := rows.Scan(&d); scanErr != nil {
			rows.Close()
			return dealAssignment{}, scanErr
		}
		extras = append(extras, d)
	}
	rows.Close()
	if rErr := rows.Err(); rErr != nil {
		return dealAssignment{}, rErr
	}
	for _, d := range extras {
		if got, dErr := m.actorOwnsDeal(ctx, p, d, contact); dErr == nil {
			return got, nil
		} else if !errors.Is(dErr, httpx.ErrNotFound) {
			return dealAssignment{}, dErr
		}
	}
	return dealAssignment{}, httpx.ErrNotFound
}

func (m *Module) studentMessageRecipient(ctx context.Context, conv string, previous *string) (*string, error) {
	var studentID string
	var contact, deal int64
	err := m.d.DB.QueryRow(ctx, `
		select c.student_id, coalesce(s.bitrix_contact_id, 0), coalesce(s.bitrix_deal_id, c.routing_deal_id, 0)
		from app.conversations c join app.students s on s.account_id = c.student_id
		where c.id = $1`, conv).Scan(&studentID, &contact, &deal)
	if err != nil {
		return nil, err
	}
	if deal == 0 {
		err = m.d.DB.QueryRow(ctx, `
			select coalesce(bitrix_deal_id, 0) from app.student_programs
			where student_id = $1 and status = 'active' and bitrix_deal_id is not null
			order by case when group_id in ('language', 'higher') then 0 else 1 end, enrolled_at asc
			limit 1`, studentID).Scan(&deal)
		if err != nil && !db.IsNoRows(err) {
			return nil, err
		}
	}
	if deal == 0 {
		if contact > 0 && m.d.Bitrix.Configured() {
			return nil, nil
		}
		return previous, nil
	}
	assignment, err := m.readDealAssignment(ctx, deal, contact)
	if errors.Is(err, httpx.ErrNotFound) {
		rows, qErr := m.d.DB.Query(ctx, `
			select bitrix_deal_id from app.student_programs
			where student_id = $1 and status = 'active' and bitrix_deal_id is not null and bitrix_deal_id <> $2
			order by case when group_id in ('language', 'higher') then 0 else 1 end, enrolled_at asc`, studentID, deal)
		if qErr != nil {
			return nil, qErr
		}
		var extras []int64
		for rows.Next() {
			var d int64
			if scanErr := rows.Scan(&d); scanErr != nil {
				rows.Close()
				return nil, scanErr
			}
			extras = append(extras, d)
		}
		rows.Close()
		if rErr := rows.Err(); rErr != nil {
			return nil, rErr
		}
		for _, d := range extras {
			got, dErr := m.readDealAssignment(ctx, d, contact)
			if dErr == nil {
				assignment = got
				err = nil
				break
			}
			if !errors.Is(dErr, httpx.ErrNotFound) {
				return nil, dErr
			}
		}
	}
	if errors.Is(err, httpx.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m.accountForBitrixOwner(ctx, assignment.AssignedID)
}
