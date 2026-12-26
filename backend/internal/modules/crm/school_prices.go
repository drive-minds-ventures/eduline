package crm

// Settings → Prices → D2 Korea, the school list: one line per school, and a press puts it on one of three packages
// (app.price_packages) for its undergraduate or graduate programmes. What a contract charges still comes from
// app.contract_prices by ruleFor (seoul_fee.go); this file shows that same answer for every school and writes the rows
// a press asks for. Contracts already made keep their amount: nothing here touches a deal.

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// PricePackage is one of the three prices a school can have.
type PricePackage struct {
	ID        string    `json:"id"`   // free, low, full
	Name      *string   `json:"name"` // null: the dashboard's own word
	Amount    float64   `json:"amount"`
	UpdatedBy *string   `json:"updatedBy"`
	UpdatedAt time.Time `json:"updatedAt"`
	ProductID int       `json:"-"`
}

// SchoolProgram is a programme a contract can be for. An empty id: no programme chosen on the deal.
type SchoolProgram struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Degree string `json:"degree"` // bachelor, college, master, doctor, "" for one we can't place
	Level  string `json:"level"`  // ug, grad, ""
}

// SchoolPart is what a contract charges when the school is chosen in these places (1 to 5).
type SchoolPart struct {
	Choices []int   `json:"choices"`
	Price   float64 `json:"price"`
	Set     bool    `json:"set"`
}

// SchoolLine is what a contract charges for one programme of a school. Set is false when no row gives a price and the
// "missing price" setting decides. Parts is filled only when the answer depends on where the school was chosen.
type SchoolLine struct {
	Program string       `json:"program"`
	Price   float64      `json:"price"`
	Set     bool         `json:"set"`
	Parts   []SchoolPart `json:"parts"`
}

// SchoolPriceRow is one school.
type SchoolPriceRow struct {
	Key       string       `json:"key"`
	Name      string       `json:"name"`
	Other     bool         `json:"other"`  // "Бусад": a school that isn't in the list, its name typed
	Listed    bool         `json:"listed"` // a student can choose it in Bitrix24 now
	Lines     []SchoolLine `json:"lines"`  // one per programme, in the order of programs
	SheetUG   *float64     `json:"sheetUg"`
	SheetGrad *float64     `json:"sheetGrad"`
	UpdatedBy *string      `json:"updatedBy"`
	UpdatedAt *time.Time   `json:"updatedAt"`
}

// PriceEdit is one press, for the "last changes" list and its undo.
type PriceEdit struct {
	ID       int64         `json:"id"`
	What     PriceEditWhat `json:"what"`
	By       string        `json:"by"`
	At       time.Time     `json:"at"`
	UndoneBy *string       `json:"undoneBy"`
	CanUndo  bool          `json:"canUndo"`
}

// PriceEditWhat says what a press did. Level or Program is empty when it was about the package itself.
type PriceEditWhat struct {
	Package string   `json:"package"` // free, low, full, none
	Amount  float64  `json:"amount"`
	Was     *float64 `json:"was,omitempty"` // the package's amount before, when that is what changed
	Level   string   `json:"level,omitempty"`
	Program string   `json:"program,omitempty"`
	Schools []string `json:"schools"`
}

// SchoolPriceTable is GET /crm/school-prices.
type SchoolPriceTable struct {
	Packages []PricePackage   `json:"packages"`
	Programs []SchoolProgram  `json:"programs"`
	Schools  []SchoolPriceRow `json:"schools"`
	Missing  float64          `json:"missing"` // what a contract charges for a school with no price
	Edits    []PriceEdit      `json:"edits"`
}

/* ───────────── what there is ───────────── */

var degreeWords = []struct {
	degree string
	re     *regexp.Regexp
}{
	{"master", regexp.MustCompile(`(?i)магистр|master|석사`)}, {"doctor", regexp.MustCompile(`(?i)доктор|doctor|phd|박사`)},
	{"college", regexp.MustCompile(`(?i)коллеж|college|전문`)}, {"bachelor", regexp.MustCompile(`(?i)бакалавр|bachelor|학사`)},
}

