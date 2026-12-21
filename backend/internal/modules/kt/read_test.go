package kt

import (
	"archive/zip"
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/korean"
)

func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"010-1234-5678":     "+821012345678",
		"01012345678":       "+821012345678",
		"010 1234 5678":     "+821012345678",
		"(010)1234.5678":    "+821012345678",
		"+82 10 1234 5678":  "+821012345678",
		"+82-010-1234-5678": "+821012345678",
		"821012345678":      "+821012345678",
		"8201012345678":     "+821012345678",
		"1012345678":        "+821012345678", // Excel dropped the 0
		"０１０－１２３４－５６７８":   "", // full-width dash isn't a separator we know… see below
		"０１０１２３４５６７８":     "+821012345678",
		" 010–1234–5678 ": "+821012345678",
		"010/1234/5678":   "+821012345678",
	}
	ok["０１０－１２３４－５６７８"] = "" // U+FF0D: not in the separator list, so not a number (the KT agent sees it)
	bad := []string{"", "02-123-4567", "011-123-4567", "010-1234-567", "010-1234-56789", "+976 9911 2233",
		"010-1234-5678 ext 2", "010-1234-5678, 010-2222-3333", "abc", "82-10-1234-567", "+8210123456789", "10-1234-5678-9"}
	for in, want := range ok {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range bad {
		if got := NormalizePhone(in); got != "" {
			t.Errorf("NormalizePhone(%q) = %q, want none", in, got)
		}
	}
	if got := LocalPhone("+821012345678"); got != "010-1234-5678" {
		t.Errorf("LocalPhone = %q", got)
	}
	if got := LocalPhone("+97699112233"); got != "+97699112233" {
		t.Errorf("LocalPhone of a non-Korean number changed it: %q", got)
	}
}

func TestParseAmount(t *testing.T) {
	ok := map[string]int64{
		"45000": 45000, "45,000": 45000, "₩45,000": 45000, "￦ 45,000": 45000, "45,000원": 45000, "KRW 45 000": 45000,
		"45000.00": 45000, "45,000.0": 45000, "-5,000": -5000, "(5,000)": -5000, "0": 0, "−3000": -3000, "45'000": 45000,
		" 55000 ": 55000,
	}
	for in, want := range ok {
		if got, k := parseAmount(in); !k || got != want {
			t.Errorf("parseAmount(%q) = %d, %v; want %d", in, got, k, want)
		}
	}
	for _, in := range []string{"", "abc", "45000.5", "4.5", "1,234,567,890,123", "45000 USD", "₩", "10-20"} {
		if got, k := parseAmount(in); k {
			t.Errorf("parseAmount(%q) = %d, want unreadable", in, got)
		}
	}
}

func TestParseDueDate(t *testing.T) {
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	day := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }
	ok := map[string]time.Time{
		"2026-12-25": day(2026, 12, 25), "2026.12.25": day(2026, 12, 25), "2026. 12. 25.": day(2026, 12, 25),
		"2026/12/25": day(2026, 12, 25), "2026년 12월 25일": day(2026, 12, 25), "20261225": day(2026, 12, 25),
		"12/25": day(2026, 12, 25), "12.25": day(2026, 12, 25), "12월 25일": day(2026, 12, 25),
		"1/5":                 day(2027, 1, 5),   // a January date on a December sheet is next year's
		"46016":               day(2025, 12, 25), // an Excel date cell
		"2026-12-25 00:00:00": day(2026, 12, 25),
	}
	for in, want := range ok {
		if got, k := parseDueDate(in, dec); !k || !got.Equal(want) {
			t.Errorf("parseDueDate(%q) = %v, %v; want %v", in, got, k, want)
		}
	}
	for _, in := range []string{"", "soon", "2026-02-30", "2026-13-01", "13/45", "123", "1999-01-01", "99999"} {
		if got, k := parseDueDate(in, dec); k {
			t.Errorf("parseDueDate(%q) = %v, want unreadable", in, got)
		}
	}
}

