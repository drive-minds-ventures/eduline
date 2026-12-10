package chat

import (
	"context"
	"encoding/json"
	"errors"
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
	// Security decisions must use the current owner, even when the normal CRM cache is warm.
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
		case float64:
			return int64(v)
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
	for start := 0; ; {
		res, err := m.d.Bitrix.CallFull(ctx, "crm.item.list", map[string]any{
			"entityTypeId": 2,
			"filter":       map[string]any{"assignedById": owner},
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

func (m *Module) studentMessageRecipient(ctx context.Context, conv string, previous *string) (*string, error) {
	var contact, deal int64
	err := m.d.DB.QueryRow(ctx, `
		select coalesce(s.bitrix_contact_id, 0), coalesce(s.bitrix_deal_id, c.routing_deal_id, 0)
		from app.conversations c join app.students s on s.account_id = c.student_id
		where c.id = $1`, conv).Scan(&contact, &deal)
	if err != nil {
		return nil, err
	}
	if deal == 0 {
		if contact > 0 && m.d.Bitrix.Configured() {
			return nil, nil
		}
		return previous, nil
	}
	assignment, err := m.readDealAssignment(ctx, deal, contact)
	if errors.Is(err, httpx.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m.accountForBitrixOwner(ctx, assignment.AssignedID)
}
