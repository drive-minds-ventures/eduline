package telemetry_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func checkScrape(t *testing.T, handler http.Handler, want ...string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("scrape code %d", rec.Code)
	}
	for _, s := range want {
		if !strings.Contains(body, s+"\n") {
			t.Errorf("missing %s", s)
		}
	}
	return body
}

func TestMobileAndReviewCounts(t *testing.T) {
	e := testutil.Open(t)
	id, _ := e.SeedStudent(t, "app", "student")
	var ready, review int
	if err := e.Pool.QueryRow(t.Context(), "select (select count(*) from app.jobs where kind='document.ocr' and done_at is null and failed_at is null and run_at<=now()), (select coalesce(sum(review_count),0) from app.document_review_counts)").Scan(&ready, &review); err != nil {
		t.Fatal(err)
	}

	e.Exec(t, `insert into app.app_installs(account_id,platform,version,seen_at) values
 ($1,'ios','1.0',now()-interval '1 day'),($1,'android','1.1',now()),($1,'web','1.2',now())`, id)

	e.Exec(t, `insert into app.jobs(kind,payload,run_at) values ('document.ocr',to_jsonb($1::text),now()),('document.ocr',to_jsonb($1::text),now()+interval '2 minutes')`, id)
	defer e.Exec(t, `delete from app.jobs where kind='document.ocr' and payload=to_jsonb($1::text)`, id)
	e.Exec(t, `insert into app.student_documents(student_id,requirement,label,object_key,filename,status,uploaded_at,ocr_reason)
 values($1,'app:passport','Passport',$1::uuid::text,'file.pdf','uploaded',now(),'expired')`, id)
	h := telemetry.New(e.Pool, func() bool { return true }).Handler()
	body := checkScrape(t, h, `eduline_mobile_active_students{platform="android",version="1.1"} 1`, fmt.Sprintf("eduline_ocr_queue_ready %d", ready+1), fmt.Sprintf("eduline_ocr_review_documents %d", review+1))
	if strings.Contains(body, id) || strings.Count(body, "eduline_mobile_active_students{") != 1 {
		t.Fatal("unexpected account labels or duplicate student")
	}
	e.Exec(t, "update app.app_installs set seen_at=now()-interval '31 days' where account_id=$1", id)
	e.Exec(t, "update app.student_documents set verified_at=now() where student_id=$1", id)
	if strings.Contains(checkScrape(t, h, fmt.Sprintf("eduline_ocr_review_documents %d", review)), "eduline_mobile_active_students{") {
		t.Fatal("inactive account included")
	}
}

func TestScanOutcomes(t *testing.T) {
	m := telemetry.NewOCR()
	m.ObserveScan(time.Second, true)
	m.ObserveScan(2*time.Second, false)
	checkScrape(t, m.Handler(), `eduline_ocr_scans_total{outcome="readable"} 1`, `eduline_ocr_scans_total{outcome="failed"} 1`, "eduline_ocr_scan_duration_seconds_count 2", "eduline_ocr_scan_duration_seconds_sum 3")
}