func schoolProgram(id, name string) SchoolProgram {
	n, _ := strconv.Atoi(id)
	out := SchoolProgram{ID: id, Name: name, Degree: programDegree[n]}
	for _, w := range degreeWords {
		if out.Degree == "" && w.re.MatchString(name) {
			out.Degree = w.degree
		}
	}
	switch out.Degree {
	case "bachelor", "college":
		out.Level = "ug"
	case "master", "doctor":
		out.Level = "grad"
	}
	return out
}

// schoolPrograms: the programmes staff can choose; when their list couldn't be read, those we know of and have a price
// for. A deal with no programme is the last one.
func schoolPrograms(opts []Option, rules []priceRule) []SchoolProgram {
	var out []SchoolProgram
	add := func(id, name string) {
		if id != "" && id != "*" && !slices.ContainsFunc(out, func(x SchoolProgram) bool { return x.ID == id }) {
			out = append(out, schoolProgram(id, name))
		}
	}
	for _, o := range opts {
		add(o.ID, strings.TrimSpace(o.Value))
	}
	if len(opts) == 0 { // the list couldn't be read: the programmes we know it has
		for id := range programDegree {
			add(strconv.Itoa(id), "")
		}
		for _, r := range rules {
			add(r.Program, "")
		}
	}
	at := func(x SchoolProgram) int { n, _ := strconv.Atoi(x.ID); return n }
	slices.SortStableFunc(out, func(a, b SchoolProgram) int { return at(a) - at(b) })
	return append(out, SchoolProgram{})
}

// priceSchool is one school: every option Bitrix24's five lists have for it, and those its price rows hold.
type priceSchool struct {
	ids   []int32
	live  [len(wonSlots)][]int32 // the options a student can choose now, by list
	keys  []string               // its names, letters and digits only (schoolText)
	name  string
	other bool
}

func (s *priceSchool) key() string { return strconv.Itoa(int(slices.Min(s.ids))) }
func (s *priceSchool) listed() bool {
	return slices.ContainsFunc(s.live[:], func(l []int32) bool { return len(l) > 0 })
}

func overlap[T comparable](a, b []T) bool {
	return slices.ContainsFunc(a, func(x T) bool { return slices.Contains(b, x) })
}

// priceSchools puts together what belongs to one school: the options in one price row, the options with one name, and
// the options Сургуулийн мэдээлэл keeps for it. So a school is one line however the lists spell it.
func priceSchools(rules []priceRule, lists [len(wonSlots)][]Option, infos []*schoolinfo.Info) []*priceSchool {
	other := &priceSchool{other: true}
	all := []*priceSchool{other}
	add := func(x *priceSchool) {
		if overlap(x.ids, other.ids) {
			x.keys = nil // a price row of "Бусад" stays on its line whatever else it names
		}
		for i := 0; i < len(all); i++ {
			y := all[i]
			if !overlap(x.ids, y.ids) && !overlap(x.keys, y.keys) {
				continue
			}
			x.ids, x.keys = append(x.ids, y.ids...), append(x.keys, y.keys...)
			x.other = x.other || y.other
			for n := range y.live {
				x.live[n] = append(x.live[n], y.live[n]...)
			}
			if y.name != "" {
				x.name = y.name
			}
			if y.other {
				other = x
			}
			all = slices.Delete(all, i, i+1)
			i--
		}
		all = append(all, x)
	}
	for _, id := range otherSchool {
		n, _ := strconv.ParseInt(id, 10, 32)
		other.ids = append(other.ids, int32(n))
	}
	for _, r := range rules {
		if len(r.SchoolIDs) > 0 {
			add(&priceSchool{ids: slices.Clone(r.SchoolIDs)})
		}
	}
	for n, list := range lists {
		for _, o := range list {
			id, err := strconv.ParseInt(o.ID, 10, 32)
			if err != nil || (n == 1 && o.ID == noSecondSchool) {
				continue
			}
			x := &priceSchool{ids: []int32{int32(id)}}
			x.live[n] = []int32{int32(id)}
			if o.ID == otherSchool[n] || isOtherOption(o.Value) {
				x.ids = append(x.ids, other.ids...)
			} else {
				x.name, x.keys = strings.TrimSpace(o.Value), []string{schoolText(o.Value)}
			}
			add(x)
		}
	}
	for _, i := range infos {
		x := &priceSchool{name: i.Name, keys: []string{schoolText(i.Name)}}
		for _, id := range i.BitrixIDs {
			// Only what a list or a price row has: its option in D4's list is of no use here
			if slices.ContainsFunc(all, func(y *priceSchool) bool { return slices.Contains(y.ids, int32(id)) }) { //nolint:gosec // G115: list elements fit
				x.ids = append(x.ids, int32(id)) //nolint:gosec // G115: as above
			}
		}
		if len(x.ids) > 0 && !overlap(x.ids, other.ids) {
			add(x)
		}
	}
	for _, s := range all {
		slices.Sort(s.ids)
		s.ids = slices.Compact(s.ids)
	}
	return all
}

