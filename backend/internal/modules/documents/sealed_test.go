package documents_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/documents"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// With FILE_ENCRYPTION_KEY set: the phone sends the file to the bucket as every build does, the server seals it right
// after, and the link the app gets opens the file. One taken back doesn't come back.
func TestDocumentsAreSealed(t *testing.T) {
	e := testutil.Open(t)
	ctx, bucket := t.Context(), storage.NewMemory()
	st, err := storage.NewSealed(bucket, base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)), "http://api.test")
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Storage = st
	s, _ := e.SeedStudent(t, "Sealed", "File")
	tok := e.Token(t, s)
	send := func(name string) (id, key string) {
		key = "students/" + s + "/" + name
		if err := bucket.Put(ctx, key, strings.NewReader("passport scan"), 13, "image/png"); err != nil { // the phone's PUT
			t.Fatal(err)
		}
		if err := e.Pool.QueryRow(ctx, `insert into app.student_documents (student_id, requirement, label, object_key, filename)
			values ($1, 'app:x', 'Test', $2, 'x.png') returning id::text`, s, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if res := e.Do(t, "POST", "/v1/documents/"+id+"/complete", tok, nil); res.Code != 200 {
			t.Fatal(res.Body)
		}
		return id, key
	}
	seal := func(id string) {
		t.Helper()
		e.Exec(t, `update app.jobs set run_at = '1970-01-01' where kind = 'document.seal' and payload = to_jsonb($1::text)`, id)
		if worked, err := e.Deps.Jobs.RunOnce(ctx); err != nil || !worked {
			t.Fatal(worked, err)
		}
	}
	open := func(id string) string {
		t.Helper()
		var out struct{ URL string }
		res := e.Do(t, "GET", "/v1/documents/"+id+"/file", tok, nil)
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		path, ok := strings.CutPrefix(out.URL, "http://api.test")
		if !ok {
			t.Fatalf("link %s", res.Body)
		}
		return e.Do(t, "GET", path, "", nil).Body.String() // no token: the phone's browser opens it
	}
	id, key := send("a.png")
	if open(id) != "passport scan" {
		t.Error("before sealing it doesn't open")
	}
	seal(id)
	if b, _ := bucket.Get(ctx, key, 1<<20); bytes.Contains(b, []byte("passport")) || len(b) < 13 {
		t.Errorf("readable in the bucket: %q", b)
	}
	if open(id) != "passport scan" {
		t.Error("after sealing it doesn't open")
	}
	if b, err := st.Get(ctx, key, documents.MaxSize); err != nil || string(b) != "passport scan" {
		t.Errorf("the screening reads %q %v", b, err)
	}
	if res := e.Do(t, "GET", "/v1/file/"+strings.Repeat("A", 60), "", nil); res.Code != 404 {
		t.Errorf("a made-up link: %d", res.Code)
	}

	id, key = send("b.png")
	if res := e.Do(t, "DELETE", "/v1/documents/"+id, tok, nil); res.Code != 204 {
		t.Fatal(res.Code)
	}
	seal(id)
	if _, err := bucket.Get(ctx, key, 1<<20); err == nil {
		t.Error("a file taken back is in the bucket")
	}
}
