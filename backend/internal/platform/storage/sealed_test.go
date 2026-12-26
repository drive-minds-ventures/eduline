package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var testKey = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

func TestSealed(t *testing.T) {
	ctx, bucket := context.Background(), NewMemory()
	st, err := NewSealed(bucket, testKey, "https://api.test/")
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("%PDF- passport E1234567")
	raw := func(key string) []byte {
		b, err := bucket.Get(ctx, key, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	read := func(key string) string {
		t.Helper()
		b, err := st.Get(ctx, key, int64(len(secret)))
		if err != nil {
			t.Fatal(err)
		}
		rc, info, err := st.Open(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		o, _ := io.ReadAll(rc)
		n, err := st.Size(ctx, key)
		if err != nil || n != int64(len(b)) || info.Size != n || !bytes.Equal(o, b) {
			t.Fatalf("%s: Get %q, Open %q (%d), Size %d %v", key, b, o, info.Size, n, err)
		}
		return string(b)
	}
	put := func(s Store, key, typ string, b []byte) {
		if err := s.Put(ctx, key, bytes.NewReader(b), int64(len(b)), typ); err != nil {
			t.Fatal(err)
		}
	}

	// Every folder of students' files is sealed in the bucket and reads back the same.
	for _, folder := range []string{"students", "crm-files", "chat", "team-chat", "contracts", "documents", "kt-receipts", "kt-sheets", "live-proofs"} {
		key := folder + "/1/a.pdf"
		put(st, key, "application/pdf", secret)
		if b := raw(key); !isSealed(b) || bytes.Contains(b, []byte("E1234567")) || bytes.Contains(b, []byte("PDF")) {
			t.Errorf("%s is readable in the bucket", folder)
		}
		if got := read(key); got != string(secret) {
			t.Errorf("%s reads %q", folder, got)
		}
	}
	put(st, "posts/1/a.png", "image/png", []byte("picture"))
	if string(raw("posts/1/a.png")) != "picture" {
		t.Error("a post's picture was sealed: the bucket's own link would break")
	}

	// A file from before the key, or just sent by a phone, still opens; SealObject seals it, and again does nothing.
	put(bucket, "students/2/old.pdf", "application/pdf", secret)
	if read("students/2/old.pdf") != string(secret) {
		t.Error("an older file doesn't open")
	}
	for range 2 {
		if err := SealObject(ctx, st, "students/2/old.pdf"); err != nil {
			t.Fatal(err)
		}
	}
	if !isSealed(raw("students/2/old.pdf")) || read("students/2/old.pdf") != string(secret) {
		t.Error("SealObject")
	}
	if err := SealObject(ctx, bucket, "students/2/old.pdf"); err != nil {
		t.Error("with no key it does nothing:", err)
	}

	// Swapping two sealed files in the bucket is noticed, and another key opens none.
	put(bucket, "students/3/x.pdf", "", raw("students/2/old.pdf"))
	if _, err := st.Get(ctx, "students/3/x.pdf", 1<<20); err == nil {
		t.Error("a sealed file opened under another name")
	}
	other, _ := NewSealed(bucket, base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32)), "")
	if _, err := other.Get(ctx, "students/2/old.pdf", 1<<20); err == nil {
		t.Error("another key opened it")
	}
	if same, _ := NewSealed(bucket, "", ""); same != Store(bucket) {
		t.Error("no key: the store must stay as it is")
	}
	if _, err := NewSealed(bucket, "short", ""); err == nil {
		t.Error("a bad key was taken")
	}
}

func TestSealedLinks(t *testing.T) {
	ctx, bucket := context.Background(), NewMemory()
	st, _ := NewSealed(bucket, testKey, "https://api.test/")
	open := func(url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		if err := ServeLink(rec, httptest.NewRequest(http.MethodGet, "/", nil), st, strings.TrimPrefix(url, "https://api.test"+LinkPath)); err != nil {
			rec.Code = http.StatusNotFound
		}
		return rec
	}
	link := func(key string, ttl time.Duration) string {
		u, err := st.PresignGet(ctx, key, ttl)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	_ = st.Put(ctx, "students/1/a.jpg", strings.NewReader("photo"), 5, "image/jpeg")
	_ = st.Put(ctx, "students/1/b.html", strings.NewReader("<script>"), 8, "text/html")
	_ = bucket.Put(ctx, "students/1/old.pdf", strings.NewReader("old"), 3, "")

	r := open(link("students/1/a.jpg", time.Minute))
	if r.Code != 200 || r.Body.String() != "photo" || r.Header().Get("Content-Type") != "image/jpeg" || r.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("photo: %d %q %v", r.Code, r.Body, r.Header())
	}
	if r := open(link("students/1/b.html", time.Minute)); r.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(r.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("a page sent as a document runs on our address: %v", r.Header())
	}
	if r := open(link("students/1/old.pdf", time.Minute)); r.Body.String() != "old" || r.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("an older file: %q %v", r.Body, r.Header())
	}
	if r := open(link("students/1/a.jpg", -time.Second)); r.Code != 404 {
		t.Error("an expired link opened")
	}
	good := link("students/1/a.jpg", time.Minute)
	if r := open(good[:len(good)-2] + "AA"); r.Code != 404 {
		t.Error("a changed link opened")
	}
	if strings.Contains(good, "students") {
		t.Error("the link shows the file's key")
	}
	if u := link("posts/1/a.png", time.Minute); u != "memory://posts/1/a.png" {
		t.Errorf("a post's picture: %s", u)
	}
	if err := ServeLink(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), bucket, "x"); err == nil {
		t.Error("served a link with no key set")
	}
}

// Every folder people's private files go to is encrypted.
func TestSealsFolder(t *testing.T) {
	for _, key := range []string{"students/1/a.pdf", "service-receipts/1/a.pdf", "chat/1/a.jpg", "bank-proofs/1/a.pdf"} {
		if !sealsFolder(key) {
			t.Errorf("%s is stored as it is", key)
		}
	}
	if sealsFolder("posts/a.jpg") {
		t.Error("post pictures are public")
	}
}