// lineFor is what a contract charges for a school and a programme, by the contract's own lookup.
func (s *priceSchool) lineFor(rules []priceRule, program string, missing float64) SchoolLine {
	line := SchoolLine{Program: program, Parts: []SchoolPart{}}
	ask := func(choice int, ids []int32) {
		for _, id := range ids {
			price, set := missing, false
			if r, _ := ruleFor(rules, id, program); r != nil {
				price, set = r.Price, true
			}
			i := slices.IndexFunc(line.Parts, func(p SchoolPart) bool { return p.Price == price && p.Set == set })
			if i < 0 {
				i, line.Parts = len(line.Parts), append(line.Parts, SchoolPart{Choices: []int{}, Price: price, Set: set})
			}
			if choice > 0 && !slices.Contains(line.Parts[i].Choices, choice) {
				line.Parts[i].Choices = append(line.Parts[i].Choices, choice)
			}
		}
	}
	for n, ids := range s.live {
		ask(n+1, ids)
	}
	if !s.listed() { // the lists are gone or couldn't be read: by what its rows hold
		ask(0, s.ids)
	}
	line.Price, line.Set = line.Parts[0].Price, line.Parts[0].Set
	if len(line.Parts) == 1 {
		line.Parts = line.Parts[:0]
	}
	return line
}

/* ───────────── reading ───────────── */

func readPackages(ctx context.Context, q rowsQuerier) ([]PricePackage, error) {
	rows, err := q.Query(ctx, `select id, name, amount::float8, updated_by, updated_at, product_id from app.price_packages order by position`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PricePackage])
}

func packageOf(packs []PricePackage, id string) *PricePackage {
	if i := slices.IndexFunc(packs, func(p PricePackage) bool { return p.ID == id }); i >= 0 {
		return &packs[i]
	}
	return nil
}

// seoulProduct is the Bitrix24 product for a price: its package's, else the one of that kind.
func seoulProduct(ctx context.Context, q rowsQuerier, price float64) (int, error) {
	packs, err := readPackages(ctx, q)
	if err != nil {
		return 0, err
	}
	for _, p := range packs {
		if p.Amount == price {
			return p.ProductID, nil
		}
	}
	return productFor(price), nil
}

// storedPrice is a whole row of app.contract_prices, as an edit keeps it.
type storedPrice struct {
	ID        int64     `json:"id"`
	Program   string    `json:"program"`
	SchoolIDs []int32   `json:"schoolIds"`
	ProductID int       `json:"productId"`
	Price     float64   `json:"price"`
	Discount  float64   `json:"discount"`
	UpdatedBy *string   `json:"updatedBy"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (a storedPrice) same(b storedPrice) bool {
	return a.ID == b.ID && a.Program == b.Program && a.ProductID == b.ProductID && a.Price == b.Price && a.Discount == b.Discount && slices.Equal(a.SchoolIDs, b.SchoolIDs)
}

func storedPrices(ctx context.Context, q rowsQuerier) ([]storedPrice, error) {
	rows, err := q.Query(ctx, `select id, program, school_ids, product_id, price::float8, discount::float8, updated_by, updated_at
		from app.contract_prices where category_id = 9 order by program = '*', id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[storedPrice])
}

