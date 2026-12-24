package contractdoc

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// The contracts, and whether the director signs them: the Seoul one names only the branch's consultant.
var sealed = map[string]bool{"53": false, "55": true, "61": true, "63": true}

// The repository is public: a contract's file has a blank picture where the stamp and signature go, and no other.
func TestTemplatesSealIsBlank(t *testing.T) {
	for id, signs := range sealed {
		raw, ok, err := TemplateFile(id)
		if err != nil || !ok {
			t.Fatal(id, ok, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(id, err)
		}
		want := map[string]bool{stampPart: true}
		if signs {
			want[signaturePart] = true
		}
		for _, f := range zr.File {
			if !strings.HasPrefix(f.Name, "word/media/") {
				continue
			}
			img, err := png.Decode(strings.NewReader(partOf(t, raw, f.Name)))
			if err != nil {
				t.Fatal(id, f.Name, err)
			}
			if !want[f.Name] || img.Bounds().Dx() != 1 || img.Bounds().Dy() != 1 {
				t.Errorf("template %s: %s is a real picture: take it out before committing", id, f.Name)
			}
			delete(want, f.Name)
		}
		for name := range want {
			t.Errorf("template %s: no blank %s, so it would print without it", id, name)
		}
	}
}

// picture is a w×h PNG in one colour, with a transparent edge of a quarter on every side.
func picture(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := h / 4; y < h-h/4; y++ {
		for x := w / 4; x < w-w/4; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// companyFile is a contract with the given pictures in its text, each cropped by a quarter on every side, as Google
// Docs writes them.
func companyFile(t *testing.T, sizes [][2]string, pictures ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	add := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	doc, rels := "", ""
	for i, p := range pictures {
		id := string(rune('a' + i))
		doc += `<w:drawing><wp:anchor><wp:extent cx="` + sizes[i][0] + `" cy="` + sizes[i][1] + `"/><a:graphic><a:graphicData><pic:pic><pic:blipFill>` +
			`<a:blip r:embed="` + id + `"/><a:srcRect l="25000" t="25000" r="25000" b="25000"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:anchor></w:drawing>`
		rels += `<Relationship Id="` + id + `" Target="media/` + id + `.png"/>`
		add("word/media/"+id+".png", string(p))
	}
	add("word/document.xml", `<w:document><w:body>`+doc+`</w:body></w:document>`)
	add("word/_rels/document.xml.rels", `<Relationships>`+rels+`</Relationships>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSeal(t *testing.T) {
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	square, wide := [2]string{"100", "100"}, [2]string{"200", "100"}
	// In either order: the wide one is the signature.
	seal, err := SealFrom(companyFile(t, [][2]string{wide, square}, picture(t, 80, 40, blue), picture(t, 40, 40, red)))
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, raw []byte, w, h int, c color.NRGBA) {
		t.Helper()
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(name, err)
		}
		if img.Bounds().Dx() != w || img.Bounds().Dy() != h || color.NRGBAModel.Convert(img.At(0, 0)) != c {
			t.Errorf("%s: %v, first pixel %v", name, img.Bounds(), img.At(0, 0))
		}
	}
	check("stamp", seal.Stamp, 20, 20, red)
	check("signature", seal.Signature, 40, 20, blue)
	if _, err := SealFrom(companyFile(t, [][2]string{square}, picture(t, 40, 40, red))); err == nil {
		t.Error("a file with one picture was taken")
	}

	var given []byte
	convert := func(_ context.Context, docx []byte) ([]byte, error) { given = docx; return []byte("%PDF-"), nil }
	store := storage.NewMemory()
	make := func(id string, s storage.Store) error {
		given = nil
		_, _, err := PDF(t.Context(), WithSeal(convert, s), id, "Гэрээ", Sample(id, time.Now(), nil))
		return err
	}
	raw, _, _ := TemplateFile("55")
	if err := make("55", store); err != nil || partOf(t, given, stampPart) != partOf(t, raw, stampPart) {
		t.Fatalf("nothing stored: want the contract without a stamp, got %v", err)
	}
	if err := StoreSeal(t.Context(), store, seal); err != nil {
		t.Fatal(err)
	}
	for id, signs := range sealed {
		if err := make(id, store); err != nil {
			t.Fatal(id, err)
		}
		if partOf(t, given, stampPart) != string(seal.Stamp) || (signs && partOf(t, given, signaturePart) != string(seal.Signature)) {
			t.Errorf("template %s: made without the stored stamp or signature", id)
		}
	}
	// Storage is down: no contract, rather than one without the stamp. One with no place for it doesn't ask.
	if err := make("55", brokenStore{store}); !errors.Is(err, ErrConvert) || given != nil {
		t.Errorf("storage down: %v", err)
	}
	if err := make("21", brokenStore{store}); err != nil {
		t.Errorf("a document without a stamp: %v", err)
	}
}

type brokenStore struct{ *storage.Memory }

func (brokenStore) Get(context.Context, string, int64) ([]byte, error) {
	return nil, errors.New("down")
}

// CONTRACT_SAMPLES=<dir> CONTRACT_SEAL=<the company's .docx> go test -run TestWriteSealedSamples ./internal/contractdoc
// writes the contracts as PDFs with that file's stamp and signature, to look at after a template changes.
func TestWriteSealedSamples(t *testing.T) {
	dir, from := os.Getenv("CONTRACT_SAMPLES"), os.Getenv("CONTRACT_SEAL")
	if dir == "" || from == "" {
		t.Skip("CONTRACT_SAMPLES and CONTRACT_SEAL are not set")
	}
	raw, err := os.ReadFile(from) //nolint:gosec // The developer's own file.
	if err != nil {
		t.Fatal(err)
	}
	seal, err := SealFrom(raw)
	if err != nil {
		t.Fatal(err)
	}
	store := storage.NewMemory()
	if err := StoreSeal(t.Context(), store, seal); err != nil {
		t.Fatal(err)
	}
	for id := range sealed {
		convert := func(ctx context.Context, docx []byte) ([]byte, error) {
			file := filepath.Join(dir, id+"-sealed.docx")
			if err := os.WriteFile(file, docx, 0o600); err != nil {
				return nil, err
			}
			return nil, exec.CommandContext(ctx, "soffice", "--headless", "--convert-to", "pdf", "--outdir", dir, file).Run()
		}
		if _, _, err := PDF(t.Context(), WithSeal(convert, store), id, "Гэрээ", Sample(id, time.Now(), nil)); err != nil {
			t.Fatal(id, err)
		}
	}
}
