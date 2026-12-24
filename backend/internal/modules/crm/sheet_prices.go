package crm

// The price list behind the Seoul team's payments tab (app.crm_sheet_prices) and its rules. The dashboard works the fees
// out from them (apps/admin/shared/sheetMoney.ts); the server only keeps them.

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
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

type sheetRules struct {
	Free      []float64 `json:"free"`
	Full      float64   `json:"full"`
	FullAgain float64   `json:"fullAgain"`
	Cancelled float64   `json:"cancelled"`
}

type sheetPriceList struct {
	Prices []sheetPrice `json:"prices"`
	Rules  *sheetRules  `json:"rules"` // null: the dashboard's own defaults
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
	var raw []byte
	if err := m.d.DB.QueryRow(ctx, `select value from app.crm_sheet_rules`).Scan(&raw); db.IsNoRows(err) {
		return out, nil
	} else if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out.Rules)
}

// GET /admin/v1/crm/sheet-prices
func (m *Module) sheetPrices(w http.ResponseWriter, r *http.Request) error {
	out, err := m.readSheetPrices(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func okAmount(v *float64) bool { return v == nil || (*v >= 0 && *v <= 1e9) }

// PUT /admin/v1/crm/sheet-prices  {prices, rules}: the whole list as it should be. Managers only.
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
	if u := in.Rules; u != nil {
		if len(u.Free) == 0 || len(u.Free) > 10 || !okAmount(&u.Full) || !okAmount(&u.FullAgain) || !okAmount(&u.Cancelled) {
			return bad
		}
		for i := range u.Free {
			if !okAmount(&u.Free[i]) {
				return bad
			}
		}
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
		if in.Rules != nil {
			raw, err := json.Marshal(in.Rules)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into app.crm_sheet_rules (value, updated_by) values ($1, $2::uuid)
				on conflict (id) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`, raw, by); err != nil {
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
