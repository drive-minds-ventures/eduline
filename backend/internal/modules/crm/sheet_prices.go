package crm

// The universities' exam fees behind the Seoul team's payments tab (app.crm_sheet_prices), with what our own fee is
// worked out from: the contract's prices and settings (seoul_fee.go), so the sheet and the contract say the same
// (apps/admin/shared/sheetMoney.ts). The list's own service fees are only shown beside a missing contract price.

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type sheetPrice struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	NameKo      string   `json:"nameKo"`
	ExamUG      *float64 `json:"examUg"`
	ExamGrad    *float64 `json:"examGrad"`
	ServiceUG   *float64 `json:"serviceUg"`
	ServiceGrad *float64 `json:"serviceGrad"`
}

type sheetPriceList struct {
	Prices []sheetPrice `json:"prices"`
}

// contractPrice is a row of app.contract_prices as the sheet needs it.
type contractPrice struct {
	ID        int64   `json:"id"`
	Program   string  `json:"program"`
	SchoolIDs []int32 `json:"schoolIds"`
	Price     float64 `json:"price"`
}

func (m *Module) readSheetPrices(ctx context.Context) (sheetPriceList, error) {
	out := sheetPriceList{}
	rows, err := m.d.DB.Query(ctx, `select school_key, name, name_ko, exam_ug::float8, exam_grad::float8, service_ug::float8, service_grad::float8
		from app.crm_sheet_prices order by name_ko, name`)
	if err != nil {
		return out, err
	}
	if out.Prices, err = pgx.CollectRows(rows, pgx.RowToStructByPos[sheetPrice]); err != nil {
		return out, err
	}
	return out, nil
}

// GET /admin/v1/crm/sheet-prices
func (m *Module) sheetPrices(w http.ResponseWriter, r *http.Request) error {
	out, err := m.readSheetPrices(r.Context())
	if err != nil {
		return err
	}
	rules, err := priceRules(r.Context(), m.d.DB, 9)
	if err != nil {
		return err
	}
	fees := make([]contractPrice, len(rules))
	for i, x := range rules {
		fees[i] = contractPrice{ID: x.ID, Program: x.Program, SchoolIDs: x.SchoolIDs, Price: x.Price}
	}
	set, err := loadSeoulRules(r.Context(), m.d.DB)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"prices": out.Prices, "fees": fees, "rules": set})
}

func okAmount(v *float64) bool { return v == nil || (*v >= 0 && *v <= 1e9) }

// PUT /admin/v1/crm/sheet-prices  {prices}: the whole list as it should be. Managers only.
func (m *Module) putSheetPrices(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !EditsAll(personaFrom(ctx)) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "Only a manager can change the price list.")
	}
	var in sheetPriceList
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	bad := httpx.NewError(http.StatusBadRequest, "bad_value", "Check the prices: each university once, and no amount below zero.")
	seen := map[string]bool{}
	for _, p := range in.Prices {
		if p.Key == "" || len(p.Key) > 300 || len(p.Name) > 300 || len(p.NameKo) > 300 || seen[p.Key] ||
			!okAmount(p.ExamUG) || !okAmount(p.ExamGrad) || !okAmount(p.ServiceUG) || !okAmount(p.ServiceGrad) {
			return bad
		}
		seen[p.Key] = true
	}
	before, err := m.readSheetPrices(ctx)
	if err != nil {
		return err
	}
	by := actualFrom(ctx).AccountID
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from app.crm_sheet_prices`); err != nil {
			return err
		}
		for _, p := range in.Prices {
			if _, err := tx.Exec(ctx, `insert into app.crm_sheet_prices (school_key, name, name_ko, exam_ug, exam_grad, service_ug, service_grad, updated_by)
				values ($1, $2, $3, $4, $5, $6, $7, $8::uuid)`, p.Key, p.Name, p.NameKo, p.ExamUG, p.ExamGrad, p.ServiceUG, p.ServiceGrad, by); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, by, "sheet_prices.update", "crm", map[string]any{"before": before, "after": in})
	})
	if err != nil {
		return err
	}
	return m.sheetPrices(w, r)
}
