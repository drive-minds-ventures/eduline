package documents_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/documents"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Wait for both requests to pass the initial status read before completing either.
type racingUploadStore struct {
	storage.Store
	arrived  chan struct{}
	release  chan struct{}
	failOnce sync.Once
}

func (s *racingUploadStore) Size(ctx context.Context, key string) (int64, error) {
	select {
	case s.arrived <- struct{}{}:
	case <-s.release:
	}
	select {
	case <-s.release:
	case <-time.After(5 * time.Second):
		return 0, errors.New("completion barrier timed out")
	}
	return s.Store.Size(ctx, key)
}

func (s *racingUploadStore) Get(ctx context.Context, key string, max int64) ([]byte, error) {
	fail := false
	s.failOnce.Do(func() { fail = true })
	if fail {
		return nil, errors.New("temporary storage outage")
	}
	return s.Store.Get(ctx, key, max)
}

func TestUploadReview(t *testing.T) {
	e := testutil.Open(t)
	s, _ := e.SeedStudent(t, "test", "ocr")
	tok := e.Token(t, s)
	store := &racingUploadStore{Store: storage.NewMemory(), arrived: make(chan struct{}, 2), release: make(chan struct{})}
	e.Deps.Storage = store
	ctx := t.Context()
	if err := e.Deps.Storage.Put(ctx, s, strings.NewReader("broken"), 6, "image/png"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := e.Pool.QueryRow(ctx, `insert into app.student_documents(student_id,requirement,label,object_key,filename) values($1,'app:passport','Passport',$2,'test.png') returning id`, s, s).Scan(&id); err != nil {
		t.Fatal(err)
	}
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- e.Do(t, "POST", "/v1/documents/"+id+"/complete", tok, nil).Code }()
	}
	for range 2 {
		select {
		case <-store.arrived:
		case <-time.After(5 * time.Second):
			close(store.release)
			t.Fatal("requests did not overlap")
		}
	}
	close(store.release)
	for range 2 {
		if code := <-codes; code != 200 {
			t.Errorf("concurrent completion returned %d", code)
		}
	}
	if res := e.Do(t, "POST", "/v1/documents/"+id+"/complete", tok, nil); res.Code != 200 {
		t.Fatal(res.Body)
	}
	var count int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.audit_log where action='document.upload' and target=$1`, id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit rows %d %v", count, err)
	}
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.jobs where kind='document.ocr' and payload=to_jsonb($1::text)`, id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("jobs %d %v", count, err)
	}
	e.Exec(t, `update app.jobs set run_at=now()-interval '1 day' where kind='document.ocr' and payload=to_jsonb($1::text)`, id)
	q := documents.OCRQueue(e.Pool, store, nil)
	if worked, err := q.RunOnce(ctx); err != nil || !worked {
		t.Fatalf("storage failure %v %v", worked, err)
	}
	var pending bool
	if err := e.Pool.QueryRow(ctx, `select d.ocr_reason='pending' and d.ocr_checked_at is null and j.done_at is null and j.failed_at is null and j.attempts=1 and j.run_at>now()
 from app.student_documents d join app.jobs j on j.payload=to_jsonb(d.id::text) where d.id=$1 and j.kind='document.ocr'`, id).Scan(&pending); err != nil || !pending {
		t.Fatalf("retry not scheduled %v %v", pending, err)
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
