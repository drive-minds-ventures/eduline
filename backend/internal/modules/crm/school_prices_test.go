package crm_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

const amountsFile = "testdata/contract_amounts_26dec.json"

// goldenPrices is what contracts charged by the 84 price rows of 26 Dec 2026, worked out by the code of that day.
type goldenPrices struct {
	Note     string               `json:"note"`
	Programs []string             `json:"programs"` // list 61, and a deal with no programme
	Groups   [][5]int             `json:"groups"`   // a school's option in each of the five lists
	Schools  map[string][]float64 `json:"schools"`  // option → the contract with only this school, per programme
	Pairs    map[string][]float64 `json:"pairs"`    // first school + a free, a ₩100,000 and a ₩300,000 one, bachelor and master
}

var slotFields = [5]string{"UF_CRM_1785406192", "UF_CRM_1785639619", "UF_CRM_1785639651", "UF_CRM_1785639689", "UF_CRM_1785639714"}

func (e env) charges(t *testing.T, program string, schools map[int]int) float64 {
	t.Helper()
	deal := map[string]any{"UF_CRM_1785657202": program}
	for slot, id := range schools {
		deal[slotFields[slot]] = fmt.Sprint(id)
	}
	amount, currency, err := crm.DealFee(t.Context(), e.Pool, 9, deal)
	if err != nil || currency != "KRW" {
		t.Fatal(currency, err)
	}
	return amount
}

func (e env) contractAmounts(t *testing.T, g goldenPrices) (schools, pairs map[string][]float64) {
	t.Helper()
	schools, pairs = map[string][]float64{}, map[string][]float64{}
	for _, ids := range g.Groups {
		for slot, id := range ids {
			for _, p := range g.Programs {
				schools[fmt.Sprint(id)] = append(schools[fmt.Sprint(id)], e.charges(t, p, map[int]int{slot: id}))
			}
		}
		for _, second := range []int{511, 1237, 255} {
			key := fmt.Sprintf("%d+%d", ids[0], second)
			pairs[key] = []float64{e.charges(t, "717", map[int]int{0: ids[0], 1: second}), e.charges(t, "719", map[int]int{0: ids[0], 1: second})}
		}
	}
	return schools, pairs
}

func readGolden(t *testing.T) goldenPrices {
	t.Helper()
	raw, err := os.ReadFile(amountsFile)
	if err != nil {
		t.Fatal(err)
	}
	var g goldenPrices
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Groups) != 61 || len(g.Schools) != 61*5 {
		t.Fatalf("%d schools, %d options in %s", len(g.Groups), len(g.Schools), amountsFile)
	}
	return g
}

// What contracts charged before the price page was turned round must be what they charge after the upgrade, for every
// school and programme, until somebody presses something.
func TestContractAmountsUnchanged(t *testing.T) {
	e := env{Env: testutil.Open(t)}
	want := readGolden(t)
	schools, pairs := e.contractAmounts(t, want)
	for id, w := range want.Schools {
		if !slices.Equal(schools[id], w) {
			t.Errorf("option %s: %v, want %v", id, schools[id], w)
		}
	}
	for k, w := range want.Pairs {
		if !slices.Equal(pairs[k], w) {
			t.Errorf("schools %s: %v, want %v", k, pairs[k], w)
		}
	}
}

// keepPrices puts the price list back as it was when the test ends.
func (e env) keepPrices(t *testing.T) {
	t.Helper()
	e.Exec(t, `create table if not exists app.test_prices_before as select * from app.contract_prices`)
	t.Cleanup(func() {
		e.Exec(t, `delete from app.contract_prices`)
		e.Exec(t, `insert into app.contract_prices select * from app.test_prices_before`)
		e.Exec(t, `drop table app.test_prices_before`)
		e.Exec(t, `delete from app.contract_price_edits`)
		e.Exec(t, `delete from app.org_settings where key like 'fees.kr.%'`)
		e.Exec(t, `update app.price_packages set name = null, amount = case id when 'free' then 0 when 'low' then 100000 else 300000 end`)
	})
}

