package crm

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Settings → Prices: dashboard admins keep app.contract_prices, the registration fee our app puts on a D2 deal at
// 4.1 (contract_fee.go). Each change is in the activity log. D2 Korea's page sets whole schools (school_prices.go); the
// routes here work on single rows.

// Robot 413's products: free, 100,000 KRW and the 300,000 KRW one (whose price the row sets).
const (
	productFree    = 973
	product100k    = 977
	productFullFee = 981
)

// PriceRow is one row of the price table as the page shows it.
type PriceRow struct {
	ID          int64     `json:"id"`
	Program     string    `json:"program"`
	ProgramName string    `json:"programName"`
	SchoolIDs   []int32   `json:"schoolIds"`
	SchoolName  string    `json:"schoolName"`
	FeeType     *int32    `json:"feeType"`
	FeeTypeName string    `json:"feeTypeName"`
	ProductID   int       `json:"productId"`
	Price       float64   `json:"price"`
	Discount    float64   `json:"discount"`
	UpdatedBy   *string   `json:"updatedBy"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// PriceTable is GET /crm/prices: the rows of one pipeline and the choices for a new row.
type PriceTable struct {
	CategoryID int        `json:"categoryId"`
	Currency   string     `json:"currency"`
	Rows       []PriceRow `json:"rows"`
	Schools    []Option   `json:"schools"`  // the first school list (C9)
	Programs   []Option   `json:"programs"` // UF_CRM_1785657202
}

func priceCategory(s string) (int, error) {
	switch s {
	case "3":
		return 3, nil
	case "5":
		return 5, nil
	case "7":
		return 7, nil
	case "9", "":
		return 9, nil
	}
	return 0, httpx.BadRequest("categoryId must be 3, 5, 7 or 9")
}

// fieldOptions: a list field's options, from the portal or, for a field pointing at a Bitrix24 list, that list.
func (m *Module) fieldOptions(ctx context.Context, p *Portal, code string) []Option {
	d := p.Fields["2"][code]
	if d == nil {
		return nil
	}
	if len(d.Items) > 0 {
		out := make([]Option, 0, len(d.Items))
		for _, it := range d.Items {
			out = append(out, Option(it))
		}
		return out
	}
	if d.IblockID != 0 {
		opts, _ := m.listOptions(ctx, d.IblockID)
		return opts
	}
	return nil
}

func optionName(opts []Option, id string) string {
	for _, o := range opts {
		if o.ID == id {
			return o.Value
		}
	}
	return ""
}

// GET /admin/v1/crm/prices?categoryId=9
func (m *Module) prices(w http.ResponseWriter, r *http.Request) error {
	cat, err := priceCategory(r.URL.Query().Get("categoryId"))
	if err != nil {
		return err
	}
	ctx := r.Context()
	p := m.portalNow(ctx, false).Portal
	out := PriceTable{CategoryID: cat, Currency: "KRW", Rows: []PriceRow{}, Programs: m.fieldOptions(ctx, p, fProgram)}
	if cat == 9 {
		out.Schools = m.fieldOptions(ctx, p, wonSlots[0].school)
	} else {
		out.Currency = "MNT"
	}
	feeTypes := m.fieldOptions(ctx, p, feeTypeField[cat])
	rows, err := m.d.DB.Query(ctx, `select id, program, school_ids, fee_type, product_id, price::float8, discount::float8,
		updated_by, updated_at from app.contract_prices where category_id = $1 order by id`, cat)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x PriceRow
		if err := rows.Scan(&x.ID, &x.Program, &x.SchoolIDs, &x.FeeType, &x.ProductID, &x.Price, &x.Discount, &x.UpdatedBy, &x.UpdatedAt); err != nil {
			return err
		}
		x.ProgramName = optionName(out.Programs, x.Program)
		if len(x.SchoolIDs) > 0 {
			x.SchoolName = optionName(out.Schools, strconv.Itoa(int(x.SchoolIDs[0])))
		}
		if x.FeeType != nil {
			x.FeeTypeName = optionName(feeTypes, strconv.Itoa(int(*x.FeeType)))
		}
		out.Rows = append(out.Rows, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

type priceIn struct {
	CategoryID int      `json:"categoryId"`
	SchoolID   string   `json:"schoolId"` // an option of the first school list
	Program    string   `json:"program"`  // an option id, or "*" for any
	Price      *float64 `json:"price"`
	Discount   *float64 `json:"discount"`
	Name       *string  `json:"name"` // Mongolia: the fee type as staff read it
}

func checkPrice(in priceIn) error {
	if in.Price != nil && (*in.Price < 0 || *in.Price > 1e10 || math.IsNaN(*in.Price)) {
		return httpx.BadRequest("price must be 0 or more")
	}
	if in.Discount != nil && (*in.Discount < 0 || *in.Discount > 100 || math.IsNaN(*in.Discount)) {
		return httpx.BadRequest("discount must be 0–100")
	}
	return nil
}

// productFor: robot 413's product for a Korea price.
func productFor(price float64) int {
	switch price {
	case 0:
		return productFree
	case 100000:
		return product100k
	}
	return productFullFee
}

// slotIDs: the school's option in each of the 5 school lists (a school has its own id in each), matched by name.
func (m *Module) slotIDs(ctx context.Context, p *Portal, first string) ([]int32, error) {
	name := strings.TrimSpace(optionName(m.fieldOptions(ctx, p, wonSlots[0].school), first))
	if name == "" {
		return nil, httpx.BadRequest("unknown school")
	}
	ids := make([]int32, 0, len(wonSlots))
	for _, s := range wonSlots {
		for _, o := range m.fieldOptions(ctx, p, s.school) {
			if strings.TrimSpace(o.Value) != name {
				continue
			}
			if id, err := strconv.ParseInt(o.ID, 10, 32); err == nil {
				ids = append(ids, int32(id))
			}
			break
		}
	}
	return ids, nil
}

// POST /admin/v1/crm/prices: a Korea school's price for a program (or any program).
func (m *Module) addPrice(w http.ResponseWriter, r *http.Request) error {
	var in priceIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := checkPrice(in); err != nil {
		return err
	}
	if in.CategoryID != 9 {
		return httpx.BadRequest("only Korea (9) prices are added; Mongolia's follow the fee types")
	}
	if in.Price == nil {
		return httpx.BadRequest("price is required")
	}
	ctx := r.Context()
	p := m.portalNow(ctx, false).Portal
	ids, err := m.slotIDs(ctx, p, in.SchoolID)
	if err != nil {
		return err
	}
	program := strings.TrimSpace(in.Program)
	if program == "" {
		program = "*"
	}
	if program != "*" && optionName(m.fieldOptions(ctx, p, fProgram), program) == "" {
		return httpx.BadRequest("unknown program")
	}
	product, err := seoulProduct(ctx, m.d.DB, *in.Price)
	if err != nil {
		return err
	}
	who := actualFrom(ctx)
	var id int64
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var taken bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.contract_prices where category_id = 9 and program = $1
			and school_ids && $2)`, program, ids).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return httpx.NewError(http.StatusConflict, "price_exists", "This school already has a price for this program.")
		}
		if err := tx.QueryRow(ctx, `insert into app.contract_prices (category_id, program, school_ids, product_id, price, updated_by)
			values (9, $1, $2, $3, $4, $5) returning id`, program, ids, product, *in.Price, who.Email).Scan(&id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "price.add", "contract_price:"+strconv.FormatInt(id, 10),
			map[string]any{"program": program, "schoolIds": ids, "price": *in.Price})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