func asRules(rows []storedPrice) []priceRule {
	out := make([]priceRule, len(rows))
	for i, r := range rows {
		out[i] = priceRule{ID: r.ID, Program: r.Program, SchoolIDs: r.SchoolIDs, ProductID: r.ProductID, Price: r.Price, Discount: r.Discount}
	}
	return out
}

// schoolLists are Bitrix24's lists as we have them, read before a change is saved.
type schoolLists struct {
	slots    [len(wonSlots)][]Option
	programs []Option
	infos    []*schoolinfo.Info
}

func (m *Module) readSchoolLists(ctx context.Context) (schoolLists, error) {
	p := m.portalNow(ctx, false).Portal
	out := schoolLists{programs: m.fieldOptions(ctx, p, fProgram)}
	for n, s := range wonSlots {
		out.slots[n] = m.fieldOptions(ctx, p, s.school)
	}
	var err error
	out.infos, err = schoolinfo.Load(ctx, m.d.DB)
	return out, err
}

func (m *Module) schoolPriceTable(ctx context.Context, lists schoolLists) (SchoolPriceTable, error) {
	out := SchoolPriceTable{}
	var err error
	if out.Packages, err = readPackages(ctx, m.d.DB); err != nil {
		return out, err
	}
	stored, err := storedPrices(ctx, m.d.DB)
	if err != nil {
		return out, err
	}
	set, err := loadSeoulRules(ctx, m.d.DB)
	if err != nil {
		return out, err
	}
	sheet, err := m.readSheetPrices(ctx)
	if err != nil {
		return out, err
	}
	rules := asRules(stored)
	out.Missing, out.Programs = set.Missing, schoolPrograms(lists.programs, rules)
	for _, s := range priceSchools(rules, lists.slots, lists.infos) {
		row := SchoolPriceRow{Key: s.key(), Name: s.name, Other: s.other, Listed: s.listed()}
		if row.Name == "" && !s.other {
			row.Name = "#" + row.Key
		}
		for _, p := range out.Programs {
			row.Lines = append(row.Lines, s.lineFor(rules, p.ID, set.Missing))
		}
		for _, x := range sheet.Prices {
			if slices.Contains(s.keys, x.Key) {
				row.SheetUG, row.SheetGrad = x.ServiceUG, x.ServiceGrad
			}
		}
		for _, r := range stored {
			if r.UpdatedBy != nil && overlap(r.SchoolIDs, s.ids) && (row.UpdatedAt == nil || r.UpdatedAt.After(*row.UpdatedAt)) {
				row.UpdatedBy, row.UpdatedAt = r.UpdatedBy, &r.UpdatedAt
			}
		}
		out.Schools = append(out.Schools, row)
	}
	col := collate.New(language.Und, collate.IgnoreCase)
	slices.SortStableFunc(out.Schools, func(a, b SchoolPriceRow) int {
		if a.Other != b.Other { // "Бусад" last
			if a.Other {
				return 1
			}
			return -1
		}
		return col.CompareString(a.Name, b.Name)
	})
	out.Edits, err = m.priceEdits(ctx)
	return out, err
}

func (m *Module) priceEdits(ctx context.Context) ([]PriceEdit, error) {
	rows, err := m.d.DB.Query(ctx, `select id, what, made_by, made_at, undone_by, undone_at is null and before is not null
		from app.contract_price_edits order by id desc limit 20`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PriceEdit])
}