type schoolPriceAnswer struct {
	Edit    int64                `json:"edit"`
	Changed int                  `json:"changed"`
	Table   crm.SchoolPriceTable `json:"table"`
}

func rowOf(t *testing.T, table crm.SchoolPriceTable, key string) crm.SchoolPriceRow {
	t.Helper()
	i := slices.IndexFunc(table.Schools, func(s crm.SchoolPriceRow) bool { return s.Key == key })
	if i < 0 {
		t.Fatalf("no school %s", key)
	}
	return table.Schools[i]
}

const schoolPricesPath = "/admin/v1/crm/school-prices"

// The page shows one line per school with the price a contract would really take, for every school and programme.
func TestSchoolPricesShowTheContract(t *testing.T) {
	e := env{Env: testutil.Open(t)}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, consultant := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	for method, path := range map[string]string{"GET": schoolPricesPath, "PUT": schoolPricesPath, "POST": schoolPricesPath + "/edits/1/undo", "PATCH": "/admin/v1/crm/price-packages/low"} {
		if r := e.do(t, method, path, consultant, map[string]any{}); r.Code != 403 {
			t.Errorf("%s %s by a manager answered %d", method, path, r.Code)
		}
	}
	golden := readGolden(t)
	table := decode[crm.SchoolPriceTable](t, e.do(t, "GET", schoolPricesPath, admin, nil), 200)
	if len(table.Schools) != 61 || len(table.Packages) != 3 || len(table.Programs) != 8 || !table.Schools[60].Other {
		t.Fatalf("%d schools, %d packages, %d programmes", len(table.Schools), len(table.Packages), len(table.Programs))
	}
	names := map[string]bool{}
	for _, s := range table.Schools {
		if names[s.Name] || (s.Name == "") != s.Other {
			t.Errorf("school %s: the name %q", s.Key, s.Name)
		}
		names[s.Name] = true
		for i, l := range s.Lines {
			at := slices.Index(golden.Programs, table.Programs[i].ID)
			if want := golden.Schools[s.Key][at]; l.Price != want || len(l.Parts) > 0 {
				t.Errorf("%s, programme %q: %v, want %v", s.Name, l.Program, l, want)
			}
		}
	}
	// Hanyang ERICA: the bachelor's is free, a college or a doctor's programme has no price of its own.
	erica := rowOf(t, table, "149")
	if l := erica.Lines[0]; l.Program != "717" || l.Price != 0 || !l.Set {
		t.Errorf("bachelor: %+v", l)
	}
	if l := erica.Lines[2]; l.Program != "721" || l.Price != 300000 || l.Set {
		t.Errorf("doctor: %+v", l)
	}
}

