package contractdoc

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"
)

func docx(t *testing.T, body string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body + `</w:body></w:document>`))
	_ = z.Close()
	return b.Bytes()
}

func TestParseFillRender(t *testing.T) {
	paras, err := Parse(docx(t, `<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Гэрээ</w:t></w:r></w:p>`+
		`<w:p/>`+
		// Word splits a placeholder across runs; the paragraph's text joins them.
		`<w:p><w:r><w:t>Овог: {Contact</w:t></w:r><w:r><w:rPr><w:b w:val="0"/></w:rPr><w:t xml:space="preserve">LastName} </w:t></w:r><w:r><w:t>{Missing}.</w:t></w:r></w:p>`+
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Төлбөр {TotalRaw}</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(paras) != 3 || !paras[0].Bold || paras[0].Align != "C" || paras[1].Bold || paras[1].Align != "J" {
		t.Fatalf("paragraphs: %+v", paras)
	}
	if got := strings.Join(Placeholders(paras), ","); got != "ContactLastName,Missing,TotalRaw" {
		t.Fatalf("placeholders: %s", got)
	}
	filled := Fill(paras, map[string]string{"ContactLastName": "Бат", "TotalRaw": "300000"})
	if filled[1].Text != "Овог: Бат ." || filled[2].Text != "Төлбөр 300000" {
		t.Fatalf("filled: %q / %q", filled[1].Text, filled[2].Text)
	}
	pdf, err := Render("Гэрээ 2026/1", filled, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC))
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("render: %v", err)
	}
}

func TestParseRefusesOtherFiles(t *testing.T) {
	if _, err := Parse([]byte("%PDF-1.4")); err == nil {
		t.Fatal("a PDF parsed as a template")
	}
	if _, err := Parse(docx(t, `<w:p/>`)); err == nil {
		t.Fatal("an empty template parsed")
	}
}
