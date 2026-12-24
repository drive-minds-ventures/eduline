package docxpdf

import (
	"bytes"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
)

// program writes a stand-in for soffice: a script that gets its arguments.
func program(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "soffice")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // It has to be executable.
		t.Fatal(err)
	}
	return path
}

func TestClientAndService(t *testing.T) {
	// The last argument is the document, the one before it the folder for the PDF.
	good := `while [ $# -gt 2 ]; do shift; done; { printf '%%PDF-'; cat "$2"; } > "$1/document.pdf"`
	for name, c := range map[string]struct {
		script string
		want   string
	}{
		"converts":                      {good, "%PDF-word"},
		"fails":                         {"exit 1", ""},
		"makes nothing, as if all well": {"exit 0", ""},
		"makes something else":          {`while [ $# -gt 2 ]; do shift; done; echo no > "$1/document.pdf"`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			srv := httptest.NewServer(Handler(program(t, c.script), dir))
			defer srv.Close()
			pdf, err := Client(srv.URL)(t.Context(), []byte("word"))
			if string(pdf) != c.want || (err == nil) != (c.want != "") {
				t.Fatalf("got %q, %v", pdf, err)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, "doc-*")); len(left) > 0 {
				t.Fatalf("documents left behind: %v", left)
			}
		})
	}
	if _, err := Client("http://127.0.0.1:1")(t.Context(), nil); err == nil {
		t.Fatal("no service, no error")
	}
}

// With LibreOffice here, a real contract.
func TestRealContract(t *testing.T) {
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("LibreOffice isn't installed")
	}
	docx, _, err := contractdoc.TemplateFile("61")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(soffice, t.TempDir()))
	defer srv.Close()
	pdf, err := Client(srv.URL)(t.Context(), docx)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("%d bytes, %v", len(pdf), err)
	}
}
