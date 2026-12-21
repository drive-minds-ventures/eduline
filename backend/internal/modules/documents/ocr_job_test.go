package documents_test

import (
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/documents"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestUploadReview(t *testing.T) {
	e := testutil.Open(t)
	s, _ := e.SeedStudent(t, "test", "ocr")
	tok := e.Token(t, s)
	e.Deps.Storage = storage.NewMemory()
	ctx := t.Context()
	if err := e.Deps.Storage.Put(ctx, s, strings.NewReader("broken"), 6, "image/png"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := e.Pool.QueryRow(ctx, `insert into app.student_documents(student_id,requirement,label,object_key,filename) values($1,'app:passport','Passport',$2,'test.png') returning id`, s, s).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if res := e.Do(t, "POST", "/v1/documents/"+id+"/complete", tok, nil); res.Code != 200 {
			t.Fatal(res.Body)
		}
	}
	var count int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.jobs where kind='document.ocr' and payload=to_jsonb($1::text)`, id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("jobs %d %v", count, err)
	}
	e.Exec(t, `update app.jobs set run_at=now()-interval '1 day' where kind='document.ocr' and payload=to_jsonb($1::text)`, id)
	observed := false
	if worked, err := documents.OCRQueue(e.Pool, e.Deps.Storage, func(d time.Duration, ok bool) { observed = d > 0 && !ok }).RunOnce(ctx); err != nil || !worked {
		t.Fatalf("run %v %v", worked, err)
	}
	if !observed {
		t.Fatal("missing unreadable scan metric")
	}
	var reason string
	if err := e.Pool.QueryRow(ctx, `select reason from app.document_ocr_reviews where id=$1 and not verified`, id).Scan(&reason); err != nil || reason != "unreadable" {
		t.Fatalf("review %s %v", reason, err)
	}
}
