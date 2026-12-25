package crm

// The price packages staff pick from: the registration fee's types (app.contract_prices, one deal field per programme)
// and the agency fee's (app.agency_prices). Admins rename them and change their prices in Settings → Prices. Bitrix24's
// list option stays the key; what staff, the contracts and the e-mails read is "name - 385,000₮" made here.

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// AgencyPriceRow is one agency-fee package as Settings → Prices shows it.
type AgencyPriceRow struct {
	OptionID     int32     `json:"optionId"`
	EntityTypeID int       `json:"entityTypeId"`
	Name         string    `json:"name"`
	Amount       int64     `json:"amount"`
	UpdatedBy    *string   `json:"updatedBy"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (m *Module) readAgencyPrices(ctx context.Context) ([]AgencyPriceRow, error) {
	rows, err := m.d.DB.Query(ctx, `select option_id, entity_type_id, name, amount, updated_by, updated_at
		from app.agency_prices order by entity_type_id desc, sort`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AgencyPriceRow])
}

// priceEnding is the amount at the end of a Bitrix24 option's name: "2 сургууль - 385,000₮".
var priceEnding = regexp.MustCompile(`\s*-\s*[\d,. ]+₮\s*$`)

// optionLabel is a package as people read it.
func optionLabel(name string, amount int64) string { return name + " - " + thousands(amount) + "₮" }

// namePackages puts our names and prices on the portal's list options, and adds the normal agency price, which Bitrix24
// keeps in another field (bitrix.OptionNormalD4).
func (m *Module) namePackages(ctx context.Context, p *Portal) error {
	rows, err := m.d.DB.Query(ctx, `select category_id, fee_type, coalesce(name, ''), round(price * (100 - discount) / 100)::bigint
		from app.contract_prices where category_id in (5, 7) and fee_type is not null`)
	if err != nil {
		return err
	}
	type pack struct {
		name   string
		amount int64
	}
	byField := map[string]map[string]pack{}
	add := func(field, id, name string, amount int64) {
		if byField[field] == nil {
			byField[field] = map[string]pack{}
		}
		byField[field][id] = pack{name, amount}
	}
	var cat, feeType int
	var name string
	var amount int64
	if _, err := pgx.ForEachRow(rows, []any{&cat, &feeType, &name, &amount}, func() error {
		add("2:"+feeTypeField[cat], strconv.Itoa(feeType), name, amount)
		return nil
	}); err != nil {
		return err
	}
	agency, err := m.readAgencyPrices(ctx)
	if err != nil {
		return err
	}
	fieldOf := map[int]string{bitrix.SPALanguage: bitrix.AgencyTypeD4, bitrix.SPADegreeMN: bitrix.AgencyTypeMN}
	for _, a := range agency {
		add(strconv.Itoa(a.EntityTypeID)+":"+fieldOf[a.EntityTypeID], strconv.Itoa(int(a.OptionID)), a.Name, a.Amount)
	}
	for key, packs := range byField {
		et, code, _ := strings.Cut(key, ":")
		def := p.Fields[et][code]
		if def == nil || len(def.Items) == 0 {
			continue
		}
		items := make([]Item, 0, len(def.Items)+1)
		if x, ok := packs[bitrix.OptionNormalD4]; ok && code == bitrix.AgencyTypeD4 {
			items = append(items, Item{ID: bitrix.OptionNormalD4, Value: optionLabel(x.name, x.amount)})
		}
		for _, it := range def.Items {
			if x, ok := packs[it.ID]; ok {
				if x.name == "" {
					x.name = priceEnding.ReplaceAllString(it.Value, "")
				}
				it.Value = optionLabel(x.name, x.amount)
			}
			if it.ID != bitrix.OptionNormalD4 {
				items = append(items, it)
			}
		}
		def.Items = items
	}
	return nil
}

func packageName(s string) (string, error) {
	s = strings.TrimSpace(priceEnding.ReplaceAllString(s, "")) // the amount is added by itself
	if s == "" || utf8.RuneCountInString(s) > 120 {
		return "", httpx.BadRequest("Нэрийг 1-120 тэмдэгтээр бичнэ үү.")
	}
	return s, nil
}

// GET /admin/v1/crm/agency-prices
func (m *Module) agencyPrices(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.readAgencyPrices(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, rows)
}

// PATCH /admin/v1/crm/agency-prices/{optionId}  {name?, amount?}: from now on. A student who has signed keeps the price
// they signed for (app.agency_price_changes).
func (m *Module) patchAgencyPrice(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "optionId"), 10, 32)
	if err != nil {
		return httpx.BadRequest("optionId must be a number")
	}
	var in struct {
		Name   *string `json:"name"`
		Amount *int64  `json:"amount"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil && in.Amount == nil {
		return httpx.BadRequest("nothing to change")
	}
	if in.Amount != nil && (*in.Amount < 0 || *in.Amount > 999999999999) {
		return httpx.BadRequest("Дүнг 0 буюу түүнээс их тоогоор бичнэ үү.")
	}
	ctx := r.Context()
	who := actualFrom(ctx)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var name string
		var amount int64
		if err := tx.QueryRow(ctx, `select name, amount from app.agency_prices where option_id = $1 for update`, id).Scan(&name, &amount); err != nil {
			if db.IsNoRows(err) {
				return httpx.ErrNotFound
			}
			return err
		}
		before := map[string]any{"name": name, "amount": amount}
		if in.Name != nil {
			if name, err = packageName(*in.Name); err != nil {
				return err
			}
		}
		if in.Amount != nil && *in.Amount != amount {
			if _, err := tx.Exec(ctx, `insert into app.agency_price_changes (option_id, amount) values ($1, $2)`, id, amount); err != nil {
				return err
			}
			amount = *in.Amount
		}
		if _, err := tx.Exec(ctx, `update app.agency_prices set name = $2, amount = $3, updated_by = $4, updated_at = now() where option_id = $1`,
			id, name, amount, who.Email); err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "agency_price.update", "agency_price:"+strconv.FormatInt(id, 10),
			map[string]any{"before": before, "after": map[string]any{"name": name, "amount": amount}})
	})
	if err != nil {
		return err
	}
	m.portalNow(ctx, true)
	return httpx.OK(w, map[string]any{"ok": true})
}
