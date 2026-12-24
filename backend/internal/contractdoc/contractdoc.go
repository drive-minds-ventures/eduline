// Package contractdoc makes a contract PDF from a Bitrix24 document template (a .docx with {Placeholder}s). PDF
// (fill.go) fills in the Word file itself and has it converted, so the contract looks as the company wrote it. Parse,
// Fill and Render are the wording without the layout: what the app shows as text, and the PDF where there is no
// converter or we have no file for the template. Both have the template's words, one for one.
package contractdoc

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// The PDFs' font: DejaVu Sans for Cyrillic and Latin with Nanum Gothic's Korean (the Seoul contract names its bank,
// account holder and address in Korean). One font, because fpdf sets a paragraph in one; made by fonts/merge.py.
//
//go:embed fonts/EdulineContract.ttf
var FontRegular []byte

//go:embed fonts/EdulineContract-Bold.ttf
var FontBold []byte

const fontName = "EdulineContract"

// Para is one paragraph of the template.
type Para struct {
	Text  string
	Bold  bool   // every run of it is bold (a heading)
	Align string // L, C, R or J
}

const maxDocx = 20 << 20

// Parse reads the paragraphs of a .docx, in order, tables included (a cell's paragraphs follow each other).
func Parse(docx []byte) ([]Para, error) {
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		return nil, fmt.Errorf("contract template: not a .docx: %w", err)
	}
	var body io.ReadCloser
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			if f.UncompressedSize64 > maxDocx {
				return nil, errors.New("contract template: document too large")
			}
			if body, err = f.Open(); err != nil {
				return nil, err
			}
			break
		}
	}
	if body == nil {
		return nil, errors.New("contract template: no word/document.xml")
	}
	defer body.Close()

	dec := xml.NewDecoder(io.LimitReader(body, maxDocx))
	var out []Para
	var cur *Para
	var text strings.Builder
	runs, boldRuns := 0, 0
	inRun, runBold, inText := false, false, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("contract template: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				cur, runs, boldRuns = &Para{Align: "J"}, 0, 0
				text.Reset()
			case "jc":
				if cur != nil && !inRun {
					cur.Align = align(attr(t, "val"))
				}
			case "r":
				inRun, runBold = true, false
			case "b":
				if inRun && attr(t, "val") != "0" && attr(t, "val") != "false" {
					runBold = true
				}
			case "t":
				inText = true
			case "tab":
				if inRun {
					text.WriteString(" ")
				}
			case "br", "cr":
				if inRun {
					text.WriteString("\n")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "r":
				inRun = false
			case "p":
				if cur != nil {
					cur.Text = strings.TrimRight(text.String(), " ")
					cur.Bold = runs > 0 && boldRuns == runs
					if strings.TrimSpace(cur.Text) != "" {
						out = append(out, *cur)
					}
				}
				cur = nil
			}
		case xml.CharData:
			if inText && cur != nil {
				if strings.TrimSpace(string(t)) != "" {
					runs++
					if runBold {
						boldRuns++
					}
				}
				text.Write(t)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("contract template: no text")
	}
	return out, nil
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func align(v string) string {
	switch v {
	case "center":
		return "C"
	case "right", "end":
		return "R"
	case "left", "start":
		return "L"
	}
	return "J"
}

var placeholder = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9_~.]*)\}`)

// Placeholders lists the template's placeholders, each once, in order.
func Placeholders(paras []Para) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range paras {
		for _, m := range placeholder.FindAllStringSubmatch(p.Text, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

// Fill replaces each {Placeholder} with its value; one with no value becomes empty, as Bitrix24 leaves it.
func Fill(paras []Para, values map[string]string) []Para {
	out := make([]Para, len(paras))
	for i, p := range paras {
		p.Text = placeholder.ReplaceAllStringFunc(p.Text, func(s string) string { return values[s[1:len(s)-1]] })
		out[i] = p
	}
	return out
}

// Render sets the paragraphs as an A4 PDF.
func Render(title string, paras []Para, at time.Time) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes(fontName, "", FontRegular)
	pdf.AddUTF8FontFromBytes(fontName, "B", FontBold)
	pdf.SetMargins(18, 16, 18)
	pdf.SetAutoPageBreak(true, 16)
	pdf.SetTitle(title, true)
	pdf.SetCreator("Eduline", true)
	pdf.SetCreationDate(at)
	pdf.SetModificationDate(at)
	pdf.AliasNbPages("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-11)
		pdf.SetFont(fontName, "", 7)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 4, fmt.Sprintf("%s · %d/{nb}", title, pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()
	pdf.SetTextColor(0, 0, 0)
	for _, p := range paras {
		style, size := "", 9.5
		if p.Bold {
			style = "B"
		}
		pdf.SetFont(fontName, style, size)
		pdf.MultiCell(0, 4.6, collapse(p.Text), "", p.Align, false)
		pdf.Ln(1.2)
	}
	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("contract pdf: %w", err)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("contract pdf: %w", err)
	}
	return buf.Bytes(), nil
}

var runsOfSpaces = regexp.MustCompile(`[ \t]{3,}`)

// collapse shortens the long runs of spaces Word templates use to push text to the right margin.
func collapse(s string) string { return runsOfSpaces.ReplaceAllString(s, "   ") }