// GET /admin/v1/crm/school-prices
func (m *Module) schoolPrices(w http.ResponseWriter, r *http.Request) error {
	lists, err := m.readSchoolLists(r.Context())
	if err != nil {
		return err
	}
	out, err := m.schoolPriceTable(r.Context(), lists)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

/* ───────────── a press ───────────── */

type schoolPriceIn struct {
	Schools []string `json:"schools"` // their keys
	Level   string   `json:"level"`   // ug, grad or all
	Program string   `json:"program"` // instead of a level: one programme
	Package string   `json:"package"` // free, low, full, or none to take the price off
}

// pricedAt: every programme asked for already charges exactly this, wherever the school is chosen.
func (s *priceSchool) pricedAt(rules []priceRule, programs []string, pack *PricePackage) bool {
	return !slices.ContainsFunc(programs, func(p string) bool {
		l := s.lineFor(rules, p, -1)
		return len(l.Parts) > 0 || l.Set != (pack != nil) || pack != nil && l.Price != pack.Amount
	})
}

// newRows are a school's price rows after a press: rows are its own now, targets the programmes pressed. A row for "any
// programme" goes on standing for the programmes nobody pressed, and becomes the only row again once all agree.
func (s *priceSchool) newRows(rows []storedPrice, programs []SchoolProgram, targets []string, all bool, pack *PricePackage) (keep []storedPrice, add []storedPrice) {
	row := func(program string, price float64, product int) storedPrice {
		return storedPrice{Program: program, SchoolIDs: s.ids, Price: price, ProductID: product}
	}
	placed := func(program string) bool { // a programme of one of the two columns
		return slices.ContainsFunc(programs, func(p SchoolProgram) bool { return p.ID == program && p.Level != "" })
	}
	if all {
		for _, r := range rows {
			if r.Program != "*" && !placed(r.Program) {
				keep = append(keep, r)
			}
		}
		if pack != nil {
			add = append(add, row("*", pack.Amount, pack.ProductID))
		}
		return keep, add
	}
	general := false
	for _, r := range rows {
		general = general || r.Program == "*"
		if !slices.Contains(targets, r.Program) {
			keep = append(keep, r)
		}
	}
	if pack == nil {
		if general { // the others keep their price without the "any programme" row
			rest := keep
			keep = nil
			for _, r := range rest {
				if r.Program != "*" {
					keep = append(keep, r)
					continue
				}
				for _, p := range programs {
					if p.ID != "" && !slices.Contains(targets, p.ID) && !slices.ContainsFunc(rest, func(x storedPrice) bool { return x.Program == p.ID && overlap(x.SchoolIDs, r.SchoolIDs) }) {
						add = append(add, storedPrice{Program: p.ID, SchoolIDs: r.SchoolIDs, Price: r.Price, ProductID: r.ProductID})
					}
				}
			}
		}
		return keep, add
	}
	for _, p := range targets {
		add = append(add, row(p, pack.Amount, pack.ProductID))
	}
	if general {
		after := asRules(append(slices.Clone(add), keep...))
		var known []string
		for _, p := range programs {
			if p.ID != "" {
				known = append(known, p.ID)
			}
		}
		if s.pricedAt(after, known, pack) {
			return nil, []storedPrice{row("*", pack.Amount, pack.ProductID)}
		}
	}
	return keep, add
}

// PUT /admin/v1/crm/school-prices  {schools, level | program, package}: puts the schools on a package, at once and for
// contracts made from now on. The answer is the table as it is after, with the edit's id for undo.
func (m *Module) putSchoolPrices(w http.ResponseWriter, r *http.Request) error {
	var in schoolPriceIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Schools) == 0 || len(in.Schools) > 2000 {
		return httpx.BadRequest("schools: 1 to 2000 of them")
	}
	if (in.Program == "") == (in.Level == "") || !slices.Contains([]string{"", "ug", "grad", "all"}, in.Level) {
		return httpx.BadRequest("one of level (ug, grad, all) and program")
	}
	if !slices.Contains([]string{"free", "low", "full", "none"}, in.Package) {
		return httpx.BadRequest("package: free, low, full or none")
	}
	ctx := r.Context()
	lists, err := m.readSchoolLists(ctx)
	if err != nil {
		return err
	}
	who := actualFrom(ctx)
	var edit int64
	var changed int
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockPrices(ctx, tx); err != nil {
			return err
		}
		packs, err := readPackages(ctx, tx)
		if err != nil {
			return err
		}
		pack := packageOf(packs, in.Package)
		stored, err := storedPrices(ctx, tx)
		if err != nil {
			return err
		}
		rules := asRules(stored)
		programs := schoolPrograms(lists.programs, rules)
		var targets []string
		for _, p := range programs {
			if p.ID != "" && (p.ID == in.Program || in.Program == "" && p.Level != "" && (in.Level == "all" || p.Level == in.Level)) {
				targets = append(targets, p.ID)
			}
		}
		if len(targets) == 0 {
			return httpx.BadRequest("unknown program")
		}
		schools := priceSchools(rules, lists.slots, lists.infos)
		what := PriceEditWhat{Package: in.Package, Level: in.Level, Program: in.Program, Schools: []string{}}
		if pack != nil {
			what.Amount = pack.Amount
		}
		var ids []int32
		before, after := []storedPrice{}, []storedPrice{}
		for _, key := range slices.Compact(slices.Sorted(slices.Values(in.Schools))) {
			i := slices.IndexFunc(schools, func(s *priceSchool) bool { return s.key() == key })
			if i < 0 {
				return httpx.NewError(http.StatusConflict, "schools_changed", "The list of schools has changed. Load the page again.")
			}
			s := schools[i]
			check := targets
			if in.Level == "all" {
				check = append(slices.Clone(targets), "") // both columns: a contract with no programme too
			}
			if s.pricedAt(rules, check, pack) {
				continue
			}
			var own []storedPrice
			for _, x := range stored {
				if overlap(x.SchoolIDs, s.ids) {
					own = append(own, x)
				}
			}
			keep, add := s.newRows(own, programs, targets, in.Level == "all", pack)
			for _, x := range own {
				if slices.ContainsFunc(keep, func(k storedPrice) bool { return k.ID == x.ID }) {
					continue
				}
				if _, err := tx.Exec(ctx, `delete from app.contract_prices where id = $1`, x.ID); err != nil {
					return err
				}
			}
			for _, x := range add {
				x.UpdatedBy = &who.Email
				if err := tx.QueryRow(ctx, `insert into app.contract_prices (category_id, program, school_ids, product_id, price, updated_by)
					values (9, $1, $2, $3, $4, $5) returning id, updated_at`, x.Program, x.SchoolIDs, x.ProductID, x.Price, who.Email).Scan(&x.ID, &x.UpdatedAt); err != nil {
					return err
				}
				keep = append(keep, x)
			}
			before, after, ids = append(before, own...), append(after, keep...), append(ids, s.ids...)
			name := s.name
			if name == "" && !s.other {
				name = "#" + s.key()
			}
			what.Schools = append(what.Schools, name)
		}
		if changed = len(what.Schools); changed == 0 {
			return nil
		}
		if edit, err = keepPriceEdit(ctx, tx, who.Email, what, ids, before, after); err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "price.set", "contract_price_edit:"+strconv.FormatInt(edit, 10),
			map[string]any{"what": what, "before": before, "after": after})
	})
	if err != nil {
		return err
	}
	return m.answerSchoolPrices(ctx, w, lists, edit, changed)
}

