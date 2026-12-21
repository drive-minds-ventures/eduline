package kt

// Reading KT's monthly sheet: .xlsx (the first sheet unless the column map names another) or .csv (UTF-8, or the
// CP949/EUC-KR that Korean Excel saves). A small reader of our own: the sheet is one table of text and numbers,
// and this keeps the backend free of a spreadsheet library. Formulas are read as their cached value, which Excel
// always writes. An old binary .xls is refused with a message to save it as .xlsx.

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/korean"
)

const (
	maxSheetRows = 5000
	maxSheetCols = 60
	// maxPartBytes caps each part read out of the .xlsx, so a small file that unpacks to gigabytes is refused.
	maxPartBytes = 64 << 20
)

// errUnreadable is shown to the KT agent as is.
var errUnreadable = errors.New("the file can't be read as a spreadsheet: save it from Excel as .xlsx or .csv and upload it again")

type workbook struct {
	Sheets []sheet
}

type sheet struct {
	Name string
	Rows [][]string // Rows[i] is sheet row i+1; cells are text, numbers as Excel stores them ("45000", "46016")
}

func (w workbook) sheet(name string) (sheet, bool) {
	for _, s := range w.Sheets {
		if s.Name == name {
			return s, true
		}
	}
	return sheet{}, false
}

// readWorkbook reads an uploaded sheet. name is the uploaded file's name (its extension decides how).
func readWorkbook(name string, b []byte) (workbook, error) {
	ext := strings.ToLower(path.Ext(name))
	switch {
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return readXLSX(b)
	case bytes.HasPrefix(b, []byte{0xD0, 0xCF, 0x11, 0xE0}):
		return workbook{}, errors.New("this is an old .xls file: open it in Excel, save it as .xlsx, and upload that")
	case ext == ".csv" || ext == ".txt" || ext == "":
		return readCSV(b)
	}
	return workbook{}, errUnreadable
}

/* ───────────── CSV ───────────── */

func readCSV(b []byte) (workbook, error) {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(b) {
		dec, err := korean.EUCKR.NewDecoder().Bytes(b)
		if err != nil {
			return workbook{}, errUnreadable
		}
		b = dec
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return workbook{}, errors.New("the file is empty")
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = csvDelimiter(b)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var rows [][]string
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return workbook{}, errUnreadable
		}
		if len(rows) >= maxSheetRows {
			return workbook{}, fmt.Errorf("the sheet has more than %d rows", maxSheetRows)
		}
		if len(rec) > maxSheetCols {
			rec = rec[:maxSheetCols]
		}
		rows = append(rows, rec)
	}
	return workbook{Sheets: []sheet{{Name: "CSV", Rows: rows}}}, nil
}

// csvDelimiter: comma unless the first line has more semicolons or tabs (Excel in some locales saves those).
func csvDelimiter(b []byte) rune {
	line, _, _ := bytes.Cut(b, []byte("\n"))
	best, n := ',', bytes.Count(line, []byte(","))
	for _, c := range []rune{';', '\t'} {
		if k := bytes.Count(line, []byte(string(c))); k > n {
			best, n = c, k
		}
	}
	return best
}

/* ───────────── XLSX ───────────── */

