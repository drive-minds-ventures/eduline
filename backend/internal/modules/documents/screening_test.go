package documents

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/migrations"
)

func TestScreen(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct{ req, text, want string }{
		{"passport", "Passport application form\nExpiry 2030-01-01", "type"},
		{"passport", "Passport\nExpiry 2999-01-01", "implausible"},
		{"passport", "Passport\nExpiry 2030-01-01 01/02/2020", "unclear"},
		{"passport", "Passport\nExpiry 2030-01-01 2 Feb 2020", "unclear"},
		{"1046:1:passport", "Passport\nExpiry 2030-01-01", "visa"},
		{"school:шагнал ажлын тодорхойлолт", "test", "achievement"},
		{"1050:11:Банкны баталгаа- 20,000,000W /Тэнцэхийн өмнө/", "test", "finance"},
		{"passport", "Passport\nDate of birth 1990-01-01\nExpiry 20 DEC 2026", "date_ok"},
		{"passport", "Passport\nExpiry 2026/12/19", "expired"},
		{"passport", "Паспорт\nДуусах огноо 2027 оны 1 сарын 5", "date_ok"},
		{"passport", "여권\n만료일 2027년 3월 2일", "date_ok"},
		{"passport", "Passport\nExpiry 2027-02-29", "unclear"},
		{"passport", "Passport\nExpiry 2027-02-28\nExpiry 2028-03-01", "unclear"},
		{"passport", "Passport\nIssued on 2025.05.01\nExpiry 2024.01.01", "inverted"},
		{"passport", "Passport\nDate of birth 2001-01-01", "missing"},
		{"passport", "Diploma\nExpiry 2030-02-01", "type"},
		{"app:bank", "Issue date 2030-09-12", "future"},
		{"app:bank", "Issue date 2020-09-12", "finance"},
		{"app:topik", "IELTS\nTest date 2024-12-19", "ielts"},
		{"app:photo", "test", "visual"},
		{"app:sponsorWork", "test", "employment"},
		{"app:diploma", "test", "academic"},
		{"1046:1:UF_CRM_11_1786435330", "test", "visa"},
		{"unknown", "test", "manual"},
	} {
		var lines []scanLine
		for line := range strings.SplitSeq(c.text, "\n") {
			lines = append(lines, scanLine{text: line})
		}
		if got := screen(c.req, "", lines, now); got.reason != c.want {
			t.Errorf("%s: got %s want %s", c.text, got.reason, c.want)
		}
	}
	if screen("passport", "", []scanLine{{"Passport", false}, {"Expiry 2030-01-02", true}}, now).reason != "unclear" {
		t.Fatal("low confidence")
	}
}

// Opt in on hosts with Poppler and all three Tesseract models.
func TestNativeOCR(t *testing.T) {
	if os.Getenv("TEST_NATIVE_OCR") == "" {
		t.Skip("set TEST_NATIVE_OCR=1")
	}
	stream := "BT /F1 26 Tf 50 700 Td (PASSPORT) Tj 0 -50 Td (Expiry 2030-12-31) Tj ET"
	makePDF := func(stream string) []byte {
		var pdf strings.Builder
		pdf.WriteString("%PDF-1.4\n")
		xref := "xref\n0 6\n0000000000 65535 f \n"
		for i, obj := range []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream)} {
			xref += fmt.Sprintf("%010d 00000 n \n", pdf.Len())
			fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
		}
		fmt.Fprintf(&pdf, "%strailer\n<< /Root 1 0 R /Size 6 >>\nstartxref\n%d\n%%%%EOF\n", xref, pdf.Len())
		return []byte(pdf.String())
	}
	pdf := makePDF(stream)
	blank := makePDF("q Q")
	if _, ok := scanFile(t.Context(), blank); ok {
		t.Fatal("empty PDF counted as readable")
	}
	check := func(t *testing.T, data []byte) {
		t.Helper()
		lines, ok := scanFile(t.Context(), data)
		got := screen("app:passport", "", lines, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		if !ok || got.reason != "date_ok" || got.expires.Format("2006-01-02") != "2030-12-31" {
			t.Fatalf("synthetic scan %v %v", lines, got)
		}
	}
	check(t, pdf)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.pdf"), pdf, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blank.pdf"), blank, 0600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"png", "jpeg", "webp", "heic", "pdf"} {
		t.Run(format, func(t *testing.T) {
			var cmd *exec.Cmd
			switch format {
			case "pdf":
				cmd = exec.CommandContext(t.Context(), "pdfunite", "blank.pdf", "one.pdf", "one.pdf", "one.pdf", "one.pdf", "blank.pdf", "sample.pdf")
			case "png":
				cmd = exec.CommandContext(t.Context(), "pdftoppm", "-singlefile", "-scale-to", "1800", "-png", "one.pdf", "sample")
			case "jpeg":
				cmd = exec.CommandContext(t.Context(), "pdftoppm", "-singlefile", "-scale-to", "1800", "-jpeg", "one.pdf", "sample")
			case "webp":
				cmd = exec.CommandContext(t.Context(), "cwebp", "sample.png", "-o", "sample.webp")
			case "heic":
				cmd = exec.CommandContext(t.Context(), "heif-enc", "sample.png", "-o", "sample.heic")
			}
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("fixture %s %v", out, err)
			}
			ext := format
			if format == "jpeg" {
				ext = "jpg"
			}
			data, err := os.ReadFile(filepath.Join(dir, "sample."+ext))
			if err != nil {
				t.Fatal(err)
			}
			check(t, data)
		})
	}

}

