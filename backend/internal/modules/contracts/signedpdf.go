package contracts

// The signed copy as one PDF: the contract, then a signature page and an audit page (migration 00033). The
// contract is the PDF the student read (a Bitrix24 contract) or the app's own text set as pages (a draft). The
// pages are drawn here; nothing is written onto the contract's own pages, whose layout belongs to the Bitrix24
// template and changes with it.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
)

// The fonts are contractdoc's: the contracts our app makes use the same ones.
var fontRegular, fontBold = contractdoc.FontRegular, contractdoc.FontBold

// Times on the pages are Mongolian time, which has no daylight saving.
var ulaanbaatar = time.FixedZone("UTC+8", 8*3600)

func stamp(t time.Time) string { return t.In(ulaanbaatar).Format("2006.01.02 15:04:05") + " (UTC+8)" }

// Signer is one signature on the copy.
type Signer struct {
	Role      string // student | guardian
	Relation  string // guardian: mother | father | other
	Name      string // the name they typed
	SVG       string // the drawn signature (signIn.svg)
	SignedAt  time.Time
	AccountID string
	Contact   string // the account's phone or e-mail, if any
	IP        string
	UserAgent string
	Hash      string // the hash of the text they were shown
}

// Final is what the signature and audit pages say.
type Final struct {
	ContractID       string
	Title            string
	Version          string
	Hash             string // SHA-256 of the contract as read (text or PDF)
	DealID           *int64
	Sections         []Section // the app's own text; empty for a Bitrix24 PDF
	GuardianRequired bool      // the student was under 18 when they signed
	Student          Signer
	Guardian         *Signer
	BuiltAt          time.Time
}

func (f Final) complete() bool { return !f.GuardianRequired || f.Guardian != nil }

var relationMN = map[string]string{"mother": "эх", "father": "эцэг", "other": "асран хамгаалагч"}

const (
	pageMargin = 20.0
	fontName   = "dejavu"
)

// BuildSignedPDF returns the signed copy: original (the PDF the student read; nil for the app's own text, which is
// set from f.Sections), then the signature and audit pages.
func BuildSignedPDF(ctx context.Context, f Final, original []byte) ([]byte, error) {
	// Relaxed validation: Bitrix24's converter writes PDFs that strict mode can reject.
	// Stateless: pdfcpu would otherwise read and write a config folder under the user's home.
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return nil, fmt.Errorf("signed contract: pdfcpu configuration: %w", err)
	}
	conf.ValidationMode = model.ValidationRelaxed
	pdf := fpdf.NewCustom(&fpdf.InitType{OrientationStr: "P", UnitStr: "mm", Size: pageSize(ctx, original, conf)})
	pdf.AddUTF8FontFromBytes(fontName, "", fontRegular)
	pdf.AddUTF8FontFromBytes(fontName, "B", fontBold)
	pdf.SetMargins(pageMargin, pageMargin, pageMargin)
	pdf.SetAutoPageBreak(true, pageMargin)
	pdf.SetTitle(f.Title, true)
	pdf.SetCreator("Eduline", true)
	pdf.SetCreationDate(f.BuiltAt)
	pdf.SetModificationDate(f.BuiltAt)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont(fontName, "", 7)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 4, "Гэрээ "+f.ContractID, "", 0, "L", false, 0, "")
	})

	if original == nil {
		textPages(pdf, f)
	}
	signaturePage(pdf, f)
	auditPage(pdf, f)
	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("signed contract: draw pages: %w", err)
	}
	var pages bytes.Buffer
	if err := pdf.Output(&pages); err != nil {
		return nil, fmt.Errorf("signed contract: draw pages: %w", err)
	}
	if original == nil {
		return pages.Bytes(), nil
	}

	// Append the pages to the contract: its own are copied, not changed.
	var out bytes.Buffer
	rs := []io.ReadSeeker{bytes.NewReader(original), bytes.NewReader(pages.Bytes())}
	if err := api.MergeRaw(ctx, rs, &out, false, conf); err != nil {
		return nil, fmt.Errorf("signed contract: append pages to the contract PDF: %w", err)
	}
	return out.Bytes(), nil
}