// A press changes the pressed schools' pressed programmes and nothing else, and its undo brings the same rows back.
func TestSchoolPricePress(t *testing.T) {
	e := env{Env: testutil.Open(t)}
	e.keepPrices(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	golden := readGolden(t)
	put := func(body map[string]any) schoolPriceAnswer {
		t.Helper()
		return decode[schoolPriceAnswer](t, e.do(t, "PUT", schoolPricesPath, admin, body), 200)
	}
	// want: golden with these schools (by first option) charging amount for these programmes
	check := func(what string, amount float64, schools []int, programs ...string) {
		t.Helper()
		now, _ := e.contractAmounts(t, golden)
		for _, g := range golden.Groups {
			for _, id := range g {
				for i, p := range golden.Programs {
					want := golden.Schools[fmt.Sprint(id)][i]
					if slices.Contains(schools, g[0]) && slices.Contains(programs, p) {
						want = amount
					}
					if got := now[fmt.Sprint(id)][i]; got != want {
						t.Errorf("%s: option %d, programme %q: %v, want %v", what, id, p, got, want)
					}
				}
			}
		}
	}
	undo := func(id int64) int {
		return e.do(t, "POST", fmt.Sprintf("%s/edits/%d/undo", schoolPricesPath, id), admin, nil).Code
	}
	ug := []string{"717", "723", "725"}

	a := put(map[string]any{"schools": []string{"149"}, "level": "ug", "package": "low"})
	if a.Changed != 1 || a.Edit == 0 || !a.Table.Edits[0].CanUndo || !slices.Equal(a.Table.Edits[0].What.Schools, []string{"Hanyang University / ERICA campus"}) {
		t.Fatalf("%+v", a.Table.Edits)
	}
	if who := rowOf(t, a.Table, "149").UpdatedBy; who == nil {
		t.Error("nobody is named for the change")
	}
	check("a school with a row per programme", 100000, []int{149}, ug...)
	if again := put(map[string]any{"schools": []string{"149"}, "level": "ug", "package": "low"}); again.Changed != 0 || again.Edit != 0 {
		t.Errorf("the same press again: %+v", again)
	}
	if c := undo(a.Edit); c != 200 {
		t.Fatalf("undo answered %d", c)
	}
	check("undone", 0, nil)
	if c := undo(a.Edit); c != 409 {
		t.Errorf("undoing twice answered %d", c)
	}

	// "Any programme" rows: the graduate programmes go, the others and a deal without a programme stay on it.
	b := put(map[string]any{"schools": []string{"181"}, "level": "grad", "package": "free"})
	check("a school priced for any programme", 0, []int{181}, "719", "721", "727", "729")
	c := put(map[string]any{"schools": []string{"181"}, "program": "721", "package": "full"})
	check("the doctor's apart", 0, []int{181}, "719", "727", "729")
	if code := undo(b.Edit); code != 409 {
		t.Errorf("undo under a later change answered %d", code)
	}
	put(map[string]any{"schools": []string{"181"}, "level": "grad", "package": "full"})
	check("all the same again", 0, nil)
	var rows int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.contract_prices where 181 = any(school_ids)`).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("%d rows for a school with one price, %v", rows, err)
	}
	if c.Changed != 1 {
		t.Errorf("%+v", c)
	}

	// Several at once, both columns: a contract without a programme too. "Бусад" can be set like any school.
	d := put(map[string]any{"schools": []string{"149", "181", "205", "217"}, "level": "all", "package": "low"})
	if d.Changed != 4 {
		t.Errorf("%d schools changed", d.Changed)
	}
	check("four at once", 100000, []int{149, 181, 205, 217}, golden.Programs...)
	if code := undo(d.Edit); code != 200 {
		t.Fatalf("undo answered %d", code)
	}
	check("four at once, undone", 0, nil)

	// Taking the price off: the "missing price" setting then decides, for the pressed column only.
	n := put(map[string]any{"schools": []string{"205"}, "level": "grad", "package": "none"})
	if l := rowOf(t, n.Table, "205").Lines; l[1].Set || l[1].Price != 300000 || !l[0].Set || l[0].Price != 0 {
		t.Errorf("%+v", l)
	}
	undo(n.Edit)
	check("the end", 0, nil)

	for _, body := range []map[string]any{
		{"schools": []string{}, "level": "ug", "package": "low"}, {"schools": []string{"149"}, "package": "low"}, {"schools": []string{"149"}, "level": "ug", "program": "717", "package": "low"},
		{"schools": []string{"149"}, "level": "ug", "package": "half"}, {"schools": []string{"149"}, "program": "1", "package": "low"},
	} {
		if r := e.do(t, "PUT", schoolPricesPath, admin, body); r.Code != 400 {
			t.Errorf("%v answered %d", body, r.Code)
		}
	}
	if r := e.do(t, "PUT", schoolPricesPath, admin, map[string]any{"schools": []string{"7"}, "level": "ug", "package": "low"}); r.Code != 409 {
		t.Errorf("an unknown school answered %d", r.Code)
	}
	var logged int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where action in ('price.set', 'price.undo') and target = $1`, fmt.Sprintf("contract_price_edit:%d", d.Edit)).Scan(&logged); err != nil || logged != 2 {
		t.Errorf("%d log rows, %v", logged, err)
	}
}

