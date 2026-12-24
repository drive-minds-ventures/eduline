package contractdoc

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func partOf(t *testing.T, docx []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFillDocx(t *testing.T) {
	fill := func(body string, values map[string]string) string {
		t.Helper()
		out, err := FillDocx(docx(t, body), "Гэрээ", values)
		if err != nil {
			t.Fatal(err)
		}
		s := partOf(t, out, "word/document.xml")
		return s[strings.Index(s, "<w:body>")+len("<w:body>") : strings.Index(s, "</w:body>")]
	}
	for name, c := range map[string]struct{ body, want string }{
		"in one run": {`<w:p><w:r><w:t>Нэр: {Name}!</w:t></w:r></w:p>`,
			`<w:p><w:r><w:t xml:space="preserve">Нэр: Бат!</w:t></w:r></w:p>`},
		"split over runs, in the first one's style": {`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>№ {Na</w:t></w:r><w:proofErr/><w:r><w:t>m</w:t></w:r><w:r><w:t>e} / {Id}</w:t></w:r></w:p>`,
			`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">№ Бат</w:t></w:r><w:proofErr/><w:r><w:t xml:space="preserve"></w:t></w:r><w:r><w:t xml:space="preserve"> / 7</w:t></w:r></w:p>`},
		"no value": {`<w:p><w:r><w:t>[{Missing}]</w:t></w:r></w:p>`, `<w:p><w:r><w:t xml:space="preserve">[]</w:t></w:r></w:p>`},
		"a value is text, never markup": {`<w:p><w:r><w:t>{Bad}</w:t></w:r></w:p>`,
			`<w:p><w:r><w:t xml:space="preserve">&lt;w:p&gt; &amp; {Name}</w:t></w:r></w:p>`},
		"a value of two lines": {`<w:p><w:r><w:t>{Lines}</w:t></w:r></w:p>`,
			`<w:p><w:r><w:t xml:space="preserve">a</w:t><w:br/><w:t xml:space="preserve">b</w:t></w:r></w:p>`},
		"not across a tab or paragraphs": {`<w:p><w:r><w:t>{Na</w:t><w:tab/><w:t>me}</w:t></w:r></w:p><w:p><w:r><w:t>{Id</w:t></w:r></w:p><w:p><w:r><w:t>}</w:t></w:r></w:p>`,
			`<w:p><w:r><w:t>{Na</w:t><w:tab/><w:t>me}</w:t></w:r></w:p><w:p><w:r><w:t>{Id</w:t></w:r></w:p><w:p><w:r><w:t>}</w:t></w:r></w:p>`},
		"nothing to fill stays byte for byte": {`<w:p><w:r><w:t>a &amp; b</w:t></w:r></w:p>`, `<w:p><w:r><w:t>a &amp; b</w:t></w:r></w:p>`},
	} {
		if got := fill(c.body, map[string]string{"Name": "Бат", "Id": "7", "Bad": "<w:p> & {Name}", "Lines": "a\r\nb"}); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
	if _, err := FillDocx([]byte("%PDF-1.4"), "", nil); err == nil {
		t.Error("a PDF filled as a template")
	}
}

var templateIDs = []string{"21", "35", "53", "55", "61", "63"}

// Every file we have, filled in: the same wording as the text we fill for the app, and no placeholder left.
func TestFillDocxTemplates(t *testing.T) {
	at := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for _, id := range templateIDs {
		raw, ok, err := TemplateFile(id)
		if err != nil || !ok {
			t.Fatal(id, ok, err)
		}
		values := Sample(id, at, nil)
		filled, err := FillDocx(raw, "Гэрээ", values)
		if err != nil {
			t.Fatal(id, err)
		}
		got, err := Parse(filled)
		if err != nil {
			t.Fatal(id, err)
		}
		paras, _, err := Template(id)
		if err != nil {
			t.Fatal(id, err)
		}
		words := func(paras []Para) string {
			var all []string
			for _, p := range paras {
				all = append(all, strings.Fields(p.Text)...)
			}
			return strings.Join(all, " ")
		}
		if g, w := words(got), words(Fill(paras, values)); g != w {
			t.Errorf("template %s: the filled file reads differently:\n%s\n--\n%s", id, g, w)
		}
		if p := Placeholders(got); len(p) > 0 {
			t.Errorf("template %s: %v left", id, p)
		}
	}
}

func TestPDFNeverFallsBack(t *testing.T) {
	down := func(context.Context, []byte) ([]byte, error) { return nil, errors.New("down") }
	if _, err := PDFOrText(t.Context(), down, "61", "Гэрээ", nil, time.Now()); !errors.Is(err, ErrConvert) {
		t.Fatalf("want ErrConvert, got %v", err)
	}
	pdf, err := PDFOrText(t.Context(), nil, "61", "Гэрээ", nil, time.Now())
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("without a converter: %v", err)
	}
}

// CONTRACT_SAMPLES=<dir> go test -run TestWriteSamples ./internal/contractdoc writes each template filled in, as .docx
// and (with LibreOffice here) as the PDF students get, to look at after a template changes.
func TestWriteSamples(t *testing.T) {
	dir := os.Getenv("CONTRACT_SAMPLES")
	if dir == "" {
		t.Skip("CONTRACT_SAMPLES is not set")
	}
	for _, id := range templateIDs {
		raw, _, _ := TemplateFile(id)
		filled, err := FillDocx(raw, "Гэрээ", Sample(id, time.Now(), nil))
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, id+".docx")
		if err := os.WriteFile(file, filled, 0o600); err != nil {
			t.Fatal(err)
		}
		if soffice, err := exec.LookPath("soffice"); err == nil {
			if out, err := exec.CommandContext(t.Context(), soffice, "--headless", "--convert-to", "pdf", "--outdir", dir, file).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
	}
}