func readXLSX(b []byte) (workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return workbook{}, errUnreadable
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	part := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, nil
		}
		rc, err := f.Open()
		if err != nil {
			return nil, errUnreadable
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, maxPartBytes+1))
		if err != nil {
			return nil, errUnreadable
		}
		if len(data) > maxPartBytes {
			return nil, errors.New("the file unpacks to more than 64 MB: it isn't a monthly bill sheet")
		}
		return data, nil
	}

	wbXML, err := part("xl/workbook.xml")
	if err != nil {
		return workbook{}, err
	}
	if wbXML == nil {
		return workbook{}, errUnreadable
	}
	var wb struct {
		Sheets []struct {
			Name  string `xml:"name,attr"`
			State string `xml:"state,attr"`
			RID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbXML, &wb); err != nil {
		return workbook{}, errUnreadable
	}
	relsXML, err := part("xl/_rels/workbook.xml.rels")
	if err != nil {
		return workbook{}, err
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if relsXML != nil {
		if err := xml.Unmarshal(relsXML, &rels); err != nil {
			return workbook{}, errUnreadable
		}
	}
	target := map[string]string{}
	for _, r := range rels.Rel {
		t := r.Target
		if strings.HasPrefix(t, "/") {
			t = strings.TrimPrefix(t, "/")
		} else {
			t = path.Join("xl", t)
		}
		target[r.ID] = t
	}

	ssXML, err := part("xl/sharedStrings.xml")
	if err != nil {
		return workbook{}, err
	}
	shared, err := sharedStrings(ssXML)
	if err != nil {
		return workbook{}, err
	}

	var out workbook
	for i, s := range wb.Sheets {
		if s.State == "hidden" || s.State == "veryHidden" {
			continue
		}
		name := target[s.RID]
		if name == "" {
			name = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
		data, err := part(name)
		if err != nil {
			return workbook{}, err
		}
		if data == nil {
			continue // a chart sheet or a sheet that isn't there
		}
		rows, err := sheetRows(data, shared)
		if err != nil {
			return workbook{}, err
		}
		out.Sheets = append(out.Sheets, sheet{Name: s.Name, Rows: rows})
	}
	if len(out.Sheets) == 0 {
		return workbook{}, errUnreadable
	}
	return out, nil
}

// sharedStrings reads xl/sharedStrings.xml: each <si> is plain (<t>) or rich text (runs of <r><t>), minus the
// phonetic guides (<rPh>) Japanese and Korean Excel can add.
func sharedStrings(data []byte) ([]string, error) {
	if data == nil {
		return nil, nil
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	var cur strings.Builder
	in, inT, phonetic := false, false, 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errUnreadable
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				in = true
				cur.Reset()
			case "rPh":
				phonetic++
			case "t":
				inT = in && phonetic == 0
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				in = false
				out = append(out, cur.String())
			case "rPh":
				phonetic--
			case "t":
				inT = false
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		}
	}
	return out, nil
}

// sheetRows reads one worksheet into rows of text, placing each cell by its reference (A1, AB12) so empty cells
// stay empty and columns stay lined up.
func sheetRows(data []byte, shared []string) ([][]string, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var rows [][]string
	var (
		inCell, inV, inIs, inT bool
		ref, typ               string
		val                    strings.Builder
		nextRow, nextCol       = 1, 0
	)
	set := func(r, c int, v string) error {
		if r > maxSheetRows {
			return fmt.Errorf("the sheet has more than %d rows", maxSheetRows)
		}
		if c >= maxSheetCols || v == "" {
			return nil
		}
		for len(rows) < r {
			rows = append(rows, nil)
		}
		row := rows[r-1]
		for len(row) <= c {
			row = append(row, "")
		}
		row[c] = v
		rows[r-1] = row
		return nil
	}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errUnreadable
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						if n, err := strconv.Atoi(a.Value); err == nil && n > 0 {
							nextRow = n
						}
					}
				}
				nextCol = 0
			case "c":
				inCell, ref, typ = true, "", ""
				val.Reset()
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "r":
						ref = a.Value
					case "t":
						typ = a.Value
					}
				}
			case "v":
				inV = inCell
			case "is":
				inIs = inCell
			case "t":
				inT = inIs
			case "rPh":
				inIs = false // phonetic guide inside an inline string
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "row":
				nextRow++
			case "c":
				r, c := nextRow, nextCol
				if rr, cc, ok := cellRef(ref); ok {
					r, c = rr, cc
				}
				if err := set(r, c, cellText(typ, val.String(), shared)); err != nil {
					return nil, err
				}
				nextCol = c + 1
				inCell = false
			case "v":
				inV = false
			case "is":
				inIs = false
			case "t":
				inT = false
			}
		case xml.CharData:
			if inV || inT {
				val.Write(t)
			}
		}
	}
	return rows, nil
}

func cellText(typ, v string, shared []string) string {
	switch typ {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || i < 0 || i >= len(shared) {
			return ""
		}
		return strings.TrimSpace(shared[i])
	case "b":
		if v == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "e":
		return "" // #N/A, #REF! …
	case "str", "inlineStr", "d":
		return strings.TrimSpace(v)
	}
	// A number. Excel writes 45000 or 1.2E+10; show whole numbers without a fraction or exponent, so a phone
	// number typed as a number (1012345678) and an amount (45000) read as they look.
	v = strings.TrimSpace(v)
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// cellRef turns "AB12" into row 12, column 27 (0-based 27 = AB).
func cellRef(ref string) (row, col int, ok bool) {
	i := 0
	for i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(ref) || col > 16384 {
		return 0, 0, false
	}
	row, err := strconv.Atoi(ref[i:])
	if err != nil || row <= 0 {
		return 0, 0, false
	}
	return row, col - 1, true
}

// columnName is the letter Excel shows for a 0-based column (0 → A, 27 → AB).
func columnName(c int) string {
	s := ""
	for c++; c > 0; c = (c - 1) / 26 {
		s = string(rune('A'+(c-1)%26)) + s
	}
	return s
}
