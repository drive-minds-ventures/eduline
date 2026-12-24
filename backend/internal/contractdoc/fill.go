package contractdoc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Convert turns a .docx into a PDF that looks as it does in Word (docxpdf.Client: LibreOffice in its own container).
type Convert func(ctx context.Context, docx []byte) ([]byte, error)

// ErrConvert: the converter didn't give a PDF. Trying again later can work.
var ErrConvert = errors.New("contract pdf: the Word converter failed")

// PDF fills one of our template files (TemplateFile) with the values and converts it, keeping the file's own layout:
// columns, tables, numbering, pictures. ok is false when we have no file for that id. It never falls back to Render
// when the converter fails: a contract is signed once, so a late one is better than a badly set one.
func PDF(ctx context.Context, convert Convert, id, title string, values map[string]string) (pdf []byte, ok bool, err error) {
	docx, ok, err := TemplateFile(id)
	if err != nil || !ok {
		return nil, false, err
	}
	if docx, err = FillDocx(docx, title, values); err != nil {
		return nil, true, err
	}
	if pdf, err = convert(ctx, docx); err != nil {
		return nil, true, fmt.Errorf("%w: %w", ErrConvert, err)
	}
	return pdf, true, nil
}

// PDFOrText is PDF, or without a converter (a developer's machine, tests) the text in our own simple layout.
func PDFOrText(ctx context.Context, convert Convert, id, title string, values map[string]string, at time.Time) ([]byte, error) {
	if convert != nil {
		if pdf, ok, err := PDF(ctx, convert, id, title, values); ok || err != nil {
			return pdf, err
		}
	}
	paras, ok, err := Template(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("contract template %s: no file", id)
	}
	return Render(title, Fill(paras, values), at)
}

var filledParts = regexp.MustCompile(`^word/(document|header\d*|footer\d*)\.xml$`)

// FillDocx replaces each {Placeholder} in a .docx with its value (none = empty, as Fill does) and leaves the rest of
// the file as it is. title becomes the document's title, which the PDF shows in a browser's tab.
func FillDocx(docx []byte, title string, values map[string]string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		return nil, fmt.Errorf("contract template: not a .docx: %w", err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	hasCore := slices.ContainsFunc(zr.File, func(f *zip.File) bool { return f.Name == corePart })
	for _, f := range zr.File {
		core := f.Name == corePart
		end, declares := coreDeclared[f.Name]
		declares = declares && !hasCore
		if !core && !declares && !filledParts.MatchString(f.Name) {
			if err := zw.Copy(f); err != nil {
				return nil, fmt.Errorf("contract template: %w", err)
			}
			continue
		}
		var part []byte
		if core {
			part = coreProperties(title)
		} else {
			if part, err = readPart(f); err != nil {
				return nil, err
			}
			if declares {
				part = bytes.Replace(part, []byte(end[0]), []byte(end[1]+end[0]), 1)
			} else if part, err = fillPart(part, values); err != nil {
				return nil, fmt.Errorf("contract template: %s: %w", f.Name, err)
			}
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(part); err != nil {
			return nil, err
		}
	}
	if !hasCore {
		w, err := zw.Create(corePart)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(coreProperties(title)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

const corePart = "docProps/core.xml"

// coreDeclared: a file without document properties (Google Docs makes such) names them in these two parts: the end tag
// to write before, and what.
var coreDeclared = map[string][2]string{
	"[Content_Types].xml": {"</Types>", `<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`},
	"_rels/.rels":         {"</Relationships>", `<Relationship Id="rIdCore" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>`},
}

func readPart(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxDocx {
		return nil, errors.New("contract template: document too large")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, maxDocx))
}

// coreProperties replaces the template's own: its title, and the name of whoever wrote the file.
func coreProperties(title string) []byte {
	return []byte(xml.Header + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties"` +
		` xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + escape(title) + `</dc:title><dc:creator>Eduline</dc:creator></cp:coreProperties>`)
}

// textNode is the text of one <w:t>: where it and its start tag are in the part.
type textNode struct {
	tagFrom, tagTo, from, to int
	text                     string
	changed                  bool
}

// between separates two pieces of a paragraph's text with a tab or a line break between them: no placeholder spans it.
const between = "\x00"

// fillPart fills the placeholders of one XML part. Word splits a placeholder over several runs, so a paragraph's text
// is joined to find them; the value goes where the placeholder begins, in that run's style. Only the touched <w:t>
// elements are rewritten.
func fillPart(part []byte, values map[string]string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(part))
	var paras [][]*textNode // the open paragraphs (a text box holds paragraphs inside one)
	var all []*textNode
	var open *textNode
	for {
		from := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		to := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != "w" {
				continue
			}
			switch t.Name.Local {
			case "p":
				paras = append(paras, nil)
			case "t":
				open = &textNode{tagFrom: from, tagTo: to, from: to, to: to}
			case "tab", "br", "cr":
				if n := len(paras); n > 0 {
					paras[n-1] = append(paras[n-1], &textNode{text: between})
				}
			}
		case xml.CharData:
			if open != nil {
				open.text += string(t)
				open.to = to
			}
		case xml.EndElement:
			if t.Name.Space != "w" {
				continue
			}
			switch n := len(paras); t.Name.Local {
			case "t":
				if open != nil && open.text != "" && n > 0 {
					paras[n-1] = append(paras[n-1], open)
					all = append(all, open)
				}
				open = nil
			case "p":
				if n > 0 {
					fillNodes(paras[n-1], values)
					paras = paras[:n-1]
				}
			}
		}
	}
	slices.SortFunc(all, func(a, b *textNode) int { return a.from - b.from })
	var out bytes.Buffer
	at := 0
	for _, n := range all {
		if !n.changed {
			continue
		}
		out.Write(part[at:n.tagFrom])
		out.WriteString(`<w:t xml:space="preserve">`)
		for i, line := range strings.Split(n.text, "\n") {
			if i > 0 {
				out.WriteString(`</w:t><w:br/><w:t xml:space="preserve">`)
			}
			out.WriteString(escape(line))
		}
		at = n.to
	}
	out.Write(part[at:])
	return out.Bytes(), nil
}

func fillNodes(nodes []*textNode, values map[string]string) {
	var joined strings.Builder
	starts := make([]int, len(nodes))
	for i, n := range nodes {
		starts[i] = joined.Len()
		joined.WriteString(n.text)
	}
	s := joined.String()
	// Last first, so the positions before it still hold.
	for _, m := range slices.Backward(placeholder.FindAllStringSubmatchIndex(s, -1)) {
		value := strings.ReplaceAll(values[s[m[2]:m[3]]], "\r\n", "\n")
		for i := len(nodes) - 1; i >= 0; i-- {
			n := nodes[i]
			end := len(s)
			if i+1 < len(nodes) {
				end = starts[i+1]
			}
			from, to := max(m[0], starts[i]), min(m[1], end)
			if from >= to {
				continue
			}
			put := ""
			if from == m[0] {
				put = value
			}
			n.text = n.text[:from-starts[i]] + put + n.text[to-starts[i]:]
			n.changed = true
		}
	}
}

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s)) // a bytes.Buffer never fails
	return b.String()
}
