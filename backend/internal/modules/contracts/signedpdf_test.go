package contracts_test

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
)

func pageCount(t *testing.T, pdf []byte) int {
	t.Helper()
	n, err := api.PageCount(context.Background(), bytes.NewReader(pdf), nil)
	if err != nil {
		t.Fatalf("page count: %v", err)
	}
	return n
}

// dump writes the PDF under $CONTRACT_PDF_DIR, to look at by eye.
func dump(t *testing.T, name string, pdf []byte) {
	if dir := os.Getenv("CONTRACT_PDF_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, name), pdf, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

const sigSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 160" width="320" height="160">` +
	`<path d="M20 120 L60 40 L90 110 L130 50 L170 115 M200 80 L290 82 M240 30" fill="none"/></svg>`

func final(guardian bool) contracts.Final {
	at := time.Date(2026, 12, 15, 6, 30, 0, 0, time.UTC)
	deal := int64(4521)
	f := contracts.Final{
		ContractID: "6f1c2c1e-6d0e-4f43-9a55-2a8f0c7c4b11", Title: "Сөүл салбарын гэрээ - Шууд батлах 2026/1305",
		Version: "bitrix-812", Hash: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", DealID: &deal,
		GuardianRequired: true, BuiltAt: at.Add(time.Hour),
		Student: contracts.Signer{Role: "student", Name: "Бат Болд", SVG: sigSVG, SignedAt: at, AccountID: "0b6e…",
			Contact: "+97699112233", IP: "203.0.113.7", UserAgent: "Eduline/1.4 (iPhone; iOS 19.1) okhttp-like long user agent string that has to wrap",
			Hash: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"},
	}
	if guardian {
		f.Guardian = &contracts.Signer{Role: "guardian", Relation: "mother", Name: "Сараа Дорж", SVG: sigSVG, SignedAt: at.Add(30 * time.Minute),
			AccountID: "77aa…", Contact: "+97688001122", IP: "203.0.113.9", UserAgent: "Eduline/1.4 (Android 16)", Hash: f.Hash}
	}
	return f
}

// A Bitrix24 contract: its pages come first and stay as they were, then the signature and audit pages.
func TestBuildSignedPDFAppendsPages(t *testing.T) {
	orig := fpdf.New("P", "mm", "Letter", "")
	for range 3 {
		orig.AddPage()
		orig.SetFont("Helvetica", "", 12)
		orig.Cell(40, 10, "contract page")
	}
	var b bytes.Buffer
	if err := orig.Output(&b); err != nil {
		t.Fatal(err)
	}

	for _, guardian := range []bool{false, true} {
		out, err := contracts.BuildSignedPDF(context.Background(), final(guardian), b.Bytes())
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		if n := pageCount(t, out); n != 5 {
			t.Fatalf("guardian=%v: want 3 contract pages + signature + audit = 5, got %d", guardian, n)
		}
		dims, err := api.PageDims(t.Context(), bytes.NewReader(out), model.NewDefaultConfiguration())
		if err != nil {
			t.Fatal(err)
		}
		for i, d := range dims { // our pages are the contract's size, so the whole prints on one paper
			if math.Abs(d.Width-dims[0].Width) > 1 || math.Abs(d.Height-dims[0].Height) > 1 {
				t.Fatalf("page %d is %v, the contract is %v", i+1, d, dims[0])
			}
		}
		if guardian {
			dump(t, "bitrix-cosigned.pdf", out)
		} else {
			dump(t, "bitrix-pending.pdf", out)
		}
	}
}

// The app's own text has no PDF: it is set as pages ahead of the signature and audit pages.
func TestBuildSignedPDFFromText(t *testing.T) {
	f := final(false)
	f.GuardianRequired = false
	f.Version = contracts.TemplateVersion
	doc, err := contracts.Render(contracts.Party{FirstName: "Болд", LastName: "Бат", Group: "higher"}, f.BuiltAt)
	if err != nil {
		t.Fatal(err)
	}
	f.Sections = doc.Sections
	out, err := contracts.BuildSignedPDF(context.Background(), f, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if n := pageCount(t, out); n < 3 {
		t.Fatalf("want text + signature + audit pages, got %d", n)
	}
	dump(t, "own-text-adult.pdf", out)
}