// pageSize is the size, in mm, of the contract's own first page, so that a printout is even: Bitrix24's contracts are
// Letter. A4 for the app's own text, a page that can't be read and one lying on its side.
func pageSize(ctx context.Context, original []byte, conf *model.Configuration) fpdf.SizeType {
	a4 := fpdf.SizeType{Wd: 210, Ht: 297}
	if original == nil {
		return a4
	}
	dims, err := api.PageDims(ctx, bytes.NewReader(original), conf)
	if err != nil || len(dims) == 0 {
		return a4
	}
	const mm = 25.4 / 72
	size := fpdf.SizeType{Wd: dims[0].Width * mm, Ht: dims[0].Height * mm}
	if size.Wd < 180 || size.Ht < size.Wd {
		return a4
	}
	return size
}

// textPages sets the app's own contract text (a draft), as the student read it in the app.
func textPages(pdf *fpdf.Fpdf, f Final) {
	pdf.AddPage()
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont(fontName, "B", 15)
	pdf.MultiCell(0, 8, f.Title, "", "C", false)
	pdf.Ln(4)
	for _, s := range f.Sections {
		pdf.SetFont(fontName, "B", 11)
		pdf.MultiCell(0, 6, s.Heading, "", "L", false)
		pdf.Ln(1)
		pdf.SetFont(fontName, "", 10)
		for _, p := range s.Paragraphs {
			pdf.MultiCell(0, 5, p, "", "J", false)
			pdf.Ln(1.5)
		}
		pdf.Ln(2)
	}
	pdf.SetFont(fontName, "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(0, 4, "Хувилбар "+f.Version, "", "L", false)
}

func heading(pdf *fpdf.Fpdf, title string, f Final) {
	pdf.AddPage()
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont(fontName, "B", 15)
	pdf.MultiCell(0, 8, title, "", "L", false)
	pdf.SetFont(fontName, "", 10)
	pdf.MultiCell(0, 5, f.Title, "", "L", false)
	pdf.Ln(2)
	pdf.SetDrawColor(11, 31, 77)
	pdf.SetLineWidth(0.4)
	w, _ := pdf.GetPageSize()
	pdf.Line(pageMargin, pdf.GetY(), w-pageMargin, pdf.GetY())
	pdf.Ln(5)
}

func signaturePage(pdf *fpdf.Fpdf, f Final) {
	heading(pdf, "Гарын үсгийн хуудас", f)
	pdf.SetFont(fontName, "", 10)
	pdf.MultiCell(0, 5, "Доорх талууд дээрх гэрээг Eduline аппаар уншиж, нэрээ бичиж, гарын үсгээ зурж цахимаар баталгаажуулсан. "+
		"Гарын үсэг бүрийн бүртгэлийг дараагийн хуудаснаас харна уу.", "", "L", false)
	pdf.Ln(6)

	signatureBlock(pdf, "Үйлчлүүлэгч (Суралцагч)", &f.Student, "")
	if f.GuardianRequired || f.Guardian != nil {
		label := "Эцэг, эх эсвэл хууль ёсны асран хамгаалагч"
		if f.Guardian != nil && relationMN[f.Guardian.Relation] != "" {
			label = "Эцэг, эх, асран хамгаалагч (" + relationMN[f.Guardian.Relation] + ")"
		}
		signatureBlock(pdf, label, f.Guardian, "Суралцагч 18 нас хүрээгүй тул эцэг, эх эсвэл асран хамгаалагч хамт баталгаажуулна. Хүлээгдэж байна.")
	}
}

// signatureBlock draws one party: the label, the drawn signature in a box, and the name and time beside it. s nil:
// not signed yet, pending says so.
func signatureBlock(pdf *fpdf.Fpdf, label string, s *Signer, pending string) {
	const boxW, boxH = 80.0, 36.0
	pageW, pageH := pdf.GetPageSize()
	if pdf.GetY()+boxH+16 > pageH-pageMargin {
		pdf.AddPage()
	}
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont(fontName, "B", 11)
	pdf.MultiCell(0, 6, label, "", "L", false)
	pdf.Ln(1)

	x, y := pageMargin, pdf.GetY()
	pdf.SetDrawColor(190, 190, 190)
	pdf.SetLineWidth(0.2)
	pdf.Rect(x, y, boxW, boxH, "D")
	if s != nil {
		drawSignature(pdf, s.SVG, x+3, y+3, boxW-6, boxH-6)
	}

	pdf.SetXY(x+boxW+6, y)
	textW := pageW - 2*pageMargin - boxW - 6
	if s == nil {
		pdf.SetFont(fontName, "", 9)
		pdf.SetTextColor(150, 90, 0)
		pdf.MultiCell(textW, 5, pending, "", "L", false)
	} else {
		field := func(k, v string) {
			pdf.SetX(x + boxW + 6)
			pdf.SetFont(fontName, "", 8)
			pdf.SetTextColor(110, 110, 110)
			pdf.MultiCell(textW, 4, k, "", "L", false)
			pdf.SetX(x + boxW + 6)
			pdf.SetFont(fontName, "", 10)
			pdf.SetTextColor(0, 0, 0)
			pdf.MultiCell(textW, 5, v, "", "L", false)
			pdf.Ln(1)
		}
		field("Нэр", s.Name)
		field("Гарын үсэг зурсан", stamp(s.SignedAt))
	}
	pdf.SetY(y + boxH + 8)
}

var (
	svgViewBox = regexp.MustCompile(`viewBox="0 0 ([0-9]+) ([0-9]+)"`)
	svgPath    = regexp.MustCompile(` d="([ML0-9., \-]+)"`)
)

// strokes reads back the path signIn.svg wrote: absolute M (start a stroke) and L (line to) commands only.
func strokes(svg string) (w, h float64, out [][][2]float64, err error) {
	vb := svgViewBox.FindStringSubmatch(svg)
	d := svgPath.FindStringSubmatch(svg)
	if vb == nil || d == nil {
		return 0, 0, nil, errors.New("signature: not an app signature")
	}
	w, _ = strconv.ParseFloat(vb[1], 64)
	h, _ = strconv.ParseFloat(vb[2], 64)
	fields := strings.FieldsFunc(strings.NewReplacer("M", " M ", "L", " L ").Replace(d[1]), func(r rune) bool { return r == ' ' || r == ',' })
	var cmd string
	var nums []float64
	for _, t := range fields {
		if t == "M" || t == "L" {
			cmd = t
			continue
		}
		n, perr := strconv.ParseFloat(t, 64)
		if perr != nil {
			return 0, 0, nil, fmt.Errorf("signature: %q", t)
		}
		nums = append(nums, n)
		if len(nums) < 2 {
			continue
		}
		p := [2]float64{nums[0], nums[1]}
		nums = nums[:0]
		if cmd == "M" || len(out) == 0 {
			out = append(out, [][2]float64{p})
			cmd = "L" // further pairs after M are lines, as in SVG
			continue
		}
		out[len(out)-1] = append(out[len(out)-1], p)
	}
	return w, h, out, nil
}

// drawSignature draws the signature into the box, keeping its proportions.
func drawSignature(pdf *fpdf.Fpdf, svg string, x, y, w, h float64) {
	vw, vh, lines, err := strokes(svg)
	if err != nil || vw <= 0 || vh <= 0 {
		return
	}
	scale := min(w/vw, h/vh)
	ox, oy := x+(w-vw*scale)/2, y+(h-vh*scale)/2
	pdf.SetDrawColor(11, 31, 77)
	pdf.SetLineWidth(0.5)
	pdf.SetLineCapStyle("round")
	pdf.SetLineJoinStyle("round")
	for _, s := range lines {
		if len(s) == 1 { // a dot
			pdf.Circle(ox+s[0][0]*scale, oy+s[0][1]*scale, 0.25, "F")
			continue
		}
		for i := 1; i < len(s); i++ {
			pdf.Line(ox+s[i-1][0]*scale, oy+s[i-1][1]*scale, ox+s[i][0]*scale, oy+s[i][1]*scale)
		}
	}
}

func auditPage(pdf *fpdf.Fpdf, f Final) {
	heading(pdf, "Баталгаажуулалтын бүртгэл", f)
	status := "Бүх гарын үсэг зурагдсан"
	if !f.complete() {
		status = "Эцэг, эх эсвэл асран хамгаалагчийн гарын үсэг хүлээгдэж байна"
	}
	deal := "-"
	if f.DealID != nil {
		deal = strconv.FormatInt(*f.DealID, 10)
	}
	table(pdf, [][2]string{
		{"Гэрээ", f.Title},
		{"Гэрээний дугаар (Eduline)", f.ContractID},
		{"Хувилбар", f.Version},
		{"Bitrix24 хэлцэл", deal},
		{"Уншуулсан баримтын SHA-256", f.Hash},
		{"Төлөв", status},
		{"Энэ хувийг үүсгэсэн", stamp(f.BuiltAt)},
	})

	events := []*Signer{&f.Student}
	if f.Guardian != nil {
		events = append(events, f.Guardian)
	}
	for i, s := range events {
		pdf.Ln(4)
		pdf.SetFont(fontName, "B", 11)
		pdf.SetTextColor(0, 0, 0)
		what := "Суралцагч гэрээг уншиж, гарын үсэг зурав"
		if s.Role == "guardian" {
			what = "Эцэг, эх, асран хамгаалагч гэрээг хамт баталгаажуулав"
			if r := relationMN[s.Relation]; r != "" {
				what += " (" + r + ")"
			}
		}
		pdf.MultiCell(0, 6, fmt.Sprintf("%d. %s", i+1, what), "", "L", false)
		pdf.Ln(1)
		match := "Тийм: гарын үсэг зурах үед харуулсан баримт дээрх SHA-256-тай таарна"
		if s.Hash != f.Hash {
			match = "Үгүй: " + s.Hash
		}
		table(pdf, [][2]string{
			{"Огноо, цаг", stamp(s.SignedAt)},
			{"Бичсэн нэр", s.Name},
			{"Eduline бүртгэл", s.AccountID},
			{"Утас / и-мэйл", orDash(s.Contact)},
			{"IP хаяг", orDash(s.IP)},
			{"Төхөөрөмж", orDash(s.UserAgent)},
			{"Ижил баримт", match},
		})
	}

	pdf.Ln(6)
	pdf.SetFont(fontName, "", 8)
	pdf.SetTextColor(90, 90, 90)
	pdf.MultiCell(0, 4, "Гарын үсэг зурахад Eduline систем тухайн хүнд харуулсан гэрээний SHA-256 хэшийг хадгалж, "+
		"гарын үсэг зурах хүсэлтэд ирсэн хэштэй тулгаж шалгасан. Гэрээг өөрчилбөл хэш нь өөрчлөгдөнө. "+
		"Энэ хуудсыг Eduline систем автоматаар үүсгэсэн; гарын үсэг, бүртгэлийн эх хувь Eduline-ий мэдээллийн санд хадгалагдана.", "", "L", false)
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// table draws label/value rows; long values (hashes, user agents) wrap within their column.
func table(pdf *fpdf.Fpdf, rows [][2]string) {
	const labelW = 52.0
	pageW, pageH := pdf.GetPageSize()
	valueW := pageW - 2*pageMargin - labelW
	for _, r := range rows {
		pdf.SetFont(fontName, "", 9)
		n := max(len(pdf.SplitText(r[0], labelW-2)), len(pdf.SplitText(r[1], valueW-2)), 1)
		h := float64(n)*4.5 + 2
		if pdf.GetY()+h > pageH-pageMargin {
			pdf.AddPage()
		}
		x, y := pageMargin, pdf.GetY()
		pdf.SetDrawColor(220, 220, 220)
		pdf.SetLineWidth(0.2)
		pdf.Line(x, y+h, x+labelW+valueW, y+h)
		pdf.SetXY(x, y+1)
		pdf.SetTextColor(110, 110, 110)
		pdf.MultiCell(labelW-2, 4.5, r[0], "", "L", false)
		pdf.SetXY(x+labelW, y+1)
		pdf.SetTextColor(0, 0, 0)
		pdf.MultiCell(valueW, 4.5, r[1], "", "L", false)
		pdf.SetY(y + h)
	}
}