// PATCH /admin/v1/crm/prices/{id}: the price, the discount and (Mongolia) the package's name.
func (m *Module) patchPrice(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return httpx.BadRequest("id must be a number")
	}
	var in priceIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := checkPrice(in); err != nil {
		return err
	}
	if in.Price == nil && in.Discount == nil && in.Name == nil {
		return httpx.BadRequest("nothing to change")
	}
	ctx := r.Context()
	who := actualFrom(ctx)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var cat, product int
		var price, discount float64
		var name *string
		var feeType *int32
		if err := tx.QueryRow(ctx, `select category_id, product_id, price::float8, discount::float8, name, fee_type from app.contract_prices
			where id = $1 for update`, id).Scan(&cat, &product, &price, &discount, &name, &feeType); err != nil {
			if db.IsNoRows(err) {
				return httpx.ErrNotFound
			}
			return err
		}
		before := map[string]any{"price": price, "discount": discount, "name": name}
		if in.Name != nil {
			if cat != 5 && cat != 7 {
				return httpx.BadRequest("only the fee types of Mongolia and the language course have a name")
			}
			n, err := packageName(*in.Name)
			if err != nil {
				return err
			}
			name = &n
		}
		if in.Price != nil {
			price = *in.Price
			if cat == 9 {
				if product, err = seoulProduct(ctx, tx, price); err != nil {
					return err
				}
			}
		}
		if in.Discount != nil {
			discount = *in.Discount
		}
		if feeType != nil && (price != before["price"] || discount != before["discount"]) {
			if _, err := tx.Exec(ctx, `insert into app.contract_price_changes (category_id, fee_type, price, discount) values ($1, $2, $3, $4)`,
				cat, *feeType, before["price"], before["discount"]); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update app.contract_prices set price = $2, discount = $3, product_id = $4, updated_by = $5,
			name = $6, updated_at = now() where id = $1`, id, price, discount, product, who.Email, name); err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "price.update", "contract_price:"+strconv.FormatInt(id, 10),
			map[string]any{"before": before, "after": map[string]any{"price": price, "discount": discount, "name": name}})
	})
	if err != nil {
		return err
	}
	m.portalNow(ctx, true)
	return httpx.OK(w, map[string]any{"id": id})
}

// DELETE /admin/v1/crm/prices/{id}: a Korea row (the school then costs what Settings → Rules says for a missing price).
func (m *Module) deletePrice(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return httpx.BadRequest("id must be a number")
	}
	ctx := r.Context()
	who := actualFrom(ctx)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var cat int
		var program string
		var ids []int32
		var price float64
		if err := tx.QueryRow(ctx, `delete from app.contract_prices where id = $1 returning category_id, program, school_ids, price::float8`, id).
			Scan(&cat, &program, &ids, &price); err != nil {
			if db.IsNoRows(err) {
				return httpx.ErrNotFound
			}
			return err
		}
		if cat != 9 {
			return httpx.BadRequest("Mongolia's fee types can't be removed; change the price instead")
		}
		return audit.Log(ctx, tx, who.AccountID, "price.delete", "contract_price:"+strconv.FormatInt(id, 10),
			map[string]any{"program": program, "schoolIds": ids, "price": price})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"id": id})
}