// A package's amount is kept in one place: its schools follow, and the "second full-fee school" rule goes with it.
func TestPricePackages(t *testing.T) {
	e := env{Env: testutil.Open(t)}
	e.keepPrices(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	patch := func(id string, body map[string]any, want int) schoolPriceAnswer {
		t.Helper()
		r := e.do(t, "PATCH", "/admin/v1/crm/price-packages/"+id, admin, body)
		if want != 200 {
			if r.Code != want {
				t.Errorf("%s %v answered %d", id, body, r.Code)
			}
			return schoolPriceAnswer{}
		}
		return decode[schoolPriceAnswer](t, r, want)
	}
	patch("free", map[string]any{"amount": 1000}, 400)
	patch("low", map[string]any{"amount": 0}, 400)
	patch("low", map[string]any{"amount": 300000}, 400)
	patch("full", map[string]any{"amount": 100000}, 400)
	patch("half", map[string]any{"amount": 150000}, 404)

	if a := patch("low", map[string]any{"amount": 120000, "name": "Хямд"}, 200); a.Changed != 8 || *a.Table.Packages[1].Name != "Хямд" || a.Table.Edits[0].CanUndo {
		t.Errorf("%d schools followed; %+v", a.Changed, a.Table.Packages)
	}
	if got := e.charges(t, "717", map[int]int{0: 209, 1: 519}); got != 240000 {
		t.Errorf("two schools on the middle package: %v", got)
	}
	patch("full", map[string]any{"amount": 280000}, 200)
	if got := e.charges(t, "719", map[int]int{0: 149, 1: 255}); got != 430000 {
		t.Errorf("a second full-fee school: %v, want 280,000 + 150,000", got)
	}
	patch("low", map[string]any{"amount": 280000}, 400)
	patch("full", map[string]any{"amount": 300000}, 200)
	patch("low", map[string]any{"amount": 100000, "name": ""}, 200)
	golden := readGolden(t)
	schools, pairs := e.contractAmounts(t, golden)
	for id, w := range golden.Schools {
		if !slices.Equal(schools[id], w) {
			t.Errorf("option %s after going back: %v, want %v", id, schools[id], w)
		}
	}
	for k, w := range golden.Pairs {
		if !slices.Equal(pairs[k], w) {
			t.Errorf("schools %s after going back: %v, want %v", k, pairs[k], w)
		}
	}
}

// With the portal's lists: every school once, those without a price too, and an odd amount from before stays as it is.
func TestSchoolPricesWithLists(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	e.keepPrices(t)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	e.Exec(t, `insert into app.contract_prices (category_id, program, school_ids, product_id, price) values (9, '*', '{3702}', 981, 250000)`)
	table := decode[crm.SchoolPriceTable](t, e.do(t, "GET", schoolPricesPath, admin, nil), 200)
	seen := map[string]int{}
	for _, s := range table.Schools {
		seen[s.Name]++
	}
	if len(table.Schools) != 62 || seen["Korea University"] != 1 || seen["Hanyang University"] != 1 {
		t.Errorf("%d schools: %v", len(table.Schools), seen)
	}
	// Its second option (list 39) isn't in the row: a contract with the school as 2nd choice takes the missing price.
	hanyang := rowOf(t, table, "3702").Lines[0]
	if len(hanyang.Parts) != 2 || hanyang.Price != 250000 || hanyang.Parts[1].Price != 300000 || hanyang.Parts[1].Set || !slices.Equal(hanyang.Parts[1].Choices, []int{2}) {
		t.Errorf("%+v", hanyang)
	}
	put := decode[schoolPriceAnswer](t, e.do(t, "PUT", schoolPricesPath, admin, map[string]any{"schools": []string{"3702"}, "level": "ug", "package": "full"}), 200)
	if l := rowOf(t, put.Table, "3702").Lines[0]; len(l.Parts) != 0 || !l.Set || l.Price != 300000 {
		t.Errorf("%+v", l)
	}
	if got := e.charges(t, "6101", map[int]int{1: 3902}); got != 300000 {
		t.Errorf("its second option charges %v", got)
	}
	// One school in two places is one school, also when its rows were added apart.
	if got := e.charges(t, "6101", map[int]int{0: 3702, 1: 3902}); got != 300000 {
		t.Errorf("the same school twice charges %v", got)
	}
}
