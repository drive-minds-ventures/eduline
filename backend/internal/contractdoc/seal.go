package contractdoc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"log/slog"
	"path"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// Seal is the company's stamp and the director's signature, as PNGs. The repository is public, so they are never in
// it: the contracts' Word files have a blank picture where each goes (stampPart, signaturePart), and the real ones are
// in the private object storage, put there once with `eduline contract-seal`. Move or resize the blank pictures in the
// Word file to change where they print.
type Seal struct {
	Stamp     []byte `json:"stamp"`
	Signature []byte `json:"signature"`
}

const (
	stampPart     = "word/media/stamp.png"
	signaturePart = "word/media/signature.png"

	sealKey = "contract-seal/seal.json"
	maxSeal = 10 << 20
)

// WithSeal is convert with the stored stamp and signature put in the contract first. None stored yet: the contract is
// made without them. Storage that doesn't answer is a failure: a contract is signed once, so it waits.
func WithSeal(convert Convert, store storage.Store) Convert {
	return func(ctx context.Context, docx []byte) ([]byte, error) {
		zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
		if err != nil {
			return nil, err
		}
		if !hasSealPlace(zr) || !storage.Configured(store) {
			return convert(ctx, docx)
		}
		raw, err := store.Get(ctx, sealKey, maxSeal)
		if errors.Is(err, storage.ErrNotFound) {
			slog.WarnContext(ctx, "contract: no stamp and signature stored, made without them (eduline contract-seal)")
			return convert(ctx, docx)
		}
		if err != nil {
			return nil, fmt.Errorf("stamp and signature: %w", err)
		}
		var s Seal
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("stamp and signature: %w", err)
		}
		if docx, err = s.put(zr); err != nil {
			return nil, fmt.Errorf("stamp and signature: %w", err)
		}
		return convert(ctx, docx)
	}
}

// StoreSeal keeps the stamp and signature for every contract made from now on, in place of the ones before.
func StoreSeal(ctx context.Context, store storage.Store, s Seal) error {
	if !storage.Configured(store) {
		return errors.New("no object storage set up (S3_ENDPOINT)")
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return store.Put(ctx, sealKey, bytes.NewReader(raw), int64(len(raw)), "application/json")
}

func hasSealPlace(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if f.Name == stampPart || f.Name == signaturePart {
			return true
		}
	}
	return false
}

// put writes the file again with the blank pictures replaced.
func (s Seal) put(zr *zip.Reader) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		var picture []byte
		switch f.Name {
		case stampPart:
			picture = s.Stamp
		case signaturePart:
			picture = s.Signature
		}
		if len(picture) == 0 {
			if err := zw.Copy(f); err != nil {
				return nil, err
			}
			continue
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(picture); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// sealPicture is one picture of a Word file's text: its size on the page, its relationship, and what Word crops off
// each side, in 1/100,000 of the picture.
type sealPicture struct {
	Extent struct {
		CX int64 `xml:"cx,attr"`
		CY int64 `xml:"cy,attr"`
	} `xml:"extent"`
	Fill struct {
		Blip struct {
			Embed string `xml:"embed,attr"`
		} `xml:"blip"`
		Crop struct {
			L int `xml:"l,attr"`
			T int `xml:"t,attr"`
			R int `xml:"r,attr"`
			B int `xml:"b,attr"`
		} `xml:"srcRect"`
	} `xml:"graphic>graphicData>pic>blipFill"`
}

// SealFrom reads the stamp and signature out of one of the company's own contracts (.docx). It has to have exactly two
// pictures in its text (a logo in the header doesn't count): the wide one is the signature.
func SealFrom(docx []byte) (Seal, error) {
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		return Seal{}, fmt.Errorf("not a .docx: %w", err)
	}
	parts := map[string]*zip.File{}
	for _, f := range zr.File {
		parts[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f := parts[name]
		if f == nil {
			return nil, fmt.Errorf("no %s in the file", name)
		}
		return readPart(f)
	}
	document, err := read("word/document.xml")
	if err != nil {
		return Seal{}, err
	}
	pictures, err := sealPictures(document)
	if err != nil {
		return Seal{}, err
	}
	if len(pictures) != 2 {
		return Seal{}, fmt.Errorf("want two pictures in the text, the stamp and the signature; it has %d", len(pictures))
	}
	stamp, signature := pictures[0], pictures[1]
	if stamp.Extent.CX*signature.Extent.CY > signature.Extent.CX*stamp.Extent.CY {
		stamp, signature = signature, stamp
	}
	rawRels, err := read("word/_rels/document.xml.rels")
	if err != nil {
		return Seal{}, err
	}
	var rels struct {
		Relationship []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		}
	}
	if err := xml.Unmarshal(rawRels, &rels); err != nil {
		return Seal{}, err
	}
	load := func(p sealPicture) ([]byte, error) {
		for _, rel := range rels.Relationship {
			if rel.ID == p.Fill.Blip.Embed {
				raw, err := read(path.Join("word", rel.Target))
				if err != nil {
					return nil, err
				}
				return cropped(raw, p)
			}
		}
		return nil, fmt.Errorf("picture %q isn't in the file", p.Fill.Blip.Embed)
	}
	var s Seal
	if s.Stamp, err = load(stamp); err != nil {
		return Seal{}, fmt.Errorf("stamp: %w", err)
	}
	if s.Signature, err = load(signature); err != nil {
		return Seal{}, fmt.Errorf("signature: %w", err)
	}
	return s, nil
}

func sealPictures(document []byte) ([]sealPicture, error) {
	var all []sealPicture
	dec := xml.NewDecoder(bytes.NewReader(document))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return all, nil
		}
		if err != nil {
			return nil, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok || (start.Name.Local != "anchor" && start.Name.Local != "inline") {
			continue
		}
		var p sealPicture
		if err := dec.DecodeElement(&p, &start); err != nil {
			return nil, err
		}
		if p.Fill.Blip.Embed != "" { // a drawn shape has none
			all = append(all, p)
		}
	}
}

// cropped is the part of the PNG that Word shows.
func cropped(raw []byte, p sealPicture) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("not a PNG: %w", err)
	}
	b, c := src.Bounds(), p.Fill.Crop
	at := func(size, part int) int { return size * part / 100_000 }
	keep := image.Rect(b.Min.X+at(b.Dx(), c.L), b.Min.Y+at(b.Dy(), c.T), b.Max.X-at(b.Dx(), c.R), b.Max.Y-at(b.Dy(), c.B)).Intersect(b)
	if keep.Empty() {
		return nil, errors.New("nothing of the picture is shown")
	}
	dst := image.NewNRGBA(image.Rect(0, 0, keep.Dx(), keep.Dy()))
	draw.Draw(dst, dst.Bounds(), src, keep.Min, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