func TestNamesAgree(t *testing.T) {
	cases := []struct {
		sheet, first, last string
		want               bool
	}{
		{"BATBAYAR GANBOLD", "Батбаяр", "Ганболд", true},
		{"Ganbold Batbayar", "Батбаяр", "Ганболд", true},
		{"KHULAN", "Хулан", "Дорж", true},
		{"HULAN", "Хулан", "Дорж", true},
		{"TSOGT", "Цогт", "", true},
		{"김민수", "Батбаяр", "Ганболд", true}, // Korean script: nothing to compare
		{"", "Батбаяр", "Ганболд", true},
		{"SARNAI BOLD", "Батбаяр", "Ганболд", false},
		{"ANU", "Ану", "Бат", true},
	}
	for _, c := range cases {
		if got := namesAgree(c.sheet, c.first, c.last); got != c.want {
			t.Errorf("namesAgree(%q, %q, %q) = %v, want %v", c.sheet, c.first, c.last, got, c.want)
		}
	}
}

/* ───────────── Sheet files ───────────── */

// xlsxFile builds a minimal workbook: shared strings for text, numbers as numbers, an optional hidden sheet.
func xlsxFile(t *testing.T, sheets map[string][][]any, order []string, hidden string) []byte {
	t.Helper()
	var shared []string
	idx := map[string]int{}
	str := func(s string) int {
		if i, ok := idx[s]; ok {
			return i
		}
		idx[s] = len(shared)
		shared = append(shared, s)
		return idx[s]
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	var wb, rels strings.Builder
	wb.WriteString(`<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	rels.WriteString(`<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, name := range order {
		state := ""
		if name == hidden {
			state = ` state="hidden"`
		}
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d"%s r:id="rId%d"/>`, name, i+1, state, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
		var ws strings.Builder
		ws.WriteString(`<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
		for r, row := range sheets[name] {
			fmt.Fprintf(&ws, `<row r="%d">`, r+1)
			for c, v := range row {
				ref := columnName(c) + fmt.Sprint(r+1)
				switch x := v.(type) {
				case nil:
				case string:
					fmt.Fprintf(&ws, `<c r="%s" t="s"><v>%d</v></c>`, ref, str(x))
				default:
					fmt.Fprintf(&ws, `<c r="%s"><v>%v</v></c>`, ref, x)
				}
			}
			ws.WriteString(`</row>`)
		}
		ws.WriteString(`</sheetData></worksheet>`)
		add(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), ws.String())
	}
	wb.WriteString(`</sheets></workbook>`)
	rels.WriteString(`</Relationships>`)
	add("xl/workbook.xml", wb.String())
	add("xl/_rels/workbook.xml.rels", rels.String())
	var ss strings.Builder
	ss.WriteString(`<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for _, s := range shared {
		fmt.Fprintf(&ss, `<si><t>%s</t></si>`, s)
	}
	ss.WriteString(`</sst>`)
	add("xl/sharedStrings.xml", ss.String())
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadXLSX(t *testing.T) {
	b := xlsxFile(t, map[string][][]any{
		"Notes": {{"secret"}},
		"12월":   {{"고객명", "개통번호", "청구금액", "납부기한"}, {"BATBAYAR", 1012345678, 45000, 46016}, {"ANU", "010-2222-3333", "₩55,000", "2025-12-25"}, {nil, nil, 100000}},
	}, []string{"Notes", "12월"}, "Notes")
	wb, err := readWorkbook("kt.xlsx", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].Name != "12월" {
		t.Fatalf("hidden sheet not skipped: %+v", wb.Sheets)
	}
	rows := wb.Sheets[0].Rows
	if rows[1][1] != "1012345678" || rows[1][2] != "45000" || rows[1][3] != "46016" || rows[2][2] != "₩55,000" {
		t.Fatalf("rows = %q", rows)
	}
	if rows[3][2] != "100000" || rows[3][0] != "" {
		t.Fatalf("a row with blank cells came out as %q", rows[3])
	}
	cm := guessColumns(wb.Sheets[0])
	if cm.HeaderRow != 1 || cm.Name != 0 || cm.Phone != 1 || cm.Amount != 2 || cm.DueDate != 3 {
		t.Fatalf("guessColumns = %+v", cm)
	}
}

func TestReadXLSXInlineAndRich(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="A" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="/xl/worksheets/data.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><r><t>010-</t></r><r><t>1234-5678</t></r><rPh><t>ignored</t></rPh></si></sst>`,
		"xl/worksheets/data.xml": `<worksheet><sheetData><row r="2"><c r="B2" t="s"><v>0</v></c><c r="C2" t="inlineStr"><is><t>45,000</t></is></c>` +
			`<c r="D2" t="str"><f>A1</f><v>2026-12-25</v></c><c r="E2" t="e"><v>#N/A</v></c><c r="F2" t="b"><v>1</v></c><c r="G2"><v>1.2E+4</v></c></row></sheetData></worksheet>`,
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	wb, err := readWorkbook("x.xlsx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got := wb.Sheets[0].Rows
	want := []string{"", "010-1234-5678", "45,000", "2026-12-25", "", "TRUE", "12000"}
	if len(got) != 2 || len(got[0]) != 0 || !slices.Equal(got[1], want) {
		t.Fatalf("rows = %q, want [[] %q]", got, want)
	}
}

func TestReadCSV(t *testing.T) {
	utf := "\xEF\xBB\xBF이름,전화번호,금액,납부일\nBATBAYAR,010-1234-5678,\"45,000\",2026-12-25\n"
	wb, err := readWorkbook("kt.csv", []byte(utf))
	if err != nil {
		t.Fatal(err)
	}
	if r := wb.Sheets[0].Rows; r[0][0] != "이름" || r[1][2] != "45,000" {
		t.Fatalf("utf-8 csv = %q", r)
	}
	// Korean Excel saves csv in CP949 (EUC-KR).
	enc, err := korean.EUCKR.NewEncoder().String("이름;전화번호;금액\n김민수;01012345678;45000\n")
	if err != nil {
		t.Fatal(err)
	}
	wb, err = readWorkbook("kt.csv", []byte(enc))
	if err != nil {
		t.Fatal(err)
	}
	if r := wb.Sheets[0].Rows; r[0][1] != "전화번호" || r[1][0] != "김민수" || r[1][2] != "45000" {
		t.Fatalf("euc-kr csv with ; = %q", r)
	}
	tab := "name\tphone\tamount\nA\t010-1234-5678\t1000\n"
	if wb, err = readWorkbook("kt.txt", []byte(tab)); err != nil || wb.Sheets[0].Rows[1][1] != "010-1234-5678" {
		t.Fatalf("tab csv = %v %v", wb, err)
	}
	if _, err := readWorkbook("old.xls", []byte{0xD0, 0xCF, 0x11, 0xE0, 0, 0}); err == nil || !strings.Contains(err.Error(), ".xlsx") {
		t.Fatalf("old .xls: %v", err)
	}
	if _, err := readWorkbook("photo.jpg", []byte{0xFF, 0xD8, 0xFF}); err == nil {
		t.Fatal("a photo read as a sheet")
	}
	if _, err := readWorkbook("kt.csv", []byte("  \n")); err == nil {
		t.Fatal("an empty csv read as a sheet")
	}
	if _, err := readWorkbook("broken.xlsx", []byte("PK\x03\x04not a zip")); err == nil {
		t.Fatal("a broken zip read as a sheet")
	}
}

func TestColumnNames(t *testing.T) {
	for c, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 27: "AB", 701: "ZZ", 702: "AAA"} {
		if got := columnName(c); got != want {
			t.Errorf("columnName(%d) = %s, want %s", c, got, want)
		}
		if r, cc, ok := cellRef(want + "12"); !ok || r != 12 || cc != c {
			t.Errorf("cellRef(%s12) = %d %d %v", want, r, cc, ok)
		}
	}
}

/* ───────────── Matching ───────────── */

func TestComputeRows(t *testing.T) {
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	deals := []dealRef{
		{ID: "d-bat", StudentID: "s-bat", First: "Батбаяр", Last: "Ганболд", Status: "sim_handed", Number: "+821011111111"},
		{ID: "d-anu", StudentID: "s-anu", First: "Ану", Last: "Бат", Status: "sim_handed", Number: "+821022222222"},
		{ID: "d-old", StudentID: "s-ended", First: "Сарнай", Last: "Болд", Status: "ended", Number: "+821033333333"},
		{ID: "d-cxl", StudentID: "s-cxl", First: "Тэмүүлэн", Last: "Дорж", Status: "cancelled", Number: "+821044444444"},
		{ID: "d-new", StudentID: "s-new", First: "Хулан", Last: "Цогт", Status: "sim_handed", Number: "+821055555555"},
	}
	// Хулан changed number: her old one is +821066666666.
	ix := newIndex(deals, map[string][]string{"+821066666666": {"d-new"}})
	cm := ColumnMap{HeaderRow: 1, Name: 0, Phone: 1, Amount: 2, DueDate: 3}
	rows := []rowIn{
		{RowNo: 1, Raw: []string{"이름", "번호", "금액", "기한"}},
		{RowNo: 2, Raw: []string{"BATBAYAR", "010-1111-1111", "45,000", "2026-12-25"}}, // matched (010 format)
		{RowNo: 3, Raw: []string{"ANU", "+82 10 2222 2222", "0", "12/25"}},             // matched (+82), nothing to pay
		{RowNo: 4, Raw: []string{"SARNAI", "01033333333", "30000", "2026-12-25"}},      // ended deal: warning only
		{RowNo: 5, Raw: []string{"TEMUULEN", "010-4444-4444", "30000", "2026-12-25"}},  // cancelled: needs a decision
		{RowNo: 6, Raw: []string{"KHULAN", "010-6666-6666", "30000", "2026-12-25"}},    // her old number
		{RowNo: 7, Raw: []string{"NOBODY", "010-9999-9999", "30000", "2026-12-25"}},    // not found
		{RowNo: 8, Raw: []string{"DUP", "010-7777-7777", "1000", "2026-12-25"}},        // same unknown number twice
		{RowNo: 9, Raw: []string{"DUP", "010 7777 7777", "1000", "2026-12-25"}},
		{RowNo: 10, Raw: []string{"", "", "", ""}},                                // blank
		{RowNo: 11, Raw: []string{"합계", "", "200000", ""}},                        // totals row
		{RowNo: 12, Raw: []string{"X", "call me", "1000", "2026-12-25"}},          // unreadable number
		{RowNo: 13, Raw: []string{"SARNAI BOLD", "010-1111-1111", "abc", "soon"}}, // Batbayar again, bad amount and date
		{RowNo: 14, Raw: []string{"ANU", "010-2222-2222", "5000", "2026-11-20"}},  // Anu again; due before the month and passed
		{RowNo: 15, Raw: []string{"X", "010-8888-8888", "1000", "2026-12-25"}, Ignored: true},
		{RowNo: 16, Raw: []string{"X", "010-8888-0000", "1000", "2026-12-25"}, LinkedDealID: "d-new"},
	}
	out := computeRows(rows, cm, dec, today, ix)
	get := func(n int) rowOut { return out[n-1] }
	has := func(r rowOut, w string) bool { return slices.Contains(r.Warnings, w) }

	if get(1).Match != "header" {
		t.Errorf("row 1 = %s", get(1).Match)
	}
	// Rows 2 and 13 carry the same number, and so do 3 and 14: neither row of a pair is trusted until the agent picks.
	if r := get(2); r.Match != "duplicate" || r.Deal != nil || !has(r, wDuplicateNumber) || !r.needsDecision() {
		t.Errorf("row 2 = %+v", r)
	}
	if r := get(3); r.Match != "duplicate" || !has(r, wNothingToPay) || r.DueOn.Day() != 25 {
		t.Errorf("row 3 = %+v", r)
	}
	if r := get(4); r.Match != "matched" || !has(r, wDealEnded) || r.needsDecision() {
		t.Errorf("row 4 = %+v: an ended number is a warning, not a stop", r)
	}
	if r := get(5); r.Match != "matched" || !has(r, wDealCancelled) || !r.needsDecision() {
		t.Errorf("row 5 = %+v: a cancelled number needs the agent", r)
	}
	if r := get(6); r.Match != "matched" || r.Deal.ID != "d-new" || !has(r, wOldNumber) {
		t.Errorf("row 6 = %+v", r)
	}
	if r := get(7); r.Match != "unmatched" || !has(r, wNotFound) || !r.needsDecision() {
		t.Errorf("row 7 = %+v", r)
	}
	if r := get(8); r.Match != "duplicate" || !has(r, wDuplicateNumber) || has(r, wNotFound) || !r.needsDecision() {
		t.Errorf("row 8 = %+v", r)
	}
	if get(9).Match != "duplicate" {
		t.Errorf("row 9 = %+v", get(9))
	}
	if get(10).Match != "skipped" || get(11).Match != "skipped" {
		t.Errorf("blank and totals rows = %s, %s", get(10).Match, get(11).Match)
	}
	if r := get(12); r.Match != "unmatched" || !has(r, wPhoneUnreadable) {
		t.Errorf("row 12 = %+v", r)
	}
	if r := get(13); r.Match != "duplicate" || !has(r, wAmountUnreadable) || !has(r, wDueUnreadable) || has(r, wNameMismatch) {
		t.Errorf("row 13 = %+v", r)
	}
	if r := get(14); r.Match != "duplicate" || !has(r, wDueOutsideMonth) || !has(r, wDuePassed) {
		t.Errorf("row 14 = %+v", r)
	}
	if r := get(15); r.Match != "ignored" || r.needsDecision() {
		t.Errorf("row 15 = %+v", r)
	}
	// Row 16 is linked by hand to Хулан, who is also row 6: one bill a month per student.
	if r := get(16); r.Match != "matched" || !r.Linked || r.Deal.ID != "d-new" || !has(r, wSameStudentTwice) {
		t.Errorf("row 16 = %+v", r)
	}
	if r := get(6); !has(r, wSameStudentTwice) || !r.needsDecision() {
		t.Errorf("row 6 = %+v: Хулан is on row 16 too, so one of them has to go", r)
	}

	// Once the agent ignores row 13 and links row 2, the pair is settled.
	rows[12].Ignored = true
	rows[1].LinkedDealID = "d-bat"
	out = computeRows(rows, cm, dec, today, ix)
	if r := out[1]; r.Match != "matched" || r.needsDecision() || has(r, wDuplicateNumber) {
		t.Errorf("row 2 after linking = %+v", r)
	}
	if out[12].Match != "ignored" {
		t.Errorf("row 13 after ignoring = %+v", out[12])
	}
}

func TestComputeRowsNameAndFixedDue(t *testing.T) {
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ix := newIndex([]dealRef{{ID: "d", StudentID: "s", First: "Батбаяр", Last: "Ганболд", Status: "sim_handed", Number: "+821011111111"}}, nil)
	cm := ColumnMap{Name: 0, Phone: 1, Amount: 2, DueDate: -1, FixedDueOn: "2026-12-20"}
	out := computeRows([]rowIn{{RowNo: 1, Raw: []string{"SARNAI", "010-1111-1111", "1000"}}}, cm, dec, dec, ix)
	r := out[0]
	if r.Match != "matched" || !slices.Contains(r.Warnings, wNameMismatch) || r.needsDecision() || r.DueOn.Day() != 20 {
		t.Fatalf("row = %+v: a different name is a warning, and the fixed due date applies", r)
	}
	if (ColumnMap{Phone: 1, Amount: 2, DueDate: -1, Name: -1}).complete() {
		t.Fatal("a column map with no due date and no fixed date is complete")
	}
}