// answerSchoolPrices: the table after a change; edit is the change to undo, 0 when there was nothing to change.
func (m *Module) answerSchoolPrices(ctx context.Context, w http.ResponseWriter, lists schoolLists, edit int64, changed int) error {
	table, err := m.schoolPriceTable(ctx, lists)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"edit": edit, "changed": changed, "table": table})
}

// lockPrices: one change of the price list at a time. Contracts go on reading it.
func lockPrices(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `lock table app.contract_prices in share row exclusive mode`)
	return err
}

func keepPriceEdit(ctx context.Context, tx pgx.Tx, by string, what PriceEditWhat, ids []int32, before, after []storedPrice) (int64, error) {
	if ids == nil {
		ids = []int32{}
	}
	var was, is any
	if before != nil {
		b, err := json.Marshal(before)
		if err != nil {
			return 0, err
		}
		a, err := json.Marshal(after)
		if err != nil {
			return 0, err
		}
		was, is = b, a
	}
	var id int64
	err := tx.QueryRow(ctx, `insert into app.contract_price_edits (what, school_ids, before, after, made_by) values ($1, $2, $3, $4, $5) returning id`,
		what, ids, was, is, by).Scan(&id)
	return id, err
}

// POST /admin/v1/crm/school-prices/edits/{id}/undo: the schools' rows as they were before that press. Refused when
// somebody has changed one of them since.
func (m *Module) undoSchoolPrices(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return httpx.BadRequest("id must be a number")
	}
	ctx := r.Context()
	who := actualFrom(ctx)
	changed := 0
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockPrices(ctx, tx); err != nil {
			return err
		}
		var what PriceEditWhat
		var ids []int32
		var before, after []storedPrice
		var undone bool
		if err := tx.QueryRow(ctx, `select what, school_ids, before, after, undone_at is not null from app.contract_price_edits
			where id = $1 and before is not null for update`, id).Scan(&what, &ids, &before, &after, &undone); err != nil {
			if db.IsNoRows(err) {
				return httpx.ErrNotFound
			}
			return err
		}
		stored, err := storedPrices(ctx, tx)
		if err != nil {
			return err
		}
		now := slices.DeleteFunc(stored, func(x storedPrice) bool { return !overlap(x.SchoolIDs, ids) })
		if undone || len(now) != len(after) || slices.ContainsFunc(after, func(a storedPrice) bool {
			return !slices.ContainsFunc(now, a.same)
		}) {
			return httpx.NewError(http.StatusConflict, "changed_since", "One of these schools has been changed since. Set its price again instead.")
		}
		for _, x := range now {
			if _, err := tx.Exec(ctx, `delete from app.contract_prices where id = $1`, x.ID); err != nil {
				return err
			}
		}
		for _, x := range before {
			if _, err := tx.Exec(ctx, `insert into app.contract_prices (id, category_id, program, school_ids, product_id, price, discount, updated_by, updated_at)
				values ($1, 9, $2, $3, $4, $5, $6, $7, $8)`, x.ID, x.Program, x.SchoolIDs, x.ProductID, x.Price, x.Discount, x.UpdatedBy, x.UpdatedAt); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update app.contract_price_edits set undone_by = $2, undone_at = now() where id = $1`, id, who.Email); err != nil {
			return err
		}
		changed = len(what.Schools)
		return audit.Log(ctx, tx, who.AccountID, "price.undo", "contract_price_edit:"+strconv.FormatInt(id, 10), map[string]any{"what": what})
	})
	if err != nil {
		return err
	}
	lists, err := m.readSchoolLists(ctx)
	if err != nil {
		return err
	}
	return m.answerSchoolPrices(ctx, w, lists, 0, changed)
}

/* ───────────── the packages themselves ───────────── */

// PATCH /admin/v1/crm/price-packages/{id}  {name?, amount?}: every school on the package goes to the new amount, for
// contracts made from now on. Free stays 0. An empty name brings the dashboard's own word back.
func (m *Module) patchPricePackage(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name   *string  `json:"name"`
		Amount *float64 `json:"amount"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil && in.Amount == nil {
		return httpx.BadRequest("nothing to change")
	}
	if in.Name != nil {
		if *in.Name = strings.TrimSpace(*in.Name); utf8.RuneCountInString(*in.Name) > 60 {
			return httpx.BadRequest("Нэрийг 60 тэмдэгтээс богино бичнэ үү.")
		}
	}
	if in.Amount != nil && (*in.Amount < 0 || *in.Amount > 1e8 || *in.Amount != float64(int64(*in.Amount))) {
		return httpx.BadRequest("Дүнг бүхэл тоогоор бичнэ үү.")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	lists, err := m.readSchoolLists(ctx)
	if err != nil {
		return err
	}
	who := actualFrom(ctx)
	changed := 0
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockPrices(ctx, tx); err != nil {
			return err
		}
		packs, err := readPackages(ctx, tx)
		if err != nil {
			return err
		}
		pack := packageOf(packs, id)
		if pack == nil {
			return httpx.ErrNotFound
		}
		was := *pack
		if in.Name != nil {
			if pack.Name = in.Name; *in.Name == "" {
				pack.Name = nil
			}
		}
		if in.Amount != nil && *in.Amount != was.Amount {
			if id == "free" {
				return httpx.NewError(http.StatusBadRequest, "free_is_zero", "The free package is always 0.")
			}
			pack.Amount = *in.Amount
			if low, full := packageOf(packs, "low").Amount, packageOf(packs, "full").Amount; low <= 0 || low >= full {
				return httpx.NewError(http.StatusBadRequest, "package_order", "The middle package must cost more than free and less than the full one.")
			}
			if err := m.keepFullRule(ctx, tx, who, id, was.Amount, pack.Amount); err != nil {
				return err
			}
			stored, err := storedPrices(ctx, tx)
			if err != nil {
				return err
			}
			what := PriceEditWhat{Package: id, Amount: pack.Amount, Was: &was.Amount, Schools: []string{}}
			for _, s := range priceSchools(asRules(stored), lists.slots, lists.infos) {
				if slices.ContainsFunc(stored, func(x storedPrice) bool { return x.Price == was.Amount && overlap(x.SchoolIDs, s.ids) }) {
					what.Schools = append(what.Schools, s.name)
				}
			}
			changed = len(what.Schools)
			if _, err := tx.Exec(ctx, `update app.contract_prices set price = $2, product_id = $3, updated_by = $4, updated_at = now()
				where category_id = 9 and price = $1`, was.Amount, pack.Amount, pack.ProductID, who.Email); err != nil {
				return err
			}
			if _, err := keepPriceEdit(ctx, tx, who.Email, what, nil, nil, nil); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update app.price_packages set name = $2, amount = $3, updated_by = $4, updated_at = now() where id = $1`,
			id, pack.Name, pack.Amount, who.Email); err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "price_package.update", "price_package:"+id, map[string]any{
			"before": map[string]any{"name": was.Name, "amount": was.Amount}, "after": map[string]any{"name": pack.Name, "amount": pack.Amount}, "schools": changed})
	})
	if err != nil {
		return err
	}
	return m.answerSchoolPrices(ctx, w, lists, 0, changed)
}

// keepFullRule: "a school at the full fee or above costs less from the second one on" goes by the setting
// fees.kr.full_price. It follows the full package, so changing the package can't switch the rule off, and the middle
// package can't grow into it.
func (m *Module) keepFullRule(ctx context.Context, tx pgx.Tx, who Actual, id string, was, now float64) error {
	set, err := loadSeoulRules(ctx, tx)
	if err != nil {
		return err
	}
	if id == "low" {
		if now >= set.Full {
			return httpx.NewError(http.StatusBadRequest, "package_order", "The middle package must cost more than free and less than the full one.")
		}
		return nil
	}
	if set.Full != was && now >= set.Full {
		return nil
	}
	if _, err := tx.Exec(ctx, `insert into app.org_settings (key, value, updated_by) values ($1, $2, $3)
		on conflict (key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`, seoulFull.Key, now, who.AccountID); err != nil {
		return err
	}
	return audit.Log(ctx, tx, who.AccountID, "settings.set", "setting:"+seoulFull.Key, map[string]any{"label": seoulFull.Label.MN, "before": set.Full, "after": now})
}