func TestSchoolBalance(t *testing.T) {
	const label = "Банкны баталгаа- 16,000,000W"
	low := scanLine{text: "Balance: KRW 10,000,000"}
	if !belowMinimum(label, []scanLine{low}) || belowMinimum(label+" or 8,000,000W", []scanLine{low}) || belowMinimum(label, []scanLine{low, low}) {
		t.Fatal("conditional or multiple balances")
	}
	for _, s := range []string{"잔액 16,000,000원", "Balance: 10,000 MNT", "Balance: KRW 12,00", "Balance: KRW 20,000,000"} {
		if belowMinimum(label, []scanLine{{text: s}}) {
			t.Fatal(s)
		}
	}
}

func TestSchoolScreeningCoverage(t *testing.T) {
	sql, err := migrations.FS.ReadFile("00026_seed_school_requirements.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(sql), "$seed$")
	if len(parts) < 5 {
		t.Fatal("school seed format changed")
	}
	var rows []struct{ Kind, Code, Title string }
	if err := json.Unmarshal([]byte(parts[3]), &rows); err != nil {
		t.Fatal(err)
	}
	codes := map[string]bool{}
	for _, row := range rows {
		if row.Kind != "document" {
			continue
		}
		codes[row.Code] = true
		got := screen("school:"+row.Code, row.Title, []scanLine{{text: "sample"}}, time.Now())
		if got.reason == "manual" || got.reason == "date_ok" {
			t.Errorf("missing specific review for %s", row.Code)
		}
	}
	if len(codes) < 53 {
		t.Fatalf("only %d school codes checked", len(codes))
	}
}

func TestTD3(t *testing.T) {
	lines := []scanLine{{text: "P<UTOERIKSSON<<ANNA<MARIA<<<<<<<<<<<<<<<<<<<"}, {text: "L898902C36UTO7408122F1204159ZE184226B<<<<<10"}}
	expiry := time.Date(2012, 4, 15, 0, 0, 0, 0, time.UTC)
	if !validMRZ(lines, expiry) || validMRZ(lines, expiry.AddDate(0, 0, 1)) {
		t.Fatal("printed expiry cross-check")
	}
	emptyOptional := []scanLine{lines[0], {text: "L898902C36UTO7408122F1204159<<<<<<<<<<<<<<<8"}}
	if !validMRZ(emptyOptional, expiry) || validMRZ(append(emptyOptional, lines...), expiry) {
		t.Fatal("empty optional field must not bypass duplicate passport detection")
	}
	lines[1].text = "A" + lines[1].text[1:]
	if validMRZ(lines, expiry) {
		t.Fatal("wrong check digit")
	}
}

func TestCRMReviewCoverage(t *testing.T) {
	for group, ls := range loadIndex().byPipeline {
		for _, line := range ls {
			id := strings.Split(group, ":")[0] + ":1:" + line.Code
			result := screen(id, line.Label, []scanLine{{text: "sample"}}, time.Now())
			if result.reason == "manual" {
				t.Errorf("generic review on %s", line.Label)
			}
			if strings.HasPrefix(id, "1050:") && strings.Contains(line.Label, "20,000,000W") {
				if got := screen(id, line.Label, []scanLine{{text: "Balance: KRW 1"}}, time.Now()); got.reason != "balance" {
					t.Error(line.Label, got.reason)
				}
			}
		}
	}
}

func TestWhitespaceTSV(t *testing.T) {
	const prefix = "5\t1\t1\t1\t1\t1\t0\t0\t1\t1\t"
	lines := parseTSV(prefix + "-1\t  \n" + prefix + "95\t  PASSPORT  \n" + prefix + "-1\t  ")
	if len(lines) != 1 || lines[0].uncertain || lines[0].text != " PASSPORT" {
		t.Fatalf("unexpected tokens: %+v", lines)
	}
	if len(parseTSV(prefix+"-1\t  ")) != 0 {
		t.Fatal("blank token counted as text")
	}
}

func TestBankStatementValidity(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		req, issued, want, until string
	}{{"app:bank", "2026-12-05", "finance", "2026-12-25"}, {"app:bank", "2026-12-04", "expired", "2026-12-24"}, {"app:income", "2026-12-04", "manual", ""}} {
		label := map[string]string{"app:bank": "Банкны хуулга", "app:income": "Орлогын тодорхойлолт"}[c.req]
		got := screen(c.req, label, []scanLine{{text: "Issue date " + c.issued}}, now)
		got.bankStatement(c.req+" "+label, 20, now)
		until := ""
		if got.expires != nil {
			until = got.expires.Format(time.DateOnly)
		}
		if got.reason != c.want || until != c.until {
			t.Errorf("%s issued %s: %s until %q, want %s until %q", c.req, c.issued, got.reason, until, c.want, c.until)
		}
	}
}
